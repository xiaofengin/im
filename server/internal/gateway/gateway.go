// Package gateway 把网关的各个组件装配成一个可运行的 WebSocket 网关实例。
//
// # 请求路径
//
//	WebSocket 升级（/ws）
//	  → 准入限流 admit（超限 4010 + retry_after）
//	  → 创建 WSConn（读/写循环、单连接限流、帧大小限制、指标）
//	  → 首帧 AUTH（authflow：JWT 校验、版本检查、5s 超时）
//	  → 鉴权成功：route.Manager 注册 Redis 路由与多端策略
//	  → 业务帧：PING 本地回响应；其余交 uplink.Manager 转发到 Logic
//	  → Logic 响应/推送：经 uplink 流回到 WSConn
//	  → 连接关闭：route.Manager.OnClose 比对删除路由
//
// 下行服务 downlink.Server 注册在独立 gRPC 监听上，接受 Logic 的
// Push / Kick / Broadcast。心跳由时间轮驱动扫描 ConnManager 的空闲连接。
// 优雅下线由 drain.Drainer 编排（etcd 摘除 → 分批 4011 → 等待关闭）。
//
// # 热更新
//
// 接受连接、准入、多端策略、路由 TTL、心跳参数等每次都从 ConfigProvider
// 读取最新配置快照；监听地址与连接 ID 生成器在启动时固定。
package gateway

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"sync"
	"time"

	"google.golang.org/grpc"

	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/discovery"
	"github.com/xiaofeng/im/server/internal/gateway/admit"
	"github.com/xiaofeng/im/server/internal/gateway/authflow"
	"github.com/xiaofeng/im/server/internal/gateway/connmanager"
	"github.com/xiaofeng/im/server/internal/gateway/downlink"
	"github.com/xiaofeng/im/server/internal/gateway/drain"
	"github.com/xiaofeng/im/server/internal/gateway/heartbeat"
	"github.com/xiaofeng/im/server/internal/gateway/route"
	"github.com/xiaofeng/im/server/internal/gateway/uplink"
	"github.com/xiaofeng/im/server/pkg/timewheel"
)

// ConfigProvider 返回当前生效配置（*config.Store 满足）。
type ConfigProvider interface {
	Get() *config.Config
}

// Registrar 是 etcd 注册能力，*discovery.Registry 满足。
type Registrar interface {
	Register(ctx context.Context, service, id, addr string) error
	Deregister(ctx context.Context) error
	Close() error
	Lost() <-chan struct{}
}

// InstanceWatcher 是服务发现能力，*discovery.Watcher 满足。
type InstanceWatcher interface {
	Watch(ctx context.Context, service string, onChange func([]discovery.Instance)) error
	WatchInto(ctx context.Context, service string, dir *discovery.Directory) error
}

// Options 是 New 的必填与可选依赖。
type Options struct {
	// Config 提供当前配置快照，不能为 nil。
	Config ConfigProvider
	// Verifier 校验 JWT，生产为 *auth.Keys，不能为 nil。
	Verifier authflow.Verifier
	// RouteStore 是 Redis 路由存储，生产为 *route.Registry，不能为 nil。
	RouteStore route.Store
	// ConnID 生成连接 ID（Snowflake），不能为 nil。
	ConnID func() (int64, error)
	// UserSeq 查询用户事件 seq（可空，AUTH 响应中填 0）。
	UserSeq authflow.UserSeqQuerier
	// Registrar 是 etcd 注册器，可为 nil（测试/不注册）。
	Registrar Registrar
	// Watcher 是服务发现监听器，可为 nil（不监听 Logic/网关变化）。
	Watcher InstanceWatcher
	// Logger 可为 nil。
	Logger *slog.Logger
	// Version 是版本号，日志用。
	Version string
	// 以下字段覆盖配置中的同名字段（测试用 ":0" 可拿随机端口）。
	GatewayID     string
	WSAddr        string
	GRPCAddr      string
	AdvertiseAddr string
}

// Gateway 是一个运行中的网关实例。并发安全。
type Gateway struct {
	cfg       ConfigProvider
	verifier  authflow.Verifier
	userSeq   authflow.UserSeqQuerier
	connID    func() (int64, error)
	registrar Registrar
	watcher   InstanceWatcher
	log       *slog.Logger
	version   string

	id             string
	wsListenAddr   string
	grpcListenAddr string
	advertiseAddr  string

	conns      *connmanager.Manager
	routeMgr   *route.Manager
	uplinkMgr  *uplink.Manager
	downlink   *downlink.Server
	admit      *admit.Limiter
	drainer    *drain.Drainer
	directory  *discovery.Directory
	clientPool *downlink.ClientPool

	mu       sync.Mutex
	started  bool
	stopping bool
	stopped  bool
	stopDone chan struct{}
	stopErr  error

	lifeCtx    context.Context
	lifeCancel context.CancelFunc
	watchWG    sync.WaitGroup

	wheel     *timewheel.Wheel
	heartbeat *heartbeat.Monitor
	grpcSrv   *grpc.Server
	grpcLis   net.Listener
	httpSrv   *http.Server
	wsLis     net.Listener
	serveWG   sync.WaitGroup

	fatal chan error
}

