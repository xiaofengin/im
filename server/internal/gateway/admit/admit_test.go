package admit_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/gateway/admit"
	"github.com/xiaofeng/im/server/pkg/metrics"
)

// fakeProvider 提供可热切换的配置。
type fakeProvider struct {
	p atomic.Pointer[config.Config]
}

func (f *fakeProvider) Get() *config.Config  { return f.p.Load() }
func (f *fakeProvider) set(c *config.Config) { f.p.Store(c) }

func newProvider(cfg config.AdmitConfig) *fakeProvider {
	c := config.Default()
	c.Gateway.Admit = cfg
	f := &fakeProvider{}
	f.set(c)
	return f
}

func parseRetry(t *testing.T, reason string) int {
	t.Helper()
	if len(reason) > 123 {
		t.Fatalf("关闭原因 %d 字节, 超过 123", len(reason))
	}
	var v struct {
		RetryAfter int `json:"retry_after"`
	}
	if err := json.Unmarshal([]byte(reason), &v); err != nil {
		t.Fatalf("关闭原因不是合法 JSON %q: %v", reason, err)
	}
	return v.RetryAfter
}

// 桶满 burst 个就拒绝，拒绝时带 retry_after 与 JSON 关闭原因。
func TestBurstThenReject(t *testing.T) {
	provider := newProvider(config.AdmitConfig{
		HandshakeRate: 10, HandshakeBurst: 3,
		RetryAfterMinSec: 5, RetryAfterMaxSec: 5,
	})
	l, err := admit.New(provider)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 3; i++ {
		if d := l.Admit(); !d.Allowed {
			t.Fatalf("第 %d 次应放行", i+1)
		}
	}
	d := l.Admit()
	if d.Allowed {
		t.Fatal("第 4 次应被拒绝")
	}
	if d.RetryAfter != 5 {
		t.Errorf("RetryAfter = %d, want 5", d.RetryAfter)
	}
	if d.Reason != `{"retry_after":5}` {
		t.Errorf("Reason = %q", d.Reason)
	}
	if got := parseRetry(t, d.Reason); got != 5 {
		t.Errorf("解析 retry_after = %d, want 5", got)
	}
}

// retry_after 在配置区间内均匀取值（注入随机数验证边界）。
func TestRetryAfterRangeWithInjectedRand(t *testing.T) {
	provider := newProvider(config.AdmitConfig{
		HandshakeRate: 1, HandshakeBurst: 1,
		RetryAfterMinSec: 1, RetryAfterMaxSec: 10,
	})
	var mu sync.Mutex
	step := 0
	l, err := admit.New(provider, admit.WithRandIntN(func(n int) int {
		mu.Lock()
		defer mu.Unlock()
		if n != 10 {
			t.Errorf("randIntN 参数 = %d, want 10", n)
		}
		v := step % n
		step++
		return v
	}))
	if err != nil {
		t.Fatal(err)
	}
	if d := l.Admit(); !d.Allowed {
		t.Fatal("首次应放行")
	}
	for i := 0; i < 10; i++ {
		d := l.Admit()
		if d.Allowed {
			t.Fatalf("第 %d 次拒绝中不应放行", i)
		}
		want := 1 + i
		if d.RetryAfter != want {
			t.Errorf("第 %d 次 RetryAfter = %d, want %d", i, d.RetryAfter, want)
		}
		if got := parseRetry(t, d.Reason); got != want {
			t.Errorf("reason 解析 = %d, want %d", got, want)
		}
	}
}

// 真实随机源：取值始终在区间内，且多次拒绝不会退化成固定值。
func TestRetryAfterRangeWithRealRand(t *testing.T) {
	provider := newProvider(config.AdmitConfig{
		HandshakeRate: 1, HandshakeBurst: 1,
		RetryAfterMinSec: 2, RetryAfterMaxSec: 6,
	})
	l, err := admit.New(provider)
	if err != nil {
		t.Fatal(err)
	}
	if d := l.Admit(); !d.Allowed {
		t.Fatal("首次应放行")
	}
	seen := map[int]bool{}
	for i := 0; i < 200; i++ {
		d := l.Admit()
		if d.RetryAfter < 2 || d.RetryAfter > 6 {
			t.Fatalf("RetryAfter = %d, want [2,6]", d.RetryAfter)
		}
		seen[d.RetryAfter] = true
	}
	if len(seen) < 2 {
		t.Errorf("200 次随机只出现 %d 种取值，随机源可能未生效", len(seen))
	}
}

