// Package snowflake 生成 64 位全局唯一、趋势递增的 ID。
//
// # 位布局
//
// 共使用 63 位，最高位恒为 0，因此 int64 与 uint64 下都是正数：
//
//	| 41 位毫秒时间戳（自 epoch 起算） | 10 位节点号 | 12 位序列号 |
//	|              ms                 |   0–1023   |   0–4095   |
//
// 41 位毫秒 ≈ 69 年；每毫秒每节点 4096 个 ID，单节点理论上限约 409.6 万 ID/秒。
//
// # 为什么 ID 是趋势递增而不是严格递增
//
// ID 按「毫秒 + 同毫秒内序号」递增，同一节点生成的 ID 单调递增；
// 跨节点只能保证大致按时间增长（同毫秒内按节点号排序）。
// 这足以支撑消息列表按 ID 排序的直觉，但**消息顺序的权威依据是 channel_seq**，
// 见 docs/design/database.md §1。不要用 Snowflake ID 做业务排序。
//
// # 时钟回拨
//
// 生成器记录上一次使用的时间戳。若系统时钟回拨：
//   - 回拨幅度不超过 maxBackward（默认 5ms，覆盖 NTP 正常微调）→ 等待时钟追上后继续；
//   - 超过 maxBackward → 返回 ErrClockRollback，**不发放 ID**。
//
// 宁可让调用失败，也不能发出可能重复的 ID——消息 ID 重复会破坏幂等和排序。
//
// # 节点号
//
// 单机部署直接指定；多实例部署必须从 etcd 租约分配（见 pkg/snowflake/etcdnode），
// 保证同一时刻不会有两个实例使用同一个节点号。
package snowflake

import (
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"
)

const (
	// NodeBits 是节点号位数。
	NodeBits = 10
	// SeqBits 是毫秒内序列号位数。
	SeqBits = 12

	// MaxNode 是最大节点号。
	MaxNode = 1<<NodeBits - 1 // 1023
	// maxSeq 是同一毫秒内的最大序列号。
	maxSeq = 1<<SeqBits - 1 // 4095

	nodeShift = SeqBits
	timeShift = SeqBits + NodeBits

	// maxTimestamp 是 41 位时间戳的上限。
	maxTimestamp = 1<<(63-timeShift) - 1
)

// DefaultEpoch 是默认起始时间。选一个较近的固定值，把 41 位的时间窗留到未来。
// 一旦投入生产就不能再改，否则已发出的 ID 解析出的时间会错位。
var DefaultEpoch = time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC)

// 生成器的错误。
var (
	// ErrClockRollback 表示系统时钟回拨超过允许幅度，生成器拒绝发号。
	ErrClockRollback = errors.New("snowflake: 系统时钟回拨")
	// ErrNodeID 表示节点号越界。
	ErrNodeID = errors.New("snowflake: 节点号必须在 0–1023 之间")
	// ErrClockBeforeEpoch 表示系统时钟早于 epoch，通常是机器时间严重错误。
	ErrClockBeforeEpoch = errors.New("snowflake: 系统时钟早于 epoch")
	// ErrTimestampOverflow 表示 41 位时间窗已用尽（约 epoch 后 69 年）。
	ErrTimestampOverflow = errors.New("snowflake: 时间戳超出 41 位表示范围")
)

// Node 是一个 ID 生成器，对应一个节点号。并发安全。
type Node struct {
	node        int64
	epochMs     int64
	maxBackward time.Duration
	now         func() time.Time

	mu     sync.Mutex
	lastMs int64 // 上一次发号使用的时间戳（毫秒）
	seq    int64 // 上一次发号使用的序列号
}

// Option 配置 Node。
type Option func(*Node)

// WithEpoch 指定起始时间。必须早于当前时间，且上线后不可更改。
func WithEpoch(t time.Time) Option {
	return func(n *Node) { n.epochMs = t.UnixMilli() }
}

// WithClock 注入时钟，仅供测试使用。
func WithClock(now func() time.Time) Option {
	return func(n *Node) {
		if now != nil {
			n.now = now
		}
	}
}

