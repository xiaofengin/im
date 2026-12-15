package app

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	_ "github.com/go-sql-driver/mysql"
	clientv3 "go.etcd.io/etcd/client/v3"

	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/discovery"
	logicpkg "github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/internal/logic/channeltype"
	messagepkg "github.com/xiaofeng/im/server/internal/logic/message"
	"github.com/xiaofeng/im/server/internal/logic/seqgen"
	"github.com/xiaofeng/im/server/pkg/snowflake"
	"github.com/xiaofeng/im/server/pkg/snowflake/etcdnode"
)

// logicRole 是 Logic 角色（P3）：启动 gRPC Uplink 服务、注册 etcd，
// 装配 MySQL / Snowflake / 频道类型 / 消息处理器。
type logicRole struct {
	deps  Deps
	log   *slog.Logger
	fatal chan error

	srv     *logicpkg.Server
	cancel  context.CancelFunc
	etcdCli *clientv3.Client
	alloc   *etcdnode.Allocator
	db      *sql.DB
	started bool
	stopped bool
}

// NewLogicRole 构造 Logic 角色（业务核心），P3 实现。
func NewLogicRole(deps Deps) (Role, error) {
	return &logicRole{
		deps:  deps,
		fatal: make(chan error, 1),
	}, nil
}

// Fatal 实现 fatalReporter：etcd 注册租约或 snowflake 节点号租约丢失时上报。
func (r *logicRole) Fatal() <-chan error { return r.fatal }

func (r *logicRole) Name() string { return "logic" }

func (r *logicRole) reportFatal(err error) {
	select {
	case r.fatal <- err:
	default:
	}
}

