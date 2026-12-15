// Package drain 实现网关优雅下线（P2-11）：
//
//	SIGTERM → 从 etcd 摘除 → 分批发送 4011 → 等待连接完全关闭 → 退出
//
// # 为什么要按顺序做
//
//  1. 先摘除：Deregister 撤销 etcd 注册租约，服务发现/负载均衡不再把新客户端
//     路由到本网关；这一步必须早于断开连接，否则重连的客户端可能又连回正在
//     下线的实例。摘除失败不阻断下线（只记录并汇总到返回错误）。
//  2. 分批发送 4011：每批调用 Conn.Close(4011, {"spread":N})。N 是客户端
//     重连的随机延迟窗口（秒），客户端在这个窗口内随机延迟后重连，避免全部
//     连接同一瞬间涌向其他网关。批次之间等待 BatchInterval，进一步平滑。
//  3. 等待连接完全关闭：不能只看 Closed()（它在 Close 置位 done 时立刻为 true），
//     必须等底层 WebSocket 把关闭帧写出、关闭握手结束（*conn.WSConn 的
//     WaitClosed）。否则进程立即退出会让客户端收不到关闭帧，只看到 1006。
//     等待受 WaitTimeout 与调用方 ctx 约束；超时如实计入 Result.Unclosed 并
//     返回错误。
//
// # 新连接
//
// Drain 开始后 Draining() 为 true，网关接受层/握手层应拒绝新连接并以
// CloseMigrating(4011) + Reason() 关闭（或直接停止监听），保证摘除之后不再
// 有已鉴权连接进入 ConnManager。Drainer 只负责已经进入 ConnManager 的连接。
//
// # 幂等与并发
//
// Drain 可被重复/并发调用：只有第一次执行完整流程，其余调用等待其结束并
// 返回同一结果错误（或在自己的 ctx 取消时返回 ctx.Err()）。
package drain

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/xiaofeng/im/server/internal/gateway/conn"
	"github.com/xiaofeng/im/server/internal/gateway/connmanager"
)

const (
	// CloseMigrating 是服务端迁移（发版）的 WebSocket 关闭码。
	CloseMigrating = 4011

	defaultBatchSize         = 1000
	defaultBatchInterval     = 100 * time.Millisecond
	defaultSpread            = 60 * time.Second
	defaultWaitTimeout       = 15 * time.Second
	defaultDeregisterTimeout = 5 * time.Second
)

// Registry 是服务发现摘除能力，*discovery.Registry 满足它。
type Registry interface {
	Deregister(ctx context.Context) error
}

// Config 是优雅下线配置。零值字段使用默认值。
type Config struct {
	// BatchSize 是每批发送 4011 的连接数，默认 1000。
	BatchSize int
	// BatchInterval 是相邻两批之间的间隔，默认 100ms。
	BatchInterval time.Duration
	// Spread 是 4011 关闭原因里的客户端重连随机窗口，默认 60s（秒级取整，至少 1 秒）。
	Spread time.Duration
	// WaitTimeout 是等待所有连接关闭帧送出的最长时间，默认 15s。
	WaitTimeout time.Duration
	// DeregisterTimeout 是从 etcd 摘除的超时，默认 5s。
	DeregisterTimeout time.Duration
}

func (c Config) withDefaults() Config {
	if c.BatchSize <= 0 {
		c.BatchSize = defaultBatchSize
	}
	if c.BatchInterval <= 0 {
		c.BatchInterval = defaultBatchInterval
	}
	if c.Spread <= 0 {
		c.Spread = defaultSpread
	}
	if c.WaitTimeout <= 0 {
		c.WaitTimeout = defaultWaitTimeout
	}
	if c.DeregisterTimeout <= 0 {
		c.DeregisterTimeout = defaultDeregisterTimeout
	}
	return c
}

// Result 是一次下线的统计。
type Result struct {
	// Total 是下线开始时 ConnManager 中的连接数（快照）。
	Total int
	// Closed 是确认已完全关闭（关闭帧写出/连接关闭）的连接数。
	Closed int
	// Unclosed 是等待超时仍未确认完全关闭的连接数。
	Unclosed int
	// Deregistered 表示已从 etcd 摘除（未配置 Registry 时也视为 true）。
	Deregistered bool
}

