// Package logx 提供结构化日志。
//
// P0 阶段只做基础封装：JSON 输出到 stdout，支持级别配置。
// P1-5 会在此基础上补充 trace_id 关联、采样、文件轮转。
package logx

import (
	"io"
	"log/slog"
	"os"
	"strings"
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
	Output string // stdout（默认）/ stderr
	Source bool   // 是否输出调用位置，默认关闭（性能考虑）
}

// New 根据配置创建 logger。
func New(opts Options) *slog.Logger {
	level := ParseLevel(string(opts.Level))

	var w io.Writer = os.Stdout
	if strings.EqualFold(opts.Output, "stderr") {
		w = os.Stderr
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
	return slog.New(h)
}
