package message_test

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/internal/logic/channeltype"
	msgpkg "github.com/xiaofeng/im/server/internal/logic/message"
	"github.com/xiaofeng/im/server/internal/logic/seqgen"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

var testNow = time.UnixMilli(1_700_000_000_500)

type cfgHolder struct{ ptr atomic.Pointer[config.Config] }

func (h *cfgHolder) Get() *config.Config { return h.ptr.Load() }
func (h *cfgHolder) set(c *config.Config) {
	h.ptr.Store(c)
}

type testIDs struct {
	mu    sync.Mutex
	calls int
	next  int64
	err   error
}

func (g *testIDs) Next() (int64, error) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.calls++
	if g.err != nil {
		return 0, g.err
	}
	g.next++
	return 1_000_000 + g.next, nil
}

func (g *testIDs) callCount() int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.calls
}

type testEnv struct {
	db    *sql.DB
	fdb   *msgFakeDB
	store *msgpkg.MySQLStore
	ids   *testIDs
	cfg   *cfgHolder
	types *channeltype.Registry
	svc   *msgpkg.Service
}

func newTestEnv(t *testing.T, mutate func(*config.Config)) *testEnv {
	t.Helper()
	cfg := config.Default()
	if mutate != nil {
		mutate(cfg)
	}
	holder := &cfgHolder{}
	holder.set(cfg)
	types, err := channeltype.New(holder, nil)
	if err != nil {
		t.Fatalf("channeltype.New: %v", err)
	}
	db, fdb := openMsgFake(t)
	alloc := seqgen.New(seqgen.WithClock(func() time.Time { return testNow }))
	store, err := msgpkg.NewMySQLStore(db, alloc)
	if err != nil {
		t.Fatalf("NewMySQLStore: %v", err)
	}
	ids := &testIDs{}
	svc, err := msgpkg.New(msgpkg.Options{
		Store:  store,
		IDs:    ids,
		Config: holder,
		Types:  types,
		Clock:  func() time.Time { return testNow },
	})
	if err != nil {
		t.Fatalf("message.New: %v", err)
	}
	return &testEnv{db: db, fdb: fdb, store: store, ids: ids, cfg: holder, types: types, svc: svc}
}

func (e *testEnv) withStore(t *testing.T, store msgpkg.Store, ids msgpkg.IDGenerator, types msgpkg.TypeProvider) *msgpkg.Service {
	t.Helper()
	if ids == nil {
		ids = e.ids
	}
	if types == nil {
		types = e.types
	}
	svc, err := msgpkg.New(msgpkg.Options{
		Store:  store,
		IDs:    ids,
		Config: e.cfg,
		Types:  types,
		Clock:  func() time.Time { return testNow },
	})
	if err != nil {
		t.Fatalf("message.New: %v", err)
	}
	return svc
}

func seedSingle(fdb *msgFakeDB, cid, a, b string) {
	fdb.seedChannel(cid, 1, 1, 1, 0) // max_seq=1 模拟 channel.created 事件已占用 seq 1
	fdb.seedConv(a, cid, b, 1, 1, 0)
	fdb.seedConv(b, cid, a, 1, 1, 0)
}

func marshalContent(t *testing.T, m proto.Message) []byte {
	t.Helper()
	b, err := proto.Marshal(m)
	if err != nil {
		t.Fatalf("proto.Marshal: %v", err)
	}
	return b
}

func textContent(t *testing.T, text string) []byte {
	t.Helper()
	return marshalContent(t, &messagev1.TextContent{Text: text})
}

func sendText(t *testing.T, svc *msgpkg.Service, sender, cid, clientID, text string) (*messagev1.SendMsgResp, error) {
	t.Helper()
	return svc.Send(context.Background(), sender, &messagev1.SendMsgReq{
		Cid:         cid,
		Type:        messagev1.MsgType_MSG_TEXT,
		Content:     textContent(t, text),
		ClientMsgId: clientID,
	})
}

func wantCode(t *testing.T, err error, code commonv1.Code) {
	t.Helper()
	if !errs.IsCode(err, code) {
		t.Fatalf("err = %v (%v), want code %v", err, errs.From(err), code)
	}
}

