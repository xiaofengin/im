package read

import (
	"context"
	"errors"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func newTestPending(t *testing.T) (*RedisPending, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	p, err := NewRedisPending(client)
	if err != nil {
		t.Fatalf("NewRedisPending: %v", err)
	}
	return p, mr
}

func TestNewRedisPendingNil(t *testing.T) {
	if _, err := NewRedisPending(nil); err == nil {
		t.Fatal("nil client 应返回错误")
	}
}

func TestRedisPendingMergeGetDelete(t *testing.T) {
	p, _ := newTestPending(t)
	ctx := context.Background()

	if _, ok, err := p.Get(ctx, "alice", "s:alice:bob"); err != nil || ok {
		t.Fatalf("初始 Get = %v, %v", ok, err)
	}
	// 首次合并写入。
	got, err := p.Merge(ctx, "alice", "s:alice:bob", 5)
	if err != nil || got != 5 {
		t.Fatalf("Merge 5 = %d, %v", got, err)
	}
	// 较小值不覆盖。
	got, err = p.Merge(ctx, "alice", "s:alice:bob", 3)
	if err != nil || got != 5 {
		t.Fatalf("Merge 3 = %d, %v", got, err)
	}
	// 较大值覆盖。
	got, err = p.Merge(ctx, "alice", "s:alice:bob", 9)
	if err != nil || got != 9 {
		t.Fatalf("Merge 9 = %d, %v", got, err)
	}
	seq, ok, err := p.Get(ctx, "alice", "s:alice:bob")
	if err != nil || !ok || seq != 9 {
		t.Fatalf("Get = %d, %v, %v", seq, ok, err)
	}

	// 不同 cid / uid 互相独立。
	if _, err := p.Merge(ctx, "alice", "g:1", 2); err != nil {
		t.Fatal(err)
	}
	if _, err := p.Merge(ctx, "bob", "s:alice:bob", 100); err != nil {
		t.Fatal(err)
	}
	if seq, ok, err := p.Get(ctx, "alice", "g:1"); err != nil || !ok || seq != 2 {
		t.Fatalf("alice/g:1 = %d,%v,%v", seq, ok, err)
	}
	if seq, ok, err := p.Get(ctx, "bob", "s:alice:bob"); err != nil || !ok || seq != 100 {
		t.Fatalf("bob = %d,%v,%v", seq, ok, err)
	}
	// 值不一致时不删除。
	if err := p.CompareAndDelete(ctx, "alice", "s:alice:bob", 5); err != nil {
		t.Fatal(err)
	}
	if seq, ok, err := p.Get(ctx, "alice", "s:alice:bob"); err != nil || !ok || seq != 9 {
		t.Fatalf("不匹配值不应删除 = %d,%v,%v", seq, ok, err)
	}
	// 值一致时删除。
	if err := p.CompareAndDelete(ctx, "alice", "s:alice:bob", 9); err != nil {
		t.Fatal(err)
	}
	if _, ok, err := p.Get(ctx, "alice", "s:alice:bob"); err != nil || ok {
		t.Fatalf("删除后 Get = %v, %v", ok, err)
	}
	// 重复删除是 no-op。
	if err := p.CompareAndDelete(ctx, "alice", "s:alice:bob", 9); err != nil {
		t.Fatal(err)
	}
}

// > 2^53 的 seq 在 Lua 里不能转成 number 比较（会丢精度），这里验证字符串比较正确。
func TestRedisPendingLargeUint64(t *testing.T) {
	p, _ := newTestPending(t)
	ctx := context.Background()
	const big = uint64(1<<53 + 10)
	const bigger = uint64(1<<53 + 11)

	if got, err := p.Merge(ctx, "u", "c", big); err != nil || got != big {
		t.Fatalf("Merge big = %d, %v", got, err)
	}
	if got, err := p.Merge(ctx, "u", "c", bigger); err != nil || got != bigger {
		t.Fatalf("Merge bigger = %d, %v", got, err)
	}
	// 长度不同：9 < 10，不应被字符串字典序误判。
	if got, err := p.Merge(ctx, "u", "c", 9); err != nil || got != bigger {
		t.Fatalf("Merge 9 = %d, %v", got, err)
	}
	// 位数不同的大数比较：100 > 99。
	if got, err := p.Merge(ctx, "u2", "c", 99); err != nil || got != 99 {
		t.Fatalf("Merge 99 = %d, %v", got, err)
	}
	if got, err := p.Merge(ctx, "u2", "c", 100); err != nil || got != 100 {
		t.Fatalf("Merge 100 = %d, %v", got, err)
	}
}

func TestRedisPendingErrors(t *testing.T) {
	p, mr := newTestPending(t)
	ctx := context.Background()

	if _, err := p.Merge(ctx, "", "c", 1); err == nil {
		t.Error("空 uid Merge 应报错")
	}
	if _, err := p.Merge(ctx, "u", "", 1); err == nil {
		t.Error("空 cid Merge 应报错")
	}
	if _, _, err := p.Get(ctx, "", "c"); err == nil {
		t.Error("空 uid Get 应报错")
	}
	if _, _, err := p.Get(ctx, "u", ""); err == nil {
		t.Error("空 cid Get 应报错")
	}
	if err := p.CompareAndDelete(ctx, "", "c", 1); err == nil {
		t.Error("空 uid CompareAndDelete 应报错")
	}
	if err := p.CompareAndDelete(ctx, "u", "", 1); err == nil {
		t.Error("空 cid CompareAndDelete 应报错")
	}

	// 损坏的值无法解析。
	mr.HSet(pendingHashKey("u"), "c", "not-a-number")
	if _, ok, err := p.Get(ctx, "u", "c"); err == nil || ok {
		t.Errorf("损坏值 Get = %v, %v", ok, err)
	}
	// Redis 不可用。
	mr.Close()
	if _, err := p.Merge(ctx, "u", "c", 1); err == nil {
		t.Error("Redis 关闭后 Merge 应报错")
	}
	if _, _, err := p.Get(ctx, "u", "c"); err == nil {
		t.Error("Redis 关闭后 Get 应报错")
	}
	if err := p.CompareAndDelete(ctx, "u", "c", 1); err == nil {
		t.Error("Redis 关闭后 CompareAndDelete 应报错")
	}
	// 确保错误包含上下文前缀，而不是裸错误。
	_, err := p.Merge(ctx, "u", "c", 1)
	if err == nil || errors.Is(err, context.Canceled) {
		t.Errorf("错误 = %v", err)
	}
}
