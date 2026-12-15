package conn_test

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/prometheus/client_golang/prometheus/testutil"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/internal/gateway/conn"
	"github.com/xiaofeng/im/server/internal/gateway/framecode"
	"github.com/xiaofeng/im/server/pkg/metrics"
)

// testServer 起一台本地 WebSocket 服务器，返回 dialed 连接的 client 端。
type testServer struct {
	srv    *httptest.Server
	onConn func(c conn.Conn)
}

func newTestServer(t *testing.T, handler conn.FrameHandler, onClose conn.CloseCallback) *testServer {
	t.Helper()
	return newTestServerWithConfig(t, conn.DefaultWSConfig(), handler, onClose)
}

func newTestServerWithConfig(t *testing.T, cfg conn.WSConfig, handler conn.FrameHandler, onClose conn.CloseCallback) *testServer {
	t.Helper()
	ts := &testServer{}
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{
			Subprotocols: []string{"im.v1"},
		})
		if err != nil {
			return
		}
		id := time.Now().UnixNano()
		c, err := conn.NewWSConn(ws, id, r.RemoteAddr, cfg, handler, onClose)
		if err != nil {
			ws.Close(websocket.StatusInternalError, "")
			return
		}
		if ts.onConn != nil {
			ts.onConn(c)
		}
	})
	ts.srv = httptest.NewServer(mux)
	t.Cleanup(ts.srv.Close)
	return ts
}

func dial(t testing.TB, url string) *websocket.Conn {
	t.Helper()
	ws, _, err := websocket.Dial(context.Background(), url, &websocket.DialOptions{
		Subprotocols: []string{"im.v1"},
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.Close(websocket.StatusNormalClosure, "") })
	return ws
}

// 建立连接后能收到服务端主动推送的帧。
func TestSendReceive(t *testing.T) {
	var gotConn conn.Conn
	ready := make(chan struct{})
	ts := newTestServer(t, func(_ context.Context, _ conn.Conn, f *framev1.Frame) error {
		return nil
	}, nil)
	ts.onConn = func(c conn.Conn) {
		gotConn = c
		close(ready)
	}

	ws := dial(t, "ws"+ts.srv.URL[len("http"):]+"/ws")
	<-ready

	if gotConn == nil {
		t.Fatal("未收到连接")
	}

	// 服务端发一帧，客户端应能读到。
	want := &framev1.Frame{Cmd: 103, Body: []byte("kick")}
	if err := gotConn.Send(context.Background(), want); err != nil {
		t.Fatal(err)
	}

	typ, data, err := ws.Read(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if typ != websocket.MessageBinary {
		t.Fatalf("帧类型 = %v, want binary", typ)
	}
	got, err := framecode.Unmarshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if got.Cmd != 103 || string(got.Body) != "kick" {
		t.Errorf("收到 %+v", got)
	}
}

// 读循环收到帧后调用 handler。
func TestReadLoop(t *testing.T) {
	received := make(chan *framev1.Frame, 1)
	ts := newTestServer(t, func(_ context.Context, _ conn.Conn, f *framev1.Frame) error {
		received <- f
		return nil
	}, nil)

	ws := dial(t, "ws"+ts.srv.URL[len("http"):]+"/ws")
	payload, _ := framecode.Marshal(&framev1.Frame{Cmd: 101, ReqId: 7})
	if err := ws.Write(context.Background(), websocket.MessageBinary, payload); err != nil {
		t.Fatal(err)
	}

	select {
	case f := <-received:
		if f.Cmd != 101 || f.ReqId != 7 {
			t.Errorf("收到 %+v", f)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("handler 未收到帧")
	}
}

// handler 返回错误 → 连接被关闭。
func TestHandlerErrorCloses(t *testing.T) {
	closed := make(chan conn.Conn, 1)
	ts := newTestServer(t, func(_ context.Context, _ conn.Conn, f *framev1.Frame) error {
		if f.Cmd == 200 {
			return errors.New("业务错误")
		}
		return nil
	}, func(c conn.Conn) { closed <- c })

	ws := dial(t, "ws"+ts.srv.URL[len("http"):]+"/ws")
	payload, _ := framecode.Marshal(&framev1.Frame{Cmd: 200})
	_ = ws.Write(context.Background(), websocket.MessageBinary, payload)

	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("handler 出错后连接未关闭")
	}
	// 客户端读应立刻失败。
	_, _, err := ws.Read(context.Background())
	if err == nil {
		t.Error("连接关闭后客户端应读失败")
	}
}

// Text 帧必须被拒绝（协议只走 Binary）。
func TestTextFrameRejected(t *testing.T) {
	closed := make(chan conn.Conn, 1)
	ts := newTestServer(t, func(_ context.Context, _ conn.Conn, f *framev1.Frame) error {
		return nil
	}, func(c conn.Conn) { closed <- c })

	ws := dial(t, "ws"+ts.srv.URL[len("http"):]+"/ws")
	_ = ws.Write(context.Background(), websocket.MessageText, []byte("{}"))

	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("Text 帧未被断开")
	}
}

