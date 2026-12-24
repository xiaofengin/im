package metrics

import (
	"strconv"
	"strings"

	"github.com/prometheus/client_golang/prometheus"
)

var (
	LogicRequestsTotal *prometheus.CounterVec   // im_logic_requests_total{cmd,result}
	LogicDuration      *prometheus.HistogramVec // im_logic_request_duration_seconds{cmd}

	SDKConnectTotal     *prometheus.CounterVec   // im_sdk_connect_total{platform,result}
	SDKConnectDuration  *prometheus.HistogramVec // im_sdk_connect_duration_seconds{platform}
	SDKReconnects       *prometheus.CounterVec   // im_sdk_reconnects_total{platform}
	SDKRecoveryDuration *prometheus.HistogramVec // im_sdk_recovery_duration_seconds{platform}
	SDKSyncDuration     *prometheus.HistogramVec // im_sdk_sync_duration_seconds{platform}
	SDKCrashes          *prometheus.CounterVec   // im_sdk_crashes_total{platform}
	SDKE2ELatency       *prometheus.HistogramVec // im_sdk_e2e_latency_seconds{platform}
	SDKAckTimeouts      *prometheus.CounterVec   // im_sdk_ack_timeouts_total{platform}
	SDKSendRetries      *prometheus.CounterVec   // im_sdk_send_retries_total{platform}
)

func initExtraMetrics(reg *prometheus.Registry) {
	LogicRequestsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "im", Name: "logic_requests_total",
		Help: "Logic 各 cmd 请求次数（label: cmd, result=ok|error|rejected）",
	}, []string{"cmd", "result"})
	LogicDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "im", Name: "logic_request_duration_seconds",
		Help: "Logic 各 cmd 请求处理延迟（秒）", Buckets: prometheus.DefBuckets,
	}, []string{"cmd"})
	SDKConnectTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "im", Name: "sdk_connect_total",
		Help: "SDK 上报的连接尝试结果（platform, result=ok|fail）",
	}, []string{"platform", "result"})
	SDKConnectDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "im", Name: "sdk_connect_duration_seconds",
		Help: "SDK 首次连接耗时（秒）", Buckets: prometheus.DefBuckets,
	}, []string{"platform"})
	SDKReconnects = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "im", Name: "sdk_reconnects_total", Help: "SDK 上报的重连次数",
	}, []string{"platform"})
	SDKRecoveryDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "im", Name: "sdk_recovery_duration_seconds",
		Help: "SDK 重连恢复耗时（秒）", Buckets: prometheus.DefBuckets,
	}, []string{"platform"})
	SDKSyncDuration = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "im", Name: "sdk_sync_duration_seconds",
		Help: "SDK 同步耗时（秒）", Buckets: prometheus.DefBuckets,
	}, []string{"platform"})
	SDKCrashes = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "im", Name: "sdk_crashes_total", Help: "SDK 上报的崩溃次数",
	}, []string{"platform"})
	SDKE2ELatency = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "im", Name: "sdk_e2e_latency_seconds",
		Help: "SDK 上报的消息端到端延迟（秒）", Buckets: []float64{0.01, 0.025, 0.05, 0.1, 0.2, 0.5, 1, 2, 5},
	}, []string{"platform"})
	SDKAckTimeouts = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "im", Name: "sdk_ack_timeouts_total", Help: "SDK 上报的 ACK 超时次数",
	}, []string{"platform"})
	SDKSendRetries = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "im", Name: "sdk_send_retries_total", Help: "SDK 上报的消息重发次数",
	}, []string{"platform"})

	reg.MustRegister(LogicRequestsTotal, LogicDuration,
		SDKConnectTotal, SDKConnectDuration, SDKReconnects, SDKRecoveryDuration,
		SDKSyncDuration, SDKCrashes, SDKE2ELatency, SDKAckTimeouts, SDKSendRetries)
	// 预置 0 值标签序列，保证无崩溃/无重试时大盘 rate 与告警分母仍在 /metrics 中存在。
	for _, p := range []string{"ios", "android", "flutter", "unknown"} {
		SDKConnectTotal.WithLabelValues(p, "ok").Add(0)
		SDKConnectTotal.WithLabelValues(p, "fail").Add(0)
		SDKReconnects.WithLabelValues(p).Add(0)
		SDKCrashes.WithLabelValues(p).Add(0)
		SDKAckTimeouts.WithLabelValues(p).Add(0)
		SDKSendRetries.WithLabelValues(p).Add(0)
		SDKConnectDuration.WithLabelValues(p).Observe(0)
		SDKRecoveryDuration.WithLabelValues(p).Observe(0)
		SDKSyncDuration.WithLabelValues(p).Observe(0)
		SDKE2ELatency.WithLabelValues(p).Observe(0)
	}
}

