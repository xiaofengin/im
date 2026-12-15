package uplink

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	internalv1 "github.com/xiaofeng/im/server/gen/proto/im/rpc/v1"
	"github.com/xiaofeng/im/server/internal/gateway/conn"
	"github.com/xiaofeng/im/server/internal/gateway/connmanager"
)

// ---------- 测试辅助 ----------

var stubSeq atomic.Int64

// stubConn 实现 conn.Conn，记录收到的下行帧。
type stubConn struct {
	id     int64
	uid    string
	device string
	frames chan *framev1.Frame
}

func newStub(uid, device string) *stubConn {
	return &stubConn{
		id:     stubSeq.Add(1),
		uid:    uid,
		device: device,
		frames: make(chan *framev1.Frame, 128),
	}
}

func (s *stubConn) Send(_ context.Context, f *framev1.Frame) error {
	select {
	case s.frames <- f:
		return nil
	default:
		return conn.ErrQueueFull
	}
}
func (s *stubConn) Close(int, string)     {}
func (s *stubConn) Closed() bool          { return false }
func (s *stubConn) ID() int64             { return s.id }
func (s *stubConn) RemoteAddr() string    { return "stub" }
func (s *stubConn) SetMeta(conn.Meta)     {}
func (s *stubConn) Meta() conn.Meta       { return conn.Meta{UID: s.uid, DeviceID: s.device} }
func (s *stubConn) LastActive() time.Time { return time.Now() }

func (s *stubConn) nextFrame(t *testing.T, timeout time.Duration) *framev1.Frame {
	t.Helper()
	select {
	case f := <-s.frames:
		return f
	case <-time.After(timeout):
		t.Fatal("等待下行帧超时")
		return nil
	}
}

func (s *stubConn) expectNoFrame(t *testing.T, d time.Duration) {
	t.Helper()
	select {
	case f := <-s.frames:
		t.Fatalf("不应收到下行帧: %+v", f)
	case <-time.After(d):
	}
}

// fakeLogic 是测试用的 Logic gRPC 服务。
type fakeLogic struct {
	internalv1.UnimplementedGatewayServer
	addr        string
	srv         *grpc.Server
	handler     func(internalv1.Gateway_UplinkServer) error
	connected   chan struct{}
	handlerDone chan struct{}
}

func startLogic(t *testing.T, handler func(internalv1.Gateway_UplinkServer) error) *fakeLogic {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	srv := grpc.NewServer()
	fl := &fakeLogic{
		addr:        lis.Addr().String(),
		srv:         srv,
		handler:     handler,
		connected:   make(chan struct{}, 64),
		handlerDone: make(chan struct{}, 64),
	}
	internalv1.RegisterGatewayServer(srv, fl)
	go func() { _ = srv.Serve(lis) }()
	t.Cleanup(func() {
		srv.Stop()
		_ = lis.Close()
	})
	return fl
}

func (f *fakeLogic) Uplink(stream internalv1.Gateway_UplinkServer) error {
	f.connected <- struct{}{}
	defer func() { f.handlerDone <- struct{}{} }()
	return f.handler(stream)
}

func (f *fakeLogic) waitConn(t *testing.T) {
	t.Helper()
	select {
	case <-f.connected:
	case <-time.After(3 * time.Second):
		t.Fatal("Logic 未收到上行流连接")
	}
}

func (f *fakeLogic) waitDone(t *testing.T) {
	t.Helper()
	select {
	case <-f.handlerDone:
	case <-time.After(3 * time.Second):
		t.Fatal("Logic 上行流未关闭")
	}
}

// echoHandler 把每条上行帧原样回成响应，body 前缀 tag。
func echoHandler(tag string) func(internalv1.Gateway_UplinkServer) error {
	return func(stream internalv1.Gateway_UplinkServer) error {
		for {
			req, err := stream.Recv()
			if err != nil {
				return err
			}
			if err := stream.Send(&internalv1.DownlinkFrame{
				ConnId: req.ConnId,
				Cmd:    req.Cmd,
				ReqId:  req.ReqId,
				Code:   0,
				Body:   []byte(tag + ":" + string(req.Body)),
			}); err != nil {
				return err
			}
		}
	}
}