// MigratingReason 返回 4011 关闭原因 JSON，例如 {"spread":60}。
// spread 按秒向下取整，至少 1 秒；结果远小于协议上限 123 字节。
func MigratingReason(spread time.Duration) string {
	secs := int(spread / time.Second)
	if secs < 1 {
		secs = 1
	}
	return `{"spread":` + strconv.Itoa(secs) + `}`
}

// closeWaiter 由能报告「底层连接已完全关闭」的 Conn 实现（*conn.WSConn）。
type closeWaiter interface {
	WaitClosed() <-chan struct{}
}

// Drainer 执行一次网关优雅下线。并发安全。
type Drainer struct {
	mgr *connmanager.Manager
	reg Registry
	cfg Config
	log *slog.Logger

	draining atomic.Bool

	mu      sync.Mutex
	started bool
	done    chan struct{}
	result  Result
	err     error
}

// New 创建下线器。mgr 不能为 nil；reg 可为 nil（跳过 etcd 摘除）。
func New(mgr *connmanager.Manager, reg Registry, cfg Config, log *slog.Logger) (*Drainer, error) {
	if mgr == nil {
		return nil, errors.New("drain: connmanager 不能为 nil")
	}
	if log == nil {
		log = slog.Default()
	}
	return &Drainer{
		mgr: mgr,
		reg: reg,
		cfg: cfg.withDefaults(),
		log: log,
	}, nil
}

// Draining 返回是否已开始下线。接受层/握手层据此拒绝新连接。
func (d *Drainer) Draining() bool { return d.draining.Load() }

// Reason 返回下发给客户端的 4011 关闭原因（如 {"spread":60}）。
func (d *Drainer) Reason() string { return MigratingReason(d.cfg.Spread) }

// Result 返回最近一次下线的统计；尚未完成时为零值。
func (d *Drainer) Result() Result {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.result
}

