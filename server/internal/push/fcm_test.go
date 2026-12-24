package push

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xiaofeng/im/server/internal/config"
)

func TestFCMSenderStaticTokenPayload(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/projects/proj-123/messages:send" || r.Header.Get("Authorization") != "Bearer static-tok" {
			w.WriteHeader(401)
			return
		}
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		msg := body["message"].(map[string]any)
		nt := msg["notification"].(map[string]any)
		and := msg["android"].(map[string]any)
		andN := and["notification"].(map[string]any)
		apnsAps := msg["apns"].(map[string]any)["payload"].(map[string]any)["aps"].(map[string]any)
		data := msg["data"].(map[string]any)
		if msg["token"] != "fcm-tok" || nt["title"] != "Bob" || nt["body"] != "hi" ||
			andN["notificationCount"].(float64) != 4 || andN["tag"] != "s:a:b" || and["collapseKey"] != "s:a:b" ||
			data["cid"] != "s:a:b" || apnsAps["badge"].(float64) != 4 {
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"error":{"status":"INVALID_ARGUMENT","message":"payload mismatch"}}`))
			return
		}
		w.WriteHeader(200)
		_, _ = w.Write([]byte(`{"name":"projects/proj-123/messages/1"}`))
	}))
	defer srv.Close()

	sender, err := NewFCMSender(config.FCMConfig{
		ProjectID: "proj-123", AccessToken: "static-tok", BaseURL: srv.URL,
	}, srv.Client(), nil)
	if err != nil {
		t.Fatal(err)
	}
	err = sender.Send(context.Background(), DevicePushTarget{
		Device: DeviceToken{Provider: "fcm", Token: "fcm-tok"}, Title: "Bob", Body: "hi",
		Badge: 4, CID: "s:a:b", Seq: 9, CollapseID: "s:a:b",
	})
	if err != nil {
		t.Fatalf("FCM 发送失败: %v", err)
	}
}

func TestFCMSenderServiceAccountOAuthFlow(t *testing.T) {
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(rsaKey)
	pemStr := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	saJSON, _ := json.Marshal(map[string]string{
		"client_email": "svc@test.iam.gserviceaccount.com",
		"private_key":  pemStr,
		"token_uri":    "placeholder",
	})

	var tokenCalls atomic.Int32
	mux := http.NewServeMux()
	mux.HandleFunc("/token", func(w http.ResponseWriter, r *http.Request) {
		tokenCalls.Add(1)
		_ = r.ParseForm()
		if r.Form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" {
			w.WriteHeader(400)
			return
		}
		assertion := r.Form.Get("assertion")
		// 验签 RS256 JWT assertion
		parts := strings.Split(assertion, ".")
		if len(parts) != 3 {
			w.WriteHeader(400)
			return
		}
		digest := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
		sig, _ := base64.RawURLEncoding.DecodeString(parts[2])
		if err := rsa.VerifyPKCS1v15(&rsaKey.PublicKey, crypto.SHA256, digest[:], sig); err != nil {
			w.WriteHeader(403)
			return
		}
		_, _ = w.Write([]byte(`{"access_token":"oauth-fcm-token-1","expires_in":3600}`))
	})
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer oauth-fcm-token-1" {
			w.WriteHeader(401)
			_, _ = w.Write([]byte(`{"error":{"status":"UNAUTHENTICATED","message":"bad token"}}`))
			return
		}
		_, _ = w.Write([]byte(`{"name":"ok"}`))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	var saCfg map[string]string
	_ = json.Unmarshal(saJSON, &saCfg)
	saCfg["token_uri"] = srv.URL + "/token"
	saFixed, _ := json.Marshal(saCfg)

	sender, err := NewFCMSender(config.FCMConfig{
		ProjectID: "proj-9", ServiceAccountJSON: string(saFixed),
		BaseURL: srv.URL, TokenURL: srv.URL + "/token",
	}, srv.Client(), nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	tgt := DevicePushTarget{Device: DeviceToken{Token: "tok"}, Title: "t", Body: "b"}
	for i := 0; i < 3; i++ {
		if err := sender.Send(ctx, tgt); err != nil {
			t.Fatalf("第 %d 次发送失败: %v", i, err)
		}
	}
	if tokenCalls.Load() != 1 {
		t.Fatalf("OAuth token 应缓存复用，token 请求次数 = %d, 期望 1", tokenCalls.Load())
	}
}

func TestFCMErrorClassification(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query().Get("mode")
		switch q {
		case "unreg":
			w.WriteHeader(404)
			_, _ = w.Write([]byte(`{"error":{"status":"UNREGISTERED","message":"Requested entity was not found."}}`))
		case "detail":
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"error":{"status":"INVALID_ARGUMENT","message":"token bad","details":[{"errorCode":"messaging/registration-token-not-registered"}]}}`))
		case "429":
			w.WriteHeader(429)
			_, _ = w.Write([]byte(`{"error":{"status":"RESOURCE_EXHAUSTED"}}`))
		default:
			w.WriteHeader(400)
			_, _ = w.Write([]byte(`{"error":{"status":"INVALID_ARGUMENT","message":"bad payload"}}`))
		}
	}))
	defer srv.Close()

	baseSender, _ := NewFCMSender(config.FCMConfig{ProjectID: "p", AccessToken: "t", BaseURL: srv.URL}, srv.Client(), time.Now)
	tgt := DevicePushTarget{Device: DeviceToken{Token: "tok"}, Title: "t", Body: "b"}
	// 通过自定义 RoundTripper 附加 mode query 参数区分响应
	rt := roundTripFunc(func(req *http.Request) (*http.Response, error) {
		q := req.URL.Query()
		q.Set("mode", currentFCMMode)
		req.URL.RawQuery = q.Encode()
		return srv.Client().Transport.RoundTrip(req)
	})
	baseSender.client = &http.Client{Transport: rt}

	currentFCMMode = "unreg"
	if err := baseSender.Send(context.Background(), tgt); !IsInvalidToken(err) {
		t.Fatalf("UNREGISTERED 应为失效 token: %v", err)
	}
	currentFCMMode = "detail"
	if err := baseSender.Send(context.Background(), tgt); !IsInvalidToken(err) {
		t.Fatalf("details registration-token-not-registered 应为失效 token: %v", err)
	}
	currentFCMMode = "429"
	if err := baseSender.Send(context.Background(), tgt); !IsRetryable(err) {
		t.Fatalf("RESOURCE_EXHAUSTED 应可重试: %v", err)
	}
	currentFCMMode = "bad"
	if err := baseSender.Send(context.Background(), tgt); err == nil || IsRetryable(err) || IsInvalidToken(err) {
		t.Fatalf("普通 INVALID_ARGUMENT 应为致命错误: %v", err)
	}
}

var currentFCMMode string

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