func TestSendTextPersistsMessageEventAndRead(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")

	content := textContent(t, "hello 世界")
	resp, err := env.svc.Send(context.Background(), "alice", &messagev1.SendMsgReq{
		Cid: cid, Type: messagev1.MsgType_MSG_TEXT, Content: content, ClientMsgId: "c1",
	})
	if err != nil {
		t.Fatalf("Send: %v", err)
	}
	now := testNow.UnixMilli()
	if resp.Cid != cid || resp.Seq != 2 || resp.MsgId != 1_000_001 || resp.CreatedAt != now || resp.ClientMsgId != "c1" {
		t.Fatalf("ACK = %+v", resp)
	}
	if got := env.ids.callCount(); got != 1 {
		t.Errorf("IDs.Next 次数 = %d, want 1", got)
	}

	ch, ok := env.fdb.channel(cid)
	if !ok {
		t.Fatal("channels 行丢失")
	}
	if ch.maxSeq != 2 || ch.msgCount != 1 || ch.lastMsgSeq != 2 || ch.lastMsgAt != now || ch.updatedAt != now {
		t.Errorf("channels 更新 = %+v", ch)
	}

	msgs := env.fdb.messagesOf(cid)
	if len(msgs) != 1 {
		t.Fatalf("messages 数量 = %d, want 1", len(msgs))
	}
	m := msgs[0]
	if m.seq != 2 || m.msgID != resp.MsgId || m.clientMsgID != "c1" || m.senderUid != "alice" {
		t.Errorf("message 标识字段 = %+v", m)
	}
	if m.typ != int16(messagev1.MsgType_MSG_TEXT) || !m.content.Valid || m.content.String != string(content) {
		t.Errorf("message content/type = %+v", m)
	}
	if m.status != 1 || m.version != 0 || m.msgIndex != 1 || m.editedAt != 0 || m.createdAt != now || m.updatedAt != now {
		t.Errorf("message 状态字段 = %+v", m)
	}

	events := env.fdb.eventsOf(cid)
	if len(events) != 1 {
		t.Fatalf("channel_events 数量 = %d, want 1", len(events))
	}
	evRow := events[0]
	if evRow.seq != 2 || evRow.typ != int16(eventv1.EventType_EVENT_MESSAGE_NEW) ||
		evRow.operatorUid != "alice" || evRow.createdAt != now {
		t.Errorf("channel_events 行 = %+v", evRow)
	}
	var ev eventv1.Event
	if err := proto.Unmarshal(evRow.payload, &ev); err != nil {
		t.Fatalf("事件 payload 不是合法 Event: %v", err)
	}
	if ev.Type != eventv1.EventType_EVENT_MESSAGE_NEW || ev.Cid != cid || ev.ChannelSeq != 2 ||
		ev.MsgIndex != 1 || ev.OperatorUid != "alice" || ev.CreatedAt != now {
		t.Errorf("Event 元字段 = %+v", &ev)
	}
	pm := ev.GetMessageNew()
	if pm == nil {
		t.Fatal("Event 缺少 message_new 载荷")
	}
	if pm.Cid != cid || pm.Seq != 2 || pm.MsgId != resp.MsgId || pm.ClientMsgId != "c1" ||
		pm.SenderUid != "alice" || pm.Type != messagev1.MsgType_MSG_TEXT ||
		string(pm.Content) != string(content) || pm.Status != messagev1.MsgStatus_MSG_STATUS_NORMAL ||
		pm.Version != 0 || pm.EditedAt != 0 || pm.MsgIndex != 1 || pm.CreatedAt != now {
		t.Errorf("Event.message_new = %+v", pm)
	}

	// 发送者已读推进到这条消息；对方不受影响。
	alice, ok := env.fdb.conv("alice", cid)
	if !ok {
		t.Fatal("缺少 alice user_conversations")
	}
	if alice.readSeq != 2 || alice.readMsgIndex != 1 || alice.updatedAt != now {
		t.Errorf("alice 已读状态 = %+v", alice)
	}
	bob, ok := env.fdb.conv("bob", cid)
	if !ok {
		t.Fatal("缺少 bob user_conversations")
	}
	if bob.readSeq != 1 || bob.readMsgIndex != 0 || bob.updatedAt != 100 {
		t.Errorf("bob 已读状态不应变化: %+v", bob)
	}
}

func TestSendIdempotentRepeatAndPerSenderScope(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	ctx := context.Background()

	first, err := sendText(t, env.svc, "alice", cid, "c1", "one")
	if err != nil {
		t.Fatalf("首次发送: %v", err)
	}
	if first.Seq != 2 || first.MsgId != 1_000_001 {
		t.Fatalf("首次 ACK = %+v", first)
	}

	// 同幂等键重试（内容不同也返回原 ACK），不产生新 seq / 事件 / 消息。
	retry, err := sendText(t, env.svc, "alice", cid, "c1", "two")
	if err != nil {
		t.Fatalf("重试发送: %v", err)
	}
	if !proto.Equal(retry, first) {
		t.Errorf("重试 ACK = %+v, want %+v", retry, first)
	}
	if env.ids.callCount() != 1 {
		t.Errorf("幂等命中不应生成新 msg_id, calls=%d", env.ids.callCount())
	}
	if got := env.fdb.messagesOf(cid); len(got) != 1 {
		t.Errorf("messages 数量 = %d, want 1", len(got))
	}
	if got := env.fdb.eventsOf(cid); len(got) != 1 {
		t.Errorf("channel_events 数量 = %d, want 1", len(got))
	}
	ch, _ := env.fdb.channel(cid)
	if ch.maxSeq != 2 || ch.msgCount != 1 {
		t.Errorf("重试改动了 channels: %+v", ch)
	}

	// 另一发送者使用相同 client_msg_id 属于不同幂等键，正常发送。
	bobResp, err := sendText(t, env.svc, "bob", cid, "c1", "from bob")
	if err != nil {
		t.Fatalf("bob 发送: %v", err)
	}
	if bobResp.Seq != 3 || bobResp.MsgId != 1_000_002 {
		t.Fatalf("bob ACK = %+v", bobResp)
	}
	// bob 重试返回 bob 自己的消息。
	bobRetry, err := sendText(t, env.svc, "bob", cid, "c1", "ignored")
	if err != nil {
		t.Fatalf("bob 重试: %v", err)
	}
	if !proto.Equal(bobRetry, bobResp) {
		t.Errorf("bob 重试 ACK = %+v, want %+v", bobRetry, bobResp)
	}
	if env.ids.callCount() != 2 {
		t.Errorf("IDs.Next 次数 = %d, want 2", env.ids.callCount())
	}

	alice, _ := env.fdb.conv("alice", cid)
	if alice.readSeq != 2 || alice.readMsgIndex != 1 {
		t.Errorf("alice 已读 = %+v", alice)
	}
	bob, _ := env.fdb.conv("bob", cid)
	if bob.readSeq != 3 || bob.readMsgIndex != 2 {
		t.Errorf("bob 已读 = %+v", bob)
	}
	msgs := env.fdb.messagesOf(cid)
	if len(msgs) != 2 || msgs[0].seq != 2 || msgs[1].seq != 3 {
		t.Errorf("messages = %+v", msgs)
	}
	events := env.fdb.eventsOf(cid)
	if len(events) != 2 || events[0].seq != 2 || events[1].seq != 3 {
		t.Errorf("events seq = %+v", events)
	}
	_ = ctx
}

