package push

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"
)

// DeliverFunc 投递一条最终推送（由调用方实现通道分发与重试）。
type DeliverFunc func(ctx context.Context, target DevicePushTarget)

type mergeEntry struct {
	target DevicePushTarget
	count  int
	timer  *time.Timer
}

// Merger 将同一设备同一会话在短时间内产生的多条推送合并为一次下发。
// 窗口从首条入队起固定计时（非滑动 debounce），避免热聊会话一直被推迟。
type Merger struct {
	window  time.Duration
	deliver DeliverFunc
	log     *slog.Logger

	mu     sync.Mutex
	closed bool
	items  map[string]*mergeEntry
}

func NewMerger(window time.Duration, deliver DeliverFunc, log *slog.Logger) (*Merger, error) {
	if deliver == nil {
		return nil, errors.New("push: Merger DeliverFunc 不能为 nil")
	}
	if log == nil {
		log = slog.Default()
	}
	return &Merger{
		window: window, deliver: deliver, log: log,
		items: make(map[string]*mergeEntry),
	}, nil
}

func mergeKey(t DevicePushTarget) string {
	return t.Device.Provider + "\x00" + t.Device.Token + "\x00" + t.CID
}

// Submit 提交一条待推送目标；window<=0 时不合并直接同步调用 Deliver。
func (m *Merger) Submit(ctx context.Context, t DevicePushTarget) {
	if m.window <= 0 {
		m.deliver(ctx, t)
		return
	}
	k := mergeKey(t)
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return
	}
	if e, ok := m.items[k]; ok {
		e.count++
		// 保留最新 seq/msg_index/badge（角标始终以最新一次计算为准），标题更新为最新发送人（单聊同一人）
		e.target.Seq = t.Seq
		e.target.Idx = t.Idx
		e.target.Badge = t.Badge
		e.target.Title = t.Title
		m.mu.Unlock()
		return
	}
	e := &mergeEntry{target: t, count: 1}
	e.timer = time.AfterFunc(m.window, func() {
		m.flushKey(k, e)
	})
	m.items[k] = e
	m.mu.Unlock()
}

func (m *Merger) flushKey(k string, e *mergeEntry) {
	m.mu.Lock()
	cur, ok := m.items[k]
	if !ok || cur != e || m.closed {
		m.mu.Unlock()
		return
	}
	delete(m.items, k)
	m.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	m.deliver(ctx, renderMerged(e.target, e.count))
}

func renderMerged(t DevicePushTarget, count int) DevicePushTarget {
	if count > 1 {
		t.Body = fmt.Sprintf("%d 条新消息", count)
	}
	return t
}

// Close 停止接收新提交，停止所有定时器并立即冲刷剩余待合并推送。
func (m *Merger) Close(ctx context.Context) error {
	m.mu.Lock()
	if m.closed {
		m.mu.Unlock()
		return nil
	}
	m.closed = true
	pending := make([]*mergeEntry, 0, len(m.items))
	for k, e := range m.items {
		if e.timer != nil {
			e.timer.Stop()
		}
		delete(m.items, k)
		pending = append(pending, e)
	}
	m.mu.Unlock()

	for _, e := range pending {
		if ctx != nil && ctx.Err() != nil {
			return ctx.Err()
		}
		m.deliver(ctx, renderMerged(e.target, e.count))
	}
	return nil
}
