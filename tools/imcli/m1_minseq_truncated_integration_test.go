//go:build integration

package main

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"

	"github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/retention"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
)

func TestM1MinSeqAdvanceAndSyncTruncatedOverWS(t *testing.T) {
	env := newM1Env(t)
	alice, bob := env.uidBase+"ta", env.uidBase+"tb"
	cid := env.seedSingle(t, alice, bob)
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
	defer cancel()

	ac := env.dial(t, alice, "mseq-a", 1)
	bc := env.dial(t, bob, "mseq-b", 1)
	for i := 0; i < 12; i++ {
		if _, err := ac.SendText(ctx, cid, fmt.Sprintf("msg-%02d", i+1), fmt.Sprintf("msq-%d-%s", i, cid)); err != nil {
			t.Fatal(err)
		}
	}
	// 触发 Bob 产生 user_events（设置会话置顶）便于测试 user_seqs.min_seq
	if err := bc.Request(ctx, framev1.Cmd_CMD_SET_CONV_SETTINGS, &channelv1.SetConvSettingsReq{Cid: cid, Pinned: true}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := env.db.ExecContext(ctx, "UPDATE user_events SET created_at = ? WHERE uid = ?", time.Now().Add(-60*24*time.Hour).UnixMilli(), bob); err != nil {
		t.Fatal(err)
	}

	cfg := config.Default()
	cfg.Retention.Single = config.RetentionRule{Days: 0, MaxMessages: 5}
	cfg.Retention.UserEventsDays = 30
	cfg.Retention.BatchSize = 4
	cfg.Retention.BatchPause = 0

	j, err := retention.NewJanitor(retention.Options{
		Provider: staticProviderShim{cfg}, Store: sqlcgen.New(env.db),
		Locker: localMutexLocker{}, Registry: prometheus.NewRegistry(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := j.RunOnce(ctx); err != nil {
		t.Fatalf("janitor RunOnce: %v", err)
	}

	var chMinSeq, userMinSeq uint64
	if err := env.db.QueryRowContext(ctx, "SELECT min_seq FROM channels WHERE cid = ?", cid).Scan(&chMinSeq); err != nil {
		t.Fatal(err)
	}
	if err := env.db.QueryRowContext(ctx, "SELECT min_seq FROM user_seqs WHERE uid = ?", bob).Scan(&userMinSeq); err != nil {
		t.Fatal(err)
	}
	if chMinSeq <= 1 || userMinSeq <= 1 {
		t.Fatalf("min_seq 未按预期推进: chMinSeq=%d userMinSeq=%d", chMinSeq, userMinSeq)
	}

	// 301：旧游标（0）应收到 truncated=true 与最新 start_seq=min_seq，返回事件从 start_seq 起连续
	chResp := &syncv1.SyncChannelEventsResp{}
	if err := bc.Request(ctx, framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS, &syncv1.SyncChannelEventsReq{Cid: cid, AfterSeq: 0, Limit: 100}, chResp); err != nil {
		t.Fatal(err)
	}
	if !chResp.Truncated || chResp.StartSeq != chMinSeq || len(chResp.Events) == 0 {
		t.Fatalf("301 截断响应异常: %+v chMinSeq=%d", chResp, chMinSeq)
	}
	wantSeq := chMinSeq
	for _, ev := range chResp.Events {
		if ev.ChannelSeq != wantSeq {
			t.Fatalf("截断后返回事件 seq 不连续: got=%d want=%d", ev.ChannelSeq, wantSeq)
		}
		wantSeq++
	}

	// 续拉游标定位到 start_seq-1 后再次拉取：truncated=false 且从 start_seq 开始
	chResp2 := &syncv1.SyncChannelEventsResp{}
	if err := bc.Request(ctx, framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS, &syncv1.SyncChannelEventsReq{Cid: cid, AfterSeq: chMinSeq - 1, Limit: 100}, chResp2); err != nil {
		t.Fatal(err)
	}
	if chResp2.Truncated || len(chResp2.Events) != len(chResp.Events) {
		t.Fatalf("以 start_seq-1 为游标不应再判截断: %+v", chResp2)
	}

	// 304：GetMessages 返回 start_seq=min_seq 且不含越界旧消息
	gmResp := &syncv1.GetMessagesResp{}
	if err := bc.Request(ctx, framev1.Cmd_CMD_GET_MESSAGES, &syncv1.GetMessagesReq{Cid: cid, AnchorSeq: 0, Direction: 1, Limit: 50}, gmResp); err != nil {
		t.Fatal(err)
	}
	if gmResp.StartSeq != chMinSeq || len(gmResp.Messages) != 5 {
		t.Fatalf("GetMessages 响应异常: start_seq=%d len=%d, 期望 start_seq=%d len=5", gmResp.StartSeq, len(gmResp.Messages), chMinSeq)
	}
	for _, m := range gmResp.Messages {
		if m.Seq < chMinSeq {
			t.Fatalf("GetMessages 返回低于 min_seq 的旧消息 seq=%d", m.Seq)
		}
	}

	// 300：user_seqs.min_seq 推进后返回 truncated=true 与 min_seq
	uResp := &syncv1.SyncUserEventsResp{}
	if err := bc.Request(ctx, framev1.Cmd_CMD_SYNC_USER_EVENTS, &syncv1.SyncUserEventsReq{SinceSeq: 0, Limit: 100}, uResp); err != nil {
		t.Fatal(err)
	}
	if !uResp.Truncated || uResp.MinSeq != userMinSeq {
		t.Fatalf("300 截断响应异常: %+v userMinSeq=%d", uResp, userMinSeq)
	}
}

type localMutexLocker struct{}

func (localMutexLocker) TryLock(ctx context.Context) (func() error, bool, error) {
	return func() error { return nil }, true, nil
}
