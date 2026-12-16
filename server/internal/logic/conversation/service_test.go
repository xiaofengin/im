package conversation

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

var testNow = time.UnixMilli(1_700_000_000_500)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type memberKey struct{ cid, uid string }
type convKey struct{ uid, cid string }

type fakeStore struct {
	mu       sync.Mutex
	channels map[string]*sqlcgen.Channel
	members  map[memberKey]*sqlcgen.ChannelMember
	convs    map[convKey]*sqlcgen.UserConversation

	getChannelErr error
	getConvErr    error
	getMemberErr  error

	updateErr   error
	updateCalls []SettingsInput
	userSeqs    map[string]uint64
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		channels: make(map[string]*sqlcgen.Channel),
		members:  make(map[memberKey]*sqlcgen.ChannelMember),
		convs:    make(map[convKey]*sqlcgen.UserConversation),
		userSeqs: make(map[string]uint64),
	}
}

func (f *fakeStore) addChannel(cid string, typ channelv1.ConvType) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.channels[cid] = &sqlcgen.Channel{Cid: cid, Type: int8(typ), MaxSeq: 10, MsgCount: 3, Status: 1}
}

func (f *fakeStore) addConv(uid, cid string, typ channelv1.ConvType, pinned bool, muted bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u := &sqlcgen.UserConversation{Uid: uid, Cid: cid, ConvType: int8(typ), JoinedSeq: 1, UpdatedAt: 100}
	if pinned {
		u.Pinned = 1
		u.PinnedAt = 900
	}
	if muted {
		u.Muted = 1
	}
	f.convs[convKey{uid, cid}] = u
}

func (f *fakeStore) addMember(cid, uid string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.members[memberKey{cid, uid}] = &sqlcgen.ChannelMember{Cid: cid, Uid: uid, Role: 1, JoinedSeq: 1}
}

func (f *fakeStore) GetChannel(_ context.Context, cid string) (*sqlcgen.Channel, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.getChannelErr != nil {
		return nil, f.getChannelErr
	}
	ch := f.channels[cid]
	if ch == nil {
		return nil, nil
	}
	cp := *ch
	return &cp, nil
}

func (f *fakeStore) GetChannelMember(_ context.Context, cid, uid string) (*sqlcgen.ChannelMember, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.getMemberErr != nil {
		return nil, f.getMemberErr
	}
	m := f.members[memberKey{cid, uid}]
	if m == nil {
		return nil, nil
	}
	cp := *m
	return &cp, nil
}

func (f *fakeStore) GetUserConversation(_ context.Context, uid, cid string) (*sqlcgen.UserConversation, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.getConvErr != nil {
		return nil, f.getConvErr
	}
	c := f.convs[convKey{uid, cid}]
	if c == nil {
		return nil, nil
	}
	cp := *c
	return &cp, nil
}

func (f *fakeStore) UpdateSettings(_ context.Context, in SettingsInput) (*SettingsResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.updateCalls = append(f.updateCalls, in)
	if f.updateErr != nil {
		return nil, f.updateErr
	}
	conv := f.convs[convKey{in.UID, in.CID}]
	if conv == nil {
		return &SettingsResult{}, nil
	}
	targetPinned := int8(0)
	if in.Pinned {
		targetPinned = 1
	}
	targetMuted := int8(0)
	if in.Muted {
		targetMuted = 1
	}
	var pinnedAt int64
	if in.Pinned {
		if conv.Pinned != 0 && conv.PinnedAt > 0 {
			pinnedAt = conv.PinnedAt
		} else {
			pinnedAt = in.Now
		}
	}
	if conv.Pinned == targetPinned && conv.PinnedAt == pinnedAt && conv.Muted == targetMuted {
		return &SettingsResult{
			Pinned: conv.Pinned != 0, PinnedAt: conv.PinnedAt, Muted: conv.Muted != 0,
		}, nil
	}
	conv.Pinned, conv.PinnedAt, conv.Muted, conv.UpdatedAt = targetPinned, pinnedAt, targetMuted, in.Now
	f.userSeqs[in.UID]++
	seq := f.userSeqs[in.UID]
	ev := &eventv1.Event{
		Type:        eventv1.EventType_EVENT_CONVERSATION_SETTINGS,
		Cid:         in.CID,
		UserSeq:     seq,
		OperatorUid: in.UID,
		CreatedAt:   in.Now,
		Payload: &eventv1.Event_ConversationSettings{
			ConversationSettings: &eventv1.ConversationSettings{
				Cid: in.CID, Pinned: in.Pinned, PinnedAt: pinnedAt, Muted: in.Muted,
			},
		},
	}
	return &SettingsResult{
		Applied: true, Pinned: in.Pinned, PinnedAt: pinnedAt, Muted: in.Muted, Event: ev,
	}, nil
}

