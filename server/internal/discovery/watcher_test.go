package discovery

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type collector struct {
	ch chan []Instance
}

func newCollector() *collector {
	return &collector{ch: make(chan []Instance, 32)}
}

func (c *collector) push(list []Instance) {
	c.ch <- list
}

func (c *collector) wait(t *testing.T) []Instance {
	t.Helper()
	select {
	case got := <-c.ch:
		return got
	case <-time.After(2 * time.Second):
		t.Fatal("等待回调超时")
		return nil
	}
}

func (c *collector) expectNone(t *testing.T, d time.Duration) {
	t.Helper()
	select {
	case got := <-c.ch:
		t.Fatalf("不应收到回调: %+v", got)
	case <-time.After(d):
	}
}

func newTestWatcher(t *testing.T, f *fakeEtcd, opts WatcherOptions) *Watcher {
	t.Helper()
	if opts.Logger == nil {
		opts.Logger = quietLogger()
	}
	if opts.RelistBackoff <= 0 {
		opts.RelistBackoff = time.Millisecond
	}
	w, err := NewWatcher(f, opts)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func startWatch(t *testing.T, w *Watcher, service string, cb func([]Instance)) (context.CancelFunc, <-chan error) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- w.Watch(ctx, service, cb) }()
	t.Cleanup(cancel)
	return cancel, done
}

func waitDone(t *testing.T, done <-chan error) {
	t.Helper()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("Watch 返回错误: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("等待 Watch 退出超时")
	}
}

func assertInstances(t *testing.T, got []Instance, want ...Instance) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("实例列表 = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("实例列表 = %+v, want %+v", got, want)
		}
	}
}

func TestDirectory(t *testing.T) {
	d := NewDirectory()
	if got := d.Instances(ServiceGateway); got != nil {
		t.Errorf("空目录 Instances = %+v, want nil", got)
	}
	if _, ok := d.Resolve(ServiceGateway, "gw-1"); ok {
		t.Error("空目录 Resolve 应返回 false")
	}

	d.Replace(ServiceGateway, []Instance{
		{ID: "gw-b", Addr: "b:1"},
		{ID: "gw-a", Addr: "a:1"},
		{ID: "", Addr: "bad:1"},
		{ID: "gw-empty", Addr: ""},
	})
	assertInstances(t, d.Instances(ServiceGateway),
		Instance{ID: "gw-a", Addr: "a:1"},
		Instance{ID: "gw-b", Addr: "b:1"},
	)
	if addr, ok := d.Resolve(ServiceGateway, "gw-a"); !ok || addr != "a:1" {
		t.Errorf("Resolve(gw-a) = %q,%v", addr, ok)
	}
	if _, ok := d.Resolve(ServiceGateway, "gw-empty"); ok {
		t.Error("空地址不应被收录")
	}

	// 服务之间互不影响；替换为空会清空该服务。
	d.Replace(ServiceLogic, []Instance{{ID: "logic-1", Addr: "l:1"}})
	if _, ok := d.Resolve(ServiceGateway, "logic-1"); ok {
		t.Error("logic 实例不应出现在 gateway 中")
	}
	d.Replace(ServiceGateway, nil)
	if got := d.Instances(ServiceGateway); got != nil {
		t.Errorf("清空后 Instances = %+v, want nil", got)
	}
	if addr, ok := d.Resolve(ServiceLogic, "logic-1"); !ok || addr != "l:1" {
		t.Errorf("logic 实例被误删: %q,%v", addr, ok)
	}
}

func TestDirectoryConcurrent(t *testing.T) {
	d := NewDirectory()
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(2)
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				d.Replace(ServiceGateway, []Instance{{ID: "gw-1", Addr: "a:1"}})
			}
		}()
		go func() {
			defer wg.Done()
			for j := 0; j < 200; j++ {
				_, _ = d.Resolve(ServiceGateway, "gw-1")
				_ = d.Instances(ServiceGateway)
			}
		}()
	}
	wg.Wait()
}

