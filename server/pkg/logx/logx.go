// Package logx 提供结构化日志。
//
// 能力：
//
//   - JSON/text 输出到 stdout/stderr/文件（文件按大小轮转）
//   - 级别过滤、采样（高频 debug 日志按比例丢弃）
//   - 通过 ContextWithTraceID / Ctx 把 trace_id 写进每条日志，
//     与 pkg/tracing 配合可以在 Jaeger 里从日志跳到调用链
//
// 全局默认 logger：main 在构造好 logger 后调用 SetDefault，
// 之后任何包用 logx.Ctx(ctx) 都能得到带 trace_id 的同一条 logger，
// 不需要层层传参。
package logx

import (
	"context"
	"io"
	"log/slog"
	"os"
	"strings"
	"sync/atomic"
)

// Level 是可配置的日志级别。
type Level string

// 支持的级别。
const (
	LevelDebug Level = "debug"
	LevelInfo  Level = "info"
	LevelWarn  Level = "warn"
	LevelError Level = "error"
)

// ParseLevel 把字符串解析为 slog.Level，无法识别时按 info 处理。
func ParseLevel(s string) slog.Level {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case string(LevelDebug):
		return slog.LevelDebug
	case string(LevelWarn):
		return slog.LevelWarn
	case string(LevelError):
		return slog.LevelError
	default:
		return slog.LevelInfo
	}
}

// Options 是日志配置。
type Options struct {
	Level  Level  // debug / info / warn / error
	Format string // json（默认）/ text
	Output string // stdout（默认）/ stderr / file
	Source bool   // 是否输出调用位置，默认关闭（性能考虑）

	// File 是日志文件路径，Output 为 "file" 时使用。
	File string
	// MaxFileSizeMB 触发轮转的单个文件大小上限，默认 100。
	MaxFileSizeMB int
	// MaxBackups 保留的历史文件个数，默认 5。
	MaxBackups int
	// SampleEvery 对 debug 级别做采样：每 N 条写 1 条，1 表示不采样（默认）。
	SampleEvery int
}

// New 根据配置创建 logger。
//
// 文件轮转失败（目录不可写等）时退化为 stdout 并返回错误，
// 调用方可以据此决定是否终止启动。
func New(opts Options) (*slog.Logger, error) {
	level := ParseLevel(string(opts.Level))

	w, err := openWriter(opts)
	if err != nil {
		return nil, err
	}

	handlerOpts := &slog.HandlerOptions{
		Level:     level,
		AddSource: opts.Source,
	}

	var h slog.Handler
	if strings.EqualFold(opts.Format, "text") {
		h = slog.NewTextHandler(w, handlerOpts)
	} else {
		h = slog.NewJSONHandler(w, handlerOpts)
	}
	if opts.SampleEvery > 1 {
		h = &sampleHandler{next: h, every: uint64(opts.SampleEvery), n: &atomic.Uint64{}}
	}
	return slog.New(h), nil
}

func openWriter(opts Options) (io.Writer, error) {
	switch strings.ToLower(opts.Output) {
	case "", "stdout":
		return os.Stdout, nil
	case "stderr":
		return os.Stderr, nil
	case "file":
		if opts.File == "" {
			return nil, &ConfigError{Field: "file", Msg: "output=file 时必须指定文件路径"}
		}
		maxSize := int64(opts.MaxFileSizeMB) << 20
		if maxSize <= 0 {
			maxSize = 100 << 20
		}
		maxBackups := opts.MaxBackups
		if maxBackups <= 0 {
			maxBackups = 5
		}
		w, err := NewRotateWriter(opts.File, maxSize, maxBackups)
		if err != nil {
			return nil, err
		}
		return w, nil
	default:
		return nil, &ConfigError{Field: "output", Msg: "只能是 stdout / stderr / file"}
	}
}

// ConfigError 表示日志配置本身不合法。
type ConfigError struct {
	Field string
	Msg   string
}

func (e *ConfigError) Error() string {
	return "logx: " + e.Field + ": " + e.Msg
}

// ---------- 全局默认 logger ----------

var defaultLogger atomic.Pointer[slog.Logger]

func init() {
	defaultLogger.Store(slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo})))
}

// SetDefault 设置全局默认 logger。应在进程启动早期调用一次。
func SetDefault(l *slog.Logger) {
	if l != nil {
		defaultLogger.Store(l)
	}
}

// Default 返回当前全局默认 logger。
func Default() *slog.Logger { return defaultLogger.Load() }

// ---------- trace_id 关联 ----------

type traceIDKey struct{}

// ContextWithTraceID 把 trace_id 放进 context。
func ContextWithTraceID(ctx context.Context, traceID string) context.Context {
	if traceID == "" {
		return ctx
	}
	return context.WithValue(ctx, traceIDKey{}, traceID)
}

// TraceID 从 context 取出 trace_id，没有则返回空串。
func TraceID(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	if v, ok := ctx.Value(traceIDKey{}).(string); ok {
		return v
	}
	return ""
}

// Ctx 返回带 trace_id 属性的 logger。
//
//	log := logx.Ctx(ctx)
//	log.Info("发送消息", "cid", cid)
//
// 没有 trace_id 时等价于 Default()。
func Ctx(ctx context.Context) *slog.Logger {
	base := Default()
	id := TraceID(ctx)
	if id == "" {
		return base
	}
	return base.With("trace_id", id)
}

// ---------- 采样 ----------

// sampleHandler 对 Debug 级别按 1/every 比例采样，其余级别全量通过。
// 用途：debug 日志在生产开启时量可能非常大（每帧都记），采样保住排查能力
// 又不拖垮磁盘。
type sampleHandler struct {
	next  slog.Handler
	every uint64
	n     *atomic.Uint64
}

func (h *sampleHandler) Enabled(ctx context.Context, level slog.Level) bool {
	if level >= slog.LevelInfo {
		return h.next.Enabled(ctx, level)
	}
	return h.n.Add(1)%h.every == 1 && h.next.Enabled(ctx, level)
}

func (h *sampleHandler) Handle(ctx context.Context, r slog.Record) error {
	return h.next.Handle(ctx, r)
}

// WithAttrs/WithGroup 共享同一个采样计数器：
// slog 允许并发调用这些方法，复制 atomic 值会触发 vet 的 copylocks。
func (h *sampleHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return &sampleHandler{next: h.next.WithAttrs(attrs), every: h.every, n: h.n}
}

func (h *sampleHandler) WithGroup(name string) slog.Handler {
	return &sampleHandler{next: h.next.WithGroup(name), every: h.every, n: h.n}
}