// Drain 执行优雅下线，阻塞直到完成或 ctx 到期。
//
// 返回错误的情况：从 etcd 摘除失败，或等待连接关闭超时（仍有连接未确认
// 完全关闭）。即使返回错误，也已完成摘除尝试并给全部连接发了 4011。
func (d *Drainer) Drain(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	d.draining.Store(true)

	d.mu.Lock()
	if d.started {
		done := d.done
		d.mu.Unlock()
		select {
		case <-done:
			d.mu.Lock()
			err := d.err
			d.mu.Unlock()
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	d.started = true
	done := make(chan struct{})
	d.done = done
	d.mu.Unlock()

	res, err := d.run(ctx)

	d.mu.Lock()
	d.result = res
	d.err = err
	close(done)
	d.mu.Unlock()
	return err
}

func (d *Drainer) run(ctx context.Context) (Result, error) {
	start := time.Now()
	var errs []error
	var res Result

	// 1. 先从 etcd 摘除，避免重连客户端继续被路由到本实例。
	if d.reg != nil {
		deregCtx, cancel := context.WithTimeout(ctx, d.cfg.DeregisterTimeout)
		err := d.reg.Deregister(deregCtx)
		cancel()
		if err != nil {
			d.log.Error("从 etcd 摘除失败，继续下线连接", "err", err)
			errs = append(errs, fmt.Errorf("drain: 从 etcd 摘除: %w", err))
		} else {
			res.Deregistered = true
			d.log.Info("已从 etcd 摘除，停止接收新连接")
		}
	} else {
		res.Deregistered = true
	}

	// 2. 快照当前连接，分批发送 4011。
	var conns []conn.Conn
	d.mgr.Range(func(c conn.Conn) bool {
		if c != nil {
			conns = append(conns, c)
		}
		return true
	})
	res.Total = len(conns)
	reason := d.Reason()
	d.log.Info("开始分批通知连接迁移",
		"total", res.Total, "batch_size", d.cfg.BatchSize,
		"batch_interval", d.cfg.BatchInterval, "reason", reason)

	for i := 0; i < len(conns); i += d.cfg.BatchSize {
		end := i + d.cfg.BatchSize
		if end > len(conns) {
			end = len(conns)
		}
		for _, c := range conns[i:end] {
			c.Close(CloseMigrating, reason)
		}
		if end < len(conns) && !sleepCtx(ctx, d.cfg.BatchInterval) {
			// 调用方时间已到：剩余连接立即发送 4011，不再按批等待。
			for _, c := range conns[end:] {
				c.Close(CloseMigrating, reason)
			}
			break
		}
	}

	// 3. 等待连接完全关闭（关闭帧已送出/底层连接关闭）。
	closed, unclosed := d.waitClosed(ctx, conns)
	res.Closed = closed
	res.Unclosed = unclosed

	if unclosed > 0 {
		cause := context.DeadlineExceeded
		if ctx.Err() != nil {
			cause = ctx.Err()
		}
		errs = append(errs, fmt.Errorf("drain: 等待 %d/%d 条连接关闭超时: %w",
			unclosed, res.Total, cause))
	}

	if len(errs) > 0 {
		err := errors.Join(errs...)
		d.log.Error("优雅下线完成但有错误",
			"total", res.Total, "closed", res.Closed, "unclosed", res.Unclosed,
			"deregistered", res.Deregistered, "elapsed", time.Since(start), "err", err)
		return res, err
	}
	d.log.Info("优雅下线完成",
		"total", res.Total, "closed", res.Closed, "elapsed", time.Since(start))
	return res, nil
}

// waitClosed 等待 conns 全部确认完全关闭，最多等 WaitTimeout 或 ctx 结束。
// 对实现 closeWaiter 的连接等待 WaitClosed 通道；其余连接退化为轮询 Closed()。
func (d *Drainer) waitClosed(ctx context.Context, conns []conn.Conn) (closed, unclosed int) {
	if len(conns) == 0 {
		return 0, 0
	}

	initialClosed := 0
	pending := make([]conn.Conn, 0, len(conns))
	for _, c := range conns {
		if isClosedNow(c) {
			initialClosed++
			continue
		}
		pending = append(pending, c)
	}
	if len(pending) == 0 {
		return len(conns), 0
	}

	waitCtx, cancel := context.WithTimeout(ctx, d.cfg.WaitTimeout)
	defer cancel()

	var completed atomic.Int64
	completed.Store(int64(initialClosed))
	allClosed := make(chan struct{})
	var closeOnce sync.Once
	complete := func() {
		if int(completed.Add(1)) == len(conns) {
			closeOnce.Do(func() { close(allClosed) })
		}
	}

	var workers sync.WaitGroup
	for _, c := range pending {
		workers.Add(1)
		if w, ok := c.(closeWaiter); ok {
			go func(w closeWaiter) {
				defer workers.Done()
				select {
				case <-w.WaitClosed():
					complete()
				case <-waitCtx.Done():
				}
			}(w)
			continue
		}
		// 没有 WaitClosed 的 Conn：轮询 Closed()。
		go func(c conn.Conn) {
			defer workers.Done()
			tick := time.NewTicker(5 * time.Millisecond)
			defer tick.Stop()
			for {
				if c.Closed() {
					complete()
					return
				}
				select {
				case <-waitCtx.Done():
					return
				case <-tick.C:
				}
			}
		}(c)
	}

	select {
	case <-allClosed:
	case <-waitCtx.Done():
	}
	cancel()
	workers.Wait()

	// 最终以通道状态为准重新统计，避免超时边界上的计数偏差。
	for _, c := range conns {
		if isClosedNow(c) {
			closed++
		}
	}
	return closed, len(conns) - closed
}

// isClosedNow 非阻塞判断连接是否已完全关闭。
func isClosedNow(c conn.Conn) bool {
	if c == nil {
		return true
	}
	if w, ok := c.(closeWaiter); ok {
		select {
		case <-w.WaitClosed():
			return true
		default:
			return false
		}
	}
	return c.Closed()
}

// sleepCtx 等待 d 或 ctx 取消；ctx 先取消返回 false。
func sleepCtx(ctx context.Context, d time.Duration) bool {
	if d <= 0 {
		return ctx.Err() == nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}
