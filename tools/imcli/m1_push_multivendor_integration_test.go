//go:build integration

package main

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	userv1 "github.com/xiaofeng/im/server/gen/proto/im/user/v1"

	"github.com/xiaofeng/im/server/internal/app"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/logic"
	pushpkg "github.com/xiaofeng/im/server/internal/push"
)

func TestM1MultiVendorOfflineRoutingOAuthAndIsolation(t *testing.T) {
	env := newM1Env(t)
	alice := env.uidBase + "ma"
	bob, carol, dave, eve := env.uidBase+"mb", env.uidBase+"mc", env.uidBase+"md", env.uidBase+"me"
	cidAPNs := env.seedSingle(t, alice, bob)
	cidFCM := env.seedSingle(t, alice, carol)
	cidMI := env.seedSingle(t, alice, dave)
	cidHW := env.seedSingle(t, alice, eve)

	key, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	pemStr := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))

	var mu sync.Mutex
	got := map[string][]string{"apns": {}, "fcm": {}, "xiaomi": {}, "huawei": {}, "huawei_oauth": {}}
	add := func(k, v string) { mu.Lock(); got[k] = append(got[k], v); mu.Unlock() }

	apnsSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		add("apns", string(b))
		w.WriteHeader(200)
	}))
	defer apnsSrv.Close()

	fcmSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		add("fcm", string(b))
		_, _ = w.Write([]byte(`{"name":"projects/p/messages/1"}`))
	}))
	defer fcmSrv.Close()

	// 小米与华为共用一个 mock 服务器，按路径区分
	vendorSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		if strings.HasSuffix(r.URL.Path, "/token") {
			fm, _ := url.ParseQuery(string(b))
			if fm.Get("grant_type") == "client_credentials" && fm.Get("client_secret") == "hw-secret" {
				add("huawei_oauth", fm.Get("client_id"))
				_, _ = w.Write([]byte(`{"access_token":"hw-e2e-token","expires_in":3600}`))
				return
			}
			w.WriteHeader(400)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/v2/message/regid") {
			fm, _ := url.ParseQuery(string(b))
			if r.Header.Get("Authorization") == "key=mi-secret" {
				add("xiaomi", fm.Get("registration_id")+"|"+fm.Get("description")+"|"+fm.Get("extra.category"))
			}
			_, _ = w.Write([]byte(`{"result":"ok","code":0}`))
			return
		}
		if strings.Contains(r.URL.Path, "/messages:send") {
			if r.Header.Get("Authorization") == "Bearer hw-e2e-token" {
				var body map[string]any
				_ = json.Unmarshal(b, &body)
				msg := body["message"].(map[string]any)
				toks := msg["token"].([]any)
				cat := msg["android"].(map[string]any)["category"].(string)
				add("huawei", toks[0].(string)+"|"+cat)
			}
			_, _ = w.Write([]byte(`{"code":"80000000"}`))
			return
		}
		w.WriteHeader(404)
	}))
	defer vendorSrv.Close()

	pushCfg := *env.cfg
	pushCfg.Push = config.PushConfig{
		Enabled: true, GroupID: "im-push-mv-" + alice[len(alice)-8:], PrivacyMode: "full",
		MergeWindow: 0, MaxRetries: 1, StaleTokenDays: 30, CleanupInterval: config.Duration(time.Hour),
		APNs: config.APNsConfig{KeyID: "K", TeamID: "T", Topic: "com.x", PrivateKeyPEM: pemStr, BaseURL: apnsSrv.URL},
		FCM:  config.FCMConfig{ProjectID: "proj-x", AccessToken: "fcm-bearer", BaseURL: fcmSrv.URL},
		Xiaomi: config.VendorPushConfig{
			AppID: "pkg.im", AppSecret: "mi-secret", Category: "IM",
			BaseURL: vendorSrv.URL, RatePerSec: 50, RateBurst: 10,
		},
		Huawei: config.VendorPushConfig{
			AppID: "hw-app", ClientID: "hw-client", ClientSecret: "hw-secret", AppSecret: "hw-secret",
			Category: "IM", BaseURL: vendorSrv.URL, TokenURL: vendorSrv.URL + "/token", RatePerSec: 50, RateBurst: 10,
		},
	}
	role, err := app.NewPushRole(app.Deps{Cfg: &pushCfg, Log: env.log})
	if err != nil {
		t.Fatal(err)
	}
	if err := role.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer func() {
		c, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = role.Stop(c)
	}()
	time.Sleep(2 * time.Second)

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tokenSvc, _ := pushpkg.NewTokenService(env.db)
	// 直接用 TokenService 绑定各通道 token（离线用户无 Redis 路由）
	bindings := []struct {
		uid, dev, provider, token string
	}{
		{bob, "d-apns", "apns", "bob-apns-tok"},
		{carol, "d-fcm", "fcm", "carol-fcm-tok"},
		{dave, "d-mi", "xiaomi", "dave-mi-regid"},
		{eve, "d-hw", "huawei", "eve-hw-token"},
	}
	for _, b := range bindings {
		reqBody, err := proto.Marshal(&userv1.SetPushTokenReq{Provider: b.provider, Token: b.token})
		if err != nil {
			t.Fatal(err)
		}
		req := &logic.Request{UID: b.uid, DeviceID: b.dev, Body: reqBody}
		if _, err := tokenSvc.HandleSetPushToken(ctx, req); err != nil {
			t.Fatalf("绑定 token (%s) 失败: %v", b.provider, err)
		}
	}

	ac := env.dial(t, alice, "multi-vendor-alice", 1)
	sendTo := func(cid, text, cmid string) {
		if _, err := ac.SendText(ctx, cid, text, cmid); err != nil {
			t.Fatalf("发送 %s: %v", text, err)
		}
	}
	sendTo(cidAPNs, "to-apns-only", "mv-1")
	sendTo(cidFCM, "to-fcm-only", "mv-2")
	sendTo(cidMI, "to-mi-only", "mv-3")
	sendTo(cidHW, "to-hw-only", "mv-4")

	deadline := time.Now().Add(12 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := len(got["apns"]) + len(got["fcm"]) + len(got["xiaomi"]) + len(got["huawei"])
		mu.Unlock()
		if n >= 4 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(got["apns"]) != 1 || !strings.Contains(got["apns"][0], "to-apns-only") {
		t.Fatalf("APNs 通道收到异常: %v", got["apns"])
	}
	if len(got["fcm"]) != 1 || !strings.Contains(got["fcm"][0], "carol-fcm-tok") || !strings.Contains(got["fcm"][0], "to-fcm-only") {
		t.Fatalf("FCM 通道收到异常: %v", got["fcm"])
	}
	if len(got["xiaomi"]) != 1 || got["xiaomi"][0] != "dave-mi-regid|to-mi-only|IM" {
		t.Fatalf("小米通道收到异常: %v", got["xiaomi"])
	}
	if len(got["huawei"]) != 1 || got["huawei"][0] != "eve-hw-token|IM" {
		t.Fatalf("华为通道收到异常: %v", got["huawei"])
	}
	if len(got["huawei_oauth"]) != 1 || got["huawei_oauth"][0] != "hw-client" {
		t.Fatalf("华为 OAuth 鉴权次数/ID 异常（应换 1 次 token 并复用）: %v", got["huawei_oauth"])
	}
}
