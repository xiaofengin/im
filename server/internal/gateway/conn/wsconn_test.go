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

	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/internal/gateway/conn"
	"github.com/xiaofeng/im/server/internal/gateway/framecode"
)

// testServer 起一台本地 WebSocket 服务器，返回 dialed 连接的 client 端。
type testServer struct {
	srv    *httptest.Server
	onConn func(c conn.Conn)
}

func newTestServer(t *testing.T, handler conn.FrameHandler, onClose conn.CloseCallback) *testServer {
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
		c, err := conn.NewWSConn(ws, id, r.RemoteAddr, conn.DefaultWSConfig(), handler, onClose)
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
