package logic

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func waitCond(t *testing.T, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("等待条件超时")
}

func TestExecutorSequentialPerKey(t *testing.T) {
	e := newKeyedExecutor(128)
	defer e.Close(context.Background())

	var mu sync.Mutex
	var order []int
	done := make(chan struct{})
	for i := 1; i <= 100; i++ {
		i := i
		if err := e.Submit("u1", func() {
			mu.Lock()
			order = append(order, i)
			mu.Unlock()
			if i == 100 {
				close(done)
			}
		}); err != nil {
			t.Fatal(err)
		}
	}
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("等待任务完成超时")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(order) != 100 {
		t.Fatalf("执行任务数 = %d, want 100", len(order))
	}
	for i, v := range order {
		if v != i+1 {
			t.Fatalf("第 %d 个任务 = %d，同 key 未按提交顺序执行", i, v)
		}
	}
}

func TestExecutorParallelAcrossKeys(t *testing.T) {
	e := newKeyedExecutor(16)
	defer e.Close(context.Background())

	block := make(chan struct{})
	firstStarted := make(chan struct{})
	if err := e.Submit("a", func() {
		close(firstStarted)
		<-block
	}); err != nil {
		t.Fatal(err)
	}
	<-firstStarted

	otherDone := make(chan struct{})
	if err := e.Submit("b", func() { close(otherDone) }); err != nil {
		t.Fatal(err)
	}
	select {
	case <-otherDone:
	case <-time.After(2 * time.Second):
		t.Fatal("不同 key 被阻塞，未并行执行")
	}
	close(block)
}

func TestExecutorQueueFullAndCleanup(t *testing.T) {
	e := newKeyedExecutor(2)
	block := make(chan struct{})
	started := make(chan struct{})
	_ = e.Submit("u1", func() {
		close(started)
		<-block
	})
	<-started

	var ran atomic.Int32
	if err := e.Submit("u1", func() { ran.Add(1) }); err != nil {
		t.Fatal(err)
	}
	if err := e.Submit("u1", func() { ran.Add(1) }); err != nil {
		t.Fatal(err)
	}
	if err := e.Submit("u1", func() { ran.Add(1) }); !errors.Is(err, errQueueFull) {
		t.Fatalf("队列满 err = %v, want errQueueFull", err)
	}
	// 其他 uid 的队列不受影响。
	if err := e.Submit("u2", func() {}); err != nil {
		t.Fatalf("其他 uid 不应受影响: %v", err)
	}
	close(block)
	waitCond(t, func() bool { return ran.Load() == 2 && e.pending() == 0 })
	// 队列清空后 worker 与 map 条目都应回收。
	waitCond(t, func() bool {
		e.mu.Lock()
		defer e.mu.Unlock()
		return len(e.queues) == 0
	})
	if err := e.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestExecutorClosedAndPanic(t *testing.T) {
	e := newKeyedExecutor(4)
	// panic 任务不能卡死 worker，后续同 key 任务仍执行。
	ran := make(chan struct{})
	if err := e.Submit("u1", func() { panic("boom") }); err != nil {
		t.Fatal(err)
	}
	if err := e.Submit("u1", func() { close(ran) }); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ran:
	case <-time.After(2 * time.Second):
		t.Fatal("panic 后同 key 任务未执行")
	}
	_ = e.Close(context.Background())
	if err := e.Submit("u1", func() {}); !errors.Is(err, errClosed) {
		t.Fatalf("关闭后 Submit err = %v, want errClosed", err)
	}
}

func TestExecutorCloseTimeout(t *testing.T) {
	e := newKeyedExecutor(4)
	block := make(chan struct{})
	started := make(chan struct{})
	_ = e.Submit("u1", func() {
		close(started)
		<-block
	})
	<-started
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := e.Close(ctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("Close err = %v, want DeadlineExceeded", err)
	}
	close(block)
	if err := e.Close(context.Background()); err != nil {
		t.Fatalf("释放后 Close: %v", err)
	}
}

func TestExecutorNilTaskIgnored(t *testing.T) {
	e := newKeyedExecutor(4)
	if err := e.Submit("u1", nil); err != nil {
		t.Fatal(err)
	}
	if got := e.pending(); got != 0 {
		t.Errorf("pending = %d, want 0", got)
	}
	_ = e.Close(context.Background())
}
