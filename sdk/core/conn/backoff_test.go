package conn

import (
	"sync"
	"testing"
	"time"
)

func TestBackoffSequenceAndJitter(t *testing.T) {
	b, err := NewBackoff(BackoffOptions{Random: func() float64 { return 0.5 }})
	if err != nil {
		t.Fatal(err)
	}
	want := []time.Duration{
		0, time.Second, 2 * time.Second, 4 * time.Second, 8 * time.Second,
		16 * time.Second, 32 * time.Second, 60 * time.Second, 60 * time.Second,
	}
	for i, expected := range want {
		if got := b.Next(); got != expected {
			t.Fatalf("第 %d 次 Next = %v, want %v", i+1, got, expected)
		}
	}
}

func TestBackoffJitterBoundsAndCap(t *testing.T) {
	for name, tc := range map[string]struct {
		random float64
		want   time.Duration
	}{
		"下界": {random: 0, want: 800 * time.Millisecond},
		"上界": {random: 1, want: 1200 * time.Millisecond},
	} {
		t.Run(name, func(t *testing.T) {
			b, err := NewBackoff(BackoffOptions{Random: func() float64 { return tc.random }})
			if err != nil {
				t.Fatal(err)
			}
			if got := b.Next(); got != 0 {
				t.Fatalf("首次 = %v", got)
			}
			if got := b.Next(); got != tc.want {
				t.Fatalf("抖动后 = %v, want %v", got, tc.want)
			}
		})
	}
	b, _ := NewBackoff(BackoffOptions{Initial: 50 * time.Second, Random: func() float64 { return 1 }})
	_ = b.Next()
	if got := b.Next(); got != 60*time.Second {
		t.Fatalf("抖动后超过上限: %v", got)
	}
}

func TestBackoffStablePeriodAndReset(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	now := start
	b, err := NewBackoff(BackoffOptions{
		Random: func() float64 { return 0.5 },
		Now:    func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = b.Next()
	if got := b.Next(); got != time.Second {
		t.Fatalf("初始第二次 = %v", got)
	}
	b.MarkConnected(start)
	now = start.Add(59 * time.Second)
	if got := b.Next(); got != 2*time.Second {
		t.Fatalf("稳定 59 秒应保留进度: %v", got)
	}
	now = start.Add(60 * time.Second)
	if got := b.Next(); got != 0 {
		t.Fatalf("稳定 60 秒应清零: %v", got)
	}
	if got := b.Next(); got != time.Second {
		t.Fatalf("清零后应重新开始: %v", got)
	}
	b.Reset()
	if got := b.Next(); got != 0 {
		t.Fatalf("Reset 后 = %v", got)
	}

	var nilBackoff *Backoff
	nilBackoff.Reset()
	nilBackoff.MarkConnected(now)
	if nilBackoff.Next() != 0 {
		t.Fatal("nil Backoff 应返回 0")
	}
}

func TestBackoffConcurrent(t *testing.T) {
	b, err := NewBackoff(BackoffOptions{Random: func() float64 { return 0.5 }})
	if err != nil {
		t.Fatal(err)
	}
	errCh := make(chan time.Duration, 32)
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			for i := range 100 {
				if delay := b.Next(); delay < 0 || delay > 60*time.Second {
					errCh <- delay
					return
				}
				if i%10 == 0 {
					b.MarkConnected(time.Now())
				}
				if i%25 == 0 {
					b.Reset()
				}
			}
		})
	}
	wg.Wait()
	close(errCh)
	for delay := range errCh {
		t.Fatalf("并发退避值异常: %v", delay)
	}
}

func TestBackoffValidation(t *testing.T) {
	for name, opts := range map[string]BackoffOptions{
		"负初始值":  {Initial: -1},
		"负最大值":  {Max: -1},
		"负稳定期":  {Stable: -1},
		"初始超上限": {Initial: 2, Max: 1},
		"倍数过小":  {Multiplier: 0.5},
		"负抖动":   {Jitter: -0.1},
		"抖动过大":  {Jitter: 1.1},
	} {
		t.Run(name, func(t *testing.T) {
			if _, err := NewBackoff(opts); err == nil {
				t.Fatal("非法配置应报错")
			}
		})
	}
}
