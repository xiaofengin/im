package main

import (
	"testing"
	"time"
)

func TestWaitForRunDoesNotTimeoutBeforeShutdownSignal(t *testing.T) {
	done := make(chan error, 1)
	sig := make(chan struct{})
	// budget 只有 30ms；若存在启动即计时的 bug，120ms 内就会错误返回超时错误
	finished := make(chan error, 1)
	go func() { finished <- waitForRunWithShutdownBudget(done, sig, 30*time.Millisecond, nil, nil) }()
	time.Sleep(120 * time.Millisecond)
	select {
	case err := <-finished:
		t.Fatalf("未收到退出信号时不应在预算计时器到点后自行返回: %v", err)
	default:
	}
	done <- nil
	select {
	case err := <-finished:
		if err != nil {
			t.Fatalf("done 正常返回应返回 nil: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("done 就绪后未及时返回")
	}
}

func TestWaitForRunTimeoutOnlyAfterSignal(t *testing.T) {
	done := make(chan error)
	sig := make(chan struct{})
	close(sig)
	start := time.Now()
	err := waitForRunWithShutdownBudget(done, sig, 50*time.Millisecond, nil, nil)
	if err == nil {
		t.Fatal("停机信号后超过 budget 未退出应返回超时错误")
	}
	if elapsed := time.Since(start); elapsed < 40*time.Millisecond || elapsed > time.Second {
		t.Fatalf("超时预算时间异常: %v", elapsed)
	}
}
