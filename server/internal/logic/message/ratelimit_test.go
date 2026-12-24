package message

import (
	"context"
	"testing"
	"time"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/pkg/errs"
)

type rlCfg struct{ cfg *config.Config }

func (s rlCfg) Get() *config.Config { return s.cfg }

func TestRateLimitCheckTokenBucketAndHotReload(t *testing.T) {
	cfg := config.Default()
	cfg.Logic.RateLimit.SendPerSecond = 10
	cfg.Logic.RateLimit.SendBurst = 3
	svc := &Service{cfg: rlCfg{cfg}}
	rl := NewRateLimitCheck(svc)
	now := time.Unix(1700000000, 0)
	rl.now = func() time.Time { return now }

	ctx := context.Background()
	for i := 0; i < 3; i++ {
		if err := rl.Check(ctx, &SendContext{SenderUID: "u1"}); err != nil {
			t.Fatalf("第 %d 次应放行: %v", i+1, err)
		}
	}
	if err := rl.Check(ctx, &SendContext{SenderUID: "u1"}); !errs.IsCode(err, commonv1.Code_CODE_RATE_LIMITED) {
		t.Fatalf("超突发应返回 10003, got %v", err)
	}
	// 不同用户互不影响
	if err := rl.Check(ctx, &SendContext{SenderUID: "u2"}); err != nil {
		t.Fatalf("其他用户不应受 u1 限流影响: %v", err)
	}
	// admin 角色豁免
	if err := rl.Check(ctx, &SendContext{SenderUID: "u1", IsAdmin: true}); err != nil {
		t.Fatalf("admin 应豁免限流: %v", err)
	}
	// 推进 200ms => 10/s 补充 2 个令牌，放行 2 个后再次限流
	now = now.Add(200 * time.Millisecond)
	if err := rl.Check(ctx, &SendContext{SenderUID: "u1"}); err != nil {
		t.Fatalf("200ms 后第 1 次应放行: %v", err)
	}
	if err := rl.Check(ctx, &SendContext{SenderUID: "u1"}); err != nil {
		t.Fatalf("200ms 后第 2 次应放行: %v", err)
	}
	if err := rl.Check(ctx, &SendContext{SenderUID: "u1"}); err == nil {
		t.Fatal("令牌耗尽后应再次限流")
	}

	// 热更新调高 rate 为 100/s（burst 不变）后 SetRate 生效
	cfg.Logic.RateLimit.SendPerSecond = 100
	_ = rl.Check(ctx, &SendContext{SenderUID: "u1"}) // 触发一次 Check 以应用新 rate
	now = now.Add(10 * time.Millisecond)             // 10ms * 100/s = 1 token
	if err := rl.Check(ctx, &SendContext{SenderUID: "u1"}); err != nil {
		t.Fatalf("热更新 rate=100/s 后 10ms 应补满 1 令牌: %v", err)
	}

	// 关闭限流（rate=0）后全部放行
	cfg.Logic.RateLimit.SendPerSecond = 0
	for i := 0; i < 20; i++ {
		if err := rl.Check(ctx, &SendContext{SenderUID: "u1"}); err != nil {
			t.Fatalf("关闭限流后不应拒绝: %v", err)
		}
	}
}
