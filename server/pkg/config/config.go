// Package config 提供配置文件加载与热更新。
//
// 设计要点：
//
//  1. Store[T] 是泛型容器：当前配置通过原子指针持有，读取永远无锁；
//     文件变化后先完整解析 + 校验，全部通过才交换，校验失败保留旧值。
//  2. 文件加载用 koanf（JSON），随后做一次 JSON 往返（marshal→unmarshal）
//     进目标结构体，这样目标类型自己定义的 UnmarshalJSON（例如
//     internal/config 的 Duration）可以原样生效，不需要额外的解码钩子。
//  3. 热更新基于 fsnotify，触发后做 300ms 去抖（编辑器保存常产生多个事件），
//     再重新加载。订阅者通过 OnChange 收到 (old, new)。
//     注意：fsnotify 可能丢失事件（订阅生效前的写、部分平台的内核限制），
//     丢失一次只意味着本次改动不生效，配置仍是某次完整加载的快照；
//     需要更强保证的调用方可以周期调用 Reload() 做对账。
//  4. 什么字段允许热更新由使用方决定：本包只保证「读到的是某次完整加载
//     的快照」，不会读到半个新配置。内部/config 的 Validate 决定哪些改动
//     合法（例如 DSN 变更将被拒绝），不合法的改动不会生效。
//
// 用法见 internal/config 的封装。
package config

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	jsonparser "github.com/knadh/koanf/parsers/json"
	"github.com/knadh/koanf/providers/file"
	"github.com/knadh/koanf/v2"
)

// ErrNoPath 表示没有配置文件路径却要求加载。
var ErrNoPath = errors.New("config: 配置文件路径为空")

// ErrClosed 表示 Store 已关闭。
var ErrClosed = errors.New("config: Store 已关闭")

// Option 配置 Store。
type Option[T any] func(*Store[T])

// WithValidate 指定每次加载后的校验函数，返回错误则本次加载不生效。
func WithValidate[T any](fn func(*T) error) Option[T] {
	return func(s *Store[T]) { s.validate = fn }
}

// WithPostProcess 指定解析后、校验前调用的函数，用于注入环境变量覆盖等非文件来源。
// 与 WithValidate 一样，每次热加载都会执行。
func WithPostProcess[T any](fn func(*T)) Option[T] {
	return func(s *Store[T]) { s.postProcess = fn }
}

// WithLogger 指定日志器。
func WithLogger[T any](l *slog.Logger) Option[T] {
	return func(s *Store[T]) {
		if l != nil {
			s.log = l
		}
	}
}

// WithDebounce 指定文件变化的去抖窗口，默认 300ms。
func WithDebounce[T any](d time.Duration) Option[T] {
	return func(s *Store[T]) {
		if d > 0 {
			s.debounce = d
		}
	}
}

// Store 持有当前生效的配置并提供热更新。
//
// Get 返回的指针是某次加载的不可变快照；不要修改它。
type Store[T any] struct {
	path        string
	validate    func(*T) error
	postProcess func(*T)
	log         *slog.Logger
	debounce    time.Duration

	current atomic.Pointer[T]

	mu        sync.Mutex
	onChange  []func(old, new *T)
	closed    bool
	closeCh   chan struct{}
	closeOnce sync.Once
}

// NewStore 创建 Store 并立即加载一次。path 为空时返回 ErrNoPath。
//
// defaults 会被复制（JSON 往返），加载结果基于 defaults 做覆盖，
// 因此文件中未出现的字段保留默认值。
func NewStore[T any](path string, defaults *T, opts ...Option[T]) (*Store[T], error) {
	if path == "" {
		return nil, ErrNoPath
	}

	s := &Store[T]{
		path:     path,
		log:      slog.Default(),
		debounce: 300 * time.Millisecond,
		closeCh:  make(chan struct{}),
	}
	for _, opt := range opts {
		opt(s)
	}

	// 复制默认值，避免调用方持有的 defaults 被后续加载污染。
	base, err := clone(defaults)
	if err != nil {
		return nil, fmt.Errorf("config: 复制默认配置: %w", err)
	}

	cfg, err := s.loadFrom(base)
	if err != nil {
		return nil, err
	}
	s.current.Store(cfg)
	return s, nil
}

