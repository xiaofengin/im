//go:build integration

package main

import (
	"context"
	"errors"
	"testing"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/tools/imcli/internal/client"
)

func expectRPCCode(t *testing.T, err error, want commonv1.Code) {
	t.Helper()
	var rerr *client.RPCError
	if !errors.As(err, &rerr) || rerr.Code != want {
		t.Fatalf("RPC 错误码 = %v (%v), want %d", func() any {
			if rerr != nil {
				return rerr.Code
			}
			return nil
		}(), err, want)
	}
}

func TestM1DisabledAndMutedEnforcement(t *testing.T) {
	env := newM1Env(t)
	owner, member, third := env.uidBase+"mo", env.uidBase+"mm", env.uidBase+"mt"
	q := sqlcgen.New(env.db)
	ctx := context.Background()
	if err := q.UpsertUser(ctx, sqlcgen.UpsertUserParams{Uid: owner, Nickname: "owner", Status: 1, CreatedAt: 1, UpdatedAt: 1}); err != nil {
		t.Fatalf("建档用户失败: %v", err)
	}

	ownerC := env.dial(t, owner, "m-dev", commonv1.Platform_PLATFORM_IOS)
	memberC := env.dial(t, member, "m-dev", commonv1.Platform_PLATFORM_IOS)
	thirdC := env.dial(t, third, "m-dev", commonv1.Platform_PLATFORM_IOS)

	conv := &channelv1.Conversation{}
	if err := ownerC.Request(ctx, framev1.Cmd_CMD_CREATE_GROUP, &channelv1.CreateGroupReq{
		Name: "禁言测试", MemberUids: []string{member, third},
	}, conv); err != nil {
		t.Fatalf("建群失败: %v", err)
	}
	gid := conv.GetCid()

	// 1) 个人禁言 -> 30005；解除后恢复
	if err := ownerC.Request(ctx, framev1.Cmd_CMD_MUTE_MEMBER, &channelv1.MuteMemberReq{
		Cid: gid, Uid: member, DurationSec: 120,
	}, nil); err != nil {
		t.Fatalf("禁言失败: %v", err)
	}
	_, err := memberC.SendText(ctx, gid, "muted text", "m-muted-1")
	expectRPCCode(t, err, commonv1.Code_CODE_YOU_ARE_MUTED)

	if err := ownerC.Request(ctx, framev1.Cmd_CMD_MUTE_MEMBER, &channelv1.MuteMemberReq{
		Cid: gid, Uid: member, DurationSec: 0,
	}, nil); err != nil {
		t.Fatalf("解除禁言失败: %v", err)
	}
	if _, err := memberC.SendText(ctx, gid, "unmuted now", "m-unmuted-1"); err != nil {
		t.Fatalf("解除禁言后发送失败: %v", err)
	}

	// 2) 全员禁言 -> 普通成员 30006；群主豁免；个人仍禁言优先返回 30005
	if err := ownerC.Request(ctx, framev1.Cmd_CMD_MUTE_ALL, &channelv1.MuteAllReq{Cid: gid, MuteAll: true}, nil); err != nil {
		t.Fatalf("全员禁言失败: %v", err)
	}
	_, err = thirdC.SendText(ctx, gid, "muted all", "m-all-1")
	expectRPCCode(t, err, commonv1.Code_CODE_GROUP_MUTED)
	if _, err := ownerC.SendText(ctx, gid, "owner can speak", "m-all-owner"); err != nil {
		t.Fatalf("全员禁言群主发言失败: %v", err)
	}
	if err := ownerC.Request(ctx, framev1.Cmd_CMD_MUTE_MEMBER, &channelv1.MuteMemberReq{
		Cid: gid, Uid: member, DurationSec: 60,
	}, nil); err != nil {
		t.Fatal(err)
	}
	_, err = memberC.SendText(ctx, gid, "both muted", "m-both-1")
	expectRPCCode(t, err, commonv1.Code_CODE_YOU_ARE_MUTED)

	// 3) users.status=2 账号禁用：在线连接发消息直接 11003；恢复 status=1 后可发
	if err := q.SetUserStatus(ctx, sqlcgen.SetUserStatusParams{Uid: owner, Status: 2, UpdatedAt: 1}); err != nil {
		t.Fatalf("设置禁用失败: %v", err)
	}
	_, err = ownerC.SendText(ctx, gid, "disabled user", "m-disabled-1")
	expectRPCCode(t, err, commonv1.Code_CODE_ACCOUNT_DISABLED)

	if err := q.SetUserStatus(ctx, sqlcgen.SetUserStatusParams{Uid: owner, Status: 1, UpdatedAt: 2}); err != nil {
		t.Fatalf("恢复用户状态失败: %v", err)
	}
	if _, err := ownerC.SendText(ctx, gid, "enabled again", "m-enabled-1"); err != nil {
		t.Fatalf("恢复启用后发送失败: %v", err)
	}
}
