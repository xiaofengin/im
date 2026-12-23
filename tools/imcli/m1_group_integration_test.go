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

func TestM1GroupLifecycle(t *testing.T) {
	env := newM1Env(t)
	owner, alice, bob := env.uidBase+"o", env.uidBase+"a", env.uidBase+"b"
	ownerClient := env.dial(t, owner, "owner-pc", commonv1.Platform_PLATFORM_WINDOWS)
	aliceClient := env.dial(t, alice, "alice-phone", commonv1.Platform_PLATFORM_IOS)
	bobClient := env.dial(t, bob, "bob-phone", commonv1.Platform_PLATFORM_IOS)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	create := func(reqID, name string) *channelv1.Conversation {
		t.Helper()
		resp := &channelv1.Conversation{}
		if err := ownerClient.Request(ctx, framev1.Cmd_CMD_CREATE_GROUP, &channelv1.CreateGroupReq{
			Name: name, Avatar: "https://example.com/avatar.png", Notice: "initial notice",
			MemberUids: []string{alice, bob, alice}, CreateReqId: reqID,
		}, resp); err != nil {
			t.Fatalf("创建群: %v", err)
		}
		return resp
	}
	created := create("group-idempotency", "initial group")
	if created.GetCid() == "" || created.GetMemberCount() != 3 || created.GetMaxSeq() != 2 ||
		created.GetOwnerUid() != owner || created.GetMyRole() != 3 {
		t.Fatalf("建群响应 = %+v", created)
	}
	cid := created.GetCid()
	for _, typ := range []eventv1.EventType{eventv1.EventType_EVENT_CHANNEL_CREATED, eventv1.EventType_EVENT_MEMBER_ADDED} {
		m1WaitEvent(t, bobClient, func(ev *eventv1.Event) bool { return ev.GetType() == typ })
	}
	duplicate := create("group-idempotency", "changed but must not recreate")
	if duplicate.GetCid() != cid {
		t.Fatalf("幂等建群 cid = %q, want %q", duplicate.GetCid(), cid)
	}
	assertEventCount := func(want int) {
		t.Helper()
		var got int
		if err := env.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM channel_events WHERE cid = ?", cid).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("频道事件数 = %d, want %d", got, want)
		}
	}
	assertEventCount(2)
	withoutReqID := create("", "second independent group")
	if withoutReqID.GetCid() == cid {
		t.Fatal("无 create_req_id 的建群不应复用旧群")
	}

	memberUpdate := func() error {
		return bobClient.Request(ctx, framev1.Cmd_CMD_UPDATE_GROUP, &channelv1.UpdateGroupReq{
			Cid: cid, Name: "unauthorized",
		}, nil)
	}
	var rpcErr *client.RPCError
	if err := memberUpdate(); !errors.As(err, &rpcErr) || rpcErr.Code != commonv1.Code_CODE_NO_ADMIN_ROLE {
		t.Fatalf("普通成员更新错误 = %v, want CODE_NO_ADMIN_ROLE", err)
	}

	newExtra := []byte("group-extra")
	if err := ownerClient.Request(ctx, framev1.Cmd_CMD_UPDATE_GROUP, &channelv1.UpdateGroupReq{
		Cid: cid, Name: "updated group", Avatar: "https://example.com/new.png",
		Notice: "updated notice", InviteMode: 2, Extra: newExtra,
	}, nil); err != nil {
		t.Fatalf("更新群资料: %v", err)
	}
	updated := m1WaitEvent(t, bobClient, func(ev *eventv1.Event) bool {
		return ev.GetType() == eventv1.EventType_EVENT_CHANNEL_UPDATED
	})
	if updated.GetChannelUpdated().GetName() != "updated group" || updated.GetChannelUpdated().GetInviteMode() != 2 {
		t.Fatalf("更新事件 = %+v", updated.GetChannelUpdated())
	}
	assertEventCount(3)
	if err := ownerClient.Request(ctx, framev1.Cmd_CMD_UPDATE_GROUP, &channelv1.UpdateGroupReq{
		Cid: cid, Name: "updated group", Avatar: "https://example.com/new.png",
		Notice: "updated notice", InviteMode: 2, Extra: newExtra,
	}, nil); err != nil {
		t.Fatalf("重复更新: %v", err)
	}
	assertEventCount(3)

	if err := ownerClient.Request(ctx, framev1.Cmd_CMD_TRANSFER_GROUP, &channelv1.TransferGroupReq{
		Cid: cid, NewOwnerUid: alice,
	}, nil); err != nil {
		t.Fatalf("转让群主: %v", err)
	}
	m1WaitEvent(t, bobClient, func(ev *eventv1.Event) bool {
		return ev.GetType() == eventv1.EventType_EVENT_CHANNEL_OWNER_TRANSFERRED
	})
	var oldRole, newRole int
	if err := env.db.QueryRowContext(ctx,
		"SELECT role FROM channel_members WHERE cid = ? AND uid = ?", cid, owner).Scan(&oldRole); err != nil {
		t.Fatal(err)
	}
	if err := env.db.QueryRowContext(ctx,
		"SELECT role FROM channel_members WHERE cid = ? AND uid = ?", cid, alice).Scan(&newRole); err != nil {
		t.Fatal(err)
	}
	if oldRole != 1 || newRole != 3 {
		t.Fatalf("转让后的角色 old=%d new=%d", oldRole, newRole)
	}
	assertEventCount(4)
	if err := ownerClient.Request(ctx, framev1.Cmd_CMD_DISMISS_GROUP, &channelv1.DismissGroupReq{Cid: cid}, nil); !errors.As(err, &rpcErr) || rpcErr.Code != commonv1.Code_CODE_NO_ADMIN_ROLE {
		t.Fatalf("原群主解散错误 = %v, want CODE_NO_ADMIN_ROLE", err)
	}
	if err := aliceClient.Request(ctx, framev1.Cmd_CMD_DISMISS_GROUP, &channelv1.DismissGroupReq{Cid: cid}, nil); err != nil {
		t.Fatalf("新群主解散: %v", err)
	}
	m1WaitEvent(t, bobClient, func(ev *eventv1.Event) bool {
		return ev.GetType() == eventv1.EventType_EVENT_CHANNEL_DISMISSED
	})
	assertEventCount(5)
	var status int
	if err := env.db.QueryRowContext(ctx, "SELECT status FROM channels WHERE cid = ?", cid).Scan(&status); err != nil {
		t.Fatal(err)
	}
	if status != 2 {
		t.Fatalf("群状态 = %d, want 2", status)
	}
	if _, err := aliceClient.SendText(ctx, cid, "after dismiss", "dismissed-send"); !errors.As(err, &rpcErr) || rpcErr.Code != commonv1.Code_CODE_GROUP_DISMISSED {
		t.Fatalf("解散后发消息错误 = %v, want CODE_GROUP_DISMISSED", err)
	}
	if err := aliceClient.Request(ctx, framev1.Cmd_CMD_DISMISS_GROUP, &channelv1.DismissGroupReq{Cid: cid}, nil); !errors.As(err, &rpcErr) || rpcErr.Code != commonv1.Code_CODE_GROUP_DISMISSED {
		t.Fatalf("重复解散错误 = %v, want CODE_GROUP_DISMISSED", err)
	}
}
