package push

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xiaofeng/im/server/internal/config"
)

func testAPNsKey(t *testing.T) (*ecdsa.PrivateKey, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return key, string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
}

func TestAPNsSenderHTTP2AndES256JWT(t *testing.T) {
	priv, pemStr := testAPNsKey(t)
	var protoMajor atomic.Int32
	var seenJWT atomic.Value
	sawHeaders := false

	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		protoMajor.Store(int32(r.ProtoMajor))
		auth := r.Header.Get("Authorization")
		jwt := strings.TrimPrefix(auth, "bearer ")
		if strings.HasPrefix(auth, "bearer ") {
			seenJWT.Store(jwt)
		}
		if r.URL.Path != "/3/device/tok-apns-1" || r.Header.Get("apns-topic") != "com.test.im" ||
			r.Header.Get("apns-push-type") != "alert" || r.Header.Get("apns-collapse-id") != "s:a:b" {
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"reason":"BadHeaders"}`))
			return
		}
		sawHeaders = true
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		aps := body["aps"].(map[string]any)
		alert := aps["alert"].(map[string]any)
		if alert["title"] != "Bob" || alert["body"] != "hello" || aps["badge"].(float64) != 7 || body["cid"] != "s:a:b" {
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"reason":"BadPayload"}`))
			return
		}
		w.WriteHeader(200)
	}))
	srv.EnableHTTP2 = true
	srv.StartTLS()
	defer srv.Close()

	cfg := config.APNsConfig{
		KeyID: "KEY123", TeamID: "TEAM456", Topic: "com.test.im",
		PrivateKeyPEM: pemStr, BaseURL: srv.URL,
	}
	sender, err := NewAPNsSender(cfg, srv.Client(), func() time.Time { return time.Unix(1700000000, 0) })
	if err != nil {
		t.Fatal(err)
	}
	tgt := DevicePushTarget{
		Device: DeviceToken{Provider: "apns", Token: "tok-apns-1"},
		Title:  "Bob", Body: "hello", Badge: 7, CID: "s:a:b", Seq: 12, CollapseID: "s:a:b",
	}
	if err := sender.Send(context.Background(), tgt); err != nil {
		t.Fatalf("APNs Send 失败: %v", err)
	}
	if !sawHeaders || protoMajor.Load() != 2 {
		t.Fatalf("期望 HTTP/2 与正确请求头: proto=%d headers=%v", protoMajor.Load(), sawHeaders)
	}

	// 验签 JWT：ES256 原始 R||S 签名格式 + iss/iat/kid
	jwt := seenJWT.Load().(string)
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		t.Fatalf("JWT 段数错误: %d", len(parts))
	}
	var hdr map[string]string
	hb, _ := base64.RawURLEncoding.DecodeString(parts[0])
	_ = json.Unmarshal(hb, &hdr)
	if hdr["alg"] != "ES256" || hdr["kid"] != "KEY123" {
		t.Fatalf("JWT header 错误: %+v", hdr)
	}
	var claims map[string]any
	cb, _ := base64.RawURLEncoding.DecodeString(parts[1])
	_ = json.Unmarshal(cb, &claims)
	if claims["iss"] != "TEAM456" {
		t.Fatalf("JWT iss 错误: %+v", claims)
	}
	sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
	if len(sig) != 64 {
		t.Fatalf("ES256 签名长度应为 64 字节 R||S，实际 %d", len(sig))
	}
	digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if !ecdsa.Verify(&priv.PublicKey, digest[:], new(big.Int).SetBytes(sig[:32]), new(big.Int).SetBytes(sig[32:])) {
		t.Fatal("JWT ES256 验签失败")
	}
}

func TestAPNsErrorClassificationAndJWTCache(t *testing.T) {
	_, pemStr := testAPNsKey(t)
	var lastReason atomic.Value
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reason := lastReason.Load().(string)
		switch reason {
		case "ok":
			w.WriteHeader(200)
		case "unreg":
			w.WriteHeader(410)
			_, _ = w.Write([]byte(`{"reason":"Unregistered"}`))
		case "badtoken":
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"reason":"BadDeviceToken"}`))
		case "429":
			w.WriteHeader(429)
			_, _ = w.Write([]byte(`{"reason":"TooManyRequests"}`))
		case "expiredjwt":
			w.WriteHeader(403)
			_, _ = w.Write([]byte(`{"reason":"ExpiredProviderToken"}`))
		default:
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"reason":"PayloadTooLarge"}`))
		}
	}))
	defer srv.Close()
	nowVal := time.Unix(1700000000, 0)
	sender, err := NewAPNsSender(config.APNsConfig{
		KeyID: "K", TeamID: "T", Topic: "com.x", PrivateKeyPEM: pemStr, BaseURL: srv.URL,
	}, srv.Client(), func() time.Time { return nowVal })
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	tgt := DevicePushTarget{Device: DeviceToken{Token: "t"}, Title: "t", Body: "b"}

	lastReason.Store("ok")
	j1, _ := sender.providerJWT()
	nowVal = nowVal.Add(10 * time.Minute)
	j2, _ := sender.providerJWT()
	if j1 != j2 {
		t.Fatal("10 分钟内 JWT 应缓存复用")
	}
	nowVal = nowVal.Add(41 * time.Minute)
	j3, _ := sender.providerJWT()
	if j3 == j2 {
		t.Fatal("51 分钟后 JWT 应刷新")
	}

	lastReason.Store("unreg")
	if err := sender.Send(ctx, tgt); !IsInvalidToken(err) || IsRetryable(err) {
		t.Fatalf("410 Unregistered 应判为失效 token: %v", err)
	}
	lastReason.Store("badtoken")
	if err := sender.Send(ctx, tgt); !IsInvalidToken(err) {
		t.Fatalf("BadDeviceToken 应判为失效 token: %v", err)
	}
	lastReason.Store("429")
	if err := sender.Send(ctx, tgt); !IsRetryable(err) {
		t.Fatalf("429 应可重试: %v", err)
	}
	lastReason.Store("expiredjwt")
	if err := sender.Send(ctx, tgt); !IsRetryable(err) {
		t.Fatalf("ExpiredProviderToken 应可重试并刷新 JWT: %v", err)
	}
	lastReason.Store("payload")
	if err := sender.Send(ctx, tgt); err == nil || IsRetryable(err) || IsInvalidToken(err) {
		t.Fatalf("PayloadTooLarge 应为永久错误不重试: %v", err)
	}
}
