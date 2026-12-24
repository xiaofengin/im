// Package app 负责组装与运行服务端角色。
//
// 服务端只有一个可执行文件 imserver，通过 --roles 选择运行哪些角色（见 docs/PLAN.md §2.4）。
// 单机部署用 --roles=all，K8s 部署按角色拆分成多个进程。
package app

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"strings"
	"time"

	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/config"
)

// Role 是一个可独立运行的服务角色，例如网关、Logic。
//
// 约定：
//   - Start 完成初始化并让角色在后台开始工作，成功返回 nil；返回错误表示启动失败。
//   - Stop 优雅停止，需在 ctx 超时前返回；可以重复调用，第二次应直接返回 nil。
//   - 角色自行处理内部错误并记录日志；若出现不可恢复的错误，应自行取消整个进程
//     （P0 骨架实现为返回错误给 Runner，见 fatalRole）。
type Role interface {
	Name() string
	Start(ctx context.Context) error
	Stop(ctx context.Context) error
}

// Deps 是构造角色所需的依赖。
type Deps struct {
	Cfg *config.Config
	// ConfigStore 是可选的配置热更新 Store；非空时角色每次读取最新配置快照
	// （多端策略、路由 TTL、准入限速等热更新依赖它）。为空时退回静态 Cfg。
	ConfigStore *config.Store
	Log         *slog.Logger
	Version     string
	// Auth 是 JWT 签验器。网关用它校验每一条连接，API 角色用它签发 token。
	Auth *auth.Keys
}

// Constructor 根据依赖构造角色。
type Constructor func(Deps) (Role, error)

// canonicalOrder 是角色的推荐启动顺序：被依赖的先启动。
//
//	logic      ← 业务核心，网关与推送都依赖它
//	push       ← 消费 Logic 产出的事件
//	webhook    ← 消费 Logic 产出的事件
//	api        ← REST，调用 Logic
//	gateway    ← 长连接入口，依赖 Logic
//	janitor    ← 定时任务，最后启动
//
// 停止时按相反顺序执行，保证入口先关闭、核心最后退出。
var canonicalOrder = []string{"logic", "push", "webhook", "api", "gateway", "janitor"}

// allRoles 是全部合法角色名。
var allRoles = map[string]struct{}{
	"logic":   {},
	"push":    {},
	"webhook": {},
	"api":     {},
	"gateway": {},
	"janitor": {},
}

// ParseRoles 解析 --roles 参数。
//
//	"all"            → 全部角色，按 canonicalOrder 排序
//	"gateway"        → 仅网关
//	"push,webhook"   → 两个角色
//
// 返回按 canonicalOrder 排序后的角色名，重复项会被去掉。
func ParseRoles(spec string) ([]string, error) {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil, errors.New("--roles 不能为空，单机部署请使用 --roles=all")
	}

	var picked map[string]struct{}
	if strings.EqualFold(spec, "all") {
		picked = make(map[string]struct{}, len(allRoles))
		for name := range allRoles {
			picked[name] = struct{}{}
		}
	} else {
		picked = make(map[string]struct{})
		for raw := range strings.SplitSeq(spec, ",") {
			name := strings.ToLower(strings.TrimSpace(raw))
			if name == "" {
				continue
			}
			if _, ok := allRoles[name]; !ok {
				return nil, fmt.Errorf("未知角色 %q，可选值: %s 或 all",
					name, strings.Join(canonicalOrder, ", "))
			}
			picked[name] = struct{}{}
		}
		if len(picked) == 0 {
			return nil, errors.New("--roles 没有解析出任何角色")
		}
	}

	ordered := make([]string, 0, len(picked))
	for _, name := range canonicalOrder {
		if _, ok := picked[name]; ok {
			ordered = append(ordered, name)
		}
	}
	return ordered, nil
}

// Resolve 把角色名转换成 Role 实例。
func Resolve(names []string, deps Deps) ([]Role, error) {
	ctors := map[string]Constructor{
		"logic":   NewLogicRole,
		"push":    NewPushRole,
		"webhook": NewWebhookRole,
		"api":     NewAPIRole,
		"gateway": NewGatewayRole,
		"janitor": NewJanitorRole,
	}

	roles := make([]Role, 0, len(names))
	for _, name := range names {
		ctor, ok := ctors[name]
		if !ok {
			return nil, fmt.Errorf("角色 %q 没有构造函数", name)
		}
		r, err := ctor(deps)
		if err != nil {
			return nil, fmt.Errorf("构造角色 %s: %w", name, err)
		}
		roles = append(roles, r)
	}
	return roles, nil
}

