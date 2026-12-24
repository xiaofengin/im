package api

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/internal/config"
)

func testCfg() *config.Config {
	cfg := config.Default()
	cfg.API.Keys = map[string]string{"k1": "secret-one"}
	return cfg
}

func signedRequest(method, target, key, secret, nonce string, body []byte, ts time.Time) *http.Request {
	req := httptest.NewRequest(method, target, bytes.NewReader(body))
	tsStr := strconv.FormatInt(ts.Unix(), 10)
	req.Header.Set(HeaderAPIKey, key)
	req.Header.Set(HeaderTimestamp, tsStr)
	if nonce != "" {
		req.Header.Set(HeaderNonce, nonce)
	}
	req.Header.Set(HeaderSignature, Sign(secret, method, req.URL.RequestURI(), tsStr, nonce, body))
	return req
}

func doRequest(h http.Handler, r *http.Request) (*httptest.ResponseRecorder, map[string]any) {
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	var m map[string]any
	_ = json.Unmarshal(w.Body.Bytes(), &m)
	return w, m
}

func TestHMACAuthAndMiddleware(t *testing.T) {
	cfg := testCfg()
	var gotPeer string
	srv, err := NewServer(ServerOptions{
		Config: staticConfig{cfg},
		Single: stubSingleCreator{fn: func(_ context.Context, _, peer string) (*channelv1.Conversation, error) {
			gotPeer = peer
			return &channelv1.Conversation{Cid: "s:a:" + peer}, nil
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()

	w, m := doRequest(h, signedRequest(http.MethodGet, "/healthz", "", "", "", nil, time.Now()))
	if w.Code != http.StatusOK || m["status"] != "ok" {
		t.Fatalf("healthz = %d %v", w.Code, m)
	}
	w, _ = doRequest(h, httptest.NewRequest(http.MethodGet, "/openapi.json", nil))
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "\"openapi\"") {
		t.Fatalf("openapi.json = %d", w.Code)
	}

	body := []byte(`{"type":"single","uid_a":"a","uid_b":"b"}`)
	w, _ = doRequest(h, httptest.NewRequest(http.MethodPost, "/api/v1/conversations", bytes.NewReader(body)))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("无鉴权状态码 = %d, want 401", w.Code)
	}

	now := time.Now()
	w, m = doRequest(h, signedRequest(http.MethodPost, "/api/v1/conversations", "k1", "secret-one", "n1", body, now))
	if w.Code != http.StatusOK || gotPeer != "b" {
		t.Fatalf("正常签名请求失败 = %d %v (peer=%s)", w.Code, m, gotPeer)
	}

	// 重放同一 nonce 拒绝
	w, _ = doRequest(h, signedRequest(http.MethodPost, "/api/v1/conversations", "k1", "secret-one", "n1", body, now))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("重放 nonce 状态码 = %d, want 401", w.Code)
	}

	// 错误密钥签名拒绝
	w, _ = doRequest(h, signedRequest(http.MethodPost, "/api/v1/conversations", "k1", "wrong-secret", "", body, now))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("错误密钥状态码 = %d, want 401", w.Code)
	}

	// 篡改 body 后签名失效
	tamperedBody := `{"type":"single","uid_a":"a","uid_b":"evil"}`
	tampered := signedRequest(http.MethodPost, "/api/v1/conversations", "k1", "secret-one", "n2", body, now)
	tampered.Body = io.NopCloser(strings.NewReader(tamperedBody))
	tampered.ContentLength = int64(len(tamperedBody))
	w, _ = doRequest(h, tampered)
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("篡改 body 状态码 = %d, want 401", w.Code)
	}

	// 超窗口时间戳拒绝
	w, _ = doRequest(h, signedRequest(http.MethodPost, "/api/v1/conversations", "k1", "secret-one", "n3", body, now.Add(-10*time.Minute)))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("过期时间戳状态码 = %d, want 401", w.Code)
	}

	// 未知 key 拒绝
	w, _ = doRequest(h, signedRequest(http.MethodPost, "/api/v1/conversations", "unknown", "x", "", body, now))
	if w.Code != http.StatusUnauthorized {
		t.Fatalf("未知 key 状态码 = %d, want 401", w.Code)
	}

	// query 参数纳入签名
	w, _ = doRequest(h, signedRequest(http.MethodGet, "/api/v1/conversations?x=1", "k1", "secret-one", "", nil, now))
	if w.Code != http.StatusMethodNotAllowed {
		// 若签名通过则进入 mux，GET 不允许 -> 405；若签名失败会 401
		t.Fatalf("带 query 正确签名状态码 = %d, want 405", w.Code)
	}
}

func TestRateLimitPerKeyAndHotReload(t *testing.T) {
	cfg := testCfg()
	cfg.API.RatePerSecond = 1
	cfg.API.RateBurst = 2
	limiter := newKeyLimiter(staticConfig{cfg})
	if !limiter.allow("k1") || !limiter.allow("k1") {
		t.Fatal("burst 内两次请求应放行")
	}
	if limiter.allow("k1") {
		t.Fatal("超出 burst 应拒绝")
	}
	if !limiter.allow("k2") {
		t.Fatal("不同 key 的令牌桶互不影响")
	}

	// 热更新调高 rate 后复用已有桶会触发 SetRate
	cfg.API.RatePerSecond = 100
	limiter.mu.Lock()
	kb := limiter.buckets["k1"]
	kb.lastSeen = limiter.now()
	limiter.mu.Unlock()
	limiter.allow("k1")
	limiter.mu.Lock()
	gotRate := limiter.buckets["k1"].rate
	limiter.mu.Unlock()
	if gotRate != 100 {
		t.Fatalf("热更新 rate = %v, want 100", gotRate)
	}
}

type stubSingleCreator struct {
	fn func(ctx context.Context, a, b string) (*channelv1.Conversation, error)
}

func (s stubSingleCreator) CreateConversation(ctx context.Context, a, b string) (*channelv1.Conversation, error) {
	return s.fn(ctx, a, b)
}

type fakeLogicCaller struct {
	calls []string
	err   error
}

func (f *fakeLogicCaller) Call(_ context.Context, uid, role string, cmd framev1.Cmd, req, resp proto.Message) error {
	f.calls = append(f.calls, fmt.Sprintf("%s:%s:%d", uid, role, cmd))
	if f.err != nil {
		return f.err
	}
	if out, ok := resp.(*channelv1.Conversation); ok {
		out.Cid = "s:x:y"
	}
	return nil
}

func TestRemoteCreatorsUseLogicCaller(t *testing.T) {
	caller := &fakeLogicCaller{}
	srv, err := NewServer(ServerOptions{Config: staticConfig{testCfg()}, Logic: caller})
	if err != nil {
		t.Fatal(err)
	}
	body := []byte(`{"type":"single","uid_a":"u1","uid_b":"u2"}`)
	w, _ := doRequest(srv.Handler(), signedRequest(http.MethodPost, "/api/v1/conversations", "k1", "secret-one", "", body, time.Now()))
	if w.Code != http.StatusOK {
		t.Fatalf("REST 调用 Logic 失败: %d %s", w.Code, w.Body.String())
	}
	if len(caller.calls) != 1 || caller.calls[0] != "u1:user:501" {
		t.Fatalf("LogicCaller 调用参数 = %v", caller.calls)
	}
}