func (f *fakeStore) conv(uid, cid string) sqlcgen.UserConversation {
	f.mu.Lock()
	defer f.mu.Unlock()
	return *f.convs[convKey{uid, cid}]
}

func (f *fakeStore) updateCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.updateCalls)
}

type pubCall struct {
	recipients []string
	event      *eventv1.Event
}

type fakePublisher struct {
	mu    sync.Mutex
	calls []pubCall
	err   error
}

func (p *fakePublisher) PublishEvent(_ context.Context, recipients []string, event *eventv1.Event) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, pubCall{recipients: append([]string(nil), recipients...), event: event})
	return p.err
}

func (p *fakePublisher) snapshot() []pubCall {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]pubCall, len(p.calls))
	copy(out, p.calls)
	return out
}

type kafkaUserCall struct {
	uid   string
	event *eventv1.Event
}

type fakeUserProducer struct {
	mu    sync.Mutex
	calls []kafkaUserCall
	err   error
}

func (p *fakeUserProducer) PublishUserEvent(_ context.Context, uid string, event *eventv1.Event) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.calls = append(p.calls, kafkaUserCall{uid: uid, event: event})
	return p.err
}

func (p *fakeUserProducer) snapshot() []kafkaUserCall {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]kafkaUserCall, len(p.calls))
	copy(out, p.calls)
	return out
}

func (p *fakeUserProducer) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.calls)
}

type testEnv struct {
	store *fakeStore
	pub   *fakePublisher
	kafka *fakeUserProducer
	now   atomic.Int64
	svc   *Service
}

