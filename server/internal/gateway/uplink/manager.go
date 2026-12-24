// Package uplink 实现网关到 Logic 的上行转发（docs/PLAN.md P2-8）。
//
// # 拓扑
//
// 每个 Logic 实例一条长连接 gRPC 双向流（Uplink）：网关把所有归属该
// 实例的用户请求复用在这条流上（帧里带 conn_id / req_id 用于解复用），
// Logic 的响应与推送沿同一条流返回。不为每个用户或每条连接建流。
//
// 同一 uid 的请求始终落到同一个 Logic 实例（一致性哈希环），并沿同一条
// gRPC 流按序发送，因此同一用户的请求在 Logic 侧保持到达顺序。
//
// # 实例变化（平滑迁移）
//
// UpdateInstances 来自服务发现（P2-10 etcd watch）：
//   - 新增实例：构建新环，新流在后台建立；在此期间发往它的请求回 10006；
//   - 移除实例/地址变化：环形立即切换，新请求不再发往旧实例；旧流进入
//     排空（draining）状态——不再接受新帧，等待已发出的在途请求收完响应
//     （最多 DrainTimeout），再关闭流。在途请求的响应照常回到客户端。
//
// 流意外断开（Logic 重启/网络故障）：在途请求统一回 10006（服务繁忙），
// 后台按指数退避重连并重建流；期间新请求同样回 10006，不阻塞读循环。
//
// # Forward 的错误约定
//
// Forward 失败时已经给客户端回了 10006 错误帧，调用方只需记录日志，
// 不要把返回的 error 抛给 conn 读循环（那会变成 4007 关闭连接）。
package uplink

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	internalv1 "github.com/xiaofeng/im/server/gen/proto/im/rpc/v1"
	"github.com/xiaofeng/im/server/internal/gateway/conn"
	"github.com/xiaofeng/im/server/internal/gateway/connmanager"
)

const (
	defaultQueueSize    = 1024
	defaultDrainTimeout = 5 * time.Second
	initialBackoff      = 100 * time.Millisecond
	maxBackoff          = 5 * time.Second
)

// 对外错误。
var (
	// ErrUnavailable 表示当前没有可用的 Logic 上行通道（无实例、流未建立
	// 或实例已摘除）。
	ErrUnavailable = errors.New("uplink: 没有可用的 Logic 上行通道")
	// ErrClosed 表示 Manager 已关闭。
	ErrClosed = errors.New("uplink: 已关闭")
)

// 内部错误（用于 Forward 的重试与分支判断）。
var (
	errInstanceGone = errors.New("uplink: 实例已不在当前实例表")
	errStreamClosed = errors.New("uplink: 上行流不可用")
	errStreamBusy   = errors.New("uplink: 上行发送队列已满")
)

// Config 是上行转发配置。
type Config struct {
	// QueueSize 是每个 Logic 实例的发送队列深度；满则拒绝新帧（10006）。默认 1024。
	QueueSize int
	// DrainTimeout 是实例摘除后等待在途请求完成的最长时间。默认 5s。
	DrainTimeout time.Duration
}

// Options 是 New 的可选参数。
type Options struct {
	// Logger 可为 nil。
	Logger *slog.Logger
	// DialOptions 是 gRPC 拨号选项；为空时默认明文（集群内网）。
	DialOptions []grpc.DialOption
}

// Manager 管理到所有 Logic 实例的上行流，并把客户端帧路由给对应实例。
type Manager struct {
	conns    *connmanager.Manager
	cfg      Config
	log      *slog.Logger
	dialOpts []grpc.DialOption

	ring atomic.Pointer[Ring]

	mu      sync.Mutex
	closed  bool
	clients map[string]*instanceClient
	// drainWG 跟踪 UpdateInstances 触发的后台排空任务，Close 时等待。
	drainWG sync.WaitGroup
}

// New 创建 Manager。conns 不能为 nil。
func New(conns *connmanager.Manager, cfg Config, opts Options) (*Manager, error) {
	if conns == nil {
		return nil, errors.New("uplink: connmanager 不能为 nil")
	}
	if cfg.QueueSize <= 0 {
		cfg.QueueSize = defaultQueueSize
	}
	if cfg.DrainTimeout <= 0 {
		cfg.DrainTimeout = defaultDrainTimeout
	}
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	dialOpts := opts.DialOptions
	if len(dialOpts) == 0 {
		dialOpts = []grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}
	}
	return &Manager{
		conns:    conns,
		cfg:      cfg,
		log:      log,
		dialOpts: dialOpts,
		clients:  make(map[string]*instanceClient),
	}, nil
}

