package snowflake_test

import (
	"errors"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/xiaofeng/im/server/pkg/snowflake"
)

var base = time.Date(2024, 6, 1, 12, 0, 0, 0, time.UTC)

// fixedClock 返回一个永远停在 t 的时钟。
func fixedClock(t time.Time) func() time.Time {
	return func() time.Time { return t }
}

func TestNewRejectsInvalidNode(t *testing.T) {
	for _, node := range []int64{-1, snowflake.MaxNode + 1} {
		if _, err := snowflake.New(node); !errors.Is(err, snowflake.ErrNodeID) {
			t.Errorf("New(%d) err = %v, want ErrNodeID", node, err)
		}
	}
	for _, node := range []int64{0, 1, snowflake.MaxNode} {
		if _, err := snowflake.New(node); err != nil {
			t.Errorf("New(%d) 不应报错: %v", node, err)
		}
	}
}

// 同一毫秒内序号从 0 递增，且 ID 严格递增。
func TestSequenceInSameMillisecond(t *testing.T) {
	n, err := snowflake.New(7, snowflake.WithClock(fixedClock(base)))
	if err != nil {
		t.Fatal(err)
	}

	prev := int64(0)
	for i := range 100 {
		id, err := n.Next()
		if err != nil {
			t.Fatalf("第 %d 次: %v", i, err)
		}
		if id <= prev {
			t.Fatalf("ID 未严格递增: %d <= %d", id, prev)
		}
		prev = id

		ts, node, seq := n.Decompose(id)
		if !ts.Equal(base) {
			t.Fatalf("时间戳 = %v, want %v", ts, base)
		}
		if node != 7 {
			t.Fatalf("节点号 = %d, want 7", node)
		}
		if seq != int64(i) {
			t.Fatalf("序列号 = %d, want %d", seq, i)
		}
	}
}

// 同一毫秒用尽 4096 个序号后，借下一毫秒继续，ID 保持递增且不重复。
func TestSequenceOverflowBorrowsNextMillisecond(t *testing.T) {
	n, err := snowflake.New(3, snowflake.WithClock(fixedClock(base)))
	if err != nil {
		t.Fatal(err)
	}

	var ids []int64
	for range 4097 {
		id, err := n.Next()
		if err != nil {
			t.Fatalf("生成失败: %v", err)
		}
		ids = append(ids, id)
	}

	if len(ids) != 4097 {
		t.Fatalf("生成了 %d 个 ID", len(ids))
	}
	for i := 1; i < len(ids); i++ {
		if ids[i] <= ids[i-1] {
			t.Fatalf("第 %d 个 ID 未递增", i)
		}
	}
	ts, _, seq := n.Decompose(ids[4096])
	if !ts.Equal(base.Add(time.Millisecond)) {
		t.Errorf("借位后的时间戳 = %v, want %v", ts, base.Add(time.Millisecond))
	}
	if seq != 0 {
		t.Errorf("借位后序列号 = %d, want 0", seq)
	}
}

// 时钟回拨超过上限必须拒绝发号，绝不能生成可能重复的 ID。
func TestClockRollbackBeyondLimit(t *testing.T) {
	calls := 0
	clock := func() time.Time {
		calls++
		if calls == 1 {
			return base.Add(100 * time.Millisecond)
		}
		return base
	}
	n, _ := snowflake.New(1, snowflake.WithClock(clock), snowflake.WithMaxBackward(5*time.Millisecond))

	if _, err := n.Next(); err != nil {
		t.Fatalf("首次发号失败: %v", err)
	}
	_, err := n.Next()
	if !errors.Is(err, snowflake.ErrClockRollback) {
		t.Fatalf("err = %v, want ErrClockRollback", err)
	}
}

// 回拨在允许范围内：等待时钟追上后继续发号。
func TestClockRollbackWithinLimitWaits(t *testing.T) {
	calls := 0
	clock := func() time.Time {
		calls++
		switch calls {
		case 1:
			return base.Add(5 * time.Millisecond)
		case 2:
			return base // 模拟 NTP 微调，回拨 5ms（恰等于上限）
		default:
			return base.Add(5 * time.Millisecond) // 休眠后追上
		}
	}
	n, _ := snowflake.New(1, snowflake.WithClock(clock), snowflake.WithMaxBackward(5*time.Millisecond))

	first, err := n.Next()
	if err != nil {
		t.Fatalf("首次发号失败: %v", err)
	}
	second, err := n.Next()
	if err != nil {
		t.Fatalf("小幅回拨应等待后成功，实际: %v", err)
	}
	if second <= first {
		t.Fatalf("ID 未递增: %d <= %d", second, first)
	}
	ts, _, seq := n.Decompose(second)
	if !ts.Equal(base.Add(5*time.Millisecond)) || seq != 1 {
		t.Errorf("等待后落在 %v seq=%d，want %v seq=1", ts, seq, base.Add(5*time.Millisecond))
	}
}

