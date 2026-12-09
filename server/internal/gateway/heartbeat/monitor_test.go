package heartbeat_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/internal/gateway/conn"
	"github.com/xiaofeng/im/server/internal/gateway/connmanager"
	"github.com/xiaofeng/im/server/internal/gateway/heartbeat"
	"github.com/xiaofeng/im/server/pkg/timewheel"
)

// stubConn 的可控 LastActive 版本。Close 的调用次数始终累计（closes），
// 不受幂等 guard 影响——测试用它区分「扫描仍在继续」与「已停止」。
type stubConn struct {
	id         int64 // 每实例唯一；connmanager 按 ID 索引，重复会互相覆盖
	mu         sync.Mutex
	meta       conn.Meta
	lastActive time.Time
	closedCode int
	closed     bool
	closes     int
}

func (s *stubConn) Send(context.Context, *framev1.Frame) error { return nil }
func (s *stubConn) Close(code int, _ string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closes++
	if s.closed {
		return
	}
	s.closed = true
	s.closedCode = code
}
func (s *stubConn) closeCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closes
}
func (s *stubConn) Closed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}
func (s *stubConn) ID() int64           { return s.id }
func (s *stubConn) RemoteAddr() string  { return "stub" }
func (s *stubConn) SetMeta(m conn.Meta) { s.meta = m }
func (s *stubConn) Meta() conn.Meta     { return s.meta }
func (s *stubConn) LastActive() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.lastActive
}
func (s *stubConn) setLastActive(t time.Time) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lastActive = t
}

var stubSeq atomic.Int64

func authedStub(uid string, lastActive time.Time) *stubConn {
	return &stubConn{id: stubSeq.Add(1), meta: conn.Meta{UID: uid, DeviceID: "d"}, lastActive: lastActive}
}

// 空闲连接被关闭，活跃连接与未鉴权连接不受影响。
func TestSweepClosesIdleOnly(t *testing.T) {
	wheel, err := timewheel.New(10*time.Millisecond, 60)
	if err != nil {
		t.Fatal(err)
	}
	wheel.Start()
	t.Cleanup(wheel.Stop)

	mgr, err := connmanager.New()
	if err != nil {
		t.Fatal(err)
	}

	now := time.Now()
	idle := authedStub("idle-user", now.Add(-2*time.Minute))
	active := authedStub("active-user", now)
	for _, c := range []*stubConn{idle, active} {
		if _, _, err := mgr.Add(c); err != nil {
			t.Fatal(err)
		}
	}

	// 未鉴权（UID 为空）的连接必须被跳过。真实流程里它们进不了 Manager
	// （Add 拒绝），但存在「Add 成功、鉴权信息尚未写入」的瞬态——
	// 用 Add 后清空 Meta 模拟。
	skip := authedStub("skip-user", now.Add(-2*time.Minute))
	if _, _, err := mgr.Add(skip); err != nil {
		t.Fatal(err)
	}
	skip.SetMeta(conn.Meta{})

	mon, err := heartbeat.New(wheel, mgr, heartbeat.Config{
		IdleTimeout:   90 * time.Second,
		SweepInterval: 30 * time.Millisecond,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	mon.Start()
	t.Cleanup(mon.Stop)

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if idle.Closed() {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if !idle.Closed() {
		t.Fatal("空闲连接应被关闭")
	}
	if idle.closedCode != heartbeat.IdleCloseCode {
		t.Errorf("closeCode = %d, want %d", idle.closedCode, heartbeat.IdleCloseCode)
	}
	if active.Closed() {
		t.Error("活跃连接不应被关闭")
	}
	if skip.Closed() {
		t.Error("未鉴权（UID 为空）连接不应被心跳关闭")
	}

	// 再等几拍（约 3 个周期），确认 active / skip 一直保持。
	time.Sleep(100 * time.Millisecond)
	if active.Closed() || skip.Closed() {
		t.Error("后续扫描误关了不该关的连接")
	}
}

// LastActive 刷新后不再被关：模拟「任意帧刷新空闲计时」。
func TestTouchSavesConn(t *testing.T) {
	wheel, _ := timewheel.New(10*time.Millisecond, 60)
	wheel.Start()
	t.Cleanup(wheel.Stop)

	mgr, _ := connmanager.New()
	c := authedStub("u", time.Now().Add(-80*time.Second)) // 80s < 90s 阈值
	mgr.Add(c)

	mon, _ := heartbeat.New(wheel, mgr, heartbeat.Config{
		IdleTimeout:   90 * time.Second,
		SweepInterval: 30 * time.Millisecond,
	}, nil)
	mon.Start()
	t.Cleanup(mon.Stop)

	// 每 20ms 刷新一次 LastActive，持续 500ms：跨越多个扫描周期都不该被关。
	stop := time.After(500 * time.Millisecond)
	for {
		select {
		case <-stop:
			if c.Closed() {
				t.Error("持续活跃的连接不应被关闭")
			}
			return
		default:
			c.setLastActive(time.Now())
			if c.Closed() {
				t.Fatal("持续活跃的连接不应被关闭")
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
}

// Stop 幂等，且之后扫描真正停止。
// 用 Close 调用次数观察：存活的监控器每拍都会调用空闲连接的 Close
// （stub 不做幂等短路，次数一直涨）；Stop 后次数必须冻结。
func TestStop(t *testing.T) {
	wheel, _ := timewheel.New(10*time.Millisecond, 60)
	wheel.Start()
	t.Cleanup(wheel.Stop)

	mgr, _ := connmanager.New()
	c := authedStub("u", time.Now().Add(-time.Hour))
	mgr.Add(c)

	mon, _ := heartbeat.New(wheel, mgr, heartbeat.Config{
		IdleTimeout:   50 * time.Millisecond,
		SweepInterval: 20 * time.Millisecond,
	}, nil)
	mon.Start()

	// 等首次关闭发生，证明扫描确实在跑。
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !c.Closed() {
		time.Sleep(5 * time.Millisecond)
	}
	if !c.Closed() {
		t.Fatal("监控器未在预期时间内关闭空闲连接")
	}

	mon.Stop()
	mon.Stop() // 幂等

	n1 := c.closeCount()
	time.Sleep(150 * time.Millisecond) // 跨越数个原周期
	if n2 := c.closeCount(); n2 != n1 {
		t.Errorf("Stop 后 Close 次数 %d → %d，扫描仍在继续", n1, n2)
	}
}

func TestNewValidation(t *testing.T) {
	wheel, _ := timewheel.New(time.Second, 10)
	mgr, _ := connmanager.New()
	if _, err := heartbeat.New(nil, mgr, heartbeat.Config{}, nil); err == nil {
		t.Error("nil wheel 应报错")
	}
	if _, err := heartbeat.New(wheel, nil, heartbeat.Config{}, nil); err == nil {
		t.Error("nil mgr 应报错")
	}
}
