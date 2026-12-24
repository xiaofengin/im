package app

import (
	"context"
	"log/slog"
)

// P0 阶段只搭骨架：六个角色都能被 --roles 选中、启动、优雅停止。
// 当前仅剩 janitor 为空壳（P10 替换），其余角色已在对应阶段替换为真实实现。

// stubRole 是占位角色：启动后只维持运行状态，收到取消信号即退出。
type stubRole struct {
	name string
	log  *slog.Logger
	note string // 计划在哪个阶段实现，便于日志排查
	done chan struct{}
}

func newStubRole(name string, deps Deps, note string) *stubRole {
	return &stubRole{
		name: name,
		log:  deps.Log.With("role", name),
		note: note,
		done: make(chan struct{}),
	}
}

func (r *stubRole) Name() string { return r.name }

func (r *stubRole) Start(ctx context.Context) error {
	r.log.Warn("角色尚未实现，当前为空壳（P0 骨架）", "planned_in", r.note)

	go func() {
		defer close(r.done)
		<-ctx.Done()
		r.log.Debug("空壳角色收到退出信号")
	}()

	// 空壳角色没有真实初始化，直接返回。
	return nil
}

func (r *stubRole) Stop(ctx context.Context) error {
	select {
	case <-r.done:
	case <-ctx.Done():
		return ctx.Err()
	}
	return nil
}

// NewWebhookRole 构造 Webhook 分发角色（P12-3 实现见 webhook_role.go）。
func NewWebhookRole(deps Deps) (Role, error) { return newWebhookRole(deps) }

// NewJanitorRole 构造定时任务角色（数据过期清理等），P10 实现。
func NewJanitorRole(deps Deps) (Role, error) {
	return newStubRole("janitor", deps, "P10"), nil
}
