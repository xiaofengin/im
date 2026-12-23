package message_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/internal/logic"
	msgpkg "github.com/xiaofeng/im/server/internal/logic/message"
	"github.com/xiaofeng/im/server/internal/logic/seqgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

func deleteAll(svc *msgpkg.Service, operator, cid string, seqs ...uint64) (*messagev1.DeleteMsgResp, error) {
	return svc.Delete(context.Background(), operator, &messagev1.DeleteMsgReq{
		Cid: cid, Seq: seqs, Scope: messagev1.DeleteScope_DELETE_SCOPE_ALL,
	})
}

func seedDeleteGroup(env *testEnv, cid string) {
	env.fdb.seedChannel(cid, 2, 1, 1, 0)
	for _, uid := range []string{"owner", "admin", "alice", "member"} {
		env.fdb.addMember(cid, uid)
	}
	env.fdb.setFail(func(d *msgFakeDB) {
		d.channels[cid].owner = "owner"
		d.members[memberKey{cid, "owner"}].role = 3
		d.members[memberKey{cid, "admin"}].role = 2
	})
}

func TestDeleteMessagesBatchAndRecalled(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "g:1"
	seedDeleteGroup(env, cid)
	if _, err := sendText(t, env.svc, "alice", cid, "c1", "first"); err != nil {
		t.Fatal(err)
	}
	if _, err := sendText(t, env.svc, "alice", cid, "c2", "second"); err != nil {
		t.Fatal(err)
	}
	if _, err := recallMessage(env.svc, "alice", cid, 3); err != nil {
		t.Fatal(err)
	}
	resp, err := deleteAll(env.svc, "admin", cid, 3, 2)
	if err != nil {
		t.Fatalf("管理员批量删除: %v", err)
	}
	if resp.Cid != cid || len(resp.Seq) != 2 || resp.Seq[0] != 2 || resp.Seq[1] != 3 {
		t.Fatalf("删除 ACK = %+v", resp)
	}
	for _, m := range env.fdb.messagesOf(cid) {
		if m.status != int8(messagev1.MsgStatus_MSG_STATUS_DELETED) || m.content.Valid {
			t.Fatalf("软删除后的消息 = %+v", m)
		}
	}
	ch, _ := env.fdb.channel(cid)
	if ch.maxSeq != 5 || ch.msgCount != 2 || ch.lastMsgSeq != 3 {
		t.Fatalf("删除错误推进消息统计: %+v", ch)
	}
	events := env.fdb.eventsOf(cid)
	if len(events) != 4 {
		t.Fatalf("事件数 = %d, want 4", len(events))
	}
	var event eventv1.Event
	if err := proto.Unmarshal(events[3].payload, &event); err != nil {
		t.Fatal(err)
	}
	deleted := event.GetMessageDeleted().GetSeq()
	if event.GetType() != eventv1.EventType_EVENT_MESSAGE_DELETED || event.GetChannelSeq() != 5 ||
		event.GetOperatorUid() != "admin" || len(deleted) != 2 || deleted[0] != 2 || deleted[1] != 3 || event.GetMsgIndex() != 0 {
		t.Fatalf("删除事件 = %+v", &event)
	}
	if _, err := deleteAll(env.svc, "admin", cid, 2); !errs.IsCode(err, commonv1.Code_CODE_MSG_GONE) {
		t.Fatalf("重复删除 err = %v, want CODE_MSG_GONE", err)
	}
}

