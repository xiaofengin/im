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
	"github.com/xiaofeng/im/server/tools/imcli/internal/client"
)

func TestM1HideMessagesMultiDeviceAndIsolation(t *testing.T) {
	env := newM1Env(t)
	alice, bob := env.uidBase+"a", env.uidBase+"b"
	cid := env.seedSingle(t, alice, bob)
	alicePhone := env.dial(t, alice, "alice-phone", commonv1.Platform_PLATFORM_IOS)
	alicePC := env.dial(t, alice, "alice-pc", commonv1.Platform_PLATFORM_WINDOWS)
	bobClient := env.dial(t, bob, "bob-phone", commonv1.Platform_PLATFORM_IOS)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	first, err := alicePhone.SendText(ctx, cid, "first", "hide-first")
	if err != nil {
		t.Fatal(err)
	}
	second, err := alicePhone.SendText(ctx, cid, "second", "hide-second")
	if err != nil {
		t.Fatal(err)
	}
	if err := alicePC.Close(); err != nil {
		t.Fatalf("Alice PC 离线: %v", err)
	}
	hide := func(c *client.Client, seqs ...uint64) *messagev1.DeleteMsgResp {
		t.Helper()
		resp := &messagev1.DeleteMsgResp{}
		if err := c.Request(ctx, framev1.Cmd_CMD_DELETE_MSG, &messagev1.DeleteMsgReq{
			Cid: cid, Seq: seqs, Scope: messagev1.DeleteScope_DELETE_SCOPE_SELF,
		}, resp); err != nil {
			t.Fatalf("仅自己删除: %v", err)
		}
		return resp
	}
	resp := hide(alicePhone, second.GetSeq(), first.GetSeq())
	if len(resp.GetSeq()) != 2 || resp.GetSeq()[0] != first.GetSeq() || resp.GetSeq()[1] != second.GetSeq() {
		t.Fatalf("隐藏 ACK = %+v", resp)
	}

	alicePC = env.dial(t, alice, "alice-pc", commonv1.Platform_PLATFORM_WINDOWS)
	userResp, err := alicePC.SyncUserEvents(ctx, 0, 50)
	if err != nil {
		t.Fatalf("恢复本人隐藏事件: %v", err)
	}
	var hidden *eventv1.MessageHidden
	for _, ev := range userResp.GetEvents() {
		if ev.GetType() == eventv1.EventType_EVENT_MESSAGE_HIDDEN {
			hidden = ev.GetMessageHidden()
		}
	}
	if hidden == nil || hidden.GetCid() != cid || len(hidden.GetSeq()) != 2 {
		t.Fatalf("离线恢复隐藏事件 = %+v", hidden)
	}

	third, err := alicePhone.SendText(ctx, cid, "third", "hide-third")
	if err != nil {
		t.Fatal(err)
	}
	hide(alicePhone, third.GetSeq(), first.GetSeq())
	pcEvent := m1WaitEvent(t, alicePC, func(ev *eventv1.Event) bool {
		return ev.GetType() == eventv1.EventType_EVENT_MESSAGE_HIDDEN && ev.GetUserSeq() == 2
	})
	if got := pcEvent.GetMessageHidden().GetSeq(); len(got) != 1 || got[0] != third.GetSeq() {
		t.Fatalf("部分重复批次在线事件 = %+v", pcEvent.GetMessageHidden())
	}

	bobResp, err := bobClient.SyncUserEvents(ctx, 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	for _, ev := range bobResp.GetEvents() {
		if ev.GetType() == eventv1.EventType_EVENT_MESSAGE_HIDDEN {
			t.Fatalf("对方收到隐藏事件: %+v", ev)
		}
	}
	channelResp, err := bobClient.SyncChannelEvents(ctx, cid, 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	var messageCount int
	for _, ev := range channelResp.GetEvents() {
		if ev.GetType() == eventv1.EventType_EVENT_MESSAGE_NEW {
			messageCount++
		}
		if ev.GetType() == eventv1.EventType_EVENT_MESSAGE_HIDDEN {
			t.Fatalf("301 不应包含用户隐藏事件: %+v", ev)
		}
	}
	if messageCount != 3 {
		t.Fatalf("301 原始消息事件数 = %d, want 3", messageCount)
	}
	var aliceHidden, bobHidden int
	if err := env.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM user_hidden_messages WHERE uid = ? AND cid = ?", alice, cid,
	).Scan(&aliceHidden); err != nil {
		t.Fatal(err)
	}
	if err := env.db.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM user_hidden_messages WHERE uid = ? AND cid = ?", bob, cid,
	).Scan(&bobHidden); err != nil {
		t.Fatal(err)
	}
	if aliceHidden != 3 || bobHidden != 0 {
		t.Fatalf("隐藏记录 alice=%d bob=%d", aliceHidden, bobHidden)
	}
	rows, err := env.db.QueryContext(ctx, "SELECT status, content FROM messages WHERE cid = ?", cid)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var status int
		var content []byte
		if err := rows.Scan(&status, &content); err != nil {
			t.Fatal(err)
		}
		if status != 1 || len(content) == 0 {
			t.Fatalf("隐藏修改了全局消息: status=%d content=%x", status, content)
		}
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
}