// raceFindStore 让前两次幂等预检查都返回「不存在」，强制两个并发请求都进入事务，
// 从而触发 uk_client 唯一键冲突与败者的重新查询路径。
type raceFindStore struct {
	*msgpkg.MySQLStore
	mu      sync.Mutex
	initial int
	gate    chan struct{}
}

func newRaceFindStore(inner *msgpkg.MySQLStore) *raceFindStore {
	return &raceFindStore{MySQLStore: inner, gate: make(chan struct{})}
}

func (s *raceFindStore) FindMessageByClientID(ctx context.Context, cid, sender, clientMsgID string) (*sqlcgen.Message, error) {
	s.mu.Lock()
	if s.initial < 2 {
		s.initial++
		if s.initial == 2 {
			close(s.gate)
		}
		gate := s.gate
		s.mu.Unlock()
		<-gate
		return nil, nil
	}
	s.mu.Unlock()
	return s.MySQLStore.FindMessageByClientID(ctx, cid, sender, clientMsgID)
}

func TestConcurrentDuplicateReturnsWinner(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	raceStore := newRaceFindStore(env.store)
	svc := env.withStore(t, raceStore, nil, nil)

	content := textContent(t, "concurrent")
	type result struct {
		resp *messagev1.SendMsgResp
		err  error
	}
	results := make(chan result, 2)
	var wg sync.WaitGroup
	for range 2 {
		wg.Go(func() {
			resp, err := svc.Send(context.Background(), "alice", &messagev1.SendMsgReq{
				Cid: cid, Type: messagev1.MsgType_MSG_TEXT, Content: content, ClientMsgId: "dup",
			})
			results <- result{resp: resp, err: err}
		})
	}
	wg.Wait()
	close(results)

	var got []*messagev1.SendMsgResp
	for r := range results {
		if r.err != nil {
			t.Fatalf("并发发送返回错误: %v", r.err)
		}
		got = append(got, r.resp)
	}
	if len(got) != 2 || !proto.Equal(got[0], got[1]) {
		t.Fatalf("两个并发请求应返回同一 ACK: %+v vs %+v", got[0], got[1])
	}
	if got[0].Seq != 2 {
		t.Errorf("ACK seq = %d, want 2", got[0].Seq)
	}
	msgs := env.fdb.messagesOf(cid)
	if len(msgs) != 1 {
		t.Fatalf("messages 数量 = %d, want 1（只有胜者写入）", len(msgs))
	}
	if msgs[0].msgID != got[0].MsgId || msgs[0].seq != 2 {
		t.Errorf("存储的消息 = %+v, ACK = %+v", msgs[0], got[0])
	}
	if events := env.fdb.eventsOf(cid); len(events) != 1 {
		t.Errorf("channel_events 数量 = %d, want 1", len(events))
	}
	ch, _ := env.fdb.channel(cid)
	if ch.maxSeq != 2 || ch.msgCount != 1 {
		t.Errorf("败者回滚后 channels 应为 max_seq=2,msg_count=1: %+v", ch)
	}
	alice, _ := env.fdb.conv("alice", cid)
	if alice.readSeq != 2 || alice.readMsgIndex != 1 {
		t.Errorf("alice 已读 = %+v", alice)
	}
	if got := env.ids.callCount(); got != 2 {
		t.Errorf("IDs.Next 次数 = %d, want 2（两个请求各生成一次，败者结果被丢弃）", got)
	}
}