func newTestEnv(t *testing.T, withPub bool) *testEnv {
	t.Helper()
	env := &testEnv{store: newFakeStore(), pub: &fakePublisher{}, kafka: &fakeUserProducer{}}
	env.now.Store(testNow.UnixMilli())
	var pub EventPublisher = env.pub
	if !withPub {
		pub = nil
	}
	svc, err := New(Options{
		Store:     env.store,
		Publisher: pub,
		Kafka:     env.kafka,
		Logger:    discardLogger(),
		Clock:     func() time.Time { return time.UnixMilli(env.now.Load()) },
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	env.svc = svc
	return env
}

func waitFor(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatalf("等待超时：%s", what)
}

func (e *testEnv) seedSingle(cid, a, b string) {
	e.store.addChannel(cid, channelv1.ConvType_CONV_TYPE_SINGLE)
	e.store.addConv(a, cid, channelv1.ConvType_CONV_TYPE_SINGLE, false, false)
	e.store.addConv(b, cid, channelv1.ConvType_CONV_TYPE_SINGLE, false, false)
}

func TestNewConstructor(t *testing.T) {
	if _, err := New(Options{}); err == nil {
		t.Error("nil Store 应报错")
	}
	svc, err := New(Options{Store: newFakeStore()})
	if err != nil {
		t.Fatal(err)
	}
	if svc.log == nil || svc.clock == nil || svc.now().IsZero() {
		t.Error("默认配置未设置")
	}
	var nilSvc *Service
	if err := nilSvc.SetSettings(context.Background(), "u", &channelv1.SetConvSettingsReq{Cid: "c"}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Errorf("nil Service err = %v", err)
	}
	// nil publisher 安全：发生更新时不 panic。
	env := newTestEnv(t, false)
	env.seedSingle("s:alice:bob", "alice", "bob")
	if err := env.svc.SetSettings(context.Background(), "alice", &channelv1.SetConvSettingsReq{Cid: "s:alice:bob", Pinned: true}); err != nil {
		t.Fatalf("SetSettings nil pub: %v", err)
	}
}

func TestSetSettingsParamValidation(t *testing.T) {
	env := newTestEnv(t, false)
	env.seedSingle("s:alice:bob", "alice", "bob")
	ctx := context.Background()
	cases := []struct {
		name string
		uid  string
		req  *channelv1.SetConvSettingsReq
	}{
		{"nil req", "alice", nil},
		{"empty uid", "", &channelv1.SetConvSettingsReq{Cid: "s:alice:bob"}},
		{"empty cid", "alice", &channelv1.SetConvSettingsReq{Cid: ""}},
		{"long cid", "alice", &channelv1.SetConvSettingsReq{Cid: strings.Repeat("a", maxCIDLen+1)}},
		{"control cid", "alice", &channelv1.SetConvSettingsReq{Cid: "s:a\x01b"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			err := env.svc.SetSettings(ctx, tc.uid, tc.req)
			if !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
				t.Errorf("err = %v，期望 10002", err)
			}
		})
	}
	if env.store.updateCount() != 0 {
		t.Error("参数错误不应调用存储更新")
	}
}

func TestSetSettingsMembershipErrors(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("db down")

	t.Run("会话不存在", func(t *testing.T) {
		env := newTestEnv(t, false)
		err := env.svc.SetSettings(ctx, "alice", &channelv1.SetConvSettingsReq{Cid: "s:alice:bob"})
		if !errs.IsCode(err, commonv1.Code_CODE_CONV_NOT_FOUND) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("GetChannel 出错", func(t *testing.T) {
		env := newTestEnv(t, false)
		env.store.getChannelErr = boom
		err := env.svc.SetSettings(ctx, "alice", &channelv1.SetConvSettingsReq{Cid: "s:alice:bob"})
		if !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) || !errors.Is(err, boom) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("没有会话关系行", func(t *testing.T) {
		env := newTestEnv(t, false)
		env.store.addChannel("s:alice:bob", channelv1.ConvType_CONV_TYPE_SINGLE)
		err := env.svc.SetSettings(ctx, "alice", &channelv1.SetConvSettingsReq{Cid: "s:alice:bob"})
		if !errs.IsCode(err, commonv1.Code_CODE_NOT_MEMBER) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("GetUserConversation 出错", func(t *testing.T) {
		env := newTestEnv(t, false)
		env.seedSingle("s:alice:bob", "alice", "bob")
		env.store.getConvErr = boom
		err := env.svc.SetSettings(ctx, "alice", &channelv1.SetConvSettingsReq{Cid: "s:alice:bob"})
		if !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("已退出会话", func(t *testing.T) {
		env := newTestEnv(t, false)
		env.seedSingle("s:alice:bob", "alice", "bob")
		env.store.mu.Lock()
		env.store.convs[convKey{"alice", "s:alice:bob"}].LeftSeq = 5
		env.store.mu.Unlock()
		err := env.svc.SetSettings(ctx, "alice", &channelv1.SetConvSettingsReq{Cid: "s:alice:bob"})
		if !errs.IsCode(err, commonv1.Code_CODE_NOT_MEMBER) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("单聊非成员", func(t *testing.T) {
		env := newTestEnv(t, false)
		env.seedSingle("s:alice:bob", "alice", "bob")
		env.store.addConv("carol", "s:alice:bob", channelv1.ConvType_CONV_TYPE_SINGLE, false, false)
		err := env.svc.SetSettings(ctx, "carol", &channelv1.SetConvSettingsReq{Cid: "s:alice:bob"})
		if !errs.IsCode(err, commonv1.Code_CODE_NOT_MEMBER) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("群非成员", func(t *testing.T) {
		env := newTestEnv(t, false)
		env.store.addChannel("g:1", channelv1.ConvType_CONV_TYPE_GROUP)
		env.store.addConv("alice", "g:1", channelv1.ConvType_CONV_TYPE_GROUP, false, false)
		env.store.addConv("bob", "g:1", channelv1.ConvType_CONV_TYPE_GROUP, false, false)
		env.store.addMember("g:1", "alice")
		err := env.svc.SetSettings(ctx, "bob", &channelv1.SetConvSettingsReq{Cid: "g:1", Muted: true})
		if !errs.IsCode(err, commonv1.Code_CODE_NOT_MEMBER) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("群成员查询出错", func(t *testing.T) {
		env := newTestEnv(t, false)
		env.store.addChannel("g:1", channelv1.ConvType_CONV_TYPE_GROUP)
		env.store.addConv("alice", "g:1", channelv1.ConvType_CONV_TYPE_GROUP, false, false)
		env.store.getMemberErr = boom
		err := env.svc.SetSettings(ctx, "alice", &channelv1.SetConvSettingsReq{Cid: "g:1"})
		if !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("系统会话非本人", func(t *testing.T) {
		env := newTestEnv(t, false)
		env.store.addChannel("n:alice", channelv1.ConvType_CONV_TYPE_SYSTEM)
		env.store.addConv("bob", "n:alice", channelv1.ConvType_CONV_TYPE_SYSTEM, false, false)
		err := env.svc.SetSettings(ctx, "bob", &channelv1.SetConvSettingsReq{Cid: "n:alice"})
		if !errs.IsCode(err, commonv1.Code_CODE_NOT_MEMBER) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("未知会话类型", func(t *testing.T) {
		env := newTestEnv(t, false)
		env.store.addChannel("x:1", channelv1.ConvType(3))
		env.store.addConv("alice", "x:1", channelv1.ConvType(3), false, false)
		err := env.svc.SetSettings(ctx, "alice", &channelv1.SetConvSettingsReq{Cid: "x:1"})
		if !errs.IsCode(err, commonv1.Code_CODE_NOT_MEMBER) {
			t.Errorf("err = %v", err)
		}
	})
}

func TestSetSettingsTransitionsAndEvents(t *testing.T) {
	env := newTestEnv(t, true)
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob")
	ctx := context.Background()

	// 1) 置顶：pinned_at = now，写事件并推给本人所有设备。
	if err := env.svc.SetSettings(ctx, "alice", &channelv1.SetConvSettingsReq{Cid: cid, Pinned: true}); err != nil {
		t.Fatalf("置顶: %v", err)
	}
	conv := env.store.conv("alice", cid)
	if conv.Pinned != 1 || conv.PinnedAt != testNow.UnixMilli() || conv.Muted != 0 ||
		conv.UpdatedAt != testNow.UnixMilli() {
		t.Errorf("置顶后状态 = %+v", conv)
	}
	waitFor(t, 2*time.Second, "conversation.settings 推送", func() bool { return len(env.pub.snapshot()) >= 1 })
	calls := env.pub.snapshot()
	if len(calls) != 1 || len(calls[0].recipients) != 1 || calls[0].recipients[0] != "alice" {
		t.Fatalf("推送 = %+v", calls)
	}
	ev := calls[0].event
	if ev.GetType() != eventv1.EventType_EVENT_CONVERSATION_SETTINGS || ev.GetCid() != cid ||
		ev.GetUserSeq() != 1 || ev.GetOperatorUid() != "alice" || ev.GetCreatedAt() != testNow.UnixMilli() {
		t.Errorf("事件 = %+v", ev)
	}
	cs := ev.GetConversationSettings()
	if cs == nil || cs.GetCid() != cid || !cs.GetPinned() || cs.GetPinnedAt() != testNow.UnixMilli() || cs.GetMuted() {
		t.Errorf("事件载荷 = %+v", cs)
	}

	// 2) 重复置顶且 muted 不变：幂等，不写事件、不推、不改 pinned_at。
	env.now.Store(testNow.UnixMilli() + 1000)
	if err := env.svc.SetSettings(ctx, "alice", &channelv1.SetConvSettingsReq{Cid: cid, Pinned: true}); err != nil {
		t.Fatalf("重复置顶: %v", err)
	}
	if got := env.store.conv("alice", cid); got.PinnedAt != testNow.UnixMilli() || got.UpdatedAt != testNow.UnixMilli() {
		t.Errorf("重复置顶不应改变 pinned_at/updated_at: %+v", got)
	}
	time.Sleep(30 * time.Millisecond)
	if len(env.pub.snapshot()) != 1 {
		t.Errorf("重复置顶不应推送: %d", len(env.pub.snapshot()))
	}

	// 3) 已置顶时开启免打扰：pinned_at 保持不变，事件 muted=true。
	now2 := testNow.UnixMilli() + 2000
	env.now.Store(now2)
	if err := env.svc.SetSettings(ctx, "alice", &channelv1.SetConvSettingsReq{Cid: cid, Pinned: true, Muted: true}); err != nil {
		t.Fatal(err)
	}
	conv = env.store.conv("alice", cid)
	if conv.Pinned != 1 || conv.PinnedAt != testNow.UnixMilli() || conv.Muted != 1 || conv.UpdatedAt != now2 {
		t.Errorf("开启免打扰后状态 = %+v", conv)
	}
	waitFor(t, 2*time.Second, "第二条推送", func() bool { return len(env.pub.snapshot()) >= 2 })
	calls = env.pub.snapshot()
	cs = calls[1].event.GetConversationSettings()
	if calls[1].event.GetUserSeq() != 2 || !cs.GetPinned() || cs.GetPinnedAt() != testNow.UnixMilli() || !cs.GetMuted() {
		t.Errorf("第二条事件 = %+v / %+v", calls[1].event, cs)
	}

	// 4) 取消置顶（保留免打扰）：pinned_at 归零。
	now3 := testNow.UnixMilli() + 3000
	env.now.Store(now3)
	if err := env.svc.SetSettings(ctx, "alice", &channelv1.SetConvSettingsReq{Cid: cid, Pinned: false, Muted: true}); err != nil {
		t.Fatal(err)
	}
	conv = env.store.conv("alice", cid)
	if conv.Pinned != 0 || conv.PinnedAt != 0 || conv.Muted != 1 || conv.UpdatedAt != now3 {
		t.Errorf("取消置顶后状态 = %+v", conv)
	}
	waitFor(t, 2*time.Second, "第三条推送", func() bool { return len(env.pub.snapshot()) >= 3 })
	cs = env.pub.snapshot()[2].event.GetConversationSettings()
	if cs.GetPinned() || cs.GetPinnedAt() != 0 || !cs.GetMuted() {
		t.Errorf("取消置顶载荷 = %+v", cs)
	}

	// 5) 同一状态再次上报：幂等无事件。
	if err := env.svc.SetSettings(ctx, "alice", &channelv1.SetConvSettingsReq{Cid: cid, Pinned: false, Muted: true}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(30 * time.Millisecond)
	if len(env.pub.snapshot()) != 3 {
		t.Errorf("幂等重放不应推送: %d", len(env.pub.snapshot()))
	}
	if got := env.store.userSeqs["alice"]; got != 3 {
		t.Errorf("user_seq = %d, want 3", got)
	}

	// 6) 再次置顶：使用新的 pinned_at，user_seq 继续递增。
	now4 := testNow.UnixMilli() + 4000
	env.now.Store(now4)
	if err := env.svc.SetSettings(ctx, "alice", &channelv1.SetConvSettingsReq{Cid: cid, Pinned: true, Muted: true}); err != nil {
		t.Fatal(err)
	}
	conv = env.store.conv("alice", cid)
	if conv.Pinned != 1 || conv.PinnedAt != now4 || conv.Muted != 1 {
		t.Errorf("再次置顶状态 = %+v", conv)
	}
	waitFor(t, 2*time.Second, "第四条推送", func() bool { return len(env.pub.snapshot()) >= 4 })
	if got := env.pub.snapshot()[3].event; got.GetUserSeq() != 4 || got.GetConversationSettings().GetPinnedAt() != now4 {
		t.Errorf("再次置顶事件 = %+v", got)
	}
	// 每次实际变化也写入 Kafka im.user.events（key=uid），事件与推送一致。
	waitFor(t, 2*time.Second, "Kafka 四次生产", func() bool { return env.kafka.count() >= 4 })
	kCalls := env.kafka.snapshot()
	for i := 0; i < 4; i++ {
		if kCalls[i].uid != "alice" || kCalls[i].event.GetUserSeq() != uint64(i+1) ||
			kCalls[i].event.GetType() != eventv1.EventType_EVENT_CONVERSATION_SETTINGS {
			t.Errorf("Kafka 调用[%d] = %+v", i, kCalls[i])
		}
	}
}

func TestSetSettingsKafkaOnly(t *testing.T) {
	env := newTestEnv(t, false) // pub=nil，只走 Kafka
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob")
	if err := env.svc.SetSettings(context.Background(), "alice", &channelv1.SetConvSettingsReq{Cid: cid, Pinned: true, Muted: true}); err != nil {
		t.Fatalf("SetSettings: %v", err)
	}
	waitFor(t, 2*time.Second, "Kafka 用户事件", func() bool { return env.kafka.count() >= 1 })
	call := env.kafka.snapshot()[0]
	cs := call.event.GetConversationSettings()
	if call.uid != "alice" || call.event.GetType() != eventv1.EventType_EVENT_CONVERSATION_SETTINGS ||
		cs == nil || !cs.GetPinned() || !cs.GetMuted() || cs.GetPinnedAt() != testNow.UnixMilli() {
		t.Errorf("Kafka 用户事件 = %+v / %+v", call, cs)
	}
}

func TestSetSettingsKafkaErrorStillFanout(t *testing.T) {
	env := newTestEnv(t, true)
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob")
	env.kafka.err = errors.New("kafka down")
	if err := env.svc.SetSettings(context.Background(), "alice", &channelv1.SetConvSettingsReq{Cid: cid, Pinned: true}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 2*time.Second, "Kafka 失败仍 fanout", func() bool {
		return env.kafka.count() >= 1 && len(env.pub.snapshot()) >= 1
	})
}

func TestSetSettingsErrors(t *testing.T) {
	env := newTestEnv(t, false)
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob")
	ctx := context.Background()

	env.store.updateErr = errors.New("mysql down")
	err := env.svc.SetSettings(ctx, "alice", &channelv1.SetConvSettingsReq{Cid: cid, Pinned: true})
	if !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Errorf("UpdateSettings 错误 err = %v", err)
	}
	// context 错误保留，便于上层映射超时。
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	env.store.updateErr = cctx.Err()
	err = env.svc.SetSettings(cctx, "alice", &channelv1.SetConvSettingsReq{Cid: cid, Pinned: true})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("取消错误 = %v", err)
	}
}

func TestHandleSetConvSettings(t *testing.T) {
	env := newTestEnv(t, false)
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob")
	ctx := context.Background()

	if _, err := env.svc.Handle(ctx, nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Errorf("nil req err = %v", err)
	}
	if _, err := env.svc.Handle(ctx, &logic.Request{UID: "alice", Body: []byte{0xff}}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Errorf("bad body err = %v", err)
	}
	body, err := proto.Marshal(&channelv1.SetConvSettingsReq{Cid: cid, Pinned: true, Muted: true})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := env.svc.Handle(ctx, &logic.Request{UID: "alice", Body: body})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	if resp != nil {
		t.Errorf("成功响应应为空 body，实际 %T", resp)
	}
	conv := env.store.conv("alice", cid)
	if conv.Pinned != 1 || conv.Muted != 1 {
		t.Errorf("设置未生效: %+v", conv)
	}
}

func TestPublishAsyncNilGuardsAndContext(t *testing.T) {
	env := newTestEnv(t, true)
	// 取消的 ctx 不应阻止推送（使用 WithoutCancel）。
	cctx, cancel := context.WithCancel(context.Background())
	cancel()
	ev := &eventv1.Event{Type: eventv1.EventType_EVENT_CONVERSATION_SETTINGS, Cid: "c"}
	env.svc.publishAsync(cctx, "alice", ev)
	waitFor(t, 2*time.Second, "取消 ctx 下仍推送", func() bool {
		return len(env.pub.snapshot()) == 1 && env.kafka.count() == 1
	})
	// nil 安全。
	var nilSvc *Service
	nilSvc.publishAsync(context.Background(), "alice", ev)
	env.svc.publishAsync(context.Background(), "alice", nil)
	if len(env.pub.snapshot()) != 1 || env.kafka.count() != 1 {
		t.Error("nil 输入不应推送")
	}
}

func TestHelpers(t *testing.T) {
	if wrapInternal(nil) != nil {
		t.Error("wrapInternal(nil) 应为 nil")
	}
	sentinel := errs.ErrConvNotFound
	if got := wrapInternal(sentinel); got != sentinel {
		t.Errorf("已有 *errs.Error 应原样返回: %v", got)
	}
	if got := wrapInternal(context.DeadlineExceeded); !errors.Is(got, context.DeadlineExceeded) {
		t.Errorf("ctx 错误应保留: %v", got)
	}
	if !errs.IsCode(wrapInternal(errors.New("boom")), commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Error("普通错误应转为 10001")
	}
	if hasControl("abc") || !hasControl("\x00") || !hasControl("\x7f") {
		t.Error("hasControl 行为错误")
	}
}
