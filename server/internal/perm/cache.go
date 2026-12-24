package perm

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
)

type roleCacheEntry struct {
	role      int8
	exists    bool
	expiresAt time.Time
}

type RoleCache struct {
	mu      sync.Mutex
	entries map[string]roleCacheEntry
	ttl     time.Duration
	now     func() time.Time
}

func NewRoleCache(ttl time.Duration, now func() time.Time) *RoleCache {
	if ttl <= 0 {
		ttl = 15 * time.Second
	}
	if now == nil {
		now = time.Now
	}
	return &RoleCache{entries: make(map[string]roleCacheEntry), ttl: ttl, now: now}
}

func roleCacheKey(cid, uid string) string { return cid + "\x00" + uid }

func (c *RoleCache) Get(cid, uid string) (int8, bool, bool) {
	if c == nil {
		return 0, false, false
	}
	key := roleCacheKey(cid, uid)
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[key]
	if !ok || c.now().After(entry.expiresAt) {
		delete(c.entries, key)
		return 0, false, false
	}
	return entry.role, entry.exists, true
}

func (c *RoleCache) Set(cid, uid string, role int8, exists bool) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.entries[roleCacheKey(cid, uid)] = roleCacheEntry{role: role, exists: exists, expiresAt: c.now().Add(c.ttl)}
	c.mu.Unlock()
}

func (c *RoleCache) Invalidate(cid, uid string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	delete(c.entries, roleCacheKey(cid, uid))
	c.mu.Unlock()
}

func (c *RoleCache) InvalidateGroup(cid string) {
	if c == nil {
		return
	}
	prefix := cid + "\x00"
	c.mu.Lock()
	for key := range c.entries {
		if len(key) >= len(prefix) && key[:len(prefix)] == prefix {
			delete(c.entries, key)
		}
	}
	c.mu.Unlock()
}

type MemberStore interface {
	GetChannelMember(ctx context.Context, cid, uid string) (*sqlcgen.ChannelMember, error)
}

type RoleResolver struct {
	store MemberStore
	cache *RoleCache
}

func NewRoleResolver(store MemberStore, cache *RoleCache) (*RoleResolver, error) {
	if store == nil || cache == nil {
		return nil, errors.New("perm: store/cache 不能为空")
	}
	return &RoleResolver{store: store, cache: cache}, nil
}

func (r *RoleResolver) Role(ctx context.Context, cid, uid string) (int8, bool, error) {
	if role, exists, ok := r.cache.Get(cid, uid); ok {
		return role, exists, nil
	}
	member, err := r.store.GetChannelMember(ctx, cid, uid)
	if err != nil {
		return 0, false, err
	}
	if member == nil {
		r.cache.Set(cid, uid, 0, false)
		return 0, false, nil
	}
	r.cache.Set(cid, uid, member.Role, true)
	return member.Role, true, nil
}