// Start 连接 etcd / MySQL，装配消息处理器并启动 Logic gRPC 服务。
func (r *logicRole) Start(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if r.started {
		return errors.New("logic: 角色已启动")
	}
	provider := configProvider{store: r.deps.ConfigStore, static: r.deps.Cfg}
	conf := provider.Get()
	if conf == nil {
		return errors.New("logic: 配置为空")
	}
	log := r.deps.Log
	if log == nil {
		log = slog.Default()
	}
	log = log.With("role", "logic")
	r.log = log

	var closers []func()
	cleanup := func() {
		for i := len(closers) - 1; i >= 0; i-- {
			closers[i]()
		}
	}
	fail := func(err error) error {
		cleanup()
		return err
	}

	// etcd：服务注册与 snowflake 节点号。
	etcdCli, err := clientv3.New(clientv3.Config{
		Endpoints:   conf.Etcd.Endpoints,
		DialTimeout: time.Duration(conf.Etcd.DialTimeout),
	})
	if err != nil {
		return fail(fmt.Errorf("logic: 连接 etcd: %w", err))
	}
	closers = append(closers, func() { _ = etcdCli.Close() })

	// snowflake：msg_id 全局唯一生成器。
	var alloc *etcdnode.Allocator
	var node *snowflake.Node
	if conf.Snowflake.NodeID >= 0 {
		node, err = snowflake.New(conf.Snowflake.NodeID)
		if err != nil {
			return fail(fmt.Errorf("logic: 初始化 snowflake: %w", err))
		}
	} else {
		prefix := strings.TrimRight(conf.Etcd.Prefix, "/")
		nodePrefix := etcdnode.DefaultPrefix
		if prefix != "" {
			nodePrefix = prefix + "/snowflake/nodes"
		}
		host, _ := os.Hostname()
		alloc = etcdnode.New(etcdCli,
			etcdnode.WithPrefix(nodePrefix),
			etcdnode.WithTTL(time.Duration(conf.Snowflake.EtcdLeaseTTL)),
			etcdnode.WithValue(host),
			etcdnode.WithLogger(log),
		)
		closers = append(closers, func() { _ = alloc.Close() })
		allocCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		nodeID, err := alloc.Allocate(allocCtx)
		cancel()
		if err != nil {
			return fail(fmt.Errorf("logic: 分配 snowflake 节点号: %w", err))
		}
		node, err = snowflake.New(nodeID)
		if err != nil {
			return fail(fmt.Errorf("logic: 初始化 snowflake: %w", err))
		}
	}

	// MySQL：业务数据主库。
	db, err := openMySQLDB(conf.MySQL)
	if err != nil {
		return fail(fmt.Errorf("logic: 连接 MySQL: %w", err))
	}
	closers = append(closers, func() { _ = db.Close() })
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	err = db.PingContext(pingCtx)
	cancel()
	if err != nil {
		return fail(fmt.Errorf("logic: MySQL 不可达: %w", err))
	}

	// 频道类型配置（感知 config.Store 热更新）。
	types, err := channeltype.New(provider, log)
	if err != nil {
		return fail(fmt.Errorf("logic: 初始化频道类型: %w", err))
	}
	msgStore, err := messagepkg.NewMySQLStore(db, seqgen.New())
	if err != nil {
		return fail(err)
	}
	msgSvc, err := messagepkg.New(messagepkg.Options{
		Store:  msgStore,
		IDs:    node,
		Config: provider,
		Types:  types,
	})
	if err != nil {
		return fail(err)
	}

	reg, err := discovery.NewRegistry(etcdCli, discovery.RegistryOptions{
		Prefix: conf.Etcd.Prefix,
		TTL:    time.Duration(conf.Etcd.RegisterTTL),
		Logger: log,
	})
	if err != nil {
		return fail(fmt.Errorf("logic: 创建服务注册器: %w", err))
	}

	srv, err := logicpkg.New(logicpkg.Options{
		Config:    provider,
		Logger:    log,
		Registrar: reg,
	})
	if err != nil {
		return fail(err)
	}
	if err := srv.Register(framev1.Cmd_CMD_SEND_MSG, msgSvc.Handle); err != nil {
		return fail(fmt.Errorf("logic: 注册 SEND_MSG 处理器: %w", err))
	}
	if err := srv.Start(ctx); err != nil {
		return fail(err)
	}

	roleCtx, cancel := context.WithCancel(context.Background())
	r.srv = srv
	r.cancel = cancel
	r.etcdCli = etcdCli
	r.alloc = alloc
	r.db = db
	r.started = true

	go func() {
		select {
		case err := <-srv.Fatal():
			r.reportFatal(err)
		case <-roleCtx.Done():
		}
	}()
	if alloc != nil {
		go func() {
			select {
			case <-alloc.Lost():
				r.reportFatal(errors.New("logic: snowflake 节点号租约丢失"))
			case <-roleCtx.Done():
			}
		}()
	}
	return nil
}

// Stop 停止 Logic 服务并释放依赖连接。可重复调用。
func (r *logicRole) Stop(ctx context.Context) error {
	if r.stopped {
		return nil
	}
	r.stopped = true
	if !r.started {
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if r.cancel != nil {
		r.cancel()
	}
	var errs []error
	if r.srv != nil {
		if err := r.srv.Stop(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	if r.alloc != nil {
		if err := r.alloc.Close(); err != nil {
			errs = append(errs, fmt.Errorf("logic: 释放 snowflake 节点号: %w", err))
		}
	}
	if r.etcdCli != nil {
		_ = r.etcdCli.Close()
	}
	if r.db != nil {
		_ = r.db.Close()
	}
	return errors.Join(errs...)
}

func openMySQLDB(c config.MySQLConfig) (*sql.DB, error) {
	db, err := sql.Open("mysql", c.DSN)
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(c.MaxOpenConns)
	db.SetMaxIdleConns(c.MaxIdleConns)
	db.SetConnMaxLifetime(time.Duration(c.ConnMaxLifetime))
	db.SetConnMaxIdleTime(time.Duration(c.ConnMaxIdleTime))
	return db, nil
}
