//go:build integration

package main

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	clientv3 "go.etcd.io/etcd/client/v3"

	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/retention"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
)

func TestM1JanitorRealEtcdLockMySQLDeleteAndMinSeq(t *testing.T) {
	env := newM1Env(t)
	alice, bob := env.uidBase+"ja", env.uidBase+"jb"
	cid := env.seedSingle(t, alice, bob)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	ac := env.dial(t, alice, "janitor-a", 1)
	const total = 12
	for i := 0; i < total; i++ {
		if _, err := ac.SendText(ctx, cid, fmt.Sprintf("janitor-msg-%02d", i+1), fmt.Sprintf("jmsg-%d-%s", i, cid)); err != nil {
			t.Fatalf("发送第 %d 条: %v", i+1, err)
		}
	}
	// 将 seq <= 9 的消息设为 10 天前（触发 Days=7 的时间清理，MaxMessages=20 不触发条数清理）
	cutoffOld := time.Now().Add(-10 * 24 * time.Hour).UnixMilli()
	if _, err := env.db.ExecContext(ctx, "UPDATE messages SET created_at = ? WHERE cid = ? AND seq <= 9", cutoffOld, cid); err != nil {
		t.Fatal(err)
	}

	etcdCli1, err := clientv3.New(clientv3.Config{Endpoints: env.cfg.Etcd.Endpoints, DialTimeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer etcdCli1.Close()
	etcdCli2, err := clientv3.New(clientv3.Config{Endpoints: env.cfg.Etcd.Endpoints, DialTimeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer etcdCli2.Close()

	lockKey := env.cfg.Etcd.Prefix + "/locks/test-janitor"
	l1, err := retention.NewEtcdLocker(etcdCli1, lockKey, 30)
	if err != nil {
		t.Fatal(err)
	}
	defer l1.Close()
	l2, err := retention.NewEtcdLocker(etcdCli2, lockKey, 30)
	if err != nil {
		t.Fatal(err)
	}
	defer l2.Close()

	// 真实 etcd 锁互斥：l1 持有时 l2 必须 TryLock 失败
	rel1, ok1, err := l1.TryLock(ctx)
	if err != nil || !ok1 {
		t.Fatalf("l1 首次抢锁失败: ok=%v err=%v", ok1, err)
	}
	_, ok2, err := l2.TryLock(ctx)
	if err != nil || ok2 {
		t.Fatalf("l1 持锁期间 l2 不应抢到锁: ok=%v err=%v", ok2, err)
	}
	if err := rel1(); err != nil {
		t.Fatal(err)
	}
	rel2, ok2b, err := l2.TryLock(ctx)
	if err != nil || !ok2b {
		t.Fatalf("l1 释放后 l2 应能抢到锁: %v", err)
	}
	_ = rel2()

	cfg := config.Default()
	cfg.Retention.Single = config.RetentionRule{Days: 7, MaxMessages: 20}
	cfg.Retention.Group = config.RetentionRule{Days: 0, MaxMessages: 0}
	cfg.Retention.System = config.RetentionRule{Days: 0, MaxMessages: 0}
	cfg.Retention.UserEventsDays = 0
	cfg.Retention.BatchSize = 3 // 小批量验证多批循环
	cfg.Retention.BatchPause = config.Duration(5 * time.Millisecond)

	// 重新使用 l1 跑 janitor（注意上面 l2 已释放锁）
	j, err := retention.NewJanitor(retention.Options{
		Provider: staticProviderShim{cfg}, Store: sqlcgen.New(env.db), Locker: l1, Registry: prometheus.NewRegistry(),
	})
	if err != nil {
		t.Fatal(err)
	}
	stats, err := j.RunOnce(ctx)
	if err != nil {
		t.Fatalf("RunOnce 失败: %v", err)
	}
	if stats.RowsDeleted < 9 {
		t.Fatalf("预期至少物理删除 9 条消息，实际 stats=%+v", stats)
	}

	var oldLeft int
	if err := env.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM messages WHERE cid = ? AND created_at < ?", time.Now().Add(-7*24*time.Hour).UnixMilli(), cid).Scan(&oldLeft); err != nil {
		t.Fatal(err)
	}
	if oldLeft != 0 {
		t.Fatalf("过期消息仍残留 %d 条", oldLeft)
	}
	var remaining, minSeq, dbMinSeq uint64
	if err := env.db.QueryRowContext(ctx, "SELECT COUNT(*), COALESCE(MIN(seq), 0), (SELECT min_seq FROM channels WHERE cid = ?) FROM messages WHERE cid = ?", cid, cid).Scan(&remaining, &dbMinSeq, &minSeq); err != nil {
		t.Fatal(err)
	}
	// 单聊包含 1 个 channel.created 等事件 seq，消息 seq 起始可能为 1 或更大；min_seq 必须覆盖被删区间（>= 剩余最小消息 seq 且 > 被删最后 seq）
	if remaining != 3 {
		t.Fatalf("应保留最近 3 条未过期消息，实际剩 %d (minSeq=%d min_msg=%d)", remaining, minSeq, dbMinSeq)
	}
	if minSeq < dbMinSeq || minSeq == 1 {
		t.Fatalf("channels.min_seq 未推进: min_seq=%d 剩余最小消息 seq=%d", minSeq, dbMinSeq)
	}

	// 第二轮幂等：再删应为 0 行
	stats2, err := j.RunOnce(ctx)
	if err != nil || stats2.RowsDeleted != 0 {
		t.Fatalf("第二轮幂等应删除 0 行: %+v err=%v", stats2, err)
	}
}

type staticProviderShim struct{ c *config.Config }

func (p staticProviderShim) Get() *config.Config { return p.c }
