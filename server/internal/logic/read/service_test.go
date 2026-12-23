package read

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/internal/logic/channeltype"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

var testNow = time.UnixMilli(1_700_000_000_500)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type memberKey struct{ cid, uid string }
type convKey struct{ uid, cid string }
type readMsgKey struct {
	cid string
	seq uint64
}

type fakeStore struct {
	mu       sync.Mutex
	channels map[string]*sqlcgen.Channel
	members  map[memberKey]*sqlcgen.ChannelMember
	convs    map[convKey]*sqlcgen.UserConversation

	getChannelErr error
	getConvErr    error
	getMemberErr  error

	markErr    error
	markFn     func(ctx context.Context, in MarkReadInput) (*MarkReadResult, error)
	markCalls  []MarkReadInput
	userSeqs   map[string]uint64
	messages   map[readMsgKey]*sqlcgen.Message
	readersErr error
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		channels: make(map[string]*sqlcgen.Channel),
		members:  make(map[memberKey]*sqlcgen.ChannelMember),
		convs:    make(map[convKey]*sqlcgen.UserConversation),
		userSeqs: make(map[string]uint64),
		messages: make(map[readMsgKey]*sqlcgen.Message),
	}
}

func (f *fakeStore) addChannel(cid string, typ channelv1.ConvType, maxSeq, msgCount uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.channels[cid] = &sqlcgen.Channel{Cid: cid, Type: int8(typ), MaxSeq: maxSeq, MsgCount: msgCount, Status: 1}
}

func (f *fakeStore) addConv(uid, cid string, typ channelv1.ConvType, readSeq, readMsgIndex, leftSeq uint64) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.convs[convKey{uid, cid}] = &sqlcgen.UserConversation{
		Uid: uid, Cid: cid, ConvType: int8(typ), ReadSeq: readSeq, ReadMsgIndex: readMsgIndex,
		JoinedSeq: 1, LeftSeq: leftSeq, UpdatedAt: 100,
	}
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

func (f *fakeStore) MessageBySeq(_ context.Context, cid string, seq uint64) (*sqlcgen.Message, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	m := f.messages[readMsgKey{cid, seq}]
	if m == nil {
		return nil, nil
	}
	cp := *m
	return &cp, nil
}

func (f *fakeStore) CountConversationReaders(_ context.Context, cid string, seq uint64) (int64, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.readersErr != nil {
		return 0, f.readersErr
	}
	var count int64
	for _, conv := range f.convs {
		if conv.Cid == cid && conv.LeftSeq == 0 && conv.ReadSeq >= seq {
			count++
		}
	}
	return count, nil
}

func (f *fakeStore) ListConversationReaders(_ context.Context, cid string, seq uint64, limit int) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.readersErr != nil {
		return nil, f.readersErr
	}
	var uids []string
	for _, conv := range f.convs {
		if conv.Cid == cid && conv.LeftSeq == 0 && conv.ReadSeq >= seq {
			uids = append(uids, conv.Uid)
		}
	}
	sort.Strings(uids)
	if limit >= 0 && len(uids) > limit {
		uids = uids[:limit]
	}
	return uids, nil
}

func (f *fakeStore) MarkRead(ctx context.Context, in MarkReadInput) (*MarkReadResult, error) {
	f.mu.Lock()
	f.markCalls = append(f.markCalls, in)
	fn := f.markFn
	err := f.markErr
	f.mu.Unlock()
	if err != nil {
		return nil, err
	}
	if fn != nil {
		return fn(ctx, in)
	}

	f.mu.Lock()
	defer f.mu.Unlock()
	ch := f.channels[in.CID]
	conv := f.convs[convKey{in.UID, in.CID}]
	if ch == nil {
		return &MarkReadResult{}, nil
	}
	convType := channelv1.ConvType(ch.Type)
	if conv == nil || conv.LeftSeq > 0 {
		res := &MarkReadResult{ConvType: convType}
		if conv != nil {
			res.ReadSeq, res.ReadMsgIndex = conv.ReadSeq, conv.ReadMsgIndex
		}
		return res, nil
	}
	target := in.Seq
	if target > ch.MaxSeq {
		target = ch.MaxSeq
	}
	if target == 0 || target < conv.ReadSeq {
		return &MarkReadResult{ConvType: convType, ReadSeq: conv.ReadSeq, ReadMsgIndex: conv.ReadMsgIndex}, nil
	}
	msgIndex := target
	if msgIndex > ch.MsgCount {
		msgIndex = ch.MsgCount
	}
	if msgIndex < conv.ReadMsgIndex {
		msgIndex = conv.ReadMsgIndex
	}
	if target == conv.ReadSeq && msgIndex <= conv.ReadMsgIndex {
		return &MarkReadResult{ConvType: convType, ReadSeq: conv.ReadSeq, ReadMsgIndex: conv.ReadMsgIndex}, nil
	}
	conv.ReadSeq = target
	conv.ReadMsgIndex = msgIndex
	conv.UpdatedAt = in.Now
	f.userSeqs[in.UID]++
	seq := f.userSeqs[in.UID]
	ev := &eventv1.Event{
		Type:        eventv1.EventType_EVENT_CONVERSATION_READ,
		Cid:         in.CID,
		UserSeq:     seq,
		OperatorUid: in.UID,
		CreatedAt:   in.Now,
		Payload: &eventv1.Event_ConversationRead{ConversationRead: &eventv1.ConversationRead{
			Cid: in.CID, ReadSeq: target, ReadMsgIndex: msgIndex,
		}},
	}
	return &MarkReadResult{
		Applied: true, ConvType: convType, ReadSeq: target, ReadMsgIndex: msgIndex, Event: ev,
	}, nil
}

