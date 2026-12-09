package config

import (
	"context"
	"log/slog"

	pconfig "github.com/xiaofeng/im/server/pkg/config"
)

// Store 持有当前生效的配置，支持文件变化时热更新。
//
// 热更新语义（与 pkg/config 一致）：
//   - 文件变化后重新解析并做完整 Validate；非法改动不生效，继续用旧值。
//   - 环境变量（IM_*）在每次加载后覆盖，优先级高于文件。
//   - OnChange 回调收到 (old, new)，具体字段的热应用由各角色订阅处理
//     （例如 P2-5 的多端数量限制）。
//
// Get 返回的 *Config 是某次加载的不可变快照，可以长期持有、并发读取。
type Store struct {
	inner  *pconfig.Store[Config]
	static *Config // path 为空时的退化形态
}

// LoadStore 创建配置 Store。
//
//	path 非空：加载文件并具备热更新能力（配合 Watch 使用）；
//	path 为空：等价于 Load("")，一次性加载默认值 + 环境变量。
func LoadStore(path string, log *slog.Logger) (*Store, error) {
	if path == "" {
		cfg, err := Load("")
		if err != nil {
			return nil, err
		}
		return &Store{static: cfg}, nil
	}

	inner, err := pconfig.NewStore(path, Default(),
		pconfig.WithPostProcess(applyEnv),
		pconfig.WithValidate((*Config).Validate),
		pconfig.WithLogger[Config](log),
	)
	if err != nil {
		return nil, err
	}
	return &Store{inner: inner}, nil
}

// Get 返回当前生效的配置快照。
func (s *Store) Get() *Config {
	if s.inner != nil {
		return s.inner.Get()
	}
	return s.static
}

// OnChange 注册热更新回调；静态 Store（path 为空）忽略。
func (s *Store) OnChange(fn func(old, new *Config)) {
	if s.inner != nil {
		s.inner.OnChange(fn)
	}
}

// Watch 监听配置文件变化；静态 Store（path 为空）立即返回 nil。
// 应在 goroutine 中运行，随 ctx 取消退出。
func (s *Store) Watch(ctx context.Context) error {
	if s.inner != nil {
		return s.inner.Watch(ctx)
	}
	return nil
}

// Reload 立即从文件重新加载一次。
func (s *Store) Reload() error {
	if s.inner != nil {
		return s.inner.Reload()
	}
	return nil
}

// Close 停止监听；静态 Store 为 no-op。
func (s *Store) Close() error {
	if s.inner != nil {
		return s.inner.Close()
	}
	return nil
}
