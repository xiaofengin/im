//go:build integration

package main

import (
	"context"
	"fmt"
	"testing"
	"time"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	"github.com/xiaofeng/im/server/internal/config"
)

func TestM1SendRateLimit(t *testing.T) {
	env := newM1EnvConfig(t, func(c *config.Config) {
		c.Logic.RateLimit.SendPerSecond = 5
		c.Logic.RateLimit.SendBurst = 5
	})
	alice, bob := env.uidBase+"ra", env.uidBase+"rb"
	cid := env.seedSingle(t, alice, bob)
	ctx := context.Background()
	aliceC := env.dial(t, alice, "rl-dev", commonv1.Platform_PLATFORM_IOS)

	// 突发 5 条全部成功
	var firstSeq uint64
	for i := 1; i <= 5; i++ {
		ack, err := aliceC.SendText(ctx, cid, fmt.Sprintf("burst-%d", i), fmt.Sprintf("rl-%d", i))
		if err != nil {
			t.Fatalf("突发第 %d 条不应被限流: %v", i, err)
		}
		if i == 1 {
			firstSeq = ack.GetSeq()
		}
	}
	// 第 6 条触发 10003
	_, err := aliceC.SendText(ctx, cid, "over limit", "rl-6")
	expectRPCCode(t, err, commonv1.Code_CODE_RATE_LIMITED)

	// 已落库消息的幂等重试优先于限流，直接返回原 ACK
	ack, err := aliceC.SendText(ctx, cid, "burst-1", "rl-1")
	if err != nil || ack.GetSeq() != firstSeq {
		t.Fatalf("限流时幂等重试应返回原 ACK: seq=%v wantSeq=%d err=%v", ack, firstSeq, err)
	}

	// 令牌桶按 5/s 补充，等待 450ms 后用被拒过的同一 client_msg_id 重试应成功
	time.Sleep(450 * time.Millisecond)
	ack2, err := aliceC.SendText(ctx, cid, "over limit retry", "rl-6")
	if err != nil || ack2.GetSeq() == 0 {
		t.Fatalf("令牌补充后重试 rl-6 失败: %v", err)
	}
}