type fakePending struct {
	mu         sync.Mutex
	data       map[string]map[string]uint64
	mergeCalls int
	lastSeq    uint64
	mergeErr   error
	getErr     error
	delErr     error
	getCalls   int
	delCalls   int
	lastDelSeq uint64
}

func newFakePending() *fakePending {
	return &fakePending{data: make(map[string]map[string]uint64)}
}

func (p *fakePending) Merge(_ context.Context, uid, cid string, seq uint64) (uint64, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.mergeCalls++
	p.lastSeq = seq
	if p.mergeErr != nil {
		return 0, p.mergeErr
	}
	m := p.data[uid]
	if m == nil {
		m = make(map[string]uint64)
		p.data[uid] = m
	}
	if seq > m[cid] {
		m[cid] = seq
	}
	return m[cid], nil
}

func (p *fakePending) Get(_ context.Context, uid, cid string) (uint64, bool, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.getCalls++
	if p.getErr != nil {
		return 0, false, p.getErr
	}
	m := p.data[uid]
	if m == nil {
		return 0, false, nil
	}
	v, ok := m[cid]
	return v, ok, nil
}

func (p *fakePending) CompareAndDelete(_ context.Context, uid, cid string, seq uint64) error {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.delCalls++
	p.lastDelSeq = seq
	if p.delErr != nil {
		return p.delErr
	}
	m := p.data[uid]
	if m != nil && m[cid] == seq {
		delete(m, cid)
	}
	return nil
}

func (p *fakePending) value(uid, cid string) (uint64, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	m := p.data[uid]
	if m == nil {
		return 0, false
	}
	v, ok := m[cid]
	return v, ok
}

func (p *fakePending) set(uid, cid string, seq uint64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.data[uid] == nil {
		p.data[uid] = make(map[string]uint64)
	}
	p.data[uid][cid] = seq
}

func (p *fakePending) mergeCount() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.mergeCalls
}

type fakeTypes struct {
	readReceipts      bool
	missing           bool
	fullPushThreshold uint32
}

func (f fakeTypes) ByConvType(ct channelv1.ConvType) (channeltype.Type, bool) {
	if f.missing {
		return channeltype.Type{}, false
	}
	return channeltype.Type{Name: "t", ConvType: ct, Enabled: true, ReadReceipts: f.readReceipts, FullPushThreshold: f.fullPushThreshold}, true
}

type pubCall struct {
	recipients []string
	event      *eventv1.Event
}

type fakePublisher struct {
	mu    sync.Mutex
	calls []pubCall
	ch    chan pubCall
	err   error
}

func (p *fakePublisher) PublishEvent(_ context.Context, recipients []string, event *eventv1.Event) error {
	cp := pubCall{recipients: append([]string(nil), recipients...), event: event}
	p.mu.Lock()
	p.calls = append(p.calls, cp)
	p.mu.Unlock()
	if p.ch != nil {
		select {
		case p.ch <- cp:
		default:
		}
	}
	return p.err
}

func (p *fakePublisher) snapshot() []pubCall {
	p.mu.Lock()
	defer p.mu.Unlock()
	out := make([]pubCall, len(p.calls))
	copy(out, p.calls)
	return out
}

func (p *fakePublisher) count() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.calls)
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
	store   *fakeStore
	pending *fakePending
	types   fakeTypes
	pub     *fakePublisher
	kafka   *fakeUserProducer
	svc     *Service
}

func newTestEnv(t *testing.T, window time.Duration, mutate func(*testEnv)) *testEnv {
	t.Helper()
	env := &testEnv{
		store:   newFakeStore(),
		pending: newFakePending(),
		types:   fakeTypes{readReceipts: true},
		pub:     &fakePublisher{},
		kafka:   &fakeUserProducer{},
	}
	if mutate != nil {
		mutate(env)
	}
	var pub EventPublisher
	if env.pub != nil {
		pub = env.pub
	}
	svc, err := New(Options{
		Store:     env.store,
		Pending:   env.pending,
		Types:     env.types,
		Publisher: pub,
		Kafka:     env.kafka,
		Logger:    discardLogger(),
		Clock:     func() time.Time { return testNow },
		Window:    window,
	})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	env.svc = svc
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer cancel()
		_ = svc.Close(ctx)
	})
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

func (e *testEnv) seedSingle(cid, a, b string, maxSeq, msgCount uint64) {
	e.store.addChannel(cid, channelv1.ConvType_CONV_TYPE_SINGLE, maxSeq, msgCount)
	e.store.addConv(a, cid, channelv1.ConvType_CONV_TYPE_SINGLE, 0, 0, 0)
	e.store.addConv(b, cid, channelv1.ConvType_CONV_TYPE_SINGLE, 0, 0, 0)
}

func (e *testEnv) seedGroup(cid string, members []string, maxSeq, msgCount uint64) {
	e.store.addChannel(cid, channelv1.ConvType_CONV_TYPE_GROUP, maxSeq, msgCount)
	for _, m := range members {
		e.store.addConv(m, cid, channelv1.ConvType_CONV_TYPE_GROUP, 0, 0, 0)
		e.store.addMember(cid, m)
	}
}

func TestNewErrorsAndDefaults(t *testing.T) {
	st := newFakeStore()
	pend := newFakePending()
	if _, err := New(Options{Pending: pend, Types: fakeTypes{}}); err == nil {
		t.Error("nil Store 应报错")
	}
	if _, err := New(Options{Store: st, Types: fakeTypes{}}); err == nil {
		t.Error("nil Pending 应报错")
	}
	if _, err := New(Options{Store: st, Pending: pend}); err == nil {
		t.Error("nil Types 应报错")
	}
	svc, err := New(Options{Store: st, Pending: pend, Types: fakeTypes{}})
	if err != nil {
		t.Fatal(err)
	}
	if svc.window != DefaultWindow || svc.log == nil || svc.clock == nil {
		t.Errorf("默认配置不正确: window=%v", svc.window)
	}
	if svc.now().IsZero() {
		t.Error("默认时钟未设置")
	}
	if err := svc.Close(context.Background()); err != nil {
		t.Errorf("Close: %v", err)
	}
	// 重复 Close 幂等。
	if err := svc.Close(context.Background()); err != nil {
		t.Errorf("重复 Close: %v", err)
	}
	var nilSvc *Service
	if err := nilSvc.Close(context.Background()); err != nil {
		t.Errorf("nil Close: %v", err)
	}
	if _, err := nilSvc.MarkRead(context.Background(), "u", &messagev1.MarkReadReq{Cid: "c", Seq: 1}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Errorf("nil Service MarkRead err = %v", err)
	}
}

