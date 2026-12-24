package retention

import (
	"github.com/prometheus/client_golang/prometheus"
)

// Metrics 是 janitor 清理指标集合（低基数 label）。
type Metrics struct {
	DeletedRows    *prometheus.CounterVec   // im_janitor_deleted_rows_total{table}
	RunsTotal      *prometheus.CounterVec   // im_janitor_runs_total{result} ok|skipped_lock|error
	RunDurationSec *prometheus.HistogramVec // im_janitor_run_duration_seconds
}

func NewMetrics(reg prometheus.Registerer) *Metrics {
	if reg == nil {
		reg = prometheus.NewRegistry()
	}
	del := prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "im", Name: "janitor_deleted_rows_total",
		Help: "数据保留清理物理删除的总行数（按表）",
	}, []string{"table"})
	runs := prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "im", Name: "janitor_runs_total",
		Help: "janitor 执行轮次结果（ok / skipped_lock / error）",
	}, []string{"result"})
	dur := prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "im", Name: "janitor_run_duration_seconds",
		Help:    "janitor 单轮清理耗时（秒）",
		Buckets: prometheus.DefBuckets,
	}, []string{})

	return &Metrics{
		DeletedRows:    regCounter(reg, del),
		RunsTotal:      regCounter(reg, runs),
		RunDurationSec: regHist(reg, dur),
	}
}

func regCounter(reg prometheus.Registerer, c *prometheus.CounterVec) *prometheus.CounterVec {
	if err := reg.Register(c); err == nil {
		return c
	} else if are, ok := err.(prometheus.AlreadyRegisteredError); ok {
		if ex, ok := are.ExistingCollector.(*prometheus.CounterVec); ok {
			return ex
		}
	}
	return c
}

func regHist(reg prometheus.Registerer, h *prometheus.HistogramVec) *prometheus.HistogramVec {
	if err := reg.Register(h); err == nil {
		return h
	} else if are, ok := err.(prometheus.AlreadyRegisteredError); ok {
		if ex, ok := are.ExistingCollector.(*prometheus.HistogramVec); ok {
			return ex
		}
	}
	return h
}
