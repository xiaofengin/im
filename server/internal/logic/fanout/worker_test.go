package fanout

import (
	"context"
	"errors"
	"sync"
	"testing"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/logic/channeltype"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
)

type fakeEventConsumer struct {
	run        func(func(context.Context, *eventv1.Event) error) error
	closeCalls int
}

func (f *fakeEventConsumer) Run(_ context.Context, handle func(context.Context, *eventv1.Event) error) error {
	return f.run(handle)
}
func (f *fakeEventConsumer) Close() { f.closeCalls++ }

type fakeWorkerStore struct {
	ch   *sqlcgen.Channel
	uids []string
	err  error
}

func (f *fakeWorkerStore) GetChannel(context.Context, string) (*sqlcgen.Channel, error) {
	return f.ch, f.err
}
func (f *fakeWorkerStore) ListChannelMemberUIDs(context.Context, string) ([]string, error) {
	return f.uids, f.err
}

type fakeWorkerTypes struct{ threshold uint32 }

func (f fakeWorkerTypes) ByConvType(channelv1.ConvType) (channeltype.Type, bool) {
	return channeltype.Type{FullPushThreshold: f.threshold}, true
}

type workerPubCall struct {
	uids  []string
	event *eventv1.Event
}

type fakeWorkerPublisher struct {
	mu    sync.Mutex
	calls []workerPubCall
	err   error
}

func (f *fakeWorkerPublisher) PublishEvent(_ context.Context, uids []string, event *eventv1.Event) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, workerPubCall{uids: append([]string(nil), uids...), event: event})
	return f.err
}

func (f *fakeWorkerPublisher) snapshot() []workerPubCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]workerPubCall(nil), f.calls...)
}

func TestEventWorkerThresholdAndErrors(t *testing.T) {
	consumer := &fakeEventConsumer{}
	store := &fakeWorkerStore{ch: &sqlcgen.Channel{Cid: "g:1", Type: 2, MemberCount: 3}, uids: []string{"a", "b"}}
	publisher := &fakeWorkerPublisher{}
	worker, err := NewEventWorker(consumer, store, publisher, fakeWorkerTypes{threshold: 2})
	if err != nil {
		t.Fatal(err)
	}
	consumer.run = func(handle func(context.Context, *eventv1.Event) error) error {
		if err := handle(context.Background(), &eventv1.Event{Type: eventv1.EventType_EVENT_CHANNEL_UPDATED, Cid: "g:1"}); err != nil {
			return err
		}
		if err := handle(context.Background(), &eventv1.Event{Type: eventv1.EventType_EVENT_MESSAGE_NEW, Cid: "g:1"}); err != nil {
			return err
		}
		store.ch.MemberCount = 2
		return handle(context.Background(), &eventv1.Event{Type: eventv1.EventType_EVENT_MESSAGE_NEW, Cid: "g:1"})
	}
	if err := worker.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	worker.Close()
	if len(publisher.calls) != 1 || len(publisher.calls[0].uids) != 2 ||
		publisher.calls[0].event.GetType() != eventv1.EventType_EVENT_CHANNEL_NOTIFY {
		t.Fatalf("大群 worker 合并通知 = %+v", publisher.calls)
	}
	if consumer.closeCalls != 1 {
		t.Fatalf("worker Close = %d", consumer.closeCalls)
	}

	store.err = errors.New("db down")
	if err := worker.Run(context.Background()); err == nil {
		t.Fatal("查询错误应传播")
	}
	store.err = nil
	store.ch.MemberCount = 3
	publisher.err = errors.New("push down")
	if err := worker.Run(context.Background()); err != nil {
		t.Fatalf("通知入队不应受后台投递错误影响: %v", err)
	}
	worker.Close()
}

func TestEventWorkerSkipsNonGroupAndEmpty(t *testing.T) {
	consumer := &fakeEventConsumer{}
	store := &fakeWorkerStore{ch: &sqlcgen.Channel{Cid: "s:a:b", Type: 1, Status: 1}}
	publisher := &fakeWorkerPublisher{}
	worker, err := NewEventWorker(consumer, store, publisher, fakeWorkerTypes{threshold: 1})
	if err != nil {
		t.Fatal(err)
	}
	consumer.run = func(handle func(context.Context, *eventv1.Event) error) error {
		return handle(context.Background(), &eventv1.Event{Type: eventv1.EventType_EVENT_MESSAGE_NEW, Cid: "s:a:b"})
	}
	if err := worker.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(publisher.calls) != 0 {
		t.Fatal("非群事件不应由群 worker 投递")
	}
}

func TestEventWorkerConstructor(t *testing.T) {
	consumer := &fakeEventConsumer{}
	store := &fakeWorkerStore{}
	publisher := &fakeWorkerPublisher{}
	types := fakeWorkerTypes{}
	if _, err := NewEventWorker(nil, store, publisher, types); err == nil {
		t.Fatal("缺 consumer 应报错")
	}
	if _, err := NewEventWorker(consumer, nil, publisher, types); err == nil {
		t.Fatal("缺 store 应报错")
	}
	if _, err := NewEventWorker(consumer, store, nil, types); err == nil {
		t.Fatal("缺 publisher 应报错")
	}
	if _, err := NewEventWorker(consumer, store, publisher, nil); err == nil {
		t.Fatal("缺 types 应报错")
	}
}