// New 构造网关实例（尚未监听）。依赖校验失败返回错误。
func New(opts Options) (*Gateway, error) {
	if opts.Config == nil {
		return nil, errors.New("gateway: Config 不能为 nil")
	}
	if opts.Verifier == nil {
		return nil, errors.New("gateway: Verifier 不能为 nil")
	}
	if opts.RouteStore == nil {
		return nil, errors.New("gateway: RouteStore 不能为 nil")
	}
	if opts.ConnID == nil {
		return nil, errors.New("gateway: ConnID 不能为 nil")
	}
	conf := opts.Config.Get()
	if conf == nil {
		return nil, errors.New("gateway: 配置为空")
	}
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}

	id := opts.GatewayID
	if id == "" {
		id = conf.Gateway.ID
	}
	if id == "" {
		host, _ := os.Hostname()
		if host == "" {
			host = "gateway"
		}
		id = fmt.Sprintf("%s-%d", host, os.Getpid())
	}

	wsAddr := opts.WSAddr
	if wsAddr == "" {
		wsAddr = conf.Gateway.Listen.WS
	}
	if wsAddr == "" {
		return nil, errors.New("gateway: WebSocket 监听地址不能为空（gateway.listen.ws）")
	}
	grpcAddr := opts.GRPCAddr
	if grpcAddr == "" {
		grpcAddr = conf.Gateway.Listen.GRPC
	}
	if grpcAddr == "" {
		return nil, errors.New("gateway: gRPC 监听地址不能为空（gateway.listen.grpc）")
	}
	advertise := opts.AdvertiseAddr
	if advertise == "" {
		advertise = conf.Gateway.Listen.Advertise
	}

	conns, err := connmanager.New()
	if err != nil {
		return nil, fmt.Errorf("gateway: 创建 ConnManager: %w", err)
	}
	directory := discovery.NewDirectory()
	pool, err := downlink.NewClientPool(downlink.ClientPoolOptions{
		Resolver: directory,
		Logger:   log,
	})
	if err != nil {
		return nil, fmt.Errorf("gateway: 创建网关客户端池: %w", err)
	}
	kicker, err := downlink.NewRemoteKicker(pool, log)
	if err != nil {
		_ = pool.Close()
		return nil, fmt.Errorf("gateway: 创建跨网关踢人: %w", err)
	}
	routeMgr, err := route.NewManager(opts.RouteStore, conns, opts.Config, route.ManagerOptions{
		GatewayID:    id,
		RemoteKicker: kicker,
		Logger:       log,
	})
	if err != nil {
		_ = pool.Close()
		return nil, fmt.Errorf("gateway: 创建路由管理器: %w", err)
	}
	upCfg := conf.Gateway.Uplink
	upMgr, err := uplink.New(conns, uplink.Config{
		QueueSize:    upCfg.QueueSize,
		DrainTimeout: time.Duration(upCfg.DrainTimeout),
	}, uplink.Options{Logger: log})
	if err != nil {
		_ = pool.Close()
		return nil, fmt.Errorf("gateway: 创建上行转发: %w", err)
	}
	down, err := downlink.New(conns, opts.Config, downlink.Options{Logger: log})
	if err != nil {
		upMgr.Close()
		_ = pool.Close()
		return nil, fmt.Errorf("gateway: 创建下行服务: %w", err)
	}
	adm, err := admit.New(opts.Config)
	if err != nil {
		upMgr.Close()
		_ = pool.Close()
		return nil, fmt.Errorf("gateway: 创建准入限流: %w", err)
	}

	drainCfg := conf.Gateway.Drain
	var reg drain.Registry
	if opts.Registrar != nil {
		reg = opts.Registrar
	}
	dr, err := drain.New(conns, reg, drain.Config{
		BatchSize:     drainCfg.BatchSize,
		BatchInterval: time.Duration(drainCfg.BatchInterval),
		Spread:        time.Duration(drainCfg.Spread),
		WaitTimeout:   time.Duration(drainCfg.WaitTimeout),
	}, log)
	if err != nil {
		upMgr.Close()
		_ = pool.Close()
		return nil, fmt.Errorf("gateway: 创建下线器: %w", err)
	}

	return &Gateway{
		cfg:            opts.Config,
		verifier:       opts.Verifier,
		userSeq:        opts.UserSeq,
		connID:         opts.ConnID,
		registrar:      opts.Registrar,
		watcher:        opts.Watcher,
		log:            log.With("gateway_id", id),
		version:        opts.Version,
		id:             id,
		wsListenAddr:   wsAddr,
		grpcListenAddr: grpcAddr,
		advertiseAddr:  advertise,
		conns:          conns,
		routeMgr:       routeMgr,
		uplinkMgr:      upMgr,
		downlink:       down,
		admit:          adm,
		drainer:        dr,
		directory:      directory,
		clientPool:     pool,
		fatal:          make(chan error, 1),
	}, nil
}