func TestWatchInitialAndEvents(t *testing.T) {
	f := newFakeEtcd()
	f.setQuiet("/im/registry/logic/l1", "l:1")               // 其他服务
	f.setQuiet("/im/registry/gateway/gw-2", "10.0.0.2:9091") // 故意乱序写入
	f.setQuiet("/im/registry/gateway/gw-1", "10.0.0.1:9091")
	f.setQuiet("/im/registry/gateway/bad/id", "bad:1") // 多一级路径，忽略
	f.setQuiet("/im/registry/gateway/empty", "   ")    // 空地址，忽略

	w := newTestWatcher(t, f, WatcherOptions{Prefix: "/im"})
	c := newCollector()
	cancel, done := startWatch(t, w, ServiceGateway, c.push)

	assertInstances(t, c.wait(t),
		Instance{ID: "gw-1", Addr: "10.0.0.1:9091"},
		Instance{ID: "gw-2", Addr: "10.0.0.2:9091"},
	)
	f.waitWatchers(t, 1)

	// 新增实例。
	f.set("/im/registry/gateway/gw-3", "10.0.0.3:9091")
	assertInstances(t, c.wait(t),
		Instance{ID: "gw-1", Addr: "10.0.0.1:9091"},
		Instance{ID: "gw-2", Addr: "10.0.0.2:9091"},
		Instance{ID: "gw-3", Addr: "10.0.0.3:9091"},
	)

	// 同键改址。
	f.set("/im/registry/gateway/gw-1", "10.0.0.11:9091")
	assertInstances(t, c.wait(t),
		Instance{ID: "gw-1", Addr: "10.0.0.11:9091"},
		Instance{ID: "gw-2", Addr: "10.0.0.2:9091"},
		Instance{ID: "gw-3", Addr: "10.0.0.3:9091"},
	)

	// 相同地址重复 PUT、无关键、空地址都不触发回调。
	f.set("/im/registry/gateway/gw-1", "10.0.0.11:9091")
	f.set("/im/registry/logic/l2", "l:2")
	f.set("/im/registry/gateway/empty", "")
	c.expectNone(t, 30*time.Millisecond)

	// 删除实例；删除未知键不触发回调。
	f.del("/im/registry/gateway/gw-2")
	assertInstances(t, c.wait(t),
		Instance{ID: "gw-1", Addr: "10.0.0.11:9091"},
		Instance{ID: "gw-3", Addr: "10.0.0.3:9091"},
	)
	f.del("/im/registry/gateway/unknown")
	c.expectNone(t, 30*time.Millisecond)

	cancel()
	waitDone(t, done)
}

func TestWatchInitialEmpty(t *testing.T) {
	f := newFakeEtcd()
	w := newTestWatcher(t, f, WatcherOptions{})
	c := newCollector()
	cancel, done := startWatch(t, w, ServiceGateway, c.push)

	if got := c.wait(t); len(got) != 0 {
		t.Fatalf("空服务初始快照 = %+v, want 空", got)
	}
	f.waitWatchers(t, 1)

	// 空快照之后新增第一个实例。
	f.set("/im/registry/gateway/gw-1", "a:1")
	assertInstances(t, c.wait(t), Instance{ID: "gw-1", Addr: "a:1"})

	f.del("/im/registry/gateway/gw-1")
	if got := c.wait(t); got != nil {
		t.Fatalf("删空后快照应回到 nil, got %+v", got)
	}

	cancel()
	waitDone(t, done)
}

