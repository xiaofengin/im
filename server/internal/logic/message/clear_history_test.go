package message_test

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/internal/logic"
	msgpkg "github.com/xiaofeng/im/server/internal/logic/message"
	"github.com/xiaofeng/im/server/pkg/errs"
)

func clearHistory(svc *msgpkg.Service, uid, cid string) (*messagev1.ClearHistoryResp, error) {
	return svc.ClearHistory(context.Background(), uid, &messagev1.ClearHistoryReq{Cid: cid})
}

func TestClearHistoryPersistsReadStateAndEvent(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	if _, err := sendText(t, env.svc, "alice", cid, "c1", "first"); err != nil {
		t.Fatal(err)
	}
	if _, err := sendText(t, env.svc, "alice", cid, "c2", "second"); err != nil {
		t.Fatal(err)
	}
	resp, err := clearHistory(env.svc, "bob", cid)
	if err != nil || resp.ClearSeq != 3 {
		t.Fatalf("清空历史 resp=%+v err=%v", resp, err)
	}
	conv, _ := env.fdb.conv("bob", cid)
	if conv.clearSeq != 3 || conv.readSeq != 3 || conv.readMsgIndex != 2 {
		t.Fatalf("清空后的已读状态 = %+v", conv)
	}
	ch, _ := env.fdb.channel(cid)
	if ch.maxSeq != 3 || ch.msgCount != 2 || len(env.fdb.eventsOf(cid)) != 2 {
		t.Fatalf("清空改变了全局频道: %+v", ch)
	}
	events := env.fdb.userEventsOf("bob")
	if len(events) != 1 || len(env.fdb.userEventsOf("alice")) != 0 {
		t.Fatalf("清空用户事件范围错误: bob=%d alice=%d", len(events), len(env.fdb.userEventsOf("alice")))
	}
	var event eventv1.Event
	if err := proto.Unmarshal(events[0].payload, &event); err != nil {
		t.Fatal(err)
	}
	cleared := event.GetConversationCleared()
	if event.GetType() != eventv1.EventType_EVENT_CONVERSATION_CLEARED || event.GetUserSeq() != 1 ||
		event.GetOperatorUid() != "bob" || cleared.GetCid() != cid || cleared.GetClearSeq() != 3 {
		t.Fatalf("清空用户事件 = %+v", &event)
	}

	if _, err := clearHistory(env.svc, "bob", cid); err != nil {
		t.Fatalf("重复清空: %v", err)
	}
	if got := len(env.fdb.userEventsOf("bob")); got != 1 {
		t.Fatalf("重复清空产生新事件: %d", got)
	}
	if _, err := editText(t, env.svc, "alice", cid, 3, "edited after clear"); err != nil {
		t.Fatal(err)
	}
	resp, err = clearHistory(env.svc, "bob", cid)
	if err != nil || resp.ClearSeq != 4 {
		t.Fatalf("新非消息事件后再次清空 resp=%+v err=%v", resp, err)
	}
	conv, _ = env.fdb.conv("bob", cid)
	if conv.clearSeq != 4 || conv.readSeq != 4 || conv.readMsgIndex != 2 {
		t.Fatalf("再次清空的已读状态 = %+v", conv)
	}
	if got := len(env.fdb.userEventsOf("bob")); got != 2 {
		t.Fatalf("再次清空应产生新事件: %d", got)
	}
}

