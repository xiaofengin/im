package store

import (
	"context"
	"testing"
)

func TestMemberVersionGuardedReplace(t *testing.T) {
	s := openTestStore(t, "alice")
	ctx := context.Background()
	first := []GroupMember{{UID: "u1", Role: 1}, {UID: "u2", Role: 2}}
	if err := s.ReplaceGroupMembers(ctx, "g:1", first, 10); err != nil {
		t.Fatal(err)
	}
	if err := s.AdvanceMemberVersion(ctx, "g:1", 12); err != nil {
		t.Fatal(err)
	}
	stale := []GroupMember{{UID: "stale", Role: 1}}
	if err := s.ReplaceGroupMembers(ctx, "g:1", stale, 10); err != nil {
		t.Fatal(err)
	}
	members, err := s.ListGroupMembers(ctx, "g:1")
	if err != nil || len(members) != 2 {
		t.Fatalf("旧快照覆盖了新缓存: %+v, %v", members, err)
	}
	if err := s.AdvanceMemberVersion(ctx, "g:1", 9); err != nil {
		t.Fatal(err)
	}
	version, err := s.MemberVersion(ctx, "g:1")
	if err != nil || version != 12 {
		t.Fatalf("版本不应回退: %d, %v", version, err)
	}
	if err := s.ReplaceGroupMembers(ctx, "g:1", []GroupMember{{UID: "u3", Role: 3}}, 12); err != nil {
		t.Fatal(err)
	}
	members, err = s.ListGroupMembers(ctx, "g:1")
	if err != nil || len(members) != 1 || members[0].UID != "u3" {
		t.Fatalf("同版本替换失败: %+v, %v", members, err)
	}
	if err := s.ReplaceGroupMembers(ctx, "", first, 1); err == nil {
		t.Fatal("空 cid 应报错")
	}
	if err := s.ReplaceGroupMembers(ctx, "g:1", []GroupMember{{UID: ""}}, 1); err == nil {
		t.Fatal("空成员 uid 应报错")
	}
}
