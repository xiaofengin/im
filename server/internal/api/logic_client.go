package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"hash/fnv"
	"log/slog"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	internalv1 "github.com/xiaofeng/im/server/gen/proto/im/rpc/v1"
	"github.com/xiaofeng/im/server/internal/discovery"
	"github.com/xiaofeng/im/server/pkg/errs"
)

// LogicCaller 抽象 API 角色到 Logic 处理器的调用能力，便于 handler 单测替换。
type LogicCaller interface {
	Call(ctx context.Context, uid, role string, cmd framev1.Cmd, req, resp proto.Message) error
}

// LogicClientOptions 配置 LogicClient。
type LogicClientOptions struct {
	// Addrs 是直连 Logic 地址列表；非空时优先于 Directory。
	Addrs []string
	// Directory 是 etcd 服务发现快照（Watch ServiceLogic 更新）；Addrs 为空时使用。
	Directory *discovery.Directory
	// Logger 可为 nil。
	Logger *slog.Logger
	// DialOptions 可覆盖默认 gRPC 拨号参数（测试注入 bufconn 等）。
	DialOptions []grpc.DialOption
}

// LogicClient 通过 Logic 的 Uplink 双向流调用业务处理器，复用与 WS 完全相同的处理器与权限上下文。
type LogicClient struct {
	staticAddrs []string
	dir         *discovery.Directory
	log         *slog.Logger
	dialOpts    []grpc.DialOption

	mu      sync.Mutex
	streams map[string]*logicUplinkStream
	closed  bool
}

func NewLogicClient(opts LogicClientOptions) *LogicClient {
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	dialOpts := opts.DialOptions
	if len(dialOpts) == 0 {
		dialOpts = []grpc.DialOption{grpc.WithTransportCredentials(insecure.NewCredentials())}
	}
	addrs := append([]string(nil), opts.Addrs...)
	sort.Strings(addrs)
	return &LogicClient{
		staticAddrs: addrs,
		dir:         opts.Directory,
		log:         log,
		dialOpts:    dialOpts,
		streams:     make(map[string]*logicUplinkStream),
	}
}

// Call 发送一条请求并按 req_id 等待响应。非 0 业务码转为 *errs.Error。
// 当连接在请求发出前不可用（流未建立/已关闭）时，自动尝试下一台 Logic 实例。
func (c *LogicClient) Call(ctx context.Context, uid, role string, cmd framev1.Cmd, req, resp proto.Message) error {
	if uid == "" {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 不能为空")
	}
	body, err := proto.Marshal(req)
	if err != nil {
		return errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求序列化失败")
	}
	addrs := c.addresses()
	if len(addrs) == 0 {
		return errs.Wrap(errors.New("api: 无可用 Logic 实例"), commonv1.Code_CODE_BUSY, "")
	}
	start := 0
	if uid != "" {
		h := fnv.New32a()
		_, _ = h.Write([]byte(uid))
		start = int(h.Sum32() % uint32(len(addrs)))
	}
	var lastErr error
	for i := 0; i < len(addrs); i++ {
		addr := addrs[(start+i)%len(addrs)]
		st, sErr := c.streamFor(ctx, addr)
		if sErr != nil {
			lastErr = sErr
			continue
		}
		df, cErr := st.call(ctx, &internalv1.UplinkFrame{
			Uid:      uid,
			Cmd:      uint32(cmd),
			Body:     body,
			Role:     role,
			TraceId:  newTraceID(),
			DeviceId: "",
		})
		if cErr != nil {
			if errors.Is(cErr, context.Canceled) || errors.Is(cErr, context.DeadlineExceeded) {
				return errs.From(cErr)
			}
			lastErr = cErr
			continue
		}
		if df.GetCode() != 0 {
			return errs.New(commonv1.Code(df.GetCode()), df.GetMsg())
		}
		if resp != nil && len(df.GetBody()) > 0 {
			if err := proto.Unmarshal(df.GetBody(), resp); err != nil {
				return errs.Wrap(err, commonv1.Code_CODE_INTERNAL_ERROR, "响应解析失败")
			}
		}
		return nil
	}
	if lastErr != nil {
		return errs.Wrap(lastErr, commonv1.Code_CODE_BUSY, "")
	}
	return errs.Wrap(errors.New("api: 所有 Logic 实例均不可用"), commonv1.Code_CODE_BUSY, "")
}

func (c *LogicClient) addresses() []string {
	if len(c.staticAddrs) > 0 {
		return append([]string(nil), c.staticAddrs...)
	}
	if c.dir == nil {
		return nil
	}
	insts := c.dir.Instances(discovery.ServiceLogic)
	out := make([]string, 0, len(insts))
	for _, inst := range insts {
		if inst.Addr != "" {
			out = append(out, inst.Addr)
		}
	}
	sort.Strings(out)
	return out
}

