//go:build integration

package main

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	clientv3 "go.etcd.io/etcd/client/v3"

	coreevent "github.com/xiaofeng/im/sdk/core/event"
	"github.com/xiaofeng/im/sdk/core/store"
	"github.com/xiaofeng/im/sdk/core/syncer"
	"github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/retention"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	imclient "github.com/xiaofeng/im/server/tools/imcli/internal/client"
)

func newRealJanitorForTest(t *testing.T, env *m1Env, cfg *config.Config) *retention.Janitor {
	t.Helper()
	cli, err := clientv3.New(clientv3.Config{Endpoints: env.cfg.Etcd.Endpoints, DialTimeout: 3 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cli.Close() })
	lk, err := retention.NewEtcdLocker(cli, env.cfg.Etcd.Prefix+"/locks/janitor-test", 30)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { lk.Close() })
	j, err := retention.NewJanitor(retention.Options{
		Provider: staticProviderShim{cfg}, Store: sqlcgen.New(env.db), Locker: lk, Registry: prometheus.NewRegistry(),
	})
	if err != nil {
		t.Fatal(err)
	}
	return j
}

func TestM1RetentionConcurrentSendDuringCleanup(t *testing.T) {
	env := newM1EnvConfig(t, func(c *config.Config) {
		c.Logic.RateLimit.SendPerSecond = 2000
		c.Logic.RateLimit.SendBurst = 2000
	})
	alice, bob := env.uidBase+"ca", env.uidBase+"cb"
	cid := env.seedSingle(t, alice, bob)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	ac := env.dial(t, alice, "conc-a", 1)
	bc := env.dial(t, bob, "conc-b", 1)
	for i := 0; i < 60; i++ {
		if _, err := ac.SendText(ctx, cid, fmt.Sprintf("old-%d", i), fmt.Sprintf("old-cm-%d-%s", i, cid)); err != nil {
			t.Fatal(err)
		}
	}
	// 前 50 条变为 40 天前，触发时间清理多批删除
	if _, err := env.db.ExecContext(ctx, "UPDATE messages SET created_at = ? WHERE cid = ? AND seq <= 50", time.Now().Add(-40*24*time.Hour).UnixMilli(), cid); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Retention.Single = config.RetentionRule{Days: 30, MaxMessages: 0}
	cfg.Retention.Group = config.RetentionRule{Days: 0, MaxMessages: 0}
	cfg.Retention.System = config.RetentionRule{Days: 0, MaxMessages: 0}
	cfg.Retention.UserEventsDays = 0
	cfg.Retention.BatchSize = 2
	cfg.Retention.BatchPause = config.Duration(8 * time.Millisecond)
	j := newRealJanitorForTest(t, env, cfg)

	janitorErr := make(chan error, 1)
	go func() {
		_, err := j.RunOnce(ctx)
		janitorErr <- err
	}()

	var sendWG sync.WaitGroup
	errCh := make(chan error, 40)
	seqs := make(chan uint64, 40)
	worker := func(c *imclient.Client, tag string) {
		defer sendWG.Done()
		for i := 0; i < 15; i++ {
			cmID := fmt.Sprintf("conc-%s-%d-%s", tag, i, cid)
			resp, err := c.SendText(ctx, cid, fmt.Sprintf("concurrent-%s-%d", tag, i), cmID)
			if err != nil {
				errCh <- fmt.Errorf("%s 第 %d 条发送失败: %w", tag, i, err)
				continue
			}
			seqs <- resp.Seq
		}
	}
	sendWG.Add(2)
	go worker(ac, "alice")
	go worker(bc, "bob")
	sendWG.Wait()
	close(errCh)
	close(seqs)
	if err := <-janitorErr; err != nil {
		t.Fatalf("清理任务执行失败: %v", err)
	}
	for err := range errCh {
		t.Error(err)
	}
	uniq := map[uint64]bool{}
	for s := range seqs {
		if uniq[s] {
			t.Fatalf("出现重复分配 seq=%d", s)
		}
		uniq[s] = true
	}
	if len(uniq) != 30 {
		t.Fatalf("并发发送成功 seq 数量应为 30，实际 %d", len(uniq))
	}

	var newKept int
	if err := env.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM messages WHERE cid = ? AND client_msg_id LIKE ?", cid, "conc-%").Scan(&newKept); err != nil {
		t.Fatal(err)
	}
	if newKept != 30 {
		t.Fatalf("清理期间新发的 30 条消息不应被误删，实际保留 %d", newKept)
	}

	// 清理完成后继续实时收发正常
	if _, err := ac.SendText(ctx, cid, "after-cleanup-alive", "after-cm-"+cid); err != nil {
		t.Fatalf("清理完成后发送失败: %v", err)
	}
	gm := &syncv1.GetMessagesResp{}
	if err := bc.Request(ctx, framev1.Cmd_CMD_GET_MESSAGES, &syncv1.GetMessagesReq{Cid: cid, AnchorSeq: 0, Direction: 1, Limit: 100}, gm); err != nil {
		t.Fatal(err)
	}
	foundAlive := false
	for _, m := range gm.Messages {
		if m.Seq > 50 && m.Status == 1 {
			foundAlive = true
		}
	}
	if !foundAlive || len(gm.Messages) < 31 {
		t.Fatalf("清理后消息列表应包含 30 条并发新消息及恢复后消息，实际返回 %d 条", len(gm.Messages))
	}
}

