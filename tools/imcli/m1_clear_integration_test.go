//go:build integration

package main

import (
	"context"
	"testing"
	"time"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
)

func TestM1ClearHistorySyncAndQuery(t *testing.T) {
	env := newM1Env(t)
	alice, bob := env.uidBase+"a", env.uidBase+"b"
	cid := env.seedSingle(t, alice, bob)
	aliceClient := env.dial(t, alice, "alice-phone", commonv1.Platform_PLATFORM_IOS)
	bobPhone := env.dial(t, bob, "bob-phone", commonv1.Platform_PLATFORM_IOS)
	bobPC := env.dial(t, bob, "bob-pc", commonv1.Platform_PLATFORM_WINDOWS)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	for i, clientMsgID := range []string{"clear-1", "clear-2", "clear-3"} {
		if _, err := aliceClient.SendText(ctx, cid, clientMsgID, clientMsgID); err != nil {
			t.Fatalf("发送第 %d 条消息: %v", i+1, err)
		}
	}
	hideResp := &messagev1.DeleteMsgResp{}
	if err := bobPhone.Request(ctx, framev1.Cmd_CMD_DELETE_MSG, &messagev1.DeleteMsgReq{
		Cid: cid, Seq: []uint64{2}, Scope: messagev1.DeleteScope_DELETE_SCOPE_SELF,
	}, hideResp); err != nil {
		t.Fatalf("清空前隐藏一条消息: %v", err)
	}
	if err := bobPC.Close(); err != nil {
		t.Fatalf("Bob PC 离线: %v", err)
	}
	clearResp := &messagev1.ClearHistoryResp{}
	if err := bobPhone.Request(ctx, framev1.Cmd_CMD_CLEAR_HISTORY, &messagev1.ClearHistoryReq{Cid: cid}, clearResp); err != nil {
		t.Fatalf("清空历史: %v", err)
	}
	if clearResp.GetClearSeq() != 3 {
		t.Fatalf("清空 ACK = %+v", clearResp)
	}
	conv := env.conversation(t, bobPhone, cid)
	if conv.GetUnreadCount() != 0 || conv.GetClearSeq() != 3 || conv.GetStartSeq() != 4 || conv.GetReadMsgIndex() != 3 {
		t.Fatalf("清空后的会话摘要 = %+v", conv)
	}

	bobPC = env.dial(t, bob, "bob-pc", commonv1.Platform_PLATFORM_WINDOWS)
	userResp, err := bobPC.SyncUserEvents(ctx, 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	var cleared *eventv1.ConversationCleared
	for _, ev := range userResp.GetEvents() {
		if ev.GetType() == eventv1.EventType_EVENT_CONVERSATION_CLEARED {
			cleared = ev.GetConversationCleared()
		}
	}
	if cleared == nil || cleared.GetCid() != cid || cleared.GetClearSeq() != 3 {
		t.Fatalf("PC 恢复清空事件 = %+v", cleared)
	}

	getMessages := func(anchor uint64, direction syncv1.PageDirection) *syncv1.GetMessagesResp {
		t.Helper()
		resp := &syncv1.GetMessagesResp{}
		if err := bobPhone.Request(ctx, framev1.Cmd_CMD_GET_MESSAGES, &syncv1.GetMessagesReq{
			Cid: cid, AnchorSeq: anchor, Direction: direction, Limit: 20,
		}, resp); err != nil {
			t.Fatalf("304 查询历史: %v", err)
		}
		return resp
	}
	if resp := getMessages(0, syncv1.PageDirection_PAGE_BEFORE); len(resp.GetMessages()) != 0 || resp.GetStartSeq() != 4 {
		t.Fatalf("清空后的 304 = %+v", resp)
	}
	emptySync, err := bobPhone.SyncChannelEvents(ctx, cid, 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	if emptySync.GetStartSeq() != 4 || len(emptySync.GetEvents()) != 0 || !emptySync.GetTruncated() {
		t.Fatalf("清空后的 301 = %+v", emptySync)
	}

	fourth, err := aliceClient.SendText(ctx, cid, "fourth", "clear-4")
	if err != nil {
		t.Fatal(err)
	}
	fifth, err := aliceClient.SendText(ctx, cid, "fifth", "clear-5")
	if err != nil {
		t.Fatal(err)
	}
	if err := bobPhone.Request(ctx, framev1.Cmd_CMD_DELETE_MSG, &messagev1.DeleteMsgReq{
		Cid: cid, Seq: []uint64{fourth.GetSeq()}, Scope: messagev1.DeleteScope_DELETE_SCOPE_SELF,
	}, hideResp); err != nil {
		t.Fatalf("隐藏清空后的新消息: %v", err)
	}
	visible := getMessages(0, syncv1.PageDirection_PAGE_BEFORE)
	if len(visible.GetMessages()) != 1 || visible.GetMessages()[0].GetSeq() != fifth.GetSeq() || visible.GetStartSeq() != 4 {
		t.Fatalf("清空后最新 304 = %+v", visible)
	}
	after := getMessages(3, syncv1.PageDirection_PAGE_AFTER)
	if len(after.GetMessages()) != 1 || after.GetMessages()[0].GetSeq() != fifth.GetSeq() {
		t.Fatalf("清空后 AFTER 304 = %+v", after)
	}
	channelResp, err := bobPhone.SyncChannelEvents(ctx, cid, 3, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(channelResp.GetEvents()) != 2 || channelResp.GetEvents()[0].GetChannelSeq() != fourth.GetSeq() ||
		channelResp.GetEvents()[1].GetChannelSeq() != fifth.GetSeq() || channelResp.GetTruncated() {
		t.Fatalf("新消息的 301 连续事件流 = %+v", channelResp.GetEvents())
	}

	var clearSeq, readSeq, readMsgIndex uint64
	if err := env.db.QueryRowContext(ctx,
		"SELECT clear_seq, read_seq, read_msg_index FROM user_conversations WHERE uid = ? AND cid = ?", bob, cid,
	).Scan(&clearSeq, &readSeq, &readMsgIndex); err != nil {
		t.Fatal(err)
	}
	if clearSeq != 3 || readSeq != 3 || readMsgIndex != 3 {
		t.Fatalf("清空与已读落库 = clear:%d read:%d msg_index:%d", clearSeq, readSeq, readMsgIndex)
	}
}
