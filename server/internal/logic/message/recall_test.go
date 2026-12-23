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
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/logic"
	msgpkg "github.com/xiaofeng/im/server/internal/logic/message"
	"github.com/xiaofeng/im/server/internal/logic/seqgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

func recallMessage(svc *msgpkg.Service, operator, cid string, seq uint64) (*messagev1.RecallMsgResp, error) {
	return svc.Recall(context.Background(), operator, &messagev1.RecallMsgReq{Cid: cid, Seq: seq})
}

func TestRecallMessagePersistsStatusAndEvent(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	if _, err := sendText(t, env.svc, "alice", cid, "c1", "to recall"); err != nil {
		t.Fatal(err)
	}
	resp, err := recallMessage(env.svc, "alice", cid, 2)
	if err != nil {
		t.Fatalf("撤回: %v", err)
	}
	if resp.Cid != cid || resp.Seq != 3 {
		t.Fatalf("撤回 ACK = %+v, want 新事件 seq=3", resp)
	}
	m := env.fdb.messagesOf(cid)[0]
	if m.status != int8(messagev1.MsgStatus_MSG_STATUS_RECALLED) || m.content.Valid ||
		m.updatedAt != testNow.UnixMilli() || m.version != 0 {
		t.Fatalf("撤回后的消息 = %+v", m)
	}
	ch, _ := env.fdb.channel(cid)
	if ch.maxSeq != 3 || ch.msgCount != 1 || ch.lastMsgSeq != 2 || ch.lastMsgAt != testNow.UnixMilli() {
		t.Fatalf("撤回错误推进消息统计: %+v", ch)
	}
	events := env.fdb.eventsOf(cid)
	if len(events) != 2 {
		t.Fatalf("事件数 = %d, want 2", len(events))
	}
	var event eventv1.Event
	if err := proto.Unmarshal(events[1].payload, &event); err != nil {
		t.Fatal(err)
	}
	if event.GetType() != eventv1.EventType_EVENT_MESSAGE_RECALLED || event.GetChannelSeq() != 3 ||
		event.GetOperatorUid() != "alice" || event.GetMessageRecalled().GetSeq() != 2 || event.GetMsgIndex() != 0 {
		t.Fatalf("撤回事件 = %+v", &event)
	}
	if _, err := recallMessage(env.svc, "alice", cid, 2); !errs.IsCode(err, commonv1.Code_CODE_MSG_GONE) {
		t.Fatalf("重复撤回 err = %v, want CODE_MSG_GONE", err)
	}
	if got := len(env.fdb.eventsOf(cid)); got != 2 {
		t.Fatalf("重复撤回新增事件，总数 = %d", got)
	}
}

func TestRecallMessagePermissionsAndWindow(t *testing.T) {
	cid := "s:alice:bob"
	t.Run("非作者", func(t *testing.T) {
		env := newTestEnv(t, nil)
		seedSingle(env.fdb, cid, "alice", "bob")
		env.fdb.seedMessage(cid, 1, 1001, "c1", "bob")
		_, err := recallMessage(env.svc, "alice", cid, 1)
		wantCode(t, err, commonv1.Code_CODE_MSG_FORBIDDEN)
	})

	t.Run("消息不存在", func(t *testing.T) {
		env := newTestEnv(t, nil)
		seedSingle(env.fdb, cid, "alice", "bob")
		_, err := recallMessage(env.svc, "alice", cid, 99)
		wantCode(t, err, commonv1.Code_CODE_MSG_NOT_FOUND)
	})

	for _, tc := range []struct {
		name      string
		window    uint32
		createdAt int64
		wantCode  commonv1.Code
	}{
		{"窗口为零禁止", 0, testNow.UnixMilli(), commonv1.Code_CODE_RECALL_WINDOW_EXPIRED},
		{"恰好 120 秒允许", 120, testNow.UnixMilli() - 120_000, 0},
		{"超过一毫秒拒绝", 120, testNow.UnixMilli() - 120_001, commonv1.Code_CODE_RECALL_WINDOW_EXPIRED},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newTestEnv(t, func(c *config.Config) { c.Gateway.Client.RecallWindowSec = tc.window })
			seedSingle(env.fdb, cid, "alice", "bob")
			env.fdb.seedMessage(cid, 1, 1001, "c1", "alice")
			env.fdb.setFail(func(d *msgFakeDB) {
				m := d.messages[msgKey{cid, 1}]
				m.createdAt = tc.createdAt
				m.content.String = string(textContent(t, "old"))
			})
			_, err := recallMessage(env.svc, "alice", cid, 1)
			if tc.wantCode == 0 && err != nil {
				t.Fatalf("边界撤回失败: %v", err)
			}
			if tc.wantCode != 0 {
				wantCode(t, err, tc.wantCode)
			}
		})
	}
}

