package drain_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"

	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/internal/discovery"
	"github.com/xiaofeng/im/server/internal/gateway/conn"
	"github.com/xiaofeng/im/server/internal/gateway/connmanager"
	"github.com/xiaofeng/im/server/internal/gateway/drain"
)

// 编译期确认 discovery.Registry 满足摘除接口。
var _ drain.Registry = (*discovery.Registry)(nil)

// ---------- 测试辅助 ----------

var connSeq atomic.Int64

// testConn 是可注入关闭确认延迟的 Conn。Close 后 closed 立即为 true
// （与 WSConn 一致），WaitClosed 按 closeDelay 延迟关闭（模拟关闭帧送出）。
type testConn struct {
	id        int64
	meta      conn.Meta
	waitCh    chan struct{}
	closeOnce sync.Once
	closeWait time.Duration
	never     bool // WaitClosed 永不关闭

	mu       sync.Mutex
	closed   bool
	code     int
	reason   string
	closes   int
	closedAt time.Time
}

func newTestConn(delay time.Duration) *testConn {
	id := connSeq.Add(1)
	return &testConn{
		id:        id,
		meta:      conn.Meta{UID: fmt.Sprintf("u%d", id), DeviceID: fmt.Sprintf("d%d", id)},
		waitCh:    make(chan struct{}),
		closeWait: delay,
	}
}

func (c *testConn) Send(context.Context, *framev1.Frame) error { return nil }
func (c *testConn) Close(code int, reason string) {
	c.mu.Lock()
	c.closes++
	if c.closed {
		c.mu.Unlock()
		return
	}
	c.closed = true
	c.code = code
	c.reason = reason
	c.closedAt = time.Now()
	c.mu.Unlock()

	c.closeOnce.Do(func() {
		if c.never {
			return
		}
		if c.closeWait > 0 {
			time.AfterFunc(c.closeWait, func() { close(c.waitCh) })
			return
		}
		close(c.waitCh)
	})
}
func (c *testConn) Closed() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed
}
func (c *testConn) ID() int64             { return c.id }
func (c *testConn) RemoteAddr() string    { return "stub" }
func (c *testConn) SetMeta(m conn.Meta)   { c.meta = m }
func (c *testConn) Meta() conn.Meta       { return c.meta }
func (c *testConn) LastActive() time.Time { return time.Now() }
func (c *testConn) WaitClosed() <-chan struct{} {
	return c.waitCh
}
func (c *testConn) closeCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closes
}
func (c *testConn) closeInfo() (closed bool, code int, reason string, at time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.closed, c.code, c.reason, c.closedAt
}

// pollConn 不实现 WaitClosed，用于验证轮询 Closed() 的退化路径。
type pollConn struct {
	id     int64
	meta   conn.Meta
	closed atomic.Bool
	code   atomic.Int64
	reason atomic.Value
}

func newPollConn() *pollConn {
	id := connSeq.Add(1)
	c := &pollConn{
		id:   id,
		meta: conn.Meta{UID: fmt.Sprintf("pu%d", id), DeviceID: fmt.Sprintf("pd%d", id)},
	}
	c.reason.Store("")
	return c
}
func (c *pollConn) Send(context.Context, *framev1.Frame) error { return nil }
func (c *pollConn) Close(code int, reason string) {
	c.code.Store(int64(code))
	c.reason.Store(reason)
	time.AfterFunc(20*time.Millisecond, func() { c.closed.Store(true) })
}
func (c *pollConn) Closed() bool          { return c.closed.Load() }
func (c *pollConn) ID() int64             { return c.id }
func (c *pollConn) RemoteAddr() string    { return "poll" }
func (c *pollConn) SetMeta(m conn.Meta)   { c.meta = m }
func (c *pollConn) Meta() conn.Meta       { return c.meta }
func (c *pollConn) LastActive() time.Time { return time.Now() }

type fakeRegistry struct {
	mu    sync.Mutex
	calls int
	err   error
	block bool
	onCal func()
}

func (f *fakeRegistry) Deregister(ctx context.Context) error {
	f.mu.Lock()
	f.calls++
	f.mu.Unlock()
	if f.onCal != nil {
		f.onCal()
	}
	if f.block {
		<-ctx.Done()
		return ctx.Err()
	}
	return f.err
}
func (f *fakeRegistry) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

