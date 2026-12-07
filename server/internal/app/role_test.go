package app

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/xiaofeng/im/server/internal/config"
)

func testDeps() Deps {
	return Deps{
		Cfg:     config.Default(),
		Log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
		Version: "test",
	}
}

func TestParseRolesAll(t *testing.T) {
	got, err := ParseRoles("all")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"logic", "push", "webhook", "api", "gateway", "janitor"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseRolesOrderAndDedupe(t *testing.T) {
	got, err := ParseRoles("gateway, logic ,gateway")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"logic", "gateway"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestParseRolesErrors(t *testing.T) {
	for _, spec := range []string{"", "  ", "foo", "gateway,nope"} {
		if _, err := ParseRoles(spec); err == nil {
			t.Errorf("ParseRoles(%q) 应该返回错误", spec)
		}
	}
}

func TestResolveUnknownRole(t *testing.T) {
	if _, err := Resolve([]string{"nope"}, testDeps()); err == nil {
		t.Fatal("未知角色应返回错误")
	}
}

// recordingRole 记录启动与停止顺序。
type recordingRole struct {
	name     string
	mu       *sync.Mutex
	events   *[]string
	startErr error
	stopErr  error
	done     chan struct{}
}

func (r *recordingRole) Name() string { return r.name }

func (r *recordingRole) Start(ctx context.Context) error {
	r.mu.Lock()
	*r.events = append(*r.events, "start:"+r.name)
	r.mu.Unlock()
	if r.startErr != nil {
		return r.startErr
	}
	go func() {
		defer close(r.done)
		<-ctx.Done()
	}()
	return nil
}

func (r *recordingRole) Stop(ctx context.Context) error {
	r.mu.Lock()
	*r.events = append(*r.events, "stop:"+r.name)
	r.mu.Unlock()
	select {
	case <-r.done:
	case <-ctx.Done():
	}
	return r.stopErr
}

func TestRunStartsInOrderAndStopsInReverse(t *testing.T) {
	var mu sync.Mutex
	var events []string
	mk := func(name string) Role {
		return &recordingRole{name: name, mu: &mu, events: &events, done: make(chan struct{})}
	}

	roles := []Role{mk("logic"), mk("gateway")}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		done <- Run(ctx, roles, testDeps().Log, Options{StopTimeout: time.Second})
	}()

	// 等角色都启动。
	waitFor(t, &mu, func() bool { return len(events) >= 2 })
	cancel()

	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Run 返回错误: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("Run 没有在超时内退出")
	}

	want := []string{"start:logic", "start:gateway", "stop:gateway", "stop:logic"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("顺序错误: got %v, want %v", events, want)
	}
}

func TestRunStopsStartedRolesWhenStartFails(t *testing.T) {
	var mu sync.Mutex
	var events []string

	ok := &recordingRole{name: "logic", mu: &mu, events: &events, done: make(chan struct{})}
	bad := &recordingRole{name: "gateway", mu: &mu, events: &events, startErr: errors.New("boom")}

	err := Run(context.Background(), []Role{ok, bad}, testDeps().Log, Options{StopTimeout: time.Second})
	if err == nil {
		t.Fatal("启动失败时 Run 应返回错误")
	}

	want := []string{"start:logic", "start:gateway", "stop:logic"}
	if !reflect.DeepEqual(events, want) {
		t.Fatalf("got %v, want %v", events, want)
	}
}

func TestRunEmptyRoles(t *testing.T) {
	if err := Run(context.Background(), nil, testDeps().Log, Options{}); err == nil {
		t.Fatal("空角色列表应返回错误")
	}
}

func waitFor(t *testing.T, mu *sync.Mutex, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		ok := cond()
		mu.Unlock()
		if ok {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("等待条件超时")
}