func TestRecallMessageGroupAdmins(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "g:1"
	env.fdb.seedChannel(cid, 2, 1, 1, 0)
	for _, uid := range []string{"owner", "admin", "alice", "member"} {
		env.fdb.addMember(cid, uid)
	}
	env.fdb.setFail(func(d *msgFakeDB) {
		d.channels[cid].owner = "owner"
		d.members[memberKey{cid, "owner"}].role = 3
		d.members[memberKey{cid, "admin"}].role = 2
	})
	if _, err := sendText(t, env.svc, "alice", cid, "c1", "from member"); err != nil {
		t.Fatal(err)
	}
	env.fdb.setFail(func(d *msgFakeDB) { d.messages[msgKey{cid, 2}].createdAt = 100 })
	resp, err := recallMessage(env.svc, "admin", cid, 2)
	if err != nil || resp.Seq != 3 {
		t.Fatalf("群管理员不限时撤回 resp=%+v err=%v", resp, err)
	}
	if got := env.fdb.eventsOf(cid)[1].operatorUid; got != "admin" {
		t.Fatalf("撤回操作人 = %q, want admin", got)
	}

	if _, err := sendText(t, env.svc, "alice", cid, "c2", "another"); err != nil {
		t.Fatal(err)
	}
	env.fdb.setFail(func(d *msgFakeDB) { d.messages[msgKey{cid, 4}].createdAt = 100 })
	resp, err = recallMessage(env.svc, "owner", cid, 4)
	if err != nil || resp.Seq != 5 {
		t.Fatalf("群主不限时撤回 resp=%+v err=%v", resp, err)
	}
	if _, err := sendText(t, env.svc, "alice", cid, "c3", "third"); err != nil {
		t.Fatal(err)
	}
	_, err = recallMessage(env.svc, "member", cid, 6)
	wantCode(t, err, commonv1.Code_CODE_MSG_FORBIDDEN)
}

func TestRecallMessageRollback(t *testing.T) {
	for _, tc := range []struct {
		name string
		fail func(*msgFakeDB)
	}{
		{"更新撤回状态失败", func(d *msgFakeDB) { d.failRecallMessage = errors.New("disk full") }},
		{"写撤回事件失败", func(d *msgFakeDB) { d.failInsertEvent = errors.New("disk full") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newTestEnv(t, nil)
			cid := "s:alice:bob"
			seedSingle(env.fdb, cid, "alice", "bob")
			if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
				t.Fatal(err)
			}
			env.fdb.setFail(tc.fail)
			_, err := recallMessage(env.svc, "alice", cid, 2)
			wantCode(t, err, commonv1.Code_CODE_INTERNAL_ERROR)
			m := env.fdb.messagesOf(cid)[0]
			ch, _ := env.fdb.channel(cid)
			if m.status != 1 || !m.content.Valid || m.content.String != string(textContent(t, "old")) ||
				ch.maxSeq != 2 || ch.msgCount != 1 || len(env.fdb.eventsOf(cid)) != 1 {
				t.Fatalf("撤回事务未回滚: message=%+v channel=%+v", m, ch)
			}
		})
	}
}

