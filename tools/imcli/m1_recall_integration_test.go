//go:build integration

package main

import (
	"context"
	"errors"
	"testing"
	"time"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/tools/imcli/internal/client"
)

func TestM1RecallMessageOnlineAndOffline(t *testing.T) {
	env := newM1Env(t)
	alice, bob := env.uidBase+"a", env.uidBase+"b"
	cid := env.seedSingle(t, alice, bob)
	aliceClient := env.dial(t, alice, "alice-phone", commonv1.Platform_PLATFORM_IOS)
	bobClient := env.dial(t, bob, "bob-phone", commonv1.Platform_PLATFORM_IOS)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	sendAndRecall := func(clientMsgID string, waitOnline bool) (*messagev1.SendMsgResp, *messagev1.RecallMsgResp) {
		t.Helper()
		ack, err := aliceClient.SendText(ctx, cid, "to recall", clientMsgID)
		if err != nil {
			t.Fatalf("发送消息: %v", err)
		}
		if waitOnline {
			m1WaitEvent(t, bobClient, func(ev *eventv1.Event) bool {
				return ev.GetType() == eventv1.EventType_EVENT_MESSAGE_NEW && ev.GetChannelSeq() == ack.GetSeq()
			})
		}
		resp := &messagev1.RecallMsgResp{}
		if err := aliceClient.Request(ctx, framev1.Cmd_CMD_RECALL_MSG, &messagev1.RecallMsgReq{
			Cid: cid, Seq: ack.GetSeq(),
		}, resp); err != nil {
			t.Fatalf("撤回消息: %v", err)
		}
		if resp.GetSeq() <= ack.GetSeq() {
			t.Fatalf("撤回 ACK seq = %d, 原消息 seq = %d", resp.GetSeq(), ack.GetSeq())
		}
		return ack, resp
	}

	first, firstRecall := sendAndRecall("recall-online", true)
	online := m1WaitEvent(t, bobClient, func(ev *eventv1.Event) bool {
		return ev.GetType() == eventv1.EventType_EVENT_MESSAGE_RECALLED
	})
	if online.GetChannelSeq() != firstRecall.GetSeq() || online.GetMessageRecalled().GetSeq() != first.GetSeq() {
		t.Fatalf("在线撤回事件 = %+v", online)
	}
	forbidden := &messagev1.RecallMsgResp{}
	err := bobClient.Request(ctx, framev1.Cmd_CMD_RECALL_MSG, &messagev1.RecallMsgReq{Cid: cid, Seq: first.GetSeq()}, forbidden)
	var rpcErr *client.RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != commonv1.Code_CODE_MSG_GONE {
		t.Fatalf("重复撤回错误 = %v, want CODE_MSG_GONE", err)
	}
	if err := bobClient.Close(); err != nil {
		t.Fatalf("Bob 离线: %v", err)
	}
	second, secondRecall := sendAndRecall("recall-offline", false)

	bobClient = env.dial(t, bob, "bob-phone", commonv1.Platform_PLATFORM_IOS)
	resp, err := bobClient.SyncChannelEvents(ctx, cid, 0, 50)
	if err != nil {
		t.Fatalf("离线恢复撤回事件: %v", err)
	}
	recalls := make(map[uint64]uint64)
	for _, ev := range resp.GetEvents() {
		if ev.GetType() == eventv1.EventType_EVENT_MESSAGE_RECALLED {
			recalls[ev.GetMessageRecalled().GetSeq()] = ev.GetChannelSeq()
		}
	}
	if len(recalls) != 2 || recalls[first.GetSeq()] != firstRecall.GetSeq() || recalls[second.GetSeq()] != secondRecall.GetSeq() {
		t.Fatalf("恢复撤回事件 = %v", recalls)
	}
	for _, seq := range []uint64{first.GetSeq(), second.GetSeq()} {
		var status int8
		var content []byte
		if err := env.db.QueryRowContext(ctx,
			"SELECT status, content FROM messages WHERE cid = ? AND seq = ?", cid, seq,
		).Scan(&status, &content); err != nil {
			t.Fatalf("查询撤回消息: %v", err)
		}
		if status != int8(messagev1.MsgStatus_MSG_STATUS_RECALLED) || content != nil {
			t.Fatalf("消息 seq=%d 撤回状态 = status:%d content:%x", seq, status, content)
		}
	}
}
