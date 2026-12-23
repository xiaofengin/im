package conn

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"
)

type fakeResolver struct {
	mu    sync.Mutex
	calls int
	urls  []string
	err   error
}

func (r *fakeResolver) Resolve(context.Context, []string) ([]string, error) {
	r.mu.Lock()
	r.calls++
	r.mu.Unlock()
	return append([]string(nil), r.urls...), r.err
}

func (r *fakeResolver) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.calls
}

func TestEndpointCachePreferredAndRefresh(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	resolver := &fakeResolver{urls: []string{"b", "a", "b"}}
	s, err := NewEndpointSource(EndpointOptions{
		Resolver: resolver, CacheTTL: 10 * time.Minute,
		Now: func() time.Time { return now },
	})
	if err != nil {
		t.Fatal(err)
	}
	key, urls, err := s.Endpoints(context.Background(), []string{"seed", "seed"})
	if err != nil || key != "seed" || len(urls) != 2 || urls[0] != "b" || urls[1] != "a" {
		t.Fatalf("Endpoints = %q %v %v", key, urls, err)
	}
	s.MarkPreferred(key, "a")
	_, urls, _ = s.Endpoints(context.Background(), []string{"seed"})
	if urls[0] != "a" || resolver.count() != 1 {
		t.Fatalf("首选或缓存错误: %v calls=%d", urls, resolver.count())
	}
	s.MarkPreferred(key, "missing")
	_, urls, _ = s.Endpoints(context.Background(), []string{"seed"})
	if urls[0] != "a" {
		t.Fatalf("不存在的地址不应成为首选: %v", urls)
	}

	now = now.Add(11 * time.Minute)
	_, _, _ = s.Endpoints(context.Background(), []string{"seed"})
	if resolver.count() != 2 {
		t.Fatalf("过期后未刷新: calls=%d", resolver.count())
	}

	resolver.err = errors.New("dns down")
	_, urls, err = s.Endpoints(context.Background(), []string{"seed"})
	if err != nil || urls[0] != "a" {
		t.Fatalf("DNS 失败应使用过期首选缓存: %v %v", urls, err)
	}
}

func TestEndpointStaticFallbackAndPreferredRemoval(t *testing.T) {
	resolver := &fakeResolver{err: errors.New("dns down")}
	s, _ := NewEndpointSource(EndpointOptions{Resolver: resolver})
	key, urls, err := s.Endpoints(context.Background(), []string{" b ", "a", "b"})
	if err != nil || len(urls) != 2 || urls[0] != "b" {
		t.Fatalf("静态回退 = %v %v", urls, err)
	}
	s.MarkPreferred(key, "b")
	_, urls, _ = s.Endpoints(context.Background(), []string{"b", "a"})
	if urls[0] != "b" {
		t.Fatalf("静态地址首选 = %v", urls)
	}
	resolver.err = nil
	resolver.urls = []string{"a"}
	_, urls, _ = s.Endpoints(context.Background(), []string{"b", "a"})
	if len(urls) != 1 || urls[0] != "a" {
		t.Fatalf("刷新后首选未清理: %v", urls)
	}
}

func TestEndpointConcurrentResolve(t *testing.T) {
	resolver := &fakeResolver{urls: []string{"a"}}
	s, _ := NewEndpointSource(EndpointOptions{Resolver: resolver})
	var wg sync.WaitGroup
	for range 32 {
		wg.Go(func() {
			_, _, err := s.Endpoints(context.Background(), []string{"seed"})
			if err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if resolver.count() != 1 {
		t.Fatalf("并发解析次数 = %d, want 1", resolver.count())
	}
}

func TestEndpointValidation(t *testing.T) {
	if _, err := NewEndpointSource(EndpointOptions{CacheTTL: -1}); err == nil {
		t.Fatal("负 TTL 应报错")
	}
	var source *EndpointSource
	if _, _, err := source.Endpoints(nil, []string{"a"}); err == nil {
		t.Fatal("nil Source 应报错")
	}
	s, _ := NewEndpointSource(EndpointOptions{})
	if _, _, err := s.Endpoints(nil, []string{"", " "}); err == nil {
		t.Fatal("空地址列表应报错")
	}
	source.MarkPreferred("missing", "a")
}