func TestSendGroupAndMembership(t *testing.T) {
	env := newTestEnv(t, nil)
	ctx := context.Background()
	gcid := "g:100"
	env.fdb.seedChannel(gcid, 2, 1, 1, 0)
	env.fdb.addMember(gcid, "alice")
	env.fdb.seedConv("alice", gcid, "", 2, 1, 0)

	resp, err := sendText(t, env.svc, "alice", gcid, "g1", "group hi")
	if err != nil {
		t.Fatalf("群成员发送失败: %v", err)
	}
	if resp.Seq != 2 {
		t.Errorf("群消息 seq = %d, want 2", resp.Seq)
	}
	alice, _ := env.fdb.conv("alice", gcid)
	if alice.readSeq != 2 || alice.readMsgIndex != 1 {
		t.Errorf("群发送者已读 = %+v", alice)
	}

	// 非群成员。
	if _, err := sendText(t, env.svc, "bob", gcid, "g2", "not member"); !errs.IsCode(err, commonv1.Code_CODE_NOT_MEMBER) {
		t.Errorf("非成员发送 err = %v, want CODE_NOT_MEMBER", err)
	}

	// 单聊非成员。
	single := "s:alice:bob"
	seedSingle(env.fdb, single, "alice", "bob")
	if _, err := sendText(t, env.svc, "carol", single, "s1", "not member"); !errs.IsCode(err, commonv1.Code_CODE_NOT_MEMBER) {
		t.Errorf("单聊非成员 err = %v, want CODE_NOT_MEMBER", err)
	}

	// 会话行存在但 cid 非法：单聊成员判定失败。
	env.fdb.seedChannel("badcid", 1, 1, 1, 0)
	if _, err := sendText(t, env.svc, "alice", "badcid", "s2", "bad cid"); !errs.IsCode(err, commonv1.Code_CODE_NOT_MEMBER) {
		t.Errorf("非法单聊 cid err = %v, want CODE_NOT_MEMBER", err)
	}

	// 已解散的群。
	dismissed := "g:200"
	env.fdb.seedChannel(dismissed, 2, 2, 2, 0)
	if _, err := sendText(t, env.svc, "alice", dismissed, "g3", "dismissed"); !errs.IsCode(err, commonv1.Code_CODE_GROUP_DISMISSED) {
		t.Errorf("已解散群 err = %v, want CODE_GROUP_DISMISSED", err)
	}

	// 单聊状态异常按会话不存在处理。
	deadSingle := "s:alice:carol"
	env.fdb.seedChannel(deadSingle, 1, 2, 1, 0)
	if _, err := sendText(t, env.svc, "alice", deadSingle, "s3", "dead"); !errs.IsCode(err, commonv1.Code_CODE_CONV_NOT_FOUND) {
		t.Errorf("异常单聊状态 err = %v, want CODE_CONV_NOT_FOUND", err)
	}

	// system 类型不允许普通用户发送。
	sys := "n:alice"
	env.fdb.seedChannel(sys, 4, 1, 1, 0)
	env.fdb.seedConv("alice", sys, "", 4, 1, 0)
	if _, err := sendText(t, env.svc, "alice", sys, "n1", "notice"); !errs.IsCode(err, commonv1.Code_CODE_MSG_FORBIDDEN) {
		t.Errorf("system 会话用户发送 err = %v, want CODE_MSG_FORBIDDEN", err)
	}

	// system 会话但 cid 不是本人：即使允许发送也不是成员（先用配置打开 allow_user_send）。
	cfg := config.Default()
	cfg.ChannelTypes.System.AllowUserSend = true
	env.cfg.set(cfg)
	if _, err := sendText(t, env.svc, "bob", sys, "n2", "notice"); !errs.IsCode(err, commonv1.Code_CODE_NOT_MEMBER) {
		t.Errorf("非本人 system cid err = %v, want CODE_NOT_MEMBER", err)
	}
	if _, err := sendText(t, env.svc, "alice", sys, "n3", "notice"); err != nil {
		t.Errorf("允许发送的 system 会话发送失败: %v", err)
	}
	_ = ctx
}