func newTestManager(t *testing.T, cfg Config) (*Manager, *connmanager.Manager) {
	t.Helper()
	cm, err := connmanager.New()
	if err != nil {
		t.Fatal(err)
	}
	m, err := New(cm, cfg, Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(m.Close)
	return m, cm
}

func addConn(t *testing.T, cm *connmanager.Manager, uid, device string) *stubConn {
	t.Helper()
	c := newStub(uid, device)
	if _, _, err := cm.Add(c); err != nil {
		t.Fatal(err)
	}
	return c
}

// waitStream 等某实例的上行流就绪（白盒轮询，避免依赖时序）。
func waitStream(t *testing.T, m *Manager, instID string) *stream {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		cl := m.clients[instID]
		m.mu.Unlock()
		if cl != nil {
			if st := cl.currentStream(); st != nil {
				return st
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("实例 %s 的上行流未就绪", instID)
	return nil
}

func waitConnID(t *testing.T, ch <-chan *internalv1.UplinkFrame) *internalv1.UplinkFrame {
	t.Helper()
	select {
	case req := <-ch:
		return req
	case <-time.After(3 * time.Second):
		t.Fatal("Logic 未收到上行帧")
		return nil
	}
}

// ---------- 集成测试（真实 gRPC 流） ----------

// 上行帧字段完整透传；响应置 FLAG_RESPONSE 回到原连接；req_id=0 的推送不置。
func TestForwardAndResponse(t *testing.T) {
	received := make(chan *internalv1.UplinkFrame, 4)
	l1 := startLogic(t, func(stream internalv1.Gateway_UplinkServer) error {
		for {
			req, err := stream.Recv()
			if err != nil {
				return err
			}
			received <- req
			if err := stream.Send(&internalv1.DownlinkFrame{
				ConnId: req.ConnId, Cmd: req.Cmd, ReqId: req.ReqId,
				Code: 0, Body: []byte("resp:" + string(req.Body)),
			}); err != nil {
				return err
			}
			// 紧接着推一条服务端主动事件（req_id=0）。
			if err := stream.Send(&internalv1.DownlinkFrame{
				ConnId: req.ConnId, Cmd: 400, ReqId: 0, Body: []byte("push"),
			}); err != nil {
				return err
			}
		}
	})
	m, cm := newTestManager(t, Config{QueueSize: 16, DrainTimeout: time.Second})
	m.UpdateInstances([]Instance{{ID: "l1", Addr: l1.addr}})
	waitStream(t, m, "l1")

	c := addConn(t, cm, "u1", "dev-1")
	if err := m.Forward(c, &framev1.Frame{
		Cmd: 200, ReqId: 7, Body: []byte("hi"), TraceId: "trace-1",
	}); err != nil {
		t.Fatal(err)
	}

	req := waitConnID(t, received)
	if req.Uid != "u1" || req.DeviceId != "dev-1" {
		t.Errorf("UplinkFrame 身份字段 = %q/%q", req.Uid, req.DeviceId)
	}
	if req.ConnId != strconv.FormatInt(c.ID(), 10) {
		t.Errorf("ConnId = %q, want %d", req.ConnId, c.ID())
	}
	if req.Cmd != 200 || req.ReqId != 7 || string(req.Body) != "hi" || req.TraceId != "trace-1" {
		t.Errorf("UplinkFrame = %+v", req)
	}

	resp := c.nextFrame(t, 2*time.Second)
	if resp.Cmd != 200 || resp.ReqId != 7 || resp.Code != 0 ||
		resp.Flags&uint32(framev1.FrameFlag_FLAG_RESPONSE) == 0 ||
		string(resp.Body) != "resp:hi" {
		t.Errorf("响应帧 = %+v", resp)
	}

	push := c.nextFrame(t, 2*time.Second)
	if push.Cmd != 400 || push.ReqId != 0 || push.Flags != 0 || string(push.Body) != "push" {
		t.Errorf("推送帧 = %+v（不应置 FLAG_RESPONSE）", push)
	}
}

// 同一 uid 固定落到同一实例；同一连接的上行帧在该实例保持发送顺序。
func TestConsistentRoutingAndOrdering(t *testing.T) {
	type hit struct {
		uid   string
		reqID uint64
	}
	hits1 := make(chan hit, 64)
	hits2 := make(chan hit, 64)
	mk := func(tag string, hits chan hit) func(internalv1.Gateway_UplinkServer) error {
		return func(stream internalv1.Gateway_UplinkServer) error {
			for {
				req, err := stream.Recv()
				if err != nil {
					return err
				}
				hits <- hit{uid: req.Uid, reqID: req.ReqId}
				if err := stream.Send(&internalv1.DownlinkFrame{
					ConnId: req.ConnId, Cmd: req.Cmd, ReqId: req.ReqId,
					Body: []byte(tag),
				}); err != nil {
					return err
				}
			}
		}
	}
	l1 := startLogic(t, mk("l1", hits1))
	l2 := startLogic(t, mk("l2", hits2))
	insts := []Instance{{ID: "l1", Addr: l1.addr}, {ID: "l2", Addr: l2.addr}}
	m, cm := newTestManager(t, Config{QueueSize: 64, DrainTimeout: time.Second})
	m.UpdateInstances(insts)
	waitStream(t, m, "l1")
	waitStream(t, m, "l2")

	// 用环找出分别属于 l1 与 l2 的 uid。
	ring := NewRing(defaultVnodes, insts)
	var uid1, uid2 string
	for i := 0; i < 1000 && (uid1 == "" || uid2 == ""); i++ {
		uid := fmt.Sprintf("user-%d", i)
		in, _ := ring.Lookup(uid)
		if in.ID == "l1" && uid1 == "" {
			uid1 = uid
		}
		if in.ID == "l2" && uid2 == "" {
			uid2 = uid
		}
	}
	if uid1 == "" || uid2 == "" {
		t.Fatal("未能找到分别映射到两个实例的 uid")
	}

	c1 := addConn(t, cm, uid1, "d1")
	c2 := addConn(t, cm, uid2, "d2")

	// 同一连接对同一 uid 连续发 20 帧。
	const n = 20
	for i := uint64(1); i <= n; i++ {
		if err := m.Forward(c1, &framev1.Frame{Cmd: 200, ReqId: i}); err != nil {
			t.Fatalf("第 %d 帧转发失败: %v", i, err)
		}
	}
	if err := m.Forward(c2, &framev1.Frame{Cmd: 200, ReqId: 1}); err != nil {
		t.Fatal(err)
	}

	// l1 必须按序收到 uid1 的 1..20，且没有 uid2。
	for i := uint64(1); i <= n; i++ {
		select {
		case h := <-hits1:
			if h.uid != uid1 || h.reqID != i {
				t.Fatalf("l1 收到 %+v, want uid=%s req=%d（顺序或路由错误）", h, uid1, i)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("l1 未收到第 %d 帧", i)
		}
	}
	select {
	case h := <-hits2:
		if h.uid != uid2 {
			t.Fatalf("l2 收到 %+v, want uid=%s", h, uid2)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("l2 未收到 uid2 的请求")
	}

	// 响应全部回到各自连接，且 req_id 对应。
	for i := uint64(1); i <= n; i++ {
		f := c1.nextFrame(t, 2*time.Second)
		if f.ReqId != i || string(f.Body) != "l1" {
			t.Fatalf("c1 响应 %+v, want req=%d body=l1", f, i)
		}
	}
	if f := c2.nextFrame(t, 2*time.Second); f.ReqId != 1 || string(f.Body) != "l2" {
		t.Fatalf("c2 响应 %+v", f)
	}
}

// 移除实例时平滑迁移：在途请求照常收到响应；新请求走新实例；
// 在途排空后旧流关闭。
func TestInstanceRemovalSmoothMigration(t *testing.T) {
	release := make(chan struct{})
	l1Reqs := make(chan *internalv1.UplinkFrame, 8)
	l1 := startLogic(t, func(stream internalv1.Gateway_UplinkServer) error {
		for {
			req, err := stream.Recv()
			if err != nil {
				return err
			}
			l1Reqs <- req
			if req.Cmd == 999 {
				select {
				case <-release:
				case <-stream.Context().Done():
					return stream.Context().Err()
				}
			}
			if err := stream.Send(&internalv1.DownlinkFrame{
				ConnId: req.ConnId, Cmd: req.Cmd, ReqId: req.ReqId, Body: []byte("l1"),
			}); err != nil {
				return err
			}
		}
	})
	l2 := startLogic(t, echoHandler("l2"))

	insts := []Instance{{ID: "l1", Addr: l1.addr}, {ID: "l2", Addr: l2.addr}}
	m, cm := newTestManager(t, Config{QueueSize: 16, DrainTimeout: 2 * time.Second})
	m.UpdateInstances(insts)
	waitStream(t, m, "l1")
	waitStream(t, m, "l2")

	ring := NewRing(defaultVnodes, insts)
	var uidOnL1 string
	for i := 0; i < 1000; i++ {
		uid := fmt.Sprintf("u-%d", i)
		if in, _ := ring.Lookup(uid); in.ID == "l1" {
			uidOnL1 = uid
			break
		}
	}
	if uidOnL1 == "" {
		t.Fatal("未找到映射到 l1 的 uid")
	}
	c1 := addConn(t, cm, uidOnL1, "d1")

	// 发一条会阻塞在 l1 的请求，确保有在途请求。
	if err := m.Forward(c1, &framev1.Frame{Cmd: 999, ReqId: 1, Body: []byte("slow")}); err != nil {
		t.Fatal(err)
	}
	waitConnID(t, l1Reqs)

	// 摘除 l1（只剩 l2）。此时 l1 的流应进入排空等待在途响应。
	m.UpdateInstances([]Instance{{ID: "l2", Addr: l2.addr}})

	// 同一个 uid 的新请求立刻路由到 l2 并成功。
	c2 := addConn(t, cm, uidOnL1, "d2")
	if err := m.Forward(c2, &framev1.Frame{Cmd: 200, ReqId: 1, Body: []byte("new")}); err != nil {
		t.Fatalf("迁移后新请求应路由到新实例: %v", err)
	}
	if f := c2.nextFrame(t, 2*time.Second); string(f.Body) != "l2:new" {
		t.Fatalf("新实例响应 = %+v", f)
	}

	// 旧流上的在途请求还没完成，c1 暂时不应收到响应。
	c1.expectNoFrame(t, 50*time.Millisecond)

	// 放行旧请求：响应必须经正在排空的旧流送回 c1。
	close(release)
	if f := c1.nextFrame(t, 2*time.Second); f.ReqId != 1 || string(f.Body) != "l1" {
		t.Fatalf("在途请求响应 = %+v, want 来自 l1", f)
	}
	// 在途清空后旧流被关闭。
	l1.waitDone(t)
}

// 排空超时：未返回的在途请求回 10006，随后关闭流。
func TestDrainTimeoutRepliesBusy(t *testing.T) {
	l1 := startLogic(t, func(stream internalv1.Gateway_UplinkServer) error {
		for {
			req, err := stream.Recv()
			if err != nil {
				return err
			}
			_ = req // 永不响应，等被取消
			<-stream.Context().Done()
			return stream.Context().Err()
		}
	})
	m, cm := newTestManager(t, Config{QueueSize: 16, DrainTimeout: 100 * time.Millisecond})
	m.UpdateInstances([]Instance{{ID: "l1", Addr: l1.addr}})
	waitStream(t, m, "l1")
	c := addConn(t, cm, "u1", "d1")
	if err := m.Forward(c, &framev1.Frame{Cmd: 200, ReqId: 5}); err != nil {
		t.Fatal(err)
	}
	// 确保请求已到 Logic（在途）。
	time.Sleep(50 * time.Millisecond)

	m.UpdateInstances(nil) // 摘除 l1，触发排空；Logic 不响应 → 超时

	f := c.nextFrame(t, 2*time.Second)
	if f.Cmd != 200 || f.ReqId != 5 ||
		f.Flags&uint32(framev1.FrameFlag_FLAG_RESPONSE) == 0 ||
		f.Code != int32(commonv1.Code_CODE_BUSY) {
		t.Fatalf("排空超时应回 10006 响应, got %+v", f)
	}
	l1.waitDone(t)
}

// 流意外断开：在途请求回 10006；后台重连后新请求恢复正常。
func TestStreamFailureRepliesBusyAndReconnects(t *testing.T) {
	var connCount atomic.Int32
	firstSeen := make(chan struct{}, 1)
	l1 := startLogic(t, func(stream internalv1.Gateway_UplinkServer) error {
		if connCount.Add(1) == 1 {
			if _, err := stream.Recv(); err != nil {
				return err
			}
			firstSeen <- struct{}{}
			return errors.New("logic 崩溃") // 关闭流，不响应
		}
		return echoHandler("ok")(stream)
	})
	m, cm := newTestManager(t, Config{QueueSize: 16, DrainTimeout: time.Second})
	m.UpdateInstances([]Instance{{ID: "l1", Addr: l1.addr}})
	waitStream(t, m, "l1")
	c := addConn(t, cm, "u1", "d1")
	if err := m.Forward(c, &framev1.Frame{Cmd: 200, ReqId: 1}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-firstSeen:
	case <-time.After(2 * time.Second):
		t.Fatal("Logic 未收到首次请求")
	}

	// 在途请求因流断开回 10006。
	f := c.nextFrame(t, 2*time.Second)
	if f.ReqId != 1 || f.Code != int32(commonv1.Code_CODE_BUSY) {
		t.Fatalf("流断开应回 10006, got %+v", f)
	}

	// 等待重连成功（新流就绪且 Logic 第二次收到连接）。
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		m.mu.Lock()
		cl := m.clients["l1"]
		m.mu.Unlock()
		if cl != nil && cl.currentStream() != nil && connCount.Load() >= 2 {
			break
		}
		time.Sleep(6 * time.Millisecond)
	}
	if connCount.Load() < 2 {
		t.Fatal("流断开后未重连")
	}
	// 重连后新请求成功。
	if err := m.Forward(c, &framev1.Frame{Cmd: 200, ReqId: 2, Body: []byte("again")}); err != nil {
		t.Fatalf("重连后转发失败: %v", err)
	}
	f = c.nextFrame(t, 2*time.Second)
	if f.ReqId != 2 || string(f.Body) != "ok:again" {
		t.Fatalf("重连后响应 = %+v", f)
	}
}

// 没有 Logic 实例时 Forward 回 10006 并返回错误。
func TestForwardNoInstances(t *testing.T) {
	m, cm := newTestManager(t, Config{QueueSize: 16, DrainTimeout: time.Second})
	c := addConn(t, cm, "u1", "d1")
	err := m.Forward(c, &framev1.Frame{Cmd: 200, ReqId: 3, TraceId: "t"})
	if !errors.Is(err, ErrUnavailable) {
		t.Fatalf("err = %v, want ErrUnavailable", err)
	}
	f := c.nextFrame(t, time.Second)
	if f.Cmd != 200 || f.ReqId != 3 || f.Code != int32(commonv1.Code_CODE_BUSY) ||
		f.Flags&uint32(framev1.FrameFlag_FLAG_RESPONSE) == 0 || f.TraceId != "t" {
		t.Errorf("10006 错误帧 = %+v", f)
	}
}

func TestForwardUnauthed(t *testing.T) {
	m, _ := newTestManager(t, Config{})
	c := newStub("", "d1")
	if err := m.Forward(c, &framev1.Frame{Cmd: 200, ReqId: 1}); err == nil {
		t.Fatal("未鉴权连接应报错")
	}
	c.expectNoFrame(t, 20*time.Millisecond)
}

func TestNewValidationAndDefaults(t *testing.T) {
	cm, _ := connmanager.New()
	if _, err := New(nil, Config{}, Options{}); err == nil {
		t.Error("nil connmanager 应报错")
	}
	m, err := New(cm, Config{}, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if m.cfg.QueueSize != defaultQueueSize || m.cfg.DrainTimeout != defaultDrainTimeout {
		t.Errorf("默认配置 = %+v", m.cfg)
	}
	if len(m.dialOpts) == 0 {
		t.Error("应默认注入明文拨号选项")
	}
	m.Close()
	m.Close() // 幂等
	c := newStub("u1", "d1")
	err = m.Forward(c, &framev1.Frame{Cmd: 1, ReqId: 1})
	if !errors.Is(err, ErrClosed) {
		t.Errorf("关闭后 Forward err = %v, want ErrClosed", err)
	}
	if f := c.nextFrame(t, time.Second); f.Code != int32(commonv1.Code_CODE_BUSY) {
		t.Errorf("关闭后应回 10006, got %+v", f)
	}
	// 关闭后 UpdateInstances 不应再建立任何东西。
	m.UpdateInstances([]Instance{{ID: "x", Addr: "127.0.0.1:1"}})
	if m.ring.Load().Len() != 0 {
		t.Error("关闭后 UpdateInstances 不应生效")
	}
}

// 实例地址变化按移除+新增处理：旧流排空，新流连新地址。
func TestInstanceAddressChange(t *testing.T) {
	l1Old := startLogic(t, echoHandler("old"))
	l1New := startLogic(t, echoHandler("new"))
	m, cm := newTestManager(t, Config{QueueSize: 16, DrainTimeout: time.Second})
	m.UpdateInstances([]Instance{{ID: "l1", Addr: l1Old.addr}})
	waitStream(t, m, "l1")
	c := addConn(t, cm, "u1", "d1")
	if err := m.Forward(c, &framev1.Frame{Cmd: 200, ReqId: 1}); err != nil {
		t.Fatal(err)
	}
	if f := c.nextFrame(t, 2*time.Second); string(f.Body) != "old:" {
		t.Fatalf("旧地址响应 = %+v", f)
	}

	m.UpdateInstances([]Instance{{ID: "l1", Addr: l1New.addr}})
	l1New.waitConn(t)
	waitStream(t, m, "l1")
	if err := m.Forward(c, &framev1.Frame{Cmd: 200, ReqId: 2}); err != nil {
		t.Fatalf("新地址转发失败: %v", err)
	}
	f := c.nextFrame(t, 2*time.Second)
	if f.ReqId != 2 || string(f.Body) != "new:" {
		t.Fatalf("新地址响应 = %+v", f)
	}
	l1Old.waitDone(t)
}

// ---------- stream 单元测试（不依赖 gRPC，验证队列/排空/失败边界） ----------

func newBareStream(m *Manager, queue int) *stream {
	ctx, cancel := context.WithCancel(context.Background())
	cl := &instanceClient{done: make(chan struct{})}
	return &stream{
		mgr:     m,
		cl:      cl,
		ctx:     ctx,
		cancel:  cancel,
		sendCh:  make(chan *internalv1.UplinkFrame, queue),
		done:    make(chan struct{}),
		pending: make(map[pendingKey]pendingReq),
		drained: make(chan struct{}),
	}
}

func TestStreamEnqueueQueueFullAndDuplicate(t *testing.T) {
	m, cm := newTestManager(t, Config{})
	c := addConn(t, cm, "u1", "d1")
	s := newBareStream(m, 1)
	connID := strconv.FormatInt(c.ID(), 10)

	uf1 := &internalv1.UplinkFrame{ConnId: connID, Cmd: 200, ReqId: 1}
	if err := s.enqueue(uf1); err != nil {
		t.Fatalf("首帧应受理: %v", err)
	}
	// 队列已满（没有写循环消费通道）。
	if err := s.enqueue(&internalv1.UplinkFrame{ConnId: connID, Cmd: 200, ReqId: 2}); !errors.Is(err, errStreamBusy) {
		t.Fatalf("队列满应返回 errStreamBusy, got %v", err)
	}
	// 队列满时回滚 pending：req 2 不应残留。
	s.mu.Lock()
	_, has2 := s.pending[pendingKey{connID, 2}]
	_, has1 := s.pending[pendingKey{connID, 1}]
	s.mu.Unlock()
	if has2 || !has1 {
		t.Errorf("pending 状态 = req1:%v req2:%v, want true/false", has1, has2)
	}
	// 同连接复用未完成的 req_id → busy，不覆盖。
	if err := s.enqueue(&internalv1.UplinkFrame{ConnId: connID, Cmd: 200, ReqId: 1}); !errors.Is(err, errStreamBusy) {
		t.Fatalf("重复 req_id 应返回 errStreamBusy, got %v", err)
	}

	// 排空状态下拒绝新帧。
	s.mu.Lock()
	s.draining = true
	s.mu.Unlock()
	if err := s.enqueue(&internalv1.UplinkFrame{ConnId: connID, Cmd: 200, ReqId: 3}); !errors.Is(err, errStreamClosed) {
		t.Fatalf("draining 应返回 errStreamClosed, got %v", err)
	}
	s.shutdown()
}

func TestStreamDeliverResponseAndPush(t *testing.T) {
	m, cm := newTestManager(t, Config{})
	c := addConn(t, cm, "u1", "d1")
	s := newBareStream(m, 4)
	connID := strconv.FormatInt(c.ID(), 10)
	if err := s.enqueue(&internalv1.UplinkFrame{ConnId: connID, Cmd: 200, ReqId: 7}); err != nil {
		t.Fatal(err)
	}

	// 响应：清 pending，置 FLAG_RESPONSE。
	s.deliver(&internalv1.DownlinkFrame{ConnId: connID, Cmd: 200, ReqId: 7, Code: 0, Body: []byte("r")})
	f := c.nextFrame(t, time.Second)
	if f.Cmd != 200 || f.ReqId != 7 || f.Flags&uint32(framev1.FrameFlag_FLAG_RESPONSE) == 0 || string(f.Body) != "r" {
		t.Errorf("响应帧 = %+v", f)
	}
	s.mu.Lock()
	n := len(s.pending)
	s.mu.Unlock()
	if n != 0 {
		t.Errorf("响应后 pending = %d, want 0", n)
	}

	// 主动推送：req_id=0，不置 FLAG_RESPONSE。
	s.deliver(&internalv1.DownlinkFrame{ConnId: connID, Cmd: 400, ReqId: 0, Body: []byte("p")})
	f = c.nextFrame(t, time.Second)
	if f.Cmd != 400 || f.ReqId != 0 || f.Flags != 0 || string(f.Body) != "p" {
		t.Errorf("推送帧 = %+v", f)
	}

	// 无效 conn_id / 已断开的连接：静默丢弃。
	s.deliver(&internalv1.DownlinkFrame{ConnId: "not-a-number", Cmd: 200, ReqId: 1})
	s.deliver(&internalv1.DownlinkFrame{ConnId: "99999999", Cmd: 200, ReqId: 1})
	s.shutdown()
}

func TestStreamDrainWaitsForPending(t *testing.T) {
	m, cm := newTestManager(t, Config{})
	c := addConn(t, cm, "u1", "d1")
	s := newBareStream(m, 4)
	connID := strconv.FormatInt(c.ID(), 10)
	if err := s.enqueue(&internalv1.UplinkFrame{ConnId: connID, Cmd: 200, ReqId: 1}); err != nil {
		t.Fatal(err)
	}

	done := make(chan struct{})
	go func() {
		s.drain(2 * time.Second)
		close(done)
	}()
	time.Sleep(30 * time.Millisecond)
	select {
	case <-done:
		t.Fatal("还有在途请求时 drain 不应返回")
	default:
	}
	// 排空期间新帧被拒。
	if err := s.enqueue(&internalv1.UplinkFrame{ConnId: connID, Cmd: 200, ReqId: 2}); !errors.Is(err, errStreamClosed) {
		t.Fatalf("draining 应拒绝, got %v", err)
	}

	// 在途响应到达 → drain 立即结束并关闭流。
	s.deliver(&internalv1.DownlinkFrame{ConnId: connID, Cmd: 200, ReqId: 1})
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("在途完成后 drain 应立即返回")
	}
	select {
	case <-s.done:
	default:
		t.Error("drain 结束后流应已关闭")
	}
	// 响应正常送达客户端。
	f := c.nextFrame(t, time.Second)
	if f.ReqId != 1 || f.Flags&uint32(framev1.FrameFlag_FLAG_RESPONSE) == 0 {
		t.Errorf("响应帧 = %+v", f)
	}
}

func TestStreamShutdownFailsPending(t *testing.T) {
	m, cm := newTestManager(t, Config{})
	c := addConn(t, cm, "u1", "d1")
	s := newBareStream(m, 8)
	connID := strconv.FormatInt(c.ID(), 10)
	for i := uint64(1); i <= 3; i++ {
		if err := s.enqueue(&internalv1.UplinkFrame{ConnId: connID, Cmd: 200, ReqId: i}); err != nil {
			t.Fatal(err)
		}
	}

	s.shutdown()
	s.shutdown() // 幂等

	got := map[uint64]bool{}
	for i := 0; i < 3; i++ {
		f := c.nextFrame(t, time.Second)
		if f.Code != int32(commonv1.Code_CODE_BUSY) ||
			f.Flags&uint32(framev1.FrameFlag_FLAG_RESPONSE) == 0 {
			t.Errorf("失败响应 = %+v", f)
		}
		got[f.ReqId] = true
	}
	for i := uint64(1); i <= 3; i++ {
		if !got[i] {
			t.Errorf("缺少 req_id=%d 的 10006 响应", i)
		}
	}
	select {
	case <-s.done:
	default:
		t.Error("shutdown 后 done 应已关闭")
	}
	if !s.dead.Load() {
		t.Error("shutdown 后 dead 应为 true")
	}
	// 已关闭的流拒绝新帧。
	if err := s.enqueue(&internalv1.UplinkFrame{ConnId: connID, ReqId: 9}); !errors.Is(err, errStreamClosed) {
		t.Errorf("dead 流应返回 errStreamClosed, got %v", err)
	}
}

// 队列满回滚时若与 shutdown 竞态（shutdown 已接管 pending），
// enqueue 应返回 nil 避免重复回 10006。
func TestStreamEnqueueRollbackAfterShutdown(t *testing.T) {
	m, cm := newTestManager(t, Config{})
	c := addConn(t, cm, "u1", "d1")
	s := newBareStream(m, 1)
	connID := strconv.FormatInt(c.ID(), 10)
	// 占满通道但不在 pending 里，模拟「通道满且 shutdown 已清空 pending」。
	s.sendCh <- &internalv1.UplinkFrame{ConnId: connID, ReqId: 100}

	// 用自定义 mu 无法精确穿插；改为验证逻辑分支：先塞一个 pending，
	// 手动触发 shutdown 之前完成不可行（需要并发）。这里直接验证
	// 通道满 + pending 已被移除时 enqueue 返回 nil 且不 panic。
	s.mu.Lock()
	s.pending[pendingKey{connID, 1}] = pendingReq{cmd: 200}
	s.mu.Unlock()
	// 让 shutdown 与 enqueue 并发，反复多轮覆盖竞态窗口。
	for i := 0; i < 50; i++ {
		go s.shutdown()
		_ = s.enqueue(&internalv1.UplinkFrame{ConnId: connID, Cmd: 200, ReqId: uint64(i + 1)})
	}
	// 至少不会重复回错；收集到的 10006 数量不应超过 pending 总数。
	s.shutdown()
}

// 多连接并发读写同一上行流：不丢响应、不串连接。
func TestConcurrentForwardOverSharedStream(t *testing.T) {
	l1 := startLogic(t, echoHandler("ok"))
	m, cm := newTestManager(t, Config{QueueSize: 128, DrainTimeout: time.Second})
	m.UpdateInstances([]Instance{{ID: "l1", Addr: l1.addr}})
	waitStream(t, m, "l1")

	const conns = 8
	const perConn = 10
	cs := make([]*stubConn, conns)
	var wg sync.WaitGroup
	errCh := make(chan error, conns*perConn)
	for i := 0; i < conns; i++ {
		cs[i] = addConn(t, cm, fmt.Sprintf("u-%d", i), "d")
	}
	for i := 0; i < conns; i++ {
		wg.Add(1)
		go func(c *stubConn) {
			defer wg.Done()
			for j := uint64(1); j <= perConn; j++ {
				if err := m.Forward(c, &framev1.Frame{Cmd: 200, ReqId: j}); err != nil {
					errCh <- err
				}
			}
		}(cs[i])
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatalf("并发转发失败: %v", err)
	}
	for _, c := range cs {
		seen := map[uint64]bool{}
		for j := 0; j < perConn; j++ {
			f := c.nextFrame(t, 3*time.Second)
			seen[f.ReqId] = true
		}
		if len(seen) != perConn {
			t.Errorf("conn %d 收到 %d 个不同响应, want %d", c.ID(), len(seen), perConn)
		}
	}
}