func (c *LogicClient) streamFor(ctx context.Context, addr string) (*logicUplinkStream, error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, errors.New("api: LogicClient 已关闭")
	}
	if st, ok := c.streams[addr]; ok && !st.isClosed() {
		c.mu.Unlock()
		return st, nil
	}
	conn, err := grpc.NewClient(addr, c.dialOpts...)
	if err != nil {
		c.mu.Unlock()
		return nil, err
	}
	st, err := newLogicUplinkStream(conn)
	if err != nil {
		c.mu.Unlock()
		return nil, err
	}
	c.streams[addr] = st
	c.mu.Unlock()

	go st.run()
	return st, nil
}

// Close 关闭所有底层 gRPC 连接与上行流。可重复调用。
func (c *LogicClient) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	streams := make([]*logicUplinkStream, 0, len(c.streams))
	for addr, st := range c.streams {
		streams = append(streams, st)
		delete(c.streams, addr)
	}
	c.mu.Unlock()
	for _, st := range streams {
		st.close()
	}
	return nil
}

type logicUplinkStream struct {
	conn   *grpc.ClientConn
	grpc   internalv1.Gateway_UplinkClient
	cancel context.CancelFunc
	connID string

	sendMu sync.Mutex
	seq    atomic.Uint64

	mu        sync.Mutex
	pending   map[uint64]chan *internalv1.DownlinkFrame
	closed    bool
	closeOnce sync.Once
	done      chan struct{}
}

func newLogicUplinkStream(conn *grpc.ClientConn) (*logicUplinkStream, error) {
	lifeCtx, cancel := context.WithCancel(context.Background())
	type openResult struct {
		stream internalv1.Gateway_UplinkClient
		err    error
	}
	resCh := make(chan openResult, 1)
	go func() {
		st, err := internalv1.NewGatewayClient(conn).Uplink(lifeCtx, grpc.WaitForReady(true))
		resCh <- openResult{stream: st, err: err}
	}()
	var grpcStream internalv1.Gateway_UplinkClient
	select {
	case res := <-resCh:
		if res.err != nil {
			cancel()
			_ = conn.Close()
			return nil, res.err
		}
		grpcStream = res.stream
	case <-time.After(3 * time.Second):
		cancel()
		_ = conn.Close()
		return nil, errors.New("api: 连接 Logic 超时")
	}
	s := &logicUplinkStream{
		conn:    conn,
		grpc:    grpcStream,
		cancel:  cancel,
		connID:  "api-" + randomHex(8),
		pending: make(map[uint64]chan *internalv1.DownlinkFrame),
		done:    make(chan struct{}),
	}
	return s, nil
}

var errLogicStreamClosed = errors.New("api: Logic 上行流已关闭")

func (s *logicUplinkStream) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}

func (s *logicUplinkStream) run() {
	go s.recvLoop()
	<-s.done
}

func (s *logicUplinkStream) recvLoop() {
	defer s.shutdown()
	for {
		df, err := s.grpc.Recv()
		if err != nil {
			return
		}
		s.mu.Lock()
		ch, ok := s.pending[df.GetReqId()]
		if ok {
			delete(s.pending, df.GetReqId())
		}
		s.mu.Unlock()
		if ok {
			ch <- df
		}
	}
}

func (s *logicUplinkStream) call(ctx context.Context, uf *internalv1.UplinkFrame) (*internalv1.DownlinkFrame, error) {
	id := s.seq.Add(1)
	uf.ReqId = id
	uf.ConnId = s.connID
	ch := make(chan *internalv1.DownlinkFrame, 1)

	s.mu.Lock()
	if s.closed {
		s.mu.Unlock()
		return nil, errLogicStreamClosed
	}
	s.pending[id] = ch
	s.mu.Unlock()

	s.sendMu.Lock()
	err := s.grpc.Send(uf)
	s.sendMu.Unlock()
	if err != nil {
		s.removePending(id)
		s.shutdown()
		return nil, errLogicStreamClosed
	}

	select {
	case df, ok := <-ch:
		if !ok {
			return nil, errLogicStreamClosed
		}
		return df, nil
	case <-ctx.Done():
		s.removePending(id)
		return nil, ctx.Err()
	case <-s.done:
		s.removePending(id)
		return nil, errLogicStreamClosed
	}
}

func (s *logicUplinkStream) removePending(id uint64) {
	s.mu.Lock()
	delete(s.pending, id)
	s.mu.Unlock()
}

func (s *logicUplinkStream) shutdown() {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		pending := make([]chan *internalv1.DownlinkFrame, 0, len(s.pending))
		for id, ch := range s.pending {
			pending = append(pending, ch)
			delete(s.pending, id)
		}
		s.mu.Unlock()
		for _, ch := range pending {
			close(ch)
		}
		s.cancel()
		_ = s.conn.Close()
		close(s.done)
	})
}

func (s *logicUplinkStream) close() { s.shutdown() }

func newTraceID() string { return randomHex(16) }

func randomHex(n int) string {
	b := make([]byte, n)
	if _, err := rand.Read(b); err != nil {
		return time.Now().Format("150405.000000000")
	}
	return hex.EncodeToString(b)
}
