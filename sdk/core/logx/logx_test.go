package logx

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type uploadRecord struct {
	name string
	data string
}

type fakeUploader struct {
	records []uploadRecord
	err     error
}

func (u *fakeUploader) Upload(_ context.Context, name string, data []byte) error {
	if u.err != nil {
		return u.err
	}
	u.records = append(u.records, uploadRecord{name: name, data: string(data)})
	return nil
}

func TestLevelsRolloverAndUpload(t *testing.T) {
	now := time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	l, err := New(Options{DataDir: dir, Level: 0, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.Debug(context.Background(), "debug", "key", "value"); err != nil {
		t.Fatal(err)
	}
	if err := l.SetLevel(2); err != nil {
		t.Fatal(err)
	}
	if l.Level() != 2 {
		t.Fatalf("Level = %d", l.Level())
	}
	if err := l.Debug(context.Background(), "hidden"); err != nil {
		t.Fatal(err)
	}
	if err := l.Info(context.Background(), "hidden-info"); err != nil {
		t.Fatal(err)
	}
	if err := l.Error(context.Background(), "visible"); err != nil {
		t.Fatal(err)
	}
	now = now.AddDate(0, 0, 1)
	if err := l.Warn(context.Background(), "next-day"); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	if err := l.Info(context.Background(), "closed"); err == nil {
		t.Fatal("关闭后写入应报错")
	}

	uploader := &fakeUploader{}
	if err := l.Upload(context.Background(), uploader); err != nil {
		t.Fatal(err)
	}
	if len(uploader.records) != 2 || uploader.records[0].name != "sdk-2026-12-23.log" || uploader.records[1].name != "sdk-2026-12-24.log" {
		t.Fatalf("上传顺序 = %+v", uploader.records)
	}
	var first map[string]any
	if err := json.Unmarshal([]byte(strings.Split(strings.TrimSpace(uploader.records[0].data), "\n")[0]), &first); err != nil {
		t.Fatal(err)
	}
	if first["msg"] != "debug" || first["key"] != "value" || first["level"] != "DEBUG" {
		t.Fatalf("首条日志 = %+v", first)
	}
	var last map[string]any
	if err := json.Unmarshal([]byte(strings.Split(strings.TrimSpace(uploader.records[1].data), "\n")[0]), &last); err != nil {
		t.Fatal(err)
	}
	if last["msg"] != "next-day" || last["level"] != "WARN" {
		t.Fatalf("次日日志 = %+v", last)
	}
}

func TestRetentionAndUploadError(t *testing.T) {
	now := time.Date(2026, 12, 23, 0, 0, 0, 0, time.UTC)
	dir := t.TempDir()
	logDir := filepath.Join(dir, "logs")
	if err := os.MkdirAll(logDir, 0o750); err != nil {
		t.Fatal(err)
	}
	oldPath := filepath.Join(logDir, "sdk-2000-01-01.log")
	if err := os.WriteFile(oldPath, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	recentPath := filepath.Join(logDir, "sdk-2026-12-20.log")
	if err := os.WriteFile(recentPath, []byte("recent"), 0o600); err != nil {
		t.Fatal(err)
	}
	l, err := New(Options{DataDir: dir, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(oldPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("旧日志未清理: %v", err)
	}
	uploader := &fakeUploader{err: errors.New("upload failed")}
	if err := l.Upload(context.Background(), uploader); err == nil {
		t.Fatal("上传错误应返回")
	}
	if err := l.Upload(context.Background(), nil); err == nil {
		t.Fatal("nil Uploader 应报错")
	}
}

func TestValidation(t *testing.T) {
	if _, err := New(Options{}); err == nil {
		t.Fatal("空 DataDir 应报错")
	}
	l, err := New(Options{DataDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if err := l.SetLevel(4); err == nil {
		t.Fatal("非法级别应报错")
	}
	var nilLogger *Logger
	if err := nilLogger.Info(nil, "x"); err == nil {
		t.Fatal("nil Logger 应报错")
	}
	if err := nilLogger.Upload(nil, &fakeUploader{}); err == nil {
		t.Fatal("nil Upload 应报错")
	}
	if err := nilLogger.Close(); err != nil {
		t.Fatal(err)
	}
}
