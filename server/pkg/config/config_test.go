package config_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	pconfig "github.com/xiaofeng/im/server/pkg/config"
)

type testConfig struct {
	Level string `json:"level"`
	Conns int    `json:"conns"`
}

func defaults() *testConfig { return &testConfig{Level: "info", Conns: 10} }

func writeFile(t *testing.T, content string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "config.json")
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestNewStoreEmptyPath(t *testing.T) {
	if _, err := pconfig.NewStore[testConfig]("", defaults()); !errors.Is(err, pconfig.ErrNoPath) {
		t.Fatalf("err = %v, want ErrNoPath", err)
	}
}

func TestLoadAndDefaults(t *testing.T) {
	path := writeFile(t, `{"level": "debug"}`)
	s, err := pconfig.NewStore(path, defaults())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	cfg := s.Get()
	if cfg.Level != "debug" {
		t.Errorf("level = %q, want debug", cfg.Level)
	}
	// 文件中未出现的字段保留默认值。
	if cfg.Conns != 10 {
		t.Errorf("conns = %d, want 10", cfg.Conns)
	}
}

func TestDefaultsNotMutated(t *testing.T) {
	path := writeFile(t, `{"level": "debug"}`)
	d := defaults()
	s, err := pconfig.NewStore(path, d)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	s.Reload()
	if d.Level != "info" {
		t.Errorf("调用方持有的 defaults 被污染: level = %q", d.Level)
	}
}

func TestReloadAppliesChange(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"conns": 1}`), 0o600); err != nil {
		t.Fatal(err)
	}

	s, err := pconfig.NewStore(path, defaults())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := os.WriteFile(path, []byte(`{"conns": 99}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Reload(); err != nil {
		t.Fatalf("Reload: %v", err)
	}
	if got := s.Get().Conns; got != 99 {
		t.Errorf("conns = %d, want 99", got)
	}
}

