package discovery

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
)

// 对外错误。
var (
	// ErrAlreadyRegistered 表示 Registry 已经注册了一个实例（或正在注册）。
	ErrAlreadyRegistered = errors.New("discovery: 实例已注册")
	// ErrClosed 表示 Registry 已关闭，不能再注册。
	ErrClosed = errors.New("discovery: registry 已关闭")
)

const (
	// revokeTimeout 是失败清理与 Close 撤销租约的超时。
	revokeTimeout = 5 * time.Second
)

// RegistryOptions 是 NewRegistry 的参数。
type RegistryOptions struct {
	// Prefix 是注册键前缀，默认 /im（etcd.prefix）。
	Prefix string
	// TTL 是注册租约时长，默认 30s。
	TTL time.Duration
	// Logger 可为 nil。
	Logger *slog.Logger
}

// Registry 用 etcd 租约注册本实例。一个 Registry 对应一个服务实例、一个注册键：
// Register 成功一次，Deregister/Close 撤销租约并删除键。并发安全。
type Registry struct {
	cli    Client
	prefix string
	ttl    time.Duration
	log    *slog.Logger

	mu          sync.Mutex
	registering bool
	registered  bool
	closed      bool
	leaseID     clientv3.LeaseID
	key         string
	cancel      context.CancelFunc

	lost     chan struct{}
	lostOnce sync.Once
	lostFlag atomic.Bool
	stopping atomic.Bool // 主动注销中，避免 KeepAlive 关闭被误报为租约丢失
}

// NewRegistry 创建注册器。cli 不能为 nil。
func NewRegistry(cli Client, opts RegistryOptions) (*Registry, error) {
	if cli == nil {
		return nil, errors.New("discovery: etcd client 不能为 nil")
	}
	ttl := opts.TTL
	if ttl <= 0 {
		ttl = DefaultTTL
	}
	return &Registry{
		cli:    cli,
		prefix: normalizePrefix(opts.Prefix),
		ttl:    ttl,
		log:    loggerOr(opts.Logger),
		lost:   make(chan struct{}),
	}, nil
}

// Lost 在注册租约丢失（KeepAlive 通道意外关闭）时关闭。
// 调用方应据此停止对外服务；主动 Deregister/Close 不会关闭它。
func (r *Registry) Lost() <-chan struct{} { return r.lost }

// Register 申请租约并把 service/id → addr 写入 etcd，然后后台续期。
//
// service 和 id 不能为空、不能包含 "/" 或空白；addr 不能为空。
// 同一实例 ID 重复启动时新写入会覆盖旧键（旧租约撤销不会删掉新键），
// 因此实例 ID 必须在同时存活的实例中唯一（如 hostname / Pod 名）。
func (r *Registry) Register(ctx context.Context, service, id, addr string) error {
	if err := validateName("service", service); err != nil {
		return err
	}
	if err := validateName("instance id", id); err != nil {
		return err
	}
	addr = strings.TrimSpace(addr)
	if addr == "" {
		return errors.New("discovery: 实例地址不能为空")
	}

	r.mu.Lock()
	if r.closed {
		r.mu.Unlock()
		return ErrClosed
	}
	if r.registered || r.registering {
		r.mu.Unlock()
		return ErrAlreadyRegistered
	}
	r.registering = true
	r.mu.Unlock()

	clearRegistering := func() {
		r.mu.Lock()
		r.registering = false
		r.mu.Unlock()
	}

	lease, err := r.cli.Grant(ctx, ttlSeconds(r.ttl))
	if err != nil {
		clearRegistering()
		return fmt.Errorf("discovery: 申请租约: %w", err)
	}

	// 先建立续期通道，再写注册键；否则键可能在写入前就随租约过期。
	keepCtx, cancel := context.WithCancel(context.Background())
	ch, err := r.cli.KeepAlive(keepCtx, lease.ID)
	if err != nil {
		cancel()
		r.revokeQuietly(lease.ID)
		clearRegistering()
		return fmt.Errorf("discovery: 启动租约续期: %w", err)
	}

	key := instanceKey(r.prefix, service, id)
	if _, err := r.cli.Put(ctx, key, addr, clientv3.WithLease(lease.ID)); err != nil {
		cancel()
		r.revokeQuietly(lease.ID)
		clearRegistering()
		return fmt.Errorf("discovery: 写入注册键 %s: %w", key, err)
	}

	r.mu.Lock()
	if r.closed {
		r.registering = false
		r.mu.Unlock()
		cancel()
		r.revokeQuietly(lease.ID)
		return ErrClosed
	}
	r.leaseID = lease.ID
	r.key = key
	r.cancel = cancel
	r.registered = true
	r.registering = false
	r.stopping.Store(false)
	r.mu.Unlock()

	go r.watchLease(keepCtx, ch, key)

	r.log.Info("服务已注册",
		"service", service, "id", id, "addr", addr,
		"key", key, "lease", int64(lease.ID), "ttl", r.ttl)
	return nil
}

// Deregister 撤销租约，立即摘除注册键。可重复调用；未注册或租约已丢失时返回 nil。
func (r *Registry) Deregister(ctx context.Context) error {
	r.mu.Lock()
	leaseID, cancel, key, registered := r.leaseID, r.cancel, r.key, r.registered
	r.registered = false
	r.leaseID = 0
	r.cancel = nil
	r.key = ""
	r.mu.Unlock()

	if !registered || leaseID == 0 {
		return nil
	}
	r.stopping.Store(true)
	if cancel != nil {
		cancel() // 先停续期，再撤销，避免撤不掉
	}
	if r.lostFlag.Load() {
		return nil // 租约已被 etcd 回收，无需再撤销
	}
	if _, err := r.cli.Revoke(ctx, leaseID); err != nil {
		return fmt.Errorf("discovery: 撤销注册租约 %s: %w", key, err)
	}
	r.log.Info("服务已注销", "key", key, "lease", int64(leaseID))
	return nil
}

// Close 停止续期并撤销租约。可重复调用；首次之后的调用直接返回 nil。
func (r *Registry) Close() error {
	r.mu.Lock()
	alreadyClosed := r.closed
	r.closed = true
	r.mu.Unlock()
	if alreadyClosed {
		return nil
	}
	ctx, done := context.WithTimeout(context.Background(), revokeTimeout)
	defer done()
	return r.Deregister(ctx)
}

// watchLease 消费续期响应；通道关闭且不是主动注销，说明租约失效，关闭 Lost。
func (r *Registry) watchLease(ctx context.Context, ch <-chan *clientv3.LeaseKeepAliveResponse, key string) {
	for {
		select {
		case _, ok := <-ch:
			if ok {
				continue
			}
			if ctx.Err() != nil || r.stopping.Load() {
				return // 主动注销/关闭，不是故障
			}
			r.lostFlag.Store(true)
			r.lostOnce.Do(func() { close(r.lost) })
			r.log.Error("服务注册租约丢失，必须停止对外服务", "key", key)
			return
		case <-ctx.Done():
			return
		}
	}
}

func (r *Registry) revokeQuietly(lease clientv3.LeaseID) {
	ctx, done := context.WithTimeout(context.Background(), 3*time.Second)
	defer done()
	if _, err := r.cli.Revoke(ctx, lease); err != nil {
		r.log.Warn("清理注册租约失败", "lease", int64(lease), "err", err)
	}
}