func TestSendValidationErrorsLeaveStateUntouched(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	ctx := context.Background()

	// 非空 protobuf（含 extra）但 Text 为空，用于覆盖 Text=="" 分支。
	emptyTextWithExtra := marshalContent(t, &messagev1.TextContent{Extra: []byte("x")})
	validContent := textContent(t, "hi")
	tooLongText := textContent(t, strings.Repeat("a", 5001))
	tooLongCommand := marshalContent(t, &messagev1.CommandContent{Text: strings.Repeat("b", 501)})

	cases := []struct {
		name   string
		sender string
		req    *messagev1.SendMsgReq
		code   commonv1.Code
	}{
		{"nil req", "alice", nil, commonv1.Code_CODE_INVALID_PARAM},
		{"空 sender", "", &messagev1.SendMsgReq{Cid: cid, Type: messagev1.MsgType_MSG_TEXT, Content: validContent, ClientMsgId: "x"}, commonv1.Code_CODE_INVALID_PARAM},
		{"空 cid", "alice", &messagev1.SendMsgReq{Type: messagev1.MsgType_MSG_TEXT, Content: validContent, ClientMsgId: "x"}, commonv1.Code_CODE_INVALID_PARAM},
		{"cid 过长", "alice", &messagev1.SendMsgReq{Cid: strings.Repeat("c", 141), Type: messagev1.MsgType_MSG_TEXT, Content: validContent, ClientMsgId: "x"}, commonv1.Code_CODE_INVALID_PARAM},
		{"cid 控制字符", "alice", &messagev1.SendMsgReq{Cid: "s:a\x01:b", Type: messagev1.MsgType_MSG_TEXT, Content: validContent, ClientMsgId: "x"}, commonv1.Code_CODE_INVALID_PARAM},
		{"空 client_msg_id", "alice", &messagev1.SendMsgReq{Cid: cid, Type: messagev1.MsgType_MSG_TEXT, Content: validContent}, commonv1.Code_CODE_INVALID_PARAM},
		{"client_msg_id 过长", "alice", &messagev1.SendMsgReq{Cid: cid, Type: messagev1.MsgType_MSG_TEXT, Content: validContent, ClientMsgId: strings.Repeat("i", 65)}, commonv1.Code_CODE_INVALID_PARAM},
		{"client_msg_id 控制字符", "alice", &messagev1.SendMsgReq{Cid: cid, Type: messagev1.MsgType_MSG_TEXT, Content: validContent, ClientMsgId: "a\nb"}, commonv1.Code_CODE_INVALID_PARAM},
		{"type 未指定", "alice", &messagev1.SendMsgReq{Cid: cid, Content: validContent, ClientMsgId: "x"}, commonv1.Code_CODE_MSG_INVALID},
		{"type 未知", "alice", &messagev1.SendMsgReq{Cid: cid, Type: messagev1.MsgType(99), Content: validContent, ClientMsgId: "x"}, commonv1.Code_CODE_MSG_INVALID},
		{"type 系统通知", "alice", &messagev1.SendMsgReq{Cid: cid, Type: messagev1.MsgType_MSG_SYSTEM, Content: validContent, ClientMsgId: "x"}, commonv1.Code_CODE_MSG_INVALID},
		{"空 content", "alice", &messagev1.SendMsgReq{Cid: cid, Type: messagev1.MsgType_MSG_TEXT, ClientMsgId: "x"}, commonv1.Code_CODE_MSG_INVALID},
		{"content 非法 protobuf", "alice", &messagev1.SendMsgReq{Cid: cid, Type: messagev1.MsgType_MSG_TEXT, Content: []byte{0xff, 0xff, 0xff}, ClientMsgId: "x"}, commonv1.Code_CODE_MSG_INVALID},
		{"文本为空", "alice", &messagev1.SendMsgReq{Cid: cid, Type: messagev1.MsgType_MSG_TEXT, Content: emptyTextWithExtra, ClientMsgId: "x"}, commonv1.Code_CODE_MSG_INVALID},
		{"文本超长", "alice", &messagev1.SendMsgReq{Cid: cid, Type: messagev1.MsgType_MSG_TEXT, Content: tooLongText, ClientMsgId: "x"}, commonv1.Code_CODE_MSG_INVALID},
		{"命令文本超长", "alice", &messagev1.SendMsgReq{Cid: cid, Type: messagev1.MsgType_MSG_COMMAND, Content: tooLongCommand, ClientMsgId: "x"}, commonv1.Code_CODE_MSG_INVALID},
		{"图片 content 非法", "alice", &messagev1.SendMsgReq{Cid: cid, Type: messagev1.MsgType_MSG_IMAGE, Content: []byte{0xff}, ClientMsgId: "x"}, commonv1.Code_CODE_MSG_INVALID},
		{"语音 content 非法", "alice", &messagev1.SendMsgReq{Cid: cid, Type: messagev1.MsgType_MSG_VOICE, Content: []byte{0xff}, ClientMsgId: "x"}, commonv1.Code_CODE_MSG_INVALID},
		{"视频 content 非法", "alice", &messagev1.SendMsgReq{Cid: cid, Type: messagev1.MsgType_MSG_VIDEO, Content: []byte{0xff}, ClientMsgId: "x"}, commonv1.Code_CODE_MSG_INVALID},
		{"文件 content 非法", "alice", &messagev1.SendMsgReq{Cid: cid, Type: messagev1.MsgType_MSG_FILE, Content: []byte{0xff}, ClientMsgId: "x"}, commonv1.Code_CODE_MSG_INVALID},
		{"命令 content 非法", "alice", &messagev1.SendMsgReq{Cid: cid, Type: messagev1.MsgType_MSG_COMMAND, Content: []byte{0xff}, ClientMsgId: "x"}, commonv1.Code_CODE_MSG_INVALID},
		{"自定义 content 非法", "alice", &messagev1.SendMsgReq{Cid: cid, Type: messagev1.MsgType_MSG_CUSTOM, Content: []byte{0xff}, ClientMsgId: "x"}, commonv1.Code_CODE_MSG_INVALID},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := env.svc.Send(ctx, tc.sender, tc.req)
			if err == nil {
				t.Fatal("应返回错误")
			}
			wantCode(t, err, tc.code)
		})
	}

	if env.ids.callCount() != 0 {
		t.Errorf("校验失败不应生成 msg_id, calls=%d", env.ids.callCount())
	}
	if got := env.fdb.messagesOf(cid); len(got) != 0 {
		t.Errorf("校验失败不应写消息: %d", len(got))
	}
	if got := env.fdb.eventsOf(cid); len(got) != 0 {
		t.Errorf("校验失败不应写事件: %d", len(got))
	}
	if ch, _ := env.fdb.channel(cid); ch.maxSeq != 1 || ch.msgCount != 0 {
		t.Errorf("校验失败改动了 channels: %+v", ch)
	}

	// 恰好 5000 字符文本合法（边界），随后状态正常推进。
	okResp, err := sendText(t, env.svc, "alice", cid, "ok", strings.Repeat("a", 5000))
	if err != nil {
		t.Fatalf("5000 字符文本应合法: %v", err)
	}
	if okResp.Seq != 2 {
		t.Errorf("合法边界消息 seq = %d, want 2", okResp.Seq)
	}
}

func TestTextLengthRunesAndHotReload(t *testing.T) {
	env := newTestEnv(t, func(c *config.Config) {
		c.ChannelTypes.Messaging.Enabled = true
		c.Gateway.Client.TextMaxLen = 5
	})
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")

	// 6 个 ASCII 字符超限。
	if _, err := sendText(t, env.svc, "alice", cid, "c1", "123456"); !errs.IsCode(err, commonv1.Code_CODE_MSG_INVALID) {
		t.Fatalf("超长文本 err = %v, want CODE_MSG_INVALID", err)
	}
	// 5 个中文字符（15 字节）按字符计数应合法。
	resp, err := sendText(t, env.svc, "alice", cid, "c2", "你好世界啊")
	if err != nil {
		t.Fatalf("5 个汉字应合法: %v", err)
	}
	if resp.Seq != 2 {
		t.Errorf("seq = %d, want 2", resp.Seq)
	}

	// 热更新配置：新的 TextMaxLen 立即生效。
	cfg2 := config.Default()
	cfg2.Gateway.Client.TextMaxLen = 3
	env.cfg.set(cfg2)
	if _, err := sendText(t, env.svc, "alice", cid, "c3", "abcd"); !errs.IsCode(err, commonv1.Code_CODE_MSG_INVALID) {
		t.Fatalf("热更新后超长文本 err = %v, want CODE_MSG_INVALID", err)
	}
	if _, err := sendText(t, env.svc, "alice", cid, "c4", "abc"); err != nil {
		t.Fatalf("热更新后合法文本失败: %v", err)
	}
}

