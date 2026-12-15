package discovery

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"go.etcd.io/etcd/api/v3/etcdserverpb"
	"go.etcd.io/etcd/api/v3/mvccpb"
	clientv3 "go.etcd.io/etcd/client/v3"
)

// fakeWatch 是一次 Watch 调用在假 etcd 中的登记项。
type fakeWatch struct {
	key string
	ch  chan clientv3.WatchResponse
}

// fakeEtcd 在内存中模拟本包用到的 etcd 能力（租约、KV、前缀 Watch）。
type fakeEtcd struct {
	mu      sync.Mutex
	kv      map[string]string
	rev     int64
	watches map[int]*fakeWatch
	nextW   int

	grants   []int64
	nextLeas clientv3.LeaseID
	revoked  []clientv3.LeaseID
	puts     []putRecord

	keepAliveCh  chan *clientv3.LeaseKeepAliveResponse
	grantErr     error
	keepAliveErr error
	putErr       error
	revokeErr    error
	getErr       error
	getFails     int
}

type putRecord struct {
	key string
	val string
}

func newFakeEtcd() *fakeEtcd {
	return &fakeEtcd{
		kv:          make(map[string]string),
		watches:     make(map[int]*fakeWatch),
		keepAliveCh: make(chan *clientv3.LeaseKeepAliveResponse, 4),
	}
}

func (f *fakeEtcd) Grant(_ context.Context, ttl int64) (*clientv3.LeaseGrantResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.grantErr != nil {
		return nil, f.grantErr
	}
	f.grants = append(f.grants, ttl)
	f.nextLeas++
	return &clientv3.LeaseGrantResponse{ID: f.nextLeas}, nil
}

func (f *fakeEtcd) Revoke(_ context.Context, id clientv3.LeaseID) (*clientv3.LeaseRevokeResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.revokeErr != nil {
		return nil, f.revokeErr
	}
	f.revoked = append(f.revoked, id)
	return &clientv3.LeaseRevokeResponse{}, nil
}

func (f *fakeEtcd) KeepAlive(context.Context, clientv3.LeaseID) (<-chan *clientv3.LeaseKeepAliveResponse, error) {
	if f.keepAliveErr != nil {
		return nil, f.keepAliveErr
	}
	return f.keepAliveCh, nil
}

func (f *fakeEtcd) Put(_ context.Context, key, val string, _ ...clientv3.OpOption) (*clientv3.PutResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.putErr != nil {
		return nil, f.putErr
	}
	f.puts = append(f.puts, putRecord{key: key, val: val})
	f.rev++
	f.kv[key] = val
	f.broadcastLocked(key, clientv3.EventTypePut, val)
	return &clientv3.PutResponse{}, nil
}

func (f *fakeEtcd) Get(_ context.Context, key string, _ ...clientv3.OpOption) (*clientv3.GetResponse, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.getFails > 0 {
		f.getFails--
		return nil, errors.New("injected get failure")
	}
	if f.getErr != nil {
		return nil, f.getErr
	}
	keys := make([]string, 0)
	for k := range f.kv {
		if strings.HasPrefix(k, key) {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	kvs := make([]*mvccpb.KeyValue, 0, len(keys))
	for _, k := range keys {
		kvs = append(kvs, &mvccpb.KeyValue{
			Key:         []byte(k),
			Value:       []byte(f.kv[k]),
			ModRevision: f.rev,
		})
	}
	return &clientv3.GetResponse{
		Header: &etcdserverpb.ResponseHeader{Revision: f.rev},
		Kvs:    kvs,
		Count:  int64(len(kvs)),
	}, nil
}

func (f *fakeEtcd) Watch(ctx context.Context, key string, _ ...clientv3.OpOption) clientv3.WatchChan {
	ch := make(chan clientv3.WatchResponse, 64)
	f.mu.Lock()
	f.nextW++
	id := f.nextW
	f.watches[id] = &fakeWatch{key: key, ch: ch}
	f.mu.Unlock()

	go func() {
		<-ctx.Done()
		f.mu.Lock()
		if w, ok := f.watches[id]; ok {
			delete(f.watches, id)
			close(w.ch)
		}
		f.mu.Unlock()
	}()
	return ch
}

// broadcastLocked 向匹配前缀的 watcher 推送事件；调用方持有 f.mu。
func (f *fakeEtcd) broadcastLocked(key string, typ mvccpb.Event_EventType, val string) {
	ev := &clientv3.Event{
		Type: typ,
		Kv: &mvccpb.KeyValue{
			Key:         []byte(key),
			Value:       []byte(val),
			ModRevision: f.rev,
		},
	}
	hdr := etcdserverpb.ResponseHeader{Revision: f.rev}
	for _, w := range f.watches {
		if strings.HasPrefix(key, w.key) {
			w.ch <- clientv3.WatchResponse{Header: hdr, Events: []*clientv3.Event{ev}}
		}
	}
}

// set 直接修改假 etcd 的键并向 watcher 广播 PUT 事件（模拟另一实例注册/改址）。
func (f *fakeEtcd) set(key, val string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rev++
	f.kv[key] = val
	f.broadcastLocked(key, clientv3.EventTypePut, val)
}

// del 删除键并广播 DELETE 事件。
func (f *fakeEtcd) del(key string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rev++
	delete(f.kv, key)
	f.broadcastLocked(key, clientv3.EventTypeDelete, "")
}

// setQuiet 修改存储但不广播，模拟 watch 建立前/监听遗漏期间的变化。
func (f *fakeEtcd) setQuiet(key, val string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rev++
	f.kv[key] = val
}

func (f *fakeEtcd) delQuiet(key string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.rev++
	delete(f.kv, key)
}

// cancelAll 向全部 watcher 发送 Canceled 响应并关闭通道（模拟 etcd 压缩/取消）。
func (f *fakeEtcd) cancelAll() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for id, w := range f.watches {
		w.ch <- clientv3.WatchResponse{Canceled: true, CompactRevision: 1}
		close(w.ch)
		delete(f.watches, id)
	}
}

// closeWatches 直接关闭全部 watch 通道（模拟 watch 流中断）。
func (f *fakeEtcd) closeWatches() {
	f.mu.Lock()
	defer f.mu.Unlock()
	for id, w := range f.watches {
		close(w.ch)
		delete(f.watches, id)
	}
}

func (f *fakeEtcd) watcherCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.watches)
}

func (f *fakeEtcd) waitWatchers(t *testing.T, n int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if f.watcherCount() >= n {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("等待 %d 个 watcher 超时，当前 %d", n, f.watcherCount())
}

func (f *fakeEtcd) grantTTLs() []int64 {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]int64(nil), f.grants...)
}

func (f *fakeEtcd) revokedIDs() []clientv3.LeaseID {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]clientv3.LeaseID(nil), f.revoked...)
}

func (f *fakeEtcd) value(key string) (string, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	v, ok := f.kv[key]
	return v, ok
}

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
