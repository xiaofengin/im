// Package etcdnode 通过 etcd 租约分配 Snowflake 节点号。
//
// # 为什么需要它
//
// 节点号只有 10 位（0–1023）。多实例部署时如果靠配置文件人工指定，
// 一次复制粘贴就能让两个实例用同一个节点号，在**同一毫秒**里发出相同的 ID。
// 这类 bug 极难复现，一旦发生会破坏消息幂等、覆盖数据。
//
// # 做法
//
// 每个实例启动时按 0→1023 顺序尝试在 etcd 里创建 "{prefix}/{node}"：
//
//	Grant(ttl)                     申请一个租约
//	Txn If(CreateRevision(key)==0) 原子地「不存在才写入」，写入时带上租约
//	KeepAlive                      后台续期，进程活着节点号就不会被别人拿走
//
// 如果这个 key 已被占用，撤回租约后继续试下一个节点号。全部占满返回 ErrNoFreeNode。
//
// # 租约丢失时必须停止发号
//
// 如果实例与 etcd 失联超过 TTL，租约会被回收、key 消失，另一个实例可能拿到同一个
// 节点号。此时旧实例绝不能继续发号，否则就能生成重复 ID。Allocator 通过 Lost()
// 通知这个状态，调用方应当停止服务（退出进程或转为只读），等待人工介入。
//
// 用法：
//
//	alloc := etcdnode.New(client, etcdnode.WithValue(hostname))
//	node, err := alloc.Allocate(ctx)
//	gen, err := snowflake.New(node)
//	go func() {
//	    <-alloc.Lost()
//	    log.Error("节点号租约丢失，停止服务")
//	    cancel()
//	}()
//	defer alloc.Close()
package etcdnode

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"sync"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"

	"github.com/xiaofeng/im/server/pkg/snowflake"
)

const (
	// DefaultPrefix 是节点号登记键的默认前缀。
	DefaultPrefix = "/im/snowflake/nodes"
	// DefaultTTL 是租约时长。etcd 在 TTL 内收不到续期就回收 key。
	DefaultTTL = 30 * time.Second
)

// ErrNoFreeNode 表示 0–1023 全部被占用。
var ErrNoFreeNode = errors.New("etcdnode: 没有空闲的节点号（0–1023 已用尽）")

// client 是本包用到的 etcd 能力子集。
// 抽成接口是为了单测能注入假实现，不必启动真 etcd；*clientv3.Client 天然满足它。
type client interface {
	Grant(ctx context.Context, ttl int64) (*clientv3.LeaseGrantResponse, error)
	Revoke(ctx context.Context, id clientv3.LeaseID) (*clientv3.LeaseRevokeResponse, error)
	KeepAlive(ctx context.Context, id clientv3.LeaseID) (<-chan *clientv3.LeaseKeepAliveResponse, error)
	Txn(ctx context.Context) clientv3.Txn
}

// Allocator 负责申请并持有节点号租约。并发安全，但 Allocate 只会成功一次。
type Allocator struct {
	cli    client
	prefix string
	ttl    time.Duration
	value  string // 写进 etcd 的值，用于排查「谁占了节点号」
	log    *slog.Logger

	mu      sync.Mutex
	node    int64
	leaseID clientv3.LeaseID
	cancel  context.CancelFunc

	lost     chan struct{}
	lostOnce sync.Once
}

// Option 配置 Allocator。
type Option func(*Allocator)

// WithPrefix 指定登记键前缀。
func WithPrefix(prefix string) Option {
	return func(a *Allocator) {
		if prefix != "" {
			a.prefix = prefix
		}
	}
}

// WithTTL 指定租约时长，必须大于 0。
func WithTTL(ttl time.Duration) Option {
	return func(a *Allocator) {
		if ttl > 0 {
			a.ttl = ttl
		}
	}
}

// WithValue 指定写入 etcd 的值，建议填实例名或 hostname。
func WithValue(v string) Option {
	return func(a *Allocator) { a.value = v }
}

// WithLogger 指定日志器，默认 slog.Default()。
func WithLogger(l *slog.Logger) Option {
	return func(a *Allocator) {
		if l != nil {
			a.log = l
		}
	}
}

// New 创建分配器。cli 可以是 *clientv3.Client。
func New(cli *clientv3.Client, opts ...Option) *Allocator {
	if cli == nil {
		panic("etcdnode: cli 不能为 nil")
	}
	return newWithClient(cli, opts...)
}

func newWithClient(cli client, opts ...Option) *Allocator {
	a := &Allocator{
		cli:    cli,
		prefix: DefaultPrefix,
		ttl:    DefaultTTL,
		log:    slog.Default(),
		lost:   make(chan struct{}),
	}
	for _, opt := range opts {
		opt(a)
	}
	return a
}

