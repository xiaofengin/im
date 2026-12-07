package app

import (
	"context"
	"log/slog"
)

// P0 阶段只搭骨架：六个角色都能被 --roles 选中、启动、优雅停止，
// 但不做实际工作。真正的实现按 PLAN §9 的阶段替换对应构造函数：
//
//	NewGatewayRole  → P2
//	NewLogicRole    → P3
//	NewPushRole     → P9
//	NewWebhookRole  → P12
//	NewAPIRole      → P12
//	NewJanitorRole  → P10
//
// 替换时保持函数签名不变，main.go 与 Runner 不需要改动。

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

// NewLogicRole 构造 Logic 角色（业务核心），P3 实现。
func NewLogicRole(deps Deps) (Role, error) {
	return newStubRole("logic", deps, "P3"), nil
}

// NewPushRole 构造离线推送角色，P9 实现。
func NewPushRole(deps Deps) (Role, error) {
	return newStubRole("push", deps, "P9"), nil
}

// NewWebhookRole 构造 Webhook 分发角色，P12 实现。
func NewWebhookRole(deps Deps) (Role, error) {
	return newStubRole("webhook", deps, "P12"), nil
}

// NewAPIRole 构造 REST API 角色，P12 实现。
func NewAPIRole(deps Deps) (Role, error) {
	return newStubRole("api", deps, "P12"), nil
}

// NewGatewayRole 构造 WebSocket 网关角色，P2 实现。
func NewGatewayRole(deps Deps) (Role, error) {
	return newStubRole("gateway", deps, "P2"), nil
}

// NewJanitorRole 构造定时任务角色（数据过期清理等），P10 实现。
func NewJanitorRole(deps Deps) (Role, error) {
	return newStubRole("janitor", deps, "P10"), nil
}
