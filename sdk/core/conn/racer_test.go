package conn

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/xiaofeng/im/sdk/core/transport"
)

type fakeConnection struct {
	closed chan struct{}
	once   sync.Once
}

func newFakeConnection() *fakeConnection {
	return &fakeConnection{closed: make(chan struct{})}
}

func (c *fakeConnection) Read(context.Context) ([]byte, error) { return nil, nil }
func (c *fakeConnection) Write(context.Context, []byte) error  { return nil }
func (c *fakeConnection) Close(transport.CloseCode, string) error {
	c.once.Do(func() { close(c.closed) })
	return nil
}
func (c *fakeConnection) CloseNow() error {
	c.once.Do(func() { close(c.closed) })
	return nil
}

func waitConnectionClosed(t *testing.T, conn *fakeConnection) {
	t.Helper()
	select {
	case <-conn.closed:
	case <-time.After(2 * time.Second):
		t.Fatal("连接未关闭")
	}
}

func TestRacerFirstSuccessCancelsAndClosesLate(t *testing.T) {
	slow := newFakeConnection()
	dial := func(ctx context.Context, rawURL string) (Connection, error) {
		if rawURL == "fast" {
			return newFakeConnection(), nil
		}
		<-ctx.Done()
		return slow, nil
	}
	r, err := NewRacer(dial, nil)
	if err != nil {
		t.Fatal(err)
	}
	result, err := r.Dial(context.Background(), []string{"slow", "fast"})
	if err != nil || result.URL != "fast" {
		t.Fatalf("result=%+v err=%v", result, err)
	}
	_, urls, err := r.source.Endpoints(context.Background(), []string{"slow", "fast"})
	if err != nil || urls[0] != "fast" {
		t.Fatalf("首胜地址未记忆: %v %v", urls, err)
	}
	waitConnectionClosed(t, slow)
}

func TestRacerAllFailuresAndFailedConnectionCleanup(t *testing.T) {
	failed := newFakeConnection()
	r, _ := NewRacer(func(context.Context, string) (Connection, error) {
		return failed, errors.New("dial failed")
	}, nil)
	_, err := r.Dial(context.Background(), []string{"a", "b"})
	if err == nil || !strings.Contains(err.Error(), "dial failed") {
		t.Fatalf("全部失败错误 = %v", err)
	}
	waitConnectionClosed(t, failed)
}

func TestRacerCallerCancelClosesLateConnection(t *testing.T) {
	late := newFakeConnection()
	r, _ := NewRacer(func(ctx context.Context, _ string) (Connection, error) {
		<-ctx.Done()
		return late, nil
	}, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := r.Dial(ctx, []string{"late"}); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("取消错误 = %v", err)
	}
	waitConnectionClosed(t, late)
}

func TestRacerValidation(t *testing.T) {
	if _, err := NewRacer(nil, nil); err == nil {
		t.Fatal("nil DialFunc 应报错")
	}
	if _, err := NewWebSocketRacer(nil, nil); err == nil {
		t.Fatal("nil Dialer 应报错")
	}
	var racer *Racer
	if _, err := racer.Dial(nil, []string{"a"}); err == nil {
		t.Fatal("nil Racer 应报错")
	}
	r, _ := NewRacer(func(context.Context, string) (Connection, error) {
		return nil, nil
	}, nil)
	if _, err := r.Dial(context.Background(), nil); err == nil {
		t.Fatal("空地址应报错")
	}
}

func TestRacerWebSocket(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{transport.Subprotocol}})
		if err == nil {
			defer ws.CloseNow()
		}
	}))
	defer srv.Close()
	dialer, err := transport.NewDialer(transport.Config{})
	if err != nil {
		t.Fatal(err)
	}
	r, err := NewWebSocketRacer(dialer, nil)
	if err != nil {
		t.Fatal(err)
	}
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	result, err := r.Dial(ctx, []string{"ws://127.0.0.1:1/ws", url})
	if err != nil {
		t.Fatal(err)
	}
	defer result.Conn.CloseNow()
	if result.URL != url {
		t.Fatalf("成功地址 = %q, want %q", result.URL, url)
	}
}