func TestWatchRelistAfterCancelAndClose(t *testing.T) {
	f := newFakeEtcd()
	f.setQuiet("/im/registry/gateway/gw-1", "a:1")
	w := newTestWatcher(t, f, WatcherOptions{})
	c := newCollector()
	cancel, done := startWatch(t, w, ServiceGateway, c.push)

	assertInstances(t, c.wait(t), Instance{ID: "gw-1", Addr: "a:1"})
	f.waitWatchers(t, 1)

	// 1) watch 被取消但成员没变：重新列举后快照相同，不重复回调。
	f.cancelAll()
	deadline := time.Now().Add(2 * time.Second)
	for f.watcherCount() < 1 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	c.expectNone(t, 30*time.Millisecond)

	// 2) 漏掉一次变更后 watch 被取消：重新列举拿到新成员。
	f.setQuiet("/im/registry/gateway/gw-2", "b:1")
	f.cancelAll()
	assertInstances(t, c.wait(t),
		Instance{ID: "gw-1", Addr: "a:1"},
		Instance{ID: "gw-2", Addr: "b:1"},
	)

	// 3) watch 通道直接关闭（流中断）：重新列举拿到删除。
	f.waitWatchers(t, 1)
	f.delQuiet("/im/registry/gateway/gw-1")
	f.closeWatches()
	assertInstances(t, c.wait(t), Instance{ID: "gw-2", Addr: "b:1"})

	cancel()
	waitDone(t, done)
}

func TestWatchGetRetry(t *testing.T) {
	f := newFakeEtcd()
	f.setQuiet("/im/registry/gateway/gw-1", "a:1")
	f.getFails = 2
	w := newTestWatcher(t, f, WatcherOptions{RelistBackoff: time.Millisecond})
	c := newCollector()
	cancel, done := startWatch(t, w, ServiceGateway, c.push)

	assertInstances(t, c.wait(t), Instance{ID: "gw-1", Addr: "a:1"})
	cancel()
	waitDone(t, done)
}

func TestWatchCancelDuringGetError(t *testing.T) {
	f := newFakeEtcd()
	f.getErr = errors.New("etcd down")
	w := newTestWatcher(t, f, WatcherOptions{RelistBackoff: 5 * time.Millisecond})
	c := newCollector()
	cancel, done := startWatch(t, w, ServiceGateway, c.push)

	c.expectNone(t, 20*time.Millisecond)
	cancel()
	waitDone(t, done)
}

func TestWatchValidation(t *testing.T) {
	if _, err := NewWatcher(nil, WatcherOptions{}); err == nil {
		t.Error("nil client 应报错")
	}
	f := newFakeEtcd()
	w := newTestWatcher(t, f, WatcherOptions{})
	ctx := context.Background()
	if err := w.Watch(ctx, "", func([]Instance) {}); err == nil {
		t.Error("空服务名应报错")
	}
	if err := w.Watch(ctx, "bad/name", func([]Instance) {}); err == nil {
		t.Error("含斜杠的服务名应报错")
	}
	if err := w.Watch(ctx, ServiceGateway, nil); err == nil {
		t.Error("nil 回调应报错")
	}
	if err := w.WatchInto(ctx, ServiceGateway, nil); err == nil {
		t.Error("nil directory 应报错")
	}
}

func TestWatchInto(t *testing.T) {
	f := newFakeEtcd()
	f.setQuiet("/im/registry/gateway/gw-1", "a:1")
	w := newTestWatcher(t, f, WatcherOptions{})
	dir := NewDirectory()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- w.WatchInto(ctx, ServiceGateway, dir) }()

	waitResolve := func(id, want string) {
		t.Helper()
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			if addr, ok := dir.Resolve(ServiceGateway, id); ok && addr == want {
				return
			}
			time.Sleep(time.Millisecond)
		}
		addr, ok := dir.Resolve(ServiceGateway, id)
		t.Fatalf("Resolve(%s) = %q,%v, want %q", id, addr, ok, want)
	}
	waitResolve("gw-1", "a:1")
	f.waitWatchers(t, 1)

	f.set("/im/registry/gateway/gw-2", "b:1")
	waitResolve("gw-2", "b:1")
	f.del("/im/registry/gateway/gw-1")
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := dir.Resolve(ServiceGateway, "gw-1"); !ok {
			break
		}
		time.Sleep(time.Millisecond)
	}
	if _, ok := dir.Resolve(ServiceGateway, "gw-1"); ok {
		t.Fatal("删除事件后 gw-1 应从目录消失")
	}

	cancel()
	waitDone(t, done)
}
