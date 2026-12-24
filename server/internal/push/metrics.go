package push

import (
	"github.com/prometheus/client_golang/prometheus"
)

// PushMetrics 是推送角色 Prometheus 指标集合。
// 标签仅含低基数 provider 与 result，绝不放 uid/cid/token。
type PushMetrics struct {
	total    *prometheus.CounterVec   // im_push_total{provider,result} result=success|failed|invalid_token
	retries  *prometheus.CounterVec   // im_push_retries_total{provider}
	duration *prometheus.HistogramVec // im_push_duration_seconds{provider}
}

func NewPushMetrics(reg prometheus.Registerer) *PushMetrics {
	if reg == nil {
		reg = prometheus.NewRegistry()
	}
	total := prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "im", Name: "push_total",
		Help: "各推送通道下发结果计数（成功率 = success 速率 / 总速率，token 失效率同理）",
	}, []string{"provider", "result"})
	retries := prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "im", Name: "push_retries_total",
		Help: "各推送通道退避重试次数",
	}, []string{"provider"})
	duration := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "im", Name: "push_duration_seconds",
		Help:    "各推送通道单次请求耗时（秒）",
		Buckets: prometheus.DefBuckets,
	}, []string{"provider"})

	m := &PushMetrics{
		total:    registerCounter(reg, total),
		retries:  registerCounter(reg, retries),
		duration: registerHist(reg, duration),
	}
	// 预置各通道结果 0 值序列，避免尚无推送或失败为 0 时成功率表达式分母缺失。
	for _, provider := range []string{"apns", "fcm", "huawei", "honor", "xiaomi", "oppo", "vivo", "meizu"} {
		for _, res := range []string{"success", "failed", "invalid_token"} {
			m.total.WithLabelValues(provider, res).Add(0)
		}
		m.retries.WithLabelValues(provider).Add(0)
		m.duration.WithLabelValues(provider).Observe(0)
	}
	return m
}

func registerCounter(reg prometheus.Registerer, c *prometheus.CounterVec) *prometheus.CounterVec {
	err := reg.Register(c)
	if err == nil {
		return c
	}
	if are, ok := err.(prometheus.AlreadyRegisteredError); ok {
		if existing, ok := are.ExistingCollector.(*prometheus.CounterVec); ok {
			return existing
		}
	}
	return c
}

func registerHist(reg prometheus.Registerer, h *prometheus.HistogramVec) *prometheus.HistogramVec {
	err := reg.Register(h)
	if err == nil {
		return h
	}
	if are, ok := err.(prometheus.AlreadyRegisteredError); ok {
		if existing, ok := are.ExistingCollector.(*prometheus.HistogramVec); ok {
			return existing
		}
	}
	return h
}

func (m *PushMetrics) observeResult(provider, result string, seconds float64) {
	if m == nil {
		return
	}
	m.total.WithLabelValues(provider, result).Inc()
	if seconds >= 0 {
		m.duration.WithLabelValues(provider).Observe(seconds)
	}
}

func (m *PushMetrics) incRetry(provider string) {
	if m != nil {
		m.retries.WithLabelValues(provider).Inc()
	}
}
