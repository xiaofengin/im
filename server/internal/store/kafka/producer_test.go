package kafka

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
)

type fakeKgo struct {
	mu         sync.Mutex
	records    []*kgo.Record
	contexts   []context.Context
	promiseErr error
	flushErr   error
	flushCalls int
	closeCalls int
}

func (f *fakeKgo) Produce(ctx context.Context, r *kgo.Record, promise func(*kgo.Record, error)) {
	if r.Context == nil {
		r.Context = ctx
	}
	cp := *r
	cp.Key = append([]byte(nil), r.Key...)
	cp.Value = append([]byte(nil), r.Value...)
	f.mu.Lock()
	f.records = append(f.records, &cp)
	f.contexts = append(f.contexts, ctx)
	err := f.promiseErr
	f.mu.Unlock()
	if promise != nil {
		promise(&cp, err)
	}
}

func (f *fakeKgo) Flush(ctx context.Context) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.flushCalls++
	if err := ctx.Err(); err != nil {
		return err
	}
	return f.flushErr
}

func (f *fakeKgo) Close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closeCalls++
}

func (f *fakeKgo) snapshot() ([]*kgo.Record, []context.Context) {
	f.mu.Lock()
	defer f.mu.Unlock()
	recs := make([]*kgo.Record, len(f.records))
	copy(recs, f.records)
	ctxs := make([]context.Context, len(f.contexts))
	copy(ctxs, f.contexts)
	return recs, ctxs
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func newFakeProducer(f *fakeKgo, log *slog.Logger) *Producer {
	return &Producer{
		client:       f,
		topicChannel: TopicChannelEvents,
		topicUser:    TopicUserEvents,
		log:          log,
	}
}

func TestNewProducerValidationAndDefaults(t *testing.T) {
	if _, err := NewProducer(Options{}); err == nil {
		t.Error("空 brokers 应报错")
	}
	if _, err := NewProducer(Options{Brokers: []string{" ", ""}}); err == nil {
		t.Error("空白 brokers 应报错")
	}
	p, err := NewProducer(Options{Brokers: []string{" 127.0.0.1:1 "}})
	if err != nil {
		t.Fatalf("NewProducer: %v", err)
	}
	if p.topicChannel != TopicChannelEvents || p.topicUser != TopicUserEvents {
		t.Errorf("默认 topic = %q/%q", p.topicChannel, p.topicUser)
	}
	if p.log == nil || p.client == nil {
		t.Error("默认 logger/client 未设置")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	if err := p.Close(ctx); err != nil {
		t.Errorf("Close: %v", err)
	}

	custom, err := NewProducer(Options{
		Brokers:      []string{"127.0.0.1:1"},
		ClientID:     "custom-client",
		ChannelTopic: "ch.topic",
		UserTopic:    "user.topic",
		Logger:       discardLogger(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if custom.topicChannel != "ch.topic" || custom.topicUser != "user.topic" {
		t.Errorf("自定义 topic = %q/%q", custom.topicChannel, custom.topicUser)
	}
	if err := custom.Close(ctx); err != nil {
		t.Errorf("custom Close: %v", err)
	}
}

func TestPublishChannelEvent(t *testing.T) {
	f := &fakeKgo{}
	p := newFakeProducer(f, discardLogger())
	ctx, cancel := context.WithCancel(context.WithValue(context.Background(), ctxKey("k"), "v"))
	ev := &eventv1.Event{
		Type:        eventv1.EventType_EVENT_MESSAGE_NEW,
		Cid:         "s:alice:bob",
		ChannelSeq:  7,
		OperatorUid: "alice",
		Payload: &eventv1.Event_MessageNew{MessageNew: &messagev1.Message{
			Cid: "s:alice:bob", Seq: 7, SenderUid: "alice",
		}},
	}
	if err := p.PublishChannelEvent(ctx, ev); err != nil {
		t.Fatalf("PublishChannelEvent: %v", err)
	}
	recs, ctxs := f.snapshot()
	if len(recs) != 1 {
		t.Fatalf("records = %d, want 1", len(recs))
	}
	r := recs[0]
	if r.Topic != TopicChannelEvents || string(r.Key) != "s:alice:bob" {
		t.Errorf("record topic/key = %q / %q", r.Topic, r.Key)
	}
	var got eventv1.Event
	if err := proto.Unmarshal(r.Value, &got); err != nil {
		t.Fatalf("解码 value: %v", err)
	}
	if !proto.Equal(&got, ev) {
		t.Errorf("value = %v, want %v", &got, ev)
	}
	cancel()
	if ctxs[0].Value(ctxKey("k")) != "v" {
		t.Error("Produce 应保留调用方 ctx values")
	}
	if ctxs[0].Err() != nil {
		t.Error("异步入队后，投递不应随调用方取消而取消")
	}
}

type ctxKey string

func TestPublishUserEvent(t *testing.T) {
	f := &fakeKgo{}
	p := newFakeProducer(f, discardLogger())
	ev := &eventv1.Event{
		Type:        eventv1.EventType_EVENT_CONVERSATION_READ,
		Cid:         "g:1",
		UserSeq:     3,
		OperatorUid: "alice",
		Payload: &eventv1.Event_ConversationRead{ConversationRead: &eventv1.ConversationRead{
			Cid: "g:1", ReadSeq: 9, ReadMsgIndex: 4,
		}},
	}
	if err := p.PublishUserEvent(context.Background(), "alice", ev); err != nil {
		t.Fatalf("PublishUserEvent: %v", err)
	}
	recs, _ := f.snapshot()
	if len(recs) != 1 {
		t.Fatalf("records = %d, want 1", len(recs))
	}
	r := recs[0]
	if r.Topic != TopicUserEvents || string(r.Key) != "alice" {
		t.Errorf("record topic/key = %q / %q", r.Topic, r.Key)
	}
	var got eventv1.Event
	if err := proto.Unmarshal(r.Value, &got); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(&got, ev) {
		t.Errorf("value 不一致")
	}
}

func TestPublishValidation(t *testing.T) {
	f := &fakeKgo{}
	p := newFakeProducer(f, discardLogger())
	ctx := context.Background()

	var nilP *Producer
	if err := nilP.PublishChannelEvent(ctx, &eventv1.Event{Cid: "c"}); err == nil {
		t.Error("nil Producer channel 应报错")
	}
	if err := nilP.PublishUserEvent(ctx, "u", &eventv1.Event{}); err == nil {
		t.Error("nil Producer user 应报错")
	}
	if err := (&Producer{}).PublishChannelEvent(ctx, &eventv1.Event{Cid: "c"}); err == nil {
		t.Error("nil client channel 应报错")
	}
	if err := (&Producer{}).PublishUserEvent(ctx, "u", &eventv1.Event{}); err == nil {
		t.Error("nil client user 应报错")
	}
	if err := p.PublishChannelEvent(ctx, nil); err == nil {
		t.Error("nil channel event 应报错")
	}
	if err := p.PublishChannelEvent(ctx, &eventv1.Event{}); err == nil {
		t.Error("缺少 cid 应报错")
	}
	if err := p.PublishUserEvent(ctx, "", &eventv1.Event{}); err == nil {
		t.Error("空 uid 应报错")
	}
	if err := p.PublishUserEvent(ctx, "u", nil); err == nil {
		t.Error("nil user event 应报错")
	}
	// 非法 UTF-8 的 string 字段导致序列化失败。
	if err := p.PublishChannelEvent(ctx, &eventv1.Event{Cid: "\xff"}); err == nil {
		t.Error("非法 UTF-8 应序列化失败")
	}
	if err := p.PublishUserEvent(ctx, "u", &eventv1.Event{Cid: "\xff"}); err == nil {
		t.Error("非法 UTF-8 应序列化失败")
	}
	if recs, _ := f.snapshot(); len(recs) != 0 {
		t.Errorf("校验失败不应投递，实际 %d 条", len(recs))
	}
}

func TestPublishDeliveryFailureLogs(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelDebug}))
	f := &fakeKgo{promiseErr: errors.New("broker down")}
	p := newFakeProducer(f, log)
	if err := p.PublishChannelEvent(context.Background(), &eventv1.Event{Cid: "c1"}); err != nil {
		t.Fatalf("入队应成功: %v", err)
	}
	if err := p.PublishUserEvent(context.Background(), "u1", &eventv1.Event{}); err != nil {
		t.Fatalf("入队应成功: %v", err)
	}
	out := buf.String()
	if !strings.Contains(out, "Kafka 事件投递失败") || !strings.Contains(out, "broker down") {
		t.Errorf("日志未记录投递失败: %s", out)
	}
	if !strings.Contains(out, "kind=channel") || !strings.Contains(out, "kind=user") {
		t.Errorf("日志缺少 kind: %s", out)
	}
	if !strings.Contains(out, "topic="+TopicChannelEvents) || !strings.Contains(out, "topic="+TopicUserEvents) {
		t.Errorf("日志缺少 topic: %s", out)
	}

	// 成功投递不写日志；nil logger 不 panic。
	buf.Reset()
	f.promiseErr = nil
	if err := p.PublishChannelEvent(context.Background(), &eventv1.Event{Cid: "c1"}); err != nil {
		t.Fatal(err)
	}
	if buf.Len() != 0 {
		t.Errorf("成功投递不应打日志: %s", buf.String())
	}
	p.log = nil
	f.promiseErr = errors.New("again")
	if err := p.PublishChannelEvent(context.Background(), &eventv1.Event{Cid: "c1"}); err != nil {
		t.Fatal(err)
	}
}

func TestCloseFlushAndIdempotent(t *testing.T) {
	f := &fakeKgo{flushErr: errors.New("flush timeout")}
	p := newFakeProducer(f, discardLogger())
	err := p.Close(context.Background())
	if err == nil || !strings.Contains(err.Error(), "flush 未发送事件") || !errors.Is(err, f.flushErr) {
		t.Fatalf("Close 错误 = %v", err)
	}
	// 仍关闭客户端；重复调用幂等不再 Flush/Close。
	if err := p.Close(context.Background()); err == nil {
		t.Error("重复 Close 应返回相同错误")
	}
	f.mu.Lock()
	flushCalls, closeCalls := f.flushCalls, f.closeCalls
	f.mu.Unlock()
	if flushCalls != 1 || closeCalls != 1 {
		t.Errorf("flush=%d close=%d, want 1/1", flushCalls, closeCalls)
	}

	// nil 接收者 / nil client 安全。
	var nilP *Producer
	if err := nilP.Close(context.Background()); err != nil {
		t.Errorf("nil Close: %v", err)
	}
	if err := (&Producer{}).Close(nil); err != nil {
		t.Errorf("nil client Close: %v", err)
	}

	// Flush 使用调用方 ctx（取消时直接失败），仍会 Close。
	f2 := &fakeKgo{}
	p2 := newFakeProducer(f2, discardLogger())
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := p2.Close(ctx); err == nil {
		t.Error("取消的 ctx 应使 Flush 返回错误")
	}
	f2.mu.Lock()
	defer f2.mu.Unlock()
	if f2.closeCalls != 1 {
		t.Errorf("Flush 失败后仍应 Close，实际 %d", f2.closeCalls)
	}
}

func TestConcurrentPublish(t *testing.T) {
	f := &fakeKgo{}
	p := newFakeProducer(f, discardLogger())
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			for j := 0; j < 10; j++ {
				if err := p.PublishChannelEvent(context.Background(), &eventv1.Event{Cid: "c"}); err != nil {
					t.Errorf("channel err: %v", err)
					return
				}
				if err := p.PublishUserEvent(context.Background(), "u", &eventv1.Event{}); err != nil {
					t.Errorf("user err: %v", err)
					return
				}
			}
		}(i)
	}
	wg.Wait()
	f.mu.Lock()
	n := len(f.records)
	f.mu.Unlock()
	if n != 160 {
		t.Errorf("records = %d, want 160", n)
	}
}
