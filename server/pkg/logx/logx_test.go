package logx_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/xiaofeng/im/server/pkg/logx"
)

func TestParseLevel(t *testing.T) {
	cases := map[string]slog.Level{
		"debug": slog.LevelDebug, "DEBUG": slog.LevelDebug,
		"info": slog.LevelInfo, "": slog.LevelInfo,
		"warn": slog.LevelWarn, "error": slog.LevelError,
		"乱写": slog.LevelInfo,
	}
	for in, want := range cases {
		if got := logx.ParseLevel(in); got != want {
			t.Errorf("ParseLevel(%q) = %v, want %v", in, got, want)
		}
	}
}

func TestNewInvalidOutput(t *testing.T) {
	_, err := logx.New(logx.Options{Output: "syslog"})
	var cfgErr *logx.ConfigError
	if !errors.As(err, &cfgErr) {
		t.Fatalf("err = %v, want *ConfigError", err)
	}
}

func TestNewFileWithoutPath(t *testing.T) {
	_, err := logx.New(logx.Options{Output: "file"})
	var cfgErr *logx.ConfigError
	if !errors.As(err, &cfgErr) {
		t.Fatalf("err = %v, want *ConfigError", err)
	}
}

// 采样：debug 每 N 条写 1 条，info 及以上不受采样影响。
func TestSampling(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sample.log")
	l, err := logx.New(logx.Options{
		Level: logx.LevelDebug, Output: "file", File: path, SampleEvery: 10,
	})
	if err != nil {
		t.Fatal(err)
	}
	for range 100 {
		l.Debug("noise")
		l.Info("important")
	}

	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	var debug, info int
	for _, line := range lines {
		if strings.Contains(line, `"level":"DEBUG"`) {
			debug++
		}
		if strings.Contains(line, `"level":"INFO"`) {
			info++
		}
	}
	if debug != 10 {
		t.Errorf("debug 采样后 = %d 条, want 10", debug)
	}
	// 100 条 info。
	if info != 100 {
		t.Errorf("info = %d 条, want 100（采样不应影响 info）", info)
	}
}

func TestTraceIDContext(t *testing.T) {
	ctx := context.Background()
	if got := logx.TraceID(ctx); got != "" {
		t.Errorf("空 context 的 trace_id = %q, want 空", got)
	}

	ctx = logx.ContextWithTraceID(ctx, "abc123")
	if got := logx.TraceID(ctx); got != "abc123" {
		t.Errorf("trace_id = %q, want abc123", got)
	}
	// 空 id 不应覆盖已有值。
	if logx.TraceID(logx.ContextWithTraceID(ctx, "")) != "abc123" {
		t.Error("空 id 覆盖了已有 trace_id")
	}
}

// Ctx 输出的日志必须带 trace_id 字段；没有时与默认 logger 等价。
func TestCtxLoggerAddsTraceID(t *testing.T) {
	var buf bytes.Buffer
	logx.SetDefault(slog.New(slog.NewJSONHandler(&buf, nil)))

	ctx := logx.ContextWithTraceID(context.Background(), "t-1")
	logx.Ctx(ctx).Info("test")
	logx.Ctx(context.Background()).Info("no-trace")

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("输出 %d 行", len(lines))
	}
	var withTrace, without map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &withTrace); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(lines[1]), &without); err != nil {
		t.Fatal(err)
	}
	if withTrace["trace_id"] != "t-1" {
		t.Errorf("第一条日志缺 trace_id: %v", withTrace)
	}
	if _, ok := without["trace_id"]; ok {
		t.Errorf("第二条日志不应有 trace_id: %v", without)
	}
}

func TestSetDefaultNilIgnored(t *testing.T) {
	before := logx.Default()
	logx.SetDefault(nil)
	if logx.Default() != before {
		t.Error("SetDefault(nil) 不应改变默认 logger")
	}
}

func TestTextFormat(t *testing.T) {
	l, err := logx.New(logx.Options{Format: "text", Output: "stderr"})
	if err != nil {
		t.Fatal(err)
	}
	l.Info("ok")
}
