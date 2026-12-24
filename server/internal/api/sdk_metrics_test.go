package api

import (
	"bytes"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/xiaofeng/im/server/pkg/metrics"
)

func TestSDKMetricsEndpointAuthAndEmission(t *testing.T) {
	metrics.Init()
	srv, err := NewServer(ServerOptions{
		Config: staticConfig{testCfg()}, TokenVerifier: stubVerifier{},
		ExtraRoutes: func(mux *http.ServeMux) { (&SDKMetricsHandler{}).Register(mux) },
	})
	if err != nil {
		t.Fatal(err)
	}
	h := srv.Handler()
	body := `{"platform":"ios","connect_ok":2,"connect_fail":1,"connect_ms":120.5,"reconnects":3,"recovery_ms":450,"sync_ms":80,"crashes":1,"e2e_latency_ms":230,"ack_timeouts":2,"send_retries":4}`

	req := httptest.NewRequest(http.MethodPost, "/api/v1/metrics/sdk", strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer valid-jwt")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, req)
	if w.Code != http.StatusOK {
		b, _ := io.ReadAll(w.Result().Body)
		t.Fatalf("合法上报应返回 200: got %d body=%s", w.Code, b)
	}

	for _, tc := range []struct {
		name, auth, body string
		want             int
	}{
		{"无 JWT", "", body, 401},
		{"错误 JWT", "Bearer bad", body, 401},
		{"负数拒绝", "Bearer valid-jwt", `{"platform":"ios","crashes":-1}`, 400},
		{"空平台拒绝", "Bearer valid-jwt", `{"platform":""}`, 400},
	} {
		r := httptest.NewRequest(http.MethodPost, "/api/v1/metrics/sdk", bytes.NewBufferString(tc.body))
		if tc.auth != "" {
			r.Header.Set("Authorization", tc.auth)
		}
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, r)
		if rec.Code != tc.want {
			t.Fatalf("%s: 状态码 = %d, 期望 %d", tc.name, rec.Code, tc.want)
		}
	}

	rec := httptest.NewRecorder()
	metrics.Handler().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	text := rec.Body.String()
	for _, want := range []string{"im_sdk_connect_total", "im_sdk_connect_duration_seconds", "im_sdk_reconnects_total", "im_sdk_recovery_duration_seconds", "im_sdk_sync_duration_seconds", "im_sdk_crashes_total", "im_sdk_e2e_latency_seconds", "im_sdk_ack_timeouts_total", "im_sdk_send_retries_total"} {
		if !strings.Contains(text, want) {
			t.Fatalf("上报后 /metrics 缺少指标 %s", want)
		}
	}
}
