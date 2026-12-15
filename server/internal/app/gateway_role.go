package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
	clientv3 "go.etcd.io/etcd/client/v3"

	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/discovery"
	gatewaypkg "github.com/xiaofeng/im/server/internal/gateway"
	"github.com/xiaofeng/im/server/internal/gateway/route"
	"github.com/xiaofeng/im/server/pkg/snowflake"
	"github.com/xiaofeng/im/server/pkg/snowflake/etcdnode"
)

// configProvider 返回当前生效的配置：优先配置热更新 Store，否则静态快照。
type configProvider struct {
	store  *config.Store
	static *config.Config
}

func (p configProvider) Get() *config.Config {
	if p.store != nil {
		return p.store.Get()
	}
	return p.static
}

// gatewayRole 是 WebSocket 网关角色（P2-13 装配）。
type gatewayRole struct {
	deps  Deps
	log   *slog.Logger
	fatal chan error

	gw      *gatewaypkg.Gateway
	cancel  context.CancelFunc
	alloc   *etcdnode.Allocator
	etcdCli *clientv3.Client
	redis   redis.UniversalClient
	started bool
	stopped bool
}

// NewGatewayRole 构造 WebSocket 网关角色（P2）。
func NewGatewayRole(deps Deps) (Role, error) {
	return &gatewayRole{
		deps:  deps,
		fatal: make(chan error, 1),
	}, nil
}

// Fatal 实现 fatalReporter：etcd 注册租约或 snowflake 节点号租约丢失时上报。
func (r *gatewayRole) Fatal() <-chan error { return r.fatal }

func (r *gatewayRole) Name() string { return "gateway" }

func (r *gatewayRole) reportFatal(err error) {
	select {
	case r.fatal <- err:
	default:
	}
}

// Start 连接 Redis / etcd，构造并启动网关，提交 etcd 注册。
func (r *gatewayRole) Start(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if r.started {
		return errors.New("gateway: 角色已启动")
	}
	provider := configProvider{store: r.deps.ConfigStore, static: r.deps.Cfg}
	conf := provider.Get()
	if conf == nil {
		return errors.New("gateway: 配置为空")
	}
	if r.deps.Auth == nil {
		return errors.New("gateway: JWT 验签器未初始化")
	}
	log := r.deps.Log
	if log == nil {
		log = slog.Default()
	}
	log = log.With("role", "gateway")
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

	// Redis：路由表。
	rc := newRedisClient(conf.Redis)
	closers = append(closers, func() { _ = rc.Close() })
	routeReg, err := route.NewRegistry(rc)
	if err != nil {
		return fail(fmt.Errorf("gateway: 创建路由表: %w", err))
	}

	// etcd：服务注册/发现与 snowflake 节点号。
	etcdCli, err := clientv3.New(clientv3.Config{
		Endpoints:   conf.Etcd.Endpoints,
		DialTimeout: time.Duration(conf.Etcd.DialTimeout),
	})
	if err != nil {
		return fail(fmt.Errorf("gateway: 连接 etcd: %w", err))
	}
	closers = append(closers, func() { _ = etcdCli.Close() })

	var alloc *etcdnode.Allocator
	var node *snowflake.Node
	if conf.Snowflake.NodeID >= 0 {
		node, err = snowflake.New(conf.Snowflake.NodeID)
		if err != nil {
			return fail(fmt.Errorf("gateway: 初始化 snowflake: %w", err))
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
			return fail(fmt.Errorf("gateway: 分配 snowflake 节点号: %w", err))
		}
		node, err = snowflake.New(nodeID)
		if err != nil {
			return fail(fmt.Errorf("gateway: 初始化 snowflake: %w", err))
		}
	}

	reg, err := discovery.NewRegistry(etcdCli, discovery.RegistryOptions{
		Prefix: conf.Etcd.Prefix,
		TTL:    time.Duration(conf.Etcd.RegisterTTL),
		Logger: log,
	})
	if err != nil {
		return fail(fmt.Errorf("gateway: 创建服务注册器: %w", err))
	}
	watcher, err := discovery.NewWatcher(etcdCli, discovery.WatcherOptions{
		Prefix: conf.Etcd.Prefix,
		Logger: log,
	})
	if err != nil {
		return fail(fmt.Errorf("gateway: 创建服务发现: %w", err))
	}

	gw, err := gatewaypkg.New(gatewaypkg.Options{
		Config:     provider,
		Logger:     log,
		Version:    r.deps.Version,
		Verifier:   r.deps.Auth,
		RouteStore: routeReg,
		ConnID:     node.Next,
		Registrar:  reg,
		Watcher:    watcher,
	})
	if err != nil {
		return fail(err)
	}
	if err := gw.Start(ctx); err != nil {
		return fail(err)
	}

	roleCtx, cancel := context.WithCancel(context.Background())
	r.gw = gw
	r.cancel = cancel
	r.alloc = alloc
	r.etcdCli = etcdCli
	r.redis = rc
	r.started = true

	go func() {
		select {
		case err := <-gw.Fatal():
			r.reportFatal(err)
		case <-roleCtx.Done():
		}
	}()
	if alloc != nil {
		go func() {
			select {
			case <-alloc.Lost():
				r.reportFatal(errors.New("gateway: snowflake 节点号租约丢失"))
			case <-roleCtx.Done():
			}
		}()
	}
	return nil
}

// Stop 优雅下线并释放依赖连接。可重复调用。
func (r *gatewayRole) Stop(ctx context.Context) error {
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
	if r.gw != nil {
		if err := r.gw.Stop(ctx); err != nil {
			errs = append(errs, err)
		}
	}
	if r.alloc != nil {
		if err := r.alloc.Close(); err != nil {
			errs = append(errs, fmt.Errorf("gateway: 释放 snowflake 节点号: %w", err))
		}
	}
	if r.etcdCli != nil {
		_ = r.etcdCli.Close()
	}
	if r.redis != nil {
		_ = r.redis.Close()
	}
	return errors.Join(errs...)
}

func newRedisClient(c config.RedisConfig) redis.UniversalClient {
	dialTimeout := time.Duration(c.DialTimeout)
	if len(c.ClusterAddrs) > 0 {
		return redis.NewClusterClient(&redis.ClusterOptions{
			Addrs:       c.ClusterAddrs,
			Username:    c.Username,
			Password:    c.Password,
			DialTimeout: dialTimeout,
		})
	}
	return redis.NewClient(&redis.Options{
		Addr:        c.Addr,
		Username:    c.Username,
		Password:    c.Password,
		DB:          c.DB,
		DialTimeout: dialTimeout,
	})
}
