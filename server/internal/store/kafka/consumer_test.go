package kafka

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
)

type fakePollClient struct {
	mu         sync.Mutex
	batches    [][]*kgo.Record
	commits    []*kgo.Record
	closeCalls int
	cancel     context.CancelFunc
}

func (f *fakePollClient) Poll(ctx context.Context) ([]*kgo.Record, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.batches) == 0 {
		f.cancel()
		return nil, ctx.Err()
	}
	batch := f.batches[0]
	f.batches = f.batches[1:]
	return batch, nil
}
func (f *fakePollClient) MarkCommitRecords(records ...*kgo.Record) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.commits = append(f.commits, records...)
}
func (f *fakePollClient) Close() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.closeCalls++
}

func TestConsumerDecodeCommitAndClose(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	payload, err := proto.Marshal(&eventv1.Event{Type: eventv1.EventType_EVENT_MESSAGE_NEW, Cid: "g:1", ChannelSeq: 1})
	if err != nil {
		t.Fatal(err)
	}
	client := &fakePollClient{cancel: cancel, batches: [][]*kgo.Record{
		{{Value: []byte{0xff}}, {Value: payload}},
	}}
	consumer := &Consumer{client: client, log: discardLogger()}
	var calls int
	if err := consumer.Run(ctx, func(_ context.Context, event *eventv1.Event) error {
		calls++
		if event.GetCid() != "g:1" {
			t.Fatalf("事件 = %+v", event)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || len(client.commits) != 2 {
		t.Fatalf("处理/提交 calls=%d commits=%d", calls, len(client.commits))
	}
	consumer.Close()
	consumer.Close()
	if client.closeCalls != 1 {
		t.Fatalf("Close 次数 = %d", client.closeCalls)
	}
}

func TestConsumerHandlerErrorDoesNotCommit(t *testing.T) {
	payload, err := proto.Marshal(&eventv1.Event{Type: eventv1.EventType_EVENT_MESSAGE_NEW, Cid: "g:1"})
	if err != nil {
		t.Fatal(err)
	}
	_, cancel := context.WithCancel(context.Background())
	client := &fakePollClient{cancel: cancel, batches: [][]*kgo.Record{{{Value: payload}}}}
	consumer := &Consumer{client: client, log: discardLogger()}
	want := errors.New("push failed")
	if err := consumer.Run(context.Background(), func(context.Context, *eventv1.Event) error { return want }); !errors.Is(err, want) {
		t.Fatalf("Run err = %v, want %v", err, want)
	}
	if len(client.commits) != 0 {
		t.Fatalf("失败记录不应提交: %d", len(client.commits))
	}
	if err := consumer.Run(context.Background(), nil); err == nil {
		t.Fatal("nil handler 应报错")
	}
}

func TestNewConsumerValidation(t *testing.T) {
	if _, err := NewConsumer(ConsumerOptions{}); err == nil {
		t.Fatal("空 brokers 应报错")
	}
}

type blockingCloseClient struct {
	closed chan struct{}
}

func (b *blockingCloseClient) Poll(context.Context) ([]*kgo.Record, error) {
	<-b.closed
	return nil, context.Canceled
}
func (b *blockingCloseClient) MarkCommitRecords(...*kgo.Record) {}
func (b *blockingCloseClient) Close()                           { <-b.closed }

func TestConsumerCloseTimeoutDoesNotBlock(t *testing.T) {
	bc := &blockingCloseClient{closed: make(chan struct{})}
	defer close(bc.closed)
	c := &Consumer{client: bc, log: discardLogger(), closeTimeout: 80 * time.Millisecond}
	start := time.Now()
	c.Close()
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("底层 Close 永久阻塞时 Consumer.Close 不应阻塞，耗时 %v", elapsed)
	}
}