// Path 返回配置文件路径。
func (s *Store[T]) Path() string { return s.path }

// Get 返回当前生效的配置快照。并发安全且无锁。
func (s *Store[T]) Get() *T { return s.current.Load() }

// OnChange 注册配置变更回调。回调在 watcher goroutine 中执行，
// 必须快速返回；重活应交给自己的 goroutine。
// 重复调用可注册多个回调。
func (s *Store[T]) OnChange(fn func(old, new *T)) {
	if fn == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.onChange = append(s.onChange, fn)
}

// Reload 立即从文件重新加载。校验失败返回错误且当前配置不变。
func (s *Store[T]) Reload() error {
	next, err := s.loadFrom(cloneOf(s.current.Load()))
	if err != nil {
		return err
	}
	old := s.current.Swap(next)
	s.notify(old, next)
	return nil
}

// Watch 监听配置文件变化并自动 Reload，直到 ctx 取消或 Close。
// 通常以 goroutine 启动；文件暂时读不到（被编辑器截断等）只记日志，
// 不会杀死进程——服务继续用旧配置运行。
func (s *Store[T]) Watch(ctx context.Context) error {
	f := file.Provider(s.path)
	if err := f.Watch(func(_ any, err error) {
		if err != nil {
			s.log.Warn("配置文件监听出错", "path", s.path, "err", err)
			return
		}
		s.scheduleReload(ctx)
	}); err != nil {
		return fmt.Errorf("config: 监听 %s: %w", s.path, err)
	}
	defer f.Unwatch()

	s.log.Info("配置热更新已开启", "path", s.path, "debounce", s.debounce)

	select {
	case <-ctx.Done():
		return nil
	case <-s.closeCh:
		return nil
	}
}

// Close 停止监听。可重复调用。
func (s *Store[T]) Close() error {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.mu.Unlock()
		close(s.closeCh)
	})
	return nil
}

// scheduleReload 去抖后执行一次 Reload。
func (s *Store[T]) scheduleReload(ctx context.Context) {
	timer := time.NewTimer(s.debounce)
	defer timer.Stop()
	select {
	case <-timer.C:
	case <-ctx.Done():
		return
	case <-s.closeCh:
		return
	}
	if err := s.Reload(); err != nil {
		s.log.Warn("配置热更新失败，继续使用旧配置", "path", s.path, "err", err)
	}
}

func (s *Store[T]) notify(old, next *T) {
	s.mu.Lock()
	callbacks := make([]func(old, new *T), len(s.onChange))
	copy(callbacks, s.onChange)
	s.mu.Unlock()
	for _, fn := range callbacks {
		func() {
			defer func() {
				if r := recover(); r != nil {
					s.log.Error("配置变更回调 panic", "panic", r)
				}
			}()
			fn(old, next)
		}()
	}
}

// loadFrom 基于 base 加载文件并解析。
func (s *Store[T]) loadFrom(base *T) (*T, error) {
	k := koanf.New(".")
	if err := k.Load(file.Provider(s.path), jsonparser.Parser()); err != nil {
		return nil, fmt.Errorf("config: 读取 %s: %w", s.path, err)
	}

	// JSON 往返：koanf 给我们 map，目标结构体自己负责类型解析
	// （包括自定义 UnmarshalJSON，如 Duration）。
	raw, err := json.Marshal(k.Raw())
	if err != nil {
		return nil, fmt.Errorf("config: 序列化 %s: %w", s.path, err)
	}
	next, err := clone(base)
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, next); err != nil {
		return nil, fmt.Errorf("config: 解析 %s: %w", s.path, err)
	}

	if s.postProcess != nil {
		s.postProcess(next)
	}

	if s.validate != nil {
		if err := s.validate(next); err != nil {
			return nil, fmt.Errorf("config: 校验 %s: %w", s.path, err)
		}
	}
	return next, nil
}

func clone[T any](v *T) (*T, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("config: 序列化默认值: %w", err)
	}
	var out T
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("config: 反序列化默认值: %w", err)
	}
	return &out, nil
}

func cloneOf[T any](v *T) *T {
	out, err := clone(v)
	if err != nil {
		// 当前值是上一次成功加载的结果，必然可克隆；真出错只能 panic。
		panic(fmt.Sprintf("config: 克隆当前配置: %v", err))
	}
	return out
}
