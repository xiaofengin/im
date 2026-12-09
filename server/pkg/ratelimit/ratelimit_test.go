package ratelimit_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xiaofeng/im/server/pkg/ratelimit"
)

func TestNewPanicsOnInvalid(t *testing.T) {
	for _, tc := range []struct {
		rate  float64
		burst int64
	}{
		{0, 10}, {-1, 10}, {1, 0}, {1, -5},
	} {
		func() {
			defer func() {
				if recover() == nil {
					t.Errorf("New(%v, %d) 应 panic", tc.rate, tc.burst)
				}
			}()
			ratelimit.New(tc.rate, tc.burst)
		}()
	}
}

// 初始令牌 = burst：连续 burst 次 Allow 成功，第 burst+1 次失败。
func TestBurstBehavior(t *testing.T) {
	b := ratelimit.New(0.001, 3) // 补充极慢，测试期间近似不补充
	for i := range 3 {
		if !b.Allow() {
			t.Fatalf("第 %d 次应成功（初始令牌 = burst）", i+1)
		}
	}
	if b.Allow() {
		t.Error("令牌耗尽后应拒绝")
	}
}

// 按经过时间补充：1 个/秒的桶，取空后等 1.1s 又能取 1 个。
func TestRefill(t *testing.T) {
	b := ratelimit.New(1000, 1)
	if !b.Allow() {
		t.Fatal("首个请求应成功")
	}
	if b.Allow() {
		t.Fatal("第二个请求应立即失败")
	}
	time.Sleep(1100 * time.Millisecond) // rate=1000/s → 约 1.1 个令牌
	if !b.Allow() {
		t.Fatal("补充后应成功")
	}
}

// 补充封顶 burst：闲置后瞬时突发仍被 burst 限制。
func TestRefillCappedByBurst(t *testing.T) {
	now := time.Now()
	clock := func() time.Time { return now }
	b := ratelimit.New(10, 5, ratelimit.WithClock(clock))

	// 快进到 1 小时后。
	now = now.Add(time.Hour)
	if got := b.Tokens(); got != 5 {
		t.Errorf("闲置 1 小时后令牌 = %v, want 5（封顶 burst）", got)
	}
}

// n ≤ 0 恒成功。
func TestAllowNZero(t *testing.T) {
	b := ratelimit.New(1, 1)
	if !b.AllowN(0) || !b.AllowN(-3) {
		t.Error("n≤0 应恒成功")
	}
}

// n > burst 永远失败，即使桶是满的。
func TestAllowNExceedsBurst(t *testing.T) {
	b := ratelimit.New(100, 5)
	if b.AllowN(6) {
		t.Error("n>burst 应失败")
	}
	if got := b.Tokens(); got != 5 {
		t.Errorf("失败后令牌不应被扣: %v", got)
	}
}

func TestWaitSuccess(t *testing.T) {
	b := ratelimit.New(1000, 1) // 1ms 补 1 个
	if err := b.Wait(context.Background(), 1); err != nil {
		t.Fatalf("首次 Wait: %v", err)
	}
	start := time.Now()
	if err := b.Wait(context.Background(), 1); err != nil {
		t.Fatalf("第二次 Wait: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 500*time.Millisecond {
		t.Errorf("等待 %v, 应约 1ms", elapsed)
	}
}

func TestWaitContextCancel(t *testing.T) {
	b := ratelimit.New(0.5, 1) // 2 秒补 1 个
	if !b.Allow() {
		t.Fatal("首令牌")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	if err := b.Wait(ctx, 1); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("err = %v, want DeadlineExceeded", err)
	}
}

func TestWaitBurstExceeded(t *testing.T) {
	b := ratelimit.New(1000, 2)
	if err := b.Wait(context.Background(), 3); !errors.Is(err, ratelimit.ErrBurstExceeded) {
		t.Errorf("err = %v, want ErrBurstExceeded", err)
	}
}

func TestSetRate(t *testing.T) {
	now := time.Now()
	clock := func() time.Time { return now }
	b := ratelimit.New(1, 100, ratelimit.WithClock(clock))

	b.AllowN(100) // 取空
	now = now.Add(10 * time.Second)
	b.SetRate(100) // 先按旧速率补 10 个，再改成 100/s

	now = now.Add(time.Second) // 按新速率补 100 个，封顶 burst
	if got := b.Tokens(); got != 100 {
		t.Errorf("提速后令牌 = %v, want 100", got)
	}

	// 非法速率被忽略：速率仍是 100，1 秒补 100（封顶）。
	before := b.Tokens()
	now = now.Add(time.Second)
	b.SetRate(0)
	if got := b.Tokens(); got < before {
		t.Errorf("SetRate(0) 后令牌不应减少: %v → %v", before, got)
	}
}

// 并发 Allow：发放总量不得超过 burst（rate 极小时无补充）。
func TestConcurrentBounded(t *testing.T) {
	b := ratelimit.New(0.0001, 10)
	var granted atomic.Int64
	var wg sync.WaitGroup
	for range 100 {
		wg.Go(func() {
			if b.Allow() {
				granted.Add(1)
			}
		})
	}
	wg.Wait()
	if got := granted.Load(); got > 10 {
		t.Errorf("并发发放 %d 个令牌, 超过 burst=10", got)
	}
}

func BenchmarkAllow(b *testing.B) {
	bucket := ratelimit.New(1e9, 1<<40)
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			bucket.Allow()
		}
	})
}
