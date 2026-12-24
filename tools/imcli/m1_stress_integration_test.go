//go:build integration

package main

import (
	"context"
	"fmt"
	"math"
	"os"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/config"
)

func stressPercentile(values []float64, p float64) float64 {
	cp := append([]float64(nil), values...)
	sort.Float64s(cp)
	idx := int(math.Ceil(p*float64(len(cp)))) - 1
	if idx < 0 {
		idx = 0
	}
	if idx >= len(cp) {
		idx = len(cp) - 1
	}
	return cp[idx]
}

func stressLimit(name string, fallback float64) float64 {
	raw := os.Getenv(name)
	if raw == "" {
		return fallback
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || value <= 0 {
		return fallback
	}
	return value
}

func TestStressGroup2000Fanout(t *testing.T) {
	if os.Getenv("IM_STRESS_2000") != "1" {
		t.Skip("设置 IM_STRESS_2000=1 运行 2000 人群压测")
	}
	const members = 2000
	const count = 20
	env := newM1EnvConfig(t, func(c *config.Config) {
		c.ChannelTypes.Group.MaxMembers = members
		c.ChannelTypes.Group.FullPushThreshold = 500
		c.Logic.RateLimit.SendPerSecond = 10000
		c.Logic.RateLimit.SendBurst = 100
	})
	owner := env.uidBase + "owner"
	cid := fmt.Sprintf("g:%d", time.Now().UnixNano())
	now := time.Now().UnixMilli()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	uids := make([]string, members)
	uids[0] = owner
	for i := 1; i < 5; i++ {
		uids[i] = fmt.Sprintf("%s-r%d", env.uidBase[:min(28, len(env.uidBase))], i)
	}
	for i := 5; i < members; i++ {
		uids[i] = fmt.Sprintf("u%04d", i)
	}
	if _, err := env.db.ExecContext(ctx, `INSERT INTO channels
		(cid, type, owner_uid, member_count, max_members, status, min_seq, created_at, updated_at)
		VALUES (?, 2, ?, ?, ?, 1, 1, ?, ?)`, cid, owner, members, members, now, now); err != nil {
		t.Fatal(err)
	}
	for start := 0; start < members; start += 100 {
		end := min(start+100, members)
		var memberSQL, convSQL strings.Builder
		memberSQL.WriteString("INSERT INTO channel_members (cid, uid, role, joined_seq, joined_at) VALUES ")
		convSQL.WriteString("INSERT INTO user_conversations (uid, cid, conv_type, joined_seq, read_seq, created_at, updated_at) VALUES ")
		memberArgs := make([]any, 0, (end-start)*4)
		convArgs := make([]any, 0, (end-start)*4)
		for i := start; i < end; i++ {
			if i > start {
				memberSQL.WriteByte(',')
				convSQL.WriteByte(',')
			}
			memberSQL.WriteString("(?,?,?,1,?)")
			convSQL.WriteString("(?,?,2,1,1,?,?)")
			role := 1
			if i == 0 {
				role = 3
			}
			memberArgs = append(memberArgs, cid, uids[i], role, now)
			convArgs = append(convArgs, uids[i], cid, now, now)
		}
		if _, err := env.db.ExecContext(ctx, memberSQL.String(), memberArgs...); err != nil {
			t.Fatalf("插入群成员批次 %d: %v", start, err)
		}
		if _, err := env.db.ExecContext(ctx, convSQL.String(), convArgs...); err != nil {
			t.Fatalf("插入会话关系批次 %d: %v", start, err)
		}
	}

	alice := env.dial(t, owner, "stress-sender", commonv1.Platform_PLATFORM_IOS)
	bob := env.dial(t, uids[1], "stress-reader", commonv1.Platform_PLATFORM_IOS)
	warmAck, err := alice.SendText(ctx, cid, "warmup", "stress-warmup")
	if err != nil {
		t.Fatalf("预热消息: %v", err)
	}
	m1WaitEvent(t, bob, func(ev *eventv1.Event) bool {
		return ev.GetType() == eventv1.EventType_EVENT_CHANNEL_NOTIFY && ev.GetChannelNotify().GetMaxSeq() >= warmAck.GetSeq()
	})
	if _, err := bob.SyncChannelEvents(ctx, cid, 0, 50); err != nil {
		t.Fatalf("预热同步: %v", err)
	}

	var mu sync.Mutex
	startTimes := make(map[uint64]time.Time, count)
	completedAt := make(map[uint64]time.Time, count)
	synced := make(map[uint64]*eventv1.Event, count)
	done := make(chan struct{})
	var doneOnce sync.Once
	errCh := make(chan error, 1)
	go func() {
		after := warmAck.GetSeq()
		for {
			select {
			case ev, ok := <-bob.Events():
				if !ok {
					errCh <- fmt.Errorf("reader 连接关闭: %v", bob.Err())
					return
				}
				if ev.GetType() != eventv1.EventType_EVENT_CHANNEL_NOTIFY {
					continue
				}
				resp, err := bob.SyncChannelEvents(ctx, cid, after, 100)
				if err != nil {
					errCh <- fmt.Errorf("notify 后同步: %w", err)
					return
				}
				nowAt := time.Now()
				mu.Lock()
				for _, channelEvent := range resp.GetEvents() {
					seq := channelEvent.GetChannelSeq()
					if seq > after {
						after = seq
					}
					if channelEvent.GetType() != eventv1.EventType_EVENT_MESSAGE_NEW {
						continue
					}
					if _, exists := synced[seq]; !exists {
						synced[seq] = channelEvent
						completedAt[seq] = nowAt
					}
				}
				finished := len(synced) >= count
				mu.Unlock()
				if finished {
					doneOnce.Do(func() { close(done) })
					return
				}
			case <-ctx.Done():
				errCh <- ctx.Err()
				return
			}
		}
	}()

	acks := make([]uint64, 0, count)
	ackLatency := make([]float64, 0, count)
	for i := 0; i < count; i++ {
		text := fmt.Sprintf("stress-%02d", i+1)
		start := time.Now()
		ack, err := alice.SendText(ctx, cid, text, fmt.Sprintf("stress-2000-%02d", i+1))
		elapsed := float64(time.Since(start).Nanoseconds()) / 1e6
		if err != nil {
			t.Fatalf("发送第 %d 条: %v", i+1, err)
		}
		acks = append(acks, ack.GetSeq())
		ackLatency = append(ackLatency, elapsed)
		mu.Lock()
		startTimes[ack.GetSeq()] = start
		mu.Unlock()
	}

	select {
	case <-done:
	case err := <-errCh:
		t.Fatal(err)
	case <-ctx.Done():
		t.Fatal("等待大群扩散超时")
	}

	e2e := make([]float64, 0, count)
	mu.Lock()
	for _, seq := range acks {
		completed, ok := completedAt[seq]
		start, started := startTimes[seq]
		if !ok || !started {
			mu.Unlock()
			t.Fatalf("消息 seq=%d 未完整到达", seq)
		}
		e2e = append(e2e, float64(completed.Sub(start).Nanoseconds())/1e6)
	}
	mu.Unlock()
	var dbCount int
	if err := env.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM messages WHERE cid = ? AND client_msg_id LIKE 'stress-2000-%'", cid).Scan(&dbCount); err != nil {
		t.Fatal(err)
	}
	if dbCount != count {
		t.Fatalf("落库消息数 = %d, want %d", dbCount, count)
	}

	ackP50, ackP99 := stressPercentile(ackLatency, 0.5), stressPercentile(ackLatency, 0.99)
	e2eP50, e2eP99 := stressPercentile(e2e, 0.5), stressPercentile(e2e, 0.99)
	fmt.Printf("GROUP2000 members=%d messages=%d ACK p50=%.2fms p99=%.2fms fanout+sync p50=%.2fms p99=%.2fms\n",
		members, count, ackP50, ackP99, e2eP50, e2eP99)
	if ackP99 > stressLimit("IM_STRESS_ACK_P99_MS", 1500) {
		t.Fatalf("发送 ACK P99 %.2fms 超阈值", ackP99)
	}
	if e2eP99 > stressLimit("IM_STRESS_E2E_P99_MS", 2000) {
		t.Fatalf("大群扩散+同步 P99 %.2fms 超阈值", e2eP99)
	}
}