// WithMaxBackward 指定允许的时钟回拨幅度（等待追上的上限），默认 5ms。
func WithMaxBackward(d time.Duration) Option {
	return func(n *Node) {
		if d >= 0 {
			n.maxBackward = d
		}
	}
}

// New 创建指定节点号的生成器。
func New(node int64, opts ...Option) (*Node, error) {
	if node < 0 || node > MaxNode {
		return nil, fmt.Errorf("%w: %d", ErrNodeID, node)
	}
	n := &Node{
		node:        node,
		epochMs:     DefaultEpoch.UnixMilli(),
		maxBackward: 5 * time.Millisecond,
		now:         time.Now,
	}
	for _, opt := range opts {
		opt(n)
	}
	return n, nil
}

// Node 返回节点号。
func (n *Node) Node() int64 { return n.node }

// Next 生成下一个 ID。
//
// 返回错误时不会消耗序列号，调用方可以立即重试（时钟恢复后）或上报故障。
// 生成器的错误是「不可用」而非「重试即可」：ErrClockRollback 通常意味着
// 机器时钟被人工调整，需要运维介入。
func (n *Node) Next() (int64, error) {
	n.mu.Lock()
	defer n.mu.Unlock()

	ms, err := n.currentMs()
	if err != nil {
		return 0, err
	}

	if ms < n.lastMs {
		drift := time.Duration(n.lastMs-ms) * time.Millisecond
		if drift > n.maxBackward {
			return 0, fmt.Errorf("%w: 回拨 %v，超过上限 %v", ErrClockRollback, drift, n.maxBackward)
		}
		// 小幅回拨（NTP 微调）：等待真实时钟追上，期间不发放 ID。
		time.Sleep(drift)
		if ms, err = n.currentMs(); err != nil {
			return 0, err
		}
		if ms < n.lastMs {
			return 0, fmt.Errorf("%w: 等待 %v 后仍落后 %v", ErrClockRollback, drift,
				time.Duration(n.lastMs-ms)*time.Millisecond)
		}
	}

	if ms == n.lastMs {
		n.seq++
		if n.seq > maxSeq {
			// 同一毫秒内 4096 个序号已用尽：借用未来的一毫秒。
			// 由于 lastMs 领先真实时钟，下一次调用会进入上面的等待分支，
			// 因此不会与后续真实时间戳冲突，也不会死循环。
			n.lastMs++
			n.seq = 0
			return n.compose(n.lastMs, 0), nil
		}
		return n.compose(ms, n.seq), nil
	}

	n.lastMs = ms
	n.seq = 0
	return n.compose(ms, 0), nil
}

// NextString 生成下一个 ID 的十进制字符串，用于拼接 cid 等场景。
func (n *Node) NextString() (string, error) {
	id, err := n.Next()
	if err != nil {
		return "", err
	}
	return strconv.FormatInt(id, 10), nil
}

// Decompose 把 ID 拆回时间戳、节点号、序列号。用于排查与测试。
func (n *Node) Decompose(id int64) (t time.Time, node, seq int64) {
	ms := id>>timeShift + n.epochMs
	node = id >> nodeShift & MaxNode
	seq = id & maxSeq
	return time.UnixMilli(ms).UTC(), node, seq
}

// CurrentMs 返回生成器内部的「当前毫秒」，可配合 Decompose 判断 ID 的新旧。
func (n *Node) CurrentMs() (int64, error) { return n.currentMs() }

func (n *Node) currentMs() (int64, error) {
	ms := n.now().UnixMilli()
	if ms < n.epochMs {
		return 0, fmt.Errorf("%w: 当前 %s", ErrClockBeforeEpoch, n.now().UTC().Format(time.RFC3339))
	}
	if ms-n.epochMs > maxTimestamp {
		return 0, ErrTimestampOverflow
	}
	return ms, nil
}

func (n *Node) compose(ms, seq int64) int64 {
	return (ms-n.epochMs)<<timeShift | n.node<<nodeShift | seq
}
