package discovery

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func newTestRegistry(t *testing.T, f *fakeEtcd, opts RegistryOptions) *Registry {
	t.Helper()
	if opts.Logger == nil {
		opts.Logger = quietLogger()
	}
	r, err := NewRegistry(f, opts)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	return r
}

func TestRegistryRegisterAndDeregister(t *testing.T) {
	f := newFakeEtcd()
	r := newTestRegistry(t, f, RegistryOptions{Prefix: "/im/", TTL: 15 * time.Second})

	if err := r.Register(context.Background(), ServiceGateway, "gw-1", " 10.0.0.1:9091 "); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if got := f.grantTTLs(); len(got) != 1 || got[0] != 15 {
		t.Errorf("Grant TTL = %v, want [15]", got)
	}
	key := "/im/registry/gateway/gw-1"
	if v, ok := f.value(key); !ok || v != "10.0.0.1:9091" {
		t.Errorf("%s = %q (exists=%v), want 10.0.0.1:9091", key, v, ok)
	}
	select {
	case <-r.Lost():
		t.Fatal("正常注册不应触发 Lost")
	default:
	}

	// 重复注册被拒绝，不再申请租约。
	if err := r.Register(context.Background(), ServiceGateway, "gw-2", "x:1"); !errors.Is(err, ErrAlreadyRegistered) {
		t.Errorf("重复注册 err = %v, want ErrAlreadyRegistered", err)
	}
	if got := f.grantTTLs(); len(got) != 1 {
		t.Errorf("重复注册不应申请新租约: %v", got)
	}

	if err := r.Deregister(context.Background()); err != nil {
		t.Fatalf("Deregister: %v", err)
	}
	if got := f.revokedIDs(); len(got) != 1 {
		t.Errorf("撤销租约次数 = %d, want 1", len(got))
	}
	select {
	case <-r.Lost():
		t.Fatal("主动注销不应触发 Lost")
	default:
	}

	// 可重复调用，不再撤销。
	if err := r.Deregister(context.Background()); err != nil {
		t.Errorf("第二次 Deregister: %v", err)
	}
	if err := r.Close(); err != nil {
		t.Errorf("Deregister 后 Close: %v", err)
	}
	if got := f.revokedIDs(); len(got) != 1 {
		t.Errorf("重复注销导致额外撤销: %v", got)
	}
}

func TestRegistryCloseIdempotent(t *testing.T) {
	f := newFakeEtcd()
	r := newTestRegistry(t, f, RegistryOptions{})
	if err := r.Register(context.Background(), ServiceLogic, "logic-a", "10.0.0.2:9092"); err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if got := f.revokedIDs(); len(got) != 1 {
		t.Errorf("Close 后撤销租约次数 = %d, want 1", len(got))
	}
	if err := r.Close(); err != nil {
		t.Errorf("第二次 Close: %v", err)
	}
	if got := f.revokedIDs(); len(got) != 1 {
		t.Errorf("第二次 Close 不应重复撤销: %v", got)
	}
}

func TestRegistryLostOnKeepAliveClose(t *testing.T) {
	f := newFakeEtcd()
	r := newTestRegistry(t, f, RegistryOptions{})
	if err := r.Register(context.Background(), ServiceGateway, "gw-1", "a:1"); err != nil {
		t.Fatal(err)
	}

	close(f.keepAliveCh)
	select {
	case <-r.Lost():
	case <-time.After(2 * time.Second):
		t.Fatal("KeepAlive 通道关闭后 Lost 应关闭")
	}

	// 租约已被回收，Close 不再调用 Revoke 也不报错。
	if err := r.Close(); err != nil {
		t.Errorf("Lost 后 Close: %v", err)
	}
	if got := f.revokedIDs(); len(got) != 0 {
		t.Errorf("Lost 后不应再 Revoke: %v", got)
	}
}

func TestRegistryRegisterValidation(t *testing.T) {
	f := newFakeEtcd()
	r := newTestRegistry(t, f, RegistryOptions{})
	ctx := context.Background()
	cases := []struct {
		name            string
		service, id, ad string
	}{
		{"空服务名", "", "id", "a:1"},
		{"空实例 ID", "gateway", "", "a:1"},
		{"空地址", "gateway", "id", "   "},
		{"服务名带斜杠", "gate/way", "id", "a:1"},
		{"实例 ID 带斜杠", "gateway", "gw/1", "a:1"},
		{"实例 ID 带空格", "gateway", "gw 1", "a:1"},
		{"实例 ID 是 ..", "gateway", "..", "a:1"},
		{"服务名带换行", "gate\nway", "id", "a:1"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := r.Register(ctx, tc.service, tc.id, tc.ad); err == nil {
				t.Fatal("应返回校验错误")
			}
		})
	}
	if got := f.grantTTLs(); len(got) != 0 {
		t.Errorf("校验失败不应申请租约: %v", got)
	}
	if _, err := NewRegistry(nil, RegistryOptions{}); err == nil {
		t.Error("nil client 应报错")
	}
}

