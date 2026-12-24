package sender

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/xiaofeng/im/sdk/core/protocol"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
)

func TestSendConversationNotFoundGuidanceAndRetry(t *testing.T) {
	store := newFakeStore()
	req := &fakeRequester{requestErr: &protocol.RPCError{
		Cmd: framev1.Cmd_CMD_SEND_MSG, Code: commonv1.Code_CODE_CONV_NOT_FOUND, Msg: "会话不存在",
	}}
	s, err := New(req, store, "u1")
	if err != nil {
		t.Fatal(err)
	}
	res := s.Send(context.Background(), Request{
		CID: "s:u1:u2", Type: messagev1.MsgType_MSG_TEXT, Content: []byte("payload"), ClientMsgID: "cm-conv-1",
	})
	if res.Code != 30001 || !errors.Is(res.Err, ErrConversationNotFound) {
		t.Fatalf("30001 未透传为引导错误: code=%d err=%v", res.Code, res.Err)
	}
	if !strings.Contains(res.Err.Error(), "CreateConversation") {
		t.Fatalf("错误文案未包含创建会话引导: %s", res.Err.Error())
	}
	if req.calls != 1 {
		t.Fatalf("30001 不应自动盲重发, calls=%d", req.calls)
	}
	if local := store.get("s:u1:u2", "cm-conv-1"); local == nil || local.SendStatus != 2 {
		t.Fatalf("本地消息应标记为发送失败状态 2: %+v", local)
	}
}
