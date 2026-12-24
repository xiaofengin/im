// Package logic 实现 Logic 业务服务的 gRPC 骨架（P3-1）。
//
// # 职责
//
// Logic 接收网关经 internal.Gateway.Uplink 双向流送来的客户端业务帧，
// 按 cmd 分发给已注册的 Handler，并把处理结果（响应帧）沿同一条流发回网关。
// 业务模块（P3-2 起的 channeltype/seqgen/message/sync/...）通过 Register
// 挂载各自的命令处理器。
//
// # 并发与顺序
//
// 网关按 uid 一致性哈希把同一用户的请求送到同一个 Logic 实例，并沿同一条
// 流按序发送。但一条流复用大量用户，不能同步串行处理（一个慢请求会阻塞
// 整条流上的所有用户）。Server 用按 key（uid）串行的执行器：
//
//   - 同一 uid 的请求严格按到达顺序依次执行，响应顺序一致；
//   - 不同 uid 并行执行，互不阻塞；
//   - 同一 uid 的待处理队列有上限（logic.queue_size），满了立即回 10006。
//
// 每条上行流有独立的读循环（Recv）与写循环（Send，gRPC 不允许并发 Send），
// 处理器完成后把 DownlinkFrame 投递给写循环。
//
// # 错误处理
//
// Handler 返回的 *errs.Error 按错误码与安全文案回帧；普通 error 经
// errs.From 归一化为 10001（或 context 超时为 10004），内部原因只进日志。
// Handler panic 被 recover 成 10001 响应，不影响同流后续请求与其他用户。
// 未注册的命令返回 10005（不支持的命令）。
package logic

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"os"
	"sync"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"

	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	internalv1 "github.com/xiaofeng/im/server/gen/proto/im/rpc/v1"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/discovery"
)

const (
	defaultQueueSize      = 256
	defaultRequestTimeout = 10 * time.Second
	streamSendBuffer      = 64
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

// Request 是一条来自网关的上行请求。
type Request struct {
	UID      string
	DeviceID string
	ConnID   string
	Cmd      framev1.Cmd
	ReqID    uint64
	Body     []byte
	TraceID  string
	Role     string
}

// Decode 把请求 body 反序列化为 protobuf 消息；空 body 视为零值消息。
func (r *Request) Decode(m proto.Message) error {
	if r == nil || len(r.Body) == 0 {
		return nil
	}
	return proto.Unmarshal(r.Body, m)
}

// Handler 处理一个上行请求。返回的 resp 序列化后作为响应 body；nil 表示空 body。
// 返回错误时 resp 被忽略，响应帧携带错误码与安全文案。
type Handler func(ctx context.Context, req *Request) (proto.Message, error)

// Options 是 New 的参数。
type Options struct {
	// Config 提供当前配置快照，不能为 nil。
	Config ConfigProvider
	// Logger 可为 nil。
	Logger *slog.Logger
	// Registrar 是 etcd 注册器，可为 nil（测试/不注册）。
	Registrar Registrar
	// InstanceID / ListenAddr / AdvertiseAddr 覆盖配置中的对应字段。
	InstanceID    string
	ListenAddr    string
	AdvertiseAddr string
}

// Server 是 Logic gRPC 服务：实现 internal.Gateway.Uplink，并负责监听与 etcd 注册。
// 并发安全。
type Server struct {
	internalv1.UnimplementedGatewayServer

	cfg           ConfigProvider
	log           *slog.Logger
	reg           Registrar
	id            string
	listenAddr    string
	advertiseAddr string

	handlersMu sync.RWMutex
	handlers   map[uint32]Handler
	exec       *keyedExecutor

	lifeCtx    context.Context
	lifeCancel context.CancelFunc

	mu       sync.Mutex
	started  bool
	stopping bool
	stopped  bool
	stopDone chan struct{}
	stopErr  error
	grpcSrv  *grpc.Server
	lis      net.Listener

	serveWG  sync.WaitGroup
	streamWG sync.WaitGroup
	watchWG  sync.WaitGroup
	fatal    chan error
}

// New 创建 Logic 服务（尚未监听）。依赖校验失败返回错误。
func New(opts Options) (*Server, error) {
	if opts.Config == nil {
		return nil, errors.New("logic: Config 不能为 nil")
	}
	conf := opts.Config.Get()
	if conf == nil {
		return nil, errors.New("logic: 配置为空")
	}
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}

	id := opts.InstanceID
	if id == "" {
		id = conf.Logic.ID
	}
	if id == "" {
		host, _ := os.Hostname()
		if host == "" {
			host = "logic"
		}
		id = fmt.Sprintf("%s-%d", host, os.Getpid())
	}
	listen := opts.ListenAddr
	if listen == "" {
		listen = conf.Logic.Listen
	}
	if listen == "" {
		return nil, errors.New("logic: 监听地址不能为空（logic.listen）")
	}
	advertise := opts.AdvertiseAddr
	if advertise == "" {
		advertise = conf.Logic.Advertise
	}

	lifeCtx, lifeCancel := context.WithCancel(context.Background())
	return &Server{
		cfg:           opts.Config,
		log:           log.With("logic_id", id),
		reg:           opts.Registrar,
		id:            id,
		listenAddr:    listen,
		advertiseAddr: advertise,
		handlers:      make(map[uint32]Handler),
		exec:          newKeyedExecutor(conf.Logic.QueueSize),
		lifeCtx:       lifeCtx,
		lifeCancel:    lifeCancel,
		fatal:         make(chan error, 1),
	}, nil
}

