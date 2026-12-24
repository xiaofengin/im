//go:build integration

package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/logic/channel"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/tools/imcli/internal/client"
)

func TestM1P7PreSendChainPriority(t *testing.T) {
	env := newM1EnvConfig(t, func(c *config.Config) {
		c.Logic.RateLimit.SendPerSecond = 3
		c.Logic.RateLimit.SendBurst = 3
	})
	ctx := context.Background()
	q := sqlcgen.New(env.db)
	owner, member, ghost := env.uidBase+"po", env.uidBase+"pm", env.uidBase+"pg"
	for _, u := range []string{owner, member, ghost} {
		if err := q.UpsertUser(ctx, sqlcgen.UpsertUserParams{Uid: u, Status: 1, CreatedAt: 1, UpdatedAt: 1}); err != nil {
			t.Fatal(err)
		}
	}

	ownerC := env.dial(t, owner, "p7-o", commonv1.Platform_PLATFORM_IOS)
	memberC := env.dial(t, member, "p7-m", commonv1.Platform_PLATFORM_IOS)
	ghostC := env.dial(t, ghost, "p7-g", commonv1.Platform_PLATFORM_IOS)

	conv := &channelv1.Conversation{}
	if err := ownerC.Request(ctx, framev1.Cmd_CMD_CREATE_GROUP, &channelv1.CreateGroupReq{
		Name: "P7链测试", MemberUids: []string{member}, CreateReqId: "p7-chain-grp",
	}, conv); err != nil {
		t.Fatalf("建群失败: %v", err)
	}
	gid := conv.GetCid()

	// 1) ChannelCheck 优先于 DisabledCheck 和 RateLimitCheck：ghost 被禁用 + 发到不存在的会话 => 30001
	if err := q.SetUserStatus(ctx, sqlcgen.SetUserStatusParams{Uid: ghost, Status: 2, UpdatedAt: 2}); err != nil {
		t.Fatal(err)
	}
	ghostPeer := env.uidBase + "uncreated"
	uncreatedCID, cidErr := channel.SingleCID(ghost, ghostPeer)
	if cidErr != nil {
		t.Fatal(cidErr)
	}
	_, err := ghostC.SendText(ctx, uncreatedCID, "x", "p7-c1")
	expectRPCCode(t, err, commonv1.Code_CODE_CONV_NOT_FOUND)

	// 2) DisabledCheck 优先于 MutedCheck 和 RateLimitCheck：member 同时被个人禁言且处于禁用状态 => 11003
	if err := ownerC.Request(ctx, framev1.Cmd_CMD_MUTE_MEMBER, &channelv1.MuteMemberReq{Cid: gid, Uid: member, DurationSec: 300}, nil); err != nil {
		t.Fatal(err)
	}
	if err := q.SetUserStatus(ctx, sqlcgen.SetUserStatusParams{Uid: member, Status: 2, UpdatedAt: 3}); err != nil {
		t.Fatal(err)
	}
	_, err = memberC.SendText(ctx, gid, "banned and muted", "p7-c2")
	expectRPCCode(t, err, commonv1.Code_CODE_ACCOUNT_DISABLED)

	// 3) MutedCheck 优先于 RateLimitCheck，且被禁言拦截的请求不消耗限流令牌：
	// 恢复 member status=1，连续发 8 条均被 30005（无一条变成 10003）；解除禁言后立即突发 3 条全部成功，第 4 条 10003。
	if err := q.SetUserStatus(ctx, sqlcgen.SetUserStatusParams{Uid: member, Status: 1, UpdatedAt: 4}); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 8; i++ {
		_, err := memberC.SendText(ctx, gid, "muted attempts", fmt.Sprintf("p7-muted-%d", i))
		expectRPCCode(t, err, commonv1.Code_CODE_YOU_ARE_MUTED)
	}
	if err := ownerC.Request(ctx, framev1.Cmd_CMD_MUTE_MEMBER, &channelv1.MuteMemberReq{Cid: gid, Uid: member, DurationSec: 0}, nil); err != nil {
		t.Fatal(err)
	}
	// 并发突发 12 条：burst=3 保底成功 3 条，其余因限流 10003（容忍少量处理耗时补充 <=6 条成功）。
	// 若之前 8 条被禁言拦截的请求错误地消耗了令牌，这里保底 3 条成功就会失败。
	var wg sync.WaitGroup
	errsAfter := make([]error, 12)
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, e := memberC.SendText(ctx, gid, "burst after unmute", fmt.Sprintf("p7-ok-%d", i))
			errsAfter[i] = e
		}(i)
	}
	wg.Wait()
	succ, rateLimited := 0, 0
	for _, e := range errsAfter {
		if e == nil {
			succ++
			continue
		}
		var rerr *client.RPCError
		if !errors.As(e, &rerr) || rerr.Code != commonv1.Code_CODE_RATE_LIMITED {
			t.Fatalf("突发后非成功请求应为 10003, got %v", e)
		}
		rateLimited++
	}
	if succ < 3 || succ > 6 || rateLimited < 6 {
		t.Fatalf("解除禁言后限流桶未保留满额 burst（疑似禁言拦截消耗了令牌）: succ=%d rateLimited=%d", succ, rateLimited)
	}

	// 4) 权限矩阵抽查：普通成员禁言他人返回 30007，普通成员解散群返回 30007/30003 类管理错误
	if err := memberC.Request(ctx, framev1.Cmd_CMD_MUTE_MEMBER, &channelv1.MuteMemberReq{Cid: gid, Uid: owner, DurationSec: 10}, nil); err == nil {
		t.Fatal("普通成员不应能禁言群主")
	} else {
		expectRPCCode(t, err, commonv1.Code_CODE_NO_ADMIN_ROLE)
	}
}