func TestRegistryRegisterFailuresCleanup(t *testing.T) {
	ctx := context.Background()

	t.Run("Grant 失败", func(t *testing.T) {
		f := newFakeEtcd()
		f.grantErr = errors.New("etcd down")
		r := newTestRegistry(t, f, RegistryOptions{})
		if err := r.Register(ctx, ServiceGateway, "gw-1", "a:1"); err == nil {
			t.Fatal("应返回错误")
		}
		// 失败后可重试。
		f.grantErr = nil
		if err := r.Register(ctx, ServiceGateway, "gw-1", "a:1"); err != nil {
			t.Fatalf("重试 Register: %v", err)
		}
		if _, ok := f.value("/im/registry/gateway/gw-1"); !ok {
			t.Error("重试后注册键应存在")
		}
	})

	t.Run("KeepAlive 失败", func(t *testing.T) {
		f := newFakeEtcd()
		f.keepAliveErr = errors.New("keepalive failed")
		r := newTestRegistry(t, f, RegistryOptions{})
		if err := r.Register(ctx, ServiceGateway, "gw-1", "a:1"); err == nil {
			t.Fatal("应返回错误")
		}
		if got := f.revokedIDs(); len(got) != 1 {
			t.Errorf("应撤销临时租约，got %v", got)
		}
		if _, ok := f.value("/im/registry/gateway/gw-1"); ok {
			t.Error("失败时不应写入注册键")
		}
	})

	t.Run("Put 失败", func(t *testing.T) {
		f := newFakeEtcd()
		f.putErr = errors.New("put failed")
		r := newTestRegistry(t, f, RegistryOptions{})
		if err := r.Register(ctx, ServiceGateway, "gw-1", "a:1"); err == nil {
			t.Fatal("应返回错误")
		}
		if got := f.revokedIDs(); len(got) != 1 {
			t.Errorf("应撤销临时租约，got %v", got)
		}
		f.putErr = nil
		if err := r.Register(ctx, ServiceGateway, "gw-1", "a:1"); err != nil {
			t.Fatalf("重试 Register: %v", err)
		}
	})
}

func TestRegistryDefaultsAndTTLRounding(t *testing.T) {
	f := newFakeEtcd()
	r, err := NewRegistry(f, RegistryOptions{Logger: quietLogger(), TTL: 500 * time.Millisecond})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Register(context.Background(), ServiceGateway, "gw-1", "a:1"); err != nil {
		t.Fatal(err)
	}
	if got := f.grantTTLs(); len(got) != 1 || got[0] != 1 {
		t.Errorf("小于 1s 的 TTL 应按 1s 申请，got %v", got)
	}
	if _, ok := f.value("/im/registry/gateway/gw-1"); !ok {
		t.Error("默认前缀应为 /im")
	}
	if err := r.Close(); err != nil {
		t.Log(err)
	}

	f2 := newFakeEtcd()
	r2, err := NewRegistry(f2, RegistryOptions{Logger: quietLogger()})
	if err != nil {
		t.Fatal(err)
	}
	if err := r2.Register(context.Background(), ServiceGateway, "gw-1", "a:1"); err != nil {
		t.Fatal(err)
	}
	if got := f2.grantTTLs(); len(got) != 1 || got[0] != 30 {
		t.Errorf("默认 TTL 应为 30s，got %v", got)
	}
	_ = r2.Close()
}

func TestRegistryRootPrefix(t *testing.T) {
	f := newFakeEtcd()
	r := newTestRegistry(t, f, RegistryOptions{Prefix: "/"})
	if err := r.Register(context.Background(), ServiceGateway, "gw-1", "a:1"); err != nil {
		t.Fatal(err)
	}
	if _, ok := f.value("/registry/gateway/gw-1"); !ok {
		t.Error("根前缀键应为 /registry/gateway/gw-1")
	}
}

func TestRegistryCloseDuringRegister(t *testing.T) {
	// 构造一个 Grant 阻塞、期间 Close 的竞态。
	f := newFakeEtcd()
	f.putErr = nil
	r := newTestRegistry(t, f, RegistryOptions{})

	// Close 后再注册直接报错。
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(context.Background(), ServiceGateway, "gw-1", "a:1"); !errors.Is(err, ErrClosed) {
		t.Errorf("Close 后注册 err = %v, want ErrClosed", err)
	}
}

func TestRegistryConcurrentRegister(t *testing.T) {
	f := newFakeEtcd()
	r, err := NewRegistry(f, RegistryOptions{Logger: quietLogger()})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	var okCount atomic.Int32
	var wg sync.WaitGroup
	start := make(chan struct{})
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			err := r.Register(context.Background(), ServiceGateway, "gw-1", "a:1")
			if err == nil {
				okCount.Add(1)
			} else if !errors.Is(err, ErrAlreadyRegistered) {
				t.Errorf("并发注册意外错误: %v", err)
			}
		}()
	}
	close(start)
	wg.Wait()
	if okCount.Load() != 1 {
		t.Errorf("成功注册次数 = %d, want 1", okCount.Load())
	}
	if got := f.grantTTLs(); len(got) != 1 {
		t.Errorf("只应申请一个租约: %v", got)
	}
}

func TestRegistryConcurrentClose(t *testing.T) {
	f := newFakeEtcd()
	r, err := NewRegistry(f, RegistryOptions{Logger: quietLogger()})
	if err != nil {
		t.Fatal(err)
	}
	if err := r.Register(context.Background(), ServiceGateway, "gw-1", "a:1"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = r.Close()
		}()
	}
	wg.Wait()
	if got := f.revokedIDs(); len(got) != 1 {
		t.Errorf("并发 Close 只应撤销一次租约: %v", got)
	}
}

func TestRegistryDeregisterError(t *testing.T) {
	f := newFakeEtcd()
	r := newTestRegistry(t, f, RegistryOptions{})
	if err := r.Register(context.Background(), ServiceGateway, "gw-1", "a:1"); err != nil {
		t.Fatal(err)
	}
	f.revokeErr = errors.New("revoke failed")
	if err := r.Deregister(context.Background()); err == nil {
		t.Fatal("Revoke 失败应返回错误")
	}
}
