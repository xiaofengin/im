//go:build integration

package main

import (
	"context"
	"errors"
	"testing"
	"time"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/tools/imcli/internal/client"
)

func TestM1GroupInfoAndMemberVersion(t *testing.T) {
	env := newM1Env(t)
	owner, alice, bob := env.uidBase+"o", env.uidBase+"a", env.uidBase+"b"
	carol := env.uidBase + "c"
	ownerClient := env.dial(t, owner, "owner-pc", commonv1.Platform_PLATFORM_WINDOWS)
	_ = env.dial(t, alice, "alice-phone", commonv1.Platform_PLATFORM_IOS)
	_ = env.dial(t, bob, "bob-phone", commonv1.Platform_PLATFORM_IOS)
	carolClient := env.dial(t, carol, "carol-phone", commonv1.Platform_PLATFORM_IOS)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	created := &channelv1.Conversation{}
	if err := ownerClient.Request(ctx, framev1.Cmd_CMD_CREATE_GROUP, &channelv1.CreateGroupReq{
		Name: "member versions", MemberUids: []string{alice, bob, carol}, CreateReqId: "versions-1",
	}, created); err != nil {
		t.Fatal(err)
	}
	cid := created.GetCid()
	info := &channelv1.GroupInfo{}
	if err := ownerClient.Request(ctx, framev1.Cmd_CMD_GET_GROUP, &channelv1.GetGroupReq{Cid: cid}, info); err != nil {
		t.Fatal(err)
	}
	if info.GetMemberCount() != 4 || info.GetMemberVersion() != 2 || info.GetOwnerUid() != owner {
		t.Fatalf("群资料 = %+v", info)
	}
	first := &channelv1.GetMembersResp{}
	if err := ownerClient.Request(ctx, framev1.Cmd_CMD_GET_MEMBERS, &channelv1.GetMembersReq{
		Cid: cid, Limit: 2,
	}, first); err != nil {
		t.Fatal(err)
	}
	if len(first.GetMembers()) != 2 || first.GetNextCursor() != "2" || first.GetMemberVersion() != 2 {
		t.Fatalf("第一页成员 = %+v", first)
	}
	second := &channelv1.GetMembersResp{}
	if err := ownerClient.Request(ctx, framev1.Cmd_CMD_GET_MEMBERS, &channelv1.GetMembersReq{
		Cid: cid, Cursor: first.GetNextCursor(), Limit: 2,
	}, second); err != nil {
		t.Fatal(err)
	}
	if len(second.GetMembers()) != 2 || second.GetNextCursor() != "" || second.GetMemberVersion() != 2 {
		t.Fatalf("第二页成员 = %+v", second)
	}

	if err := ownerClient.Request(ctx, framev1.Cmd_CMD_SET_MEMBER_ROLE, &channelv1.SetMemberRoleReq{
		Cid: cid, Uid: bob, Role: 2,
	}, nil); err != nil {
		t.Fatal(err)
	}
	if err := ownerClient.Request(ctx, framev1.Cmd_CMD_MUTE_MEMBER, &channelv1.MuteMemberReq{
		Cid: cid, Uid: bob, DurationSec: 60,
	}, nil); err != nil {
		t.Fatal(err)
	}
	if err := ownerClient.Request(ctx, framev1.Cmd_CMD_REMOVE_MEMBERS, &channelv1.RemoveMembersReq{
		Cid: cid, Uids: []string{alice},
	}, nil); err != nil {
		t.Fatal(err)
	}
	updated := &channelv1.GetMembersResp{}
	if err := ownerClient.Request(ctx, framev1.Cmd_CMD_GET_MEMBERS, &channelv1.GetMembersReq{
		Cid: cid, Limit: 200,
	}, updated); err != nil {
		t.Fatal(err)
	}
	if updated.GetMemberVersion() != 5 || len(updated.GetMembers()) != 3 {
		t.Fatalf("变更后的成员版本 = %+v", updated)
	}
	for _, member := range updated.GetMembers() {
		if member.GetUid() == bob && (member.GetRole() != 2 || member.GetMutedUntil() == 0) {
			t.Fatalf("成员角色/禁言未同步: %+v", member)
		}
	}
	var rpcErr *client.RPCError
	if err := carolClient.Request(ctx, framev1.Cmd_CMD_GET_MEMBERS, &channelv1.GetMembersReq{
		Cid: "g:not-exist",
	}, &channelv1.GetMembersResp{}); !errors.As(err, &rpcErr) || rpcErr.Code != commonv1.Code_CODE_CONV_NOT_FOUND {
		t.Fatalf("不存在群错误 = %v", err)
	}
	if err := ownerClient.Request(ctx, framev1.Cmd_CMD_GET_MEMBERS, &channelv1.GetMembersReq{
		Cid: cid, Cursor: "bad",
	}, &channelv1.GetMembersResp{}); !errors.As(err, &rpcErr) || rpcErr.Code != commonv1.Code_CODE_INVALID_PARAM {
		t.Fatalf("非法游标错误 = %v", err)
	}
}
