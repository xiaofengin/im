// Package heartbeat 用时间轮驱动空闲连接检测。
//
// # 设计：一个扫描任务，而不是每连接一个定时器
//
// 5 万连接如果每连接挂一个时间轮任务，光是注册/取消的簿记就是不小
// 的开销，还要处理任务泄漏。实际上检测逻辑只需要回答一个问题：
// 「哪些连接 LastActive 太久了」——单次扫描 O(N) 完全够用
// （5 万连接、15 秒一扫 ≈ 3.3k 次检查/秒，纯内存读取）。
//
// 所以 Monitor 只在时间轮上挂一个周期性任务：每 SweepInterval 遍历
// ConnManager，LastActive 距现在超过 IdleTimeout 的已鉴权连接关闭。
// 未鉴权连接不在此管（authflow 有独立的 5 秒超时，更早更严格）。
//
// 精度：空闲检测的实际触发点为 IdleTimeout ~ IdleTimeout+SweepInterval，
// 由协议「90 秒无帧关闭」的语义容忍。
package heartbeat

import (
	"errors"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/xiaofeng/im/server/internal/gateway/conn"
	"github.com/xiaofeng/im/server/internal/gateway/connmanager"
	"github.com/xiaofeng/im/server/pkg/timewheel"
)

// IdleCloseCode 是空闲超时的 WebSocket 关闭码。
// 协议关闭码表没有专门的空闲码：客户端没有违规（它只是没发帧），
// 用 1001（going away）表示服务端主动收尾，客户端应退避重连。
const IdleCloseCode = 1001

// Config 是监控器配置。
type Config struct {
	// IdleTimeout 是最大静默时间。默认 90s。
	IdleTimeout time.Duration
	// SweepInterval 是扫描周期。默认 15s。
	SweepInterval time.Duration
	// Now 注入时钟，仅供测试；nil 用 time.Now。
	Now func() time.Time
}

// Monitor 是空闲连接监控器。
type Monitor struct {
	wheel *timewheel.Wheel
	mgr   *connmanager.Manager
	cfg   Config
	log   *slog.Logger

	stopped atomic.Bool
	timer   atomic.Pointer[timewheel.Timer]
}

// New 创建监控器。wheel 必须已 Start（或即将 Start）。
func New(wheel *timewheel.Wheel, mgr *connmanager.Manager, cfg Config, log *slog.Logger) (*Monitor, error) {
	if wheel == nil {
		return nil, errors.New("heartbeat: wheel 不能为 nil")
	}
	if mgr == nil {
		return nil, errors.New("heartbeat: connmanager 不能为 nil")
	}
	if cfg.IdleTimeout <= 0 {
		cfg.IdleTimeout = 90 * time.Second
	}
	if cfg.SweepInterval <= 0 {
		cfg.SweepInterval = 15 * time.Second
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if log == nil {
		log = slog.Default()
	}
	return &Monitor{wheel: wheel, mgr: mgr, cfg: cfg, log: log}, nil
}

// Start 挂上周期性扫描任务。可重复调用（第二次起 no-op）。
func (m *Monitor) Start() {
	if m.stopped.Load() {
		return
	}
	if m.timer.Load() != nil {
		return // 已启动
	}
	t := m.wheel.Schedule(m.cfg.SweepInterval, m.sweep)
	if !m.timer.CompareAndSwap(nil, t) {
		// 并发 Start 的另一个调用先挂上了；撤销这个多余的。
		t.Cancel()
	}
}

// Stop 停止扫描。已排入时间轮的未到期任务被 Cancel。
func (m *Monitor) Stop() {
	if !m.stopped.CompareAndSwap(false, true) {
		return
	}
	if t := m.timer.Load(); t != nil {
		t.Cancel()
	}
}

// sweep 是时间轮回调（在时间轮 goroutine 中运行），必须快速返回：
// 只做一轮内存扫描和 Close 信号，不做网络操作。
func (m *Monitor) sweep() {
	if m.stopped.Load() {
		return
	}
	// 先续下一拍，再做本轮工作：即使本轮扫描耗时超过 SweepInterval
	// 也不会断档（扫描只读内存，正常远小于周期）。
	m.reschedule()

	now := m.cfg.Now()
	m.mgr.Range(func(c conn.Conn) bool {
		meta := c.Meta()
		if meta.UID == "" {
			return true // 未鉴权连接归 authflow 的 5s 超时管
		}
		if now.Sub(c.LastActive()) <= m.cfg.IdleTimeout {
			return true
		}
		m.log.Debug("空闲连接关闭",
			"conn", c.ID(), "uid", meta.UID, "idle", now.Sub(c.LastActive()).Round(time.Second))
		c.Close(IdleCloseCode, "idle timeout")
		return true
	})
}

// reschedule 续下一个周期。扫描回调在时间轮 goroutine 中对本 Monitor
// 串行执行，直接用 Store；与 Stop 的竞态无害：Stop 后新任务到期看到
// stopped 标志会直接返回，不会再续。
func (m *Monitor) reschedule() {
	if m.stopped.Load() {
		return
	}
	m.timer.Store(m.wheel.Schedule(m.cfg.SweepInterval, m.sweep))
}