func newCM(t *testing.T) *connmanager.Manager {
	t.Helper()
	cm, err := connmanager.New()
	if err != nil {
		t.Fatal(err)
	}
	return cm
}

func addConn(t *testing.T, cm *connmanager.Manager, c conn.Conn) conn.Conn {
	t.Helper()
	if _, _, err := cm.Add(c); err != nil {
		t.Fatal(err)
	}
	return c
}

// ---------- 单元测试 ----------

func TestMigratingReason(t *testing.T) {
	cases := []struct {
		spread time.Duration
		want   string
	}{
		{0, `{"spread":1}`},
		{500 * time.Millisecond, `{"spread":1}`},
		{time.Second, `{"spread":1}`},
		{60 * time.Second, `{"spread":60}`},
		{90 * time.Second, `{"spread":90}`},
		{1500 * time.Millisecond, `{"spread":1}`},
	}
	for _, tc := range cases {
		got := drain.MigratingReason(tc.spread)
		if got != tc.want {
			t.Errorf("MigratingReason(%v) = %q, want %q", tc.spread, got, tc.want)
		}
		if len(got) > 123 {
			t.Errorf("关闭原因超过 123 字节: %q", got)
		}
		var m map[string]int
		if err := json.Unmarshal([]byte(got), &m); err != nil || m["spread"] < 1 {
			t.Errorf("关闭原因不是合法 JSON: %q err=%v", got, err)
		}
	}
}

