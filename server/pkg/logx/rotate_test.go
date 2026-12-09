package logx_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/xiaofeng/im/server/pkg/logx"
)

func TestRotateWriterBasic(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	w, err := logx.NewRotateWriter(path, 64, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	if _, err := w.Write([]byte("hello")); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "hello" {
		t.Errorf("内容 = %q", data)
	}
}

// 写满上限后轮转：当前文件清空，旧内容进 .1，再满进 .2，最老的被丢弃。
func TestRotateWriterRotation(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.log")
	w, err := logx.NewRotateWriter(path, 10, 2)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()

	write := func(s string) {
		t.Helper()
		if _, err := w.Write([]byte(s)); err != nil {
			t.Fatal(err)
		}
	}

	write("aaaaaaaaaa") // 10 字节，达到上限
	if got := w.Size(); got != 10 {
		t.Fatalf("size = %d, want 10", got)
	}
	write("b")          // 超限 → 轮转后写入
	write("cccccccccc") // 再达上限
	write("d")          // 再轮转

	if data, _ := os.ReadFile(path); string(data) != "d" {
		t.Errorf("当前文件 = %q, want \"d\"", data)
	}
	if data, _ := os.ReadFile(path + ".1"); string(data) != "cccccccccc" {
		t.Errorf(".1 = %q, want 轮转前的 c...", data)
	}
	if data, _ := os.ReadFile(path + ".2"); string(data) != "b" {
		t.Errorf(".2 = %q, want \"b\"", data)
	}
	// 最多保留 maxBackups 个历史文件。
	if _, err := os.Stat(path + ".3"); !os.IsNotExist(err) {
		t.Error("不应存在 .3")
	}
}

// 新 writer 追加已有文件，大小从文件实际大小继续算。
func TestRotateWriterResumeSize(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "app.log")
	if err := os.WriteFile(path, []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}

	w, err := logx.NewRotateWriter(path, 10, 1)
	if err != nil {
		t.Fatal(err)
	}
	defer w.Close()
	if got := w.Size(); got != 10 {
		t.Fatalf("初始 size = %d, want 10", got)
	}
	if _, err := w.Write([]byte("x")); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path + ".1"); string(data) != "0123456789" {
		t.Errorf("恢复后首次写入触发轮转，.1 = %q", data)
	}
}

func TestRotateWriterCloseTwice(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	w, err := logx.NewRotateWriter(path, 10, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Errorf("重复 Close: %v", err)
	}
}

func TestRotateWriterBadDir(t *testing.T) {
	_, err := logx.NewRotateWriter("/nonexistent-dir-xyz/app.log", 10, 1)
	if err == nil {
		t.Fatal("不存在的目录应报错")
	}
}

func TestRotateWriterInvalidConfig(t *testing.T) {
	path := filepath.Join(t.TempDir(), "app.log")
	if _, err := logx.NewRotateWriter(path, 0, 1); err == nil {
		t.Error("maxSize=0 应报错")
	}
	if _, err := logx.NewRotateWriter(path, 10, -1); err == nil {
		t.Error("maxBackups<0 应报错")
	}
}