// 令牌桶按注入时钟补充：补充速率 10/s，100ms 才够 1 个。
func TestRefillWithClock(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	clock := func() time.Time { return now }

	provider := newProvider(config.AdmitConfig{
		HandshakeRate: 10, HandshakeBurst: 1,
		RetryAfterMinSec: 1, RetryAfterMaxSec: 1,
	})
	l, err := admit.New(provider, admit.WithClock(clock))
	if err != nil {
		t.Fatal(err)
	}
	if !l.Admit().Allowed {
		t.Fatal("首次应放行")
	}
	if l.Admit().Allowed {
		t.Fatal("令牌已耗尽应拒绝")
	}
	now = now.Add(50 * time.Millisecond) // 0.5 个令牌
	if l.Admit().Allowed {
		t.Fatal("不足 1 个令牌时不应放行")
	}
	now = now.Add(60 * time.Millisecond) // 累计 1.1 个令牌
	if !l.Admit().Allowed {
		t.Fatal("补足 1 个令牌后应放行")
	}
}

// 热更新：修改配置速率与 retry_after 区间，下一次握手即生效。
func TestHotReload(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	clock := func() time.Time { return now }

	provider := newProvider(config.AdmitConfig{
		HandshakeRate: 1, HandshakeBurst: 1,
		RetryAfterMinSec: 1, RetryAfterMaxSec: 1,
	})
	l, err := admit.New(provider, admit.WithClock(clock))
	if err != nil {
		t.Fatal(err)
	}
	if !l.Admit().Allowed {
		t.Fatal("首次应放行")
	}
	d := l.Admit()
	if d.Allowed || d.RetryAfter != 1 {
		t.Fatalf("应拒绝且 retry_after=1, got %+v", d)
	}

	// 调高速率到 100/s，并把 retry 区间改成固定 7。
	c := config.Default()
	c.Gateway.Admit = config.AdmitConfig{
		HandshakeRate: 100, HandshakeBurst: 1,
		RetryAfterMinSec: 7, RetryAfterMaxSec: 7,
	}
	provider.set(c)
	now = now.Add(10 * time.Millisecond) // 旧速率(1/s)只补 0.01 个；本次 Admit 触发 SetRate
	d = l.Admit()
	if d.Allowed {
		t.Fatal("切换速率的当次仍按旧速率补充，不应放行")
	}
	if d.RetryAfter != 7 {
		t.Errorf("热更新后 RetryAfter = %d, want 7", d.RetryAfter)
	}

	now = now.Add(20 * time.Millisecond) // 新速率 100/s × 20ms = 2 个，封顶 burst=1
	if !l.Admit().Allowed {
		t.Fatal("新速率生效后应放行")
	}
}

func TestNewValidation(t *testing.T) {
	provider := newProvider(config.AdmitConfig{
		HandshakeRate: 10, HandshakeBurst: 1,
		RetryAfterMinSec: 1, RetryAfterMaxSec: 1,
	})
	if _, err := admit.New(nil); err == nil {
		t.Error("nil provider 应报错")
	}
	c := config.Default()
	c.Gateway.Admit.HandshakeRate = 0
	p := &fakeProvider{}
	p.set(c)
	if _, err := admit.New(p); err == nil {
		t.Error("rate=0 应报错")
	}
	c = config.Default()
	c.Gateway.Admit.HandshakeBurst = 0
	p.set(c)
	if _, err := admit.New(p); err == nil {
		t.Error("burst=0 应报错")
	}
	// nil Option 不应 panic。
	if _, err := admit.New(provider, nil); err != nil {
		t.Errorf("nil option: %v", err)
	}
}

// 非法区间（min<1 或 max<min）防御性退化为固定值，不 panic。
func TestDefensiveRetryRange(t *testing.T) {
	provider := newProvider(config.AdmitConfig{
		HandshakeRate: 1, HandshakeBurst: 1,
		RetryAfterMinSec: 0, RetryAfterMaxSec: 0,
	})
	l, err := admit.New(provider)
	if err != nil {
		t.Fatal(err)
	}
	if d := l.Admit(); !d.Allowed {
		t.Fatal("首次应放行")
	}
	if d := l.Admit(); d.RetryAfter != 1 {
		t.Errorf("RetryAfter = %d, want 1", d.RetryAfter)
	}
}