func TestRecallMessageConcurrentOnlyOneEvent(t *testing.T) {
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
			_, err := recallMessage(env.svc, "alice", cid, 2)
			results <- err
		}()
	}
	wg.Wait()
	close(results)
	var success, gone int
	for err := range results {
		switch {
		case err == nil:
			success++
		case errs.IsCode(err, commonv1.Code_CODE_MSG_GONE):
			gone++
		default:
			t.Errorf("并发撤回意外错误: %v", err)
		}
	}
	if success != 1 || gone != count-1 || len(env.fdb.eventsOf(cid)) != 2 {
		t.Fatalf("并发撤回 success=%d gone=%d events=%d", success, gone, len(env.fdb.eventsOf(cid)))
	}
}

func TestRecallMessageAsyncSinks(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
		t.Fatal(err)
	}
	pub := &fakePublisher{calls: make(chan pubCall, 1)}
	producer := &fakeChannelProducer{}
	svc := env.withSinks(t, pub, producer)
	if _, err := recallMessage(svc, "alice", cid, 2); err != nil {
		t.Fatal(err)
	}
	select {
	case call := <-pub.calls:
		if len(call.recipients) != 2 || call.event.GetType() != eventv1.EventType_EVENT_MESSAGE_RECALLED ||
			call.event.GetMessageRecalled().GetSeq() != 2 {
			t.Fatalf("撤回在线扩散 = %+v", call)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("等待撤回在线扩散超时")
	}
	waitKafka(t, 2*time.Second, func() bool { return producer.count() == 1 })
	stored := env.fdb.eventsOf(cid)[1]
	var event eventv1.Event
	if err := proto.Unmarshal(stored.payload, &event); err != nil || !proto.Equal(&event, producer.snapshot()[0].event) {
		t.Fatalf("Kafka 与落库撤回事件不一致: %v", err)
	}
}

type recallErrStore struct {
	*msgpkg.MySQLStore
	err error
}

func (s *recallErrStore) RecallMessage(context.Context, msgpkg.RecallInput) (*msgpkg.RecallOutput, error) {
	return nil, s.err
}

func TestRecallMessageHandlerAndErrors(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	if _, err := env.svc.HandleRecall(context.Background(), nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("nil HandleRecall err = %v", err)
	}
	if _, err := env.svc.HandleRecall(context.Background(), &logic.Request{UID: "alice", Body: []byte{0xff}}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("非法 HandleRecall body err = %v", err)
	}
	if _, err := env.svc.Recall(context.Background(), "alice", nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("nil Recall err = %v", err)
	}
	if _, err := env.svc.Recall(context.Background(), "", &messagev1.RecallMsgReq{Cid: cid, Seq: 1}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("空 operator err = %v", err)
	}
	for _, req := range []*messagev1.RecallMsgReq{
		{Cid: "", Seq: 1},
		{Cid: strings.Repeat("c", 141), Seq: 1},
		{Cid: "s:a\x01:b", Seq: 1},
		{Cid: cid},
	} {
		if _, err := env.svc.Recall(context.Background(), "alice", req); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
			t.Fatalf("非法参数 %+v err = %v", req, err)
		}
	}
	if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
		t.Fatal(err)
	}
	svc := env.withStore(t, &recallErrStore{MySQLStore: env.store, err: seqgen.ErrChannelNotFound}, nil, nil)
	if _, err := recallMessage(svc, "alice", cid, 2); !errs.IsCode(err, commonv1.Code_CODE_CONV_NOT_FOUND) {
		t.Fatalf("会话竞态删除 err = %v", err)
	}
	body := marshalContent(t, &messagev1.RecallMsgReq{Cid: cid, Seq: 2})
	pb, err := env.svc.HandleRecall(context.Background(), &logic.Request{UID: "alice", Body: body})
	if err != nil {
		t.Fatalf("HandleRecall: %v", err)
	}
	resp, ok := pb.(*messagev1.RecallMsgResp)
	if !ok || resp.Seq != 3 {
		t.Fatalf("HandleRecall 响应 = %T %+v", pb, resp)
	}
	var nilSvc *msgpkg.Service
	if _, err := nilSvc.Recall(context.Background(), "alice", &messagev1.RecallMsgReq{}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Fatalf("nil Service err = %v", err)
	}
}