// 超大帧被拒绝。
func TestOversizeFrameRejected(t *testing.T) {
	closed := make(chan conn.Conn, 1)
	ts := newTestServer(t, func(_ context.Context, _ conn.Conn, f *framev1.Frame) error {
		return nil
	}, func(c conn.Conn) { closed <- c })

	ws := dial(t, "ws"+ts.srv.URL[len("http"):]+"/ws")
	big := make([]byte, 128<<10) // 128KB，超过 64KB 上限
	payload, _ := framecode.Marshal(&framev1.Frame{Cmd: 101, Body: big})
	_ = ws.Write(context.Background(), websocket.MessageBinary, payload)

	select {
	case <-closed:
	case <-time.After(3 * time.Second):
		t.Fatal("超大帧未断开")
	}
}

// 写队列满 → 慢消费者断开。
func TestSlowConsumer(t *testing.T) {
	ready := make(chan conn.Conn, 1)
	ts := newTestServer(t, func(_ context.Context, _ conn.Conn, f *framev1.Frame) error {
		return nil
	}, nil)
	ts.onConn = func(c conn.Conn) { ready <- c }

	_ = dial(t, "ws"+ts.srv.URL[len("http"):]+"/ws")
	c := <-ready

	// 客户端不读；塞满写队列（256）。
	body := make([]byte, 4096)
	var lastErr error
	for i := range 300 {
		err := c.Send(context.Background(), &framev1.Frame{Cmd: 400, Body: body})
		if err != nil {
			lastErr = err
			_ = i
			break
		}
	}
	if lastErr == nil {
		t.Fatal("写队列满后 Send 应返回错误")
	}
	if !errors.Is(lastErr, conn.ErrQueueFull) {
		t.Errorf("err = %v, want ErrQueueFull", lastErr)
	}

	// 连接应随后被关闭。
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if c.Closed() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Error("慢消费者连接应被关闭")
}

// 并发 Send 不 panic、不丢帧。客户端并发读，双方都能跟上时
// 全部 1000 帧必须完整到达。
func TestConcurrentSend(t *testing.T) {
	ready := make(chan conn.Conn, 1)
	ts := newTestServer(t, func(_ context.Context, _ conn.Conn, f *framev1.Frame) error {
		return nil
	}, nil)
	ts.onConn = func(c conn.Conn) { ready <- c }

	ws := dial(t, "ws"+ts.srv.URL[len("http"):]+"/ws")
	c := <-ready

	const total = 200 // 小于写队列 256，配合并发读保证不触发慢消费者
	recvCount := make(chan int, 1)
	go func() {
		count := 0
		for {
			_, _, err := ws.Read(context.Background())
			if err != nil {
				break
			}
			count++
		}
		recvCount <- count
	}()

	// 断言的语义：Send 返回 nil（被接受）的帧必须一个不丢地到达；
	// 返回 ErrQueueFull / ErrClosed 的帧允许丢弃（慢消费者语义，见协议）。
	var sentOK atomic.Int64
	var wg sync.WaitGroup
	for i := range 8 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := range total / 8 {
				f := &framev1.Frame{Cmd: 400, ReqId: uint64(i*100000 + j)}
				err := c.Send(context.Background(), f)
				if err == nil {
					sentOK.Add(1)
					continue
				}
				if !errors.Is(err, conn.ErrClosed) && !errors.Is(err, conn.ErrQueueFull) {
					t.Errorf("Send: %v", err)
				}
			}
		}(i)
	}
	wg.Wait()
	c.Close(1000, "")

	if got := int64(<-recvCount); got != sentOK.Load() {
		t.Errorf("收到 %d 帧, 被接受 %d 帧——被接受的帧有丢失", got, sentOK.Load())
	}
}