// 等待之后时钟仍然落后，说明是真回拨而不是微调，必须报错。
func TestClockRollbackStillBehindAfterWait(t *testing.T) {
	calls := 0
	clock := func() time.Time {
		calls++
		if calls == 1 {
			return base.Add(5 * time.Millisecond)
		}
		return base
	}
	n, _ := snowflake.New(1, snowflake.WithClock(clock))

	if _, err := n.Next(); err != nil {
		t.Fatalf("首次发号失败: %v", err)
	}
	if _, err := n.Next(); !errors.Is(err, snowflake.ErrClockRollback) {
		t.Fatalf("err = %v, want ErrClockRollback", err)
	}
}

func TestClockBeforeEpoch(t *testing.T) {
	before := snowflake.DefaultEpoch.Add(-time.Hour)
	n, err := snowflake.New(0, snowflake.WithClock(fixedClock(before)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := n.Next(); !errors.Is(err, snowflake.ErrClockBeforeEpoch) {
		t.Fatalf("err = %v, want ErrClockBeforeEpoch", err)
	}
}

// 时间戳超出 41 位（约 69 年后）必须报错，而不是溢出成负数。
func TestTimestampOverflow(t *testing.T) {
	far := base.Add(time.Duration(1<<41) * time.Millisecond)
	n, _ := snowflake.New(0, snowflake.WithClock(fixedClock(far)))
	if _, err := n.Next(); !errors.Is(err, snowflake.ErrTimestampOverflow) {
		t.Fatalf("err = %v, want ErrTimestampOverflow", err)
	}
}

func TestCustomEpoch(t *testing.T) {
	epoch := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	n, _ := snowflake.New(0, snowflake.WithEpoch(epoch), snowflake.WithClock(fixedClock(epoch.Add(time.Second))))

	id, err := n.Next()
	if err != nil {
		t.Fatal(err)
	}
	ts, _, _ := n.Decompose(id)
	if !ts.Equal(epoch.Add(time.Second)) {
		t.Errorf("时间戳 = %v, want %v", ts, epoch.Add(time.Second))
	}
}

// 并发下不能出现重复 ID，也不能因为竞态破坏顺序。
func TestConcurrentUniqueness(t *testing.T) {
	n, err := snowflake.New(42)
	if err != nil {
		t.Fatal(err)
	}

	const goroutines, perG = 8, 3000
	ids := make([]int64, 0, goroutines*perG)
	var mu sync.Mutex
	var wg sync.WaitGroup
	for range goroutines {
		wg.Go(func() {
			local := make([]int64, 0, perG)
			for range perG {
				id, err := n.Next()
				if err != nil {
					t.Errorf("并发发号失败: %v", err)
					return
				}
				local = append(local, id)
			}
			mu.Lock()
			ids = append(ids, local...)
			mu.Unlock()
		})
	}
	wg.Wait()

	if len(ids) != goroutines*perG {
		t.Fatalf("生成 %d 个，want %d", len(ids), goroutines*perG)
	}
	slices.Sort(ids)
	for i := 1; i < len(ids); i++ {
		if ids[i] == ids[i-1] {
			t.Fatalf("出现重复 ID: %d", ids[i])
		}
	}
}

func TestNextString(t *testing.T) {
	n, _ := snowflake.New(1)
	s, err := n.NextString()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := strconv.ParseInt(s, 10, 64); err != nil {
		t.Fatalf("NextString 结果不是十进制整数: %q", s)
	}
}

func TestDecomposeRoundTrip(t *testing.T) {
	n, _ := snowflake.New(snowflake.MaxNode, snowflake.WithClock(fixedClock(base)))
	id, err := n.Next()
	if err != nil {
		t.Fatal(err)
	}
	ts, node, seq := n.Decompose(id)
	if !ts.Equal(base) || node != snowflake.MaxNode || seq != 0 {
		t.Errorf("Decompose = (%v, %d, %d)", ts, node, seq)
	}
	// ID 必须是正数，方便直接存 MySQL BIGINT UNSIGNED / 走 JSON。
	if id <= 0 {
		t.Errorf("ID 应为正数，实际 %d", id)
	}
}

// 传入 nil 时钟或负的回拨上限时忽略，不能让生成器处于不可用状态。
func TestOptionsIgnoreInvalidValues(t *testing.T) {
	n, err := snowflake.New(0, snowflake.WithClock(nil), snowflake.WithMaxBackward(-time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := n.Next(); err != nil {
		t.Fatalf("无效选项后仍应可用: %v", err)
	}
}
