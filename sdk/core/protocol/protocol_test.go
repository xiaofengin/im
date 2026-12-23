package protocol

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"github.com/xiaofeng/im/sdk/core/transport"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
)

type fakeTransport struct {
	reads     chan []byte
	readErr   chan error
	writes    chan []byte
	closed    chan struct{}
	closeOnce sync.Once
	writeErr  error

	mu          sync.Mutex
	closeCode   transport.CloseCode
	closeReason string
}

func newFakeTransport() *fakeTransport {
	return &fakeTransport{
		reads: make(chan []byte, 128), readErr: make(chan error, 1),
		writes: make(chan []byte, 128), closed: make(chan struct{}),
	}
}

func (f *fakeTransport) Read(ctx context.Context) ([]byte, error) {
	select {
	case data := <-f.reads:
		return data, nil
	case err := <-f.readErr:
		return nil, err
	case <-f.closed:
		return nil, &transport.CloseError{Code: transport.CloseNormal}
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (f *fakeTransport) Write(ctx context.Context, data []byte) error {
	if f.writeErr != nil {
		return f.writeErr
	}
	select {
	case f.writes <- append([]byte(nil), data...):
		return nil
	case <-f.closed:
		return &transport.CloseError{Code: transport.CloseAbnormal}
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (f *fakeTransport) Close(code transport.CloseCode, reason string) error {
	f.mu.Lock()
	f.closeCode, f.closeReason = code, reason
	f.mu.Unlock()
	return nil
}

func (f *fakeTransport) CloseNow() error {
	f.closeOnce.Do(func() { close(f.closed) })
	return nil
}

func (f *fakeTransport) inject(t *testing.T, frame *framev1.Frame) {
	t.Helper()
	data, err := Marshal(frame)
	if err != nil {
		t.Fatal(err)
	}
	f.reads <- data
}

func (f *fakeTransport) nextFrame(t *testing.T) *framev1.Frame {
	t.Helper()
	select {
	case data := <-f.writes:
		frame, err := Unmarshal(data)
		if err != nil {
			t.Fatal(err)
		}
		return frame
	case <-time.After(2 * time.Second):
		t.Fatal("等待客户端写帧超时")
		return nil
	}
}

func requestAsync(c *Conn, cmd framev1.Cmd, value string) (<-chan error, *wrapperspb.StringValue) {
	errCh := make(chan error, 1)
	resp := &wrapperspb.StringValue{}
	go func() {
		errCh <- c.Request(context.Background(), cmd, wrapperspb.String(value), resp)
	}()
	return errCh, resp
}

func TestNewConnValidation(t *testing.T) {
	if _, err := NewConn(nil, Options{}); err == nil {
		t.Fatal("nil Transport 应报错")
	}
	if _, err := NewConn(newFakeTransport(), Options{RequestTimeout: -1}); err == nil {
		t.Fatal("负 RequestTimeout 应报错")
	}
	if _, err := NewConn(newFakeTransport(), Options{EventBuffer: -1}); err == nil {
		t.Fatal("负 EventBuffer 应报错")
	}
	var nilConn *Conn
	if err := nilConn.Request(nil, framev1.Cmd_CMD_PING, nil, nil); !errors.Is(err, ErrClosed) {
		t.Fatalf("nil Request = %v", err)
	}
	if err := nilConn.Close(); err != nil {
		t.Fatal(err)
	}
	if err := nilConn.CloseNow(); err != nil {
		t.Fatal(err)
	}
	if !errors.Is(nilConn.Err(), ErrClosed) {
		t.Fatal("nil Err 应返回 ErrClosed")
	}
}

func TestRequestSuccessAndRPCError(t *testing.T) {
	tr := newFakeTransport()
	c, err := NewConn(tr, Options{})
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()

	errCh, resp := requestAsync(c, framev1.Cmd_CMD_AUTH, "request")
	req := tr.nextFrame(t)
	if req.ReqId != 1 || req.Cmd != uint32(framev1.Cmd_CMD_AUTH) || req.Flags != 0 {
		t.Fatalf("请求帧 = %+v", req)
	}
	tr.inject(t, &framev1.Frame{
		Cmd: req.Cmd, ReqId: req.ReqId, Flags: uint32(framev1.FrameFlag_FLAG_RESPONSE),
		Body: mustStringPB(t, "response"),
	})
	if err := <-errCh; err != nil || resp.Value != "response" {
		t.Fatalf("Request = %q, %v", resp.Value, err)
	}

	errCh, _ = requestAsync(c, framev1.Cmd_CMD_SEND_MSG, "again")
	req = tr.nextFrame(t)
	tr.inject(t, &framev1.Frame{
		Cmd: req.Cmd, ReqId: req.ReqId, Flags: uint32(framev1.FrameFlag_FLAG_RESPONSE),
		Code: int32(commonv1.Code_CODE_TOKEN_EXPIRED), Msg: "expired",
	})
	var rpcErr *RPCError
	if err := <-errCh; !errors.As(err, &rpcErr) || rpcErr.Code != commonv1.Code_CODE_TOKEN_EXPIRED || rpcErr.Msg != "expired" {
		t.Fatalf("RPC 错误 = %#v", err)
	}
}

func TestRequestTimeoutAndLateResponse(t *testing.T) {
	tr := newFakeTransport()
	c, err := NewConn(tr, Options{RequestTimeout: 30 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	defer c.CloseNow()
	errCh, _ := requestAsync(c, framev1.Cmd_CMD_PING, "timeout")
	req := tr.nextFrame(t)
	if err := <-errCh; !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("超时错误 = %v", err)
	}
	c.pendingMu.Lock()
	pending := len(c.pending)
	c.pendingMu.Unlock()
	if pending != 0 {
		t.Fatalf("超时后 pending = %d", pending)
	}
	tr.inject(t, &framev1.Frame{Cmd: req.Cmd, ReqId: req.ReqId, Flags: uint32(framev1.FrameFlag_FLAG_RESPONSE)})
	select {
	case ev := <-c.events:
		t.Fatalf("迟到响应不应进入事件流: %+v", ev)
	case <-time.After(30 * time.Millisecond):
	}
}

func TestRequestCanceledBeforeWrite(t *testing.T) {
	tr := newFakeTransport()
	c, _ := NewConn(tr, Options{})
	defer c.CloseNow()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := c.Request(ctx, framev1.Cmd_CMD_PING, nil, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("取消错误 = %v", err)
	}
	select {
	case data := <-tr.writes:
		t.Fatalf("取消后不应写帧: %x", data)
	default:
	}
}

func TestPendingIsolatedByConnection(t *testing.T) {
	tr1, tr2 := newFakeTransport(), newFakeTransport()
	c1, _ := NewConn(tr1, Options{})
	c2, _ := NewConn(tr2, Options{})
	defer c1.CloseNow()
	defer c2.CloseNow()
	err1, resp1 := requestAsync(c1, framev1.Cmd_CMD_PING, "one")
	err2, resp2 := requestAsync(c2, framev1.Cmd_CMD_PING, "two")
	req1, req2 := tr1.nextFrame(t), tr2.nextFrame(t)
	if req1.ReqId != 1 || req2.ReqId != 1 {
		t.Fatalf("req_id = %d/%d, want 1/1", req1.ReqId, req2.ReqId)
	}
	tr2.inject(t, &framev1.Frame{Cmd: req2.Cmd, ReqId: 1, Flags: 2, Body: mustStringPB(t, "second")})
	if err := <-err2; err != nil || resp2.Value != "second" {
		t.Fatalf("连接 2 = %q, %v", resp2.Value, err)
	}
	tr1.inject(t, &framev1.Frame{Cmd: req1.Cmd, ReqId: 1, Flags: 2, Body: mustStringPB(t, "first")})
	if err := <-err1; err != nil || resp1.Value != "first" {
		t.Fatalf("连接 1 = %q, %v", resp1.Value, err)
	}
}

func TestConcurrentRequestsOutOfOrder(t *testing.T) {
	tr := newFakeTransport()
	c, _ := NewConn(tr, Options{})
	defer c.CloseNow()
	const count = 24
	type result struct {
		index int
		value string
		err   error
	}
	results := make(chan result, count)
	for i := range count {
		go func() {
			var resp wrapperspb.StringValue
			err := c.Request(context.Background(), framev1.Cmd_CMD_PING,
				wrapperspb.String(fmt.Sprintf("%02d", i)), &resp)
			results <- result{index: i, value: resp.Value, err: err}
		}()
	}
	requests := make([]*framev1.Frame, count)
	for i := range count {
		requests[i] = tr.nextFrame(t)
	}
	for i := len(requests) - 1; i >= 0; i-- {
		req := requests[i]
		var input wrapperspb.StringValue
		if err := unmarshalRequest(req, &input); err != nil {
			t.Fatal(err)
		}
		tr.inject(t, &framev1.Frame{Cmd: req.Cmd, ReqId: req.ReqId, Flags: 2, Body: mustStringPB(t, input.Value)})
	}
	for range count {
		res := <-results
		if res.err != nil || res.value != fmt.Sprintf("%02d", res.index) {
			t.Fatalf("乱序响应 = %+v", res)
		}
	}
}

func TestCloseWakesPending(t *testing.T) {
	for _, now := range []bool{false, true} {
		t.Run(fmt.Sprintf("CloseNow=%v", now), func(t *testing.T) {
			tr := newFakeTransport()
			c, _ := NewConn(tr, Options{})
			errCh, _ := requestAsync(c, framev1.Cmd_CMD_PING, "pending")
			_ = tr.nextFrame(t)
			if now {
				_ = c.CloseNow()
			} else {
				_ = c.Close()
			}
			if err := <-errCh; !errors.Is(err, ErrClosed) {
				t.Fatalf("pending 错误 = %v", err)
			}
			select {
			case <-c.done:
			case <-time.After(time.Second):
				t.Fatal("Done 未关闭")
			}
			if _, ok := <-c.events; ok {
				t.Fatal("events 未关闭")
			}
			if c.Err() == nil {
				t.Fatal("关闭后 Err 不能为空")
			}
		})
	}
}

func TestPushDispatchAndProtocolErrors(t *testing.T) {
	t.Run("服务端推送", func(t *testing.T) {
		tr := newFakeTransport()
		c, _ := NewConn(tr, Options{})
		defer c.CloseNow()
		push := &framev1.Frame{Cmd: uint32(framev1.Cmd_CMD_EVENT_PUSH), Body: []byte("event")}
		tr.inject(t, push)
		select {
		case got := <-c.events:
			if got.GetCmd() != push.GetCmd() || string(got.Body) != "event" {
				t.Fatalf("事件 = %+v", got)
			}
		case <-time.After(time.Second):
			t.Fatal("未收到服务端推送")
		}
	})

	t.Run("cmd 不匹配", func(t *testing.T) {
		tr := newFakeTransport()
		c, _ := NewConn(tr, Options{})
		defer c.CloseNow()
		errCh, _ := requestAsync(c, framev1.Cmd_CMD_PING, "x")
		req := tr.nextFrame(t)
		tr.inject(t, &framev1.Frame{Cmd: uint32(framev1.Cmd_CMD_SEND_MSG), ReqId: req.ReqId, Flags: 2})
		if err := <-errCh; err == nil {
			t.Fatal("cmd 不匹配应报错")
		}
	})

	t.Run("响应解码失败", func(t *testing.T) {
		tr := newFakeTransport()
		c, _ := NewConn(tr, Options{})
		defer c.CloseNow()
		errCh, _ := requestAsync(c, framev1.Cmd_CMD_PING, "x")
		req := tr.nextFrame(t)
		tr.inject(t, &framev1.Frame{Cmd: req.Cmd, ReqId: req.ReqId, Flags: 2, Body: []byte{0xff, 0xfe}})
		if err := <-errCh; err == nil {
			t.Fatal("响应解码失败应报错")
		}
	})

	t.Run("写失败清理", func(t *testing.T) {
		tr := newFakeTransport()
		tr.writeErr = errors.New("write failed")
		c, _ := NewConn(tr, Options{})
		defer c.CloseNow()
		if err := c.Request(context.Background(), framev1.Cmd_CMD_PING, nil, nil); err == nil {
			t.Fatal("写失败应报错")
		}
		c.pendingMu.Lock()
		defer c.pendingMu.Unlock()
		if len(c.pending) != 0 {
			t.Fatal("写失败后 pending 未清理")
		}
	})

	t.Run("坏帧关闭连接", func(t *testing.T) {
		tr := newFakeTransport()
		c, _ := NewConn(tr, Options{})
		errCh, _ := requestAsync(c, framev1.Cmd_CMD_PING, "x")
		_ = tr.nextFrame(t)
		tr.reads <- []byte{0xff, 0xfe}
		if err := <-errCh; err == nil {
			t.Fatal("坏帧应唤醒 pending 错误")
		}
		tr.mu.Lock()
		code := tr.closeCode
		tr.mu.Unlock()
		if code != transport.CloseProtocolError {
			t.Fatalf("关闭码 = %d", code)
		}
	})
}

func mustStringPB(t *testing.T, value string) []byte {
	t.Helper()
	data, err := proto.Marshal(wrapperspb.String(value))
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func unmarshalRequest(frame *framev1.Frame, msg *wrapperspb.StringValue) error {
	return proto.Unmarshal(frame.Body, msg)
}
