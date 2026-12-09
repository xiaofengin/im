// Package tracing 提供 OpenTelemetry 链路追踪的初始化与常用封装。
//
// 设计：
//
//   - Init 安装全局 TracerProvider；Enabled=false 时安装 noop provider，
//     业务代码照常调用 Start()，零开销（编译期内联掉）。
//   - 导出用 OTLP/gRPC（生产，对接 Jaeger/Tempo），测试中可用 stdouttrace。
//   - 采样默认 ParentBased(TraceIDRatio)：入口按 Ratio 采样，入口采到后
//     整个调用链强制跟随——IM 场景一次消息投递跨越 gateway→logic→push，
//     拆散调用链没有意义。
//   - Start() 同时把 trace_id 写进 logx 的 context（见 pkg/logx），
//     日志与 span 可以互相跳转。
package tracing

import (
	"context"
	"fmt"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracegrpc"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	semconv "go.opentelemetry.io/otel/semconv/v1.45.0"
	"go.opentelemetry.io/otel/trace"
	"go.opentelemetry.io/otel/trace/noop"

	"github.com/xiaofeng/im/server/pkg/logx"
)

// Config 是追踪配置。
type Config struct {
	// Enabled 为 false 时安装 noop provider（默认）。
	Enabled bool
	// ServiceName 是上报的服务名，例如 imserver-gateway。
	ServiceName string
	// Endpoint 是 OTLP 收集器地址，例如 localhost:4317。
	Endpoint string
	// Insecure 使用明文传输（本地开发 true，生产由 envoy/sidecar 提供 TLS）。
	Insecure bool
	// Ratio 是入口采样率，0–1。0 等价于只采样有父 span 的请求。
	Ratio float64
}

// Init 初始化全局 TracerProvider，返回关闭函数（优雅退出时调用，会冲刷缓冲的 span）。
//
//	shutdown, err := tracing.Init(ctx, cfg)
//	if err != nil { ... }
//	defer shutdown(context.Background())
//
// Enabled=false 时也返回有效的 shutdown（noop），调用方无需分支。
func Init(ctx context.Context, cfg Config) (func(context.Context) error, error) {
	if !cfg.Enabled {
		otel.SetTracerProvider(noop.NewTracerProvider())
		otel.SetTextMapPropagator(propagation.TraceContext{})
		return func(context.Context) error { return nil }, nil
	}
	if cfg.ServiceName == "" {
		return nil, fmt.Errorf("tracing: ServiceName 不能为空")
	}

	opts := []otlptracegrpc.Option{otlptracegrpc.WithEndpoint(cfg.Endpoint)}
	if cfg.Insecure {
		opts = append(opts, otlptracegrpc.WithInsecure())
	}
	exp, err := otlptracegrpc.New(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("tracing: 连接 OTLP %s: %w", cfg.Endpoint, err)
	}
	return newProvider(cfg, exp)
}

// newProvider 从任意 exporter 构造 TracerProvider 并设为全局。
// 抽出来是为了测试可以注入 stdout exporter，不依赖 OTLP 收集器。
func newProvider(cfg Config, exp sdktrace.SpanExporter) (func(context.Context) error, error) {
	res, err := resource.Merge(
		resource.Default(),
		resource.NewWithAttributes(semconv.SchemaURL, semconv.ServiceName(cfg.ServiceName)),
	)
	if err != nil {
		return nil, fmt.Errorf("tracing: 构造 resource: %w", err)
	}

	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exp),
		sdktrace.WithResource(res),
		sdktrace.WithSampler(sdktrace.ParentBased(sdktrace.TraceIDRatioBased(cfg.Ratio))),
	)
	otel.SetTracerProvider(tp)
	// W3C Trace Context：跨进程（gateway→logic 的 gRPC metadata）传播 trace_id 靠它。
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	return tp.Shutdown, nil
}

// Start 开始一个 span，并把 trace_id 写进返回的 context。
//
//	ctx, span := tracing.Start(ctx, "logic.send_msg")
//	defer span.End()
//	log := logx.Ctx(ctx)  // 自动带上 trace_id
func Start(ctx context.Context, name string) (context.Context, trace.Span) {
	ctx, span := otel.Tracer("im").Start(ctx, name)
	if sc := span.SpanContext(); sc.HasTraceID() {
		ctx = logx.ContextWithTraceID(ctx, sc.TraceID().String())
	}
	return ctx, span
}

// TraceID 返回 context 中 span 的 trace_id；没有 span 时返回空串。
func TraceID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	sc := trace.SpanContextFromContext(ctx)
	if sc.HasTraceID() {
		return sc.TraceID().String()
	}
	return ""
}