// ObserveLogicRequest 记录一条 Logic 请求处理结果与耗时（seconds < 0 时只计次数不记直方图）。
func ObserveLogicRequest(cmd uint32, result string, seconds float64) {
	if LogicRequestsTotal == nil {
		return
	}
	LogicRequestsTotal.WithLabelValues(strconv.FormatUint(uint64(cmd), 10), result).Inc()
	if seconds >= 0 && LogicDuration != nil {
		LogicDuration.WithLabelValues(strconv.FormatUint(uint64(cmd), 10)).Observe(seconds)
	}
}

// SendMsgInc 统计一条 SEND_MSG 处理结果（result=ok|error）。
func SendMsgInc(result string) {
	if SendMsgTotal != nil {
		SendMsgTotal.WithLabelValues(result).Inc()
	}
}

// SDKSample 是 SDK 上报的一批次增量指标样本。
type SDKSample struct {
	Platform     string
	ConnectOK    int
	ConnectFail  int
	ConnectMS    float64
	Reconnects   int
	RecoveryMS   float64
	SyncMS       float64
	Crashes      int
	E2ELatencyMS float64
	AckTimeouts  int
	SendRetries  int
}

// RecordSDKSample 把经过服务端校验的 SDK 增量样本累计到指标。
func RecordSDKSample(s SDKSample) {
	if SDKConnectTotal == nil {
		return
	}
	platform := normalizeSDKPlatform(s.Platform)
	for i := 0; i < s.ConnectOK; i++ {
		SDKConnectTotal.WithLabelValues(platform, "ok").Inc()
	}
	for i := 0; i < s.ConnectFail; i++ {
		SDKConnectTotal.WithLabelValues(platform, "fail").Inc()
	}
	if s.ConnectMS > 0 && s.ConnectOK+s.ConnectFail > 0 {
		SDKConnectDuration.WithLabelValues(platform).Observe(s.ConnectMS / 1000)
	}
	if s.Reconnects > 0 {
		SDKReconnects.WithLabelValues(platform).Add(float64(s.Reconnects))
	}
	if s.RecoveryMS > 0 {
		SDKRecoveryDuration.WithLabelValues(platform).Observe(s.RecoveryMS / 1000)
	}
	if s.SyncMS > 0 {
		SDKSyncDuration.WithLabelValues(platform).Observe(s.SyncMS / 1000)
	}
	if s.Crashes > 0 {
		SDKCrashes.WithLabelValues(platform).Add(float64(s.Crashes))
	}
	if s.E2ELatencyMS > 0 {
		SDKE2ELatency.WithLabelValues(platform).Observe(s.E2ELatencyMS / 1000)
	}
	if s.AckTimeouts > 0 {
		SDKAckTimeouts.WithLabelValues(platform).Add(float64(s.AckTimeouts))
	}
	if s.SendRetries > 0 {
		SDKSendRetries.WithLabelValues(platform).Add(float64(s.SendRetries))
	}
}

func normalizeSDKPlatform(p string) string {
	switch strings.ToLower(strings.TrimSpace(p)) {
	case "ios":
		return "ios"
	case "android":
		return "android"
	case "flutter":
		return "flutter"
	default:
		return "unknown"
	}
}
