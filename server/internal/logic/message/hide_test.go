package message_test

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/internal/logic"
	msgpkg "github.com/xiaofeng/im/server/internal/logic/message"
)

func deleteSelf(svc *msgpkg.Service, uid, cid string, seqs ...uint64) (*messagev1.DeleteMsgResp, error) {
	return svc.Delete(context.Background(), uid, &messagev1.DeleteMsgReq{
		Cid: cid, Seq: seqs, Scope: messagev1.DeleteScope_DELETE_SCOPE_SELF,
	})
}

func TestHideMessagesPersistsUserEventAndIdempotency(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	if _, err := sendText(t, env.svc, "alice", cid, "c1", "first"); err != nil {
		t.Fatal(err)
	}
	if _, err := sendText(t, env.svc, "alice", cid, "c2", "second"); err != nil {
		t.Fatal(err)
	}
	resp, err := deleteSelf(env.svc, "alice", cid, 3, 2)
	if err != nil {
		t.Fatalf("仅自己删除: %v", err)
	}
	if len(resp.Seq) != 2 || resp.Seq[0] != 2 || resp.Seq[1] != 3 {
		t.Fatalf("隐藏 ACK = %+v", resp)
	}
	hidden := env.fdb.hiddenSeqs("alice", cid)
	if len(hidden) != 2 || hidden[0] != 2 || hidden[1] != 3 {
		t.Fatalf("隐藏记录 = %v", hidden)
	}
	if got := len(env.fdb.hiddenSeqs("bob", cid)); got != 0 {
		t.Fatalf("对方不应有隐藏记录: %d", got)
	}
	for _, m := range env.fdb.messagesOf(cid) {
		if m.status != 1 || !m.content.Valid {
			t.Fatalf("仅自己删除修改了全局消息: %+v", m)
		}
	}
	ch, _ := env.fdb.channel(cid)
	if ch.maxSeq != 3 || len(env.fdb.eventsOf(cid)) != 2 {
		t.Fatalf("隐藏不应产生频道事件: channel=%+v", ch)
	}
	events := env.fdb.userEventsOf("alice")
	if len(events) != 1 {
		t.Fatalf("本人用户事件数 = %d, want 1", len(events))
	}
	var event eventv1.Event
	if err := proto.Unmarshal(events[0].payload, &event); err != nil {
		t.Fatal(err)
	}
	hiddenEvent := event.GetMessageHidden()
	if event.GetType() != eventv1.EventType_EVENT_MESSAGE_HIDDEN || event.GetUserSeq() != 1 ||
		event.GetChannelSeq() != 0 || event.GetOperatorUid() != "alice" || hiddenEvent.GetCid() != cid ||
		len(hiddenEvent.GetSeq()) != 2 || hiddenEvent.GetSeq()[0] != 2 || hiddenEvent.GetSeq()[1] != 3 {
		t.Fatalf("隐藏用户事件 = %+v", &event)
	}
	if got := len(env.fdb.userEventsOf("bob")); got != 0 {
		t.Fatalf("对方不应收到隐藏事件: %d", got)
	}

	if _, err := deleteSelf(env.svc, "alice", cid, 2, 3); err != nil {
		t.Fatalf("重复隐藏: %v", err)
	}
	if got := len(env.fdb.userEventsOf("alice")); got != 1 {
		t.Fatalf("重复隐藏产生新事件: %d", got)
	}
	if env.fdb.userSeqs["alice"].maxSeq != 1 {
		t.Fatalf("重复隐藏消耗 user_seq: %d", env.fdb.userSeqs["alice"].maxSeq)
	}

	if _, err := sendText(t, env.svc, "alice", cid, "c3", "third"); err != nil {
		t.Fatal(err)
	}
	if _, err := deleteSelf(env.svc, "alice", cid, 4, 2); err != nil {
		t.Fatal(err)
	}
	events = env.fdb.userEventsOf("alice")
	if len(events) != 2 {
		t.Fatalf("部分重复隐藏事件数 = %d, want 2", len(events))
	}
	if err := proto.Unmarshal(events[1].payload, &event); err != nil {
		t.Fatal(err)
	}
	if got := event.GetMessageHidden().GetSeq(); len(got) != 1 || got[0] != 4 || event.GetUserSeq() != 2 {
		t.Fatalf("部分重复批次应只下发新增 seq: %+v", event.GetMessageHidden())
	}
}

func TestHideMessagesConcurrentOnlyOneEvent(t *testing.T) {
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
			_, err := deleteSelf(env.svc, "alice", cid, 2)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	for err := range results {
		if err != nil {
			t.Errorf("并发隐藏失败: %v", err)
		}
	}
	if got := len(env.fdb.hiddenSeqs("alice", cid)); got != 1 {
		t.Fatalf("隐藏记录数 = %d, want 1", got)
	}
	if got := len(env.fdb.userEventsOf("alice")); got != 1 {
		t.Fatalf("并发隐藏事件数 = %d, want 1", got)
	}
}

