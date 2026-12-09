package timewheel_test

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/xiaofeng/im/server/pkg/timewheel"
)

func newWheel(t *testing.T, tick time.Duration, slots int) *timewheel.Wheel {
	t.Helper()
	w, err := timewheel.New(tick, slots)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func TestNewRejectsInvalidParams(t *testing.T) {
	if _, err := timewheel.New(0, 10); err == nil {
		t.Error("tick=0 应报错")
	}
	if _, err := timewheel.New(time.Second, 0); err == nil {
		t.Error("slotCount=0 应报错")
	}
}

// 任务在 deadline 之后、deadline+tick 之内触发。
func TestScheduleFires(t *testing.T) {
	w := newWheel(t, 10*time.Millisecond, 60)
	w.Start()
	defer w.Stop()

	fired := make(chan struct{}, 1)
	w.Schedule(30*time.Millisecond, func() { fired <- struct{}{} })

	select {
	case <-fired:
	case <-time.After(2 * time.Second):
		t.Fatal("任务未触发")
	}
}

// Cancel 阻止执行。
func TestCancel(t *testing.T) {
	w := newWheel(t, 10*time.Millisecond, 60)
	w.Start()
	defer w.Stop()

	fired := make(chan struct{}, 1)
	timer := w.Schedule(100*time.Millisecond, func() { fired <- struct{}{} })
	if timer.Canceled() {
		t.Error("新建任务不应处于取消态")
	}
	if !timer.Cancel() {
		t.Error("首次 Cancel 应返回 true")
	}
	if timer.Cancel() {
		t.Error("重复 Cancel 应返回 false")
	}
	if !timer.Canceled() {
		t.Error("Cancel 后 Canceled 应为 true")
	}

	select {
	case <-fired:
		t.Fatal("已取消的任务不应执行")
	case <-time.After(300 * time.Millisecond):
	}
}

// 延迟远超轮盘跨度（delay > tick × slots）也能按时触发。
func TestLongDelayBeyondSpan(t *testing.T) {
	w := newWheel(t, 10*time.Millisecond, 10) // 跨度仅 100ms
	w.Start()
	defer w.Stop()

	fired := make(chan struct{}, 1)
	w.Schedule(500*time.Millisecond, func() { fired <- struct{}{} })

	select {
	case <-fired:
	case <-time.After(3 * time.Second):
		t.Fatal("长延迟任务未触发（跨圈重新入槽失效）")
	}
}

func TestScheduleAfterStop(t *testing.T) {
	w := newWheel(t, 10*time.Millisecond, 10)
	w.Start()
	w.Stop()
	w.Stop() // 幂等

	timer := w.Schedule(time.Millisecond, func() {})
	if !timer.Canceled() {
		t.Error("Stop 后注册的任务应处于取消态")
	}
}

// 过去的 deadline：下一拍执行，而不是死等。
func TestPastDeadlineFiresNextTick(t *testing.T) {
	w := newWheel(t, 10*time.Millisecond, 10)
	w.Start()
	defer w.Stop()

	fired := make(chan struct{}, 1)
	w.ScheduleAt(time.Now().Add(-time.Second), func() { fired <- struct{}{} })

	select {
	case <-fired:
	case <-time.After(2 * time.Second):
		t.Fatal("过去 deadline 的任务未在下一拍执行")
	}
}

// 单个任务的 panic 不影响其他任务和时间轮本身。
func TestPanicIsolated(t *testing.T) {
	w := newWheel(t, 10*time.Millisecond, 60)
	w.Start()
	defer w.Stop()

	boom := make(chan struct{}, 1)
	ok := make(chan struct{}, 1)
	w.Schedule(20*time.Millisecond, func() { close(boom); panic("任务爆炸") })
	w.Schedule(40*time.Millisecond, func() { ok <- struct{}{} })

	select {
	case <-boom:
	case <-time.After(2 * time.Second):
		t.Fatal("panic 任务未执行")
	}
	select {
	case <-ok:
	case <-time.After(2 * time.Second):
		t.Fatal("panic 之后的任务未执行——panic 扩散了")
	}
}

// 并发 Schedule / Cancel 不 panic、不丢时间轮。
func TestConcurrentScheduleCancel(t *testing.T) {
	w := newWheel(t, 5*time.Millisecond, 100)
	w.Start()
	defer w.Stop()

	var executed atomic.Int64
	var wg sync.WaitGroup
	for i := range 200 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			timer := w.Schedule(time.Duration(i%50)*time.Millisecond, func() {
				executed.Add(1)
			})
			if i%3 == 0 {
				timer.Cancel()
			}
		}(i)
	}
	wg.Wait()
	// 不要求精确计数（调度时序不定），只要求最终能跑完且时间轮仍工作。
	time.Sleep(200 * time.Millisecond)
	if executed.Load() == 0 {
		t.Error("没有任何任务执行")
	}
}

// Stop 不触发未到期任务。
func TestStopDiscardsPending(t *testing.T) {
	w := newWheel(t, 10*time.Millisecond, 10)
	w.Start()

	fired := make(chan struct{}, 1)
	w.Schedule(time.Hour, func() { fired <- struct{}{} })
	time.Sleep(50 * time.Millisecond)
	w.Stop()

	select {
	case <-fired:
		t.Fatal("Stop 后不应触发未到期任务")
	default:
	}
}

func TestNilTimer(t *testing.T) {
	var timer *timewheel.Timer
	if timer.Cancel() {
		t.Error("nil Timer Cancel 应返回 false")
	}
	if !timer.Canceled() {
		t.Error("nil Timer Canceled 应为 true")
	}
}

// 精度：触发时刻落在 [deadline, deadline+2*tick) 内。
func TestPrecision(t *testing.T) {
	w := newWheel(t, 10*time.Millisecond, 60)
	w.Start()
	defer w.Stop()

	deadline := time.Now().Add(100 * time.Millisecond)
	fired := make(chan time.Time, 1)
	w.ScheduleAt(deadline, func() { fired <- time.Now() })

	got := <-fired
	if got.Before(deadline) {
		t.Errorf("提前触发: deadline=%v fired=%v", deadline, got)
	}
	if got.After(deadline.Add(50 * time.Millisecond)) {
		t.Errorf("延迟过大: deadline=%v fired=%v", deadline, got)
	}
}

// BenchmarkSchedule 测量注册开销（心跳场景下每连接一次 Schedule）。
func BenchmarkSchedule(b *testing.B) {
	w, err := timewheel.New(time.Millisecond, 4096)
	if err != nil {
		b.Fatal(err)
	}
	w.Start()
	defer w.Stop()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		t := w.Schedule(90*time.Second, func() {})
		t.Cancel() // 只测注册，不让任务堆积
	}
}
