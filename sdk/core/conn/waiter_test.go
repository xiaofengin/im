package conn

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestWaiterTimerAndEarlyInterrupt(t *testing.T) {
	w := NewWaiter()
	w.Interrupt()
	if err := w.Wait(context.Background(), 5*time.Millisecond); err != nil {
		t.Fatalf("提前 Interrupt 不应影响后续等待: %v", err)
	}
	if err := w.Wait(context.Background(), 0); err != nil {
		t.Fatal(err)
	}
	if err := w.Wait(nil, -1); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := w.Wait(ctx, time.Second); !errors.Is(err, context.Canceled) {
		t.Fatalf("取消错误 = %v", err)
	}
	ctx, cancel = context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	if err := w.Wait(ctx, time.Second); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("超时错误 = %v", err)
	}
	var nilWaiter *Waiter
	if err := nilWaiter.Wait(nil, time.Second); err == nil {
		t.Fatal("nil Waiter 应报错")
	}
	nilWaiter.Interrupt()
}

func TestWaiterInterruptCurrent(t *testing.T) {
	w := NewWaiter()
	errCh := make(chan error, 1)
	go func() { errCh <- w.Wait(context.Background(), time.Hour) }()
	waitWaiters(t, w, 1)
	w.Interrupt()
	if err := <-errCh; !errors.Is(err, ErrInterrupted) {
		t.Fatalf("打断错误 = %v", err)
	}
	if err := w.Wait(context.Background(), time.Millisecond); err != nil {
		t.Fatalf("打断后新等待受影响: %v", err)
	}
}

func TestWaiterInterruptAllAndRace(t *testing.T) {
	w := NewWaiter()
	const count = 16
	errCh := make(chan error, count)
	for range count {
		go func() { errCh <- w.Wait(context.Background(), time.Hour) }()
	}
	waitWaiters(t, w, count)
	w.Interrupt()
	for range count {
		if err := <-errCh; !errors.Is(err, ErrInterrupted) {
			t.Fatalf("并发打断错误 = %v", err)
		}
	}
	waitWaiters(t, w, 0)

	for range 50 {
		errCh := make(chan error, 1)
		go func() { errCh <- w.Wait(context.Background(), time.Microsecond) }()
		w.Interrupt()
		if err := <-errCh; err != nil && !errors.Is(err, ErrInterrupted) {
			t.Fatalf("竞态等待错误 = %v", err)
		}
	}
}

func waitWaiters(t *testing.T, w *Waiter, want int) {
	t.Helper()
	deadline := time.Now().Add(time.Second)
	for {
		w.mu.Lock()
		got := len(w.waiting)
		w.mu.Unlock()
		if got == want {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待者数量 = %d, want %d", got, want)
		}
		time.Sleep(time.Millisecond)
	}
}