// Options 控制运行行为。
type Options struct {
	// StopTimeout 是每个角色停止的超时时间，0 时使用 cfg.Server.RoleStopTimeout。
	StopTimeout time.Duration
}

// Run 依次启动角色，等待 ctx 取消或任一角色出现致命错误，然后按相反顺序停止。
//
// 返回的错误在“至少一个角色启动失败”或“角色运行中报致命错误”时非空；
// 正常的信号退出（ctx 被取消）返回 nil。
func Run(ctx context.Context, roles []Role, log *slog.Logger, opts Options) error {
	if len(roles) == 0 {
		return errors.New("没有可运行的角色")
	}
	if opts.StopTimeout <= 0 {
		opts.StopTimeout = 30 * time.Second
	}

	started := make([]Role, 0, len(roles))
	stopStarted := func(reason string) {
		// 反向停止：入口先关，核心最后退。
		// 总停机预算固定为 opts.StopTimeout；单个角色 Stop 忽略 ctx 阻塞时也最多消耗到全局截止时间，
		// 绝不无限期卡住后续角色与进程退出。
		globalDeadline := time.Now().Add(opts.StopTimeout)
		for i := len(started) - 1; i >= 0; i-- {
			r := started[i]
			remaining := time.Until(globalDeadline)
			if remaining <= 0 {
				log.Error("角色停止超时预算耗尽，跳过等待（进程退出回收）", "role", r.Name(), "reason", reason)
				continue
			}
			stopCtx, cancel := context.WithTimeout(context.Background(), remaining)
			done := make(chan error, 1)
			go func(role Role, c context.Context) {
				defer func() {
					if rec := recover(); rec != nil {
						done <- fmt.Errorf("Stop panic: %v", rec)
					}
				}()
				done <- role.Stop(c)
			}(r, stopCtx)
			report := func(err error, timedOut bool) {
				if timedOut {
					log.Error("角色停止超时，放弃同步等待（进程退出回收）", "role", r.Name(), "reason", reason)
					return
				}
				if err != nil {
					log.Error("角色停止失败", "role", r.Name(), "err", err, "reason", reason)
				} else {
					log.Info("角色已停止", "role", r.Name(), "reason", reason)
				}
			}
			select {
			case err := <-done:
				cancel()
				report(err, false)
			case <-stopCtx.Done():
				// 给响应 ctx 取消的 Stop 最多 200ms 收尾窗口，避免后台 goroutine 尚未完全退出引发读写竞态；
				// 对完全不理会 ctx 的死锁 Stop 也最多多等 200ms。
				t := time.NewTimer(200 * time.Millisecond)
				select {
				case err := <-done:
					cancel()
					t.Stop()
					report(err, false)
				case <-t.C:
					cancel()
					report(nil, true)
				}
			}
		}
	}

	// 阶段一：启动。
	for _, r := range roles {
		log.Info("角色启动中", "role", r.Name())
		if err := r.Start(ctx); err != nil {
			log.Error("角色启动失败", "role", r.Name(), "err", err)
			stopStarted("启动失败")
			return fmt.Errorf("启动角色 %s: %w", r.Name(), err)
		}
		started = append(started, r)
		log.Info("角色已启动", "role", r.Name())
	}

	log.Info("全部角色已启动", "roles", roleNames(started))

	// 阶段二：等待退出信号或任一角色的致命错误。
	var fatalErr error
	select {
	case <-ctx.Done():
	case err := <-collectFatal(roles):
		if err != nil {
			fatalErr = err
			log.Error("角色报致命错误", "err", err)
		}
	}

	log.Info("开始优雅退出", "roles", roleNames(started))
	stopStarted("进程退出")

	return fatalErr
}

func roleNames(roles []Role) []string {
	names := make([]string, len(roles))
	for i, r := range roles {
		names[i] = r.Name()
	}
	sort.Strings(names)
	return names
}

// fatalReporter 由需要主动上报致命错误的角色实现。
// 如果没有任何角色实现它，返回 nil channel，select 只会等待 ctx.Done()。
type fatalReporter interface {
	Fatal() <-chan error
}

// collectFatal 返回第一个实现了 fatalReporter 的角色的错误通道。
func collectFatal(roles []Role) <-chan error {
	for _, r := range roles {
		if fr, ok := r.(fatalReporter); ok {
			return fr.Fatal()
		}
	}
	return nil
}
