//go:build integration

package main

import (
	"context"
	"errors"
	"testing"
	"time"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/tools/imcli/internal/client"
)

func TestM1GroupMembership(t *testing.T) {
	env := newM1Env(t)
	owner, alice, bob := env.uidBase+"o", env.uidBase+"a", env.uidBase+"b"
	carol, dave := env.uidBase+"c", env.uidBase+"e"
	for _, uid := range []string{carol, dave} {
		if _, err := env.db.Exec(`INSERT INTO users (uid, created_at, updated_at) VALUES (?, ?, ?)`, uid, time.Now().UnixMilli(), time.Now().UnixMilli()); err != nil {
			t.Fatal(err)
		}
	}
	ownerClient := env.dial(t, owner, "owner-pc", commonv1.Platform_PLATFORM_WINDOWS)
	aliceClient := env.dial(t, alice, "alice-phone", commonv1.Platform_PLATFORM_IOS)
	bobClient := env.dial(t, bob, "bob-phone", commonv1.Platform_PLATFORM_IOS)
	carolClient := env.dial(t, carol, "carol-phone", commonv1.Platform_PLATFORM_IOS)
	daveClient := env.dial(t, dave, "dave-pc", commonv1.Platform_PLATFORM_WINDOWS)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	createResp := &channelv1.Conversation{}
	if err := ownerClient.Request(ctx, framev1.Cmd_CMD_CREATE_GROUP, &channelv1.CreateGroupReq{
		Name: "membership", MemberUids: []string{alice, bob}, CreateReqId: "membership-1",
	}, createResp); err != nil {
		t.Fatal(err)
	}
	cid := createResp.GetCid()
	history, err := ownerClient.SendText(ctx, cid, "before join", "before-join")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.ExecContext(ctx, "UPDATE channels SET max_members = 3 WHERE cid = ?", cid); err != nil {
		t.Fatal(err)
	}
	addResp := &channelv1.AddMembersResp{}
	var rpcErr *client.RPCError
	if err := ownerClient.Request(ctx, framev1.Cmd_CMD_ADD_MEMBERS, &channelv1.AddMembersReq{
		Cid: cid, Uids: []string{carol},
	}, addResp); !errors.As(err, &rpcErr) || rpcErr.Code != commonv1.Code_CODE_GROUP_FULL {
		t.Fatalf("群满错误 = %v", err)
	}
	if _, err := env.db.ExecContext(ctx, "UPDATE channels SET max_members = 10 WHERE cid = ?", cid); err != nil {
		t.Fatal(err)
	}
	if err := ownerClient.Request(ctx, framev1.Cmd_CMD_ADD_MEMBERS, &channelv1.AddMembersReq{
		Cid: cid, Uids: []string{alice, carol, "ghost"},
	}, addResp); err != nil {
		t.Fatalf("邀请成员: %v", err)
	}
	if len(addResp.GetAddedUids()) != 1 || addResp.GetAddedUids()[0] != carol ||
		len(addResp.GetFailedUids()) != 2 {
		t.Fatalf("邀请结果 = %+v", addResp)
	}
	var joinedSeq, readSeq, readMsgIndex uint64
	if err := env.db.QueryRowContext(ctx,
		"SELECT joined_seq, read_seq, read_msg_index FROM user_conversations WHERE uid = ? AND cid = ?", carol, cid,
	).Scan(&joinedSeq, &readSeq, &readMsgIndex); err != nil {
		t.Fatal(err)
	}
	if joinedSeq != history.GetSeq()+1 || readSeq != joinedSeq || readMsgIndex != 1 {
		t.Fatalf("新成员已读初始化 = joined:%d read:%d msg_index:%d", joinedSeq, readSeq, readMsgIndex)
	}
	conv := env.conversation(t, carolClient, cid)
	if conv.GetStartSeq() != joinedSeq || conv.GetUnreadCount() != 0 {
		t.Fatalf("新成员摘要 = %+v", conv)
	}
	events, err := carolClient.SyncChannelEvents(ctx, cid, 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(events.GetEvents()) != 1 || events.GetEvents()[0].GetType() != eventv1.EventType_EVENT_MEMBER_ADDED {
		t.Fatalf("新成员不应看到入群前历史: %+v", events.GetEvents())
	}

	if err := ownerClient.Request(ctx, framev1.Cmd_CMD_UPDATE_GROUP, &channelv1.UpdateGroupReq{
		Cid: cid, InviteMode: 2,
	}, nil); err != nil {
		t.Fatal(err)
	}
	if err := bobClient.Request(ctx, framev1.Cmd_CMD_ADD_MEMBERS, &channelv1.AddMembersReq{
		Cid: cid, Uids: []string{dave},
	}, &channelv1.AddMembersResp{}); !errors.As(err, &rpcErr) || rpcErr.Code != commonv1.Code_CODE_NO_ADMIN_ROLE {
		t.Fatalf("普通成员邀请错误 = %v", err)
	}
	if err := ownerClient.Request(ctx, framev1.Cmd_CMD_ADD_MEMBERS, &channelv1.AddMembersReq{
		Cid: cid, Uids: []string{dave},
	}, addResp); err != nil {
		t.Fatal(err)
	}
	if err := ownerClient.Request(ctx, framev1.Cmd_CMD_REMOVE_MEMBERS, &channelv1.RemoveMembersReq{
		Cid: cid, Uids: []string{bob, alice},
	}, nil); err != nil {
		t.Fatalf("批量移除: %v", err)
	}
	var count int
	if err := env.db.QueryRowContext(ctx, "SELECT member_count FROM channels WHERE cid = ?", cid).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatalf("移除后的成员数 = %d, want 3", count)
	}
	for _, tc := range []struct {
		c   *client.Client
		uid string
	}{{aliceClient, alice}, {bobClient, bob}} {
		resp, err := tc.c.SyncUserEvents(ctx, 0, 50)
		if err != nil {
			t.Fatal(err)
		}
		if len(resp.GetEvents()) != 1 || resp.GetEvents()[0].GetType() != eventv1.EventType_EVENT_CONVERSATION_LEFT ||
			resp.GetEvents()[0].GetConversationLeft().GetReason() != 1 {
			t.Fatalf("被移除用户 %s 的事件 = %+v", tc.uid, resp.GetEvents())
		}
		channelResp, err := tc.c.SyncChannelEvents(ctx, cid, 0, 50)
		if err != nil || len(channelResp.GetEvents()) != 0 {
			t.Fatalf("退出成员不应收到频道事件: %+v, %v", channelResp.GetEvents(), err)
		}
	}

	if err := daveClient.Request(ctx, framev1.Cmd_CMD_QUIT_GROUP, &channelv1.QuitGroupReq{Cid: cid}, nil); err != nil {
		t.Fatalf("主动退群: %v", err)
	}
	quitEvents, err := daveClient.SyncUserEvents(ctx, 0, 50)
	if err != nil || len(quitEvents.GetEvents()) != 1 ||
		quitEvents.GetEvents()[0].GetConversationLeft().GetReason() != 2 {
		t.Fatalf("主动退群事件 = %+v, %v", quitEvents.GetEvents(), err)
	}
	if err := ownerClient.Request(ctx, framev1.Cmd_CMD_QUIT_GROUP, &channelv1.QuitGroupReq{Cid: cid}, nil); !errors.As(err, &rpcErr) || rpcErr.Code != commonv1.Code_CODE_OWNER_CANNOT_QUIT {
		t.Fatalf("群主退群错误 = %v, want CODE_OWNER_CANNOT_QUIT", err)
	}
	if err := env.db.QueryRowContext(ctx, "SELECT member_count FROM channels WHERE cid = ?", cid).Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 2 {
		t.Fatalf("最终成员数 = %d, want 2", count)
	}
}
