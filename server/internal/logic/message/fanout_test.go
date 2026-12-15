package message_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/internal/config"
	msgpkg "github.com/xiaofeng/im/server/internal/logic/message"
)

func discardMessageLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type pubCall struct {
	recipients []string
	event      *eventv1.Event
}

type fakePublisher struct {
	started   chan struct{}
	startOnce sync.Once
	block     <-chan struct{}
	calls     chan pubCall
	count     atomic.Int32
	err       error
}

func (p *fakePublisher) PublishEvent(ctx context.Context, recipients []string, event *eventv1.Event) error {
	if p.started != nil {
		p.startOnce.Do(func() { close(p.started) })
	}
	if p.block != nil {
		select {
		case <-p.block:
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	p.count.Add(1)
	if p.calls != nil {
		select {
		case p.calls <- pubCall{recipients: append([]string(nil), recipients...), event: event}:
		default:
		}
	}
	return p.err
}

func (e *testEnv) withPublisher(t *testing.T, pub msgpkg.EventPublisher) *msgpkg.Service {
	t.Helper()
	svc, err := msgpkg.New(msgpkg.Options{
		Store:     e.store,
		IDs:       e.ids,
		Config:    e.cfg,
		Types:     e.types,
		Publisher: pub,
		Logger:    discardMessageLogger(),
		Clock:     func() time.Time { return testNow },
	})
	if err != nil {
		t.Fatalf("message.New: %v", err)
	}
	return svc
}

type sendResult struct {
	resp *messagev1.SendMsgResp
	err  error
}

func TestSendFanoutSingleAsyncAndEvent(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")

	block := make(chan struct{})
	pub := &fakePublisher{
		started: make(chan struct{}),
		block:   block,
		calls:   make(chan pubCall, 4),
	}
	svc := env.withPublisher(t, pub)
	content := textContent(t, "hello fanout")
	req := &messagev1.SendMsgReq{
		Cid: cid, Type: messagev1.MsgType_MSG_TEXT, Content: content, ClientMsgId: "c1",
	}

	resCh := make(chan sendResult, 1)
	go func() {
		resp, err := svc.Send(context.Background(), "alice", req)
		resCh <- sendResult{resp: resp, err: err}
	}()

	// fanout 被阻塞时 Send 仍应立即返回 ACK（异步、不阻塞响应）。
	var sr sendResult
	select {
	case sr = <-resCh:
	case <-time.After(2 * time.Second):
		close(block)
		t.Fatal("Send 被在线投递阻塞")
	}
	if sr.err != nil {
		t.Fatalf("Send: %v", sr.err)
	}
	if sr.resp.Seq != 2 {
		t.Fatalf("ACK seq = %d, want 2", sr.resp.Seq)
	}

	// 确认异步投递协程确实启动了。
	select {
	case <-pub.started:
	case <-time.After(2 * time.Second):
		t.Fatal("未触发异步 fanout")
	}
	if got := pub.count.Load(); got != 0 {
		t.Errorf("fanout 尚被阻塞时 count = %d, want 0", got)
	}
	close(block)

	var call pubCall
	select {
	case call = <-pub.calls:
	case <-time.After(2 * time.Second):
		t.Fatal("等待 fanout 调用超时")
	}
	if len(call.recipients) != 2 || call.recipients[0] != "alice" || call.recipients[1] != "bob" {
		t.Errorf("单聊接收者 = %v, want [alice bob]（含发送者其他设备）", call.recipients)
	}
	ev := call.event
	if ev == nil {
		t.Fatal("fanout 事件为 nil")
	}
	if ev.Type != eventv1.EventType_EVENT_MESSAGE_NEW || ev.Cid != cid || ev.ChannelSeq != 2 ||
		ev.MsgIndex != 1 || ev.OperatorUid != "alice" || ev.CreatedAt != testNow.UnixMilli() {
		t.Errorf("fanout 事件字段 = %+v", ev)
	}
	pm := ev.GetMessageNew()
	if pm == nil || pm.Cid != cid || pm.Seq != 2 || pm.MsgId != sr.resp.MsgId ||
		pm.ClientMsgId != "c1" || pm.SenderUid != "alice" ||
		string(pm.Content) != string(content) || pm.MsgIndex != 1 {
		t.Errorf("fanout Message = %+v", pm)
	}

	// 实时推送的事件必须与落库到 channel_events 的完整事件完全一致。
	rows := env.fdb.eventsOf(cid)
	if len(rows) != 1 {
		t.Fatalf("channel_events 数量 = %d", len(rows))
	}
	var stored eventv1.Event
	if err := proto.Unmarshal(rows[0].payload, &stored); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(&stored, ev) {
		t.Errorf("fanout 事件与落库事件不一致:\n fanout: %+v\n stored: %+v", ev, &stored)
	}

	// 幂等重试不重复触发 fanout。
	pub.block = nil
	if _, err := sendText(t, svc, "alice", cid, "c1", "again"); err != nil {
		t.Fatalf("幂等重试: %v", err)
	}
	if got := pub.count.Load(); got != 1 {
		t.Errorf("幂等重试后 fanout 次数 = %d, want 1", got)
	}
}

func TestSendFanoutGroupRecipients(t *testing.T) {
	env := newTestEnv(t, nil)
	gcid := "g:100"
	env.fdb.seedChannel(gcid, 2, 1, 1, 0)
	env.fdb.addMember(gcid, "alice")
	env.fdb.addMember(gcid, "carol")
	env.fdb.addMember(gcid, "bob")
	env.fdb.seedConv("alice", gcid, "", 2, 1, 0)

	pub := &fakePublisher{calls: make(chan pubCall, 4)}
	svc := env.withPublisher(t, pub)
	resp, err := sendText(t, svc, "alice", gcid, "g1", "hello group")
	if err != nil || resp.Seq != 2 {
		t.Fatalf("群发送 = %+v, %v", resp, err)
	}
	select {
	case call := <-pub.calls:
		want := []string{"alice", "bob", "carol"}
		if len(call.recipients) != len(want) {
			t.Fatalf("群接收者 = %v, want %v", call.recipients, want)
		}
		for i := range want {
			if call.recipients[i] != want[i] {
				t.Errorf("recipients[%d] = %q, want %q（按 uid 排序）", i, call.recipients[i], want[i])
			}
		}
		if call.event.GetCid() != gcid || call.event.GetChannelSeq() != 2 {
			t.Errorf("群事件 = %+v", call.event)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("群消息未触发 fanout")
	}
}

func TestSendFanoutSystemRecipient(t *testing.T) {
	env := newTestEnv(t, func(c *config.Config) {
		c.ChannelTypes.System.AllowUserSend = true
	})
	sys := "n:alice"
	env.fdb.seedChannel(sys, 4, 1, 1, 0)
	env.fdb.seedConv("alice", sys, "", 4, 1, 0)

	pub := &fakePublisher{calls: make(chan pubCall, 4)}
	svc := env.withPublisher(t, pub)
	resp, err := sendText(t, svc, "alice", sys, "n1", "notice")
	if err != nil || resp.Seq != 2 {
		t.Fatalf("system 发送 = %+v, %v", resp, err)
	}
	select {
	case call := <-pub.calls:
		if len(call.recipients) != 1 || call.recipients[0] != "alice" {
			t.Errorf("system 接收者 = %v, want [alice]", call.recipients)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("system 消息未触发 fanout")
	}
}

// memberErrStore 覆盖 ListChannelMemberUIDs 注入错误，并通知测试已调用。
type memberErrStore struct {
	*msgpkg.MySQLStore
	called chan struct{}
	once   sync.Once
	err    error
}

func (s *memberErrStore) ListChannelMemberUIDs(context.Context, string) ([]string, error) {
	s.once.Do(func() { close(s.called) })
	return nil, s.err
}

func TestSendFanoutRecipientLookupErrorStillAcks(t *testing.T) {
	env := newTestEnv(t, nil)
	gcid := "g:100"
	env.fdb.seedChannel(gcid, 2, 1, 1, 0)
	env.fdb.addMember(gcid, "alice")
	env.fdb.addMember(gcid, "bob")
	env.fdb.seedConv("alice", gcid, "", 2, 1, 0)

	store := &memberErrStore{
		MySQLStore: env.store,
		called:     make(chan struct{}),
		err:        errors.New("db down"),
	}
	pub := &fakePublisher{calls: make(chan pubCall, 4)}
	svc, err := msgpkg.New(msgpkg.Options{
		Store: store, IDs: env.ids, Config: env.cfg, Types: env.types,
		Publisher: pub, Logger: discardMessageLogger(),
		Clock: func() time.Time { return testNow },
	})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := sendText(t, svc, "alice", gcid, "g1", "hi")
	if err != nil || resp.Seq != 2 {
		t.Fatalf("消息仍应发送成功: resp=%+v err=%v", resp, err)
	}
	select {
	case <-store.called:
	case <-time.After(2 * time.Second):
		t.Fatal("未调用 ListChannelMemberUIDs")
	}
	if got := pub.count.Load(); got != 0 {
		t.Errorf("接收者解析失败不应调用 PublishEvent, count=%d", got)
	}
}

func TestSendIgnoresFanoutError(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	pub := &fakePublisher{calls: make(chan pubCall, 4), err: errors.New("push failed")}
	svc := env.withPublisher(t, pub)

	resp, err := sendText(t, svc, "alice", cid, "c1", "hi")
	if err != nil || resp.Seq != 2 {
		t.Fatalf("fanout 失败不应影响 ACK: resp=%+v err=%v", resp, err)
	}
	select {
	case <-pub.calls:
	case <-time.After(2 * time.Second):
		t.Fatal("未调用 PublishEvent")
	}
}