// Check 超限时用 4010 + JSON 关闭原因关闭已升级的 WebSocket。
func TestCheckRejectsWebSocket(t *testing.T) {
	provider := newProvider(config.AdmitConfig{
		HandshakeRate: 0.01, HandshakeBurst: 1,
		RetryAfterMinSec: 3, RetryAfterMaxSec: 3,
	})
	l, err := admit.New(provider)
	if err != nil {
		t.Fatal(err)
	}
	if d := l.Admit(); !d.Allowed { // 耗尽唯一令牌
		t.Fatal("首次应放行")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		l.Check(ws) // 应拒绝并关闭
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, "ws"+srv.URL[len("http"):]+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()

	_, _, err = ws.Read(ctx)
	var ce websocket.CloseError
	if !errors.As(err, &ce) {
		t.Fatalf("应收到关闭帧, got %v", err)
	}
	if int(ce.Code) != admit.CloseOverloaded {
		t.Errorf("关闭码 = %d, want %d", ce.Code, admit.CloseOverloaded)
	}
	if got := parseRetry(t, ce.Reason); got != 3 {
		t.Errorf("retry_after = %d, want 3", got)
	}
}

// Check 放行时不做任何事，连接保持可用。
func TestCheckAllowsWebSocket(t *testing.T) {
	provider := newProvider(config.AdmitConfig{
		HandshakeRate: 10, HandshakeBurst: 10,
		RetryAfterMinSec: 1, RetryAfterMaxSec: 1,
	})
	l, err := admit.New(provider)
	if err != nil {
		t.Fatal(err)
	}

	allowed := make(chan bool, 1)
	mux := http.NewServeMux()
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		ok := l.Check(ws)
		allowed <- ok
		if ok {
			_ = ws.Close(websocket.StatusNormalClosure, "ok")
		}
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, "ws"+srv.URL[len("http"):]+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()

	if ok := <-allowed; !ok {
		t.Fatal("未超限时应放行")
	}
	_, _, err = ws.Read(ctx)
	var ce websocket.CloseError
	if !errors.As(err, &ce) || ce.Code != websocket.StatusNormalClosure {
		t.Fatalf("应收到正常关闭, got %v", err)
	}
}

// 准入指标：握手次数、拒绝次数与 4010 关闭码计数。
func TestMetricsHandshakeAndClose(t *testing.T) {
	metrics.Init()
	h0 := testutil.ToFloat64(metrics.HandshakeTotal)
	r0 := testutil.ToFloat64(metrics.AdmitRejectedTotal)
	c0 := testutil.ToFloat64(metrics.ConnCloseTotal.WithLabelValues("4010"))

	provider := newProvider(config.AdmitConfig{
		HandshakeRate: 0.01, HandshakeBurst: 1,
		RetryAfterMinSec: 1, RetryAfterMaxSec: 1,
	})
	l, err := admit.New(provider)
	if err != nil {
		t.Fatal(err)
	}
	if !l.Admit().Allowed {
		t.Fatal("首次应放行")
	}
	if l.Admit().Allowed {
		t.Fatal("令牌耗尽后应拒绝")
	}
	if got := testutil.ToFloat64(metrics.HandshakeTotal); got != h0+2 {
		t.Errorf("HandshakeTotal = %v, want %v", got, h0+2)
	}
	if got := testutil.ToFloat64(metrics.AdmitRejectedTotal); got != r0+1 {
		t.Errorf("AdmitRejectedTotal = %v, want %v", got, r0+1)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		l.Check(ws)
	})
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ws, _, err := websocket.Dial(ctx, "ws"+srv.URL[len("http"):]+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	if _, _, err := ws.Read(ctx); err == nil {
		t.Fatal("应被 4010 关闭")
	}

	if got := testutil.ToFloat64(metrics.HandshakeTotal); got != h0+3 {
		t.Errorf("Check 也应计入握手: HandshakeTotal = %v, want %v", got, h0+3)
	}
	if got := testutil.ToFloat64(metrics.AdmitRejectedTotal); got != r0+2 {
		t.Errorf("AdmitRejectedTotal = %v, want %v", got, r0+2)
	}
	if got := testutil.ToFloat64(metrics.ConnCloseTotal.WithLabelValues("4010")); got != c0+1 {
		t.Errorf("关闭码 4010 计数 = %v, want %v", got, c0+1)
	}
}