func TestDeleteMessagesPermissionsAndParams(t *testing.T) {
	t.Run("单聊不能对所有人删除", func(t *testing.T) {
		env := newTestEnv(t, nil)
		cid := "s:alice:bob"
		seedSingle(env.fdb, cid, "alice", "bob")
		if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
			t.Fatal(err)
		}
		_, err := deleteAll(env.svc, "alice", cid, 2)
		wantCode(t, err, commonv1.Code_CODE_MSG_FORBIDDEN)
		if got := len(env.fdb.eventsOf(cid)); got != 1 {
			t.Fatalf("越权删除新增事件: %d", got)
		}
	})

	t.Run("普通群成员不能删除", func(t *testing.T) {
		env := newTestEnv(t, nil)
		cid := "g:1"
		seedDeleteGroup(env, cid)
		if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
			t.Fatal(err)
		}
		_, err := deleteAll(env.svc, "member", cid, 2)
		wantCode(t, err, commonv1.Code_CODE_MSG_FORBIDDEN)
	})

	t.Run("群主可删除", func(t *testing.T) {
		env := newTestEnv(t, nil)
		cid := "g:1"
		seedDeleteGroup(env, cid)
		if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
			t.Fatal(err)
		}
		if _, err := deleteAll(env.svc, "owner", cid, 2); err != nil {
			t.Fatalf("群主删除: %v", err)
		}
	})

	t.Run("参数", func(t *testing.T) {
		env := newTestEnv(t, nil)
		cases := []struct {
			name string
			uid  string
			req  *messagev1.DeleteMsgReq
		}{
			{"nil", "admin", nil},
			{"空 uid", "", &messagev1.DeleteMsgReq{Cid: "g:1", Seq: []uint64{1}, Scope: messagev1.DeleteScope_DELETE_SCOPE_ALL}},
			{"默认 scope", "admin", &messagev1.DeleteMsgReq{Cid: "g:1", Seq: []uint64{1}}},
			{"SELF 留待 P5-5", "admin", &messagev1.DeleteMsgReq{Cid: "g:1", Seq: []uint64{1}, Scope: messagev1.DeleteScope_DELETE_SCOPE_SELF}},
			{"空 cid", "admin", &messagev1.DeleteMsgReq{Seq: []uint64{1}, Scope: messagev1.DeleteScope_DELETE_SCOPE_ALL}},
			{"cid 过长", "admin", &messagev1.DeleteMsgReq{Cid: strings.Repeat("c", 141), Seq: []uint64{1}, Scope: messagev1.DeleteScope_DELETE_SCOPE_ALL}},
			{"cid 控制字符", "admin", &messagev1.DeleteMsgReq{Cid: "g:\x01", Seq: []uint64{1}, Scope: messagev1.DeleteScope_DELETE_SCOPE_ALL}},
			{"空 seq 列表", "admin", &messagev1.DeleteMsgReq{Cid: "g:1", Scope: messagev1.DeleteScope_DELETE_SCOPE_ALL}},
			{"seq 为零", "admin", &messagev1.DeleteMsgReq{Cid: "g:1", Seq: []uint64{0}, Scope: messagev1.DeleteScope_DELETE_SCOPE_ALL}},
			{"seq 重复", "admin", &messagev1.DeleteMsgReq{Cid: "g:1", Seq: []uint64{2, 1, 2}, Scope: messagev1.DeleteScope_DELETE_SCOPE_ALL}},
		}
		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				_, err := env.svc.Delete(context.Background(), tc.uid, tc.req)
				wantCode(t, err, commonv1.Code_CODE_INVALID_PARAM)
			})
		}
	})
}

func TestDeleteMessagesRollback(t *testing.T) {
	for _, tc := range []struct {
		name string
		fail func(*msgFakeDB)
	}{
		{"更新删除状态失败", func(d *msgFakeDB) { d.failDeleteMessage = errors.New("disk full") }},
		{"写删除事件失败", func(d *msgFakeDB) { d.failInsertEvent = errors.New("disk full") }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			env := newTestEnv(t, nil)
			cid := "g:1"
			seedDeleteGroup(env, cid)
			if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
				t.Fatal(err)
			}
			env.fdb.setFail(tc.fail)
			_, err := deleteAll(env.svc, "admin", cid, 2)
			wantCode(t, err, commonv1.Code_CODE_INTERNAL_ERROR)
			m := env.fdb.messagesOf(cid)[0]
			ch, _ := env.fdb.channel(cid)
			if m.status != 1 || !m.content.Valid || ch.maxSeq != 2 || len(env.fdb.eventsOf(cid)) != 1 {
				t.Fatalf("删除事务未回滚: message=%+v channel=%+v", m, ch)
			}
		})
	}

	t.Run("批次中途缺消息全部回滚", func(t *testing.T) {
		env := newTestEnv(t, nil)
		cid := "g:1"
		seedDeleteGroup(env, cid)
		if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
			t.Fatal(err)
		}
		_, err := env.store.DeleteMessages(context.Background(), msgpkg.DeleteInput{
			CID: cid, Seqs: []uint64{2, 99}, OperatorUID: "admin", Now: testNow.UnixMilli(), Authorized: true,
		})
		wantCode(t, err, commonv1.Code_CODE_MSG_NOT_FOUND)
		m := env.fdb.messagesOf(cid)[0]
		if m.status != 1 || !m.content.Valid {
			t.Fatalf("批次失败后消息被修改: %+v", m)
		}
	})

	t.Run("Store 未授权", func(t *testing.T) {
		env := newTestEnv(t, nil)
		_, err := env.store.DeleteMessages(context.Background(), msgpkg.DeleteInput{})
		wantCode(t, err, commonv1.Code_CODE_MSG_FORBIDDEN)
	})
}

