package conn

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
)

const defaultEndpointCacheTTL = 10 * time.Minute

// HTTPDNS 由原生层批量解析 WebSocket 地址，可返回同 scheme 的备用地址。
type HTTPDNS interface {
	Resolve(ctx context.Context, urls []string) ([]string, error)
}

// EndpointOptions 配置地址缓存与解析。
type EndpointOptions struct {
	Resolver HTTPDNS
	CacheTTL time.Duration
	Now      func() time.Time
}

type endpointEntry struct {
	urls      []string
	preferred string
	expiresAt time.Time
}

// EndpointSource 管理地址列表缓存、过期刷新与最优地址记忆。
type EndpointSource struct {
	resolver HTTPDNS
	ttl      time.Duration
	now      func() time.Time

	mu        sync.RWMutex
	resolveMu sync.Mutex
	entries   map[string]*endpointEntry
}

// NewEndpointSource 创建地址源。
func NewEndpointSource(opts EndpointOptions) (*EndpointSource, error) {
	if opts.CacheTTL == 0 {
		opts.CacheTTL = defaultEndpointCacheTTL
	}
	if opts.CacheTTL < 0 {
		return nil, errors.New("conn: 地址缓存 TTL 不能为负数")
	}
	if opts.Now == nil {
		opts.Now = time.Now
	}
	return &EndpointSource{
		resolver: opts.Resolver, ttl: opts.CacheTTL, now: opts.Now,
		entries: make(map[string]*endpointEntry),
	}, nil
}

// Endpoints 返回去重后的地址，首选地址排在第一位。key 用于后续 MarkPreferred。
// HTTPDNS 失败时使用未过期或过期缓存；没有缓存时回退到静态 seeds。
func (s *EndpointSource) Endpoints(ctx context.Context, seeds []string) (key string, urls []string, err error) {
	if s == nil {
		return "", nil, errors.New("conn: EndpointSource 未初始化")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	seeds = normalizeEndpoints(seeds)
	if len(seeds) == 0 {
		return "", nil, errors.New("conn: WebSocket 地址列表不能为空")
	}
	key = strings.Join(seeds, "\x00")
	if cached, ok := s.cached(key, true); ok {
		return key, cached, nil
	}

	s.resolveMu.Lock()
	defer s.resolveMu.Unlock()
	if cached, ok := s.cached(key, true); ok {
		return key, cached, nil
	}
	if s.resolver != nil {
		resolved, resolveErr := s.resolver.Resolve(ctx, append([]string(nil), seeds...))
		resolved = normalizeEndpoints(resolved)
		if resolveErr == nil && len(resolved) > 0 {
			s.mu.Lock()
			entry := s.entries[key]
			if entry == nil {
				entry = &endpointEntry{}
				s.entries[key] = entry
			}
			entry.urls = append([]string(nil), resolved...)
			entry.expiresAt = s.now().Add(s.ttl)
			if !containsEndpoint(resolved, entry.preferred) {
				entry.preferred = ""
			}
			ordered := entry.ordered()
			s.mu.Unlock()
			return key, ordered, nil
		}
	}
	if cached, ok := s.cached(key, false); ok {
		return key, cached, nil
	}

	s.mu.Lock()
	s.entries[key] = &endpointEntry{urls: append([]string(nil), seeds...)}
	s.mu.Unlock()
	return key, append([]string(nil), seeds...), nil
}

// MarkPreferred 记忆竞速成功的地址，后续 Endpoints 会优先返回它。
func (s *EndpointSource) MarkPreferred(key, rawURL string) {
	if s == nil || rawURL == "" {
		return
	}
	s.mu.Lock()
	if entry := s.entries[key]; entry != nil && containsEndpoint(entry.urls, rawURL) {
		entry.preferred = rawURL
	}
	s.mu.Unlock()
}

func (s *EndpointSource) cached(key string, freshOnly bool) ([]string, bool) {
	s.mu.RLock()
	entry := s.entries[key]
	if entry == nil || (freshOnly && !s.now().Before(entry.expiresAt)) {
		s.mu.RUnlock()
		return nil, false
	}
	ordered := entry.ordered()
	s.mu.RUnlock()
	return ordered, true
}

func (e *endpointEntry) ordered() []string {
	if e == nil {
		return nil
	}
	out := make([]string, 0, len(e.urls))
	if e.preferred != "" {
		out = append(out, e.preferred)
	}
	for _, rawURL := range e.urls {
		if rawURL != e.preferred {
			out = append(out, rawURL)
		}
	}
	return out
}

func normalizeEndpoints(urls []string) []string {
	seen := make(map[string]struct{}, len(urls))
	out := make([]string, 0, len(urls))
	for _, rawURL := range urls {
		rawURL = strings.TrimSpace(rawURL)
		if rawURL == "" {
			continue
		}
		if _, exists := seen[rawURL]; exists {
			continue
		}
		seen[rawURL] = struct{}{}
		out = append(out, rawURL)
	}
	return out
}

func containsEndpoint(urls []string, target string) bool {
	for _, rawURL := range urls {
		if rawURL == target {
			return true
		}
	}
	return false
}
