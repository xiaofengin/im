package shardmap_test

import (
	"fmt"
	"sync"
	"testing"

	"github.com/xiaofeng/im/server/pkg/shardmap"
)

func TestBasicOps(t *testing.T) {
	m, err := shardmap.NewString[int](16)
	if err != nil {
		t.Fatal(err)
	}

	if got := m.Len(); got != 0 {
		t.Errorf("Len = %d, want 0", got)
	}
	m.Set("a", 1)
	m.Set("b", 2)
	if got := m.Len(); got != 2 {
		t.Errorf("Len = %d, want 2", got)
	}
	if v, ok := m.Get("a"); !ok || v != 1 {
		t.Errorf("Get(a) = %d,%v", v, ok)
	}
	if _, ok := m.Get("missing"); ok {
		t.Error("不存在的 key 不应命中")
	}
	m.Set("a", 100) // 覆盖
	if v, _ := m.Get("a"); v != 100 {
		t.Errorf("覆盖后 Get(a) = %d, want 100", v)
	}
	m.Delete("a")
	if _, ok := m.Get("a"); ok {
		t.Error("Delete 后不应命中")
	}
	if got := m.Len(); got != 1 {
		t.Errorf("Delete 后 Len = %d, want 1", got)
	}
}

func TestNewRejectsInvalid(t *testing.T) {
	if _, err := shardmap.New[string, int](0, nil); err == nil {
		t.Error("shardCount=0 应报错")
	}
	if _, err := shardmap.New[string, int](4, nil); err == nil {
		t.Error("hash=nil 应报错")
	}
}

// 同一 key 必须稳定落在同一分片，否则 Get 会丢数据。
func TestStableHash(t *testing.T) {
	m, _ := shardmap.NewString[int](8)
	for i := range 1000 {
		key := fmt.Sprintf("uid-%d", i)
		m.Set(key, i)
	}
	for i := range 1000 {
		key := fmt.Sprintf("uid-%d", i)
		if v, ok := m.Get(key); !ok || v != i {
			t.Fatalf("Get(%s) = %d,%v, want %d,true", key, v, ok, i)
		}
	}
}

func TestRange(t *testing.T) {
	m, _ := shardmap.NewString[int](4)
	m.Set("x", 1)
	m.Set("y", 2)
	m.Set("z", 3)

	sum := 0
	count := 0
	m.Range(func(_ string, v int) bool {
		sum += v
		count++
		return true
	})
	if count != 3 || sum != 6 {
		t.Errorf("Range count=%d sum=%d, want 3/6", count, sum)
	}

	// 返回 false 提前停止。
	stops := 0
	m.Range(func(_ string, _ int) bool {
		stops++
		return false
	})
	if stops != 1 {
		t.Errorf("提前停止应只执行 1 次, 实际 %d", stops)
	}
}

// 并发读写：用 -race 跑，且计数必须守恒。
func TestConcurrent(t *testing.T) {
	m, _ := shardmap.NewString[int](64)
	const goroutines, perG = 16, 500
	var wg sync.WaitGroup
	for g := range goroutines {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := range perG {
				key := fmt.Sprintf("g%d-%d", g, i%50)
				m.Set(key, i)
				m.Get(key)
				if i%7 == 0 {
					m.Delete(key)
				}
			}
		}(g)
	}
	wg.Wait()

	if got := m.Len(); got == 0 {
		t.Error("并发写入后不应为空")
	}
}

// BenchmarkShards 对比分片数量对并发吞吐的影响，也是 shardmap 存在价值的证据。
func BenchmarkShards(b *testing.B) {
	for _, n := range []int{1, 16, 64, 256} {
		m, _ := shardmap.NewString[int](n)
		b.Run(fmt.Sprintf("shards-%d", n), func(b *testing.B) {
			b.ReportAllocs()
			var wg sync.WaitGroup
			workers := 16
			per := b.N / workers
			for w := range workers {
				wg.Add(1)
				go func(w int) {
					defer wg.Done()
					for i := range per {
						key := fmt.Sprintf("worker-%d-key-%d", w, i%100)
						m.Set(key, i)
						m.Get(key)
					}
				}(w)
			}
			wg.Wait()
		})
	}
}

func TestDeleteIf(t *testing.T) {
	m, err := shardmap.NewString[int](8)
	if err != nil {
		t.Fatal(err)
	}
	m.Set("k", 1)

	// 条件不满足：不删。
	if m.DeleteIf("k", func(v int) bool { return v == 2 }) {
		t.Error("cond=false 时不应删除")
	}
	if _, ok := m.Get("k"); !ok {
		t.Error("cond=false 后 key 丢失")
	}

	// 条件满足：删。
	if !m.DeleteIf("k", func(v int) bool { return v == 1 }) {
		t.Error("cond=true 时应删除")
	}
	if _, ok := m.Get("k"); ok {
		t.Error("删除后 key 仍存在")
	}

	// 不存在的 key：false，cond 不被调用。
	called := false
	if m.DeleteIf("absent", func(v int) bool { called = true; return true }) {
		t.Error("不存在的 key 应返回 false")
	}
	if called {
		t.Error("不存在的 key 不应调用 cond")
	}
}

func TestUpsert(t *testing.T) {
	m, err := shardmap.NewString[int](8)
	if err != nil {
		t.Fatal(err)
	}

	// 首次插入：无旧值。
	old, replaced := m.Upsert("k", func(prev int, ok bool) int {
		if ok {
			t.Error("首次插入不应看到旧值")
		}
		return 10
	})
	if replaced {
		t.Error("首次插入 replaced 应为 false")
	}
	if v, _ := m.Get("k"); v != 10 {
		t.Errorf("v = %d, want 10", v)
	}

	// 再次 Upsert：看到旧值并覆盖。
	old, replaced = m.Upsert("k", func(prev int, ok bool) int {
		if !ok || prev != 10 {
			t.Errorf("prev = %d, %v, want 10, true", prev, ok)
		}
		return prev + 1
	})
	if !replaced || old != 10 {
		t.Errorf("old = %d, replaced = %v, want 10, true", old, replaced)
	}
	if v, _ := m.Get("k"); v != 11 {
		t.Errorf("v = %d, want 11", v)
	}
}