func TestMarkReadParamValidation(t *testing.T) {
	env := newTestEnv(t, time.Hour, nil)
	env.seedSingle("s:alice:bob", "alice", "bob", 10, 3)
	ctx := context.Background()
	cases := []struct {
		name string
		uid  string
		req  *messagev1.MarkReadReq
	}{
		{"nil req", "alice", nil},
		{"empty uid", "", &messagev1.MarkReadReq{Cid: "s:alice:bob", Seq: 1}},
		{"empty cid", "alice", &messagev1.MarkReadReq{Cid: "", Seq: 1}},
		{"long cid", "alice", &messagev1.MarkReadReq{Cid: strings.Repeat("a", maxCIDLen+1), Seq: 1}},
		{"control cid", "alice", &messagev1.MarkReadReq{Cid: "s:a\x01b", Seq: 1}},
		{"zero seq", "alice", &messagev1.MarkReadReq{Cid: "s:alice:bob", Seq: 0}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := env.svc.MarkRead(ctx, tc.uid, tc.req)
			if !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
				t.Errorf("err = %v，期望 10002", err)
			}
		})
	}
	if env.pending.mergeCount() != 0 {
		t.Error("参数错误不应合并待写已读")
	}
}

func TestMarkReadMembershipErrors(t *testing.T) {
	ctx := context.Background()
	boom := errors.New("db down")

	t.Run("会话不存在", func(t *testing.T) {
		env := newTestEnv(t, time.Hour, nil)
		_, err := env.svc.MarkRead(ctx, "alice", &messagev1.MarkReadReq{Cid: "s:alice:bob", Seq: 1})
		if !errs.IsCode(err, commonv1.Code_CODE_CONV_NOT_FOUND) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("GetChannel 出错", func(t *testing.T) {
		env := newTestEnv(t, time.Hour, nil)
		env.store.getChannelErr = boom
		_, err := env.svc.MarkRead(ctx, "alice", &messagev1.MarkReadReq{Cid: "s:alice:bob", Seq: 1})
		if !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) || !errors.Is(err, boom) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("没有 user_conversations 行", func(t *testing.T) {
		env := newTestEnv(t, time.Hour, nil)
		env.store.addChannel("s:alice:bob", channelv1.ConvType_CONV_TYPE_SINGLE, 10, 1)
		_, err := env.svc.MarkRead(ctx, "alice", &messagev1.MarkReadReq{Cid: "s:alice:bob", Seq: 1})
		if !errs.IsCode(err, commonv1.Code_CODE_NOT_MEMBER) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("GetUserConversation 出错", func(t *testing.T) {
		env := newTestEnv(t, time.Hour, nil)
		env.seedSingle("s:alice:bob", "alice", "bob", 10, 1)
		env.store.getConvErr = boom
		_, err := env.svc.MarkRead(ctx, "alice", &messagev1.MarkReadReq{Cid: "s:alice:bob", Seq: 1})
		if !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("已退出会话", func(t *testing.T) {
		env := newTestEnv(t, time.Hour, nil)
		env.seedSingle("s:alice:bob", "alice", "bob", 10, 1)
		env.store.addConv("alice", "s:alice:bob", channelv1.ConvType_CONV_TYPE_SINGLE, 0, 0, 5)
		_, err := env.svc.MarkRead(ctx, "alice", &messagev1.MarkReadReq{Cid: "s:alice:bob", Seq: 1})
		if !errs.IsCode(err, commonv1.Code_CODE_NOT_MEMBER) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("单聊非成员", func(t *testing.T) {
		env := newTestEnv(t, time.Hour, nil)
		env.seedSingle("s:alice:bob", "alice", "bob", 10, 1)
		env.store.addConv("carol", "s:alice:bob", channelv1.ConvType_CONV_TYPE_SINGLE, 0, 0, 0)
		_, err := env.svc.MarkRead(ctx, "carol", &messagev1.MarkReadReq{Cid: "s:alice:bob", Seq: 1})
		if !errs.IsCode(err, commonv1.Code_CODE_NOT_MEMBER) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("群非成员", func(t *testing.T) {
		env := newTestEnv(t, time.Hour, nil)
		env.seedGroup("g:1", []string{"alice"}, 10, 1)
		env.store.addConv("bob", "g:1", channelv1.ConvType_CONV_TYPE_GROUP, 0, 0, 0)
		_, err := env.svc.MarkRead(ctx, "bob", &messagev1.MarkReadReq{Cid: "g:1", Seq: 1})
		if !errs.IsCode(err, commonv1.Code_CODE_NOT_MEMBER) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("群成员查询出错", func(t *testing.T) {
		env := newTestEnv(t, time.Hour, nil)
		env.seedGroup("g:1", []string{"alice"}, 10, 1)
		env.store.getMemberErr = boom
		_, err := env.svc.MarkRead(ctx, "alice", &messagev1.MarkReadReq{Cid: "g:1", Seq: 1})
		if !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("系统会话非本人", func(t *testing.T) {
		env := newTestEnv(t, time.Hour, nil)
		env.store.addChannel("n:alice", channelv1.ConvType_CONV_TYPE_SYSTEM, 10, 1)
		env.store.addConv("bob", "n:alice", channelv1.ConvType_CONV_TYPE_SYSTEM, 0, 0, 0)
		_, err := env.svc.MarkRead(ctx, "bob", &messagev1.MarkReadReq{Cid: "n:alice", Seq: 1})
		if !errs.IsCode(err, commonv1.Code_CODE_NOT_MEMBER) {
			t.Errorf("err = %v", err)
		}
	})
	t.Run("未知会话类型", func(t *testing.T) {
		env := newTestEnv(t, time.Hour, nil)
		env.store.addChannel("x:1", channelv1.ConvType(3), 10, 1)
		env.store.addConv("alice", "x:1", channelv1.ConvType(3), 0, 0, 0)
		_, err := env.svc.MarkRead(ctx, "alice", &messagev1.MarkReadReq{Cid: "x:1", Seq: 1})
		if !errs.IsCode(err, commonv1.Code_CODE_NOT_MEMBER) {
			t.Errorf("err = %v", err)
		}
	})
}

func TestMarkReadSingleMergeFlushAndEvents(t *testing.T) {
	env := newTestEnv(t, 15*time.Millisecond, nil)
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob", 10, 3)
	env.store.addConv("alice", cid, channelv1.ConvType_CONV_TYPE_SINGLE, 2, 0, 0)
	ctx := context.Background()

	resp, err := env.svc.MarkRead(ctx, "alice", &messagev1.MarkReadReq{Cid: cid, Seq: 5})
	if err != nil {
		t.Fatalf("MarkRead: %v", err)
	}
	if resp.Cid != cid || resp.ReadSeq != 5 {
		t.Errorf("resp = %+v", resp)
	}
	if env.pending.mergeCount() != 1 || env.pending.lastSeq != 5 {
		t.Errorf("mergeCalls=%d lastSeq=%d", env.pending.mergeCount(), env.pending.lastSeq)
	}
	// 还没到窗口不应落库。
	if len(env.store.markCalls) != 0 {
		t.Errorf("窗口前不应落库: %v", env.store.markCalls)
	}

	waitFor(t, 2*time.Second, "已读落库", func() bool {
		env.store.mu.Lock()
		defer env.store.mu.Unlock()
		return len(env.store.markCalls) == 1
	})
	env.store.mu.Lock()
	call := env.store.markCalls[0]
	conv := *env.store.convs[convKey{"alice", cid}]
	env.store.mu.Unlock()
	if call.UID != "alice" || call.CID != cid || call.Seq != 5 || call.Now != testNow.UnixMilli() {
		t.Errorf("MarkRead 输入 = %+v", call)
	}
	if conv.ReadSeq != 5 || conv.ReadMsgIndex != 3 || conv.UpdatedAt != testNow.UnixMilli() {
		t.Errorf("会话已读状态 = %+v", conv)
	}
	if _, ok := env.pending.value("alice", cid); ok {
		t.Error("落库后应清理待写已读")
	}

	// 推送 conversation.read 给本人、peer.read 给对方。
	waitFor(t, 2*time.Second, "事件推送", func() bool { return env.pub.count() >= 2 })
	calls := env.pub.snapshot()
	var convEv, peerEv *pubCall
	for i := range calls {
		switch calls[i].event.GetType() {
		case eventv1.EventType_EVENT_CONVERSATION_READ:
			convEv = &calls[i]
		case eventv1.EventType_EVENT_PEER_READ:
			peerEv = &calls[i]
		}
	}
	if convEv == nil {
		t.Fatal("缺少 conversation.read 推送")
	}
	if len(convEv.recipients) != 1 || convEv.recipients[0] != "alice" {
		t.Errorf("conversation.read 接收者 = %v", convEv.recipients)
	}
	ev := convEv.event
	if ev.Cid != cid || ev.UserSeq != 1 || ev.OperatorUid != "alice" || ev.CreatedAt != testNow.UnixMilli() {
		t.Errorf("conversation.read 事件 = %+v", ev)
	}
	cr := ev.GetConversationRead()
	if cr == nil || cr.Cid != cid || cr.ReadSeq != 5 || cr.ReadMsgIndex != 3 {
		t.Errorf("conversation.read 载荷 = %+v", cr)
	}
	if peerEv == nil {
		t.Fatal("缺少 peer.read 推送")
	}
	if len(peerEv.recipients) != 1 || peerEv.recipients[0] != "bob" {
		t.Errorf("peer.read 接收者 = %v", peerEv.recipients)
	}
	pe := peerEv.event
	if pe.Cid != cid || pe.OperatorUid != "alice" || pe.UserSeq != 0 || pe.ChannelSeq != 0 {
		t.Errorf("peer.read 事件 = %+v", pe)
	}
	pr := pe.GetPeerRead()
	if pr == nil || pr.Cid != cid || pr.Uid != "alice" || pr.ReadSeq != 5 {
		t.Errorf("peer.read 载荷 = %+v", pr)
	}
	// 同一份 conversation.read 事件写入 Kafka im.user.events（key=uid）。
	waitFor(t, 2*time.Second, "Kafka 用户事件", func() bool { return env.kafka.count() >= 1 })
	kc := env.kafka.snapshot()[0]
	if kc.uid != "alice" || !proto.Equal(kc.event, convEv.event) {
		t.Errorf("Kafka 用户事件 = uid:%q event:%v, want %v", kc.uid, kc.event, convEv.event)
	}
}

func TestMarkReadClampsSeq(t *testing.T) {
	env := newTestEnv(t, time.Hour, nil)
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob", 10, 3)
	ctx := context.Background()

	resp, err := env.svc.MarkRead(ctx, "alice", &messagev1.MarkReadReq{Cid: cid, Seq: 99})
	if err != nil {
		t.Fatal(err)
	}
	if resp.ReadSeq != 10 || env.pending.lastSeq != 10 {
		t.Errorf("seq 未钳制到 max_seq: resp=%d merged=%d", resp.ReadSeq, env.pending.lastSeq)
	}
}

func TestMarkReadClampToZeroSkipsMerge(t *testing.T) {
	env := newTestEnv(t, time.Hour, nil)
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob", 0, 0)
	resp, err := env.svc.MarkRead(context.Background(), "alice", &messagev1.MarkReadReq{Cid: cid, Seq: 5})
	if err != nil || resp.ReadSeq != 0 {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
	if env.pending.mergeCount() != 0 {
		t.Error("钳制为 0 时不应合并")
	}
}

func TestMarkReadBelowPersistedNoFlush(t *testing.T) {
	env := newTestEnv(t, 10*time.Millisecond, nil)
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob", 10, 3)
	env.store.addConv("alice", cid, channelv1.ConvType_CONV_TYPE_SINGLE, 7, 3, 0)

	resp, err := env.svc.MarkRead(context.Background(), "alice", &messagev1.MarkReadReq{Cid: cid, Seq: 3})
	if err != nil || resp.ReadSeq != 7 {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
	time.Sleep(50 * time.Millisecond)
	env.store.mu.Lock()
	n := len(env.store.markCalls)
	env.store.mu.Unlock()
	if n != 0 {
		t.Errorf("已读位置未前进不应落库，调用 %d 次", n)
	}
}

func TestMarkReadSameSeqAdvancesMsgIndex(t *testing.T) {
	env := newTestEnv(t, 10*time.Millisecond, nil)
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob", 1, 1)
	env.store.addConv("alice", cid, channelv1.ConvType_CONV_TYPE_SINGLE, 1, 0, 0)

	resp, err := env.svc.MarkRead(context.Background(), "alice", &messagev1.MarkReadReq{Cid: cid, Seq: 1})
	if err != nil || resp.ReadSeq != 1 {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
	waitFor(t, 2*time.Second, "同 seq 的 msg_index 落库", func() bool {
		env.store.mu.Lock()
		defer env.store.mu.Unlock()
		conv := env.store.convs[convKey{"alice", cid}]
		return len(env.store.markCalls) == 1 && conv.ReadSeq == 1 && conv.ReadMsgIndex == 1
	})
	waitFor(t, 2*time.Second, "本人与对方已读事件", func() bool { return env.pub.count() == 2 })
}

func TestMarkReadUsesHigherPending(t *testing.T) {
	env := newTestEnv(t, 10*time.Millisecond, nil)
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob", 20, 5)
	env.store.addConv("alice", cid, channelv1.ConvType_CONV_TYPE_SINGLE, 5, 2, 0)
	env.pending.set("alice", cid, 9)

	resp, err := env.svc.MarkRead(context.Background(), "alice", &messagev1.MarkReadReq{Cid: cid, Seq: 7})
	if err != nil || resp.ReadSeq != 9 {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
	waitFor(t, 2*time.Second, "待写高值落库", func() bool {
		env.store.mu.Lock()
		defer env.store.mu.Unlock()
		return len(env.store.markCalls) == 1 && env.store.markCalls[0].Seq == 9
	})
}

func TestMarkReadGroupOnlyOwnConversationRead(t *testing.T) {
	env := newTestEnv(t, 10*time.Millisecond, nil)
	cid := "g:1"
	env.seedGroup(cid, []string{"alice", "bob"}, 10, 3)

	if _, err := env.svc.MarkRead(context.Background(), "alice", &messagev1.MarkReadReq{Cid: cid, Seq: 6}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 2*time.Second, "推送 conversation.read", func() bool { return env.pub.count() >= 1 })
	time.Sleep(30 * time.Millisecond)
	calls := env.pub.snapshot()
	if len(calls) != 1 {
		t.Fatalf("群聊应只推 conversation.read，实际 %d 条", len(calls))
	}
	if calls[0].event.GetType() != eventv1.EventType_EVENT_CONVERSATION_READ ||
		len(calls[0].recipients) != 1 || calls[0].recipients[0] != "alice" {
		t.Errorf("推送 = %+v", calls[0])
	}
	if calls[0].event.GetConversationRead().GetReadSeq() != 6 {
		t.Errorf("read_seq = %d", calls[0].event.GetConversationRead().GetReadSeq())
	}
}

func TestMarkReadReadReceiptsDisabled(t *testing.T) {
	env := newTestEnv(t, 10*time.Millisecond, func(e *testEnv) {
		e.types = fakeTypes{readReceipts: false}
	})
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob", 10, 3)

	if _, err := env.svc.MarkRead(context.Background(), "alice", &messagev1.MarkReadReq{Cid: cid, Seq: 4}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 2*time.Second, "推送 conversation.read", func() bool { return env.pub.count() >= 1 })
	time.Sleep(30 * time.Millisecond)
	calls := env.pub.snapshot()
	if len(calls) != 1 || calls[0].event.GetType() != eventv1.EventType_EVENT_CONVERSATION_READ {
		t.Fatalf("关闭已读回执后不应推 peer.read: %+v", calls)
	}
}

func TestMarkReadMergeErrorFallbackDirect(t *testing.T) {
	env := newTestEnv(t, time.Hour, nil)
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob", 10, 3)
	env.store.addConv("alice", cid, channelv1.ConvType_CONV_TYPE_SINGLE, 1, 0, 0)
	env.pending.mergeErr = errors.New("redis down")

	resp, err := env.svc.MarkRead(context.Background(), "alice", &messagev1.MarkReadReq{Cid: cid, Seq: 5})
	if err != nil || resp.ReadSeq != 5 {
		t.Fatalf("resp=%+v err=%v", resp, err)
	}
	env.store.mu.Lock()
	calls := append([]MarkReadInput(nil), env.store.markCalls...)
	conv := *env.store.convs[convKey{"alice", cid}]
	env.store.mu.Unlock()
	if len(calls) != 1 || calls[0].Seq != 5 {
		t.Fatalf("应退回同步落库: %+v", calls)
	}
	if conv.ReadSeq != 5 {
		t.Errorf("conv.ReadSeq = %d", conv.ReadSeq)
	}
	waitFor(t, 2*time.Second, "退回路径也推送", func() bool { return env.pub.count() >= 2 })
}

func TestMarkReadFallbackStoreError(t *testing.T) {
	env := newTestEnv(t, time.Hour, nil)
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob", 10, 3)
	env.pending.mergeErr = errors.New("redis down")
	env.store.markErr = errors.New("mysql down")

	_, err := env.svc.MarkRead(context.Background(), "alice", &messagev1.MarkReadReq{Cid: cid, Seq: 5})
	if !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Errorf("err = %v", err)
	}
	// 请求 ctx 取消应保留为 context 错误，便于上层映射超时。
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	env.store.markErr = ctx.Err()
	_, err = env.svc.MarkRead(ctx, "alice", &messagev1.MarkReadReq{Cid: cid, Seq: 5})
	if !errors.Is(err, context.Canceled) {
		t.Errorf("取消错误 = %v", err)
	}
}

func TestFlushRetryAfterStoreError(t *testing.T) {
	env := newTestEnv(t, 10*time.Millisecond, nil)
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob", 10, 3)

	var mu sync.Mutex
	attempts := 0
	failed := make(chan struct{}, 1)
	env.store.markFn = func(_ context.Context, in MarkReadInput) (*MarkReadResult, error) {
		mu.Lock()
		attempts++
		n := attempts
		mu.Unlock()
		if n == 1 {
			failed <- struct{}{}
			return nil, errors.New("mysql transient")
		}
		return &MarkReadResult{
			Applied: true, ConvType: channelv1.ConvType_CONV_TYPE_SINGLE,
			ReadSeq: in.Seq, ReadMsgIndex: 2,
			Event: &eventv1.Event{
				Type: eventv1.EventType_EVENT_CONVERSATION_READ, Cid: in.CID, UserSeq: 1,
				OperatorUid: in.UID, CreatedAt: in.Now,
				Payload: &eventv1.Event_ConversationRead{ConversationRead: &eventv1.ConversationRead{
					Cid: in.CID, ReadSeq: in.Seq, ReadMsgIndex: 2,
				}},
			},
		}, nil
	}

	if _, err := env.svc.MarkRead(context.Background(), "alice", &messagev1.MarkReadReq{Cid: cid, Seq: 5}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-failed:
	case <-time.After(2 * time.Second):
		t.Fatal("首次落库未发生")
	}
	// 首次失败后 pending 保留并重试成功。
	waitFor(t, 2*time.Second, "第二次落库成功", func() bool {
		mu.Lock()
		defer mu.Unlock()
		return attempts >= 2
	})
	waitFor(t, 2*time.Second, "重试成功后清理 pending 并推送", func() bool {
		_, ok := env.pending.value("alice", cid)
		return !ok && env.pub.count() >= 1
	})
}

func TestFlushPendingDirectBranches(t *testing.T) {
	env := newTestEnv(t, time.Hour, nil)
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob", 10, 3)
	ctx := context.Background()

	// 没有待写值：不落库。
	if err := env.svc.flushPending(ctx, "alice", cid); err != nil {
		t.Errorf("无 pending flush: %v", err)
	}
	if len(env.store.markCalls) != 0 {
		t.Error("无 pending 不应落库")
	}

	// Get 出错。
	env.pending.getErr = errors.New("redis down")
	if err := env.svc.flushPending(ctx, "alice", cid); err == nil {
		t.Error("Get 出错应返回错误")
	}
	env.pending.getErr = nil

	// Store 出错：pending 保留。
	env.pending.set("alice", cid, 4)
	env.store.markErr = errors.New("mysql down")
	if err := env.svc.flushPending(ctx, "alice", cid); err == nil {
		t.Error("Store 出错应返回错误")
	}
	if v, ok := env.pending.value("alice", cid); !ok || v != 4 {
		t.Errorf("落库失败不应清理 pending: %v %d", ok, v)
	}
	env.store.markErr = nil

	// CompareAndDelete 出错：已落库仍返回成功并推送，只记日志。
	done := make(chan struct{})
	env.store.markFn = func(_ context.Context, in MarkReadInput) (*MarkReadResult, error) {
		close(done)
		return &MarkReadResult{
			Applied: true, ConvType: channelv1.ConvType_CONV_TYPE_SINGLE, ReadSeq: in.Seq,
			Event: &eventv1.Event{
				Type: eventv1.EventType_EVENT_CONVERSATION_READ, Cid: in.CID,
				Payload: &eventv1.Event_ConversationRead{ConversationRead: &eventv1.ConversationRead{
					Cid: in.CID, ReadSeq: in.Seq,
				}},
			},
		}, nil
	}
	env.pending.delErr = errors.New("redis del down")
	if err := env.svc.flushPending(ctx, "alice", cid); err != nil {
		t.Errorf("CompareAndDelete 出错不应导致 flush 失败: %v", err)
	}
	<-done
	waitFor(t, 2*time.Second, "del 出错仍推送", func() bool { return env.pub.count() >= 1 })
}

func TestFlushAppliedFalseNoPublish(t *testing.T) {
	env := newTestEnv(t, time.Hour, nil)
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob", 10, 3)
	env.pending.set("alice", cid, 5)
	// fakeStore 默认：conv.ReadSeq=0，Seq=5 会 applied；改为预设当前已读更大。
	env.store.addConv("alice", cid, channelv1.ConvType_CONV_TYPE_SINGLE, 8, 3, 0)
	if err := env.svc.flushPending(context.Background(), "alice", cid); err != nil {
		t.Fatal(err)
	}
	if _, ok := env.pending.value("alice", cid); ok {
		t.Error("无变化也应清理 pending")
	}
	if env.pub.count() != 0 {
		t.Error("未推进已读不应推送事件")
	}
}

func TestMarkReadDuringFlushSchedulesNextWindow(t *testing.T) {
	env := newTestEnv(t, 10*time.Millisecond, nil)
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob", 20, 5)

	started := make(chan MarkReadInput, 1)
	release := make(chan struct{})
	var once sync.Once
	env.store.markFn = func(_ context.Context, in MarkReadInput) (*MarkReadResult, error) {
		once.Do(func() {
			started <- in
			<-release
		})
		return &MarkReadResult{
			Applied: true, ConvType: channelv1.ConvType_CONV_TYPE_SINGLE, ReadSeq: in.Seq,
			Event: &eventv1.Event{
				Type: eventv1.EventType_EVENT_CONVERSATION_READ, Cid: in.CID, UserSeq: in.Seq,
				Payload: &eventv1.Event_ConversationRead{ConversationRead: &eventv1.ConversationRead{
					Cid: in.CID, ReadSeq: in.Seq,
				}},
			},
		}, nil
	}

	if _, err := env.svc.MarkRead(context.Background(), "alice", &messagev1.MarkReadReq{Cid: cid, Seq: 5}); err != nil {
		t.Fatal(err)
	}
	var first MarkReadInput
	select {
	case first = <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("首次 flush 未启动")
	}
	if first.Seq != 5 {
		t.Fatalf("首次 flush seq = %d", first.Seq)
	}
	// 首次落库进行中，再次上报更大的已读位置：应保留新值并安排下一窗口。
	resp, err := env.svc.MarkRead(context.Background(), "alice", &messagev1.MarkReadReq{Cid: cid, Seq: 8})
	if err != nil || resp.ReadSeq != 8 {
		t.Fatalf("第二次 MarkRead resp=%+v err=%v", resp, err)
	}
	close(release)

	waitFor(t, 2*time.Second, "新值在下一窗口落库", func() bool {
		env.store.mu.Lock()
		defer env.store.mu.Unlock()
		if len(env.store.markCalls) == 0 {
			return false
		}
		last := env.store.markCalls[len(env.store.markCalls)-1]
		return len(env.store.markCalls) >= 2 && last.Seq == 8
	})
	waitFor(t, 2*time.Second, "pending 清理", func() bool {
		_, ok := env.pending.value("alice", cid)
		return !ok
	})
	env.store.mu.Lock()
	calls := append([]MarkReadInput(nil), env.store.markCalls...)
	env.store.mu.Unlock()
	if len(calls) != 2 || calls[0].Seq != 5 || calls[1].Seq != 8 {
		t.Errorf("落库序列 = %+v", calls)
	}
	if env.pending.delCalls != 2 || env.pending.lastDelSeq != 8 {
		t.Errorf("delCalls=%d lastDelSeq=%d", env.pending.delCalls, env.pending.lastDelSeq)
	}
}

func TestCloseFlushesPending(t *testing.T) {
	env := newTestEnv(t, time.Hour, nil)
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob", 10, 3)
	if _, err := env.svc.MarkRead(context.Background(), "alice", &messagev1.MarkReadReq{Cid: cid, Seq: 5}); err != nil {
		t.Fatal(err)
	}
	if err := env.svc.Close(context.Background()); err != nil {
		t.Fatalf("Close: %v", err)
	}
	env.store.mu.Lock()
	calls := append([]MarkReadInput(nil), env.store.markCalls...)
	conv := *env.store.convs[convKey{"alice", cid}]
	env.store.mu.Unlock()
	if len(calls) != 1 || calls[0].Seq != 5 || conv.ReadSeq != 5 {
		t.Errorf("Close 应同步刷盘: calls=%+v conv=%+v", calls, conv)
	}
	if _, ok := env.pending.value("alice", cid); ok {
		t.Error("Close 刷盘后应清理 pending")
	}
	// 关闭后新上报仍会校验并合并，但不再安排定时器（不会自动刷盘）。
	if _, err := env.svc.MarkRead(context.Background(), "alice", &messagev1.MarkReadReq{Cid: cid, Seq: 6}); err != nil {
		t.Errorf("关闭后 MarkRead: %v", err)
	}
}

func TestCloseReturnsFlushError(t *testing.T) {
	env := newTestEnv(t, time.Hour, nil)
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob", 10, 3)
	if _, err := env.svc.MarkRead(context.Background(), "alice", &messagev1.MarkReadReq{Cid: cid, Seq: 5}); err != nil {
		t.Fatal(err)
	}
	env.store.markErr = errors.New("mysql down")
	err := env.svc.Close(context.Background())
	if err == nil || !strings.Contains(err.Error(), "关闭时刷写已读") {
		t.Fatalf("Close err = %v", err)
	}
	// 再次 Close 幂等返回 nil。
	if err := env.svc.Close(context.Background()); err != nil {
		t.Errorf("重复 Close = %v", err)
	}
}

func TestCloseWaitsInflightAndSkipsNewPublish(t *testing.T) {
	env := newTestEnv(t, 10*time.Millisecond, nil)
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob", 10, 3)

	started := make(chan struct{}, 1)
	release := make(chan struct{})
	env.store.markFn = func(_ context.Context, in MarkReadInput) (*MarkReadResult, error) {
		select {
		case started <- struct{}{}:
		default:
		}
		<-release
		return &MarkReadResult{
			Applied: true, ConvType: channelv1.ConvType_CONV_TYPE_SINGLE, ReadSeq: in.Seq,
			Event: &eventv1.Event{
				Type: eventv1.EventType_EVENT_CONVERSATION_READ, Cid: in.CID,
			},
		}, nil
	}
	if _, err := env.svc.MarkRead(context.Background(), "alice", &messagev1.MarkReadReq{Cid: cid, Seq: 5}); err != nil {
		t.Fatal(err)
	}
	<-started
	closed := make(chan error, 1)
	go func() { closed <- env.svc.Close(context.Background()) }()
	select {
	case <-closed:
		close(release)
		t.Fatal("Close 不应在落库完成前返回")
	case <-time.After(20 * time.Millisecond):
	}
	close(release)
	select {
	case err := <-closed:
		if err != nil {
			t.Errorf("Close err = %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Close 未返回")
	}
	// 关闭后不发起新的推送（inflight 落库的结果因 closed 被跳过）。
	if env.pub.count() != 0 || env.kafka.count() != 0 {
		t.Errorf("关闭期间不应发起新推送: pub=%d kafka=%d", env.pub.count(), env.kafka.count())
	}
}

func TestMarkReadKafkaOnly(t *testing.T) {
	env := newTestEnv(t, 10*time.Millisecond, func(e *testEnv) { e.pub = nil })
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob", 10, 3)
	if _, err := env.svc.MarkRead(context.Background(), "alice", &messagev1.MarkReadReq{Cid: cid, Seq: 4}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 2*time.Second, "Kafka 用户事件", func() bool { return env.kafka.count() >= 1 })
	kc := env.kafka.snapshot()[0]
	if kc.uid != "alice" || kc.event.GetType() != eventv1.EventType_EVENT_CONVERSATION_READ ||
		kc.event.GetConversationRead().GetReadSeq() != 4 {
		t.Errorf("Kafka 事件 = %+v", kc)
	}
}

func TestMarkReadKafkaErrorStillFanout(t *testing.T) {
	env := newTestEnv(t, 10*time.Millisecond, nil)
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob", 10, 3)
	env.kafka.err = errors.New("kafka down")
	if _, err := env.svc.MarkRead(context.Background(), "alice", &messagev1.MarkReadReq{Cid: cid, Seq: 5}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, 2*time.Second, "Kafka 失败仍 fanout", func() bool {
		return env.kafka.count() >= 1 && env.pub.count() >= 2
	})
}

func TestHandleMarkRead(t *testing.T) {
	env := newTestEnv(t, time.Hour, nil)
	cid := "s:alice:bob"
	env.seedSingle(cid, "alice", "bob", 10, 3)

	body, err := proto.Marshal(&messagev1.MarkReadReq{Cid: cid, Seq: 4})
	if err != nil {
		t.Fatal(err)
	}
	resp, err := env.svc.Handle(context.Background(), &logic.Request{UID: "alice", Body: body})
	if err != nil {
		t.Fatalf("Handle: %v", err)
	}
	// 测试包内覆盖 Handler：返回已读回执。
	if _, ok := resp.(*messagev1.MarkReadResp); !ok {
		t.Errorf("resp 类型 = %T", resp)
	}

	if _, err := env.svc.Handle(context.Background(), nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Errorf("nil req err = %v", err)
	}
	if _, err := env.svc.Handle(context.Background(), &logic.Request{UID: "alice", Body: []byte("bad")}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Errorf("bad body err = %v", err)
	}
}

func TestBuildPeerReadBranches(t *testing.T) {
	env := newTestEnv(t, time.Hour, nil)
	res := &MarkReadResult{Applied: true, ConvType: channelv1.ConvType_CONV_TYPE_SINGLE, ReadSeq: 3,
		Event: &eventv1.Event{Cid: "s:alice:bob", CreatedAt: 123}}
	if peer, ev := env.svc.buildPeerRead("s:alice:bob", "alice", res); peer != "bob" || ev == nil {
		t.Errorf("正常单聊 peer=%q ev=%v", peer, ev)
	}
	if peer, ev := env.svc.buildPeerRead("s:alice:bob", "alice", &MarkReadResult{
		Applied: true, ConvType: channelv1.ConvType_CONV_TYPE_GROUP, ReadSeq: 3,
		Event: &eventv1.Event{Cid: "g:1"},
	}); peer != "" || ev != nil {
		t.Errorf("群聊不应生成 peer.read")
	}
	if peer, ev := env.svc.buildPeerRead("bad-cid", "alice", res); peer != "" || ev != nil {
		t.Errorf("非法 cid 不应生成 peer.read: %q %v", peer, ev)
	}
	env.svc.types = fakeTypes{missing: true}
	if peer, ev := env.svc.buildPeerRead("s:alice:bob", "alice", res); peer != "" || ev != nil {
		t.Errorf("类型缺失不应生成 peer.read")
	}
}

func TestWrapInternalAndHelpers(t *testing.T) {
	if wrapInternal(nil) != nil {
		t.Error("nil 应返回 nil")
	}
	sentinel := errs.ErrConvNotFound
	if got := wrapInternal(sentinel); got != sentinel {
		t.Errorf("已有 *errs.Error 应原样返回: %v", got)
	}
	if got := wrapInternal(context.Canceled); !errors.Is(got, context.Canceled) {
		t.Errorf("ctx 错误应保留: %v", got)
	}
	err := wrapInternal(fmt.Errorf("boom"))
	if !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Errorf("普通错误应转 10001: %v", err)
	}
	if maxReadSeq(1, 2) != 2 || maxReadSeq(5, 3) != 5 {
		t.Error("maxReadSeq 错误")
	}
	if hasControl("abc") || !hasControl("a\nb") || !hasControl("a\x7fb") {
		t.Error("hasControl 错误")
	}
}
