// Package shardmap 提供分片并发 Map，用于高并发读写场景（如连接管理器）。
//
// # 为什么不用 sync.Map
//
// sync.Map 适合「读多写少、key 集合稳定」的场景；连接管理器恰恰相反：
// 连接频繁上线（Set）和下线（Delete），sync.Map 的内部状态会退化。
// 分片 Map 把 key 空间切成固定数量的小 map，每片独立加锁，
// 竞争概率降为 1/N，且实现透明、可预测。
//
// # 用法
//
//	conns := shardmap.NewString[*Conn](64)
//	conns.Set(uid, c)
//	c, ok := conns.Get(uid)
//
// Range 是尽力而为的遍历：不持有全局锁，不保证快照一致性。
package shardmap

import (
	"fmt"
	"hash/maphash"
	"sync"
)

// shard 是一片带锁的 map。
type shard[K comparable, V any] struct {
	mu sync.RWMutex
	m  map[K]V
}

// Map 是分片并发 Map。并发安全。
type Map[K comparable, V any] struct {
	shards []shard[K, V]
	hash   func(K) uint64
}

// New 创建分片 Map。shardCount 建议为 2 的幂（如 64），
// 不小于 CPU 核数，也不大到浪费内存（每片是一个 map 头）。
// hash 必须对同一 key 稳定返回同一值，否则数据会「丢失」。
func New[K comparable, V any](shardCount int, hash func(K) uint64) (*Map[K, V], error) {
	if shardCount <= 0 {
		return nil, fmt.Errorf("shardmap: shardCount 必须大于 0")
	}
	if hash == nil {
		return nil, fmt.Errorf("shardmap: hash 不能为 nil")
	}
	m := &Map[K, V]{
		shards: make([]shard[K, V], shardCount),
		hash:   hash,
	}
	for i := range m.shards {
		m.shards[i].m = make(map[K]V)
	}
	return m, nil
}

// NewString 创建 string key 的分片 Map，hash 用 maphash（进程内随机种子，
// 防 HashDoS）。
func NewString[V any](shardCount int) (*Map[string, V], error) {
	seed := maphash.MakeSeed()
	return New[string, V](shardCount, func(s string) uint64 {
		return maphash.String(seed, s)
	})
}

func (m *Map[K, V]) shardOf(key K) *shard[K, V] {
	return &m.shards[m.hash(key)%uint64(len(m.shards))]
}

// Get 读取。
func (m *Map[K, V]) Get(key K) (V, bool) {
	s := m.shardOf(key)
	s.mu.RLock()
	v, ok := s.m[key]
	s.mu.RUnlock()
	return v, ok
}

// Set 写入。
func (m *Map[K, V]) Set(key K, value V) {
	s := m.shardOf(key)
	s.mu.Lock()
	s.m[key] = value
	s.mu.Unlock()
}

// Delete 删除。
func (m *Map[K, V]) Delete(key K) {
	s := m.shardOf(key)
	s.mu.Lock()
	delete(s.m, key)
	s.mu.Unlock()
}

// DeleteIf 条件删除：当前值存在且 cond(cur) 为 true 时才删除，整个过程
// 持有分片锁，是原子的「比较-删除」。cond 在锁内执行，必须快速返回、
// 不得回调本 Map 的其他方法（会自锁）。
func (m *Map[K, V]) DeleteIf(key K, cond func(cur V) bool) bool {
	s := m.shardOf(key)
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, ok := s.m[key]
	if !ok || !cond(cur) {
		return false
	}
	delete(s.m, key)
	return true
}

// Upsert 原子地「查看旧值 → 决定新值 → 写入」：fn 在分片写锁内被调用，
// 返回要写入的值；同时把旧值和是否存在带出来。
// fn 必须快速返回、不得回调本 Map 的任何方法（会自锁）。
// 用于需要「同一 key 的并发写必须串行裁决」的场景，如连接管理器的
// 同设备替换：并发的两次 Add 只有一个能裁决出「被替换者」。
func (m *Map[K, V]) Upsert(key K, fn func(old V, ok bool) V) (old V, replaced bool) {
	s := m.shardOf(key)
	s.mu.Lock()
	defer s.mu.Unlock()
	old, replaced = s.m[key]
	s.m[key] = fn(old, replaced)
	return old, replaced
}

// Len 返回元素总数（对各片求和，遍历期间可能有并发修改，结果为近似值）。
func (m *Map[K, V]) Len() int {
	n := 0
	for i := range m.shards {
		s := &m.shards[i]
		s.mu.RLock()
		n += len(s.m)
		s.mu.RUnlock()
	}
	return n
}

// Range 遍历所有元素。fn 返回 false 时停止。
// 逐片加锁：遍历时其他 goroutine 的读写不会被阻塞太久，
// 但可能看到其他片更新后的数据（无快照语义）。
func (m *Map[K, V]) Range(fn func(K, V) bool) {
	for i := range m.shards {
		s := &m.shards[i]
		s.mu.RLock()
		for k, v := range s.m {
			if !fn(k, v) {
				s.mu.RUnlock()
				return
			}
		}
		s.mu.RUnlock()
	}
}