func TestSendAllContentTypes(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")

	cases := []struct {
		typ     messagev1.MsgType
		content proto.Message
	}{
		{messagev1.MsgType_MSG_TEXT, &messagev1.TextContent{Text: "text", Extra: []byte("e")}},
		{messagev1.MsgType_MSG_IMAGE, &messagev1.ImageContent{Url: "https://x/a.jpg", ThumbUrl: "https://x/t.jpg", Width: 10, Height: 20, Size: 123, Format: "jpg"}},
		{messagev1.MsgType_MSG_VOICE, &messagev1.VoiceContent{Url: "https://x/a.m4a", DurationMs: 1000, Size: 55, Format: "m4a"}},
		{messagev1.MsgType_MSG_VIDEO, &messagev1.VideoContent{Url: "https://x/a.mp4", CoverUrl: "https://x/c.jpg", DurationMs: 2000, Width: 640, Height: 480, Size: 999}},
		{messagev1.MsgType_MSG_FILE, &messagev1.FileContent{Url: "https://x/a.pdf", Name: "a.pdf", Size: 77, Mime: "application/pdf"}},
		{messagev1.MsgType_MSG_COMMAND, &messagev1.CommandContent{Text: strings.Repeat("c", 500), Data: []byte{1, 2, 3}}},
		{messagev1.MsgType_MSG_CUSTOM, &messagev1.CustomContent{CustomType: "typing", Data: []byte{4, 5}, Extra: []byte("x")}},
	}
	for i, tc := range cases {
		content := marshalContent(t, tc.content)
		resp, err := env.svc.Send(context.Background(), "alice", &messagev1.SendMsgReq{
			Cid: cid, Type: tc.typ, Content: content, ClientMsgId: "t" + string(rune('a'+i)),
		})
		if err != nil {
			t.Fatalf("发送 type %v 失败: %v", tc.typ, err)
		}
		if resp.Seq != uint64(i+2) {
			t.Fatalf("type %v seq = %d, want %d", tc.typ, resp.Seq, i+2)
		}
	}
	msgs := env.fdb.messagesOf(cid)
	if len(msgs) != len(cases) {
		t.Fatalf("messages 数量 = %d, want %d", len(msgs), len(cases))
	}
	for i, tc := range cases {
		content := marshalContent(t, tc.content)
		if msgs[i].typ != int16(tc.typ) || !msgs[i].content.Valid || msgs[i].content.String != string(content) {
			t.Errorf("第 %d 条消息 type/content 不符: %+v", i, msgs[i])
		}
		if msgs[i].msgIndex != uint64(i+1) {
			t.Errorf("第 %d 条 msg_index = %d, want %d", i, msgs[i].msgIndex, i+1)
		}
	}
}

func TestHandleRequest(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	ctx := context.Background()

	// nil request。
	if _, err := env.svc.Handle(ctx, nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Errorf("nil request err = %v", err)
	}
	// 非法 body。
	if _, err := env.svc.Handle(ctx, &logic.Request{UID: "alice", Body: []byte{0xff}}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Errorf("非法 body err = %v", err)
	}
	// 空 body -> cid 为空。
	if _, err := env.svc.Handle(ctx, &logic.Request{UID: "alice"}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Errorf("空 body err = %v", err)
	}
	// 正常请求。
	body := marshalContent(t, &messagev1.SendMsgReq{
		Cid: cid, Type: messagev1.MsgType_MSG_TEXT, Content: textContent(t, "via handle"), ClientMsgId: "h1",
	})
	pb, err := env.svc.Handle(ctx, &logic.Request{UID: "alice", DeviceID: "d1", ConnID: "c1", Body: body})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	resp, ok := pb.(*messagev1.SendMsgResp)
	if !ok {
		t.Fatalf("响应类型 = %T", pb)
	}
	if resp.Seq != 2 || resp.Cid != cid || resp.ClientMsgId != "h1" {
		t.Errorf("响应 = %+v", resp)
	}
}

type emptyTypes struct{}

func (emptyTypes) ByConvType(channelv1.ConvType) (channeltype.Type, bool) {
	return channeltype.Type{}, false
}

type fixedIDs struct {
	id  int64
	err error
}

func (g fixedIDs) Next() (int64, error) { return g.id, g.err }

// sendErrStore 覆盖 SendMessage 用于注入特定错误。
type sendErrStore struct {
	*msgpkg.MySQLStore
	err error
}

func (s *sendErrStore) SendMessage(context.Context, msgpkg.SendInput) (*msgpkg.SendOutput, error) {
	return nil, s.err
}

