// Package channeltype 加载、缓存并热更新频道类型配置（P3-2）。
//
// # 内置类型
//
// 与数据库 channels.type 及 cid 规则一一对应，名称、ConvType、cid 前缀是
// 固定的，由代码内置；可调参数来自 config.Config.ChannelTypes：
//
//	messaging -> 单聊     CONV_TYPE_SINGLE(1) cid 前缀 "s:"
//	group     -> 群聊     CONV_TYPE_GROUP(2)  cid 前缀 "g:"
//	system    -> 系统通知 CONV_TYPE_SYSTEM(4) cid 前缀 "n:"
//
// # 缓存与热更新
//
// Registry 持有一份不可变的 Snapshot（类型表及按 ConvType 的反查表）。
// 每次读取时拿到 ConfigProvider 当前的 *config.Config 指针：与上次构建时
// 的指针相同就直接返回缓存的 Snapshot；不同（config.Store 热加载后会
// 原子替换配置快照）才重新构建并缓存。调用方不需要订阅 OnChange，下一次
// 访问就会看到新配置，且并发读无锁。
//
// 配置校验由 internal/config 的 Validate 在热加载时完成：非法改动不会
// 替换当前配置。这里的 build 仍做防御性校验；若自定义 Provider 返回了
// 非法配置，保留上一次生效的 Snapshot 并记录错误日志，不会让运行中的请求
// 读到半套配置。
package channeltype

import (
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	"github.com/xiaofeng/im/server/internal/config"
)

// 内置频道类型名。
const (
	Messaging = "messaging"
	Group     = "group"
	System    = "system"
)

// Type 是一种频道类型的完整描述（不可变值）。
type Type struct {
	// Name 是类型名：messaging / group / system。
	Name string
	// ConvType 是数据库 channels.type 与 proto ConvType 的取值。
	ConvType channelv1.ConvType
	// CIDPrefix 是该类型 cid 的前缀（含冒号），例如 "s:"、"g:"、"n:"。
	CIDPrefix string
	// Enabled 是否允许创建/使用该类型频道。
	Enabled bool
	// MaxMembers 是成员数上限；0 表示不限制。
	MaxMembers int
	// FullPushThreshold 是超过后改用 channel.notify 合并通知的成员数阈值；
	// 0 表示始终推送完整事件。
	FullPushThreshold uint32
	// AllowUserSend 是普通用户能否向该类型频道发送消息。
	AllowUserSend bool
	// ReadReceipts 是否启用已读回执。
	ReadReceipts bool
}

// Provider 返回当前生效的配置快照（*config.Store 与各角色的 configProvider 满足）。
type Provider interface {
	Get() *config.Config
}

// builtin 描述一种内置类型的固定元数据与配置读取方式。
type builtin struct {
	name    string
	conv    channelv1.ConvType
	prefix  string
	pickCfg func(config.ChannelTypesConfig) config.ChannelTypeConfig
}

var builtins = []builtin{
	{
		name: Messaging, conv: channelv1.ConvType_CONV_TYPE_SINGLE, prefix: "s:",
		pickCfg: func(c config.ChannelTypesConfig) config.ChannelTypeConfig { return c.Messaging },
	},
	{
		name: Group, conv: channelv1.ConvType_CONV_TYPE_GROUP, prefix: "g:",
		pickCfg: func(c config.ChannelTypesConfig) config.ChannelTypeConfig { return c.Group },
	},
	{
		name: System, conv: channelv1.ConvType_CONV_TYPE_SYSTEM, prefix: "n:",
		pickCfg: func(c config.ChannelTypesConfig) config.ChannelTypeConfig { return c.System },
	},
}

// Snapshot 是一份配置对应的不可变类型表。所有方法并发安全（只读）。
type Snapshot struct {
	order  []Type
	byName map[string]Type
	byConv map[channelv1.ConvType]Type
}

// Get 按类型名查询。未知类型返回 false。
func (s *Snapshot) Get(name string) (Type, bool) {
	if s == nil {
		return Type{}, false
	}
	t, ok := s.byName[name]
	return t, ok
}

// ByConvType 按 ConvType 反查（从数据库 channels.type 取配置时使用）。
func (s *Snapshot) ByConvType(ct channelv1.ConvType) (Type, bool) {
	if s == nil {
		return Type{}, false
	}
	t, ok := s.byConv[ct]
	return t, ok
}

// All 按内置顺序（messaging、group、system）返回全部类型的副本。
func (s *Snapshot) All() []Type {
	if s == nil {
		return nil
	}
	out := make([]Type, len(s.order))
	copy(out, s.order)
	return out
}

// Names 按内置顺序返回类型名。
func (s *Snapshot) Names() []string {
	if s == nil {
		return nil
	}
	out := make([]string, len(s.order))
	for i, t := range s.order {
		out[i] = t.Name
	}
	return out
}

