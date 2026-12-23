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

func TestM1GroupRolesAndMutes(t *testing.T) {
	env := newM1Env(t)
	owner, alice, bob := env.uidBase+"o", env.uidBase+"a", env.uidBase+"b"
	carol := env.uidBase + "c"
	ownerClient := env.dial(t, owner, "owner-pc", commonv1.Platform_PLATFORM_WINDOWS)
	aliceClient := env.dial(t, alice, "alice-phone", commonv1.Platform_PLATFORM_IOS)
	bobClient := env.dial(t, bob, "bob-phone", commonv1.Platform_PLATFORM_IOS)
	carolClient := env.dial(t, carol, "carol-phone", commonv1.Platform_PLATFORM_IOS)
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()

	created := &channelv1.Conversation{}
	if err := ownerClient.Request(ctx, framev1.Cmd_CMD_CREATE_GROUP, &channelv1.CreateGroupReq{
		Name: "roles", MemberUids: []string{alice, bob, carol}, CreateReqId: "roles-1",
	}, created); err != nil {
		t.Fatal(err)
	}
	cid := created.GetCid()
	assertEvents := func(want int) {
		t.Helper()
		var got int
		if err := env.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM channel_events WHERE cid = ?", cid).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("事件数 = %d, want %d", got, want)
		}
	}
	setRole := func(c *client.Client, uid string, role uint32) error {
		return c.Request(ctx, framev1.Cmd_CMD_SET_MEMBER_ROLE, &channelv1.SetMemberRoleReq{
			Cid: cid, Uid: uid, Role: role,
		}, nil)
	}
	mute := func(c *client.Client, uid string, seconds int64) error {
		return c.Request(ctx, framev1.Cmd_CMD_MUTE_MEMBER, &channelv1.MuteMemberReq{
			Cid: cid, Uid: uid, DurationSec: seconds,
		}, nil)
	}
	muteAll := func(c *client.Client, muted bool) error {
		return c.Request(ctx, framev1.Cmd_CMD_MUTE_ALL, &channelv1.MuteAllReq{Cid: cid, MuteAll: muted}, nil)
	}

	if err := setRole(ownerClient, alice, 2); err != nil {
		t.Fatal(err)
	}
	m1WaitEvent(t, bobClient, func(ev *eventv1.Event) bool {
		return ev.GetType() == eventv1.EventType_EVENT_MEMBER_UPDATED && ev.GetMemberUpdated().GetUid() == alice && ev.GetMemberUpdated().GetRole() == 2
	})
	assertEvents(3)
	if err := setRole(ownerClient, alice, 2); err != nil {
		t.Fatal(err)
	}
	assertEvents(3)
	var rpcErr *client.RPCError
	if err := setRole(aliceClient, bob, 2); !errors.As(err, &rpcErr) || rpcErr.Code != commonv1.Code_CODE_NO_ADMIN_ROLE {
		t.Fatalf("管理员任命管理员错误 = %v", err)
	}
	if err := mute(aliceClient, bob, 60); err != nil {
		t.Fatalf("管理员禁言普通成员: %v", err)
	}
	mutedEvent := m1WaitEvent(t, bobClient, func(ev *eventv1.Event) bool {
		return ev.GetType() == eventv1.EventType_EVENT_MEMBER_UPDATED && ev.GetMemberUpdated().GetUid() == bob && ev.GetMemberUpdated().GetMutedUntil() > 0
	})
	if mutedEvent.GetMemberUpdated().GetRole() != 1 {
		t.Fatalf("禁言事件角色错误: %+v", mutedEvent.GetMemberUpdated())
	}
	assertEvents(4)
	if err := setRole(ownerClient, bob, 2); err != nil {
		t.Fatal(err)
	}
	m1WaitEvent(t, bobClient, func(ev *eventv1.Event) bool {
		return ev.GetType() == eventv1.EventType_EVENT_MEMBER_UPDATED && ev.GetMemberUpdated().GetUid() == bob && ev.GetMemberUpdated().GetRole() == 2
	})
	assertEvents(5)
	if err := mute(aliceClient, bob, 30); !errors.As(err, &rpcErr) || rpcErr.Code != commonv1.Code_CODE_NO_ADMIN_ROLE {
		t.Fatalf("管理员禁言其他管理员错误 = %v", err)
	}
	if err := mute(ownerClient, bob, 0); err != nil {
		t.Fatalf("群主解除管理员禁言: %v", err)
	}
	m1WaitEvent(t, bobClient, func(ev *eventv1.Event) bool {
		return ev.GetType() == eventv1.EventType_EVENT_MEMBER_UPDATED && ev.GetMemberUpdated().GetUid() == bob && ev.GetMemberUpdated().GetMutedUntil() == 0
	})
	assertEvents(6)

	if err := muteAll(ownerClient, true); err != nil {
		t.Fatal(err)
	}
	m1WaitEvent(t, bobClient, func(ev *eventv1.Event) bool {
		return ev.GetType() == eventv1.EventType_EVENT_CHANNEL_UPDATED && ev.GetChannelUpdated().GetMuteAll()
	})
	assertEvents(7)
	if err := muteAll(ownerClient, true); err != nil {
		t.Fatal(err)
	}
	assertEvents(7)
	if err := muteAll(ownerClient, false); err != nil {
		t.Fatal(err)
	}
	m1WaitEvent(t, bobClient, func(ev *eventv1.Event) bool {
		return ev.GetType() == eventv1.EventType_EVENT_CHANNEL_UPDATED && !ev.GetChannelUpdated().GetMuteAll()
	})
	assertEvents(8)
	if err := setRole(ownerClient, alice, 1); err != nil {
		t.Fatal(err)
	}
	m1WaitEvent(t, bobClient, func(ev *eventv1.Event) bool {
		return ev.GetType() == eventv1.EventType_EVENT_MEMBER_UPDATED && ev.GetMemberUpdated().GetUid() == alice && ev.GetMemberUpdated().GetRole() == 1
	})
	assertEvents(9)
	if err := mute(aliceClient, carol, 30); !errors.As(err, &rpcErr) || rpcErr.Code != commonv1.Code_CODE_NO_ADMIN_ROLE {
		t.Fatalf("撤销管理员后的禁言错误 = %v", err)
	}
	if err := mute(ownerClient, owner, 30); !errors.As(err, &rpcErr) || rpcErr.Code != commonv1.Code_CODE_CANNOT_SELF {
		t.Fatalf("自己禁言错误 = %v", err)
	}
	if err := mute(carolClient, alice, 30); !errors.As(err, &rpcErr) || rpcErr.Code != commonv1.Code_CODE_NO_ADMIN_ROLE {
		t.Fatalf("普通成员禁言错误 = %v", err)
	}

	var aliceRole, bobRole, bobMuted, muteAllValue int
	if err := env.db.QueryRowContext(ctx, "SELECT role FROM channel_members WHERE cid = ? AND uid = ?", cid, alice).Scan(&aliceRole); err != nil {
		t.Fatal(err)
	}
	if err := env.db.QueryRowContext(ctx, "SELECT role, muted_until FROM channel_members WHERE cid = ? AND uid = ?", cid, bob).Scan(&bobRole, &bobMuted); err != nil {
		t.Fatal(err)
	}
	if err := env.db.QueryRowContext(ctx, "SELECT mute_all FROM channels WHERE cid = ?", cid).Scan(&muteAllValue); err != nil {
		t.Fatal(err)
	}
	if aliceRole != 1 || bobRole != 2 || bobMuted != 0 || muteAllValue != 0 {
		t.Fatalf("最终角色/禁言 = alice:%d bob:%d/%d mute_all:%d", aliceRole, bobRole, bobMuted, muteAllValue)
	}
}