func TestSendChannelAndStoreErrors(t *testing.T) {
	ctx := context.Background()
	cid := "s:alice:bob"

	t.Run("会话不存在", func(t *testing.T) {
		env := newTestEnv(t, nil)
		_, err := sendText(t, env.svc, "alice", "s:alice:nobody", "c1", "hi")
		wantCode(t, err, commonv1.Code_CODE_CONV_NOT_FOUND)
		if env.ids.callCount() != 0 {
			t.Error("会话不存在不应生成 msg_id")
		}
	})

	t.Run("频道类型被禁用", func(t *testing.T) {
		env := newTestEnv(t, func(c *config.Config) { c.ChannelTypes.Messaging.Enabled = false })
		seedSingle(env.fdb, cid, "alice", "bob")
		_, err := sendText(t, env.svc, "alice", cid, "c1", "hi")
		wantCode(t, err, commonv1.Code_CODE_MSG_FORBIDDEN)
	})

	t.Run("频道类型禁止用户发送", func(t *testing.T) {
		env := newTestEnv(t, func(c *config.Config) { c.ChannelTypes.Messaging.AllowUserSend = false })
		seedSingle(env.fdb, cid, "alice", "bob")
		_, err := sendText(t, env.svc, "alice", cid, "c1", "hi")
		wantCode(t, err, commonv1.Code_CODE_MSG_FORBIDDEN)
	})

	t.Run("缺少频道类型配置", func(t *testing.T) {
		env := newTestEnv(t, nil)
		seedSingle(env.fdb, cid, "alice", "bob")
		svc := env.withStore(t, env.store, nil, emptyTypes{})
		_, err := sendText(t, svc, "alice", cid, "c1", "hi")
		wantCode(t, err, commonv1.Code_CODE_MSG_FORBIDDEN)
	})

	t.Run("查询幂等消息失败", func(t *testing.T) {
		env := newTestEnv(t, nil)
		seedSingle(env.fdb, cid, "alice", "bob")
		env.fdb.setFail(func(d *msgFakeDB) { d.failGetByClient = errors.New("db down") })
		_, err := sendText(t, env.svc, "alice", cid, "c1", "hi")
		wantCode(t, err, commonv1.Code_CODE_INTERNAL_ERROR)
	})

	t.Run("查询会话失败", func(t *testing.T) {
		env := newTestEnv(t, nil)
		seedSingle(env.fdb, cid, "alice", "bob")
		env.fdb.setFail(func(d *msgFakeDB) { d.failGetChannel = errors.New("db down") })
		_, err := sendText(t, env.svc, "alice", cid, "c1", "hi")
		wantCode(t, err, commonv1.Code_CODE_INTERNAL_ERROR)
	})

	t.Run("查询群成员失败", func(t *testing.T) {
		env := newTestEnv(t, nil)
		gcid := "g:1"
		env.fdb.seedChannel(gcid, 2, 1, 1, 0)
		env.fdb.setFail(func(d *msgFakeDB) { d.failGetMember = errors.New("db down") })
		_, err := sendText(t, env.svc, "alice", gcid, "c1", "hi")
		wantCode(t, err, commonv1.Code_CODE_INTERNAL_ERROR)
	})

	t.Run("msg_id 生成失败", func(t *testing.T) {
		env := newTestEnv(t, nil)
		seedSingle(env.fdb, cid, "alice", "bob")
		env.ids.err = errors.New("clock rollback")
		_, err := sendText(t, env.svc, "alice", cid, "c1", "hi")
		wantCode(t, err, commonv1.Code_CODE_INTERNAL_ERROR)
	})

	t.Run("msg_id 非正数", func(t *testing.T) {
		env := newTestEnv(t, nil)
		seedSingle(env.fdb, cid, "alice", "bob")
		svc := env.withStore(t, env.store, fixedIDs{id: 0}, nil)
		_, err := sendText(t, svc, "alice", cid, "c1", "hi")
		wantCode(t, err, commonv1.Code_CODE_INTERNAL_ERROR)
	})

	t.Run("写消息失败回滚", func(t *testing.T) {
		env := newTestEnv(t, nil)
		seedSingle(env.fdb, cid, "alice", "bob")
		env.fdb.setFail(func(d *msgFakeDB) { d.failInsertMessage = errors.New("disk full") })
		_, err := sendText(t, env.svc, "alice", cid, "c1", "hi")
		wantCode(t, err, commonv1.Code_CODE_INTERNAL_ERROR)
		assertRolledBack(t, env, cid)
	})

	t.Run("写事件失败回滚消息", func(t *testing.T) {
		env := newTestEnv(t, nil)
		seedSingle(env.fdb, cid, "alice", "bob")
		env.fdb.setFail(func(d *msgFakeDB) { d.failInsertEvent = errors.New("disk full") })
		_, err := sendText(t, env.svc, "alice", cid, "c1", "hi")
		wantCode(t, err, commonv1.Code_CODE_INTERNAL_ERROR)
		assertRolledBack(t, env, cid)
	})

	t.Run("推进已读失败回滚", func(t *testing.T) {
		env := newTestEnv(t, nil)
		seedSingle(env.fdb, cid, "alice", "bob")
		env.fdb.setFail(func(d *msgFakeDB) { d.failAdvanceRead = errors.New("disk full") })
		_, err := sendText(t, env.svc, "alice", cid, "c1", "hi")
		wantCode(t, err, commonv1.Code_CODE_INTERNAL_ERROR)
		assertRolledBack(t, env, cid)
	})

	t.Run("msg_id 唯一键冲突且不是幂等键", func(t *testing.T) {
		env := newTestEnv(t, nil)
		seedSingle(env.fdb, cid, "alice", "bob")
		// 预置一条消息占用 msg_id = 1_000_001（下一次 IDs.Next 的值），但 client_msg_id 不同。
		env.fdb.seedMessage(cid, 1, 1_000_001, "other-client", "bob")
		_, err := sendText(t, env.svc, "alice", cid, "new-client", "hi")
		wantCode(t, err, commonv1.Code_CODE_INTERNAL_ERROR)
		ch, _ := env.fdb.channel(cid)
		if ch.maxSeq != 1 || ch.msgCount != 0 {
			t.Errorf("唯一键冲突后应回滚 channels: %+v", ch)
		}
		if got := env.fdb.eventsOf(cid); len(got) != 0 {
			t.Errorf("唯一键冲突不应留下事件: %d", len(got))
		}
		if got := env.fdb.messagesOf(cid); len(got) != 1 {
			t.Errorf("应只保留预置消息: %d", len(got))
		}
	})

	t.Run("校验后会话消失映射 30001", func(t *testing.T) {
		env := newTestEnv(t, nil)
		seedSingle(env.fdb, cid, "alice", "bob")
		svc := env.withStore(t, &sendErrStore{MySQLStore: env.store, err: seqgen.ErrChannelNotFound}, nil, nil)
		_, err := sendText(t, svc, "alice", cid, "c1", "hi")
		wantCode(t, err, commonv1.Code_CODE_CONV_NOT_FOUND)
	})

	t.Run("上下文取消错误透传", func(t *testing.T) {
		env := newTestEnv(t, nil)
		seedSingle(env.fdb, cid, "alice", "bob")
		cctx, cancel := context.WithCancel(ctx)
		cancel()
		content := textContent(t, "hi")
		_, err := env.svc.Send(cctx, "alice", &messagev1.SendMsgReq{
			Cid: cid, Type: messagev1.MsgType_MSG_TEXT, Content: content, ClientMsgId: "c1",
		})
		if !errors.Is(err, context.Canceled) {
			t.Errorf("取消上下文 err = %v, want context.Canceled", err)
		}
		if !errs.IsCode(err, commonv1.Code_CODE_TIMEOUT) {
			t.Errorf("取消上下文应映射 10004, got %v", errs.From(err))
		}
	})
}

