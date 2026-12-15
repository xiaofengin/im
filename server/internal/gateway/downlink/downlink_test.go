package downlink_test

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	internalv1 "github.com/xiaofeng/im/server/gen/proto/im/rpc/v1"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/gateway/conn"
	"github.com/xiaofeng/im/server/internal/gateway/connmanager"
	"github.com/xiaofeng/im/server/internal/gateway/downlink"
	"github.com/xiaofeng/im/server/internal/gateway/route"
)

// ---------- 测试辅助 ----------

type staticConfig struct{ cfg *config.Config }

func (s staticConfig) Get() *config.Config { return s.cfg }

func defaultConfig() staticConfig {
	return staticConfig{cfg: config.Default()}
}

var stubSeq atomic.Int64

// stubConn 实现 conn.Conn，记录 Send/Close 的调用顺序。
type stubConn struct {
	id     int64
	mu     sync.Mutex
	meta   conn.Meta
	frames []*framev1.Frame
	failed []error
	closed bool
	code   int
	reason string
	// failSend 非 nil 时 Send 返回该错误（模拟已关闭/队列满）。
	failSend error
}

func newStub(uid, device string, platform commonv1.Platform) *stubConn {
	return &stubConn{
		id:   stubSeq.Add(1),
		meta: conn.Meta{UID: uid, DeviceID: device, Platform: int32(platform)},
	}
}

func (s *stubConn) Send(_ context.Context, f *framev1.Frame) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		// 关闭后仍收到 Send 说明调用顺序错误（必须先通知后关闭）。
		s.failed = append(s.failed, conn.ErrClosed)
		return conn.ErrClosed
	}
	if s.failSend != nil {
		s.failed = append(s.failed, s.failSend)
		return s.failSend
	}
	s.frames = append(s.frames, f)
	return nil
}
func (s *stubConn) Close(code int, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	s.code = code
	s.reason = reason
}
func (s *stubConn) Closed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}
func (s *stubConn) CloseResult() (bool, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed, s.code
}
func (s *stubConn) Frames() []*framev1.Frame {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]*framev1.Frame(nil), s.frames...)
}
func (s *stubConn) FailedSends() []error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]error(nil), s.failed...)
}
func (s *stubConn) ID() int64             { return s.id }
func (s *stubConn) RemoteAddr() string    { return "stub" }
func (s *stubConn) SetMeta(m conn.Meta)   { s.mu.Lock(); s.meta = m; s.mu.Unlock() }
func (s *stubConn) Meta() conn.Meta       { s.mu.Lock(); defer s.mu.Unlock(); return s.meta }
func (s *stubConn) LastActive() time.Time { return time.Now() }

func setup(t *testing.T) (*downlink.Server, *connmanager.Manager) {
	t.Helper()
	cm, err := connmanager.New()
	if err != nil {
		t.Fatal(err)
	}
	srv, err := downlink.New(cm, defaultConfig(), downlink.Options{
		Now: func() time.Time { return time.UnixMilli(1_700_000_000_000) },
	})
	if err != nil {
		t.Fatal(err)
	}
	return srv, cm
}

func add(t *testing.T, cm *connmanager.Manager, c *stubConn) *stubConn {
	t.Helper()
	if _, _, err := cm.Add(c); err != nil {
		t.Fatal(err)
	}
	return c
}

func testEvents() *eventv1.EventPush {
	return &eventv1.EventPush{Events: []*eventv1.Event{
		{Type: 101, Cid: "c1", ChannelSeq: 5, CreatedAt: 123},
		{Type: 102, Cid: "c1", ChannelSeq: 6, OperatorUid: "u1"},
	}}
}

func mustEqualEvents(t *testing.T, body []byte, want *eventv1.EventPush) {
	t.Helper()
	var got eventv1.EventPush
	if err := proto.Unmarshal(body, &got); err != nil {
		t.Fatalf("事件 body 解码失败: %v", err)
	}
	if !proto.Equal(&got, want) {
		t.Errorf("事件内容 = %+v, want %+v", &got, want)
	}
}

