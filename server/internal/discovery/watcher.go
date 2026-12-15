package discovery

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"sort"
	"strings"
	"time"

	clientv3 "go.etcd.io/etcd/client/v3"
)

const defaultRelistBackoff = 200 * time.Millisecond

// WatcherOptions 是 NewWatcher 的参数。
type WatcherOptions struct {
	// Prefix 是注册键前缀，默认 /im（etcd.prefix）。
	Prefix string
	// Logger 可为 nil。
	Logger *slog.Logger
	// RelistBackoff 是 watch 中断/失败后重新列举前的等待时间，默认 200ms。
	RelistBackoff time.Duration
}

// Watcher 发现某个服务在 etcd 中注册的全部实例。
type Watcher struct {
	cli     Client
	prefix  string
	backoff time.Duration
	log     *slog.Logger
}

// NewWatcher 创建发现器。cli 不能为 nil。
func NewWatcher(cli Client, opts WatcherOptions) (*Watcher, error) {
	if cli == nil {
		return nil, errors.New("discovery: etcd client 不能为 nil")
	}
	backoff := opts.RelistBackoff
	if backoff <= 0 {
		backoff = defaultRelistBackoff
	}
	return &Watcher{
		cli:     cli,
		prefix:  normalizePrefix(opts.Prefix),
		backoff: backoff,
		log:     loggerOr(opts.Logger),
	}, nil
}

// Watch 持续发现 service 的实例，阻塞直到 ctx 取消；ctx 取消时返回 nil。
//
// onChange 在首次列举后调用一次（可能为空快照），此后仅在成员或地址变化时
// 调用，传入按实例 ID 排序的完整快照。回调在 Watch 所在 goroutine 中串行
// 执行，必须尽快返回，不要阻塞。服务名非法或 onChange 为 nil 时立即返回错误。
func (w *Watcher) Watch(ctx context.Context, service string, onChange func([]Instance)) error {
	if err := validateName("service", service); err != nil {
		return err
	}
	if onChange == nil {
		return errors.New("discovery: onChange 不能为 nil")
	}

	keyPrefix := servicePrefix(w.prefix, service)
	var last map[string]string
	first := true

	for {
		if ctx.Err() != nil {
			return nil
		}

		resp, err := w.cli.Get(ctx, keyPrefix, clientv3.WithPrefix())
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			w.log.Warn("列举服务实例失败，稍后重试", "service", service, "err", err)
			if !sleepCtx(ctx, w.backoff) {
				return nil
			}
			continue
		}

		snap := make(map[string]string)
		var rev int64
		if resp != nil {
			if resp.Header != nil {
				rev = resp.Header.Revision
			}
			for _, kv := range resp.Kvs {
				if kv == nil {
					continue
				}
				id, ok := instanceIDFromKey(keyPrefix, string(kv.Key))
				if !ok {
					continue
				}
				addr := strings.TrimSpace(string(kv.Value))
				if addr == "" {
					continue
				}
				snap[id] = addr
			}
		}

		if first || !maps.Equal(snap, last) {
			first = false
			last = maps.Clone(snap)
			onChange(instancesFrom(snap))
		}

		// 从列举时的 revision+1 开始 watch：列举与监听之间发生的变更不会丢。
		watchCtx, cancel := context.WithCancel(ctx)
		ch := w.cli.Watch(watchCtx, keyPrefix, clientv3.WithPrefix(), clientv3.WithRev(rev+1))

	watchLoop:
		for {
			select {
			case <-ctx.Done():
				cancel()
				return nil
			case wr, ok := <-ch:
				if !ok {
					w.log.Warn("服务发现 watch 通道关闭，重新列举", "service", service)
					break watchLoop
				}
				if wr.Canceled || wr.Err() != nil {
					w.log.Warn("服务发现 watch 被取消，重新列举",
						"service", service, "err", wr.Err(), "compact_rev", wr.CompactRevision)
					break watchLoop
				}
				changed := false
				for _, ev := range wr.Events {
					if ev == nil || ev.Kv == nil {
						continue
					}
					id, ok := instanceIDFromKey(keyPrefix, string(ev.Kv.Key))
					if !ok {
						continue
					}
					switch ev.Type {
					case clientv3.EventTypePut:
						addr := strings.TrimSpace(string(ev.Kv.Value))
						if addr == "" {
							continue
						}
						if old, exists := snap[id]; exists && old == addr {
							continue
						}
						snap[id] = addr
						changed = true
					case clientv3.EventTypeDelete:
						if _, exists := snap[id]; !exists {
							continue
						}
						delete(snap, id)
						changed = true
					}
				}
				if changed && !maps.Equal(snap, last) {
					last = maps.Clone(snap)
					onChange(instancesFrom(snap))
				}
			}
		}
		cancel()

		if !sleepCtx(ctx, w.backoff) {
			return nil
		}
	}
}

// WatchInto 把 Watch 发现的成员持续写入 dir，便于直接交给查询方使用。
func (w *Watcher) WatchInto(ctx context.Context, service string, dir *Directory) error {
	if dir == nil {
		return errors.New("discovery: directory 不能为 nil")
	}
	return w.Watch(ctx, service, func(list []Instance) {
		dir.Replace(service, list)
	})
}

// instanceIDFromKey 从 "{servicePrefix}{id}" 中取出实例 ID；不匹配或带额外 "/" 时返回 false。
func instanceIDFromKey(keyPrefix, key string) (string, bool) {
	if !strings.HasPrefix(key, keyPrefix) {
		return "", false
	}
	id := key[len(keyPrefix):]
	if id == "" || strings.Contains(id, "/") {
		return "", false
	}
	if validateName("instance id", id) != nil {
		return "", false
	}
	return id, true
}

// instancesFrom 把内部 map 转成按 ID 排序的实例快照；空 map 返回 nil。
func instancesFrom(m map[string]string) []Instance {
	if len(m) == 0 {
		return nil
	}
	out := make([]Instance, 0, len(m))
	for id, addr := range m {
		out = append(out, Instance{ID: id, Addr: addr})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}
