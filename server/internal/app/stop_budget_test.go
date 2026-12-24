package app

import (
	"context"
	"log/slog"
	"testing"
	"time"
)

type hangStopRole struct {
	name string
}

func (r *hangStopRole) Name() string                { return r.name }
func (r *hangStopRole) Start(context.Context) error { return nil }
func (r *hangStopRole) Stop(context.Context) error  { select {} }

func TestRunStopBudgetSurvivesNonCooperativeRoleStop(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(60 * time.Millisecond)
		cancel()
	}()
	roles := []Role{&hangStopRole{name: "r1"}, &hangStopRole{name: "r2"}}
	start := time.Now()
	err := Run(ctx, roles, slog.Default(), Options{StopTimeout: 250 * time.Millisecond})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("取消退出不应返回致命错误: %v", err)
	}
	if elapsed > 2*time.Second {
		t.Fatalf("角色 Stop 永久阻塞时 Run 应在 StopTimeout 预算内返回，实际耗时 %v", elapsed)
	}
}
