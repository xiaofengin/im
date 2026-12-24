package perm

import (
	"context"
	"testing"
	"time"

	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

func TestDefaultPolicyMatrix(t *testing.T) {
	p := Policy{}
	user := Principal{Role: auth.RoleUser}
	admin := Principal{Role: auth.RoleAdmin}
	member := Context{IsGroup: true, InviteMode: 2, GroupRole: 1, IsMember: true}
	for _, action := range []Action{ActionSendMessage, ActionEditMessage, ActionRecall, ActionMemberAdd} {
		wantErr := action == ActionMemberAdd
		if err := p.Authorize(user, action, member); (err != nil) != wantErr {
			t.Errorf("action %s err=%v wantErr=%v", action, err, wantErr)
		}
		if err := p.Authorize(admin, action, member); err != nil {
			t.Errorf("admin action %s err=%v", action, err)
		}
	}
	if err := p.Authorize(user, ActionDeleteAll, member); err == nil {
		t.Fatal("普通成员不应有对所有人删除权限")
	}
	if err := p.Authorize(user, ActionDeleteAll, Context{IsGroup: true, IsOwner: true, IsMember: true}); err != nil {
		t.Fatalf("群主删除权限失败: %v", err)
	}
	if err := p.Authorize(user, ActionAdmin, Context{}); !errs.IsCode(err, 60001) {
		t.Fatalf("非 admin 执行管理操作 err=%v", err)
	}
	if err := p.Authorize(user, ActionSendMessage, Context{IsGroup: true}); !errs.IsCode(err, 30002) {
		t.Fatalf("非群成员应返回 30002: %v", err)
	}
}

func TestRoleCacheAndResolver(t *testing.T) {
	now := time.Unix(100, 0)
	cache := NewRoleCache(10*time.Second, func() time.Time { return now })
	cache.Set("g:1", "a", 2, true)
	if role, exists, ok := cache.Get("g:1", "a"); !ok || !exists || role != 2 {
		t.Fatalf("缓存读取 = %d/%v/%v", role, exists, ok)
	}
	now = now.Add(11 * time.Second)
	if _, _, ok := cache.Get("g:1", "a"); ok {
		t.Fatal("缓存过期后不应命中")
	}
	resolver, err := NewRoleResolver(fakeMemberStore{}, cache)
	if err != nil {
		t.Fatal(err)
	}
	role, exists, err := resolver.Role(context.Background(), "g:1", "a")
	if err != nil || !exists || role != 1 {
		t.Fatalf("resolver = %d/%v/%v", role, exists, err)
	}
	cache.Invalidate("g:1", "a")
	cache.InvalidateGroup("g:2")
	if _, _, ok := cache.Get("g:1", "a"); ok {
		t.Fatal("失效后仍命中")
	}
}

type fakeMemberStore struct{}

func (fakeMemberStore) GetChannelMember(context.Context, string, string) (*sqlcgen.ChannelMember, error) {
	return &sqlcgen.ChannelMember{Role: 1}, nil
}

func TestRoleContext(t *testing.T) {
	if RoleFromContext(context.Background()) != auth.RoleUser {
		t.Fatal("默认角色应为 user")
	}
	ctx := WithRole(context.Background(), auth.RoleAdmin)
	if RoleFromContext(ctx) != auth.RoleAdmin {
		t.Fatal("context admin 未生效")
	}
}
