package push

import (
	"context"
	"time"
)

// RetryPolicy 配置推送失败退避重试。MaxRetries 为重试次数（不含首次尝试）。
type RetryPolicy struct {
	MaxRetries  int
	BaseBackoff time.Duration
	MaxBackoff  time.Duration
}

func (p RetryPolicy) normalized() RetryPolicy {
	if p.MaxRetries < 0 {
		p.MaxRetries = 0
	}
	if p.BaseBackoff <= 0 {
		p.BaseBackoff = 200 * time.Millisecond
	}
	if p.MaxBackoff <= 0 {
		p.MaxBackoff = 5 * time.Second
	}
	if p.MaxBackoff < p.BaseBackoff {
		p.MaxBackoff = p.BaseBackoff
	}
	return p
}

// RetryHooks 是重试过程的副作用回调（便于测试与清理 token/上报指标）。
type RetryHooks struct {
	Metrics        *PushMetrics
	OnInvalidToken func(ctx context.Context, provider, token string)
	Sleep          func(ctx context.Context, d time.Duration) error
	Now            func() time.Time
}

// DeliverWithRetry 按通道错误分类执行发送：失效 token 立即清理不重试，
// 可重试错误按指数退避重试至多 MaxRetries 次，永久错误立即返回。
// 返回实际尝试次数（>=1）与最终错误（全部成功时返回 nil）。
func DeliverWithRetry(ctx context.Context, sender Sender, target DevicePushTarget, policy RetryPolicy, hooks RetryHooks) (int, error) {
	policy = policy.normalized()
	sleep := hooks.Sleep
	if sleep == nil {
		sleep = func(ctx context.Context, d time.Duration) error {
			t := time.NewTimer(d)
			defer t.Stop()
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-t.C:
				return nil
			}
		}
	}
	now := hooks.Now
	if now == nil {
		now = time.Now
	}
	provider := sender.Provider()
	attempts := 0
	for {
		attempts++
		start := now()
		err := sender.Send(ctx, target)
		elapsed := now().Sub(start).Seconds()
		if err == nil {
			hooks.Metrics.observeResult(provider, "success", elapsed)
			return attempts, nil
		}
		if IsInvalidToken(err) {
			hooks.Metrics.observeResult(provider, "invalid_token", elapsed)
			if hooks.OnInvalidToken != nil {
				p := target.Device.Provider
				if p == "" {
					p = provider
				}
				hooks.OnInvalidToken(ctx, p, target.Device.Token)
			}
			return attempts, err
		}
		if !IsRetryable(err) || attempts > policy.MaxRetries {
			hooks.Metrics.observeResult(provider, "failed", elapsed)
			return attempts, err
		}
		// 指数退避：base * 2^(attempts-1)，封顶 max
		d := policy.BaseBackoff << (attempts - 1)
		if d <= 0 || d > policy.MaxBackoff {
			d = policy.MaxBackoff
		}
		hooks.Metrics.incRetry(provider)
		if err := sleep(ctx, d); err != nil {
			hooks.Metrics.observeResult(provider, "failed", -1)
			return attempts, err
		}
	}
}
