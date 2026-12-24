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
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	userv1 "github.com/xiaofeng/im/server/gen/proto/im/user/v1"
	"github.com/xiaofeng/im/server/internal/app"
	"github.com/xiaofeng/im/server/internal/config"
)

func TestM1OfflinePushEndToEndKafkaMergeBadgeAnd410Cleanup(t *testing.T) {
	env := newM1Env(t)
	alice, bob := env.uidBase+"pa", env.uidBase+"pb"
	cid := env.seedSingle(t, alice, bob)

	// 生成测试 APNs 私钥
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	pemStr := string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))

	var mu sync.Mutex
	var pushes []map[string]any
	return410 := false
	apnsMock := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		mu.Lock()
		if return410 {
			mu.Unlock()
			w.WriteHeader(410)
			_, _ = w.Write([]byte(`{"reason":"Unregistered"}`))
			return
		}
		pushes = append(pushes, body)
		mu.Unlock()
		w.WriteHeader(200)
	}))
	defer apnsMock.Close()

	pushCfg := *env.cfg
	group := "im-push-e2e-" + alice[len(alice)-8:]
	pushCfg.Push = config.PushConfig{
		Enabled: true, GroupID: group, PrivacyMode: "full",
		MergeWindow: config.Duration(300 * time.Millisecond), MaxRetries: 2,
		StaleTokenDays: 30, CleanupInterval: config.Duration(time.Hour),
		APNs: config.APNsConfig{
			KeyID: "TESTKEY", TeamID: "TESTTEAM", Topic: "com.im.test",
			PrivateKeyPEM: pemStr, BaseURL: apnsMock.URL,
		},
	}
	role, err := app.NewPushRole(app.Deps{Cfg: &pushCfg, Log: env.log})
	if err != nil {
		t.Fatal(err)
	}
	if err := role.Start(context.Background()); err != nil {
		t.Fatalf("启动 push 角色: %v", err)
	}
	defer func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		_ = role.Stop(ctx)
	}()
	// 等待消费者加入新消费组并定位到 AtEnd offset
	time.Sleep(2500 * time.Millisecond)

	// Bob 上线并通过 704 注册 APNs token，随后彻底断线（注销 Redis 路由）
	bobClient := env.dial(t, bob, "dev-bob-push-e2e", commonv1.Platform_PLATFORM_IOS)
	if err := bobClient.Request(context.Background(), 704, &userv1.SetPushTokenReq{Provider: "apns", Token: "tok-e2e-bob-001"}, nil); err != nil {
		t.Fatalf("Bob 704 注册 token: %v", err)
	}
	bobClient.Close()

	rdb := redis.NewClient(&redis.Options{Addr: env.cfg.Redis.Addr})
	defer rdb.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		n, _ := rdb.HLen(ctx, "route:"+bob).Result()
		if n == 0 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	aliceClient := env.dial(t, alice, "dev-alice-push-e2e", commonv1.Platform_PLATFORM_IOS)
	snapshotPushes := func() []map[string]any {
		mu.Lock()
		defer mu.Unlock()
		return append([]map[string]any(nil), pushes...)
	}
	waitBodies := func(wantBody string, timeout time.Duration) map[string]any {
		end := time.Now().Add(timeout)
		for time.Now().Before(end) {
			for _, p := range snapshotPushes() {
				if aps, ok := p["aps"].(map[string]any); ok {
					if al, ok := aps["alert"].(map[string]any); ok && al["body"] == wantBody {
						return p
					}
				}
			}
			time.Sleep(80 * time.Millisecond)
		}
		return nil
	}

	// 1. Bob 离线收到第一条推送，含角标 badge=1 和会话 cid
	if _, err := aliceClient.SendText(ctx, cid, "第一条离线推送", "push-msg-1"); err != nil {
		t.Fatal(err)
	}
	p1 := waitBodies("第一条离线推送", 12*time.Second)
	if p1 == nil {
		t.Fatalf("超时未收到离线 APNs 推送，当前收到: %+v", snapshotPushes())
	}
	aps1 := p1["aps"].(map[string]any)
	if aps1["badge"].(float64) != 1 || p1["cid"] != cid {
		t.Fatalf("角标或 cid 错误: %+v", p1)
	}

	// 2. 会话免打扰：不触发任何新推送
	if _, err := env.db.ExecContext(ctx, "UPDATE user_conversations SET muted = 1 WHERE uid = ? AND cid = ?", bob, cid); err != nil {
		t.Fatal(err)
	}
	before := len(snapshotPushes())
	if _, err := aliceClient.SendText(ctx, cid, "免打扰期间消息", "push-mute-1"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * time.Second)
	if got := len(snapshotPushes()); got != before {
		t.Fatalf("免打扰会话不应推送，前后数量 %d -> %d", before, got)
	}

	// 3. 取消免打扰并清零 Bob 已读位置，连发 3 条验证合并为「3 条新消息」且角标=3
	if _, err := env.db.ExecContext(ctx, `UPDATE user_conversations SET muted = 0, read_msg_index = (SELECT msg_count FROM channels WHERE cid = ?) WHERE uid = ? AND cid = ?`, cid, bob, cid); err != nil {
		t.Fatal(err)
	}
	before = len(snapshotPushes())
	for i, txt := range []string{"合并A", "合并B", "合并C"} {
		if _, err := aliceClient.SendText(ctx, cid, txt, "merge-cm-"+string(rune('1'+i))); err != nil {
			t.Fatal(err)
		}
	}
	time.Sleep(2 * time.Second)
	afterPushes := snapshotPushes()[before:]
	mergedFound := false
	for _, p := range afterPushes {
		if al := p["aps"].(map[string]any)["alert"].(map[string]any); al["body"] == "3 条新消息" {
			mergedFound = true
			if p["aps"].(map[string]any)["badge"].(float64) != 3 {
				t.Fatalf("合并推送角标应为 3，实际 %+v", p)
			}
		}
	}
	if len(afterPushes) != 1 || !mergedFound {
		t.Fatalf("同窗口 3 条应合并为 1 次「3 条新消息」推送，实际 %+v", afterPushes)
	}

	// 4. APNs 返回 410 Unregistered → push 角色自动清理 MySQL 中的 token
	mu.Lock()
	return410 = true
	mu.Unlock()
	if _, err := aliceClient.SendText(ctx, cid, "触发410清理", "push-410-msg"); err != nil {
		t.Fatal(err)
	}
	deadline = time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		var tok string
		_ = env.db.QueryRowContext(ctx, "SELECT push_token FROM devices WHERE uid = ? AND device_id = ?", bob, "dev-bob-push-e2e").Scan(&tok)
		if tok == "" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	var finalTok string
	_ = env.db.QueryRowContext(ctx, "SELECT push_token FROM devices WHERE uid = ? AND device_id = ?", bob, "dev-bob-push-e2e").Scan(&finalTok)
	if finalTok != "" {
		t.Fatalf("APNs 410 后数据库 push_token 未被清理: %q", finalTok)
	}
}
