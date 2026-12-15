package channel

import (
	"errors"
	"strings"
	"testing"
)

func TestValidateUID(t *testing.T) {
	valid := []string{"a", "u1", "u1001", "user_name", "user-name", "a0_-9z", strings.Repeat("a", MaxUIDLen)}
	for _, uid := range valid {
		if err := ValidateUID(uid); err != nil {
			t.Errorf("ValidateUID(%q) = %v, want nil", uid, err)
		}
	}
	invalid := []string{"", "A", "Alice", "u1:u2", "u 1", "u.1", "ü", strings.Repeat("a", MaxUIDLen+1)}
	for _, uid := range invalid {
		if err := ValidateUID(uid); !errors.Is(err, ErrInvalidUID) {
			t.Errorf("ValidateUID(%q) = %v, want ErrInvalidUID", uid, err)
		}
	}
}

func TestSingleCID(t *testing.T) {
	cases := []struct {
		a, b string
		want string
	}{
		{"u1001", "u1002", "s:u1001:u1002"},
		{"u1002", "u1001", "s:u1001:u1002"},
		{"bob", "alice", "s:alice:bob"},
		{"alice", "bob", "s:alice:bob"},
		// 按字节序比较：'1' < '2'，所以 u10 < u2。
		{"u2", "u10", "s:u10:u2"},
		{"u10", "u2", "s:u10:u2"},
		{strings.Repeat("a", MaxUIDLen), "z", "s:" + strings.Repeat("a", MaxUIDLen) + ":z"},
	}
	for _, tc := range cases {
		got, err := SingleCID(tc.a, tc.b)
		if err != nil {
			t.Errorf("SingleCID(%q, %q) err = %v", tc.a, tc.b, err)
			continue
		}
		if got != tc.want {
			t.Errorf("SingleCID(%q, %q) = %q, want %q", tc.a, tc.b, got, tc.want)
		}
		// 规范化 cid 必须能被解析回排序后的双方。
		a, b, err := ParseSingleCID(got)
		if err != nil {
			t.Errorf("ParseSingleCID(%q) err = %v", got, err)
			continue
		}
		if a > b {
			t.Errorf("ParseSingleCID(%q) 未排序: %q, %q", got, a, b)
		}
		if (a != tc.a && a != tc.b) || (b != tc.a && b != tc.b) {
			t.Errorf("ParseSingleCID(%q) = %q, %q; want members %q, %q", got, a, b, tc.a, tc.b)
		}
	}

	// 非法 uid。
	if _, err := SingleCID("", "bob"); !errors.Is(err, ErrInvalidUID) {
		t.Errorf("空 uid_a err = %v, want ErrInvalidUID", err)
	}
	if _, err := SingleCID("alice", "Bob"); !errors.Is(err, ErrInvalidUID) {
		t.Errorf("非法 uid_b err = %v, want ErrInvalidUID", err)
	}
	if _, err := SingleCID("a:b", "c"); !errors.Is(err, ErrInvalidUID) {
		t.Errorf("含冒号 uid err = %v, want ErrInvalidUID", err)
	}
	// 双方相同。
	if _, err := SingleCID("alice", "alice"); !errors.Is(err, ErrSameUID) {
		t.Errorf("相同 uid err = %v, want ErrSameUID", err)
	}
}

func TestParseSingleCID(t *testing.T) {
	a, b, err := ParseSingleCID("s:alice:bob")
	if err != nil || a != "alice" || b != "bob" {
		t.Fatalf("ParseSingleCID = %q, %q, %v; want alice, bob", a, b, err)
	}

	// 非规范/非法 cid。
	invalid := []string{
		"",
		"s:",
		"s:alice",
		"s:alice:",
		"s::bob",
		"s:alice:bob:c",
		"g:123",
		"n:u1",
		"alice:bob",
		"x:alice:bob",
		"s:Alice:bob",
		"s:alice:Bob",
		"s:bob:alice", // 未按字节序排序
		"s:alice:alice",
		"s:alice:bob\n",
		"s:alice :bob",
	}
	for _, cid := range invalid {
		if _, _, err := ParseSingleCID(cid); !errors.Is(err, ErrInvalidCID) {
			t.Errorf("ParseSingleCID(%q) err = %v, want ErrInvalidCID", cid, err)
		}
	}
}

func TestSinglePeer(t *testing.T) {
	cid := "s:alice:bob"
	if peer, err := SinglePeer(cid, "alice"); err != nil || peer != "bob" {
		t.Errorf("SinglePeer(alice) = %q, %v; want bob", peer, err)
	}
	if peer, err := SinglePeer(cid, "bob"); err != nil || peer != "alice" {
		t.Errorf("SinglePeer(bob) = %q, %v; want alice", peer, err)
	}
	if _, err := SinglePeer(cid, "carol"); !errors.Is(err, ErrNotMember) {
		t.Errorf("非成员 err = %v, want ErrNotMember", err)
	}
	if _, err := SinglePeer("g:1", "alice"); !errors.Is(err, ErrInvalidCID) {
		t.Errorf("非法 cid err = %v, want ErrInvalidCID", err)
	}
}
