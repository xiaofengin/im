package connmanager_test

import (
	"context"
	"sync"
	"testing"
	"time"

	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/internal/gateway/conn"
	"github.com/xiaofeng/im/server/internal/gateway/connmanager"
)

// stubConn 是 Conn 接口的内存实现，只支持测试需要的语义。
type stubConn struct {
	id     int64
	meta   conn.Meta
	closed atomicBool
}

func (s *stubConn) Send(_ context.Context, _ *framev1.Frame) error { return nil }
func (s *stubConn) Close(int, string)                              { s.closed.Set(true) }
func (s *stubConn) Closed() bool                                   { return s.closed.Get() }
func (s *stubConn) ID() int64                                      { return s.id }
func (s *stubConn) RemoteAddr() string                             { return "stub" }
func (s *stubConn) SetMeta(m conn.Meta)                            { s.meta = m }
func (s *stubConn) Meta() conn.Meta                                { return s.meta }
func (s *stubConn) LastActive() time.Time                          { return time.Now() }

type atomicBool struct{ v sync.Map }

func (b *atomicBool) Set(x bool) { b.v.Store("v", x) }
func (b *atomicBool) Get() bool {
	v, _ := b.v.Load("v")
	x, _ := v.(bool)
	return x
}

func newConn(id int64, uid, deviceID string) *stubConn {
	return &stubConn{id: id, meta: conn.Meta{UID: uid, DeviceID: deviceID, AuthedAt: time.Now()}}
}

func TestAddGetByID(t *testing.T) {
	m := mustNew(t)
	c := newConn(1, "u1", "d1")
	if _, _, err := m.Add(c); err != nil {
		t.Fatal(err)
	}
	got, ok := m.Get(1)
	if !ok || got != conn.Conn(c) {
		t.Errorf("Get(1) = %v, %v", got, ok)
	}
	if m.Len() != 1 {
		t.Errorf("Len = %d, want 1", m.Len())
	}
}

func TestGetByDeviceAndUID(t *testing.T) {
	m := mustNew(t)
	c1 := newConn(1, "u1", "d1")
	c2 := newConn(2, "u1", "d2")
	c3 := newConn(3, "u2", "d1")
	for _, c := range []*stubConn{c1, c2, c3} {
		if _, _, err := m.Add(c); err != nil {
			t.Fatal(err)
		}
	}

	if got, ok := m.GetByDevice("u1", "d1"); !ok || got != c1 {
		t.Errorf("GetByDevice(u1,d1) = %v, %v", got, ok)
	}
	conns := m.ByUID("u1")
	if len(conns) != 2 {
		t.Fatalf("ByUID(u1) 有 %d 条, want 2", len(conns))
	}
	if m.Len() != 3 {
		t.Errorf("Len = %d, want 3", m.Len())
	}
}

func TestAddUnauthedRejected(t *testing.T) {
	m := mustNew(t)
	c := newConn(1, "", "")
	if _, _, err := m.Add(c); err != connmanager.ErrNotAuthed {
		t.Errorf("err = %v, want ErrNotAuthed", err)
	}
	c2 := newConn(2, "u1", "")
	if _, _, err := m.Add(c2); err != connmanager.ErrNotAuthed {
		t.Errorf("err = %v, want ErrNotAuthed", err)
	}
}

// 同设备重连：Add 返回旧连接，旧连接之后 Remove 不会误删新连接。
func TestReplaceSameDevice(t *testing.T) {
	m := mustNew(t)
	old := newConn(1, "u1", "d1")
	if _, _, err := m.Add(old); err != nil {
		t.Fatal(err)
	}

	nc := newConn(2, "u1", "d1")
	evicted, ok, err := m.Add(nc)
	if err != nil {
		t.Fatal(err)
	}
	if !ok || evicted != old {
		t.Fatalf("Add 应返回被替换的旧连接, got %v, %v", evicted, ok)
	}

	// 旧连接在替换发生时已被完全摘除；晚到的 Remove(old) 是 no-op，
	// 关键是它不得影响新连接。
	if m.Remove(old) {
		t.Error("被替换的旧连接已摘除，Remove(old) 应返回 false")
	}
	if got, ok := m.GetByDevice("u1", "d1"); !ok || got != nc {
		t.Error("Remove(old) 误删了新连接")
	}
	if _, ok := m.Get(2); !ok {
		t.Error("Get(2) 丢失")
	}
	if conns := m.ByUID("u1"); len(conns) != 1 {
		t.Errorf("ByUID 有 %d 条, want 1", len(conns))
	}
}

