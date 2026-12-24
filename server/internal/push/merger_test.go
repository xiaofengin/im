package push

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"
)

type collectedPushes struct {
	mu   sync.Mutex
	list []DevicePushTarget
}

func (c *collectedPushes) add(_ context.Context, t DevicePushTarget) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.list = append(c.list, t)
}

func (c *collectedPushes) snapshot() []DevicePushTarget {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]DevicePushTarget(nil), c.list...)
}

func TestMergerZeroWindowPassThrough(t *testing.T) {
	c := &collectedPushes{}
	m, err := NewMerger(0, c.add, nil)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		m.Submit(context.Background(), DevicePushTarget{Body: fmt.Sprintf("b%d", i)})
	}
	if got := c.snapshot(); len(got) != 2 || got[0].Body != "b0" {
		t.Fatalf("window=0 应直通不合并: %+v", got)
	}
}

func TestMergerMergesPerDeviceAndConversation(t *testing.T) {
	c := &collectedPushes{}
	m, err := NewMerger(80*time.Millisecond, c.add, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	// 设备 d1 会话 c1 连发 3 条（badge 依次为 5/6/7）
	for i := 0; i < 3; i++ {
		m.Submit(ctx, DevicePushTarget{Device: DeviceToken{Token: "tok-d1"}, CID: "c1", Seq: uint64(i + 1), Body: "msg", Badge: int64(5 + i)})
	}
	// 设备 d1 会话 c2 发 2 条
	for i := 0; i < 2; i++ {
		m.Submit(ctx, DevicePushTarget{Device: DeviceToken{Token: "tok-d1"}, CID: "c2", Seq: uint64(i + 10), Body: "other"})
	}
	// 另一台设备 tok-d2 同一会话 c1 发 1 条（不应跨设备合并）
	m.Submit(ctx, DevicePushTarget{Device: DeviceToken{Token: "tok-d2"}, CID: "c1", Body: "single-other-device"})

	time.Sleep(180 * time.Millisecond)
	got := c.snapshot()
	if len(got) != 3 {
		t.Fatalf("合并后应有 3 次投递（两会话 + 另一设备），实际 %d: %+v", len(got), got)
	}
	var c1First, c2First, otherDev *DevicePushTarget
	for i := range got {
		switch {
		case got[i].Device.Token == "tok-d1" && got[i].CID == "c1":
			c1First = &got[i]
		case got[i].Device.Token == "tok-d1" && got[i].CID == "c2":
			c2First = &got[i]
		case got[i].Device.Token == "tok-d2":
			otherDev = &got[i]
		}
	}
	if c1First == nil || c1First.Body != "3 条新消息" || c1First.Badge != 7 || c1First.Seq != 3 {
		t.Fatalf("c1 合并结果不符: %+v", c1First)
	}
	if c2First == nil || c2First.Body != "2 条新消息" {
		t.Fatalf("c2 合并结果不符: %+v", c2First)
	}
	if otherDev == nil || otherDev.Body != "single-other-device" {
		t.Fatalf("跨设备被错误合并或正文异常: %+v", otherDev)
	}
}

func TestMergerFixedWindowNotStarvedByContinuousMessages(t *testing.T) {
	c := &collectedPushes{}
	m, err := NewMerger(60*time.Millisecond, c.add, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer m.Close(context.Background())
	for i := 0; i < 10; i++ {
		m.Submit(context.Background(), DevicePushTarget{Device: DeviceToken{Token: "t"}, CID: "c", Body: "x"})
		time.Sleep(20 * time.Millisecond)
	}
	if got := c.snapshot(); len(got) < 2 {
		t.Fatalf("固定窗口在连续发送下也应按期多次触发，实际触发 %d 次", len(got))
	}
}

func TestMergerCloseFlushesPendingImmediately(t *testing.T) {
	c := &collectedPushes{}
	m, err := NewMerger(10*time.Second, c.add, nil)
	if err != nil {
		t.Fatal(err)
	}
	m.Submit(context.Background(), DevicePushTarget{Device: DeviceToken{Token: "t"}, CID: "c"})
	m.Submit(context.Background(), DevicePushTarget{Device: DeviceToken{Token: "t"}, CID: "c"})
	if err := m.Close(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := c.snapshot()
	if len(got) != 1 || got[0].Body != "2 条新消息" {
		t.Fatalf("Close 应立即冲刷合并后的待推送: %+v", got)
	}
	// Close 后 Submit 被忽略
	m.Submit(context.Background(), DevicePushTarget{Device: DeviceToken{Token: "t"}, CID: "c"})
	if len(c.snapshot()) != 1 {
		t.Fatal("Close 后不应再接收新提交")
	}
}
