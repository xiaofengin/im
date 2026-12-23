package conn

import (
	"errors"
	"math/rand"
	"sync"
	"time"
)

const (
	defaultInitialDelay = time.Second
	defaultMaxDelay     = 60 * time.Second
	defaultStablePeriod = 60 * time.Second
	defaultMultiplier   = 2.0
	defaultJitter       = 0.2
)

// BackoffOptions 配置重连退避。数值字段为零时使用默认值。
type BackoffOptions struct {
	Initial    time.Duration
	Max        time.Duration
	Stable     time.Duration
	Multiplier float64
	Jitter     float64
	Now        func() time.Time
	Random     func() float64
}

// Backoff 计算带抖动的指数退避，并跟踪连接稳定期。并发安全。
type Backoff struct {
	mu         sync.Mutex
	initial    time.Duration
	max        time.Duration
	stable     time.Duration
	multiplier float64
	jitter     float64
	now        func() time.Time
	random     func() float64

	nextDelay   time.Duration
	connectedAt time.Time
}

// NewBackoff 创建退避器。
func NewBackoff(opts BackoffOptions) (*Backoff, error) {
	if opts.Initial == 0 {
		opts.Initial = defaultInitialDelay
	}
	if opts.Max == 0 {
		opts.Max = defaultMaxDelay
	}
	if opts.Stable == 0 {
		opts.Stable = defaultStablePeriod
	}
	if opts.Multiplier == 0 {
		opts.Multiplier = defaultMultiplier
	}
	if opts.Jitter == 0 {
		opts.Jitter = defaultJitter
	}
	if opts.Initial < 0 || opts.Max < 0 || opts.Stable < 0 {
		return nil, errors.New("conn: 退避时长不能为负数")
	}
	if opts.Max > 0 && opts.Initial > opts.Max {
		return nil, errors.New("conn: 初始退避不能大于最大退避")
	}
	if opts.Multiplier < 1 {
		return nil, errors.New("conn: 退避倍数必须大于等于 1")
	}
	if opts.Jitter < 0 || opts.Jitter > 1 {
		return nil, errors.New("conn: 抖动比例必须在 0 到 1 之间")
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	if opts.Random == nil {
		opts.Random = rand.Float64
	}
	return &Backoff{
		initial: opts.Initial, max: opts.Max, stable: opts.Stable,
		multiplier: opts.Multiplier, jitter: opts.Jitter,
		now: opts.Now, random: opts.Random,
	}, nil
}

// Next 返回下一次重连前的等待时间。首次和稳定期清零后为 0。
func (b *Backoff) Next() time.Duration {
	if b == nil {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.connectedAt.IsZero() && b.now().Sub(b.connectedAt) >= b.stable {
		b.nextDelay = 0
		b.connectedAt = time.Time{}
	}
	if b.nextDelay == 0 {
		b.nextDelay = b.initial
		return 0
	}
	delay := b.nextDelay
	b.nextDelay = time.Duration(float64(b.nextDelay) * b.multiplier)
	if b.nextDelay > b.max {
		b.nextDelay = b.max
	}
	if b.jitter > 0 {
		factor := 1 + (b.random()*2-1)*b.jitter
		delay = time.Duration(float64(delay) * factor)
	}
	if delay < 0 {
		return 0
	}
	if delay > b.max {
		return b.max
	}
	return delay
}

// MarkConnected 记录本次连接成功时间，不立即清零退避进度。
func (b *Backoff) MarkConnected(now time.Time) {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.connectedAt = now
	b.mu.Unlock()
}

// Reset 清零退避进度与稳定期，下次 Next 返回 0。
func (b *Backoff) Reset() {
	if b == nil {
		return
	}
	b.mu.Lock()
	b.nextDelay = 0
	b.connectedAt = time.Time{}
	b.mu.Unlock()
}