func TestM1RetentionOfflineBeyondRetentionSyncsCleanly(t *testing.T) {
	env := newM1EnvConfig(t, func(c *config.Config) {
		c.Logic.RateLimit.SendPerSecond = 2000
		c.Logic.RateLimit.SendBurst = 2000
	})
	alice, bob := env.uidBase+"oa", env.uidBase+"ob"
	cid := env.seedSingle(t, alice, bob)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	ac := env.dial(t, alice, "off-a", 1)
	// Bob 首次在线同步到本地 SQLite
	bobClient := env.dial(t, bob, "off-bob-device", 1)
	dataDir := t.TempDir()
	st, err := store.Open(ctx, dataDir, bob)
	if err != nil {
		t.Fatal(err)
	}
	s1, err := syncer.New(bobClient, st, mustStoreApplier(t, st, bob), syncer.Options{OpenCIDs: []string{cid}})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 10; i++ {
		if _, err := ac.SendText(ctx, cid, fmt.Sprintf("early-%02d", i), fmt.Sprintf("early-cm-%d-%s", i, cid)); err != nil {
			t.Fatal(err)
		}
	}
	if err := s1.SyncAll(ctx); err != nil {
		t.Fatalf("首次同步失败: %v", err)
	}
	// Bob 下线（关闭 WS 连接并关闭本地 DB 句柄，保留本地文件与游标）
	bobClient.Close()
	if err := st.Close(); err != nil {
		t.Fatal(err)
	}

	// Bob 离线期间 Alice 再发 20 条，除最后 8 条外全部设为 30 天前旧消息
	for i := 0; i < 20; i++ {
		if _, err := ac.SendText(ctx, cid, fmt.Sprintf("offline-era-%02d", i), fmt.Sprintf("off-cm-%d-%s", i, cid)); err != nil {
			t.Fatal(err)
		}
	}
	var maxSeq uint64
	if err := env.db.QueryRowContext(ctx, "SELECT max_seq FROM channels WHERE cid = ?", cid).Scan(&maxSeq); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.ExecContext(ctx, "UPDATE messages SET created_at = ? WHERE cid = ? AND seq <= ?", time.Now().Add(-30*24*time.Hour).UnixMilli(), cid, maxSeq-8); err != nil {
		t.Fatal(err)
	}
	// 同时让 Bob 的 user_events 部分过期以覆盖 300 truncated 分支
	if _, err := env.db.ExecContext(ctx, "UPDATE user_events SET created_at = ? WHERE uid = ?", time.Now().Add(-60*24*time.Hour).UnixMilli(), bob); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Retention.Single = config.RetentionRule{Days: 10, MaxMessages: 8}
	cfg.Retention.Group = config.RetentionRule{Days: 0, MaxMessages: 0}
	cfg.Retention.System = config.RetentionRule{Days: 0, MaxMessages: 0}
	cfg.Retention.UserEventsDays = 30
	cfg.Retention.BatchSize = 3
	cfg.Retention.BatchPause = 0
	j := newRealJanitorForTest(t, env, cfg)
	stats, err := j.RunOnce(ctx)
	if err != nil {
		t.Fatalf("离线期间清理失败: %v", err)
	}
	var chMinSeq uint64
	if err := env.db.QueryRowContext(ctx, "SELECT min_seq FROM channels WHERE cid = ?", cid).Scan(&chMinSeq); err != nil {
		t.Fatal(err)
	}
	if stats.RowsDeleted == 0 || chMinSeq <= 1 {
		t.Fatalf("清理未生效: stats=%+v chMinSeq=%d", stats, chMinSeq)
	}

	// Bob 超过保留期后重新上线：重开同一本地 SQLite，重新建 WS 连接并 SyncAll
	bobClient2 := env.dial(t, bob, "off-bob-device", 1)
	st2, err := store.Open(ctx, dataDir, bob)
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	s2, err := syncer.New(bobClient2, st2, mustStoreApplier(t, st2, bob), syncer.Options{OpenCIDs: []string{cid}})
	if err != nil {
		t.Fatal(err)
	}
	if err := s2.SyncAll(ctx); err != nil {
		t.Fatalf("超过保留期离线后上线同步不应因截断报错: %v", err)
	}

	conv, err := st2.GetConversation(ctx, cid)
	if err != nil {
		t.Fatal(err)
	}
	if conv.StartSeq < chMinSeq && conv.SyncedSeq < chMinSeq {
		t.Fatalf("本地游标未推进到保留边界: start_seq=%d synced=%d min_seq=%d", conv.StartSeq, conv.SyncedSeq, chMinSeq)
	}
	gaps, err := st2.ListHistoryGaps(ctx, cid)
	if err != nil || len(gaps) != 0 {
		t.Fatalf("已过期被清理区间不应被记录为历史空洞: gaps=%v err=%v", gaps, err)
	}
	// 本地应已包含保留下来的最新 8 条消息之一（含最后一条消息）
	var maxSurvivingSeq uint64
	if err := env.db.QueryRowContext(ctx, "SELECT MAX(seq) FROM messages WHERE cid = ?", cid).Scan(&maxSurvivingSeq); err != nil {
		t.Fatal(err)
	}
	foundLatest := false
	msgs, _ := st2.PageMessages(ctx, cid, 0, "BEFORE", 50)
	for _, m := range msgs {
		if m.Seq == maxSurvivingSeq {
			foundLatest = true
		}
	}
	if !foundLatest || len(msgs) == 0 {
		t.Fatalf("本地未同步到保留的最新消息 maxSurvivingSeq=%d: len=%d", maxSurvivingSeq, len(msgs))
	}

	// 服务端 304 加载到保留边界时返回 expired=true 提示「更早的消息已过期」
	gm := &syncv1.GetMessagesResp{}
	if err := bobClient2.Request(ctx, framev1.Cmd_CMD_GET_MESSAGES, &syncv1.GetMessagesReq{Cid: cid, AnchorSeq: 0, Direction: syncv1.PageDirection_PAGE_BEFORE, Limit: 50}, gm); err != nil {
		t.Fatal(err)
	}
	if !gm.Expired || gm.StartSeq != chMinSeq {
		t.Fatalf("304 到保留边界应返回 expired=true 且 start_seq=min_seq: expired=%v start=%d min=%d", gm.Expired, gm.StartSeq, chMinSeq)
	}
}

func mustStoreApplier(t *testing.T, st *store.Store, uid string) *coreevent.StoreApplier {
	t.Helper()
	ap, err := coreevent.NewStoreApplier(st, uid)
	if err != nil {
		t.Fatal(err)
	}
	return ap
}