func TestNewValidationAndDefaults(t *testing.T) {
	cm := newCM(t)
	if _, err := drain.New(nil, nil, drain.Config{}, nil); err == nil {
		t.Error("nil connmanager 应报错")
	}
	d, err := drain.New(cm, nil, drain.Config{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := d.Reason(); got != `{"spread":60}` {
		t.Errorf("默认 Reason = %q, want spread 60", got)
	}
	if d.Draining() {
		t.Error("创建后 Draining 应为 false")
	}
	if res := d.Result(); res != (drain.Result{}) {
		t.Errorf("未下线时 Result = %+v, want 零值", res)
	}
}

func TestDrainOrderAndBatches(t *testing.T) {
	cm := newCM(t)
	const n = 5
	stubs := make([]*testConn, 0, n)
	for i := 0; i < n; i++ {
		c := newTestConn(0)
		stubs = append(stubs, c)
		addConn(t, cm, c)
	}

	reg := &fakeRegistry{}
	// 摘除时连接应仍然全部在线、未被关闭。
	reg.onCal = func() {
		if got := cm.Len(); got != n {
			t.Errorf("摘除时连接数 = %d, want %d", got, n)
		}
		for _, c := range stubs {
			if c.closeCount() != 0 {
				t.Errorf("摘除先于关闭：连接已被关闭")
			}
		}
	}

	d, err := drain.New(cm, reg, drain.Config{
		BatchSize:     2,
		BatchInterval: 30 * time.Millisecond,
		Spread:        60 * time.Second,
		WaitTimeout:   time.Second,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}

	start := time.Now()
	if err := d.Drain(context.Background()); err != nil {
		t.Fatalf("Drain: %v", err)
	}
	elapsed := time.Since(start)
	// 5 条、每批 2 条 → 3 批，批间等待 2 次 = 60ms。
	if elapsed < 40*time.Millisecond {
		t.Errorf("批次间隔未生效，耗时 %v", elapsed)
	}

	if !d.Draining() {
		t.Error("Drain 后 Draining 应为 true")
	}
	if got := reg.callCount(); got != 1 {
		t.Errorf("Deregister 调用次数 = %d, want 1", got)
	}
	wantReason := `{"spread":60}`
	var earliest, latest time.Time
	for _, c := range stubs {
		if got := c.closeCount(); got != 1 {
			t.Errorf("conn %d Close 调用次数 = %d, want 1", c.id, got)
		}
		closed, code, reason, at := c.closeInfo()
		if !closed || code != drain.CloseMigrating || reason != wantReason {
			t.Errorf("conn %d 关闭 = %v/%d/%q, want 4011/%q", c.id, closed, code, reason, wantReason)
		}
		if earliest.IsZero() || at.Before(earliest) {
			earliest = at
		}
		if at.After(latest) {
			latest = at
		}
	}
	if latest.Sub(earliest) < 30*time.Millisecond {
		t.Errorf("连接关闭未分批展开: 跨度 %v", latest.Sub(earliest))
	}

	want := drain.Result{Total: n, Closed: n, Unclosed: 0, Deregistered: true}
	if got := d.Result(); got != want {
		t.Errorf("Result = %+v, want %+v", got, want)
	}
}

func TestDrainIdempotentConcurrent(t *testing.T) {
	cm := newCM(t)
	var stubs []*testConn
	for i := 0; i < 3; i++ {
		c := newTestConn(0)
		stubs = append(stubs, c)
		addConn(t, cm, c)
	}
	reg := &fakeRegistry{}
	d, err := drain.New(cm, reg, drain.Config{BatchInterval: time.Millisecond}, nil)
	if err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			errs[i] = d.Drain(context.Background())
		}(i)
	}
	wg.Wait()
	for i, err := range errs {
		if err != nil {
			t.Errorf("Drain[%d]: %v", i, err)
		}
	}
	if err := d.Drain(context.Background()); err != nil {
		t.Errorf("完成后重复 Drain: %v", err)
	}
	if got := reg.callCount(); got != 1 {
		t.Errorf("Deregister 调用次数 = %d, want 1", got)
	}
	for _, c := range stubs {
		if got := c.closeCount(); got != 1 {
			t.Errorf("重复下线不应重复 Close: got %d", got)
		}
	}
	want := drain.Result{Total: 3, Closed: 3, Deregistered: true}
	if got := d.Result(); got != want {
		t.Errorf("Result = %+v, want %+v", got, want)
	}
}

func TestDrainDeregisterErrorContinues(t *testing.T) {
	cm := newCM(t)
	c1 := newTestConn(0)
	c2 := newTestConn(0)
	addConn(t, cm, c1)
	addConn(t, cm, c2)

	regErr := errors.New("etcd unavailable")
	reg := &fakeRegistry{err: regErr}
	d, err := drain.New(cm, reg, drain.Config{BatchInterval: time.Millisecond}, nil)
	if err != nil {
		t.Fatal(err)
	}
	err = d.Drain(context.Background())
	if !errors.Is(err, regErr) {
		t.Errorf("Drain err = %v, want wrap %v", err, regErr)
	}
	for _, c := range []*testConn{c1, c2} {
		closed, code, _, _ := c.closeInfo()
		if !closed || code != drain.CloseMigrating {
			t.Errorf("摘除失败也应发 4011: closed=%v code=%d", closed, code)
		}
	}
	want := drain.Result{Total: 2, Closed: 2, Unclosed: 0, Deregistered: false}
	if got := d.Result(); got != want {
		t.Errorf("Result = %+v, want %+v", got, want)
	}
}

func TestDrainDeregisterTimeout(t *testing.T) {
	cm := newCM(t)
	c := newTestConn(0)
	addConn(t, cm, c)

	reg := &fakeRegistry{block: true}
	d, err := drain.New(cm, reg, drain.Config{
		DeregisterTimeout: 25 * time.Millisecond,
		BatchInterval:     time.Millisecond,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	err = d.Drain(context.Background())
	elapsed := time.Since(start)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Drain err = %v, want DeadlineExceeded", err)
	}
	if elapsed < 15*time.Millisecond || elapsed > 2*time.Second {
		t.Errorf("摘除超时耗时 = %v, want ~25ms", elapsed)
	}
	closed, code, _, _ := c.closeInfo()
	if !closed || code != drain.CloseMigrating {
		t.Errorf("摘除超时也应关闭连接: closed=%v code=%d", closed, code)
	}
	if got := d.Result(); got.Deregistered || got.Closed != 1 {
		t.Errorf("Result = %+v", got)
	}
}

func TestDrainWaitForCloseConfirmation(t *testing.T) {
	cm := newCM(t)
	const n = 3
	for i := 0; i < n; i++ {
		addConn(t, cm, newTestConn(25*time.Millisecond))
	}
	d, err := drain.New(cm, nil, drain.Config{
		BatchSize:     10,
		BatchInterval: time.Millisecond,
		WaitTimeout:   time.Second,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := d.Drain(context.Background()); err != nil {
		t.Fatalf("Drain: %v", err)
	}
	if elapsed := time.Since(start); elapsed < 15*time.Millisecond {
		t.Errorf("Drain 未等待 WaitClosed 就返回，耗时 %v", elapsed)
	}
	want := drain.Result{Total: n, Closed: n, Deregistered: true}
	if got := d.Result(); got != want {
		t.Errorf("Result = %+v, want %+v", got, want)
	}
}

func TestDrainWaitTimeout(t *testing.T) {
	cm := newCM(t)
	ok := newTestConn(0)
	hung := newTestConn(0)
	hung.never = true
	addConn(t, cm, ok)
	addConn(t, cm, hung)

	d, err := drain.New(cm, nil, drain.Config{
		BatchSize:     10,
		BatchInterval: time.Millisecond,
		WaitTimeout:   40 * time.Millisecond,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	err = d.Drain(context.Background())
	elapsed := time.Since(start)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Drain err = %v, want DeadlineExceeded", err)
	}
	if elapsed < 30*time.Millisecond || elapsed > 2*time.Second {
		t.Errorf("等待超时耗时 = %v, want ~40ms", elapsed)
	}
	want := drain.Result{Total: 2, Closed: 1, Unclosed: 1, Deregistered: true}
	if got := d.Result(); got != want {
		t.Errorf("Result = %+v, want %+v", got, want)
	}
	if closed, code, _, _ := hung.closeInfo(); !closed || code != drain.CloseMigrating {
		t.Errorf("未确认关闭的连接也应已发 4011: %v/%d", closed, code)
	}
}

func TestDrainParentContextCanceledDuringWait(t *testing.T) {
	cm := newCM(t)
	hung := newTestConn(0)
	hung.never = true
	addConn(t, cm, hung)

	d, err := drain.New(cm, nil, drain.Config{
		WaitTimeout:   5 * time.Second,
		BatchInterval: time.Millisecond,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	start := time.Now()
	err = d.Drain(ctx)
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Drain err = %v, want DeadlineExceeded", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Errorf("应立即响应调用方 ctx 取消，耗时 %v", elapsed)
	}
	if got := d.Result(); got.Unclosed != 1 {
		t.Errorf("Result = %+v, want Unclosed 1", got)
	}
}

func TestDrainContextCanceledDuringBatchWait(t *testing.T) {
	cm := newCM(t)
	const n = 5
	stubs := make([]*testConn, 0, n)
	for i := 0; i < n; i++ {
		c := newTestConn(0)
		stubs = append(stubs, c)
		addConn(t, cm, c)
	}
	d, err := drain.New(cm, nil, drain.Config{
		BatchSize:     1,
		BatchInterval: time.Second,
		WaitTimeout:   time.Second,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	start := time.Now()
	err = d.Drain(ctx)
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Errorf("ctx 取消后不应继续等 BatchInterval，耗时 %v", elapsed)
	}
	// 所有连接仍应尽快收到 4011 并关闭。
	for _, c := range stubs {
		if closed, code, _, _ := c.closeInfo(); !closed || code != drain.CloseMigrating {
			t.Errorf("剩余连接未立即关闭: %v/%d", closed, code)
		}
	}
	if got := d.Result(); got.Closed != n {
		t.Errorf("Result = %+v, want Closed %d (err=%v)", got, n, err)
	}
}

func TestDrainPollClosedFallback(t *testing.T) {
	cm := newCM(t)
	c := newPollConn()
	addConn(t, cm, c)
	d, err := drain.New(cm, nil, drain.Config{
		WaitTimeout:   time.Second,
		BatchInterval: time.Millisecond,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	if err := d.Drain(context.Background()); err != nil {
		t.Fatalf("Drain: %v", err)
	}
	if elapsed := time.Since(start); elapsed < 10*time.Millisecond {
		t.Errorf("未等待轮询到 Closed()，耗时 %v", elapsed)
	}
	if got := d.Result(); got.Total != 1 || got.Closed != 1 || got.Unclosed != 0 {
		t.Errorf("Result = %+v", got)
	}
}

// ---------- 真实 WebSocket 端到端 ----------

type wsClientResult struct {
	code   websocket.StatusCode
	reason string
	err    error
}

func TestGracefulDrainRealWebSocketNo1006(t *testing.T) {
	cm := newCM(t)
	var serverSeq atomic.Int64
	var closeCallbacks atomic.Int64

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{})
		if err != nil {
			return
		}
		id := serverSeq.Add(1)
		var c *conn.WSConn
		var err2 error
		c, err2 = conn.NewWSConn(ws, id, r.RemoteAddr, conn.DefaultWSConfig(),
			func(context.Context, conn.Conn, *framev1.Frame) error { return nil },
			func(c conn.Conn) {
				cm.Remove(c)
				closeCallbacks.Add(1)
			})
		if err2 != nil {
			_ = ws.Close(websocket.StatusInternalError, "")
			return
		}
		c.SetMeta(conn.Meta{
			UID:      fmt.Sprintf("u%d", id),
			DeviceID: fmt.Sprintf("d%d", id),
		})
		if _, _, err := cm.Add(c); err != nil {
			c.Close(1001, "add failed")
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)
	url := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"

	const n = 6
	results := make(chan wsClientResult, n)
	for i := 0; i < n; i++ {
		ws, _, err := websocket.Dial(context.Background(), url, nil)
		if err != nil {
			t.Fatalf("dial %d: %v", i, err)
		}
		t.Cleanup(func() { _ = ws.Close(websocket.StatusNormalClosure, "") })
		go func(ws *websocket.Conn) {
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			for {
				_, _, err := ws.Read(ctx)
				if err == nil {
					continue
				}
				var ce websocket.CloseError
				if errors.As(err, &ce) {
					results <- wsClientResult{code: ce.Code, reason: ce.Reason}
				} else {
					results <- wsClientResult{err: err}
				}
				return
			}
		}(ws)
	}

	deadline := time.Now().Add(3 * time.Second)
	for cm.Len() != n {
		if time.Now().After(deadline) {
			t.Fatalf("等待 %d 条连接注册超时，当前 %d", n, cm.Len())
		}
		time.Sleep(time.Millisecond)
	}

	reg := &fakeRegistry{}
	reg.onCal = func() {
		if cm.Len() != n {
			t.Errorf("摘除时连接数 = %d, want %d", cm.Len(), n)
		}
	}

	d, err := drain.New(cm, reg, drain.Config{
		BatchSize:     2,
		BatchInterval: 5 * time.Millisecond,
		Spread:        60 * time.Second,
		WaitTimeout:   5 * time.Second,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := d.Drain(context.Background()); err != nil {
		t.Fatalf("Drain: %v", err)
	}

	want := drain.Result{Total: n, Closed: n, Unclosed: 0, Deregistered: true}
	if got := d.Result(); got != want {
		t.Errorf("Result = %+v, want %+v", got, want)
	}

	// 每条客户端都必须收到 4011 关闭帧（不能是 1006 异常断开）。
	for i := 0; i < n; i++ {
		select {
		case r := <-results:
			if r.err != nil {
				t.Errorf("客户端 %d 未收到关闭帧: %v", i, r.err)
				continue
			}
			if int(r.code) == 1006 {
				t.Errorf("客户端 %d 收到 1006（服务器未送关闭帧就退出）", i)
			}
			if int(r.code) != drain.CloseMigrating {
				t.Errorf("客户端 %d 关闭码 = %d, want 4011", i, r.code)
			}
			if r.reason != `{"spread":60}` {
				t.Errorf("客户端 %d 关闭原因 = %q, want {\"spread\":60}", i, r.reason)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("等待第 %d 个客户端关闭结果超时", i)
		}
	}
	if cm.Len() != 0 {
		t.Errorf("Drain 返回后 ConnManager 仍有 %d 条连接", cm.Len())
	}
	if got := closeCallbacks.Load(); got != n {
		t.Errorf("onClose 回调次数 = %d, want %d", got, n)
	}
}