func assertRolledBack(t *testing.T, env *testEnv, cid string) {
	t.Helper()
	ch, _ := env.fdb.channel(cid)
	if ch.maxSeq != 1 || ch.msgCount != 0 || ch.lastMsgSeq != 0 || ch.lastMsgAt != 0 || ch.updatedAt != 100 {
		t.Errorf("事务回滚后 channels 未恢复: %+v", ch)
	}
	if got := env.fdb.messagesOf(cid); len(got) != 0 {
		t.Errorf("事务回滚后仍有消息: %d", len(got))
	}
	if got := env.fdb.eventsOf(cid); len(got) != 0 {
		t.Errorf("事务回滚后仍有事件: %d", len(got))
	}
	alice, _ := env.fdb.conv("alice", cid)
	if alice.readSeq != 1 || alice.readMsgIndex != 0 || alice.updatedAt != 100 {
		t.Errorf("事务回滚后 alice 已读未恢复: %+v", alice)
	}
}

func TestMySQLStoreDirectErrors(t *testing.T) {
	env := newTestEnv(t, nil)
	cid := "s:alice:bob"
	seedSingle(env.fdb, cid, "alice", "bob")
	ctx := context.Background()

	// 会话不存在：seqgen 返回 ErrChannelNotFound。
	_, err := env.store.SendMessage(ctx, msgpkg.SendInput{
		CID: "s:alice:none", SenderUID: "alice", ClientMsgID: "x",
		MsgType: messagev1.MsgType_MSG_TEXT, Content: textContent(t, "hi"), MsgID: 99, Now: testNow.UnixMilli(),
	})
	if !errors.Is(err, seqgen.ErrChannelNotFound) {
		t.Errorf("不存在的会话 err = %v, want seqgen.ErrChannelNotFound", err)
	}

	// 直接调用 Store：预置同 client_msg_id 消息，命中 uk_client -> ErrDuplicateKey 并回滚。
	env.fdb.seedMessage(cid, 1, 555, "dup-client", "alice")
	_, err = env.store.SendMessage(ctx, msgpkg.SendInput{
		CID: cid, SenderUID: "alice", ClientMsgID: "dup-client",
		MsgType: messagev1.MsgType_MSG_TEXT, Content: textContent(t, "hi"), MsgID: 777, Now: testNow.UnixMilli(),
	})
	if !errors.Is(err, msgpkg.ErrDuplicateKey) {
		t.Errorf("重复 client_msg_id err = %v, want ErrDuplicateKey", err)
	}
	ch, _ := env.fdb.channel(cid)
	if ch.maxSeq != 1 || ch.msgCount != 0 {
		t.Errorf("ErrDuplicateKey 后应回滚: %+v", ch)
	}
	if got := env.fdb.eventsOf(cid); len(got) != 0 {
		t.Errorf("ErrDuplicateKey 后不应留下事件: %d", len(got))
	}
}

func TestConstructorsValidate(t *testing.T) {
	env := newTestEnv(t, nil)
	if _, err := msgpkg.New(msgpkg.Options{IDs: env.ids, Config: env.cfg, Types: env.types}); err == nil {
		t.Error("缺 Store 应报错")
	}
	if _, err := msgpkg.New(msgpkg.Options{Store: env.store, Config: env.cfg, Types: env.types}); err == nil {
		t.Error("缺 IDs 应报错")
	}
	if _, err := msgpkg.New(msgpkg.Options{Store: env.store, IDs: env.ids, Types: env.types}); err == nil {
		t.Error("缺 Config 应报错")
	}
	if _, err := msgpkg.New(msgpkg.Options{Store: env.store, IDs: env.ids, Config: env.cfg}); err == nil {
		t.Error("缺 Types 应报错")
	}
	if _, err := msgpkg.NewMySQLStore(nil, nil); err == nil {
		t.Error("nil db 应报错")
	}
	// nil allocator 使用默认值。
	store, err := msgpkg.NewMySQLStore(env.db, nil)
	if err != nil || store == nil {
		t.Errorf("NewMySQLStore(db,nil) = %v, %v", store, err)
	}
	// nil Service 调用 Send。
	var nilSvc *msgpkg.Service
	if _, err := nilSvc.Send(context.Background(), "alice", &messagev1.SendMsgReq{}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Errorf("nil Service err = %v, want CODE_INTERNAL_ERROR", err)
	}
}
