package api

import (
	"bytes"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestJWTExactWhitelistRejectsTraversalAndSubpaths(t *testing.T) {
	cfg := testCfg()
	cfg.API.Keys = map[string]string{"k1": "secret-one"}
	provider := staticConfig{cfg: cfg}
	a := newHMACAuth(provider, stubVerifier{})

	reached := false
	inner := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reached = true
		if p, ok := r.Context().Value(principalContextKey{}).(string); !ok || p != "jwt:user-from-jwt" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	h := a.wrap(inner)

	allowed := []string{
		"/api/v1/files/uploads", "/api/v1/files/parts", "/api/v1/files/complete",
		"/api/v1/files/abort", "/api/v1/files/download", "/api/v1/metrics/sdk",
	}
	for _, p := range allowed {
		reached = false
		req := httptest.NewRequest(http.MethodPost, p, nil)
		req.Header.Set("Authorization", "Bearer valid-jwt")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusOK || !reached {
			t.Fatalf("exact allowed path %s rejected: code=%d reached=%v", p, w.Code, reached)
		}
	}

	forbidden := []string{
		"/api/v1/files/../users",
		"/api/v1/files/%2e%2e/users",
		"/api/v1/files/uploads/../download",
		"/api/v1/files//uploads",
		"/api/v1//files/uploads",
		"/api/v1/files/uploads/extra",
		"/api/v1/files/admin",
		"/api/v1/metrics/sdk/",
		"/api/v1/metrics/sdk/extra",
		"/api/v1/users",
		"/api/v1/tokens",
	}
	for _, p := range forbidden {
		reached = false
		req := httptest.NewRequest(http.MethodPost, p, nil)
		req.Header.Set("Authorization", "Bearer valid-jwt")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		if w.Code != http.StatusUnauthorized || reached {
			t.Errorf("path %q with Bearer must fail 401 without reaching handler, got code=%d reached=%v", p, w.Code, reached)
		}
	}
}

type trackingBody struct {
	readCalled bool
	r          io.Reader
}

func (b *trackingBody) Read(p []byte) (int, error) {
	b.readCalled = true
	return b.r.Read(p)
}
func (b *trackingBody) Close() error { return nil }

func TestUnauthenticatedRequestRejectedBeforeReadingBody(t *testing.T) {
	cfg := testCfg()
	cfg.API.Keys = map[string]string{"k1": "secret-one"}
	a := newHMACAuth(staticConfig{cfg: cfg}, nil)
	h := a.wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))

	tb := &trackingBody{r: bytes.NewReader(make([]byte, 65536))}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/users", nil)
	req.Body = tb
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusUnauthorized || tb.readCalled {
		t.Fatalf("missing HMAC headers should 401 before body read: code=%d readCalled=%v", w.Code, tb.readCalled)
	}
}

func TestJWTRouteBodySizeLimitedByMaxBodyBytes(t *testing.T) {
	cfg := testCfg()
	cfg.API.MaxBodyBytes = 1024
	a := newHMACAuth(staticConfig{cfg: cfg}, stubVerifier{})
	h := a.wrap(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, err := io.ReadAll(r.Body); err != nil {
			w.WriteHeader(http.StatusRequestEntityTooLarge)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))

	small := httptest.NewRequest(http.MethodPost, "/api/v1/files/uploads", strings.NewReader(strings.Repeat("a", 512)))
	small.Header.Set("Authorization", "Bearer valid-jwt")
	ws := httptest.NewRecorder()
	h.ServeHTTP(ws, small)
	if ws.Code != http.StatusOK {
		t.Fatalf("small JWT body rejected: %d", ws.Code)
	}

	big := httptest.NewRequest(http.MethodPost, "/api/v1/files/uploads", strings.NewReader(strings.Repeat("a", 4096)))
	big.Header.Set("Authorization", "Bearer valid-jwt")
	wb := httptest.NewRecorder()
	h.ServeHTTP(wb, big)
	if wb.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized JWT body should be limited: got %d", wb.Code)
	}
}

func TestNonceReplayLengthBoundAndAmortizedSweep(t *testing.T) {
	cfg := testCfg()
	cfg.API.Keys = map[string]string{"k1": "secret-one"}
	a := newHMACAuth(staticConfig{cfg: cfg}, nil)
	now := time.Unix(1700000000, 0)
	a.now = func() time.Time { return now }
	h := a.wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) }))

	send := func(nonce string) *httptest.ResponseRecorder {
		body := []byte(`{"x":1}`)
		req := httptest.NewRequest(http.MethodPost, "/api/v1/users", bytes.NewReader(body))
		req.Header.Set(HeaderAPIKey, "k1")
		req.Header.Set(HeaderTimestamp, fmt.Sprint(now.Unix()))
		req.Header.Set(HeaderNonce, nonce)
		req.Header.Set(HeaderSignature, Sign("secret-one", req.Method, req.URL.RequestURI(), fmt.Sprint(now.Unix()), nonce, body))
		w := httptest.NewRecorder()
		h.ServeHTTP(w, req)
		return w
	}

	if w := send("nonce-fixed"); w.Code != http.StatusOK {
		t.Fatalf("first request failed: %d", w.Code)
	}
	wReplay := send("nonce-fixed")
	if wReplay.Code != http.StatusUnauthorized {
		t.Fatalf("replay should be 401, got %d", wReplay.Code)
	}
	longNonce := strings.Repeat("x", 129)
	if w := send(longNonce); w.Code != http.StatusUnauthorized {
		t.Fatalf("oversized nonce should 401: got %d", w.Code)
	}

	// 验证 checkNonce 摊销清扫：sweepInterval 内不重复全表扫，但过期条目命中判断仍放行新占用。
	b := newHMACAuth(staticConfig{cfg: cfg}, nil)
	t0 := time.Unix(1000, 0)
	if !b.checkNonce("stale", t0, time.Minute) {
		t.Fatal("initial nonce failed")
	}
	// 推进 10 秒（小于 sweepInterval=30s），验证间隔内尚未全表清扫但新 key 可用。
	if !b.checkNonce("recent", t0.Add(10*time.Second), time.Minute) {
		t.Fatal("second nonce failed")
	}
	// 手动放入一个已过期但未清扫的 key，验证 exp 判断不会误拒绝。
	b.nonces["expired-unswept"] = t0.Add(5 * time.Second)
	if !b.checkNonce("expired-unswept", t0.Add(15*time.Second), time.Minute) {
		t.Fatal("expired entry still in map must not block reuse")
	}
	if _, exists := b.nonces["stale"]; !exists {
		t.Fatal("within sweep interval old keys should not be swept yet (amortized cleanup)")
	}
	// 推进超过 sweepInterval 后触发清扫并清除过期残留。
	if !b.checkNonce("trigger-sweep", t0.Add(70*time.Second), time.Minute) {
		t.Fatal("sweep trigger nonce failed")
	}
	if _, exists := b.nonces["stale"]; exists {
		t.Fatal("expired keys not cleaned after sweep interval elapsed")
	}

	// 并发安全冒烟（配合 -race）。
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(n int) {
			defer wg.Done()
			b.checkNonce(fmt.Sprintf("c-%d", n%4), now.Add(2*time.Minute), time.Minute)
		}(i)
	}
	wg.Wait()
}
