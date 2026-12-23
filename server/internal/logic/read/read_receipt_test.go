package read

import (
	"context"
	"errors"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

func newReceiptEnv(t *testing.T) *testEnv {
	t.Helper()
	env := newTestEnv(t, time.Second, func(e *testEnv) { e.types.fullPushThreshold = 2 })
	env.svc.types = fakeTypes{readReceipts: true, fullPushThreshold: 4}
	cid := "g:1"
	env.store.addChannel(cid, channelv1.ConvType_CONV_TYPE_GROUP, 3, 3)
	env.store.channels[cid].MemberCount = 3
	for _, member := range []struct {
		uid string
		seq uint64
	}{{"alice", 2}, {"bob", 3}, {"carol", 1}} {
		env.store.addMember(cid, member.uid)
		env.store.addConv(member.uid, cid, channelv1.ConvType_CONV_TYPE_GROUP, member.seq, member.seq, 0)
	}
	env.store.addConv("former", cid, channelv1.ConvType_CONV_TYPE_GROUP, 3, 3, 2)
	env.store.messages[readMsgKey{cid, 2}] = &sqlcgen.Message{Cid: cid, Seq: 2, Status: 1}
	return env
}

func TestGetReadReceiptSmallAndLargeGroup(t *testing.T) {
	env := newReceiptEnv(t)
	ctx := context.Background()
	resp, err := env.svc.GetReadReceipt(ctx, "alice", &messagev1.GetReadReceiptReq{Cid: "g:1", Seq: 2})
	if err != nil {
		t.Fatal(err)
	}
	if resp.ReadCount != 2 || resp.UnreadCount != 1 || len(resp.ReadUids) != 2 ||
		resp.ReadUids[0] != "alice" || resp.ReadUids[1] != "bob" {
		t.Fatalf("小群回执 = %+v", resp)
	}
	env.store.channels["g:1"].MemberCount = 5
	resp, err = env.svc.GetReadReceipt(ctx, "alice", &messagev1.GetReadReceiptReq{Cid: "g:1", Seq: 2})
	if err != nil {
		t.Fatal(err)
	}
	if resp.ReadCount != 2 || resp.UnreadCount != 3 || len(resp.ReadUids) != 0 {
		t.Fatalf("大群回执 = %+v", resp)
	}
	env.svc.types = fakeTypes{readReceipts: true, fullPushThreshold: 0}
	resp, err = env.svc.GetReadReceipt(ctx, "alice", &messagev1.GetReadReceiptReq{Cid: "g:1", Seq: 2})
	if err != nil || len(resp.ReadUids) != 2 {
		t.Fatalf("阈值 0 应返回完整名单: %+v, %v", resp, err)
	}
}

func TestGetReadReceiptValidation(t *testing.T) {
	env := newReceiptEnv(t)
	ctx := context.Background()
	if _, err := env.svc.GetReadReceipt(ctx, "alice", nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("nil req err = %v", err)
	}
	if _, err := env.svc.GetReadReceipt(ctx, "", &messagev1.GetReadReceiptReq{Cid: "g:1", Seq: 2}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("空 uid err = %v", err)
	}
	if _, err := env.svc.GetReadReceipt(ctx, "alice", &messagev1.GetReadReceiptReq{Cid: "g:1"}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("seq=0 err = %v", err)
	}
	if _, err := env.svc.GetReadReceipt(ctx, "alice", &messagev1.GetReadReceiptReq{Cid: "g:1", Seq: 99}); !errs.IsCode(err, commonv1.Code_CODE_MSG_NOT_FOUND) {
		t.Fatalf("消息不存在 err = %v", err)
	}
	if _, err := env.svc.GetReadReceipt(ctx, "nobody", &messagev1.GetReadReceiptReq{Cid: "g:1", Seq: 2}); !errs.IsCode(err, commonv1.Code_CODE_NOT_MEMBER) {
		t.Fatalf("非成员 err = %v", err)
	}
	env.store.addChannel("s:alice:bob", channelv1.ConvType_CONV_TYPE_SINGLE, 1, 1)
	env.store.addConv("alice", "s:alice:bob", channelv1.ConvType_CONV_TYPE_SINGLE, 0, 0, 0)
	if _, err := env.svc.GetReadReceipt(ctx, "alice", &messagev1.GetReadReceiptReq{Cid: "s:alice:bob", Seq: 1}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("单聊回执 err = %v", err)
	}
	env.svc.types = fakeTypes{readReceipts: false, fullPushThreshold: 4}
	if _, err := env.svc.GetReadReceipt(ctx, "alice", &messagev1.GetReadReceiptReq{Cid: "g:1", Seq: 2}); !errs.IsCode(err, commonv1.Code_CODE_UNSUPPORTED_CMD) {
		t.Fatalf("关闭回执 err = %v", err)
	}
	env.svc.types = fakeTypes{readReceipts: true, fullPushThreshold: 4}
	env.store.readersErr = errors.New("db down")
	if _, err := env.svc.GetReadReceipt(ctx, "alice", &messagev1.GetReadReceiptReq{Cid: "g:1", Seq: 2}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Fatalf("查询错误 err = %v", err)
	}
}

func TestGetReadReceiptHandler(t *testing.T) {
	env := newReceiptEnv(t)
	ctx := context.Background()
	if _, err := env.svc.HandleGetReadReceipt(ctx, nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("nil handler err = %v", err)
	}
	if _, err := env.svc.HandleGetReadReceipt(ctx, &logic.Request{UID: "alice", Body: []byte{0xff}}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("非法 body err = %v", err)
	}
	body, err := proto.Marshal(&messagev1.GetReadReceiptReq{Cid: "g:1", Seq: 2})
	if err != nil {
		t.Fatal(err)
	}
	pb, err := env.svc.HandleGetReadReceipt(ctx, &logic.Request{UID: "alice", Body: body})
	if err != nil {
		t.Fatal(err)
	}
	resp, ok := pb.(*messagev1.GetReadReceiptResp)
	if !ok || resp.ReadCount != 2 {
		t.Fatalf("回执响应 = %T %+v", pb, resp)
	}
	var nilSvc *Service
	if _, err := nilSvc.GetReadReceipt(ctx, "alice", &messagev1.GetReadReceiptReq{}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Fatalf("nil Service err = %v", err)
	}
}
