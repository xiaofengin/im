//go:build integration

package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/tools/imcli/internal/client"
)

func TestM1EditMessageOnlineAndOffline(t *testing.T) {
	env := newM1Env(t)
	alice, bob := env.uidBase+"a", env.uidBase+"b"
	cid := env.seedSingle(t, alice, bob)
	aliceClient := env.dial(t, alice, "alice-phone", commonv1.Platform_PLATFORM_IOS)
	bobClient := env.dial(t, bob, "bob-phone", commonv1.Platform_PLATFORM_IOS)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	content, err := proto.Marshal(&messagev1.TextContent{Text: "original"})
	if err != nil {
		t.Fatal(err)
	}
	ack, err := aliceClient.SendText(ctx, cid, "original", "edit-online-offline")
	if err != nil {
		t.Fatalf("发送原消息: %v", err)
	}
	m1WaitEvent(t, bobClient, func(ev *eventv1.Event) bool {
		return ev.GetType() == eventv1.EventType_EVENT_MESSAGE_NEW && ev.GetChannelSeq() == ack.GetSeq()
	})

	edit := func(text string) *messagev1.EditMsgResp {
		t.Helper()
		content, err = proto.Marshal(&messagev1.TextContent{Text: text})
		if err != nil {
			t.Fatal(err)
		}
		resp := &messagev1.EditMsgResp{}
		if err := aliceClient.Request(ctx, framev1.Cmd_CMD_EDIT_MSG, &messagev1.EditMsgReq{
			Cid: cid, Seq: ack.GetSeq(), Content: content,
		}, resp); err != nil {
			t.Fatalf("编辑消息: %v", err)
		}
		return resp
	}
	first := edit("edited online")
	if first.GetVersion() != 1 || first.GetEditedAt() == 0 {
		t.Fatalf("首次编辑 ACK = %+v", first)
	}
	online := m1WaitEvent(t, bobClient, func(ev *eventv1.Event) bool {
		return ev.GetType() == eventv1.EventType_EVENT_MESSAGE_EDITED
	})
	if online.GetMessageEdited().GetVersion() != 1 || online.GetMessageEdited().GetSeq() != ack.GetSeq() {
		t.Fatalf("在线编辑事件 = %+v", online.GetMessageEdited())
	}

	forbidden := &messagev1.EditMsgResp{}
	err = bobClient.Request(ctx, framev1.Cmd_CMD_EDIT_MSG, &messagev1.EditMsgReq{
		Cid: cid, Seq: ack.GetSeq(), Content: content,
	}, forbidden)
	var rpcErr *client.RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != commonv1.Code_CODE_MSG_FORBIDDEN {
		t.Fatalf("非作者编辑错误 = %v, want CODE_MSG_FORBIDDEN", err)
	}
	if err := bobClient.Close(); err != nil {
		t.Fatalf("Bob 离线: %v", err)
	}
	second := edit("edited offline")
	if second.GetVersion() != 2 {
		t.Fatalf("第二次编辑 ACK = %+v", second)
	}

	bobClient = env.dial(t, bob, "bob-phone", commonv1.Platform_PLATFORM_IOS)
	resp, err := bobClient.SyncChannelEvents(ctx, cid, 0, 50)
	if err != nil {
		t.Fatalf("离线恢复编辑事件: %v", err)
	}
	var edits []*eventv1.MessageEdited
	for _, ev := range resp.GetEvents() {
		if ev.GetType() == eventv1.EventType_EVENT_MESSAGE_EDITED {
			edits = append(edits, ev.GetMessageEdited())
		}
	}
	if len(edits) != 2 || edits[0].GetVersion() != 1 || edits[1].GetVersion() != 2 {
		t.Fatalf("恢复编辑事件 = %+v", edits)
	}
	var final messagev1.TextContent
	if err := proto.Unmarshal(edits[1].GetContent(), &final); err != nil || final.GetText() != "edited offline" {
		t.Fatalf("最终编辑内容 = %q, err=%v", final.GetText(), err)
	}
	var version uint32
	var editedAt int64
	var stored []byte
	if err := env.db.QueryRowContext(ctx,
		"SELECT version, edited_at, content FROM messages WHERE cid = ? AND seq = ?", cid, ack.GetSeq(),
	).Scan(&version, &editedAt, &stored); err != nil {
		t.Fatalf("查询编辑后的消息: %v", err)
	}
	if version != 2 || editedAt != second.GetEditedAt() || string(stored) != string(edits[1].GetContent()) {
		t.Fatalf("编辑落库 = version:%d edited_at:%d content:%x", version, editedAt, stored)
	}
}
