package sync

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
	"github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
	"google.golang.org/protobuf/proto"
)

func newMessagesService(t *testing.T) (*Service, *fakeStore) {
	t.Helper()
	store := newFakeStore()
	svc, err := New(Options{Store: store})
	if err != nil {
		t.Fatal(err)
	}
	return svc, store
}

func seedVisibleMessages(store *fakeStore, cid, uid string) {
	store.channels[cid] = sqlcgen.Channel{Cid: cid, Type: 1, Status: 1, MinSeq: 1, MaxSeq: 5, MsgCount: 5}
	store.convs[convKey{uid, cid}] = sqlcgen.UserConversation{Uid: uid, Cid: cid, JoinedSeq: 1, ClearSeq: 2}
	for seq := uint64(1); seq <= 5; seq++ {
		store.messages[msgKey{cid, seq}] = sqlcgen.Message{
			Cid: cid, Seq: seq, MsgID: 1000 + seq, ClientMsgID: "m", SenderUid: "alice", Type: 1,
			Content: sql.NullString{String: "content", Valid: true}, Status: 1, MsgIndex: seq, CreatedAt: 100,
		}
	}
	store.hidden[hiddenKey{uid: uid, cid: cid, seq: 3}] = struct{}{}
	latest := store.messages[msgKey{cid, 5}]
	latest.Version = 2
	latest.EditedAt = 200
	store.messages[msgKey{cid, 5}] = latest
}

func TestGetMessagesVisiblePagination(t *testing.T) {
	svc, store := newMessagesService(t)
	cid, uid := "s:alice:bob", "bob"
	seedVisibleMessages(store, cid, uid)
	ctx := context.Background()

	before, err := svc.GetMessages(ctx, uid, &syncv1.GetMessagesReq{Cid: cid, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if before.StartSeq != 3 || !before.HasMore || len(before.Messages) != 1 || before.Messages[0].Seq != 5 {
		t.Fatalf("最新 BEFORE 页 = %+v", before)
	}
	if before.Messages[0].Version != 2 || before.Messages[0].EditedAt != 200 || before.Messages[0].MsgId != 1005 {
		t.Fatalf("当前消息状态映射错误: %+v", before.Messages[0])
	}

	next, err := svc.GetMessages(ctx, uid, &syncv1.GetMessagesReq{
		Cid: cid, AnchorSeq: 4, Direction: syncv1.PageDirection_PAGE_BEFORE, Limit: 2,
	})
	if err != nil || next.HasMore || len(next.Messages) != 0 {
		t.Fatalf("隐藏和 clear 过滤后 BEFORE 页 = %+v, %v", next, err)
	}

	after, err := svc.GetMessages(ctx, uid, &syncv1.GetMessagesReq{
		Cid: cid, AnchorSeq: 2, Direction: syncv1.PageDirection_PAGE_AFTER, Limit: 1,
	})
	if err != nil || !after.HasMore || len(after.Messages) != 1 || after.Messages[0].Seq != 4 {
		t.Fatalf("首个 AFTER 页 = %+v, %v", after, err)
	}
	after, err = svc.GetMessages(ctx, uid, &syncv1.GetMessagesReq{
		Cid: cid, AnchorSeq: 4, Direction: syncv1.PageDirection_PAGE_AFTER, Limit: 2,
	})
	if err != nil || after.HasMore || len(after.Messages) != 1 || after.Messages[0].Seq != 5 {
		t.Fatalf("末个 AFTER 页 = %+v, %v", after, err)
	}
	if store.lastVisibleClear != 2 || store.lastVisibleAnchor != 4 {
		t.Fatalf("查询过滤参数 clear=%d anchor=%d", store.lastVisibleClear, store.lastVisibleAnchor)
	}
}

func TestGetMessagesValidationAndErrors(t *testing.T) {
	svc, store := newMessagesService(t)
	cid, uid := "s:alice:bob", "bob"
	seedVisibleMessages(store, cid, uid)
	ctx := context.Background()

	if _, err := svc.GetMessages(ctx, uid, &syncv1.GetMessagesReq{Cid: cid, Direction: syncv1.PageDirection(99)}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("非法方向 err = %v", err)
	}
	if _, err := svc.GetMessages(ctx, uid, &syncv1.GetMessagesReq{Cid: cid, Limit: 1000}); err != nil {
		t.Fatal(err)
	}
	if store.lastVisibleLimit != maxMessageLimit+1 {
		t.Fatalf("limit+1 = %d, want %d", store.lastVisibleLimit, maxMessageLimit+1)
	}
	if _, err := svc.GetMessages(ctx, "", &syncv1.GetMessagesReq{Cid: cid}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("空 uid err = %v", err)
	}
	if _, err := svc.GetMessages(ctx, uid, nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("nil req err = %v", err)
	}
	if _, err := svc.GetMessages(ctx, uid, &syncv1.GetMessagesReq{}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("空 cid err = %v", err)
	}
	if _, err := svc.GetMessages(ctx, uid, &syncv1.GetMessagesReq{Cid: "s:alice:none"}); !errs.IsCode(err, commonv1.Code_CODE_CONV_NOT_FOUND) {
		t.Fatalf("会话不存在 err = %v", err)
	}
	if _, err := svc.GetMessages(ctx, "nobody", &syncv1.GetMessagesReq{Cid: cid}); !errs.IsCode(err, commonv1.Code_CODE_NOT_MEMBER) {
		t.Fatalf("非成员 err = %v", err)
	}
	store.convs[convKey{uid, cid}] = sqlcgen.UserConversation{Uid: uid, Cid: cid, LeftSeq: 4, ClearSeq: 2}
	left, err := svc.GetMessages(ctx, uid, &syncv1.GetMessagesReq{Cid: cid})
	if err != nil || left.StartSeq != 3 || left.HasMore || len(left.Messages) != 0 {
		t.Fatalf("已退出成员响应 = %+v, %v", left, err)
	}
	store.convs[convKey{uid, cid}] = sqlcgen.UserConversation{Uid: uid, Cid: cid, JoinedSeq: 1, ClearSeq: 2}
	store.failVisible = errors.New("db down")
	if _, err := svc.GetMessages(ctx, uid, &syncv1.GetMessagesReq{Cid: cid}); err == nil || errs.IsCode(err, commonv1.Code_CODE_MSG_INVALID) {
		t.Fatalf("查询错误 err = %v", err)
	}

	if _, err := svc.HandleGetMessages(ctx, nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("nil HandleGetMessages err = %v", err)
	}
	if _, err := svc.HandleGetMessages(ctx, &logic.Request{UID: uid, Body: []byte{0xff}}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("非法 HandleGetMessages body err = %v", err)
	}
	body, err := proto.Marshal(&syncv1.GetMessagesReq{Cid: cid})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.HandleGetMessages(ctx, &logic.Request{UID: uid, Body: body}); err == nil {
		t.Fatal("查询失败应透传")
	}
	var nilSvc *Service
	if _, err := nilSvc.GetMessages(ctx, uid, &syncv1.GetMessagesReq{}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Fatalf("nil Service err = %v", err)
	}
}
