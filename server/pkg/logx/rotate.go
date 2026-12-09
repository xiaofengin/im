package logx

import (
	"fmt"
	"os"
	"sync"
)

// RotateWriter 是按大小轮转的日志文件写入器。
//
// 当前文件写满 maxSize 字节后关闭并改名为 name.1，原 name.1 → name.2，
// 依此类推，最多保留 maxBackups 个历史文件（name.1 … name.N），
// 更老的直接删除。轮转出错时保留原文件继续写，不让日志丢失。
//
// 这不是精确切割：一条日志可能横跨边界，轮转发生在「写入后大小超限时」。
type RotateWriter struct {
	mu        sync.Mutex
	path      string
	file      *os.File
	size      int64
	maxSize   int64
	maxBackup int
}

// NewRotateWriter 打开（或创建）日志文件。
func NewRotateWriter(path string, maxSize int64, maxBackups int) (*RotateWriter, error) {
	if maxSize <= 0 {
		return nil, &ConfigError{Field: "max_file_size", Msg: "必须大于 0"}
	}
	if maxBackups < 0 {
		return nil, &ConfigError{Field: "max_backups", Msg: "不能为负"}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, fmt.Errorf("logx: 打开日志文件 %s: %w", path, err)
	}
	st, err := f.Stat()
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("logx: 统计日志文件 %s: %w", path, err)
	}
	return &RotateWriter{
		path:      path,
		file:      f,
		size:      st.Size(),
		maxSize:   maxSize,
		maxBackup: maxBackups,
	}, nil
}

// Write 实现 io.Writer。
func (w *RotateWriter) Write(p []byte) (int, error) {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.size+int64(len(p)) > w.maxSize && w.size > 0 {
		if err := w.rotate(); err != nil {
			// 轮转失败仍写当前文件：宁可文件变大也不能丢日志。
			fmt.Fprintf(os.Stderr, "logx: 轮转 %s 失败: %v\n", w.path, err)
		}
	}
	n, err := w.file.Write(p)
	w.size += int64(n)
	return n, err
}

// Close 关闭当前文件。已轮转出的历史文件不受影响。
func (w *RotateWriter) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.file == nil {
		return nil
	}
	err := w.file.Close()
	w.file = nil
	return err
}

// Size 返回当前文件已写字节数，测试与监控用。
func (w *RotateWriter) Size() int64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.size
}

// rotate 把当前文件移入历史序列并打开新文件。调用方持有锁。
func (w *RotateWriter) rotate() error {
	if err := w.file.Close(); err != nil {
		return err
	}

	// 最老的历史文件直接删除。
	oldest := backupName(w.path, w.maxBackup)
	if _, err := os.Stat(oldest); err == nil {
		if err := os.Remove(oldest); err != nil {
			return fmt.Errorf("删除 %s: %w", oldest, err)
		}
	}
	// name.N → name.N+1（从老到新，避免互相覆盖）。
	for i := w.maxBackup - 1; i >= 1; i-- {
		from := backupName(w.path, i)
		to := backupName(w.path, i+1)
		if _, err := os.Stat(from); err == nil {
			if err := os.Rename(from, to); err != nil {
				return fmt.Errorf("重命名 %s → %s: %w", from, to, err)
			}
		}
	}
	if err := os.Rename(w.path, backupName(w.path, 1)); err != nil {
		return fmt.Errorf("重命名 %s → %s: %w", w.path, backupName(w.path, 1), err)
	}

	f, err := os.OpenFile(w.path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("创建 %s: %w", w.path, err)
	}
	w.file = f
	w.size = 0
	return nil
}

func backupName(path string, i int) string {
	return fmt.Sprintf("%s.%d", path, i)
}
