//go:build integration

package main

import (
	"context"
	"database/sql"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/app"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/webhook"
)

func TestM1WebhookDeliveryRetryAndDeadLetter(t *testing.T) {
	env := newM1Env(t)
	alice, bob := env.uidBase+"wa", env.uidBase+"wb"
	cid := env.seedSingle(t, alice, bob)

	var mu sync.Mutex
	okBodies := 0
	deadAttempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		ts := r.Header.Get("X-IM-Timestamp")
		id := r.Header.Get("X-IM-Webhook-Id")
		secret := map[string]string{"wh-ok": "ok-secret", "wh-dead": "dead-secret"}[id]
		if secret == "" || webhook.SignHeader(secret, ts, raw) != r.Header.Get("X-IM-Signature") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		mu.Lock()
		switch r.URL.Path {
		case "/ok":
			okBodies++
		case "/dead":
			deadAttempts++
		}
		mu.Unlock()
		if r.URL.Path == "/dead" {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	cfg := config.Default()
	cfg.MySQL.DSN = env.cfg.MySQL.DSN
	cfg.MySQL.MaxOpenConns = 5
	cfg.Kafka.Brokers = env.cfg.Kafka.Brokers
	cfg.Webhook.GroupID = fmt.Sprintf("im-webhook-test-%d", time.Now().UnixNano())
	cfg.Webhook.MaxAttempts = 3
	cfg.Webhook.BaseBackoff = config.Duration(50 * time.Millisecond)
	cfg.Webhook.MaxBackoff = config.Duration(100 * time.Millisecond)
	cfg.Webhook.Timeout = config.Duration(2 * time.Second)
	cfg.Webhook.Subscriptions = []config.WebhookSubscription{
		{ID: "wh-ok", URL: srv.URL + "/ok", Secret: "ok-secret", Events: []string{"message.new"}, CIDs: []string{cid}},
		{ID: "wh-dead", URL: srv.URL + "/dead", Secret: "dead-secret", Events: []string{"message.new"}, CIDs: []string{cid}},
	}

	role, err := app.NewWebhookRole(app.Deps{Cfg: cfg, Log: env.log})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := role.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		sctx, scancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer scancel()
		_ = role.Stop(sctx)
		_, _ = env.db.Exec("DELETE FROM webhook_dead_letters WHERE webhook_id IN ('wh-ok','wh-dead')")
	})

	// 给消费组 500ms 订阅分配时间，随后发送消息
	time.Sleep(500 * time.Millisecond)
	aliceClient := env.dial(t, alice, "wh-alice", 1)
	if _, err := aliceClient.SendText(context.Background(), cid, "webhook message", "wh-cm-1"); err != nil {
		t.Fatalf("发送消息失败: %v", err)
	}

	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		okN, deadN := okBodies, deadAttempts
		mu.Unlock()
		var attempts sql.NullInt64
		_ = env.db.QueryRowContext(context.Background(),
			"SELECT attempts FROM webhook_dead_letters WHERE webhook_id = ? AND cid = ? ORDER BY id DESC LIMIT 1", "wh-dead", cid).Scan(&attempts)
		if okN >= 1 && deadN >= 3 && attempts.Valid && attempts.Int64 == 3 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}

	mu.Lock()
	gotOK, gotDead := okBodies, deadAttempts
	mu.Unlock()
	if gotOK != 1 {
		t.Fatalf("wh-ok 收到投递次数 = %d, want 1（过滤/幂等投递异常）", gotOK)
	}
	if gotDead != 3 {
		t.Fatalf("wh-dead 尝试次数 = %d, want 3", gotDead)
	}
	var (
		attempts int
		lastErr  string
		payload  []byte
		evType   int16
	)
	err = env.db.QueryRowContext(context.Background(),
		"SELECT attempts, last_error, payload, event_type FROM webhook_dead_letters WHERE webhook_id = ? AND cid = ? ORDER BY id DESC LIMIT 1",
		"wh-dead", cid).Scan(&attempts, &lastErr, &payload, &evType)
	if err != nil || attempts != 3 || evType != int16(eventv1.EventType_EVENT_MESSAGE_NEW) {
		t.Fatalf("死信落库查询失败: err=%v attempts=%d type=%d", err, attempts, evType)
	}
	ev := &eventv1.Event{}
	if err := proto.Unmarshal(payload, ev); err != nil || ev.GetCid() != cid {
		t.Fatalf("死信 payload 解码失败: %v", err)
	}
}