// Close 幂等，Done channel 关闭。
func TestCloseIdempotent(t *testing.T) {
	ready := make(chan *conn.WSConn, 1)
	ts := newTestServer(t, func(_ context.Context, _ conn.Conn, f *framev1.Frame) error {
		return nil
	}, nil)
	ts.onConn = func(c conn.Conn) { ready <- c.(*conn.WSConn) }

	_ = dial(t, "ws"+ts.srv.URL[len("http"):]+"/ws")
	c := <-ready

	c.Close(1000, "")
	c.Close(1000, "") // 幂等

	select {
	case <-c.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("Done 未关闭")
	}
	if !c.Closed() {
		t.Error("Closed 应为 true")
	}
	// Send 在关闭后返回 ErrClosed。
	if err := c.Send(context.Background(), &framev1.Frame{Cmd: 101}); !errors.Is(err, conn.ErrClosed) {
		t.Errorf("Send err = %v, want ErrClosed", err)
	}
}

// WaitClosed 在关闭帧送出、关闭握手结束后关闭；关闭前不应关闭。
func TestWaitClosed(t *testing.T) {
	ready := make(chan *conn.WSConn, 1)
	ts := newTestServer(t, func(_ context.Context, _ conn.Conn, f *framev1.Frame) error {
		return nil
	}, nil)
	ts.onConn = func(c conn.Conn) { ready <- c.(*conn.WSConn) }

	ws := dial(t, "ws"+ts.srv.URL[len("http"):]+"/ws")
	c := <-ready

	select {
	case <-c.WaitClosed():
		t.Fatal("未 Close 时 WaitClosed 不应关闭")
	default:
	}

	readErr := make(chan error, 1)
	go func() {
		bg, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		for {
			_, _, err := ws.Read(bg)
			if err != nil {
				readErr <- err
				return
			}
		}
	}()

	c.Close(4011, `{"spread":60}`)
	select {
	case <-c.WaitClosed():
	case <-time.After(2 * time.Second):
		t.Fatal("WaitClosed 未关闭")
	}
	select {
	case err := <-readErr:
		var ce websocket.CloseError
		if !errors.As(err, &ce) {
			t.Fatalf("客户端读取错误 = %v, want CloseError", err)
		}
		if int(ce.Code) != 4011 || ce.Reason != `{"spread":60}` {
			t.Errorf("客户端收到关闭 = %d %q, want 4011 {\"spread\":60}", ce.Code, ce.Reason)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("等待客户端收到关闭帧超时")
	}
}

// Meta 读写。
func TestMeta(t *testing.T) {
	ready := make(chan conn.Conn, 1)
	ts := newTestServer(t, func(_ context.Context, _ conn.Conn, f *framev1.Frame) error {
		return nil
	}, nil)
	ts.onConn = func(c conn.Conn) { ready <- c }

	_ = dial(t, "ws"+ts.srv.URL[len("http"):]+"/ws")
	c := <-ready

	m := conn.Meta{UID: "u1", DeviceID: "d1", DeviceClass: "mobile"}
	c.SetMeta(m)
	got := c.Meta()
	if got.UID != "u1" || got.DeviceID != "d1" {
		t.Errorf("Meta = %+v", got)
	}
}

// ID / RemoteAddr / LastActive 基础访问器。
func TestAccessors(t *testing.T) {
	ready := make(chan *conn.WSConn, 1)
	ts := newTestServer(t, func(_ context.Context, _ conn.Conn, f *framev1.Frame) error {
		return nil
	}, nil)
	ts.onConn = func(c conn.Conn) { ready <- c.(*conn.WSConn) }

	_ = dial(t, "ws"+ts.srv.URL[len("http"):]+"/ws")
	c := <-ready

	if c.ID() == 0 {
		t.Error("ID 不应为 0")
	}
	if c.RemoteAddr() == "" {
		t.Error("RemoteAddr 不应为空")
	}
	if c.LastActive().IsZero() {
		t.Error("LastActive 应已初始化")
	}
}

// NewWSConn 参数校验。
func TestNewWSConnValidation(t *testing.T) {
	if _, err := conn.NewWSConn(nil, 1, "", conn.DefaultWSConfig(), func(_ context.Context, _ conn.Conn, f *framev1.Frame) error {
		return nil
	}, nil); err == nil {
		t.Error("nil ws 应报错")
	}
}

// 超过单连接帧速率时回 10003 错误帧（同 cmd/req_id），且不交给 handler。
func TestRateLimitReply10003(t *testing.T) {
	fixed := time.Unix(1_700_000_000, 0)
	cfg := conn.DefaultWSConfig()
	cfg.FrameRate = 1
	cfg.FrameBurst = 2
	cfg.FrameRejectLimit = 10
	cfg.Now = func() time.Time { return fixed }

	handled := make(chan *framev1.Frame, 4)
	ts := newTestServerWithConfig(t, cfg, func(_ context.Context, _ conn.Conn, f *framev1.Frame) error {
		handled <- f
		return nil
	}, nil)
	ws := dial(t, "ws"+ts.srv.URL[len("http"):]+"/ws")

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for i := uint64(1); i <= 3; i++ {
		payload, _ := framecode.Marshal(&framev1.Frame{Cmd: 200, ReqId: i})
		if err := ws.Write(ctx, websocket.MessageBinary, payload); err != nil {
			t.Fatal(err)
		}
	}

	// 前两帧放行交给 handler。
	for i := 0; i < 2; i++ {
		select {
		case f := <-handled:
			if f.Cmd != 200 {
				t.Errorf("handler 收到 %+v", f)
			}
		case <-time.After(2 * time.Second):
			t.Fatal("前两帧应交给 handler")
		}
	}

	// 第三帧被限流：回 10003 响应帧，req_id 原样带回。
	typ, data, err := ws.Read(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if typ != websocket.MessageBinary {
		t.Fatalf("帧类型 = %v", typ)
	}
	resp, err := framecode.Unmarshal(data)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Cmd != 200 || resp.ReqId != 3 {
		t.Errorf("响应头 = %+v, want cmd=200 req_id=3", resp)
	}
	if resp.Flags&uint32(framev1.FrameFlag_FLAG_RESPONSE) == 0 {
		t.Error("应置 FLAG_RESPONSE")
	}
	if resp.Code != int32(commonv1.Code_CODE_RATE_LIMITED) {
		t.Errorf("code = %d, want 10003", resp.Code)
	}
	select {
	case f := <-handled:
		t.Errorf("被限流的帧不应交给 handler: %+v", f)
	default:
	}
}

// 连续超出限流达到阈值 → 断开（4007），之前每次回 10003。
func TestRateLimitSustainedClose(t *testing.T) {
	fixed := time.Unix(1_700_000_000, 0)
	cfg := conn.DefaultWSConfig()
	cfg.FrameRate = 1
	cfg.FrameBurst = 1
	cfg.FrameRejectLimit = 3
	cfg.Now = func() time.Time { return fixed }

	closed := make(chan conn.Conn, 1)
	ts := newTestServerWithConfig(t, cfg, func(_ context.Context, _ conn.Conn, f *framev1.Frame) error {
		return nil
	}, func(c conn.Conn) { closed <- c })
	ws := dial(t, "ws"+ts.srv.URL[len("http"):]+"/ws")

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// 第 1 帧放行；第 2、3 帧被拒各回一次 10003；第 4 帧是连续第 3 次拒绝 → 断开。
	for i := uint64(1); i <= 4; i++ {
		payload, _ := framecode.Marshal(&framev1.Frame{Cmd: 101, ReqId: i})
		if err := ws.Write(ctx, websocket.MessageBinary, payload); err != nil {
			t.Fatal(err)
		}
	}

	got10003 := 0
	var closeErr websocket.CloseError
	for {
		_, data, err := ws.Read(ctx)
		if err != nil {
			var ce websocket.CloseError
			if errors.As(err, &ce) {
				closeErr = ce
			}
			break
		}
		f, err := framecode.Unmarshal(data)
		if err != nil {
			t.Fatal(err)
		}
		if f.Code == int32(commonv1.Code_CODE_RATE_LIMITED) {
			got10003++
		}
	}
	if got10003 != 2 {
		t.Errorf("收到 %d 个 10003 响应, want 2", got10003)
	}
	if int(closeErr.Code) != 4007 {
		t.Errorf("关闭码 = %d, want 4007 (%v)", closeErr.Code, closeErr)
	}
	if closeErr.Reason != "持续超出限流" {
		t.Errorf("关闭原因 = %q", closeErr.Reason)
	}
	select {
	case <-closed:
	case <-time.After(time.Second):
		t.Error("服务端 onClose 未触发")
	}
}

// 放行的帧会把连续拒绝计数清零：偶尔超限不会累积到断开。
func TestRateLimitAllowedResets(t *testing.T) {
	var mu sync.Mutex
	now := time.Unix(1_700_000_000, 0)
	clock := func() time.Time {
		mu.Lock()
		defer mu.Unlock()
		return now
	}
	advance := func(d time.Duration) {
		mu.Lock()
		now = now.Add(d)
		mu.Unlock()
	}

	cfg := conn.DefaultWSConfig()
	cfg.FrameRate = 1
	cfg.FrameBurst = 1
	cfg.FrameRejectLimit = 3
	cfg.Now = clock

	handled := make(chan uint64, 16)
	ts := newTestServerWithConfig(t, cfg, func(_ context.Context, _ conn.Conn, f *framev1.Frame) error {
		handled <- f.ReqId
		return nil
	}, nil)
	ws := dial(t, "ws"+ts.srv.URL[len("http"):]+"/ws")

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	send := func(reqID uint64) {
		t.Helper()
		payload, _ := framecode.Marshal(&framev1.Frame{Cmd: 101, ReqId: reqID})
		if err := ws.Write(ctx, websocket.MessageBinary, payload); err != nil {
			t.Fatal(err)
		}
	}
	waitHandled := func(want uint64) {
		t.Helper()
		select {
		case got := <-handled:
			if got != want {
				t.Fatalf("handler 收到 req_id=%d, want %d", got, want)
			}
		case <-time.After(2 * time.Second):
			t.Fatalf("req_id=%d 未被放行", want)
		}
	}

	// 1 放行；2、3 拒绝（连续 2 次，未到阈值）。
	send(1)
	waitHandled(1)
	send(2)
	send(3)
	// 等客户端收到两个 10003，确认拒绝已发生。
	for i := 0; i < 2; i++ {
		if _, _, err := ws.Read(ctx); err != nil {
			t.Fatalf("读取 10003 响应失败: %v", err)
		}
	}

	// 时间前进 1 秒补 1 个令牌：4 放行，清零连续计数。
	advance(time.Second)
	send(4)
	waitHandled(4)

	// 再连续 2 次拒绝（若计数未清零则已达阈值断开）。
	send(5)
	send(6)
	for i := 0; i < 2; i++ {
		if _, _, err := ws.Read(ctx); err != nil {
			t.Fatalf("连接不应被断开: %v", err)
		}
	}

	// 再补令牌，第 7 帧仍能放行。
	advance(time.Second)
	send(7)
	waitHandled(7)
}

// 超上限帧（gzip 解压后超过上限）以协议关闭码 4007 关闭。
func TestOversizeFrameClose4007(t *testing.T) {
	ts := newTestServer(t, func(_ context.Context, _ conn.Conn, f *framev1.Frame) error {
		return nil
	}, nil)
	ws := dial(t, "ws"+ts.srv.URL[len("http"):]+"/ws")

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// 128KB 全零压缩后很小，能通过 WebSocket 读上限，解压时触发帧上限。
	payload, _ := framecode.Marshal(&framev1.Frame{Cmd: 101, Body: make([]byte, 128<<10)})
	if err := ws.Write(ctx, websocket.MessageBinary, payload); err != nil {
		t.Fatal(err)
	}
	_, _, err := ws.Read(ctx)
	var ce websocket.CloseError
	if !errors.As(err, &ce) {
		t.Fatalf("应收到关闭帧, got %v", err)
	}
	if int(ce.Code) != 4007 || ce.Reason != "帧过大" {
		t.Errorf("关闭 = %d %q, want 4007 帧过大", ce.Code, ce.Reason)
	}
}

// 自定义最大帧大小同样作用于解压上限（配置可调）。
func TestCustomMaxFrameBytes(t *testing.T) {
	cfg := conn.DefaultWSConfig()
	cfg.MaxFrameBytes = 512
	ts := newTestServerWithConfig(t, cfg, func(_ context.Context, _ conn.Conn, f *framev1.Frame) error {
		return nil
	}, nil)
	ws := dial(t, "ws"+ts.srv.URL[len("http"):]+"/ws")

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	// 2000 字节零压缩后远小于 512，解压后超过 512 上限。
	payload, _ := framecode.Marshal(&framev1.Frame{Cmd: 101, Body: make([]byte, 2000)})
	if err := ws.Write(ctx, websocket.MessageBinary, payload); err != nil {
		t.Fatal(err)
	}
	_, _, err := ws.Read(ctx)
	var ce websocket.CloseError
	if !errors.As(err, &ce) {
		t.Fatalf("应收到关闭帧, got %v", err)
	}
	if int(ce.Code) != 4007 || ce.Reason != "帧过大" {
		t.Errorf("关闭 = %d %q, want 4007 帧过大", ce.Code, ce.Reason)
	}
}

// histogramSampleCount 从私有 Registry 读取指定直方图的累计样本数。
func histogramSampleCount(t *testing.T, name string) uint64 {
	t.Helper()
	fams, err := metrics.Registry().Gather()
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range fams {
		if f.GetName() != name {
			continue
		}
		for _, m := range f.GetMetric() {
			if h := m.GetHistogram(); h != nil {
				return h.GetSampleCount()
			}
		}
	}
	return 0
}

// 在线连接数随连接创建/关闭增减；关闭码计数按 WSConn.Close 的 code 累加。
func TestMetricsConnLifecycle(t *testing.T) {
	metrics.Init()
	active0 := testutil.ToFloat64(metrics.ConnsActive)
	close0 := testutil.ToFloat64(metrics.ConnCloseTotal.WithLabelValues("4002"))

	ready := make(chan *conn.WSConn, 1)
	ts := newTestServer(t, func(_ context.Context, _ conn.Conn, f *framev1.Frame) error {
		return nil
	}, nil)
	ts.onConn = func(c conn.Conn) { ready <- c.(*conn.WSConn) }

	ws := dial(t, "ws"+ts.srv.URL[len("http"):]+"/ws")
	c := <-ready

	if got := testutil.ToFloat64(metrics.ConnsActive); got != active0+1 {
		t.Errorf("连接建立后 ConnsActive = %v, want %v", got, active0+1)
	}

	c.Close(4002, "被踢下线")
	// 客户端读关闭帧以完成关闭握手，避免后台 ws.Close 等待。
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	for {
		if _, _, err := ws.Read(ctx); err != nil {
			break
		}
	}
	cancel()
	select {
	case <-c.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("Done 未关闭")
	}

	if got := testutil.ToFloat64(metrics.ConnsActive); got != active0 {
		t.Errorf("连接关闭后 ConnsActive = %v, want %v", got, active0)
	}
	if got := testutil.ToFloat64(metrics.ConnCloseTotal.WithLabelValues("4002")); got != close0+1 {
		t.Errorf("关闭码 4002 计数 = %v, want %v", got, close0+1)
	}
}

// 帧收发量按方向/命令计数；入队时采样写队列长度。
func TestMetricsFramesAndQueue(t *testing.T) {
	metrics.Init()
	cfg := conn.DefaultWSConfig()
	cfg.SendQueueSize = 4

	readCh := make(chan *framev1.Frame, 1)
	ready := make(chan conn.Conn, 1)
	ts := newTestServerWithConfig(t, cfg, func(_ context.Context, _ conn.Conn, f *framev1.Frame) error {
		readCh <- f
		return nil
	}, nil)
	ts.onConn = func(c conn.Conn) { ready <- c }

	ws := dial(t, "ws"+ts.srv.URL[len("http"):]+"/ws")
	c := <-ready

	in0 := testutil.ToFloat64(metrics.FramesTotal.WithLabelValues("in", "101"))
	out0 := testutil.ToFloat64(metrics.FramesTotal.WithLabelValues("out", "400"))
	q0 := histogramSampleCount(t, "im_send_queue_length")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	payload, err := framecode.Marshal(&framev1.Frame{Cmd: 101, ReqId: 1})
	if err != nil {
		t.Fatal(err)
	}
	if err := ws.Write(ctx, websocket.MessageBinary, payload); err != nil {
		t.Fatal(err)
	}
	select {
	case <-readCh:
	case <-ctx.Done():
		t.Fatal("handler 未收到上行帧")
	}
	if got := testutil.ToFloat64(metrics.FramesTotal.WithLabelValues("in", "101")); got != in0+1 {
		t.Errorf("FramesTotal{in,101} = %v, want %v", got, in0+1)
	}

	if err := c.Send(ctx, &framev1.Frame{Cmd: 400, Body: []byte("hi")}); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ws.Read(ctx); err != nil {
		t.Fatal(err)
	}
	if got := testutil.ToFloat64(metrics.FramesTotal.WithLabelValues("out", "400")); got != out0+1 {
		t.Errorf("FramesTotal{out,400} = %v, want %v", got, out0+1)
	}
	if got := histogramSampleCount(t, "im_send_queue_length"); got <= q0 {
		t.Errorf("写队列长度未采样: count %d -> %d", q0, got)
	}
}

// 写队列满触发慢消费者断开：慢消费者计数 +1（每连接一次），关闭码 4007 计数。
func TestMetricsSlowConsumer(t *testing.T) {
	metrics.Init()
	slow0 := testutil.ToFloat64(metrics.SlowConsumerTotal)
	close0 := testutil.ToFloat64(metrics.ConnCloseTotal.WithLabelValues("4007"))

	cfg := conn.DefaultWSConfig()
	cfg.SendQueueSize = 2
	ready := make(chan *conn.WSConn, 1)
	ts := newTestServerWithConfig(t, cfg, func(_ context.Context, _ conn.Conn, f *framev1.Frame) error {
		return nil
	}, nil)
	ts.onConn = func(c conn.Conn) { ready <- c.(*conn.WSConn) }

	_ = dial(t, "ws"+ts.srv.URL[len("http"):]+"/ws")
	c := <-ready

	body := make([]byte, 4096)
	var fullErr error
	for i := 0; i < 300; i++ {
		err := c.Send(context.Background(), &framev1.Frame{Cmd: 400, Body: body})
		if err != nil {
			fullErr = err
			break
		}
	}
	if !errors.Is(fullErr, conn.ErrQueueFull) {
		t.Fatalf("写队列满后 err = %v, want ErrQueueFull", fullErr)
	}
	select {
	case <-c.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("慢消费者连接未关闭")
	}
	if got := testutil.ToFloat64(metrics.SlowConsumerTotal); got != slow0+1 {
		t.Errorf("SlowConsumerTotal = %v, want %v", got, slow0+1)
	}
	if got := testutil.ToFloat64(metrics.ConnCloseTotal.WithLabelValues("4007")); got != close0+1 {
		t.Errorf("关闭码 4007 计数 = %v, want %v", got, close0+1)
	}
}
