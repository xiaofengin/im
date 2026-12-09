// Package connmanager 维护网关进程内的连接索引。
//
// # 三个索引
//
//   - byID：conn_id → Conn，O(1) 精确查找（下行推送按路由表拿到 conn_id 时用）；
//   - byDevice：uid + "\x00" + device_id → Conn，一用户一设备最多一条连接，
//     同设备重连时 Add 返回被替换的旧连接，由上层踢下线（关闭码 4005）；
//   - byUID：uid → 该用户全部连接的集合，广播 / 全端踢下线用。
//
// # 为什么删除全是「比对删除」
//
// 快速重连的时序：新连接 Add（替换 byDevice 里的旧连接）→ 旧连接的 onClose
// 回调触发 → 若此时按 key 盲删，会把新连接一起删掉，路由指向已死的连接。
// 因此 Remove 只在「存的就是这条连接」时才删。验收标准里
// 「快速重连 1000 次，路由始终指向最新连接」就是这个竞态的压测。
//
// 所有索引基于 P1-6 的 shardmap，固定 256 分片（单网关 5 万连接规模下
// 分片锁竞争可忽略）。
package connmanager

import (
	"errors"
	"fmt"
	"sync"

	"github.com/xiaofeng/im/server/internal/gateway/conn"
	"github.com/xiaofeng/im/server/pkg/shardmap"
)

// shardCount 是三个索引共同的分片数。256 是 2 的幂，5 万连接平均每片 ~200 条。
const shardCount = 256

// 预定义错误。
var (
	// ErrNotAuthed 表示连接还没有通过鉴权（Meta 里没有 uid/device_id），
	// 不允许进入索引——未鉴权连接无路由意义，且会污染 byDevice。
	ErrNotAuthed = errors.New("connmanager: 连接未鉴权")
)

// uidConns 是一个用户的连接集合，自带小锁。
// 挂在 byUID 分片里，指针在集合空时回收。
type uidConns struct {
	mu sync.Mutex
	m  map[int64]conn.Conn // conn_id → Conn
}

// Manager 是进程内连接索引。并发安全。
//
// 锁顺序：devMu[device key] → 各 shardmap 分片锁 → uidConns.mu。
// Get / ByUID / Range 只碰后两层，绝不反过来拿 devMu，因此无死锁。
type Manager struct {
	byID    *shardmap.Map[int64, conn.Conn]
	byDev   *shardmap.Map[string, conn.Conn]
	byUID   *shardmap.Map[string, *uidConns]
	devKeys *shardmap.Map[int64, string] // conn_id → device 索引的 key，删除时反查

	// devMu 按 device key 串行化 Add/Remove。同一设备的连接替换
	// 涉及多张索引表，必须整体串行，否则两个索引之间的间隙会留下
	// 悬挂条目（竞态压测能稳定复现：摘除发生在写入完成之前）。
	// 不同 key 落到同一把锁只是多串行化，不影响正确性。
	devMu [shardCount]sync.Mutex
}

// devLock 返回 device key 对应的互斥锁。
func (m *Manager) devLock(key string) *sync.Mutex {
	return &m.devMu[uint64(fnv32a(key))%shardCount]
}

// fnv32a 是 FNV-1a 32 位哈希，只用于把 key 均分到 devMu。
func fnv32a(s string) uint32 {
	const offset32, prime32 = 2166136261, 16777619
	h := uint32(offset32)
	for i := 0; i < len(s); i++ {
		h ^= uint32(s[i])
		h *= prime32
	}
	return h
}

// New 创建空的连接管理器。
func New() (*Manager, error) {
	var err error
	m := &Manager{}
	if m.byID, err = shardmap.New[int64, conn.Conn](shardCount, hashInt64); err != nil {
		return nil, err
	}
	if m.byDev, err = shardmap.NewString[conn.Conn](shardCount); err != nil {
		return nil, err
	}
	if m.byUID, err = shardmap.NewString[*uidConns](shardCount); err != nil {
		return nil, err
	}
	if m.devKeys, err = shardmap.New[int64, string](shardCount, hashInt64); err != nil {
		return nil, err
	}
	return m, nil
}

func hashInt64(v int64) uint64 { return uint64(v) * 0x9E3779B97F4A7C15 }

func deviceKey(uid, deviceID string) string {
	return uid + "\x00" + deviceID
}

