package retention

import (
	"context"
	"errors"
	"sync"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
	"go.etcd.io/etcd/client/v3/concurrency"
)

// Locker 是分布式互斥锁接口：同一时刻只允许一个持有者在执行。
type Locker interface {
	// TryLock 尝试非阻塞获取锁；ok=false 表示锁已被其他实例持有（应跳过本轮而非等待）。
	TryLock(ctx context.Context) (release func() error, ok bool, err error)
}

// EtcdLocker 基于 etcd session 租约与 concurrency.Mutex 实现分布式锁。
// 进程异常退出时租约到期自动释放锁；正常退出由 release 主动释放。
type EtcdLocker struct {
	mu      sync.Mutex
	session *concurrency.Session
	key     string
}

func NewEtcdLocker(cli *clientv3.Client, lockKey string, ttlSeconds int) (*EtcdLocker, error) {
	if cli == nil || lockKey == "" {
		return nil, errors.New("retention: etcd client 与 lockKey 不能为空")
	}
	if ttlSeconds <= 0 {
		ttlSeconds = 30
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	session, err := concurrency.NewSession(cli, concurrency.WithTTL(ttlSeconds), concurrency.WithContext(ctx))
	if err != nil {
		return nil, err
	}
	return &EtcdLocker{session: session, key: lockKey}, nil
}

func (l *EtcdLocker) TryLock(ctx context.Context) (func() error, bool, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	mutex := concurrency.NewMutex(l.session, l.key)
	err := mutex.TryLock(ctx)
	if err != nil {
		// etcd concurrency.TryLock 在未抢到锁时返回 ErrLocked
		if errors.Is(err, concurrency.ErrLocked) {
			return nil, false, nil
		}
		return nil, false, err
	}
	release := func() error {
		uctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return mutex.Unlock(uctx)
	}
	return release, true, nil
}

// Close 关闭底层 etcd session（释放租约）。角色 Stop 时调用。
func (l *EtcdLocker) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.session != nil {
		return l.session.Close()
	}
	return nil
}
