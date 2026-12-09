// Package ratelimit 提供令牌桶限流，用于握手准入（P2-6）与单连接限流（P2-7）。
//
// # 语义
//
//   - 桶容量 burst，每秒钟补充 rate 个令牌；令牌可以累积到 burst 为止。
//   - Allow() 非阻塞：有令牌就取走返回 true，没有返回 false，
//     由调用方决定拒绝还是降级（IM 发送路径宁可拒绝也不能排队阻塞）。
//   - Wait() 阻塞到令牌可用或 ctx 取消，用于「可以等一会」的场景。
//   - 补充按真实经过时间累计：闲置 10 秒的 burst=5、rate=1 桶在瞬时
//     最多仍只放 5 个（突发被 burst 封顶），而不是把 10 秒攒成 10 个。
package ratelimit

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// ErrBurstExceeded 表示请求量超过桶容量，无论等多久都不可能成功。
var ErrBurstExceeded = errors.New("ratelimit: 请求量超过桶容量")

// Bucket 是令牌桶。并发安全。
type Bucket struct {
	mu     sync.Mutex
	rate   float64 // 每秒补充的令牌数
	burst  float64 // 容量上限
	tokens float64 // 当前令牌数
	last   time.Time

	now func() time.Time // 测试注入
}

// Option 配置 Bucket。
type Option func(*Bucket)

// WithClock 注入时钟，仅供测试。
func WithClock(now func() time.Time) Option {
	return func(b *Bucket) {
		if now != nil {
			b.now = now
		}
	}
}

// New 创建令牌桶。rate ≤ 0 或 burst ≤ 0 时 panic——这是编程错误，
// 配置层面的校验应在使用方（internal/config.Validate）完成。
func New(rate float64, burst int64, opts ...Option) *Bucket {
	if rate <= 0 {
		panic(fmt.Sprintf("ratelimit: rate 必须大于 0, got %v", rate))
	}
	if burst <= 0 {
		panic(fmt.Sprintf("ratelimit: burst 必须大于 0, got %d", burst))
	}
	b := &Bucket{
		rate:   rate,
		burst:  float64(burst),
		tokens: float64(burst),
		last:   time.Now(),
		now:    time.Now,
	}
	for _, opt := range opts {
		opt(b)
	}
	b.last = b.now()
	return b
}

// Allow 取 1 个令牌，成功返回 true。
func (b *Bucket) Allow() bool {
	return b.AllowN(1)
}

// AllowN 取 n 个令牌。n 超过桶容量时永远返回 false。
func (b *Bucket) AllowN(n int64) bool {
	if n <= 0 {
		return true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refill()
	if b.tokens < float64(n) {
		return false
	}
	b.tokens -= float64(n)
	return true
}

// Wait 阻塞直到取到 n 个令牌或 ctx 取消。
// n 超过桶容量时立即返回 ErrBurstExceeded——等再久也凑不够。
func (b *Bucket) Wait(ctx context.Context, n int64) error {
	if n <= 0 {
		return nil
	}
	if n > int64(b.burst) {
		return fmt.Errorf("%w: 需要 %d, 容量 %d", ErrBurstExceeded, n, int64(b.burst))
	}
	for {
		b.mu.Lock()
		b.refill()
		if b.tokens >= float64(n) {
			b.tokens -= float64(n)
			b.mu.Unlock()
			return nil
		}
		missing := float64(n) - b.tokens
		wait := time.Duration(missing / b.rate * float64(time.Second))
		b.mu.Unlock()

		timer := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
			// 到点后重新竞争；可能被别的调用者抢先，循环再来。
		}
	}
}

// Tokens 返回当前可用令牌数，测试与监控用。
func (b *Bucket) Tokens() float64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refill()
	return b.tokens
}

// SetRate 运行时调整补充速率，burst 不变。热更新限流配置（P2-6）用。
func (b *Bucket) SetRate(rate float64) {
	if rate <= 0 {
		return
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.refill()
	b.rate = rate
}

// refill 按经过时间补充令牌，封顶 burst。调用方持有锁。
func (b *Bucket) refill() {
	now := b.now()
	elapsed := now.Sub(b.last).Seconds()
	if elapsed > 0 {
		b.tokens = min(b.burst, b.tokens+elapsed*b.rate)
		b.last = now
	}
}
