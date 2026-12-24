package api

import (
	"encoding/json"
	"net/http"
	"strings"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	"github.com/xiaofeng/im/server/pkg/errs"
	"github.com/xiaofeng/im/server/pkg/metrics"
)

// SDKMetricsHandler 接收终端 SDK 上报的增量指标批次（POST /api/v1/metrics/sdk，Bearer JWT 鉴权）。
type SDKMetricsHandler struct{}

type sdkSampleRequest struct {
	Platform     string  `json:"platform"`
	ConnectOK    int     `json:"connect_ok"`
	ConnectFail  int     `json:"connect_fail"`
	ConnectMS    float64 `json:"connect_ms"`
	Reconnects   int     `json:"reconnects"`
	RecoveryMS   float64 `json:"recovery_ms"`
	SyncMS       float64 `json:"sync_ms"`
	Crashes      int     `json:"crashes"`
	E2ELatencyMS float64 `json:"e2e_latency_ms"`
	AckTimeouts  int     `json:"ack_timeouts"`
	SendRetries  int     `json:"send_retries"`
}

func (h *SDKMetricsHandler) Register(mux *http.ServeMux) {
	mux.Handle("POST /api/v1/metrics/sdk", http.HandlerFunc(h.ServeHTTP))
}

func (h *SDKMetricsHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 64<<10)
	var req sdkSampleRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "JSON 解析失败或请求体超过 64KB"))
		return
	}
	if strings.TrimSpace(req.Platform) == "" {
		writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "platform 不能为空"))
		return
	}
	for _, n := range []int{req.ConnectOK, req.ConnectFail, req.Reconnects, req.Crashes, req.AckTimeouts, req.SendRetries} {
		if n < 0 || n > 1_000_000 {
			writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "计数字段必须在 0..1000000 之间"))
			return
		}
	}
	for _, f := range []float64{req.ConnectMS, req.RecoveryMS, req.SyncMS, req.E2ELatencyMS} {
		if f < 0 || f > 3600_000 {
			writeAPIError(w, errs.New(commonv1.Code_CODE_INVALID_PARAM, "耗时字段（毫秒）必须在 0..3600000 之间"))
			return
		}
	}
	metrics.Init()
	metrics.RecordSDKSample(metrics.SDKSample{
		Platform: req.Platform, ConnectOK: req.ConnectOK, ConnectFail: req.ConnectFail,
		ConnectMS: req.ConnectMS, Reconnects: req.Reconnects, RecoveryMS: req.RecoveryMS,
		SyncMS: req.SyncMS, Crashes: req.Crashes, E2ELatencyMS: req.E2ELatencyMS,
		AckTimeouts: req.AckTimeouts, SendRetries: req.SendRetries,
	})
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_ = json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}
