package logic

import (
	"context"
	"errors"
	"fmt"
	"sync"
)

// keyedExecutor 按 key 串行执行任务、不同 key 并行执行。
//
// Logic 用一个全局实例：网关按 uid 一致性哈希把同一用户的请求送到同一个
// Logic 实例，但同一用户可能来自多个网关连接/多条上行流；按 uid 串行才能
// 保证「同一用户的请求按到达顺序处理」，同时不同用户的慢请求互不阻塞。
//
// 每个活跃 key 一个 worker goroutine：有空任务时启动，队列清空后退出并
// 从 map 删除，不常驻、不泄漏。队列长度有上限，满了 Submit 返回 errQueueFull，
// 由调用方立即回 10006 而不是无限堆积。
type keyedExecutor struct {
	mu       sync.Mutex
	queues   map[string]*keyQueue
	maxQueue int
	closed   bool
	wg       sync.WaitGroup
}

type keyQueue struct {
	tasks   []func()
	running bool
}

var (
	errQueueFull = errors.New("logic: uid 队列已满")
	errClosed    = errors.New("logic: 已关闭")
)

func newKeyedExecutor(maxQueue int) *keyedExecutor {
	if maxQueue <= 0 {
		maxQueue = defaultQueueSize
	}
	return &keyedExecutor{
		queues:   make(map[string]*keyQueue),
		maxQueue: maxQueue,
	}
}

// Submit 把 fn 追加到 key 的串行队列。队列满返回 errQueueFull；已关闭返回 errClosed。
func (e *keyedExecutor) Submit(key string, fn func()) error {
	if fn == nil {
		return nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return errClosed
	}
	q := e.queues[key]
	if q == nil {
		q = &keyQueue{}
		e.queues[key] = q
	}
	if len(q.tasks) >= e.maxQueue {
		return errQueueFull
	}
	q.tasks = append(q.tasks, fn)
	if !q.running {
		q.running = true
		e.wg.Add(1)
		go e.worker(key, q)
	}
	return nil
}

func (e *keyedExecutor) worker(key string, q *keyQueue) {
	defer e.wg.Done()
	for {
		e.mu.Lock()
		if len(q.tasks) == 0 {
			q.running = false
			if e.queues[key] == q {
				delete(e.queues, key)
			}
			e.mu.Unlock()
			return
		}
		fn := q.tasks[0]
		q.tasks[0] = nil // 避免队列切片持有已执行闭包
		q.tasks = q.tasks[1:]
		e.mu.Unlock()
		runSafely(fn)
	}
}

// runSafely 兜底 recover：handler 自己会 recover 并回错误帧，这里只防止
// 意外的 panic 杀死 worker 导致该 uid 队列永久卡住。
func runSafely(fn func()) {
	defer func() { _ = recover() }()
	fn()
}

// Close 停止接收新任务并等待已入队任务执行完；ctx 到期返回错误。
func (e *keyedExecutor) Close(ctx context.Context) error {
	e.mu.Lock()
	e.closed = true
	e.mu.Unlock()

	done := make(chan struct{})
	go func() {
		e.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		return fmt.Errorf("logic: 等待 handler 退出: %w", ctx.Err())
	}
}

// pending 返回当前排队（不含执行中）的任务数，仅供测试。
func (e *keyedExecutor) pending() int {
	e.mu.Lock()
	defer e.mu.Unlock()
	n := 0
	for _, q := range e.queues {
		n += len(q.tasks)
	}
	return n
}
