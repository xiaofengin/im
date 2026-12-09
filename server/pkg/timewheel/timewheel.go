// Package timewheel 实现单层时间轮，用于管理海量定时任务。
//
// # 为什么不用 time.Timer
//
// 每个连接一条空闲超时就要一个 time.Timer：10 万连接 = 10 万个 channel + goroutine，
// 调度成本和内存都不可接受。时间轮把「未来某一时刻要执行的任务」摊到固定数量的
// 槽位上（例如 1s 粒度 × 3600 槽），用一个 goroutine 每秒推进一格，
// 内存和 CPU 开销都与连接数无关。
//
// # 语义
//
//   - 基于截止时间（deadline）而不是圈数：任务落到哪个槽由它的 deadline 决定，
//     轮盘扫到槽时未到期的任务重新入槽，因此**任意长的延迟都不需要多层轮**。
//   - Schedule 返回 *Timer，可 Cancel；已执行或已取消的任务 Cancel 返回 false。
//   - 到期任务在时间轮的 goroutine 里执行：fn 必须快速返回，
//     重活请交给自己的 goroutine（例如踢连接只是 Close()，符合要求）。
//   - Stop 后不再推进，未到期任务**不会**被触发（视为取消）。
//   - 精度受 tick 限制：任务在 [deadline, deadline+tick) 内触发。
package timewheel

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"github.com/xiaofeng/im/server/pkg/logx"
)

// job 是时间轮里的一项任务。
type job struct {
	deadline time.Time
	fn       func()
	canceled atomic.Bool
}

// slot 是轮盘上的一个槽。独立加锁，避免推进时阻塞所有 Schedule。
type slot struct {
	mu   sync.Mutex
	jobs []*job
}

func (s *slot) add(j *job) {
	s.mu.Lock()
	s.jobs = append(s.jobs, j)
	s.mu.Unlock()
}

func (s *slot) take() []*job {
	s.mu.Lock()
	jobs := s.jobs
	s.jobs = nil
	s.mu.Unlock()
	return jobs
}

// Wheel 是时间轮。并发安全。
type Wheel struct {
	tick     time.Duration
	slots    []*slot
	interval time.Duration // tick × 槽数，一轮的跨度

	current atomic.Int64 // 上一个已处理的槽位下标
	stopCh  chan struct{}
	stopped atomic.Bool
	wg      sync.WaitGroup

	now func() time.Time
}

// Option 配置 Wheel。
type Option func(*Wheel)

// WithClock 注入时钟，仅供测试。
func WithClock(now func() time.Time) Option {
	return func(w *Wheel) {
		if now != nil {
			w.now = now
		}
	}
}

// New 创建时间轮。tick 是推进粒度，slotCount 是槽数；跨度 = tick × slotCount。
//
// 选择参数：心跳空闲 90s 的场景用 1s × 3600（覆盖 1 小时，延迟远小于跨度时
// 不会跨圈，重新入槽只有一次）。tick 越小精度越高，CPU 开销越大。
func New(tick time.Duration, slotCount int, opts ...Option) (*Wheel, error) {
	if tick <= 0 {
		return nil, fmt.Errorf("timewheel: tick 必须大于 0")
	}
	if slotCount <= 0 {
		return nil, fmt.Errorf("timewheel: slotCount 必须大于 0")
	}
	w := &Wheel{
		tick:     tick,
		slots:    make([]*slot, slotCount),
		interval: tick * time.Duration(slotCount),
		stopCh:   make(chan struct{}),
		now:      time.Now,
	}
	for i := range w.slots {
		w.slots[i] = &slot{}
	}
	for _, opt := range opts {
		opt(w)
	}
	return w, nil
}

// Start 启动推进 goroutine。
func (w *Wheel) Start() {
	w.wg.Add(1)
	go w.loop()
}

// Stop 停止推进并等待 goroutine 退出。未到期任务不再触发。可重复调用。
func (w *Wheel) Stop() {
	if w.stopped.CompareAndSwap(false, true) {
		close(w.stopCh)
	}
	w.wg.Wait()
}

// Schedule 注册 delay 后执行的一次性任务。fn 在时间轮 goroutine 中运行，
// 必须快速返回。wheel 已停止时返回的 Timer 处于取消态。
func (w *Wheel) Schedule(delay time.Duration, fn func()) *Timer {
	return w.ScheduleAt(w.now().Add(delay), fn)
}

// ScheduleAt 注册在 deadline 执行的一次性任务。过去的 deadline 等价于下一拍执行。
func (w *Wheel) ScheduleAt(deadline time.Time, fn func()) *Timer {
	j := &job{deadline: deadline, fn: fn}
	if w.stopped.Load() || fn == nil {
		j.canceled.Store(true)
		return &Timer{j: j}
	}
	w.slots[w.position(deadline)].add(j)
	return &Timer{j: j}
}

// position 计算 deadline 应落入的槽。
//
// current 是上一个已处理的槽：现在 current=0 刚处理完，下一个拍处理 1。
// delay 不足一拍的任务放 current+1，保证至多一拍内被扫到。
func (w *Wheel) position(deadline time.Time) int {
	steps := int(deadline.Sub(w.now()) / w.tick)
	if steps < 0 {
		steps = 0
	}
	n := len(w.slots)
	return (int(w.current.Load()) + 1 + steps) % n
}

// loop 每 tick 推进一格。
func (w *Wheel) loop() {
	defer w.wg.Done()
	ticker := time.NewTicker(w.tick)
	defer ticker.Stop()
	for {
		select {
		case <-ticker.C:
			w.advance()
		case <-w.stopCh:
			return
		}
	}
}

// advance 处理下一个槽：到期任务执行，未到期任务按 deadline 重新入槽。
func (w *Wheel) advance() {
	n := len(w.slots)
	pos := int((w.current.Load() + 1) % int64(n))
	w.current.Store(int64(pos))

	now := w.now()
	for _, j := range w.slots[pos].take() {
		if j.canceled.Load() {
			continue
		}
		if !now.Before(j.deadline) {
			w.run(j)
			continue
		}
		// 延迟长于轮盘跨度，或加入后被高负载延迟推进：按真实 deadline 重新入槽。
		w.slots[w.position(j.deadline)].add(j)
	}
}

// run 执行任务并隔离 panic——单个任务的 panic 不能杀死整个时间轮，
// 否则所有连接的心跳都会失效。
func (w *Wheel) run(j *job) {
	defer func() {
		if r := recover(); r != nil {
			logx.Default().Error("timewheel: 任务 panic", "panic", r)
		}
	}()
	j.fn()
}

// Timer 是已注册任务的句柄。
type Timer struct {
	j *job
}

// Cancel 取消任务，返回 false 表示任务已被取消过。
// 注意：已经（或正在）执行的任务无法撤销，这和 context.CancelFunc 一致。
func (t *Timer) Cancel() bool {
	if t == nil || t.j == nil {
		return false
	}
	return t.j.canceled.CompareAndSwap(false, true)
}

// Canceled 报告任务是否已被取消。
func (t *Timer) Canceled() bool {
	if t == nil || t.j == nil {
		return true
	}
	return t.j.canceled.Load()
}