// UpdateInstances 替换当前的 Logic 实例集合（通常来自 etcd 服务发现）。
// 可并发调用，不阻塞在旧实例的排空上。
func (m *Manager) UpdateInstances(instances []Instance) {
	r := NewRing(defaultVnodes, instances)

	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	next := make(map[string]*instanceClient, len(r.insts))
	for _, in := range r.Instances() {
		if cl, ok := m.clients[in.ID]; ok && cl.inst.Addr == in.Addr {
			next[in.ID] = cl // 未变化：复用现有客户端与流
			continue
		}
		cl := newInstanceClient(m, in)
		next[in.ID] = cl
		cl.start() // 在锁内启动，保证 Close 能观察到已启动的客户端
	}
	var removed []*instanceClient
	for id, cl := range m.clients {
		if next[id] != cl {
			removed = append(removed, cl)
		}
	}
	m.clients = next
	m.ring.Store(r)
	if len(removed) > 0 {
		m.drainWG.Add(len(removed))
	}
	m.mu.Unlock()

	for _, cl := range removed {
		go func(cl *instanceClient) {
			defer m.drainWG.Done()
			cl.stopGraceful(m.cfg.DrainTimeout)
		}(cl)
	}
}

// Close 停止接收新请求，排空所有在途请求（最多 DrainTimeout）并关闭
// 所有到 Logic 的连接。可重复调用。
func (m *Manager) Close() {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	m.closed = true
	clients := make([]*instanceClient, 0, len(m.clients))
	for _, cl := range m.clients {
		clients = append(clients, cl)
	}
	m.clients = nil
	m.mu.Unlock()

	var wg sync.WaitGroup
	for _, cl := range clients {
		wg.Add(1)
		go func(cl *instanceClient) {
			defer wg.Done()
			cl.stopGraceful(m.cfg.DrainTimeout)
		}(cl)
	}
	wg.Wait()
	m.drainWG.Wait()
}

// Forward 把一条已鉴权连接的业务帧转发给该 uid 所属的 Logic 实例。
//
// 失败（无可用实例、发送队列满、流正在重连）时已经给客户端回了 10006
// 错误帧，返回的 error 只用于日志/指标，不要抛给读循环。
// 返回 nil 不代表 Logic 一定成功，只代表帧已受理；业务结果由 Logic
// 的 DownlinkFrame 响应送回。
func (m *Manager) Forward(c conn.Conn, f *framev1.Frame) error {
	meta := c.Meta()
	if meta.UID == "" {
		return errors.New("uplink: 连接未鉴权，不能上行转发")
	}
	uf := &internalv1.UplinkFrame{
		Uid:      meta.UID,
		DeviceId: meta.DeviceID,
		ConnId:   strconv.FormatInt(c.ID(), 10),
		Cmd:      f.Cmd,
		ReqId:    f.ReqId,
		Body:     f.Body,
		TraceId:  f.TraceId,
		Role:     meta.Extra["role"],
	}

	m.mu.Lock()
	closed := m.closed
	m.mu.Unlock()
	if closed {
		m.replyBusy(c, f)
		return fmt.Errorf("uplink: uid=%s cmd=%d: %w", meta.UID, f.Cmd, ErrClosed)
	}

	var lastErr error
	for attempt := 0; attempt < 2; attempt++ {
		r := m.ring.Load()
		if r.Len() == 0 {
			lastErr = ErrUnavailable
			break
		}
		inst, ok := r.Lookup(meta.UID)
		if !ok {
			lastErr = ErrUnavailable
			break
		}
		cl, err := m.client(inst)
		if errors.Is(err, errInstanceGone) {
			// 环形快照过期（刚发生实例变更），重读最新环形再试一次。
			lastErr = err
			continue
		}
		if err != nil {
			lastErr = err
			break
		}
		st := cl.currentStream()
		if st == nil {
			lastErr = ErrUnavailable
			break
		}
		err = st.enqueue(uf)
		if err == nil {
			return nil
		}
		if errors.Is(err, errStreamClosed) {
			lastErr = err
			continue
		}
		lastErr = err
		break
	}

	m.replyBusy(c, f)
	m.log.Debug("上行转发失败",
		"conn", c.ID(), "uid", meta.UID, "cmd", f.Cmd, "err", lastErr)
	return fmt.Errorf("uplink: uid=%s cmd=%d: %w", meta.UID, f.Cmd, lastErr)
}

// client 按实例快照查找当前客户端。实例已变更/摘除时返回 errInstanceGone。
func (m *Manager) client(inst Instance) (*instanceClient, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closed {
		return nil, ErrClosed
	}
	cl, ok := m.clients[inst.ID]
	if !ok || cl.inst.Addr != inst.Addr {
		return nil, errInstanceGone
	}
	return cl, nil
}

