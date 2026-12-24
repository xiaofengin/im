package message

import (
	"context"
	"sync"
	"time"

	"github.com/xiaofeng/im/server/pkg/errs"
	"github.com/xiaofeng/im/server/pkg/ratelimit"
)

// RateLimitCheck 单用户发送消息频率限制（默认 20 条/秒，突发容量 20，热更新生效）。
//
// 网关上行与 REST 代发均按 uid 一致性哈希到同一 Logic 实例，因此进程内令牌桶即可
// 精确限制单用户发送频率，无需每次发送访问 Redis。超出返回 CODE_RATE_LIMITED(10003)。
type RateLimitCheck struct {
	svc *Service

	mu      sync.Mutex
	buckets map[string]*userBucket
	now     func() time.Time // 测试可注入
}

type userBucket struct {
	b       *ratelimit.Bucket
	rate    float64
	burst   int
	lastUse time.Time
}

func NewRateLimitCheck(svc *Service) *RateLimitCheck {
	return &RateLimitCheck{
		svc:     svc,
		buckets: make(map[string]*userBucket),
		now:     time.Now,
	}
}

func (r *RateLimitCheck) Name() string { return "RateLimitCheck" }

func (r *RateLimitCheck) Check(ctx context.Context, sc *SendContext) error {
	// 全局 admin（业务 REST 代发/系统发送）豁免用户频率限制
	if sc.IsAdmin {
		return nil
	}
	conf := r.svc.cfg.Get().Logic.RateLimit
	if conf.SendPerSecond <= 0 {
		return nil
	}
	burst := conf.SendBurst
	if burst <= 0 {
		burst = 20
	}
	now := r.now()

	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.buckets) > 50_000 {
		for k, ub := range r.buckets {
			if now.Sub(ub.lastUse) > 5*time.Minute {
				delete(r.buckets, k)
			}
		}
	}
	ub, ok := r.buckets[sc.SenderUID]
	if !ok || ub.burst != burst {
		ub = &userBucket{
			b:     ratelimit.New(conf.SendPerSecond, int64(burst), ratelimit.WithClock(func() time.Time { return r.now() })),
			rate:  conf.SendPerSecond,
			burst: burst,
		}
		r.buckets[sc.SenderUID] = ub
	} else if ub.rate != conf.SendPerSecond {
		ub.b.SetRate(conf.SendPerSecond)
		ub.rate = conf.SendPerSecond
	}
	ub.lastUse = now
	if !ub.b.Allow() {
		return errs.ErrRateLimited
	}
	return nil
}
