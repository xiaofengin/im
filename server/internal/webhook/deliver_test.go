package webhook

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/config"
)

type fakeSink struct {
	mu  sync.Mutex
	dls []DeadLetter
}

func (f *fakeSink) RecordDeadLetter(_ context.Context, dl DeadLetter) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.dls = append(f.dls, dl)
	return nil
}

func TestSignAndMatchSubscription(t *testing.T) {
	body := []byte(`{"hello":"world"}`)
	s1 := SignHeader("secret", "1700000000", body)
	if s1 != SignHeader("secret", "1700000000", body) || s1 == SignHeader("other", "1700000000", body) {
		t.Fatal("HMAC 签名不一致或密钥未生效")
	}

	ev := &eventv1.Event{Type: eventv1.EventType_EVENT_MESSAGE_NEW, Cid: "g:1", ChannelSeq: 3}
	if !MatchSubscription(config.WebhookSubscription{}, ev) {
		t.Fatal("空过滤条件应匹配全部事件")
	}
	if !MatchSubscription(config.WebhookSubscription{Events: []string{"message.new"}}, ev) {
		t.Fatal("message.new 应匹配")
	}
	if MatchSubscription(config.WebhookSubscription{Events: []string{"message.recalled"}}, ev) {
		t.Fatal("message.recalled 不应匹配 message.new")
	}
	if !MatchSubscription(config.WebhookSubscription{Events: []string{"*"}, CIDs: []string{"g:1"}}, ev) {
		t.Fatal("通配与 cid 匹配应命中")
	}
	if MatchSubscription(config.WebhookSubscription{CIDs: []string{"g:2"}}, ev) {
		t.Fatal("cid 过滤应拒绝非目标会话")
	}
	if EventName(eventv1.EventType_EVENT_MEMBER_ADDED) != "member.added" {
		t.Fatal("EventName 映射错误")
	}
}

func TestDispatcherRetryAndDLQ(t *testing.T) {
	var flakyMu sync.Mutex
	flakyCount := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		ts := r.Header.Get("X-IM-Timestamp")
		secret := "s3"
		if r.Header.Get("X-IM-Webhook-Id") == "flaky" {
			secret = "s3-flaky"
		}
		if r.Header.Get("X-IM-Event") != "message.new" || r.Header.Get("X-IM-Signature") != SignHeader(secret, ts, raw) {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		if r.URL.Path == "/flaky" {
			flakyMu.Lock()
			flakyCount++
			n := flakyCount
			flakyMu.Unlock()
			if n < 3 {
				w.WriteHeader(http.StatusInternalServerError)
				return
			}
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	cfg := config.Default()
	cfg.Webhook.MaxAttempts = 3
	cfg.Webhook.BaseBackoff = config.Duration(10 * time.Millisecond)
	cfg.Webhook.MaxBackoff = config.Duration(20 * time.Millisecond)
	cfg.Webhook.Workers = 1 // 串行 worker，sleep 顺序确定

	var sleeps []time.Duration
	sink := &fakeSink{}
	disp := NewDispatcher(DispatcherOptions{
		Provider: staticProvider{cfg},
		Sink:     sink,
		Sleep: func(ctx context.Context, d time.Duration) error {
			sleeps = append(sleeps, d)
			return nil
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	disp.Start(ctx)
	defer func() {
		sctx, sc := context.WithTimeout(context.Background(), 2*time.Second)
		defer sc()
		disp.Stop(sctx)
	}()

	ev := &eventv1.Event{Type: eventv1.EventType_EVENT_MESSAGE_NEW, Cid: "g:ok", ChannelSeq: 1}
	if err := disp.Enqueue(ctx, config.WebhookSubscription{ID: "ok", URL: srv.URL, Secret: "s3"}, ev); err != nil {
		t.Fatal(err)
	}
	if err := disp.Enqueue(ctx, config.WebhookSubscription{ID: "flaky", URL: srv.URL + "/flaky", Secret: "s3-flaky"}, ev); err != nil {
		t.Fatal(err)
	}
	if err := disp.Enqueue(ctx, config.WebhookSubscription{ID: "dead", URL: "http://127.0.0.1:1/unreachable", Secret: "s3"}, ev); err != nil {
		t.Fatal(err)
	}

	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		st := disp.Stats()
		sink.mu.Lock()
		n := len(sink.dls)
		sink.mu.Unlock()
		if st.Succeeded >= 2 && n >= 1 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}

	st := disp.Stats()
	if st.Succeeded != 2 {
		t.Fatalf("成功投递计数 = %d, want 2 (ok + flaky)", st.Succeeded)
	}
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if len(sink.dls) != 1 {
		t.Fatalf("死信条数 = %d, want 1", len(sink.dls))
	}
	dl := sink.dls[0]
	if dl.Attempts != 3 || dl.EventType != int16(eventv1.EventType_EVENT_MESSAGE_NEW) {
		t.Fatalf("死信字段 = %+v", dl)
	}
	gotEv := &eventv1.Event{}
	if err := proto.Unmarshal(dl.Payload, gotEv); err != nil || gotEv.GetCid() != "g:ok" {
		t.Fatalf("死信 payload 反序列化失败: %v", err)
	}
	// flaky 2 次 sleep + dead 2 次 sleep = 4 次
	if len(sleeps) != 4 {
		t.Fatalf("退避 sleep 次数 = %d, want 4 (%v)", len(sleeps), sleeps)
	}
}