func build(cfg *config.Config) (*Snapshot, error) {
	if cfg == nil {
		return nil, errors.New("channeltype: 配置为空")
	}
	s := &Snapshot{
		order:  make([]Type, 0, len(builtins)),
		byName: make(map[string]Type, len(builtins)),
		byConv: make(map[channelv1.ConvType]Type, len(builtins)),
	}
	for _, b := range builtins {
		c := b.pickCfg(cfg.ChannelTypes)
		if c.MaxMembers < 0 {
			return nil, fmt.Errorf("channeltype: %s.max_members 不能为负数: %d", b.name, c.MaxMembers)
		}
		t := Type{
			Name:              b.name,
			ConvType:          b.conv,
			CIDPrefix:         b.prefix,
			Enabled:           c.Enabled,
			MaxMembers:        c.MaxMembers,
			FullPushThreshold: c.FullPushThreshold,
			AllowUserSend:     c.AllowUserSend,
			ReadReceipts:      c.ReadReceipts,
		}
		s.order = append(s.order, t)
		s.byName[b.name] = t
		s.byConv[b.conv] = t
	}
	return s, nil
}

type cacheEntry struct {
	cfg  *config.Config
	snap *Snapshot
}

// Registry 是频道类型配置的缓存入口。
//
// 创建后用 Get / ByConvType / All 等便捷方法读取；Snapshot 返回完整的
// 不可变快照。配置热更新后，下一次读取自动生效。
type Registry struct {
	provider Provider
	log      *slog.Logger
	cache    atomic.Pointer[cacheEntry]
	// reloadMu 串行化重建（正常热更新路径很罕见，只在配置指针变化时进入）。
	reloadMu sync.Mutex
}

// New 创建 Registry 并基于当前配置构建第一份快照。provider 不能为 nil，
// 当前配置必须可构建（例如 max_members 不能为负）。
func New(provider Provider, log *slog.Logger) (*Registry, error) {
	if provider == nil {
		return nil, errors.New("channeltype: Provider 不能为 nil")
	}
	if log == nil {
		log = slog.Default()
	}
	cfg := provider.Get()
	snap, err := build(cfg)
	if err != nil {
		return nil, err
	}
	r := &Registry{provider: provider, log: log}
	r.cache.Store(&cacheEntry{cfg: cfg, snap: snap})
	return r, nil
}

// Snapshot 返回当前生效的类型表。若底层配置已热更新，会先重建并缓存。
// 重建失败时保留上一次生效的快照。
func (r *Registry) Snapshot() *Snapshot {
	cfg := r.provider.Get()
	if e := r.cache.Load(); e != nil && e.cfg == cfg {
		return e.snap
	}
	return r.refresh(cfg)
}

func (r *Registry) refresh(cfg *config.Config) *Snapshot {
	r.reloadMu.Lock()
	defer r.reloadMu.Unlock()

	// 双重检查：等锁期间可能已有其他 goroutine 完成了同一次重建。
	if e := r.cache.Load(); e != nil && e.cfg == cfg {
		return e.snap
	}
	snap, err := build(cfg)
	if err != nil {
		old := r.cache.Load()
		if old == nil {
			// New 已经保证初始构建成功，理论上不可达。
			r.log.Error("频道类型配置无效且没有可用的旧配置", "error", err)
			return &Snapshot{}
		}
		r.log.Error("频道类型配置无效，继续使用上一次生效的配置", "error", err)
		// 记录本次配置指针，避免每次读取都重复构建和打印同一错误。
		r.cache.Store(&cacheEntry{cfg: cfg, snap: old.snap})
		return old.snap
	}
	r.cache.Store(&cacheEntry{cfg: cfg, snap: snap})
	return snap
}

// Reload 立即按 Provider 当前配置重建快照并更新缓存；失败时返回错误并
// 保留旧快照（与 Snapshot 的失败处理不同，调用方可以显式拿到错误）。
func (r *Registry) Reload() error {
	r.reloadMu.Lock()
	defer r.reloadMu.Unlock()

	cfg := r.provider.Get()
	snap, err := build(cfg)
	if err != nil {
		return err
	}
	r.cache.Store(&cacheEntry{cfg: cfg, snap: snap})
	return nil
}

// Get 按类型名查询当前生效配置。
func (r *Registry) Get(name string) (Type, bool) {
	return r.Snapshot().Get(name)
}

// ByConvType 按 ConvType 反查当前生效配置。
func (r *Registry) ByConvType(ct channelv1.ConvType) (Type, bool) {
	return r.Snapshot().ByConvType(ct)
}

// All 按内置顺序返回当前生效的全部类型副本。
func (r *Registry) All() []Type {
	return r.Snapshot().All()
}
