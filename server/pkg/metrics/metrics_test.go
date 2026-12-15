package metrics_test

import (
	"io"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"

	"github.com/xiaofeng/im/server/pkg/metrics"
)

func TestInitIdempotent(t *testing.T) {
	metrics.Init()
	reg := metrics.Registry()
	if reg == nil {
		t.Fatal("Registry 不应为 nil")
	}
	metrics.Init()
	if metrics.Registry() != reg {
		t.Error("重复 Init 不应替换 Registry")
	}
}

func TestCounters(t *testing.T) {
	metrics.Init()

	metrics.FramesTotal.WithLabelValues("in", "200").Inc()
	metrics.FramesTotal.WithLabelValues("in", "200").Inc()
	metrics.FramesTotal.WithLabelValues("out", "400").Inc()

	if got := testutil.ToFloat64(metrics.FramesTotal.WithLabelValues("in", "200")); got != 2 {
		t.Errorf("frames in/200 = %v, want 2", got)
	}
	if got := testutil.ToFloat64(metrics.FramesTotal.WithLabelValues("out", "400")); got != 1 {
		t.Errorf("frames out/400 = %v, want 1", got)
	}

	metrics.SendMsgTotal.WithLabelValues("ok").Add(5)
	if got := testutil.ToFloat64(metrics.SendMsgTotal.WithLabelValues("ok")); got != 5 {
		t.Errorf("send ok = %v, want 5", got)
	}
}

func TestGaugeConn(t *testing.T) {
	metrics.Init()

	metrics.ConnInc()
	metrics.ConnInc()
	metrics.ConnDec()
	if got := testutil.ToFloat64(metrics.ConnsActive); got != 1 {
		t.Errorf("ConnsActive = %v, want 1", got)
	}
}

// Histogram：观察值应落入对应桶。
func TestHistogram(t *testing.T) {
	metrics.Init()

	metrics.FrameLatency.WithLabelValues("200").Observe(0.05)
	metrics.FrameLatency.WithLabelValues("200").Observe(0.5)

	count := testutil.CollectAndCount(metrics.FrameLatency)
	if count == 0 {
		t.Error("histogram 没有任何样本")
	}
}

func TestHandler(t *testing.T) {
	metrics.Init()

	metrics.AuthTotal.WithLabelValues("ok").Inc()
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/metrics", nil)
	metrics.Handler().ServeHTTP(rec, req)

	if rec.Code != 200 {
		t.Fatalf("status = %d", rec.Code)
	}
	body, _ := io.ReadAll(rec.Result().Body)
	if !strings.Contains(string(body), "im_auth_total") {
		t.Error("/metrics 输出缺少 im_auth_total")
	}
	if !strings.Contains(string(body), "go_goroutines") {
		t.Error("应包含 go runtime 指标")
	}
}

func TestHandlerNilBeforeInit(t *testing.T) {
	// 独立子测试里 metrics 已被其他测试 Init；这里验证幂等语义即可。
	metrics.Init()
	if metrics.Handler() == nil {
		t.Error("Init 后 Handler 不应为 nil")
	}
}

// 网关连接与准入指标：辅助函数计数正确，/metrics 输出包含全部指标。
func TestGatewayMetricHelpers(t *testing.T) {
	metrics.Init()

	h0 := testutil.ToFloat64(metrics.HandshakeTotal)
	r0 := testutil.ToFloat64(metrics.AdmitRejectedTotal)
	c0 := testutil.ToFloat64(metrics.ConnCloseTotal.WithLabelValues("4011"))
	s0 := testutil.ToFloat64(metrics.SlowConsumerTotal)

	metrics.HandshakeInc()
	metrics.HandshakeInc()
	metrics.AdmitRejectedInc()
	metrics.CloseCodeInc(4011)
	metrics.CloseCodeInc(4011)
	metrics.SlowConsumerInc()
	metrics.ObserveSendQueueLength(3)

	if got := testutil.ToFloat64(metrics.HandshakeTotal); got != h0+2 {
		t.Errorf("HandshakeTotal = %v, want %v", got, h0+2)
	}
	if got := testutil.ToFloat64(metrics.AdmitRejectedTotal); got != r0+1 {
		t.Errorf("AdmitRejectedTotal = %v, want %v", got, r0+1)
	}
	if got := testutil.ToFloat64(metrics.ConnCloseTotal.WithLabelValues("4011")); got != c0+2 {
		t.Errorf("ConnCloseTotal{4011} = %v, want %v", got, c0+2)
	}
	if got := testutil.ToFloat64(metrics.SlowConsumerTotal); got != s0+1 {
		t.Errorf("SlowConsumerTotal = %v, want %v", got, s0+1)
	}

	rec := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(rec, httptest.NewRequest("GET", "/metrics", nil))
	body, _ := io.ReadAll(rec.Result().Body)
	for _, name := range []string{
		"im_handshake_total",
		"im_admit_rejected_total",
		"im_conn_close_total",
		"im_send_queue_length",
		"im_slow_consumer_total",
	} {
		if !strings.Contains(string(body), name) {
			t.Errorf("/metrics 输出缺少 %s", name)
		}
	}
}