// Allocate 申请一个节点号。重复调用返回首次分配的结果。
//
// 返回的错误可以用 errors.Is(err, ErrNoFreeNode) 判断容量耗尽。
func (a *Allocator) Allocate(ctx context.Context) (int64, error) {
	a.mu.Lock()
	defer a.mu.Unlock()

	if a.leaseID != 0 {
		return a.node, nil
	}

	for node := int64(0); node <= snowflake.MaxNode; node++ {
		lease, err := a.cli.Grant(ctx, a.ttlSeconds())
		if err != nil {
			return 0, fmt.Errorf("etcdnode: 申请租约: %w", err)
		}

		claimed, err := a.claim(ctx, node, lease.ID)
		if err != nil {
			a.revokeQuietly(lease.ID)
			return 0, err
		}
		if !claimed {
			a.revokeQuietly(lease.ID)
			continue
		}

		// 先建立续期通道，再宣告成功；否则租约可能在续期开始前就过期。
		keepCtx, cancel := context.WithCancel(context.Background())
		ch, err := a.cli.KeepAlive(keepCtx, lease.ID)
		if err != nil {
			cancel()
			a.revokeQuietly(lease.ID)
			return 0, fmt.Errorf("etcdnode: 启动租约续期: %w", err)
		}

		a.node, a.leaseID, a.cancel = node, lease.ID, cancel
		go a.watchLease(keepCtx, ch, node)

		a.log.Info("已分配 snowflake 节点号",
			"node", node, "lease", int64(lease.ID), "ttl", a.ttl, "prefix", a.prefix)
		return node, nil
	}

	return 0, ErrNoFreeNode
}

// Node 返回已分配的节点号；未分配时返回 -1。
func (a *Allocator) Node() int64 {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.leaseID == 0 {
		return -1
	}
	return a.node
}

// Lost 在租约丢失时关闭。调用方应当据此停止发号并退出服务。
func (a *Allocator) Lost() <-chan struct{} { return a.lost }

// Close 撤销租约，释放节点号，让其他实例可以立刻接管。可重复调用。
func (a *Allocator) Close() error {
	a.mu.Lock()
	cancel, leaseID, node := a.cancel, a.leaseID, a.node
	a.cancel, a.leaseID = nil, 0
	a.mu.Unlock()

	if leaseID == 0 {
		return nil
	}
	if cancel != nil {
		cancel() // 先停续期，再撤销，避免撤不掉
	}

	ctx, done := context.WithTimeout(context.Background(), 5*time.Second)
	defer done()
	if _, err := a.cli.Revoke(ctx, leaseID); err != nil {
		return fmt.Errorf("etcdnode: 释放节点号 %d: %w", node, err)
	}
	return nil
}

// claim 原子地占用节点号。返回 false 表示已被别的实例占用。
func (a *Allocator) claim(ctx context.Context, node int64, lease clientv3.LeaseID) (bool, error) {
	key := a.key(node)
	resp, err := a.cli.Txn(ctx).
		If(clientv3.Compare(clientv3.CreateRevision(key), "=", 0)).
		Then(clientv3.OpPut(key, a.value, clientv3.WithLease(lease))).
		Commit()
	if err != nil {
		return false, fmt.Errorf("etcdnode: 登记节点号 %d: %w", node, err)
	}
	return resp.Succeeded, nil
}

// watchLease 消费续期响应，通道关闭即代表租约不再续期。
func (a *Allocator) watchLease(ctx context.Context, ch <-chan *clientv3.LeaseKeepAliveResponse, node int64) {
	for range ch {
		// 收到响应说明租约仍然有效，无需额外处理。
	}

	select {
	case <-ctx.Done():
		return // 主动 Close，不是故障
	default:
	}

	a.log.Error("snowflake 节点号租约丢失，必须停止发号",
		"node", node, "key", a.key(node))
	a.lostOnce.Do(func() { close(a.lost) })
}

func (a *Allocator) revokeQuietly(lease clientv3.LeaseID) {
	ctx, done := context.WithTimeout(context.Background(), 3*time.Second)
	defer done()
	if _, err := a.cli.Revoke(ctx, lease); err != nil {
		a.log.Warn("撤回 etcd 租约失败", "lease", int64(lease), "err", err)
	}
}

func (a *Allocator) key(node int64) string {
	return a.prefix + "/" + strconv.FormatInt(node, 10)
}

// ttlSeconds 把 Duration 换算成 etcd 需要的秒数，至少 1 秒。
func (a *Allocator) ttlSeconds() int64 {
	secs := int64(a.ttl / time.Second)
	if secs < 1 {
		return 1
	}
	return secs
}