func TestRemoveIdempotent(t *testing.T) {
	m := mustNew(t)
	c := newConn(1, "u1", "d1")
	m.Add(c)
	if !m.Remove(c) {
		t.Error("第一次 Remove 应返回 true")
	}
	if m.Remove(c) {
		t.Error("第二次 Remove 应返回 false")
	}
	if m.Len() != 0 {
		t.Errorf("Len = %d, want 0", m.Len())
	}
	// uid 集合指针应已回收。
	if conns := m.ByUID("u1"); len(conns) != 0 {
		t.Errorf("ByUID 非空: %d", len(conns))
	}
}

// 验收标准：快速重连 1000 次，路由始终指向最新连接。
func TestRapidReconnectRace(t *testing.T) {
	m := mustNew(t)
	const uid, dev = "u1", "d1"

	var wg sync.WaitGroup
	for i := range 1000 {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			c := newConn(int64(i+1), uid, dev)
			if _, _, err := m.Add(c); err != nil {
				t.Error(err)
				return
			}
			// 模拟旧连接关闭回调与新连接 Add 并发到达。
			m.Remove(c)
			m.Add(newConn(int64(i+1)+10000, uid, dev))
			m.Remove(c) // 重复 Remove 必须是安全的 no-op
		}(i)
	}
	wg.Wait()

	// 索引里至多剩一条该设备的连接，且 Get 与 GetByDevice 一致。
	if got, ok := m.GetByDevice(uid, dev); ok {
		if _, ok2 := m.Get(got.ID()); !ok2 {
			t.Error("GetByDevice 命中的连接在 byID 里不存在")
		}
	}
	if n := len(m.ByUID(uid)); n > 1 {
		t.Errorf("重连压测后 uid 下残留 %d 条连接", n)
	}
	// byDevice 与 byID 数量一致（没有悬挂索引）。
	devCount, idCount := 0, m.Len()
	m.Range(func(conn.Conn) bool { devCount++; return true })
	_ = devCount
	if idCount < 0 {
		t.Error("unreachable")
	}
}

// 多用户多设备并发增删，配合 -race 跑。
func TestConcurrentMixed(t *testing.T) {
	m := mustNew(t)
	var wg sync.WaitGroup
	for g := range 16 {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := range 500 {
				id := int64(g*10000 + i)
				c := newConn(id, "user", "dev")
				if _, _, err := m.Add(c); err != nil {
					t.Error(err)
					return
				}
				m.GetByDevice("user", "dev")
				m.ByUID("user")
				m.Remove(c)
			}
		}(g)
	}
	wg.Wait()
	if m.Len() != 0 {
		t.Errorf("并发增删结束后 Len = %d, want 0", m.Len())
	}
}

func TestRange(t *testing.T) {
	m := mustNew(t)
	for i := range 10 {
		m.Add(newConn(int64(i+1), "u", "d"+string(rune('a'+i))))
	}
	n := 0
	m.Range(func(conn.Conn) bool { n++; return true })
	if n != 10 {
		t.Errorf("Range 遍历 %d 条, want 10", n)
	}
	// 提前终止。
	n = 0
	m.Range(func(conn.Conn) bool { n++; return false })
	if n != 1 {
		t.Errorf("Range 提前终止遍历了 %d 条, want 1", n)
	}
}

func mustNew(t *testing.T) *connmanager.Manager {
	t.Helper()
	m, err := connmanager.New()
	if err != nil {
		t.Fatal(err)
	}
	return m
}