// Add 把一条已鉴权连接放入索引。
// 同一 uid+device_id 已存在连接时返回被替换的旧连接（ok=true），
// 由上层负责踢它下线；旧连接随后走到 onClose 时 Remove 是比对删除，
// 不会误删新连接。
//
// 同一 device key 的 Add/Remove 由 devMu 串行：连接替换横跨多张索引表，
// 必须整体原子，否则「旧连接的摘除」与「新连接的写入」交错，
// 会在 byID / byUID 里留下再也清不掉的悬挂条目
// （竞态压测 TestRapidReconnectRace 能稳定复现）。
func (m *Manager) Add(c conn.Conn) (old conn.Conn, ok bool, err error) {
	meta := c.Meta()
	if meta.UID == "" || meta.DeviceID == "" {
		return nil, false, ErrNotAuthed
	}

	key := deviceKey(meta.UID, meta.DeviceID)
	lk := m.devLock(key)
	lk.Lock()
	defer lk.Unlock()

	var evicted conn.Conn
	m.byDev.Upsert(key, func(prev conn.Conn, existed bool) conn.Conn {
		if existed {
			evicted = prev
		}
		return c
	})
	if evicted != nil {
		m.removeLocked(evicted) // 旧连接从其余索引摘除
		old, ok = evicted, true
	}

	m.byID.Set(c.ID(), c)
	m.devKeys.Set(c.ID(), key)

	uc, _ := m.byUID.Get(meta.UID)
	if uc == nil {
		uc = &uidConns{m: make(map[int64]conn.Conn)}
		m.byUID.Set(meta.UID, uc)
	}
	uc.mu.Lock()
	uc.m[c.ID()] = c
	uc.mu.Unlock()

	return old, ok, nil
}

// Get 按连接 ID 查找。
func (m *Manager) Get(id int64) (conn.Conn, bool) {
	return m.byID.Get(id)
}

// GetByDevice 按 uid + device_id 查找该设备的当前连接。
func (m *Manager) GetByDevice(uid, deviceID string) (conn.Conn, bool) {
	return m.byDev.Get(deviceKey(uid, deviceID))
}

// ByUID 返回某用户的全部连接（快照切片，可安全遍历）。
func (m *Manager) ByUID(uid string) []conn.Conn {
	uc, ok := m.byUID.Get(uid)
	if !ok || uc == nil {
		return nil
	}
	uc.mu.Lock()
	out := make([]conn.Conn, 0, len(uc.m))
	for _, c := range uc.m {
		out = append(out, c)
	}
	uc.mu.Unlock()
	return out
}

// Remove 把连接从索引摘除。采用比对删除：三个索引里存的必须
// 就是这条连接才删，防止快速重连时旧连接的关闭回调误删新连接。
// 返回是否真的摘掉了东西（同一连接重复 Remove 返回 false）。
func (m *Manager) Remove(c conn.Conn) bool {
	key, ok := m.devKeys.Get(c.ID())
	if !ok {
		meta := c.Meta()
		if meta.UID == "" || meta.DeviceID == "" {
			// 从未 Add 成功的连接，只可能有 byID 残留（不存在），直接查删。
			if cur, ok := m.byID.Get(c.ID()); ok && cur == c {
				m.byID.Delete(c.ID())
				return true
			}
			return false
		}
		key = deviceKey(meta.UID, meta.DeviceID)
	}
	lk := m.devLock(key)
	lk.Lock()
	defer lk.Unlock()
	return m.removeLocked(c)
}

// removeLocked 是 Add（替换路径）与 Remove 共用的摘除逻辑。
// 调用方必须已持有该连接 device key 的 devMu 锁。
func (m *Manager) removeLocked(c conn.Conn) bool {
	removed := false

	if cur, ok := m.byID.Get(c.ID()); ok && cur == c {
		m.byID.Delete(c.ID())
		removed = true
	}

	key, ok := m.devKeys.Get(c.ID())
	if ok {
		if cur, ok := m.byDev.Get(key); ok && cur == c {
			m.byDev.Delete(key)
			removed = true
		}
		m.devKeys.Delete(c.ID())
	} // 无 devKeys 说明从未 Add 成功，byDev/byUID 里不会有它

	meta := c.Meta()
	if uc, ok := m.byUID.Get(meta.UID); ok && uc != nil {
		uc.mu.Lock()
		if cur, ok := uc.m[c.ID()]; ok && cur == c {
			delete(uc.m, c.ID())
			removed = true
		}
		empty := len(uc.m) == 0
		uc.mu.Unlock()
		if empty {
			// 集合空了回收指针。极端竞态下可能删掉别人刚放入的新集合——
			// 但新集合非空（刚放入），DeleteIf 不成立，不会误删。
			m.byUID.DeleteIf(meta.UID, func(cur *uidConns) bool {
				if cur != uc {
					return false
				}
				cur.mu.Lock()
				defer cur.mu.Unlock()
				return len(cur.m) == 0
			})
		}
	}

	return removed
}

// Len 返回索引中的连接总数（近似值，遍历期间可能有并发增删）。
func (m *Manager) Len() int { return m.byID.Len() }

// Range 遍历全部连接，fn 返回 false 时停止。
// 逐片加锁、无快照语义（同 shardmap.Range）。
func (m *Manager) Range(fn func(conn.Conn) bool) {
	m.byID.Range(func(_ int64, c conn.Conn) bool {
		return fn(c)
	})
}

// String 用于调试输出。
func (m *Manager) String() string {
	return fmt.Sprintf("ConnManager(%d conns)", m.Len())
}
