//go:build integration

package main

import (
	"context"
	"fmt"
	"testing"
	"time"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/config"
)

func TestM1LargeGroupKafkaFanoutWorker(t *testing.T) {
	env := newM1EnvConfig(t, func(c *config.Config) {
		c.ChannelTypes.Group.FullPushThreshold = 2
	})
	owner, admin := env.uidBase+"o", env.uidBase+"d"
	alice, bob := env.uidBase+"a", env.uidBase+"b"
	cid := fmt.Sprintf("g:%d", time.Now().UnixNano())
	m1SeedGroup(t, env, cid, owner, admin, alice, bob)
	aliceClient := env.dial(t, alice, "alice-phone", commonv1.Platform_PLATFORM_IOS)
	bobClient := env.dial(t, bob, "bob-phone", commonv1.Platform_PLATFORM_IOS)
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	ack, err := aliceClient.SendText(ctx, cid, "through kafka worker", "large-worker-1")
	if err != nil {
		t.Fatalf("大群发消息: %v", err)
	}
	event := m1WaitEvent(t, bobClient, func(ev *eventv1.Event) bool {
		return ev.GetType() == eventv1.EventType_EVENT_CHANNEL_NOTIFY && ev.GetChannelNotify().GetMaxSeq() >= ack.GetSeq()
	})
	if event.GetChannelNotify().GetCid() != cid || event.GetChannelSeq() != 0 {
		t.Fatalf("worker 合并通知 = %+v", event)
	}
	resp, err := bobClient.SyncChannelEvents(ctx, cid, 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.GetEvents()) != 1 || resp.GetEvents()[0].GetMessageNew().GetMsgId() != ack.GetMsgId() {
		t.Fatalf("notify 后 301 消息 = %+v", resp.GetEvents())
	}
	conv := env.conversation(t, bobClient, cid)
	if conv.GetUnreadCount() != 0 || conv.GetMsgCount() != 1 {
		t.Fatalf("大群读扩散摘要 = %+v", conv)
	}
}
