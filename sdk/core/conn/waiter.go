package conn

import (
	"context"
	"errors"
	"sync"
	"time"
)

// ErrInterrupted 表示等待被 Interrupt 提前打断。
var ErrInterrupted = errors.New("conn: 等待被打断")

// Waiter 提供可被信号打断的等待。每次 Wait 独立注册，提前发生的 Interrupt 不影响后续等待。
type Waiter struct {
	mu      sync.Mutex
	nextID  uint64
	waiting map[uint64]chan struct{}
}

// NewWaiter 创建等待器。
func NewWaiter() *Waiter {
	return &Waiter{waiting: make(map[uint64]chan struct{})}
}

// Wait 等待 delay、ctx 取消或 Interrupt。delay <= 0 时立即返回。
func (w *Waiter) Wait(ctx context.Context, delay time.Duration) error {
	if w == nil {
		return errors.New("conn: Waiter 未初始化")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if delay <= 0 {
		return nil
	}

	w.mu.Lock()
	if w.waiting == nil {
		w.waiting = make(map[uint64]chan struct{})
	}
	w.nextID++
	id := w.nextID
	interrupted := make(chan struct{})
	w.waiting[id] = interrupted
	w.mu.Unlock()
	defer func() {
		w.mu.Lock()
		delete(w.waiting, id)
		w.mu.Unlock()
	}()

	timer := time.NewTimer(delay)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-interrupted:
		return ErrInterrupted
	}
}

// Interrupt 唤醒当前全部等待者；之后开始的新等待不受影响。
func (w *Waiter) Interrupt() {
	if w == nil {
		return
	}
	w.mu.Lock()
	for id, ch := range w.waiting {
		close(ch)
		delete(w.waiting, id)
	}
	w.mu.Unlock()
}