// replyBusy 给客户端回 10006（服务繁忙）。
func (m *Manager) replyBusy(c conn.Conn, f *framev1.Frame) {
	_ = c.Send(context.Background(), &framev1.Frame{
		Cmd:     f.Cmd,
		ReqId:   f.ReqId,
		Flags:   uint32(framev1.FrameFlag_FLAG_RESPONSE),
		Code:    int32(commonv1.Code_CODE_BUSY),
		Msg:     "服务繁忙，请稍后重试",
		TraceId: f.TraceId,
	})
}

// instanceClient 管理到一个 Logic 实例的连接与上行流，并在流断开后
// 自动重连（指数退避）。每个实例有独立 goroutine，不做跨实例共享。
type instanceClient struct {
	mgr    *Manager
	inst   Instance
	ctx    context.Context
	cancel context.CancelFunc
	cc     *grpc.ClientConn
	done   chan struct{}

	mu      sync.Mutex
	stopped bool
	stream  *stream
}

func newInstanceClient(m *Manager, inst Instance) *instanceClient {
	ctx, cancel := context.WithCancel(context.Background())
	return &instanceClient{
		mgr:    m,
		inst:   inst,
		ctx:    ctx,
		cancel: cancel,
		done:   make(chan struct{}),
	}
}

// start 创建 gRPC 客户端并启动建流/重连循环。调用方持有 Manager.mu。
func (cl *instanceClient) start() {
	cc, err := grpc.NewClient(cl.inst.Addr, cl.mgr.dialOpts...)
	if err != nil {
		cl.mgr.log.Error("创建 Logic 客户端连接失败",
			"instance", cl.inst.ID, "addr", cl.inst.Addr, "err", err)
		close(cl.done)
		return
	}
	cl.cc = cc
	go cl.run()
}

// run 维持一条到该实例的上行流：建立 → 等它结束 → 退避重连。
func (cl *instanceClient) run() {
	defer close(cl.done)
	backoff := initialBackoff
	for {
		if cl.isStopped() {
			return
		}
		st, err := cl.mgr.newStream(cl)
		if err != nil {
			if cl.isStopped() {
				return
			}
			cl.mgr.log.Warn("打开 Logic 上行流失败，稍后重试",
				"instance", cl.inst.ID, "addr", cl.inst.Addr, "err", err)
			if !sleepCtx(cl.ctx, backoff) {
				return
			}
			backoff = min(backoff*2, maxBackoff)
			continue
		}
		backoff = initialBackoff
		if !cl.setStream(st) {
			st.shutdown() // 已被停止：不发布新流
			return
		}
		<-st.done
		cl.clearStream(st)
		if cl.isStopped() {
			return
		}
		if !sleepCtx(cl.ctx, backoff) {
			return
		}
		backoff = min(backoff*2, maxBackoff)
	}
}

// newStream 打开一条 gRPC 上行双向流并启动读写循环。
func (m *Manager) newStream(cl *instanceClient) (*stream, error) {
	ctx, cancel := context.WithCancel(cl.ctx)
	grpcStream, err := internalv1.NewGatewayClient(cl.cc).Uplink(ctx)
	if err != nil {
		cancel()
		return nil, err
	}
	s := &stream{
		mgr:     m,
		cl:      cl,
		ctx:     ctx,
		cancel:  cancel,
		grpc:    grpcStream,
		sendCh:  make(chan *internalv1.UplinkFrame, m.cfg.QueueSize),
		done:    make(chan struct{}),
		pending: make(map[pendingKey]pendingReq),
		drained: make(chan struct{}),
	}
	go s.writeLoop()
	go s.readLoop()
	return s, nil
}

func (cl *instanceClient) setStream(st *stream) bool {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	if cl.stopped {
		return false
	}
	cl.stream = st
	return true
}

func (cl *instanceClient) clearStream(st *stream) {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	if cl.stream == st {
		cl.stream = nil
	}
}

func (cl *instanceClient) currentStream() *stream {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	if cl.stopped || cl.stream == nil || cl.stream.dead.Load() {
		return nil
	}
	return cl.stream
}

func (cl *instanceClient) isStopped() bool {
	cl.mu.Lock()
	defer cl.mu.Unlock()
	return cl.stopped
}

// stopGraceful 停止客户端：先排空当前流（等在途响应，最多 timeout），
// 再停止重连循环并关闭 gRPC 连接。幂等。
func (cl *instanceClient) stopGraceful(timeout time.Duration) {
	cl.mu.Lock()
	if cl.stopped {
		cl.mu.Unlock()
		return
	}
	cl.stopped = true
	st := cl.stream
	cl.mu.Unlock()

	if st != nil {
		// 排空期间 cl.ctx 仍存活（流上下文派生自它），不能先 cancel。
		st.drain(timeout)
	}
	cl.cancel()
	<-cl.done
	if cl.cc != nil {
		_ = cl.cc.Close()
	}
}

// sleepCtx 休眠 d 或直到 ctx 取消，返回是否正常睡完。
func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
