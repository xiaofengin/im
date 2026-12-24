// Package metrics 提供 Prometheus 指标采集与暴露。
//
// 使用私有 Registry 而不是 prometheus.DefaultRegisterer：
//
//   - 避免与第三方库（etcd client、gRPC 等）自动注册的 go_* / process_*
//     指标混杂，指标名由我们完全控制；
//   - 测试可以重置 Registry，不互相污染。
//
// 指标命名遵循 Prometheus 约定：单位放进名字（_seconds / _total / _bytes），
// label 保持低基数——只允许 uid、cid、msg_id 这类高基数字段出现在
// trace/log 里，绝不放进 label，否则时间线数据库会被撑爆。
package metrics

import (
	"net/http"
	"strconv"
	"sync"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

var (
	reg *prometheus.Registry
	mu  sync.Mutex

	// FramesTotal 按方向和命令统计帧数。label: direction=in|out, cmd。
	FramesTotal *prometheus.CounterVec
	// FrameLatency 帧处理耗时（秒）。label: cmd。
	FrameLatency *prometheus.HistogramVec
	// ConnsActive 当前在线连接数。
	ConnsActive prometheus.Gauge
	// AuthTotal 鉴权结果计数。label: result=ok|token_invalid|timeout|...
	AuthTotal *prometheus.CounterVec
	// KafkaLag 消费延迟（消息数）。label: topic, group。
	KafkaLag *prometheus.GaugeVec
	// SendMsgTotal 消息发送结果。label: result=ok|error。
	SendMsgTotal *prometheus.CounterVec

	// ---- 网关连接与准入指标（P2-12）----

	// HandshakeTotal 新握手次数（准入前）。握手速率用
	// rate(im_handshake_total[1m]) 计算。
	HandshakeTotal prometheus.Counter
	// AdmitRejectedTotal 握手准入拒绝次数（关闭码 4010）。
	AdmitRejectedTotal prometheus.Counter
	// ConnCloseTotal 按 WebSocket 关闭码统计的连接关闭次数。label: code。
	ConnCloseTotal *prometheus.CounterVec
	// SendQueueLength 帧入队时单连接写队列长度分布（当前积压帧数）。
	SendQueueLength prometheus.Histogram
	// SlowConsumerTotal 因写队列满被判为慢消费者并断开的连接数。
	SlowConsumerTotal prometheus.Counter
)

// Init 注册全部指标。重复调用是安全的（幂等）。
// Go runtime / process 指标一并注册，供单机部署直接观测进程健康。
func Init() {
	mu.Lock()
	defer mu.Unlock()
	if reg != nil {
		return
	}
	reg = prometheus.NewRegistry()

	reg.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)

	FramesTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "im", Name: "frames_total",
		Help: "按方向和命令统计的帧数",
	}, []string{"direction", "cmd"})
	FrameLatency = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Namespace: "im", Name: "frame_latency_seconds",
		Help:    "帧处理耗时（秒）",
		Buckets: prometheus.DefBuckets,
	}, []string{"cmd"})
	ConnsActive = prometheus.NewGauge(prometheus.GaugeOpts{
		Namespace: "im", Name: "connections_active",
		Help: "当前在线连接数",
	})
	AuthTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "im", Name: "auth_total",
		Help: "鉴权结果计数",
	}, []string{"result"})
	KafkaLag = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Namespace: "im", Name: "kafka_consumer_lag",
		Help: "各消费者组的消费延迟（消息数）",
	}, []string{"topic", "group"})
	SendMsgTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "im", Name: "send_msg_total",
		Help: "消息发送结果计数",
	}, []string{"result"})

	HandshakeTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: "im", Name: "handshake_total",
		Help: "新握手次数（准入前）；握手速率用 rate(im_handshake_total[1m]) 计算",
	})
	AdmitRejectedTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: "im", Name: "admit_rejected_total",
		Help: "握手准入拒绝次数（关闭码 4010）",
	})
	ConnCloseTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Namespace: "im", Name: "conn_close_total",
		Help: "按 WebSocket 关闭码统计的连接关闭次数",
	}, []string{"code"})
	SendQueueLength = prometheus.NewHistogram(prometheus.HistogramOpts{
		Namespace: "im", Name: "send_queue_length",
		Help:    "帧入队时单连接写队列长度分布",
		Buckets: []float64{1, 2, 4, 8, 16, 32, 64, 128, 256, 512},
	})
	SlowConsumerTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Namespace: "im", Name: "slow_consumer_total",
		Help: "因写队列满被判为慢消费者并断开的连接数",
	})

	reg.MustRegister(FramesTotal, FrameLatency, ConnsActive, AuthTotal, KafkaLag, SendMsgTotal,
		HandshakeTotal, AdmitRejectedTotal, ConnCloseTotal, SendQueueLength, SlowConsumerTotal)
	initExtraMetrics(reg)
}

// Registry 返回私有注册表。
func Registry() *prometheus.Registry {
	mu.Lock()
	defer mu.Unlock()
	return reg
}

// Handler 返回暴露 /metrics 的 HTTP handler。未 Init 时返回 nil。
func Handler() http.Handler {
	mu.Lock()
	defer mu.Unlock()
	if reg == nil {
		return nil
	}
	return promhttp.HandlerFor(reg, promhttp.HandlerOpts{})
}

// ConnInc / ConnDec 维护在线连接数。
func ConnInc() {
	if ConnsActive != nil {
		ConnsActive.Inc()
	}
}

func ConnDec() {
	if ConnsActive != nil {
		ConnsActive.Dec()
	}
}

// IncFrames 统计一帧收发。未 Init 时为 no-op——包级指标只在进程入口
// 初始化一次，但单测里常跳过这一步，调用方不应为此 panic。
func IncFrames(direction string, cmd uint32) {
	if FramesTotal != nil {
		FramesTotal.WithLabelValues(direction, strconv.FormatUint(uint64(cmd), 10)).Inc()
	}
}

// AuthTotalInc 统计一次鉴权结果。result 取值 ok / token_invalid /
// token_expired / proto_mismatch / not_auth_first / param_error / timeout。
func AuthTotalInc(result string) {
	if AuthTotal != nil {
		AuthTotal.WithLabelValues(result).Inc()
	}
}

// HandshakeInc 统计一次新握手尝试（准入判定前）。
func HandshakeInc() {
	if HandshakeTotal != nil {
		HandshakeTotal.Inc()
	}
}

// AdmitRejectedInc 统计一次握手准入拒绝。
func AdmitRejectedInc() {
	if AdmitRejectedTotal != nil {
		AdmitRejectedTotal.Inc()
	}
}

// CloseCodeInc 统计一次连接关闭（按 WebSocket 关闭码 code）。
func CloseCodeInc(code int) {
	if ConnCloseTotal != nil {
		ConnCloseTotal.WithLabelValues(strconv.Itoa(code)).Inc()
	}
}

// ObserveSendQueueLength 记录一次帧入队时的写队列长度（积压帧数）。
func ObserveSendQueueLength(n int) {
	if SendQueueLength != nil {
		SendQueueLength.Observe(float64(n))
	}
}

// SlowConsumerInc 统计一条连接因慢消费者被断开（每条连接只计一次）。
func SlowConsumerInc() {
	if SlowConsumerTotal != nil {
		SlowConsumerTotal.Inc()
	}
}