// Register 为 cmd 注册处理器。cmd 不能为 0、handler 不能为 nil、同一 cmd 不能重复注册。
func (s *Server) Register(cmd framev1.Cmd, h Handler) error {
	if cmd == framev1.Cmd_CMD_UNSPECIFIED {
		return errors.New("logic: cmd 不能为 0")
	}
	if h == nil {
		return errors.New("logic: handler 不能为 nil")
	}
	key := uint32(cmd)
	s.handlersMu.Lock()
	defer s.handlersMu.Unlock()
	if _, dup := s.handlers[key]; dup {
		return fmt.Errorf("logic: cmd %d 已注册", key)
	}
	s.handlers[key] = h
	return nil
}

// MustRegister 注册失败时 panic，用于装配阶段。
func (s *Server) MustRegister(cmd framev1.Cmd, h Handler) {
	if err := s.Register(cmd, h); err != nil {
		panic(err)
	}
}

func (s *Server) handler(cmd framev1.Cmd) Handler {
	s.handlersMu.RLock()
	defer s.handlersMu.RUnlock()
	return s.handlers[uint32(cmd)]
}

// Start 绑定 gRPC 监听、启动服务并注册到 etcd。失败会清理已启动部分。
func (s *Server) Start(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	s.mu.Lock()
	if s.started {
		s.mu.Unlock()
		return errors.New("logic: 已启动")
	}
	if s.stopped {
		s.mu.Unlock()
		return errors.New("logic: 已停止")
	}
	s.mu.Unlock()

	cleanup := func() {
		s.mu.Lock()
		gs, lis := s.grpcSrv, s.lis
		s.grpcSrv, s.lis = nil, nil
		s.mu.Unlock()
		if gs != nil {
			gs.Stop()
		}
		if lis != nil {
			_ = lis.Close()
		}
		s.serveWG.Wait()
	}
	fail := func(err error) error {
		cleanup()
		return err
	}

	lis, err := net.Listen("tcp", s.listenAddr)
	if err != nil {
		return fmt.Errorf("logic: 监听 %s: %w", s.listenAddr, err)
	}
	gs := grpc.NewServer(grpc.WaitForHandlers(true))
	internalv1.RegisterGatewayServer(gs, s)
	s.mu.Lock()
	s.lis, s.grpcSrv = lis, gs
	s.mu.Unlock()
	s.serveWG.Add(1)
	go func() {
		defer s.serveWG.Done()
		if err := gs.Serve(lis); err != nil && !errors.Is(err, grpc.ErrServerStopped) {
			s.log.Error("Logic gRPC 服务退出", "err", err)
		}
	}()

	if s.reg != nil {
		advertise := s.advertiseAddr
		if advertise == "" {
			advertise = lis.Addr().String()
		}
		regCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := s.reg.Register(regCtx, discovery.ServiceLogic, s.id, advertise)
		cancel()
		if err != nil {
			return fail(fmt.Errorf("logic: 注册到 etcd: %w", err))
		}
		reg := s.reg
		s.watchWG.Add(1)
		go func() {
			defer s.watchWG.Done()
			select {
			case <-reg.Lost():
				s.log.Error("Logic etcd 注册租约丢失，报告致命错误")
				select {
				case s.fatal <- errors.New("logic: etcd 注册租约丢失"):
				default:
				}
			case <-s.lifeCtx.Done():
			}
		}()
		s.log.Info("Logic 已注册到 etcd", "id", s.id, "addr", advertise)
	}

	s.mu.Lock()
	s.started = true
	s.mu.Unlock()
	s.log.Info("Logic 已启动", "id", s.id, "grpc", lis.Addr().String())
	return nil
}

