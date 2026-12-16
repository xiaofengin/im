package message_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	msgpkg "github.com/xiaofeng/im/server/internal/logic/message"
)

type kafkaCall struct {
	event *eventv1.Event
	ctx   context.Context
}

type fakeChannelProducer struct {
	mu      sync.Mutex
	calls   []kafkaCall
	started chan struct{}
	once    sync.Once
	block   <-chan struct{}
	err     error
}

func (p *fakeChannelProducer) PublishChannelEvent(ctx context.Context, event *eventv1.Event) error {
	if p.started != nil {
		p.once.Do(func() { close(p.started) })
	}
	if p.block != nil {
		select {
		case <-p.block:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	p.mu.Lock()
	p.calls = append(p.calls, kafkaCall{event: event, ctx: ctx})
	p.mu.Unlock()
	return p.err
}

func (p *fakeChannelProducer) snapshot() []kafkaCall {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]kafkaCall, len(p.calls))
	copy(out, p.calls)
	return out
}

func (p *fakeChannelProducer) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.calls)
}

func (e *testEnv) withSinks(t *testing.T, pub msgpkg.EventPublisher, kafka msgpkg.ChannelEventProducer) *msgpkg.Service {
	t.Helper()
	svc, err := msgpkg.New(msgpkg.Options{
		Store:     e.store,
		IDs:       e.ids,
		Config:    e.cfg,
		Types:     e.types,
		Publisher: pub,
		Kafka:     kafka,
		Logger:    discardMessageLogger(),
		Clock:     func() time.Time { return testNow },
	})
	if err != nil {
		t.Fatalf("message.New: %v", err)
	}
	return svc
}

func waitKafka(t *testing.T, timeout time.Duration, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("等待 Kafka 生产调用超时")
}

func TestSendPublishesKafkaChannelEvent(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	pub := &fakePublisher{calls: make(chan pubCall, 4)}
	kf := &fakeChannelProducer{}
	svc := env.withSinks(t, pub, kf)
	req := &messagev1.SendMsgReq{
		Cid: cid, Type: messagev1.MsgType_MSG_TEXT, Content: textContent(t, "hello kafka"), ClientMsgId: "k1",
	}
	resp, err := svc.Send(context.Background(), "alice", req)
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	if resp.Seq != 2 {
		t.Fatalf("ACK seq = %d, want 2", resp.Seq)
	}
	waitKafka(t, 2*time.Second, func() bool { return kf.count() == 1 })
	call := kf.snapshot()[0]
	ev := call.event
	if ev.GetType() != eventv1.EventType_EVENT_MESSAGE_NEW || ev.GetCid() != cid ||
		ev.GetChannelSeq() != resp.Seq || ev.GetOperatorUid() != "alice" {
		t.Errorf("Kafka 事件 = %+v", ev)
	}
	// 与落库 channel_events 中的完整事件一致。
	stored := env.fdb.eventsOf(cid)
	if len(stored) != 1 {
		t.Fatalf("channel_events = %d", len(stored))
	}
	var storedEv eventv1.Event
	if err := proto.Unmarshal(stored[0].payload, &storedEv); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(ev, &storedEv) {
		t.Errorf("Kafka 事件与落库事件不一致:\nkafka=%v\nstored=%v", ev, &storedEv)
	}
	// fanout 仍照常触发。
	waitKafka(t, 2*time.Second, func() bool { return pub.count.Load() >= 1 })
}

func TestSendKafkaOnlyWithoutFanout(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	kf := &fakeChannelProducer{}
	svc := env.withSinks(t, nil, kf)
	req := &messagev1.SendMsgReq{
		Cid: cid, Type: messagev1.MsgType_MSG_TEXT, Content: textContent(t, "kafka only"), ClientMsgId: "k2",
	}
	if _, err := svc.Send(context.Background(), "alice", req); err != nil {
		t.Fatalf("Send: %v", err)
	}
	waitKafka(t, 2*time.Second, func() bool { return kf.count() == 1 })
	if got := kf.snapshot()[0].event.GetCid(); got != cid {
		t.Errorf("cid = %q", got)
	}
}

func TestSendKafkaAsyncNonBlockingAndErrorIgnored(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	block := make(chan struct{})
	kf := &fakeChannelProducer{started: make(chan struct{}), block: block, err: errors.New("kafka down")}
	pub := &fakePublisher{calls: make(chan pubCall, 4)}
	svc := env.withSinks(t, pub, kf)
	req := &messagev1.SendMsgReq{
		Cid: cid, Type: messagev1.MsgType_MSG_TEXT, Content: textContent(t, "async"), ClientMsgId: "k3",
	}
	resCh := make(chan error, 1)
	go func() {
		_, err := svc.Send(context.Background(), "alice", req)
		resCh <- err
	}()
	// Kafka 生产阻塞时 ACK 仍应立即返回。
	select {
	case err := <-resCh:
		if err != nil {
			t.Fatalf("Send: %v", err)
		}
	case <-time.After(2 * time.Second):
		close(block)
		t.Fatal("Send 被 Kafka 生产阻塞")
	}
	<-kf.started
	close(block)
	// Kafka 返回错误被记录并忽略，fanout 仍继续执行。
	waitKafka(t, 2*time.Second, func() bool { return kf.count() == 1 && pub.count.Load() >= 1 })
}
