//go:build integration

package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/tools/imcli/internal/client"
)

func TestM1SendRateLimit(t *testing.T) {
	env := newM1EnvConfig(t, func(c *config.Config) {
		c.Logic.RateLimit.SendPerSecond = 5
		c.Logic.RateLimit.SendBurst = 5
	})
	alice, bob := env.uidBase+"ra", env.uidBase+"rb"
	cid := env.seedSingle(t, alice, bob)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	aliceC := env.dial(t, alice, "rl-dev", commonv1.Platform_PLATFORM_IOS)

	// 并发突发 10 条：避免弱网高 RTT 下串行等待导致令牌边消耗边补充。
	// 网关并行转发到 Logic 的同一 uid 串行队列，令牌桶在极短时间内一次性扣减。
	const total = 10
	errsByIdx := make([]error, total)
	var wg sync.WaitGroup
	for i := 0; i < total; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, err := aliceC.SendText(ctx, cid, fmt.Sprintf("burst-%d", i), fmt.Sprintf("rl-burst-%d", i))
			errsByIdx[i] = err
		}(i)
	}
	wg.Wait()

	succeeded, rejected := 0, 0
	for _, err := range errsByIdx {
		if err == nil {
			succeeded++
			continue
		}
		var rerr *client.RPCError
		if !errors.As(err, &rerr) || rerr.Code != commonv1.Code_CODE_RATE_LIMITED {
			t.Fatalf("突发非成功请求应为 10003, got %v", err)
		}
		rejected++
	}
	// burst=5 保底成功 5 条；允许高负载处理耗时带来的极少量令牌补充（<=8 条），且必须有拒绝
	if succeeded < 5 || succeeded >= total || rejected < 2 {
		t.Fatalf("并发突发限流数量异常: succeeded=%d rejected=%d (burst=5, total=10)", succeeded, rejected)
	}

	// 找一个成功落库的 client_msg_id：桶已接近空时幂等重试仍直接返回原 ACK（幂等优先于限流）
	succeededCMID := ""
	for i, err := range errsByIdx {
		if err == nil {
			succeededCMID = fmt.Sprintf("rl-burst-%d", i)
			break
		}
	}
	ack, err := aliceC.SendText(ctx, cid, "retry existing", succeededCMID)
	if err != nil || ack.GetSeq() == 0 {
		t.Fatalf("幂等重试应优先于限流直接返回原 ACK: seq=%v err=%v", ack, err)
	}

	// 令牌桶按 5/s 补充，等待 1s 后用被拒过的 client_msg_id 重试应成功
	time.Sleep(1 * time.Second)
	retryIdx := -1
	for i, err := range errsByIdx {
		if err != nil {
			retryIdx = i
			break
		}
	}
	rejectedCMID := fmt.Sprintf("rl-burst-%d", retryIdx)
	ack2, err := aliceC.SendText(ctx, cid, "over limit retry", rejectedCMID)
	if err != nil || ack2.GetSeq() == 0 {
		t.Fatalf("令牌补充后重试被拒 client_msg_id 失败: %v", err)
	}
}
