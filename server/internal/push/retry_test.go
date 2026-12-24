package push

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/testutil"
)

type scriptedSender struct {
	mu       sync.Mutex
	provider string
	errs     []error
	calls    int
	targets  []DevicePushTarget
}

func (s *scriptedSender) Provider() string { return s.provider }
func (s *scriptedSender) Send(_ context.Context, t DevicePushTarget) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.targets = append(s.targets, t)
	var err error
	if s.calls < len(s.errs) {
		err = s.errs[s.calls]
	}
	s.calls++
	return err
}

func (s *scriptedSender) count() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.calls
}

func TestDeliverWithRetryClassificationAndBackoff(t *testing.T) {
	ctx := context.Background()
	reg := prometheus.NewRegistry()
	m := NewPushMetrics(reg)
	retryErr := &ChannelError{Provider: "apns", Kind: ErrKindRetryable, Status: 503, Code: "ServiceUnavailable"}

	// 1. 两次 503 后第三次成功
	s := &scriptedSender{provider: "apns", errs: []error{retryErr, retryErr, nil}}
	var sleeps []time.Duration
	sleep := func(_ context.Context, d time.Duration) error { sleeps = append(sleeps, d); return nil }
	attempts, err := DeliverWithRetry(ctx, s, DevicePushTarget{}, RetryPolicy{MaxRetries: 3, BaseBackoff: 100 * time.Millisecond, MaxBackoff: 500 * time.Millisecond},
		RetryHooks{Metrics: m, Sleep: sleep})
	if err != nil || attempts != 3 || s.count() != 3 {
		t.Fatalf("重试成功场景异常: attempts=%d err=%v", attempts, err)
	}
	if len(sleeps) != 2 || sleeps[0] != 100*time.Millisecond || sleeps[1] != 200*time.Millisecond {
		t.Fatalf("指数退避间隔错误: %v", sleeps)
	}

	// 2. 失效 token 不重试且触发清理回调
	s2 := &scriptedSender{provider: "apns", errs: []error{
		&ChannelError{Provider: "apns", Kind: ErrKindInvalidToken, Status: 410, Code: "Unregistered"},
	}}
	invalidCalls := 0
	attempts2, err2 := DeliverWithRetry(ctx, s2, DevicePushTarget{Device: DeviceToken{Token: "bad-tok"}}, RetryPolicy{MaxRetries: 5},
		RetryHooks{Metrics: m, Sleep: sleep, OnInvalidToken: func(_ context.Context, p, tok string) {
			if p == "apns" && tok == "bad-tok" {
				invalidCalls++
			}
		}})
	if attempts2 != 1 || !IsInvalidToken(err2) || invalidCalls != 1 || s2.count() != 1 {
		t.Fatalf("失效 token 不应重试且需触发清理: attempts=%d calls=%d invalid=%d", attempts2, s2.count(), invalidCalls)
	}

	// 3. 永久错误不重试
	s3 := &scriptedSender{provider: "apns", errs: []error{
		&ChannelError{Provider: "apns", Kind: ErrKindFatal, Status: 400, Code: "PayloadTooLarge"},
	}}
	if _, err := DeliverWithRetry(ctx, s3, DevicePushTarget{}, RetryPolicy{MaxRetries: 5}, RetryHooks{Metrics: m, Sleep: sleep}); err == nil || s3.count() != 1 {
		t.Fatalf("永久错误不应重试: calls=%d err=%v", s3.count(), err)
	}

	// 4. 超过最大重试次数返回失败
	s4 := &scriptedSender{provider: "apns", errs: []error{retryErr, retryErr, retryErr}}
	attempts4, err4 := DeliverWithRetry(ctx, s4, DevicePushTarget{}, RetryPolicy{MaxRetries: 2, BaseBackoff: time.Millisecond},
		RetryHooks{Metrics: m, Sleep: sleep})
	if err4 == nil || attempts4 != 3 || s4.count() != 3 {
		t.Fatalf("重试耗尽场景异常: attempts=%d calls=%d err=%v", attempts4, s4.count(), err4)
	}

	// 指标核对
	if got := testutil.ToFloat64(m.total.WithLabelValues("apns", "success")); got != 1 {
		t.Fatalf("success 指标 = %v, want 1", got)
	}
	if got := testutil.ToFloat64(m.total.WithLabelValues("apns", "invalid_token")); got != 1 {
		t.Fatalf("invalid_token 指标 = %v, want 1", got)
	}
	if got := testutil.ToFloat64(m.total.WithLabelValues("apns", "failed")); got != 2 {
		t.Fatalf("failed 指标 = %v, want 2", got)
	}
	if got := testutil.ToFloat64(m.retries.WithLabelValues("apns")); got != 4 {
		t.Fatalf("retries 指标 = %v, want 4", got)
	}
}

func TestNewPushMetricsSharedRegistryNoPanic(t *testing.T) {
	reg := prometheus.NewRegistry()
	m1 := NewPushMetrics(reg)
	m2 := NewPushMetrics(reg)
	m1.observeResult("fcm", "success", 0.01)
	if got := testutil.ToFloat64(m2.total.WithLabelValues("fcm", "success")); got != 1 {
		t.Fatalf("同 Registry 重复构造应复用 collector: got %v", got)
	}
}