func TestDeleteMessagesAsyncSinks(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "g:1"
	seedDeleteGroup(env, cid)
	if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
		t.Fatal(err)
	}
	pub := &fakePublisher{calls: make(chan pubCall, 1)}
	producer := &fakeChannelProducer{}
	svc := env.withSinks(t, pub, producer)
	if _, err := deleteAll(svc, "admin", cid, 2); err != nil {
		t.Fatal(err)
	}
	select {
	case call := <-pub.calls:
		if len(call.recipients) != 4 || call.event.GetType() != eventv1.EventType_EVENT_MESSAGE_DELETED ||
			call.event.GetMessageDeleted().GetSeq()[0] != 2 {
			t.Fatalf("删除在线扩散 = %+v", call)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("等待删除在线扩散超时")
	}
	waitKafka(t, 2*time.Second, func() bool { return producer.count() == 1 })
	stored := env.fdb.eventsOf(cid)[1]
	var event eventv1.Event
	if err := proto.Unmarshal(stored.payload, &event); err != nil || !proto.Equal(&event, producer.snapshot()[0].event) {
		t.Fatalf("Kafka 与落库删除事件不一致: %v", err)
	}
}

type deleteErrStore struct {
	*msgpkg.MySQLStore
	err error
}

func (s *deleteErrStore) DeleteMessages(context.Context, msgpkg.DeleteInput) (*msgpkg.DeleteOutput, error) {
	return nil, s.err
}

func TestDeleteMessageHandlerAndStoreError(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "g:1"
	seedDeleteGroup(env, cid)
	if _, err := env.svc.HandleDelete(context.Background(), nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("nil HandleDelete err = %v", err)
	}
	if _, err := env.svc.HandleDelete(context.Background(), &logic.Request{UID: "admin", Body: []byte{0xff}}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("非法 HandleDelete body err = %v", err)
	}
	if _, err := sendText(t, env.svc, "alice", cid, "c1", "old"); err != nil {
		t.Fatal(err)
	}
	svc := env.withStore(t, &deleteErrStore{MySQLStore: env.store, err: seqgen.ErrChannelNotFound}, nil, nil)
	if _, err := deleteAll(svc, "admin", cid, 2); !errs.IsCode(err, commonv1.Code_CODE_CONV_NOT_FOUND) {
		t.Fatalf("会话竞态删除 err = %v", err)
	}
	body := marshalContent(t, &messagev1.DeleteMsgReq{
		Cid: cid, Seq: []uint64{2}, Scope: messagev1.DeleteScope_DELETE_SCOPE_ALL,
	})
	pb, err := env.svc.HandleDelete(context.Background(), &logic.Request{UID: "admin", Body: body})
	if err != nil {
		t.Fatalf("HandleDelete: %v", err)
	}
	resp, ok := pb.(*messagev1.DeleteMsgResp)
	if !ok || len(resp.Seq) != 1 || resp.Seq[0] != 2 {
		t.Fatalf("HandleDelete 响应 = %T %+v", pb, resp)
	}
	var nilSvc *msgpkg.Service
	if _, err := nilSvc.Delete(context.Background(), "admin", &messagev1.DeleteMsgReq{}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Fatalf("nil Service err = %v", err)
	}
}
