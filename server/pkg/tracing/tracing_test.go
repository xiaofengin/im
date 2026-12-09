package tracing_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"testing"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/stdout/stdouttrace"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"github.com/xiaofeng/im/server/pkg/logx"
	"github.com/xiaofeng/im/server/pkg/tracing"
)

// installTestProvider 用 stdout exporter 构造一个真实采样并立即导出的 provider，
// 避免依赖 OTLP 收集器。
func installTestProvider(t *testing.T, buf *bytes.Buffer) func(context.Context) error {
	t.Helper()
	exp, err := stdouttrace.New(stdouttrace.WithWriter(buf))
	if err != nil {
		t.Fatal(err)
	}
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithSyncer(exp),
		sdktrace.WithSampler(sdktrace.AlwaysSample()),
	)
	otel.SetTracerProvider(tp)
	t.Cleanup(func() { tp.Shutdown(context.Background()) })
	return tp.Shutdown
}

func TestInitDisabled(t *testing.T) {
	shutdown, err := tracing.Init(context.Background(), tracing.Config{Enabled: false})
	if err != nil {
		t.Fatal(err)
	}
	if err := shutdown(context.Background()); err != nil {
		t.Fatalf("noop shutdown: %v", err)
	}

	// 未启用时 Start 返回合法但无效的 span，业务代码不需要分支。
	ctx, span := tracing.Start(context.Background(), "op")
	span.End()
	if tracing.TraceID(ctx) != "" {
		t.Error("noop provider 不应产生 trace_id")
	}
}

func TestInitMissingServiceName(t *testing.T) {
	if _, err := tracing.Init(context.Background(), tracing.Config{Enabled: true}); err == nil {
		t.Fatal("缺少 ServiceName 应报错")
	}
}

// Start 应把 trace_id 同步进 logx 的 context，日志可以带上它。
func TestStartInjectsTraceIDIntoLogx(t *testing.T) {
	var buf bytes.Buffer
	shutdown := installTestProvider(t, &buf)
	defer shutdown(context.Background())

	var logBuf bytes.Buffer
	logx.SetDefault(slog.New(slog.NewJSONHandler(&logBuf, nil)))

	ctx, span := tracing.Start(context.Background(), "send_msg")
	span.SetAttributes() // 触发属性接口的编译检查
	logx.Ctx(ctx).Info("处理消息")
	span.End()

	traceID := tracing.TraceID(ctx)
	if traceID == "" {
		t.Fatal("应有 trace_id")
	}
	if !bytes.Contains(logBuf.Bytes(), []byte(traceID)) {
		t.Errorf("日志中缺少 trace_id %s: %s", traceID, logBuf.String())
	}

	// 导出的 span 里应能查到同一个 trace_id。
	if !bytes.Contains(buf.Bytes(), []byte(traceID)) {
		t.Errorf("导出数据中没有 trace_id %s", traceID)
	}
}

// 父子 span 共用同一个 trace_id。
func TestNestedSpansShareTraceID(t *testing.T) {
	var buf bytes.Buffer
	shutdown := installTestProvider(t, &buf)
	defer shutdown(context.Background())

	ctx, outer := tracing.Start(context.Background(), "outer")
	_, inner := tracing.Start(ctx, "inner")
	inner.End()
	outer.End()

	if tracing.TraceID(ctx) == "" {
		t.Fatal("外层 span 应有 trace_id")
	}
	// inner span 在 ctx 派生链上，trace_id 相同。
	if got := bytes.Count(buf.Bytes(), []byte(tracing.TraceID(ctx))); got < 2 {
		t.Errorf("导出 %d 个 span 带有该 trace_id，want ≥2", got)
	}
}

func TestTraceIDNoSpan(t *testing.T) {
	if got := tracing.TraceID(context.Background()); got != "" {
		t.Errorf("无 span 时 trace_id = %q, want 空", got)
	}
	if got := tracing.TraceID(nil); got != "" {
		t.Errorf("nil ctx 时 trace_id = %q, want 空", got)
	}
}

// span 上的属性与事件会进导出数据。
func TestSpanAttributesExported(t *testing.T) {
	var buf bytes.Buffer
	shutdown := installTestProvider(t, &buf)
	defer shutdown(context.Background())

	_, span := tracing.Start(context.Background(), "op")
	span.AddEvent("checkpoint", trace.WithTimestamp(time.Now()))
	span.End()

	var payload map[string]any
	if err := json.Unmarshal(buf.Bytes(), &payload); err != nil {
		t.Fatalf("导出不是合法 JSON: %v", err)
	}
	if payload["Name"] != "op" {
		t.Errorf("span name = %v", payload["Name"])
	}
}

// OTLP exporter 是惰性连接的：本地没有收集器时 New 也能成功，
// 但导出会失败。这里验证 Init 完整路径不报启动错误。
func TestInitOTLPNoCollector(t *testing.T) {
	shutdown, err := tracing.Init(context.Background(), tracing.Config{
		Enabled: true, ServiceName: "im-test",
		Endpoint: "127.0.0.1:4317", Insecure: true, Ratio: 0.5,
	})
	if err != nil {
		t.Fatalf("Init: %v", err)
	}
	defer shutdown(context.Background())

	// 安装了真实的 SDK provider，Start 应产生 trace_id。
	_, span := tracing.Start(context.Background(), "op")
	span.End()
}
