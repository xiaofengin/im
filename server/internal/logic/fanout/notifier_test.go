package fanout

import (
	"testing"
	"time"

	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
)

func TestNotifierMergesWindowAndFlushesOnClose(t *testing.T) {
	publisher := &fakeWorkerPublisher{}
	notifier := NewNotifier(publisher, 20*time.Millisecond, nil)
	uids := []string{"a", "b"}
	notifier.Notify("g:1", uids, 1, 100)
	notifier.Notify("g:1", uids, 3, 300)
	notifier.Notify("g:1", uids, 2, 200)
	time.Sleep(60 * time.Millisecond)
	calls := publisher.snapshot()
	if len(calls) != 1 {
		t.Fatalf("窗口内通知次数 = %d, want 1", len(calls))
	}
	event := calls[0].event
	if event.GetType() != eventv1.EventType_EVENT_CHANNEL_NOTIFY || event.GetChannelSeq() != 0 ||
		event.GetCid() != "g:1" || event.GetChannelNotify().GetMaxSeq() != 3 || event.GetCreatedAt() != 300 {
		t.Fatalf("合并通知 = %+v", event)
	}
	if event.GetChannelNotify().GetCid() != "g:1" {
		t.Fatal("notify cid 错误")
	}
	notifier.Notify("g:1", uids, 4, 400)
	if err := notifier.Close(); err != nil {
		t.Fatal(err)
	}
	calls = publisher.snapshot()
	if len(calls) != 2 || calls[1].event.GetChannelNotify().GetMaxSeq() != 4 {
		t.Fatalf("关闭时未冲刷通知: %+v", calls)
	}
	notifier.Notify("", uids, 5, 500)
	notifier.Notify("g:empty", nil, 5, 500)
	if len(publisher.snapshot()) != 2 {
		t.Fatal("空输入不应产生通知")
	}
}
