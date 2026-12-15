// Package admit 实现网关握手准入控制（docs/design/protocol.md §10）。
//
// # 策略
//
// 一个令牌桶限制单网关的新握手速率（默认 2000/秒）。令牌不够时：
//
//	WebSocket 关闭码 4010，关闭原因 {"retry_after":N}
//
// N（秒）在配置区间内随机（默认 1–10）：被拒绝的客户端不在同一秒集体
// 重连，把重连风暴摊平到一段时间上。
//
// # 使用位置
//
// 准入检查在 WebSocket 协议升级之后、创建 WSConn（启动读写循环）之前：
//
//	ws, err := websocket.Accept(w, r, opts)
//	if !limiter.Check(ws) {
//	    return // Check 已用 4010 + JSON 关闭原因关闭连接
//	}
//
// 关闭码 4010 是 WebSocket 协议层的关闭帧，所以必须先完成升级。
// 被拒绝的连接不分配读写 goroutine，不进入 ConnManager。
//
// # 热更新
//
// 每次握手重新读取配置：HandshakeRate 变化时调整令牌桶速率，
// retry_after 区间随配置更新。HandshakeBurst 在创建时固定。
package admit

import (
	"errors"
	"math"
	"math/rand/v2"
	"strconv"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"

	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/pkg/metrics"
	"github.com/xiaofeng/im/server/pkg/ratelimit"
)

// CloseOverloaded 是准入超限的 WebSocket 关闭码（服务端过载）。
const CloseOverloaded = 4010

// ConfigProvider 返回当前生效配置。生产实现是 *config.Store。
type ConfigProvider interface {
	Get() *config.Config
}

// Decision 是一次准入判定。
type Decision struct {
	// Allowed 为 true 时放行，RetryAfter 与 Reason 为零值。
	Allowed bool
	// RetryAfter 是建议客户端等待重连的秒数（仅拒绝时有意义）。
	RetryAfter int
	// Reason 是 {"retry_after":N} 形式的 JSON 关闭原因（≤123 字节）。
	Reason string
}

type limiterOptions struct {
	randIntN func(n int) int
	now      func() time.Time
}

// Option 配置 Limiter。
type Option func(*limiterOptions)

// WithRandIntN 注入随机数函数（返回 [0,n)），仅供测试随机区间。
func WithRandIntN(fn func(n int) int) Option {
	return func(o *limiterOptions) { o.randIntN = fn }
}

// WithClock 注入时钟，仅供测试令牌桶补充。
func WithClock(now func() time.Time) Option {
	return func(o *limiterOptions) { o.now = now }
}

// Limiter 是握手准入限流器。并发安全。
type Limiter struct {
	bucket   *ratelimit.Bucket
	cfg      ConfigProvider
	randIntN func(n int) int

	// rateBits 记录令牌桶当前速率（float64 位模式），避免每次握手都
	// 调用 SetRate（会锁桶并 refill）。只有配置速率变化时才写桶。
	rateBits atomic.Uint64
}

// New 创建限流器。provider 不能为 nil，配置里的 rate/burst 必须大于 0。
func New(provider ConfigProvider, opts ...Option) (*Limiter, error) {
	if provider == nil {
		return nil, errors.New("admit: config provider 不能为 nil")
	}
	c := provider.Get()
	if c == nil {
		return nil, errors.New("admit: 配置为空")
	}
	a := c.Gateway.Admit
	if a.HandshakeRate <= 0 {
		return nil, errors.New("admit: handshake_rate 必须大于 0")
	}
	if a.HandshakeBurst <= 0 {
		return nil, errors.New("admit: handshake_burst 必须大于 0")
	}

	o := limiterOptions{randIntN: rand.IntN}
	for _, opt := range opts {
		if opt != nil {
			opt(&o)
		}
	}
	if o.randIntN == nil {
		o.randIntN = rand.IntN
	}
	var bucketOpts []ratelimit.Option
	if o.now != nil {
		bucketOpts = append(bucketOpts, ratelimit.WithClock(o.now))
	}

	l := &Limiter{
		bucket:   ratelimit.New(a.HandshakeRate, int64(a.HandshakeBurst), bucketOpts...),
		cfg:      provider,
		randIntN: o.randIntN,
	}
	l.rateBits.Store(math.Float64bits(a.HandshakeRate))
	return l, nil
}

// Admit 取一个握手令牌并返回判定。不阻塞。
// 每次调用都计入握手次数；拒绝时计入准入拒绝数。
func (l *Limiter) Admit() Decision {
	metrics.HandshakeInc()
	a := l.cfg.Get().Gateway.Admit
	l.applyRate(a.HandshakeRate)
	if l.bucket.Allow() {
		return Decision{Allowed: true}
	}
	metrics.AdmitRejectedInc()
	retry := l.pickRetryAfter(a)
	return Decision{RetryAfter: retry, Reason: retryReason(retry)}
}

// Check 用于 WebSocket 协议升级之后、创建 WSConn 之前：放行返回 true；
// 超限时立即以 4010 + JSON 关闭原因关闭 ws 并返回 false。
func (l *Limiter) Check(ws *websocket.Conn) bool {
	d := l.Admit()
	if d.Allowed {
		return true
	}
	if ws != nil {
		metrics.CloseCodeInc(CloseOverloaded)
		_ = ws.Close(websocket.StatusCode(CloseOverloaded), d.Reason)
	}
	return false
}

// applyRate 在配置速率变化时更新令牌桶速率。CAS 保证一次变更只调用
// 一次 SetRate（并发握手里谁先 CAS 成功谁写桶，其余看到旧值已更新后返回）。
func (l *Limiter) applyRate(rate float64) {
	if rate <= 0 {
		return
	}
	bits := math.Float64bits(rate)
	for {
		old := l.rateBits.Load()
		if old == bits {
			return
		}
		if l.rateBits.CompareAndSwap(old, bits) {
			l.bucket.SetRate(rate)
			return
		}
	}
}

// pickRetryAfter 在 [RetryAfterMinSec, RetryAfterMaxSec] 内均匀随机。
// 防御非法配置（min < 1 或 max < min）时退化为固定值，不 panic。
func (l *Limiter) pickRetryAfter(a config.AdmitConfig) int {
	lo, hi := a.RetryAfterMinSec, a.RetryAfterMaxSec
	if lo < 1 {
		lo = 1
	}
	if hi < lo {
		hi = lo
	}
	span := hi - lo + 1
	if span == 1 {
		return lo
	}
	n := l.randIntN(span)
	if n < 0 {
		n = 0
	} else if n >= span {
		n = span - 1
	}
	return lo + n
}

// retryReason 生成 JSON 形式的关闭原因，例如 {"retry_after":12}。
func retryReason(retryAfter int) string {
	return `{"retry_after":` + strconv.Itoa(retryAfter) + `}`
}