// Stop 优雅停止：摘除 etcd → 取消处理中请求 → 停止 gRPC → 等待队列排空。
// 可重复调用；并发调用会等待第一次完成。
func (s *Server) Stop(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	s.mu.Lock()
	if s.stopped {
		s.mu.Unlock()
		return nil
	}
	if !s.started {
		s.stopped = true
		s.mu.Unlock()
		return nil
	}
	if s.stopping {
		done := s.stopDone
		s.mu.Unlock()
		select {
		case <-done:
			s.mu.Lock()
			err := s.stopErr
			s.mu.Unlock()
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	s.stopping = true
	s.stopDone = make(chan struct{})
	s.mu.Unlock()

	err := s.stop(ctx)

	s.mu.Lock()
	s.stopping = false
	s.stopped = true
	s.stopErr = err
	close(s.stopDone)
	s.mu.Unlock()
	return err
}

func (s *Server) stop(ctx context.Context) error {
	var errs []error

	// 1. 先从 etcd 摘除，不再接收新网关建立上行流。
	if s.reg != nil {
		deregCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
		err := s.reg.Deregister(deregCtx)
		cancel()
		if err != nil {
			errs = append(errs, fmt.Errorf("logic: 从 etcd 摘除: %w", err))
		}
	}

	// 2. 取消 handler 与上行流发送上下文。
	s.lifeCancel()
	s.watchWG.Wait()

	// 3. 停止 gRPC 服务（活动流被取消，Uplink Recv 返回后退出）。
	s.mu.Lock()
	gs, lis := s.grpcSrv, s.lis
	s.mu.Unlock()
	if gs != nil {
		gs.Stop()
	}
	if lis != nil {
		_ = lis.Close()
	}
	s.serveWG.Wait()

	streamsDone := make(chan struct{})
	go func() {
		s.streamWG.Wait()
		close(streamsDone)
	}()
	select {
	case <-streamsDone:
	case <-ctx.Done():
		errs = append(errs, fmt.Errorf("logic: 等待上行流退出: %w", ctx.Err()))
	}

	// 4. 等待按 uid 队列中的 handler 退出（上方 lifeCancel 已取消它们）。
	if err := s.exec.Close(ctx); err != nil {
		errs = append(errs, err)
	}

	// 5. 释放注册器（停止租约续期）。
	if s.reg != nil {
		if err := s.reg.Close(); err != nil {
			errs = append(errs, fmt.Errorf("logic: 关闭注册器: %w", err))
		}
	}
	return errors.Join(errs...)
}

// GRPCAddr 返回实际监听的 gRPC 地址（Start 成功后有效）。
func (s *Server) GRPCAddr() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lis == nil {
		return ""
	}
	return s.lis.Addr().String()
}

// InstanceID 返回本 Logic 实例 ID。
func (s *Server) InstanceID() string { return s.id }

// Fatal 在 etcd 注册租约丢失时收到错误（缓冲 1）。
func (s *Server) Fatal() <-chan error { return s.fatal }

func (s *Server) requestTimeout() time.Duration {
	if conf := s.cfg.Get(); conf != nil {
		if d := time.Duration(conf.Logic.RequestTimeout); d > 0 {
			return d
		}
	}
	return defaultRequestTimeout
}
