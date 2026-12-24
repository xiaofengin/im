package message_test

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/perm"
	"github.com/xiaofeng/im/server/pkg/errs"
)

func TestAdminSystemNoticeContentAndChannel(t *testing.T) {
	env := newTestEnv(t, nil)
	seedSingle(env.fdb, "s:alice:bob", "alice", "bob")
	content, err := proto.Marshal(&messagev1.SystemNoticeContent{Title: "维护", Text: "系统升级通知"})
	if err != nil {
		t.Fatal(err)
	}

	_, err = env.svc.Send(context.Background(), "alice", &messagev1.SendMsgReq{
		Cid: "s:alice:bob", Type: messagev1.MsgType_MSG_SYSTEM, Content: content, ClientMsgId: "sys-user-1",
	})
	if !errs.IsCode(err, commonv1.Code_CODE_MSG_INVALID) {
		t.Fatalf("普通用户发送 MSG_SYSTEM 应拒绝, got %v", err)
	}

	adminCtx := perm.WithRole(context.Background(), auth.RoleAdmin)
	resp, err := env.svc.Send(adminCtx, "rootadmin", &messagev1.SendMsgReq{
		Cid: "s:alice:bob", Type: messagev1.MsgType_MSG_SYSTEM, Content: content, ClientMsgId: "sys-admin-1",
	})
	if err != nil || resp.GetSeq() == 0 {
		t.Fatalf("admin 发送 MSG_SYSTEM 失败: %v", err)
	}

	// admin 可向不允许普通用户发送的会话类型发送普通文本
	env2 := newTestEnv(t, nil)
	env2.fdb.seedChannel("n:alice", 4, 1, 1, 0)
	if _, err := env2.svc.Send(context.Background(), "alice", &messagev1.SendMsgReq{
		Cid: "n:alice", Type: messagev1.MsgType_MSG_TEXT, Content: marshalContent(t, &messagev1.TextContent{Text: "hi"}), ClientMsgId: "sys-user-2",
	}); !errs.IsCode(err, commonv1.Code_CODE_MSG_FORBIDDEN) {
		t.Fatalf("普通用户向 system 会话发消息应拒绝, got %v", err)
	}
	if _, err := env2.svc.Send(perm.WithRole(context.Background(), auth.RoleAdmin), "system", &messagev1.SendMsgReq{
		Cid: "n:alice", Type: messagev1.MsgType_MSG_TEXT, Content: marshalContent(t, &messagev1.TextContent{Text: "hi"}), ClientMsgId: "sys-admin-2",
	}); err != nil {
		t.Fatalf("admin 向 system 会话发消息失败: %v", err)
	}
}