// 校验失败的 Reload 不改变当前配置。
func TestReloadKeepsOldOnValidationError(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	if err := os.WriteFile(path, []byte(`{"conns": 1}`), 0o600); err != nil {
		t.Fatal(err)
	}

	s, err := pconfig.NewStore(path, defaults(),
		pconfig.WithValidate(func(c *testConfig) error {
			if c.Conns < 0 {
				return errors.New("conns 不能为负")
			}
			return nil
		}))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := os.WriteFile(path, []byte(`{"conns": -5}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Reload(); err == nil {
		t.Fatal("非法配置应导致 Reload 失败")
	}
	if got := s.Get().Conns; got != 1 {
		t.Errorf("校验失败后当前配置应变回旧值，实际 conns = %d", got)
	}
}

func TestReloadMissingFile(t *testing.T) {
	path := writeFile(t, `{}`)
	s, err := pconfig.NewStore(path, defaults())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	if err := s.Reload(); err == nil {
		t.Fatal("文件缺失时 Reload 应报错")
	}
}

// OnChange 回调收到 (old, new)，且 panic 的回调不影响其他订阅者。
func TestOnChange(t *testing.T) {
	path := writeFile(t, `{"conns": 1}`)
	s, err := pconfig.NewStore(path, defaults())
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	var oldVal, newVal atomic.Int64
	s.OnChange(func(old, next *testConfig) { oldVal.Store(int64(old.Conns)) })
	s.OnChange(func(old, next *testConfig) { panic("坏回调") })
	s.OnChange(func(old, next *testConfig) { newVal.Store(int64(next.Conns)) })

	if err := os.WriteFile(path, []byte(`{"conns": 7}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Reload(); err != nil {
		t.Fatal(err)
	}

	if got := oldVal.Load(); got != 1 {
		t.Errorf("回调收到的 old = %d, want 1", got)
	}
	if got := newVal.Load(); got != 7 {
		t.Errorf("回调收到的 new = %d, want 7", got)
	}
}

// Watch 感知文件变化并自动 Reload（含去抖）。
// 注意：fsnotify 的目录订阅生效前发生的写事件会丢失（内核限制），
// 这里循环重写直到变更被感知，模拟生产中长期运行的 watcher。
func TestWatchReloadsOnChange(t *testing.T) {
	path := writeFile(t, `{"conns": 1}`)
	s, err := pconfig.NewStore(path, defaults(), pconfig.WithDebounce[testConfig](50*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	changed := make(chan *testConfig, 1)
	s.OnChange(func(_, next *testConfig) { changed <- next })

	ctx := t.Context()
	go func() { _ = s.Watch(ctx) }()

	content := []byte(`{"conns": 42}`)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		select {
		case cfg := <-changed:
			if cfg.Conns != 42 {
				t.Errorf("热更新后 conns = %d, want 42", cfg.Conns)
			}
			return
		case <-time.After(100 * time.Millisecond):
		}
	}
	t.Fatal("Watch 未在超时内感知文件变化")
}

// Watch 期间文件内容暂时非法（例如编辑器截断保存）不应杀死 watcher。
func TestWatchSurvivesBrokenContent(t *testing.T) {
	path := writeFile(t, `{"conns": 1}`)
	s, err := pconfig.NewStore(path, defaults(), pconfig.WithDebounce[testConfig](30*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	ctx := t.Context()
	go func() { _ = s.Watch(ctx) }()

	// 先写一段非法 JSON。
	if err := os.WriteFile(path, []byte(`{"conns": `), 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)

	// 再写成合法内容，watcher 应能恢复。
	content := []byte(`{"conns": 3}`)
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if err := os.WriteFile(path, content, 0o600); err != nil {
			t.Fatal(err)
		}
		if s.Get().Conns == 3 {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("非法内容之后 watcher 没有恢复")
}

func TestCloseIdempotent(t *testing.T) {
	path := writeFile(t, `{}`)
	s, _ := pconfig.NewStore(path, defaults())
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if got := s.Get(); got == nil {
		t.Error("Close 后 Get 应仍返回最后一份配置")
	}
}

func TestPathAndWithLogger(t *testing.T) {
	path := writeFile(t, `{}`)
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	s, err := pconfig.NewStore(path, defaults(), pconfig.WithLogger[testConfig](quiet))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.Path() != path {
		t.Errorf("Path() = %q, want %q", s.Path(), path)
	}
}

func TestOnChangeAfterCloseIgnored(t *testing.T) {
	path := writeFile(t, `{}`)
	s, _ := pconfig.NewStore(path, defaults())
	s.Close()

	called := false
	s.OnChange(func(_, _ *testConfig) { called = true })
	if err := s.Reload(); err != nil {
		t.Fatal(err)
	}
	if called {
		t.Error("Close 后注册的回调不应被调用")
	}
}

func TestWatchUnwatchOnClose(t *testing.T) {
	path := writeFile(t, `{"conns": 1}`)
	s, err := pconfig.NewStore(path, defaults(), pconfig.WithDebounce[testConfig](20*time.Millisecond))
	if err != nil {
		t.Fatal(err)
	}

	done := make(chan error, 1)
	go func() { done <- s.Watch(t.Context()) }()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("Close 后 Watch 未退出")
	}
}

// 去抖窗口内 ctx 取消：不会触发 Reload，也不应 panic。
func TestWatchCancelDuringDebounce(t *testing.T) {
	path := writeFile(t, `{"conns": 1}`)
	s, err := pconfig.NewStore(path, defaults(), pconfig.WithDebounce[testConfig](2*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	ctx, cancel := context.WithCancel(context.Background())
	go func() { _ = s.Watch(ctx) }()

	// 触发一次事件后立即取消：scheduleReload 应走 ctx.Done 分支。
	if err := os.WriteFile(path, []byte(`{"conns": 2}`), 0o600); err != nil {
		t.Fatal(err)
	}
	time.Sleep(100 * time.Millisecond)
	cancel()
	time.Sleep(100 * time.Millisecond)

	if got := s.Get().Conns; got != 1 {
		t.Errorf("取消后不应发生 Reload, conns = %d", got)
	}
}

// 默认值的类型无法 JSON 往返时，NewStore 应在启动期就失败而不是带病运行。
func TestNewStoreCloneFailure(t *testing.T) {
	type bad struct {
		Fn func() `json:"fn"`
	}
	path := writeFile(t, `{}`)
	if _, err := pconfig.NewStore(path, &bad{}); err == nil {
		t.Fatal("不可克隆的默认值应导致 NewStore 失败")
	}
}
