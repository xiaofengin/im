package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"

	"github.com/xiaofeng/im/server/internal/discovery"
	logicpkg "github.com/xiaofeng/im/server/internal/logic"
)

// logicRole 是 Logic 角色（P3-1 骨架）：启动 gRPC Uplink 服务并注册 etcd。
type logicRole struct {
	deps  Deps
	log   *slog.Logger
	fatal chan error

	srv     *logicpkg.Server
	cancel  context.CancelFunc
	etcdCli *clientv3.Client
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

// Fatal 实现 fatalReporter：etcd 注册租约丢失时上报。
func (r *logicRole) Fatal() <-chan error { return r.fatal }

func (r *logicRole) Name() string { return "logic" }

func (r *logicRole) reportFatal(err error) {
	select {
	case r.fatal <- err:
	default:
	}
}

// Start 连接 etcd，构造并启动 Logic gRPC 服务。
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

	etcdCli, err := clientv3.New(clientv3.Config{
		Endpoints:   conf.Etcd.Endpoints,
		DialTimeout: time.Duration(conf.Etcd.DialTimeout),
	})
	if err != nil {
		return fmt.Errorf("logic: 连接 etcd: %w", err)
	}
	fail := func(err error) error {
		_ = etcdCli.Close()
		return err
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

	// 业务命令处理器在各 P3 任务中逐步注册到这里（如 P3-5 SEND_MSG 等）。
	if err := srv.Start(ctx); err != nil {
		return fail(err)
	}

	roleCtx, cancel := context.WithCancel(context.Background())
	r.srv = srv
	r.cancel = cancel
	r.etcdCli = etcdCli
	r.started = true

	go func() {
		select {
		case err := <-srv.Fatal():
			r.reportFatal(err)
		case <-roleCtx.Done():
		}
	}()
	return nil
}

// Stop 停止 Logic 服务并关闭 etcd。可重复调用。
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
	if r.etcdCli != nil {
		_ = r.etcdCli.Close()
	}
	return errors.Join(errs...)
}
