package app

import (
	"context"
	"errors"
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

func TestRunFanoutSupervisedRetriesTransientErrors(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	calls := 0
	sleeps := 0
	sleep := func(ctx context.Context, d time.Duration) error {
		sleeps++
		if d != 2*time.Second {
			t.Errorf("退避间隔应为 2s，实际 %v", d)
		}
		return nil
	}
	run := func(context.Context) error {
		calls++
		if calls <= 3 {
			return errors.New("kafka temporary dial failure")
		}
		<-ctx.Done()
		return nil
	}
	runFanoutSupervised(ctx, run, slog.Default(), sleep)
	if calls != 4 || sleeps != 3 {
		t.Fatalf("瞬时失败 3 次后应继续运行第 4 次（持续至 ctx 取消），实际 calls=%d sleeps=%d", calls, sleeps)
	}
}