func TestHideMessagesAllowsRecalledAndValidatesMessage(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
		t.Fatal(err)
	}
	if _, err := recallMessage(env.svc, "alice", cid, 2); err != nil {
		t.Fatal(err)
	}
	if _, err := deleteSelf(env.svc, "alice", cid, 2); err != nil {
		t.Fatalf("隐藏已撤回消息: %v", err)
	}
	if m := env.fdb.messagesOf(cid)[0]; m.status != 2 {
		t.Fatalf("隐藏改变了撤回状态: %+v", m)
	}
	_, err := deleteSelf(env.svc, "alice", cid, 99)
	wantCode(t, err, commonv1.Code_CODE_MSG_NOT_FOUND)
}

func TestHideMessagesRollback(t *testing.T) {
	for _, tc := range []struct {
		name string
		fail func(*msgFakeDB)
	}{
		{"写隐藏记录失败", func(d *msgFakeDB) { d.failHideMessage = errors.New("disk full") }},
		{"写用户事件失败", func(d *msgFakeDB) { d.failInsertUserEvent = errors.New("disk full") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newTestEnv(t, nil)
			cid := "s:alice:bob"
			seedSingle(env.fdb, cid, "alice", "bob")
			if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
				t.Fatal(err)
			}
			env.fdb.setFail(tc.fail)
			_, err := deleteSelf(env.svc, "alice", cid, 2)
			wantCode(t, err, commonv1.Code_CODE_INTERNAL_ERROR)
			if got := len(env.fdb.hiddenSeqs("alice", cid)); got != 0 {
				t.Fatalf("回滚后隐藏记录数 = %d", got)
			}
			if got := len(env.fdb.userEventsOf("alice")); got != 0 {
				t.Fatalf("回滚后用户事件数 = %d", got)
			}
			if seq := env.fdb.userSeqs["alice"]; seq != nil && seq.maxSeq != 0 {
				t.Fatalf("回滚消耗了 user_seq: %+v", seq)
			}
		})
	}

	t.Run("批次中途缺消息全部回滚", func(t *testing.T) {
		env := newTestEnv(t, nil)
		cid := "s:alice:bob"
		seedSingle(env.fdb, cid, "alice", "bob")
		if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
			t.Fatal(err)
		}
		_, err := env.store.HideMessages(context.Background(), msgpkg.HideInput{
			UID: "alice", CID: cid, Seqs: []uint64{2, 99}, Now: testNow.UnixMilli(),
		})
		wantCode(t, err, commonv1.Code_CODE_MSG_NOT_FOUND)
		if got := len(env.fdb.hiddenSeqs("alice", cid)); got != 0 {
			t.Fatalf("批次失败后隐藏记录数 = %d", got)
		}
	})
}

type fakeUserProducer struct {
	mu    sync.Mutex
	calls []kafkaCall
}

func (p *fakeUserProducer) PublishUserEvent(_ context.Context, _ string, event *eventv1.Event) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, kafkaCall{event: event})
	return nil
}

func (p *fakeUserProducer) snapshot() []kafkaCall {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]kafkaCall(nil), p.calls...)
}

func TestHideMessagesAsyncUserSinks(t *testing.T) {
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
	if _, err := deleteSelf(svc, "alice", cid, 2); err != nil {
		t.Fatal(err)
	}
	select {
	case call := <-pub.calls:
		if len(call.recipients) != 1 || call.recipients[0] != "alice" ||
			call.event.GetType() != eventv1.EventType_EVENT_MESSAGE_HIDDEN {
			t.Fatalf("本人隐藏推送 = %+v", call)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("等待本人隐藏推送超时")
	}
	calls := producer.snapshot()
	if len(calls) != 1 {
		t.Fatalf("用户 Kafka 调用数 = %d, want 1", len(calls))
	}
	stored := env.fdb.userEventsOf("alice")[0]
	var event eventv1.Event
	if err := proto.Unmarshal(stored.payload, &event); err != nil || !proto.Equal(&event, calls[0].event) {
		t.Fatalf("Kafka 与落库隐藏事件不一致: %v", err)
	}
}

func TestHideMessageHandler(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
		t.Fatal(err)
	}
	body := marshalContent(t, &messagev1.DeleteMsgReq{
		Cid: cid, Seq: []uint64{2}, Scope: messagev1.DeleteScope_DELETE_SCOPE_SELF,
	})
	pb, err := env.svc.HandleDelete(context.Background(), &logic.Request{UID: "alice", Body: body})
	if err != nil {
		t.Fatalf("HandleDelete scope=SELF: %v", err)
	}
	resp, ok := pb.(*messagev1.DeleteMsgResp)
	if !ok || len(resp.Seq) != 1 || resp.Seq[0] != 2 {
		t.Fatalf("HandleDelete 响应 = %T %+v", pb, resp)
	}
}

func TestDeleteDefaultScopeIsSelf(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
		t.Fatal(err)
	}
	if _, err := env.svc.Delete(context.Background(), "alice", &messagev1.DeleteMsgReq{Cid: cid, Seq: []uint64{2}}); err != nil {
		t.Fatalf("默认 scope 应按 SELF 处理: %v", err)
	}
	if got := len(env.fdb.hiddenSeqs("alice", cid)); got != 1 {
		t.Fatalf("默认 scope 隐藏记录数 = %d", got)
	}
	if got := env.fdb.messagesOf(cid)[0].status; got != 1 {
		t.Fatalf("默认 scope 修改了全局状态: %d", got)
	}
}