func TestClearHistoryConcurrentAndRollback(t *testing.T) {
	t.Run("并发只产生一个事件", func(t *testing.T) {
		env := newTestEnv(t, nil)
		cid := "s:alice:bob"
		seedSingle(env.fdb, cid, "alice", "bob")
		if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
			t.Fatal(err)
		}
		const count = 4
		var wg sync.WaitGroup
		results := make(chan error, count)
		for i := 0; i < count; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				resp, err := clearHistory(env.svc, "bob", cid)
				if err == nil && resp.ClearSeq != 2 {
					err = errors.New("clear_seq 不一致")
				}
				results <- err
			}()
		}
		wg.Wait()
		close(results)
		for err := range results {
			if err != nil {
				t.Errorf("并发清空: %v", err)
			}
		}
		if got := len(env.fdb.userEventsOf("bob")); got != 1 {
			t.Fatalf("并发清空事件数 = %d, want 1", got)
		}
	})

	for _, tc := range []struct {
		name string
		fail func(*msgFakeDB)
	}{
		{"更新 clear_seq 失败", func(d *msgFakeDB) { d.failClearHistory = errors.New("disk full") }},
		{"写清空事件失败", func(d *msgFakeDB) { d.failInsertUserEvent = errors.New("disk full") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newTestEnv(t, nil)
			cid := "s:alice:bob"
			seedSingle(env.fdb, cid, "alice", "bob")
			if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
				t.Fatal(err)
			}
			env.fdb.setFail(tc.fail)
			_, err := clearHistory(env.svc, "bob", cid)
			wantCode(t, err, commonv1.Code_CODE_INTERNAL_ERROR)
			conv, _ := env.fdb.conv("bob", cid)
			if conv.clearSeq != 0 || conv.readSeq != 1 || conv.readMsgIndex != 0 {
				t.Fatalf("清空事务未回滚: %+v", conv)
			}
			if got := len(env.fdb.userEventsOf("bob")); got != 0 {
				t.Fatalf("回滚后用户事件数 = %d", got)
			}
		})
	}
}

func TestClearHistoryAsyncUserSinks(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
		t.Fatal(err)
	}
	pub := &fakePublisher{calls: make(chan pubCall, 1)}
	producer := &fakeUserProducer{}
	svc, err := msgpkg.New(msgpkg.Options{
		Store: env.store, IDs: env.ids, Config: env.cfg, Types: env.types,
		Publisher: pub, UserKafka: producer, Logger: discardMessageLogger(),
		Clock: func() time.Time { return testNow },
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := clearHistory(svc, "bob", cid); err != nil {
		t.Fatal(err)
	}
	select {
	case call := <-pub.calls:
		if len(call.recipients) != 1 || call.recipients[0] != "bob" ||
			call.event.GetType() != eventv1.EventType_EVENT_CONVERSATION_CLEARED {
			t.Fatalf("本人清空推送 = %+v", call)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("等待本人清空推送超时")
	}
	calls := producer.snapshot()
	if len(calls) != 1 || calls[0].event.GetConversationCleared().GetClearSeq() != 2 {
		t.Fatalf("用户 Kafka 清空事件 = %+v", calls)
	}
}

func TestClearHistoryHandlerAndParams(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	if _, err := env.svc.HandleClearHistory(context.Background(), nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("nil HandleClearHistory err = %v", err)
	}
	if _, err := env.svc.HandleClearHistory(context.Background(), &logic.Request{UID: "alice", Body: []byte{0xff}}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("非法 HandleClearHistory body err = %v", err)
	}
	if _, err := env.svc.ClearHistory(context.Background(), "alice", nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("nil ClearHistory err = %v", err)
	}
	for _, tc := range []struct {
		uid string
		cid string
	}{{"", cid}, {"alice", ""}, {"alice", strings.Repeat("c", 141)}, {"alice", "s:a\x01:b"}} {
		if _, err := env.svc.ClearHistory(context.Background(), tc.uid, &messagev1.ClearHistoryReq{Cid: tc.cid}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
			t.Fatalf("非法参数 uid=%q cid=%q err=%v", tc.uid, tc.cid, err)
		}
	}
	if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
		t.Fatal(err)
	}
	body := marshalContent(t, &messagev1.ClearHistoryReq{Cid: cid})
	pb, err := env.svc.HandleClearHistory(context.Background(), &logic.Request{UID: "bob", Body: body})
	if err != nil {
		t.Fatalf("HandleClearHistory: %v", err)
	}
	resp, ok := pb.(*messagev1.ClearHistoryResp)
	if !ok || resp.ClearSeq != 2 {
		t.Fatalf("HandleClearHistory 响应 = %T %+v", pb, resp)
	}
	var nilSvc *msgpkg.Service
	if _, err := nilSvc.ClearHistory(context.Background(), "alice", &messagev1.ClearHistoryReq{}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Fatalf("nil Service err = %v", err)
	}
}
