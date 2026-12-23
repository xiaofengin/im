package message_test

import (
	"testing"
	"time"

	"github.com/xiaofeng/im/server/internal/config"
)

func TestGroupWriteFanoutThreshold(t *testing.T) {
	env := newTestEnv(t, func(c *config.Config) { c.ChannelTypes.Group.FullPushThreshold = 2 })
	cid := "g:1"
	seedDeleteGroup(env, cid)
	pub := &fakePublisher{calls: make(chan pubCall, 2)}
	producer := &fakeChannelProducer{}
	svc := env.withSinks(t, pub, producer)
	env.fdb.setFail(func(d *msgFakeDB) { d.channels[cid].memberCount = 3 })
	if _, err := sendText(t, svc, "alice", cid, "large", "large-group"); err != nil {
		t.Fatal(err)
	}
	waitKafka(t, 2*time.Second, func() bool { return producer.count() == 1 })
	if got := pub.count.Load(); got != 0 {
		t.Fatalf("大群不应同步扩散，calls=%d", got)
	}

	env.fdb.setFail(func(d *msgFakeDB) { d.channels[cid].memberCount = 2 })
	if _, err := sendText(t, svc, "alice", cid, "small", "small-group"); err != nil {
		t.Fatal(err)
	}
	select {
	case <-pub.calls:
	case <-time.After(2 * time.Second):
		t.Fatal("小群应直接扩散")
	}
	waitKafka(t, 2*time.Second, func() bool { return producer.count() == 2 })
}
