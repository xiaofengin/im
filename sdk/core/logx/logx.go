// Package logx 提供按天滚动、级别控制和批量上传的 SDK 本地日志。
package logx

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

const logRetentionDays = 7

// Uploader 由业务层实现日志上传。
type Uploader interface {
	Upload(ctx context.Context, name string, data []byte) error
}

// Options 配置日志目录、级别和时钟。
type Options struct {
	DataDir string
	Level   int
	Now     func() time.Time
}

// Logger 是并发安全的本地日志器。
type Logger struct {
	mu     sync.Mutex
	dir    string
	now    func() time.Time
	level  *slog.LevelVar
	file   *os.File
	day    string
	logger *slog.Logger
	closed bool
}

// New 创建日志器并清理超过 7 天的日志。
func New(opts Options) (*Logger, error) {
	if opts.DataDir == "" {
		return nil, errors.New("logx: DataDir 不能为空")
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	dir := filepath.Join(opts.DataDir, "logs")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("logx: 创建日志目录: %w", err)
	}
	l := &Logger{dir: dir, now: opts.Now, level: new(slog.LevelVar)}
	if err := l.SetLevel(opts.Level); err != nil {
		return nil, err
	}
	if err := l.cleanup(); err != nil {
		return nil, err
	}
	return l, nil
}

// SetLevel 设置级别：0=Debug 1=Info 2=Warn 3=Error。
func (l *Logger) SetLevel(level int) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if level < 0 || level > 3 {
		return errors.New("logx: 非法日志级别")
	}
	l.level.Set(slog.Level(level*4 - 4))
	return nil
}

// Level 返回当前级别。
func (l *Logger) Level() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return int(l.level.Level()/4 + 1)
}

// Debug 写 Debug 日志。
func (l *Logger) Debug(ctx context.Context, msg string, args ...any) error {
	return l.log(ctx, slog.LevelDebug, msg, args...)
}

// Info 写 Info 日志。
func (l *Logger) Info(ctx context.Context, msg string, args ...any) error {
	return l.log(ctx, slog.LevelInfo, msg, args...)
}

// Warn 写 Warn 日志。
func (l *Logger) Warn(ctx context.Context, msg string, args ...any) error {
	return l.log(ctx, slog.LevelWarn, msg, args...)
}

// Error 写 Error 日志。
func (l *Logger) Error(ctx context.Context, msg string, args ...any) error {
	return l.log(ctx, slog.LevelError, msg, args...)
}

func (l *Logger) log(ctx context.Context, level slog.Level, msg string, args ...any) error {
	if l == nil {
		return errors.New("logx: Logger 未初始化")
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return errors.New("logx: Logger 已关闭")
	}
	if level < l.level.Level() {
		return nil
	}
	if err := l.rotateLocked(); err != nil {
		return err
	}
	l.logger.Log(ctx, level, msg, args...)
	return nil
}

func (l *Logger) rotateLocked() error {
	day := l.now().Format("2006-01-02")
	if l.file != nil && l.day == day {
		return nil
	}
	if l.file != nil {
		_ = l.file.Close()
	}
	path := filepath.Join(l.dir, "sdk-"+day+".log")
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("logx: 打开日志文件: %w", err)
	}
	l.file, l.day = file, day
	l.logger = slog.New(slog.NewJSONHandler(file, &slog.HandlerOptions{Level: l.level}))
	return l.cleanup()
}

func (l *Logger) cleanup() error {
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		return fmt.Errorf("logx: 读取日志目录: %w", err)
	}
	threshold := l.now().AddDate(0, 0, -logRetentionDays)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), "sdk-") || !strings.HasSuffix(entry.Name(), ".log") {
			continue
		}
		day, err := time.Parse("2006-01-02", strings.TrimSuffix(strings.TrimPrefix(entry.Name(), "sdk-"), ".log"))
		if err == nil && day.Before(threshold) {
			if err := os.Remove(filepath.Join(l.dir, entry.Name())); err != nil {
				return fmt.Errorf("logx: 清理旧日志: %w", err)
			}
		}
	}
	return nil
}

// Upload 按日期顺序上传全部日志文件。
func (l *Logger) Upload(ctx context.Context, uploader Uploader) error {
	if l == nil {
		return errors.New("logx: Logger 未初始化")
	}
	if uploader == nil {
		return errors.New("logx: Uploader 不能为 nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	l.mu.Lock()
	paths, err := l.logFilesLocked()
	l.mu.Unlock()
	if err != nil {
		return err
	}
	for _, path := range paths {
		data, err := os.ReadFile(path)
		if err != nil {
			return fmt.Errorf("logx: 读取日志 %s: %w", path, err)
		}
		if err := uploader.Upload(ctx, filepath.Base(path), data); err != nil {
			return fmt.Errorf("logx: 上传日志 %s: %w", path, err)
		}
	}
	return nil
}

func (l *Logger) logFilesLocked() ([]string, error) {
	entries, err := os.ReadDir(l.dir)
	if err != nil {
		return nil, err
	}
	var paths []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasPrefix(entry.Name(), "sdk-") && strings.HasSuffix(entry.Name(), ".log") {
			paths = append(paths, filepath.Join(l.dir, entry.Name()))
		}
	}
	sort.Strings(paths)
	return paths, nil
}

// Close 关闭当前日志文件，可重复调用。
func (l *Logger) Close() error {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed {
		return nil
	}
	l.closed = true
	if l.file != nil {
		return l.file.Close()
	}
	return nil
}