// ---------- Push ----------

func TestPushTargets(t *testing.T) {
	srv, cm := setup(t)
	u1d1 := add(t, cm, newStub("u1", "d1", commonv1.Platform_PLATFORM_IOS))
	u1d2 := add(t, cm, newStub("u1", "d2", commonv1.Platform_PLATFORM_MACOS))
	u2d1 := add(t, cm, newStub("u2", "d1", commonv1.Platform_PLATFORM_ANDROID))
	ev := testEvents()
	ctx := context.Background()

	// 指定 uid + device_id：只投递到该设备。
	resp, err := srv.Push(ctx, &internalv1.PushReq{
		Targets: []*internalv1.PushTarget{{Uid: "u1", DeviceId: "d1"}},
		Events:  ev,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Delivered != 1 {
		t.Errorf("Delivered = %d, want 1", resp.Delivered)
	}
	frames := u1d1.Frames()
	if len(frames) != 1 {
		t.Fatalf("d1 收到 %d 帧, want 1", len(frames))
	}
	f := frames[0]
	if f.Cmd != uint32(framev1.Cmd_CMD_EVENT_PUSH) || f.ReqId != 0 || f.Flags != 0 || f.Code != 0 {
		t.Errorf("推送帧头 = %+v", f)
	}
	mustEqualEvents(t, f.Body, ev)
	if len(u1d2.Frames()) != 0 || len(u2d1.Frames()) != 0 {
		t.Error("非目标设备不应收到推送")
	}

	// device_id 为空：该用户全部设备。
	resp, err = srv.Push(ctx, &internalv1.PushReq{
		Targets: []*internalv1.PushTarget{{Uid: "u1"}},
		Events:  ev,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Delivered != 2 {
		t.Errorf("Delivered = %d, want 2", resp.Delivered)
	}
	// d1 先前已收到一次定向推送，本次再收一次；d2 首次收到。
	if len(u1d1.Frames()) != 2 || len(u1d2.Frames()) != 1 || len(u2d1.Frames()) != 0 {
		t.Errorf("全部设备推送计数错误: d1=%d d2=%d u2d1=%d",
			len(u1d1.Frames()), len(u1d2.Frames()), len(u2d1.Frames()))
	}
}

// 批量 targets 内按连接去重：重叠目标只送达一次。
func TestPushBatchDedupeAndFailures(t *testing.T) {
	srv, cm := setup(t)
	c1 := add(t, cm, newStub("u1", "d1", commonv1.Platform_PLATFORM_IOS))
	c2 := add(t, cm, newStub("u1", "d2", commonv1.Platform_PLATFORM_IOS))
	bad := add(t, cm, newStub("u2", "d1", commonv1.Platform_PLATFORM_IOS))
	bad.failSend = conn.ErrQueueFull

	resp, err := srv.Push(context.Background(), &internalv1.PushReq{
		Targets: []*internalv1.PushTarget{
			{Uid: "u1"},                 // 展开为 d1+d2
			{Uid: "u1", DeviceId: "d1"}, // 与上一条重叠
			{Uid: "u2"},                 // 发送失败
			{Uid: ""},                   // 空目标忽略
			nil,                         // nil 目标忽略
		},
		Events: testEvents(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Delivered != 2 {
		t.Errorf("Delivered = %d, want 2", resp.Delivered)
	}
	if len(c1.Frames()) != 1 || len(c2.Frames()) != 1 {
		t.Errorf("去重失败: d1=%d d2=%d", len(c1.Frames()), len(c2.Frames()))
	}
	if len(bad.FailedSends()) != 1 {
		t.Errorf("失败连接尝试次数 = %d, want 1", len(bad.FailedSends()))
	}
}

func TestPushValidation(t *testing.T) {
	srv, _ := setup(t)
	ctx := context.Background()
	if _, err := srv.Push(ctx, nil); status.Code(err) != codes.InvalidArgument {
		t.Errorf("nil req err = %v", err)
	}
	if _, err := srv.Push(ctx, &internalv1.PushReq{Targets: []*internalv1.PushTarget{{Uid: "u1"}}}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("nil events err = %v", err)
	}
	// 空 targets 是合法的，送达 0。
	resp, err := srv.Push(ctx, &internalv1.PushReq{Events: testEvents()})
	if err != nil || resp.Delivered != 0 {
		t.Errorf("空 targets: resp=%+v err=%v", resp, err)
	}
}

// ---------- Kick ----------

func TestKickAllDevicesWithNotify(t *testing.T) {
	srv, cm := setup(t)
	ios := add(t, cm, newStub("u1", "d1", commonv1.Platform_PLATFORM_IOS))
	win := add(t, cm, newStub("u1", "d2", commonv1.Platform_PLATFORM_WINDOWS))
	web := add(t, cm, newStub("u1", "d3", commonv1.Platform_PLATFORM_WEB))
	other := add(t, cm, newStub("u2", "d1", commonv1.Platform_PLATFORM_IOS))

	resp, err := srv.Kick(context.Background(), &internalv1.KickReq{Uid: "u1"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Kicked != 3 {
		t.Errorf("Kicked = %d, want 3", resp.Kicked)
	}
	for _, c := range []*stubConn{ios, win, web} {
		closed, code := c.CloseResult()
		if !closed || code != 4002 {
			t.Errorf("conn %d closed=%v code=%d, want 4002", c.ID(), closed, code)
		}
		if len(c.FailedSends()) != 0 {
			t.Errorf("conn %d 在 Close 之后才 Send（应先生效通知帧）", c.ID())
		}
		frames := c.Frames()
		if len(frames) != 1 {
			t.Fatalf("conn %d 收到 %d 帧, want 1 条 KICK 通知", c.ID(), len(frames))
		}
		f := frames[0]
		if f.Cmd != uint32(framev1.Cmd_CMD_KICK) {
			t.Errorf("通知命令 = %d, want 103", f.Cmd)
		}
		var n framev1.KickNotify
		if err := proto.Unmarshal(f.Body, &n); err != nil {
			t.Fatal(err)
		}
		if n.Reason != 4002 || n.At != 1_700_000_000_000 {
			t.Errorf("KickNotify = %+v", &n)
		}
	}
	if other.Closed() || len(other.Frames()) != 0 {
		t.Error("其他用户不应被踢")
	}
}

func TestKickFilterByDeviceClassAndReason(t *testing.T) {
	srv, cm := setup(t)
	ios := add(t, cm, newStub("u1", "d1", commonv1.Platform_PLATFORM_IOS))
	win := add(t, cm, newStub("u1", "d2", commonv1.Platform_PLATFORM_WINDOWS))
	web := add(t, cm, newStub("u1", "d3", commonv1.Platform_PLATFORM_WEB))
	// Meta.DeviceClass 优先于 platform 映射。
	override := add(t, cm, newStub("u1", "d4", commonv1.Platform_PLATFORM_IOS))
	m := override.Meta()
	m.DeviceClass = "web"
	override.SetMeta(m)

	resp, err := srv.Kick(context.Background(), &internalv1.KickReq{
		Uid: "u1", DeviceClass: "pc", Reason: 4003,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Kicked != 1 {
		t.Errorf("Kicked = %d, want 1", resp.Kicked)
	}
	if closed, code := win.CloseResult(); !closed || code != 4003 {
		t.Errorf("pc 端应被 4003 关闭, closed=%v code=%d", closed, code)
	}
	if ios.Closed() || web.Closed() || override.Closed() {
		t.Error("非 pc 端不应被踢")
	}
	// KickNotify.reason 与关闭码一致。
	var n framev1.KickNotify
	if frames := win.Frames(); len(frames) != 1 || proto.Unmarshal(frames[0].Body, &n) != nil || n.Reason != 4003 {
		t.Errorf("KickNotify = %+v frames=%d", &n, len(win.Frames()))
	}

	// web 类：Web 平台 + 显式 DeviceClass=web 的覆盖连接。
	resp, err = srv.Kick(context.Background(), &internalv1.KickReq{Uid: "u1", DeviceClass: "web"})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Kicked != 2 {
		t.Errorf("web 类 Kicked = %d, want 2", resp.Kicked)
	}
	if !web.Closed() || !override.Closed() || ios.Closed() {
		t.Error("web 类过滤结果错误")
	}

	// 未知用户：kicked=0，无错误。
	resp, err = srv.Kick(context.Background(), &internalv1.KickReq{Uid: "ghost"})
	if err != nil || resp.Kicked != 0 {
		t.Errorf("未知用户 resp=%+v err=%v", resp, err)
	}
}

func TestKickValidation(t *testing.T) {
	srv, _ := setup(t)
	ctx := context.Background()
	if _, err := srv.Kick(ctx, nil); status.Code(err) != codes.InvalidArgument {
		t.Errorf("nil req err = %v", err)
	}
	if _, err := srv.Kick(ctx, &internalv1.KickReq{}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("空 uid err = %v", err)
	}
}

// ---------- Broadcast ----------

func TestBroadcast(t *testing.T) {
	srv, cm := setup(t)
	ios := add(t, cm, newStub("u1", "d1", commonv1.Platform_PLATFORM_IOS))
	android := add(t, cm, newStub("u2", "d1", commonv1.Platform_PLATFORM_ANDROID))
	win := add(t, cm, newStub("u3", "d1", commonv1.Platform_PLATFORM_WINDOWS))
	web := add(t, cm, newStub("u4", "d1", commonv1.Platform_PLATFORM_WEB))
	failing := add(t, cm, newStub("u5", "d1", commonv1.Platform_PLATFORM_IOS))
	failing.failSend = conn.ErrClosed
	// 未鉴权连接（模拟 Add 后 Meta 被清空的瞬态）应被跳过。
	unauth := add(t, cm, newStub("u6", "d1", commonv1.Platform_PLATFORM_IOS))
	unauth.SetMeta(conn.Meta{DeviceID: "d1"})

	ev := testEvents()
	resp, err := srv.Broadcast(context.Background(), &internalv1.BroadcastReq{Events: ev})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Delivered != 4 {
		t.Errorf("Delivered = %d, want 4（5 个鉴权连接中 1 个发送失败）", resp.Delivered)
	}
	for _, c := range []*stubConn{ios, android, win, web} {
		frames := c.Frames()
		if len(frames) != 1 {
			t.Fatalf("conn %d 收到 %d 帧, want 1", c.ID(), len(frames))
		}
		if frames[0].Cmd != uint32(framev1.Cmd_CMD_EVENT_PUSH) || frames[0].Flags != 0 {
			t.Errorf("广播帧 = %+v", frames[0])
		}
		mustEqualEvents(t, frames[0].Body, ev)
	}
	if len(unauth.Frames()) != 0 {
		t.Error("未鉴权连接不应收到广播")
	}

	// 按端类型过滤：只广播 mobile。
	resp, err = srv.Broadcast(context.Background(), &internalv1.BroadcastReq{
		Events: ev, DeviceClass: "mobile",
	})
	if err != nil {
		t.Fatal(err)
	}
	// iOS + Android 两个 mobile，其中 iOS 里包含失败的 u5? 上面 failing 是 iOS 且 failSend：mobile 中 ios(u1) 成功、android 成功、failing(u5) 失败 → 2。
	if resp.Delivered != 2 {
		t.Errorf("mobile 广播 Delivered = %d, want 2", resp.Delivered)
	}
	if len(ios.Frames()) != 2 || len(android.Frames()) != 2 {
		t.Errorf("mobile 端帧数 = ios:%d android:%d, want 2/2", len(ios.Frames()), len(android.Frames()))
	}
	if len(win.Frames()) != 1 || len(web.Frames()) != 1 {
		t.Error("非 mobile 端不应收到 mobile 广播")
	}
}

func TestBroadcastValidation(t *testing.T) {
	srv, _ := setup(t)
	ctx := context.Background()
	if _, err := srv.Broadcast(ctx, nil); status.Code(err) != codes.InvalidArgument {
		t.Errorf("nil req err = %v", err)
	}
	if _, err := srv.Broadcast(ctx, &internalv1.BroadcastReq{}); status.Code(err) != codes.InvalidArgument {
		t.Errorf("nil events err = %v", err)
	}
}

func TestNewValidation(t *testing.T) {
	cm, _ := connmanager.New()
	if _, err := downlink.New(nil, defaultConfig(), downlink.Options{}); err == nil {
		t.Error("nil connmanager 应报错")
	}
	if _, err := downlink.New(cm, nil, downlink.Options{}); err == nil {
		t.Error("nil config 应报错")
	}
	srv, err := downlink.New(cm, defaultConfig(), downlink.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if srv == nil {
		t.Fatal("srv 为 nil")
	}
}

// 并发 Push/Kick/Broadcast 与连接增删：race 检测无数据竞争。
func TestConcurrentOperations(t *testing.T) {
	srv, cm := setup(t)
	conns := make([]*stubConn, 20)
	for i := range conns {
		uid := "u" + string(rune('a'+i%5))
		conns[i] = add(t, cm, newStub(uid, "d"+string(rune('a'+i)), commonv1.Platform(i%7+1)))
	}
	ev := testEvents()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			ctx := context.Background()
			for j := 0; j < 30; j++ {
				switch (i + j) % 3 {
				case 0:
					_, _ = srv.Push(ctx, &internalv1.PushReq{
						Targets: []*internalv1.PushTarget{{Uid: "ua"}, {Uid: "ub"}},
						Events:  ev,
					})
				case 1:
					_, _ = srv.Broadcast(ctx, &internalv1.BroadcastReq{Events: ev})
				case 2:
					_, _ = srv.Kick(ctx, &internalv1.KickReq{Uid: "ue", DeviceClass: "mobile"})
				}
			}
		}(i)
	}
	wg.Wait()
}

// 真实 gRPC 服务注册与调用：Push / Kick / Broadcast 走完整 wire 路径。
func TestGRPCService(t *testing.T) {
	srv, cm := setup(t)
	c1 := add(t, cm, newStub("u1", "d1", commonv1.Platform_PLATFORM_IOS))
	add(t, cm, newStub("u2", "d1", commonv1.Platform_PLATFORM_IOS))

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	gs := grpc.NewServer()
	internalv1.RegisterGatewayServer(gs, srv)
	go func() { _ = gs.Serve(lis) }()
	t.Cleanup(func() {
		gs.Stop()
		_ = lis.Close()
	})

	cc, err := grpc.NewClient(lis.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cc.Close() })
	client := internalv1.NewGatewayClient(cc)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	pr, err := client.Push(ctx, &internalv1.PushReq{
		Targets: []*internalv1.PushTarget{{Uid: "u1"}},
		Events:  testEvents(),
	})
	if err != nil {
		t.Fatalf("Push RPC: %v", err)
	}
	if pr.Delivered != 1 {
		t.Errorf("Push Delivered = %d, want 1", pr.Delivered)
	}

	kr, err := client.Kick(ctx, &internalv1.KickReq{Uid: "u1"})
	if err != nil {
		t.Fatalf("Kick RPC: %v", err)
	}
	if kr.Kicked != 1 {
		t.Errorf("Kick Kicked = %d, want 1", kr.Kicked)
	}
	if closed, code := c1.CloseResult(); !closed || code != 4002 {
		t.Errorf("c1 closed=%v code=%d, want 4002", closed, code)
	}

	br, err := client.Broadcast(ctx, &internalv1.BroadcastReq{Events: testEvents()})
	if err != nil {
		t.Fatalf("Broadcast RPC: %v", err)
	}
	// u1 的连接刚被踢下线（stub Close 后 Send 失败），只剩 u2 的 1 条。
	if br.Delivered != 1 {
		t.Errorf("Broadcast Delivered = %d, want 1", br.Delivered)
	}
}

// Kick 按 device_id 精确过滤（跨网关同设备替换 4005）。
func TestKickByDeviceID(t *testing.T) {
	srv, cm := setup(t)
	d1 := add(t, cm, newStub("u1", "d1", commonv1.Platform_PLATFORM_IOS))
	d2 := add(t, cm, newStub("u1", "d2", commonv1.Platform_PLATFORM_IOS))

	resp, err := srv.Kick(context.Background(), &internalv1.KickReq{
		Uid: "u1", DeviceId: "d2", Reason: 4005,
	})
	if err != nil {
		t.Fatal(err)
	}
	if resp.Kicked != 1 {
		t.Errorf("Kicked = %d, want 1", resp.Kicked)
	}
	if closed, code := d2.CloseResult(); !closed || code != 4005 {
		t.Errorf("d2 closed=%v code=%d, want 4005", closed, code)
	}
	if d1.Closed() || len(d1.Frames()) != 0 {
		t.Error("d1 不应被踢")
	}
}

type fakeClientProvider struct {
	client internalv1.GatewayClient
	err    error
	gotID  string
}

func (f *fakeClientProvider) GatewayClient(_ context.Context, gw string) (internalv1.GatewayClient, error) {
	f.gotID = gw
	return f.client, f.err
}

// RemoteKicker 通过真实 gRPC Kick RPC 精确踢掉另一网关上的设备。
func TestRemoteKicker(t *testing.T) {
	srv, cm := setup(t)
	d1 := add(t, cm, newStub("u1", "d1", commonv1.Platform_PLATFORM_IOS))
	d2 := add(t, cm, newStub("u1", "d2", commonv1.Platform_PLATFORM_IOS))

	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	gs := grpc.NewServer()
	internalv1.RegisterGatewayServer(gs, srv)
	go func() { _ = gs.Serve(lis) }()
	t.Cleanup(func() {
		gs.Stop()
		_ = lis.Close()
	})
	cc, err := grpc.NewClient(lis.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cc.Close() })

	provider := &fakeClientProvider{client: internalv1.NewGatewayClient(cc)}
	kicker, err := downlink.NewRemoteKicker(provider, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := kicker.Kick(ctx, route.KickRequest{
		GatewayID: "gw-2", UID: "u1", DeviceID: "d2", Code: route.CloseReplaced,
	}); err != nil {
		t.Fatal(err)
	}
	if provider.gotID != "gw-2" {
		t.Errorf("查询的网关 = %q, want gw-2", provider.gotID)
	}
	if closed, code := d2.CloseResult(); !closed || code != route.CloseReplaced {
		t.Errorf("d2 closed=%v code=%d, want 4005", closed, code)
	}
	if d1.Closed() {
		t.Error("d1 不应被踢")
	}

	// 缺网关 ID 直接报错。
	if err := kicker.Kick(ctx, route.KickRequest{UID: "u1"}); err == nil {
		t.Error("空 GatewayID 应报错")
	}
	// provider 出错向上传递。
	provider.err = errors.New("not found")
	if err := kicker.Kick(ctx, route.KickRequest{GatewayID: "gw-x", UID: "u1"}); err == nil {
		t.Error("provider 错误应向上传递")
	}
}

func TestNewRemoteKickerValidation(t *testing.T) {
	if _, err := downlink.NewRemoteKicker(nil, nil); err == nil {
		t.Error("nil provider 应报错")
	}
	k, err := downlink.NewRemoteKicker(&fakeClientProvider{}, nil)
	if err != nil || k == nil {
		t.Fatalf("k=%v err=%v", k, err)
	}
}
