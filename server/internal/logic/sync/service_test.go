package sync

import (
	"context"
	"database/sql"
	"encoding/base64"
	"errors"
	"math"
	"sort"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
	"github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

type convKey struct{ uid, cid string }
type msgKey struct {
	cid string
	seq uint64
}
type memberKey struct{ cid, uid string }
type hiddenKey struct {
	uid string
	cid string
	seq uint64
}

type fakeStore struct {
	userSeqs      map[string]sqlcgen.UserSeq
	userEvents    map[string][]sqlcgen.UserEvent
	channels      map[string]sqlcgen.Channel
	convs         map[convKey]sqlcgen.UserConversation
	channelEvents map[string][]sqlcgen.ChannelEvent
	messages      map[msgKey]sqlcgen.Message
	members       map[memberKey]sqlcgen.ChannelMember
	hidden        map[hiddenKey]struct{}
	convRows      []sqlcgen.ListUserConversationsSinceRow

	failUserSeq       error
	failUserEvents    error
	failChannel       error
	failUserConv      error
	failChannelEvents error
	failConvs         error
	failMessage       error
	failPeerRead      error
	failMember        error
	failVisible       error

	lastConvThreshold int64
	lastConvCursor    *ConvCursor
	lastConvLimit     int
	lastVisibleLimit  int
	lastVisibleAnchor uint64
	lastVisibleClear  uint64
}

func newFakeStore() *fakeStore {
	return &fakeStore{
		userSeqs:      make(map[string]sqlcgen.UserSeq),
		userEvents:    make(map[string][]sqlcgen.UserEvent),
		channels:      make(map[string]sqlcgen.Channel),
		convs:         make(map[convKey]sqlcgen.UserConversation),
		channelEvents: make(map[string][]sqlcgen.ChannelEvent),
		messages:      make(map[msgKey]sqlcgen.Message),
		members:       make(map[memberKey]sqlcgen.ChannelMember),
		hidden:        make(map[hiddenKey]struct{}),
	}
}

func (f *fakeStore) UserSeq(_ context.Context, uid string) (*sqlcgen.UserSeq, error) {
	if f.failUserSeq != nil {
		return nil, f.failUserSeq
	}
	row, ok := f.userSeqs[uid]
	if !ok {
		return nil, nil
	}
	return &row, nil
}

func (f *fakeStore) ListUserEvents(_ context.Context, uid string, from, to uint64, limit int) ([]sqlcgen.UserEvent, error) {
	if f.failUserEvents != nil {
		return nil, f.failUserEvents
	}
	var out []sqlcgen.UserEvent
	for _, e := range f.userEvents[uid] {
		if e.Seq >= from && e.Seq <= to {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeStore) Channel(_ context.Context, cid string) (*sqlcgen.Channel, error) {
	if f.failChannel != nil {
		return nil, f.failChannel
	}
	ch, ok := f.channels[cid]
	if !ok {
		return nil, nil
	}
	return &ch, nil
}

func (f *fakeStore) UserConversation(_ context.Context, uid, cid string) (*sqlcgen.UserConversation, error) {
	if f.failUserConv != nil {
		return nil, f.failUserConv
	}
	uc, ok := f.convs[convKey{uid, cid}]
	if !ok {
		return nil, nil
	}
	return &uc, nil
}

func (f *fakeStore) ListChannelEvents(_ context.Context, cid string, from, to uint64, limit int) ([]sqlcgen.ChannelEvent, error) {
	if f.failChannelEvents != nil {
		return nil, f.failChannelEvents
	}
	var out []sqlcgen.ChannelEvent
	for _, e := range f.channelEvents[cid] {
		if e.Seq >= from && e.Seq <= to {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeStore) ListVisibleMessages(_ context.Context, uid, cid string, direction syncv1.PageDirection, anchor, clear uint64, limit int) ([]sqlcgen.Message, error) {
	f.lastVisibleLimit = limit
	f.lastVisibleAnchor = anchor
	f.lastVisibleClear = clear
	if f.failVisible != nil {
		return nil, f.failVisible
	}
	var out []sqlcgen.Message
	for _, m := range f.messages {
		if m.Cid != cid || m.Seq <= clear {
			continue
		}
		if _, hidden := f.hidden[hiddenKey{uid: uid, cid: cid, seq: m.Seq}]; hidden {
			continue
		}
		if direction == syncv1.PageDirection_PAGE_AFTER {
			if m.Seq <= anchor {
				continue
			}
		} else if anchor > 0 && m.Seq >= anchor {
			continue
		}
		out = append(out, m)
	}
	if direction == syncv1.PageDirection_PAGE_AFTER {
		sort.Slice(out, func(i, j int) bool { return out[i].Seq < out[j].Seq })
	} else {
		sort.Slice(out, func(i, j int) bool { return out[i].Seq > out[j].Seq })
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func convPinnedFlag(r *sqlcgen.ListUserConversationsSinceRow) int8 {
	if r.Pinned != 0 {
		return 1
	}
	return 0
}

func convRowSortAt(r *sqlcgen.ListUserConversationsSinceRow) int64 {
	if r.LastMsgAt > r.ChannelCreatedAt {
		return r.LastMsgAt
	}
	return r.ChannelCreatedAt
}

// convRowBeforeCursor 判断行是否按列表顺序严格排在 cursor 之后（即排序键更小）。
func convRowAfterCursor(r *sqlcgen.ListUserConversationsSinceRow, c *ConvCursor) bool {
	rp := convPinnedFlag(r)
	if rp != c.Pinned {
		return rp < c.Pinned
	}
	if r.PinnedAt != c.PinnedAt {
		return r.PinnedAt < c.PinnedAt
	}
	if sa := convRowSortAt(r); sa != c.SortAt {
		return sa < c.SortAt
	}
	return r.Cid < c.Cid
}

func convRowLess(a, b *sqlcgen.ListUserConversationsSinceRow) bool {
	ap, bp := convPinnedFlag(a), convPinnedFlag(b)
	if ap != bp {
		return ap > bp
	}
	if a.PinnedAt != b.PinnedAt {
		return a.PinnedAt > b.PinnedAt
	}
	sa, sb := convRowSortAt(a), convRowSortAt(b)
	if sa != sb {
		return sa > sb
	}
	return a.Cid > b.Cid
}

func (f *fakeStore) ListConversations(_ context.Context, _ string, threshold int64, cursor *ConvCursor, limit int) ([]sqlcgen.ListUserConversationsSinceRow, error) {
	f.lastConvThreshold = threshold
	f.lastConvLimit = limit
	if cursor != nil {
		cp := *cursor
		f.lastConvCursor = &cp
	} else {
		f.lastConvCursor = nil
	}
	if f.failConvs != nil {
		return nil, f.failConvs
	}
	var out []sqlcgen.ListUserConversationsSinceRow
	for i := range f.convRows {
		r := &f.convRows[i]
		if r.LeftSeq != 0 {
			continue
		}
		if cursor != nil && !convRowAfterCursor(r, cursor) {
			continue
		}
		if !(r.UpdatedAt > threshold || r.ChannelUpdatedAt > threshold) {
			continue
		}
		out = append(out, *r)
	}
	sort.Slice(out, func(i, j int) bool { return convRowLess(&out[i], &out[j]) })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (f *fakeStore) MessageBySeq(_ context.Context, cid string, seq uint64) (*sqlcgen.Message, error) {
	if f.failMessage != nil {
		return nil, f.failMessage
	}
	m, ok := f.messages[msgKey{cid, seq}]
	if !ok {
		return nil, nil
	}
	return &m, nil
}

func (f *fakeStore) PeerReadSeq(_ context.Context, uid, cid string) (uint64, error) {
	if f.failPeerRead != nil {
		return 0, f.failPeerRead
	}
	if uc, ok := f.convs[convKey{uid, cid}]; ok {
		return uc.ReadSeq, nil
	}
	return 0, nil
}

func (f *fakeStore) ChannelMember(_ context.Context, cid, uid string) (*sqlcgen.ChannelMember, error) {
	if f.failMember != nil {
		return nil, f.failMember
	}
	m, ok := f.members[memberKey{cid, uid}]
	if !ok {
		return nil, nil
	}
	return &m, nil
}

var testNow = time.UnixMilli(1_700_000_000_000)

func newTestService(t *testing.T, st Store) *Service {
	t.Helper()
	svc, err := New(Options{Store: st, Clock: func() time.Time { return testNow }})
	if err != nil {
		t.Fatalf("sync.New: %v", err)
	}
	return svc
}

func marshalEvent(t *testing.T, ev *eventv1.Event) []byte {
	t.Helper()
	b, err := proto.Marshal(ev)
	if err != nil {
		t.Fatalf("proto.Marshal: %v", err)
	}
	return b
}

func userEventRow(t *testing.T, uid string, seq uint64) sqlcgen.UserEvent {
	t.Helper()
	return sqlcgen.UserEvent{
		Uid: uid, Seq: seq, Type: int16(eventv1.EventType_EVENT_CONVERSATION_READ),
		Payload: marshalEvent(t, &eventv1.Event{
			Type:    eventv1.EventType_EVENT_CONVERSATION_READ,
			UserSeq: seq, CreatedAt: 1000 + int64(seq),
			Payload: &eventv1.Event_ConversationRead{ConversationRead: &eventv1.ConversationRead{
				Cid: "s:alice:bob", ReadSeq: seq,
			}},
		}),
		CreatedAt: 1000 + int64(seq),
	}
}

func channelEventRow(t *testing.T, cid string, seq uint64) sqlcgen.ChannelEvent {
	t.Helper()
	return sqlcgen.ChannelEvent{
		Cid: cid, Seq: seq, Type: int16(eventv1.EventType_EVENT_MESSAGE_NEW),
		OperatorUid: "alice",
		Payload: marshalEvent(t, &eventv1.Event{
			Type: eventv1.EventType_EVENT_MESSAGE_NEW, Cid: cid,
			ChannelSeq: seq, MsgIndex: seq, OperatorUid: "alice", CreatedAt: 2000 + int64(seq),
			Payload: &eventv1.Event_MessageNew{MessageNew: &messagev1.Message{
				Cid: cid, Seq: seq, MsgId: 100 + seq, SenderUid: "alice",
				Type: messagev1.MsgType_MSG_TEXT, Status: messagev1.MsgStatus_MSG_STATUS_NORMAL,
				MsgIndex: seq, CreatedAt: 2000 + int64(seq),
			}},
		}),
		CreatedAt: 2000 + int64(seq),
	}
}

func wantCode(t *testing.T, err error, code commonv1.Code) {
	t.Helper()
	if !errs.IsCode(err, code) {
		t.Fatalf("err = %v (%v), want code %v", err, errs.From(err), code)
	}
}

func TestSyncUserEventsPagination(t *testing.T) {
	fs := newFakeStore()
	fs.userSeqs["u1"] = sqlcgen.UserSeq{Uid: "u1", MaxSeq: 10, MinSeq: 1}
	for i := uint64(1); i <= 10; i++ {
		fs.userEvents["u1"] = append(fs.userEvents["u1"], userEventRow(t, "u1", i))
	}
	svc := newTestService(t, fs)
	ctx := context.Background()

	// 第一页：1..5，has_more=true，max_seq 为页内最后一条。
	r1, err := svc.SyncUserEvents(ctx, "u1", &syncv1.SyncUserEventsReq{SinceSeq: 0, Limit: 5})
	if err != nil {
		t.Fatalf("同步第一页: %v", err)
	}
	if len(r1.Events) != 5 || r1.MaxSeq != 5 || !r1.HasMore || r1.Truncated || r1.MinSeq != 1 {
		t.Fatalf("第一页响应 = %+v", r1)
	}
	for i, ev := range r1.Events {
		if ev.UserSeq != uint64(i+1) || ev.Type != eventv1.EventType_EVENT_CONVERSATION_READ {
			t.Errorf("events[%d] = %+v", i, ev)
		}
	}

	// 第二页：用 max_seq 作为 since_seq。
	r2, err := svc.SyncUserEvents(ctx, "u1", &syncv1.SyncUserEventsReq{SinceSeq: r1.MaxSeq, Limit: 5})
	if err != nil {
		t.Fatalf("同步第二页: %v", err)
	}
	if len(r2.Events) != 5 || r2.MaxSeq != 10 || r2.HasMore || r2.Truncated {
		t.Fatalf("第二页响应 = %+v", r2)
	}
	if r2.Events[0].UserSeq != 6 || r2.Events[4].UserSeq != 10 {
		t.Errorf("第二页 seq 范围 = %d..%d, want 6..10", r2.Events[0].UserSeq, r2.Events[4].UserSeq)
	}

	// 已同步到最新：空事件，max_seq 回显请求游标，不回退。
	r3, err := svc.SyncUserEvents(ctx, "u1", &syncv1.SyncUserEventsReq{SinceSeq: 10, Limit: 5})
	if err != nil {
		t.Fatalf("同步最新: %v", err)
	}
	if len(r3.Events) != 0 || r3.MaxSeq != 10 || r3.HasMore || r3.Truncated {
		t.Fatalf("最新响应 = %+v", r3)
	}

	// limit=0 默认 500（返回全部）；limit 超过上限被钳制。
	r4, err := svc.SyncUserEvents(ctx, "u1", &syncv1.SyncUserEventsReq{SinceSeq: 0})
	if err != nil {
		t.Fatalf("默认 limit: %v", err)
	}
	if len(r4.Events) != 10 || r4.HasMore {
		t.Fatalf("默认 limit 响应条数 = %d hasMore=%v", len(r4.Events), r4.HasMore)
	}
	r5, err := svc.SyncUserEvents(ctx, "u1", &syncv1.SyncUserEventsReq{SinceSeq: 0, Limit: 9999})
	if err != nil {
		t.Fatalf("超大 limit: %v", err)
	}
	if len(r5.Events) != 10 || r5.HasMore {
		t.Fatalf("超大 limit 响应条数 = %d", len(r5.Events))
	}

	// 新用户（没有 user_seqs 行）：空事件、min_seq 默认 1、不截断。
	rn, err := svc.SyncUserEvents(ctx, "new-user", &syncv1.SyncUserEventsReq{})
	if err != nil {
		t.Fatalf("新用户同步: %v", err)
	}
	if len(rn.Events) != 0 || rn.MaxSeq != 0 || rn.MinSeq != 1 || rn.Truncated || rn.HasMore {
		t.Errorf("新用户响应 = %+v", rn)
	}

	// since_seq 为 uint64 最大值：不能回绕。
	rmax, err := svc.SyncUserEvents(ctx, "u1", &syncv1.SyncUserEventsReq{SinceSeq: math.MaxUint64})
	if err != nil {
		t.Fatalf("溢出边界: %v", err)
	}
	if len(rmax.Events) != 0 || rmax.MaxSeq != math.MaxUint64 || rmax.HasMore {
		t.Errorf("最大游标响应 = %+v", rmax)
	}
}

func TestSyncUserEventsTruncated(t *testing.T) {
	fs := newFakeStore()
	fs.userSeqs["u2"] = sqlcgen.UserSeq{Uid: "u2", MaxSeq: 7, MinSeq: 5}
	for i := uint64(5); i <= 7; i++ {
		fs.userEvents["u2"] = append(fs.userEvents["u2"], userEventRow(t, "u2", i))
	}
	svc := newTestService(t, fs)
	ctx := context.Background()

	// min_seq=5 > since(0)+1 -> truncated。
	r, err := svc.SyncUserEvents(ctx, "u2", &syncv1.SyncUserEventsReq{SinceSeq: 0})
	if err != nil {
		t.Fatal(err)
	}
	if !r.Truncated || r.MinSeq != 5 || len(r.Events) != 3 || r.MaxSeq != 7 {
		t.Errorf("截断响应 = %+v", r)
	}
	if r.Events[0].UserSeq != 5 || r.Events[2].UserSeq != 7 {
		t.Errorf("截断后事件范围 = %d..%d", r.Events[0].UserSeq, r.Events[2].UserSeq)
	}

	// 边界：since=3 -> 5 > 4 截断；since=4 -> 5 > 5 不截断。
	r, _ = svc.SyncUserEvents(ctx, "u2", &syncv1.SyncUserEventsReq{SinceSeq: 3})
	if !r.Truncated {
		t.Error("since=3 应判定截断")
	}
	r, _ = svc.SyncUserEvents(ctx, "u2", &syncv1.SyncUserEventsReq{SinceSeq: 4})
	if r.Truncated {
		t.Error("since=4 不应判定截断")
	}
	if len(r.Events) != 3 || r.MaxSeq != 7 || r.HasMore {
		t.Errorf("since=4 响应 = %+v", r)
	}
}

func TestSyncUserEventsErrorsAndHandler(t *testing.T) {
	ctx := context.Background()
	fs := newFakeStore()
	svc := newTestService(t, fs)

	if _, err := svc.SyncUserEvents(ctx, "", &syncv1.SyncUserEventsReq{}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Errorf("空 uid err = %v", err)
	}
	if _, err := svc.SyncUserEvents(ctx, "u1", nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Errorf("nil req err = %v", err)
	}
	var nilSvc *Service
	if _, err := nilSvc.SyncUserEvents(ctx, "u1", &syncv1.SyncUserEventsReq{}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Errorf("nil Service err = %v", err)
	}

	// 存储错误。
	fs.failUserSeq = errors.New("db down")
	_, err := svc.SyncUserEvents(ctx, "u1", &syncv1.SyncUserEventsReq{})
	if !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Errorf("UserSeq 错误 err = %v", err)
	}
	fs.failUserSeq = nil
	fs.userSeqs["u1"] = sqlcgen.UserSeq{Uid: "u1", MaxSeq: 1, MinSeq: 1}
	fs.failUserEvents = errors.New("db down")
	_, err = svc.SyncUserEvents(ctx, "u1", &syncv1.SyncUserEventsReq{})
	if !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Errorf("ListUserEvents 错误 err = %v", err)
	}
	fs.failUserEvents = nil

	// 损坏的事件 payload。
	fs.userEvents["u1"] = []sqlcgen.UserEvent{{Uid: "u1", Seq: 1, Payload: []byte{0xff}}}
	_, err = svc.SyncUserEvents(ctx, "u1", &syncv1.SyncUserEventsReq{})
	if !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Errorf("损坏 payload err = %v", err)
	}

	// Handler：nil、非法 body、正常解码。
	if _, err := svc.HandleSyncUserEvents(ctx, nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Errorf("Handler nil err = %v", err)
	}
	if _, err := svc.HandleSyncUserEvents(ctx, &logic.Request{UID: "u1", Body: []byte{0xff}}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Errorf("Handler 非法 body err = %v", err)
	}
	fs.userEvents["u1"] = []sqlcgen.UserEvent{userEventRow(t, "u1", 1)}
	body, _ := proto.Marshal(&syncv1.SyncUserEventsReq{SinceSeq: 0, Limit: 10})
	pb, err := svc.HandleSyncUserEvents(ctx, &logic.Request{UID: "u1", Body: body})
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	resp, ok := pb.(*syncv1.SyncUserEventsResp)
	if !ok || len(resp.Events) != 1 || resp.MaxSeq != 1 {
		t.Errorf("Handler 响应 = %T %+v", pb, pb)
	}
}

func TestSyncChannelEventsPagination(t *testing.T) {
	const cid = "s:alice:bob"
	fs := newFakeStore()
	fs.channels[cid] = sqlcgen.Channel{Cid: cid, Type: 1, Status: 1, MinSeq: 1, MaxSeq: 10}
	fs.convs[convKey{"alice", cid}] = sqlcgen.UserConversation{
		Uid: "alice", Cid: cid, ConvType: 1, PeerUid: "bob", JoinedSeq: 1,
	}
	for i := uint64(1); i <= 10; i++ {
		fs.channelEvents[cid] = append(fs.channelEvents[cid], channelEventRow(t, cid, i))
	}
	svc := newTestService(t, fs)
	ctx := context.Background()

	r1, err := svc.SyncChannelEvents(ctx, "alice", &syncv1.SyncChannelEventsReq{Cid: cid, AfterSeq: 0, Limit: 5})
	if err != nil {
		t.Fatalf("同步第一页: %v", err)
	}
	if len(r1.Events) != 5 || r1.MaxSeq != 5 || !r1.HasMore || r1.Truncated || r1.StartSeq != 1 {
		t.Fatalf("第一页响应 = %+v", r1)
	}
	if r1.Events[0].ChannelSeq != 1 || r1.Events[4].ChannelSeq != 5 {
		t.Errorf("第一页 seq 范围 = %d..%d", r1.Events[0].ChannelSeq, r1.Events[4].ChannelSeq)
	}
	r2, err := svc.SyncChannelEvents(ctx, "alice", &syncv1.SyncChannelEventsReq{Cid: cid, AfterSeq: r1.MaxSeq, Limit: 5})
	if err != nil {
		t.Fatalf("同步第二页: %v", err)
	}
	if len(r2.Events) != 5 || r2.MaxSeq != 10 || r2.HasMore || r2.Truncated {
		t.Fatalf("第二页响应 = %+v", r2)
	}
	if r2.Events[0].ChannelSeq != 6 || r2.Events[4].ChannelSeq != 10 {
		t.Errorf("第二页 seq 范围 = %d..%d", r2.Events[0].ChannelSeq, r2.Events[4].ChannelSeq)
	}
	r3, err := svc.SyncChannelEvents(ctx, "alice", &syncv1.SyncChannelEventsReq{Cid: cid, AfterSeq: 10})
	if err != nil {
		t.Fatalf("同步最新: %v", err)
	}
	if len(r3.Events) != 0 || r3.MaxSeq != 10 || r3.HasMore || r3.Truncated {
		t.Errorf("最新响应 = %+v", r3)
	}

	// after_seq 为 uint64 最大值。
	r4, err := svc.SyncChannelEvents(ctx, "alice", &syncv1.SyncChannelEventsReq{Cid: cid, AfterSeq: math.MaxUint64})
	if err != nil {
		t.Fatalf("溢出边界: %v", err)
	}
	if len(r4.Events) != 0 || r4.MaxSeq != math.MaxUint64 || r4.HasMore {
		t.Errorf("最大游标响应 = %+v", r4)
	}
}

func TestSyncChannelEventsVisibleRangeAndLeft(t *testing.T) {
	const cid = "g:100"
	fs := newFakeStore()
	fs.channels[cid] = sqlcgen.Channel{Cid: cid, Type: 2, Status: 1, MinSeq: 2, MaxSeq: 10}
	fs.convs[convKey{"bob", cid}] = sqlcgen.UserConversation{
		Uid: "bob", Cid: cid, ConvType: 2, JoinedSeq: 4, ClearSeq: 5, LeftSeq: 0,
	}
	fs.convs[convKey{"alice", cid}] = sqlcgen.UserConversation{
		Uid: "alice", Cid: cid, ConvType: 2, JoinedSeq: 1, LeftSeq: 7,
	}
	for i := uint64(1); i <= 10; i++ {
		fs.channelEvents[cid] = append(fs.channelEvents[cid], channelEventRow(t, cid, i))
	}
	svc := newTestService(t, fs)
	ctx := context.Background()

	// start_seq = max(min_seq=2, joined=4, clear+1=6) = 6。
	r, err := svc.SyncChannelEvents(ctx, "bob", &syncv1.SyncChannelEventsReq{Cid: cid, AfterSeq: 0})
	if err != nil {
		t.Fatal(err)
	}
	if r.StartSeq != 6 || !r.Truncated || len(r.Events) != 5 || r.Events[0].ChannelSeq != 6 || r.MaxSeq != 10 {
		t.Fatalf("可见区间响应 = %+v", r)
	}
	// after=5 -> start(6) 不大于 5+1 -> 不截断。
	r, _ = svc.SyncChannelEvents(ctx, "bob", &syncv1.SyncChannelEventsReq{Cid: cid, AfterSeq: 5})
	if r.Truncated || len(r.Events) != 5 {
		t.Errorf("after=5 响应 = %+v", r)
	}
	// after=4 -> 6 > 5 -> 截断。
	r, _ = svc.SyncChannelEvents(ctx, "bob", &syncv1.SyncChannelEventsReq{Cid: cid, AfterSeq: 4})
	if !r.Truncated {
		t.Error("after=4 应判定截断")
	}

	// 已退出成员：空列表、has_more=false。
	left, err := svc.SyncChannelEvents(ctx, "alice", &syncv1.SyncChannelEventsReq{Cid: cid, AfterSeq: 0})
	if err != nil {
		t.Fatalf("已退出同步: %v", err)
	}
	// 该会话 min_seq=2，start=max(2,1,1)=2；after=0 -> 2 > 1 仍按公式标记截断，
	// 但事件列表为空且 has_more=false。
	if len(left.Events) != 0 || left.HasMore || left.StartSeq != 2 || left.MaxSeq != 0 || !left.Truncated {
		t.Errorf("已退出响应 = %+v", left)
	}
	left2, err := svc.SyncChannelEvents(ctx, "alice", &syncv1.SyncChannelEventsReq{Cid: cid, AfterSeq: 1})
	if err != nil || len(left2.Events) != 0 || left2.HasMore || left2.Truncated {
		t.Errorf("已退出 after=1 响应 = %+v, %v", left2, err)
	}

	// 会话不存在 / 不是成员。
	if _, err := svc.SyncChannelEvents(ctx, "bob", &syncv1.SyncChannelEventsReq{Cid: "g:missing"}); !errs.IsCode(err, commonv1.Code_CODE_CONV_NOT_FOUND) {
		t.Errorf("会话不存在 err = %v", err)
	}
	fs.channels["g:other"] = sqlcgen.Channel{Cid: "g:other", Type: 2, Status: 1, MaxSeq: 5}
	fs.convs[convKey{"bob", "g:other"}] = sqlcgen.UserConversation{Uid: "bob", Cid: "g:other", JoinedSeq: 1, LeftSeq: 2}
	if _, err := svc.SyncChannelEvents(ctx, "carol", &syncv1.SyncChannelEventsReq{Cid: "g:other"}); !errs.IsCode(err, commonv1.Code_CODE_NOT_MEMBER) {
		t.Errorf("非成员 err = %v", err)
	}
}

func TestSyncChannelEventsValidationAndErrors(t *testing.T) {
	ctx := context.Background()
	fs := newFakeStore()
	svc := newTestService(t, fs)
	const cid = "s:alice:bob"
	fs.channels[cid] = sqlcgen.Channel{Cid: cid, Type: 1, Status: 1, MinSeq: 1, MaxSeq: 3}
	fs.convs[convKey{"alice", cid}] = sqlcgen.UserConversation{Uid: "alice", Cid: cid, JoinedSeq: 1}
	for i := uint64(1); i <= 3; i++ {
		fs.channelEvents[cid] = append(fs.channelEvents[cid], channelEventRow(t, cid, i))
	}

	if _, err := svc.SyncChannelEvents(ctx, "", &syncv1.SyncChannelEventsReq{Cid: cid}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Errorf("空 uid err = %v", err)
	}
	if _, err := svc.SyncChannelEvents(ctx, "alice", nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Errorf("nil req err = %v", err)
	}
	for _, badCID := range []string{"", strings.Repeat("c", 141), "s:a\x01:b"} {
		if _, err := svc.SyncChannelEvents(ctx, "alice", &syncv1.SyncChannelEventsReq{Cid: badCID}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
			t.Errorf("非法 cid %q err = %v", badCID, err)
		}
	}

	// limit 默认/钳制。
	r, err := svc.SyncChannelEvents(ctx, "alice", &syncv1.SyncChannelEventsReq{Cid: cid, Limit: 2})
	if err != nil || len(r.Events) != 2 || !r.HasMore || r.MaxSeq != 2 {
		t.Errorf("limit=2 响应 = %+v, %v", r, err)
	}
	r, err = svc.SyncChannelEvents(ctx, "alice", &syncv1.SyncChannelEventsReq{Cid: cid, Limit: 0})
	if err != nil || len(r.Events) != 3 || r.HasMore {
		t.Errorf("默认 limit 响应 = %+v, %v", r, err)
	}

	// 存储错误与损坏 payload。
	fs.failChannel = errors.New("db down")
	if _, err := svc.SyncChannelEvents(ctx, "alice", &syncv1.SyncChannelEventsReq{Cid: cid}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Errorf("Channel 错误 err = %v", err)
	}
	fs.failChannel = nil
	fs.failUserConv = errors.New("db down")
	if _, err := svc.SyncChannelEvents(ctx, "alice", &syncv1.SyncChannelEventsReq{Cid: cid}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Errorf("UserConversation 错误 err = %v", err)
	}
	fs.failUserConv = nil
	fs.failChannelEvents = errors.New("db down")
	if _, err := svc.SyncChannelEvents(ctx, "alice", &syncv1.SyncChannelEventsReq{Cid: cid}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Errorf("ListChannelEvents 错误 err = %v", err)
	}
	fs.failChannelEvents = nil
	fs.channelEvents[cid][0].Payload = []byte{0xff}
	if _, err := svc.SyncChannelEvents(ctx, "alice", &syncv1.SyncChannelEventsReq{Cid: cid}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Errorf("损坏 payload err = %v", err)
	}
	fs.channelEvents[cid][0] = channelEventRow(t, cid, 1)

	// Handler。
	if _, err := svc.HandleSyncChannelEvents(ctx, nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Errorf("Handler nil err = %v", err)
	}
	if _, err := svc.HandleSyncChannelEvents(ctx, &logic.Request{UID: "alice", Body: []byte{0xff}}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Errorf("Handler 非法 body err = %v", err)
	}
	body, _ := proto.Marshal(&syncv1.SyncChannelEventsReq{Cid: cid, Limit: 10})
	pb, err := svc.HandleSyncChannelEvents(ctx, &logic.Request{UID: "alice", Body: body})
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	if resp, ok := pb.(*syncv1.SyncChannelEventsResp); !ok || len(resp.Events) != 3 {
		t.Errorf("Handler 响应 = %T %+v", pb, pb)
	}
}

func TestSyncConversationsSummaryFields(t *testing.T) {
	fs := newFakeStore()
	fs.convRows = []sqlcgen.ListUserConversationsSinceRow{
		{
			Cid: "s:alice:bob", ConvType: 1, PeerUid: "bob", JoinedSeq: 1,
			ReadSeq: 3, ReadMsgIndex: 2, Pinned: 1, PinnedAt: 111, Muted: 1,
			CreatedAt: 100, UpdatedAt: 200, Type: 1,
			Extra:       sql.NullString{String: "extra", Valid: true},
			MemberCount: 2, InviteMode: 1, Status: 1, MaxSeq: 10, MinSeq: 1,
			MsgCount: 5, LastMsgSeq: 10, LastMsgAt: 555, ChannelUpdatedAt: 300,
		},
		{
			Cid: "g:100", ConvType: 2, JoinedSeq: 3, ReadSeq: 5, ReadMsgIndex: 3,
			UpdatedAt: 250, Type: 2, Name: "group", Avatar: "avatar", Notice: "notice",
			OwnerUid: "owner", MemberCount: 5, MuteAll: 1, InviteMode: 2, Status: 1,
			MaxSeq: 10, MinSeq: 2, MsgCount: 4, LastMsgSeq: 2, LastMsgAt: 400,
			ChannelUpdatedAt: 260,
		},
		{
			Cid: "s:alice:carol", ConvType: 1, PeerUid: "carol", JoinedSeq: 1,
			ReadSeq: 2, ReadMsgIndex: 5, UpdatedAt: 210, Type: 1,
			MemberCount: 2, InviteMode: 1, Status: 1, MaxSeq: 2, MinSeq: 1,
			MsgCount: 2, LastMsgSeq: 0, LastMsgAt: 0, ChannelUpdatedAt: 220,
		},
		{
			// 已退出会话：查询应排除（模拟 SQL left_seq = 0 过滤）。
			Cid: "g:left", ConvType: 2, JoinedSeq: 1, LeftSeq: 9, UpdatedAt: 999,
			Type: 2, Status: 1, MinSeq: 1, MaxSeq: 9, ChannelUpdatedAt: 999,
		},
	}
	// 单聊对方已读、最后一条消息、群成员信息。
	fs.convs[convKey{"bob", "s:alice:bob"}] = sqlcgen.UserConversation{
		Uid: "bob", Cid: "s:alice:bob", ReadSeq: 7,
	}
	fs.messages[msgKey{"s:alice:bob", 10}] = sqlcgen.Message{
		Cid: "s:alice:bob", Seq: 10, MsgID: 99, ClientMsgID: "c10", SenderUid: "alice",
		Type: 1, Content: sql.NullString{String: "content-bytes", Valid: true},
		Status: 1, Version: 2, MsgIndex: 5, EditedAt: 444, CreatedAt: 500, UpdatedAt: 501,
	}
	fs.members[memberKey{"g:100", "alice"}] = sqlcgen.ChannelMember{
		Cid: "g:100", Uid: "alice", Role: 2, MutedUntil: 999,
	}

	svc := newTestService(t, fs)
	ctx := context.Background()
	resp, err := svc.SyncConversations(ctx, "alice", &syncv1.SyncConversationsReq{})
	if err != nil {
		t.Fatalf("SyncConversations: %v", err)
	}
	if resp.SyncTs != testNow.UnixMilli() {
		t.Errorf("SyncTs = %d, want %d", resp.SyncTs, testNow.UnixMilli())
	}
	if resp.NextCursor != "" {
		t.Errorf("NextCursor = %q, want empty", resp.NextCursor)
	}
	if fs.lastConvThreshold != -1 {
		t.Errorf("全量同步 threshold = %d, want -1", fs.lastConvThreshold)
	}
	if len(resp.Conversations) != 3 {
		t.Fatalf("会话数 = %d, want 3（不含已退出）", len(resp.Conversations))
	}

	// 排序：置顶单聊（pinned）在前，其后按最后消息时间倒序（g:100 400 > carol 0）。
	single, group, carol := resp.Conversations[0], resp.Conversations[1], resp.Conversations[2]
	if single.Cid != "s:alice:bob" || group.Cid != "g:100" || carol.Cid != "s:alice:carol" {
		t.Fatalf("排序错误: %s, %s, %s", single.Cid, group.Cid, carol.Cid)
	}

	// 单聊摘要全部字段。
	if single.Type != channelv1.ConvType_CONV_TYPE_SINGLE || single.PeerUid != "bob" ||
		single.Status != 1 || single.MemberCount != 2 || single.InviteMode != 1 {
		t.Errorf("单聊基础字段 = %+v", single)
	}
	if string(single.Extra) != "extra" {
		t.Errorf("单聊 Extra = %q, want extra", single.Extra)
	}
	if single.MaxSeq != 10 || single.StartSeq != 1 || single.MsgCount != 5 ||
		single.ReadSeq != 3 || single.ReadMsgIndex != 2 || single.UnreadCount != 3 ||
		single.PeerReadSeq != 7 || single.ClearSeq != 0 {
		t.Errorf("单聊游标/未读字段 = %+v", single)
	}
	if !single.Pinned || single.PinnedAt != 111 || !single.Muted || single.LastMsgAt != 555 {
		t.Errorf("单聊本人设置 = %+v", single)
	}
	lm := single.LastMsg
	if lm == nil {
		t.Fatal("单聊缺少 LastMsg")
	}
	if lm.Cid != "s:alice:bob" || lm.Seq != 10 || lm.MsgId != 99 || lm.ClientMsgId != "c10" ||
		lm.SenderUid != "alice" || lm.Type != messagev1.MsgType_MSG_TEXT ||
		string(lm.Content) != "content-bytes" || lm.Status != messagev1.MsgStatus_MSG_STATUS_NORMAL ||
		lm.Version != 2 || lm.EditedAt != 444 || lm.MsgIndex != 5 || lm.CreatedAt != 500 {
		t.Errorf("LastMsg = %+v", lm)
	}

	// 群聊摘要：start=max(2,3,1)=3；last_msg_seq=2 < start -> LastMsg 为空。
	if group.Type != channelv1.ConvType_CONV_TYPE_GROUP || group.Name != "group" ||
		group.Avatar != "avatar" || group.Notice != "notice" || group.OwnerUid != "owner" ||
		group.MemberCount != 5 || !group.MuteAll || group.InviteMode != 2 || group.Status != 1 {
		t.Errorf("群聊基础字段 = %+v", group)
	}
	if group.Extra != nil {
		t.Errorf("群聊 Extra = %v, want nil", group.Extra)
	}
	if group.StartSeq != 3 || group.MaxSeq != 10 || group.MsgCount != 4 ||
		group.ReadSeq != 5 || group.ReadMsgIndex != 3 || group.UnreadCount != 1 ||
		group.PeerReadSeq != 0 {
		t.Errorf("群聊游标字段 = %+v", group)
	}
	if group.MyRole != 2 || group.MyMutedUntil != 999 {
		t.Errorf("群聊成员信息 = role:%d muted:%d", group.MyRole, group.MyMutedUntil)
	}
	if group.LastMsg != nil {
		t.Errorf("last_msg_seq < start_seq 时 LastMsg 应为空: %+v", group.LastMsg)
	}

	// 未读不为负；没有对方行时 peer_read_seq=0；last_msg_seq=0 为空。
	if carol.UnreadCount != 0 || carol.PeerReadSeq != 0 || carol.LastMsg != nil {
		t.Errorf("carol 摘要 = %+v", carol)
	}
}

func TestSyncConversationsPaginationAndLookback(t *testing.T) {
	fs := newFakeStore()
	// 置顶两条（按 pinned_at 倒序）：s:a:4 (600) → s:a:3 (500)；
	// 非置顶按最后消息时间：s:a:1 (300) → s:a:2 (100)。
	base := sqlcgen.ListUserConversationsSinceRow{
		ConvType: 1, JoinedSeq: 1, UpdatedAt: 10, Type: 1,
		MemberCount: 2, InviteMode: 1, Status: 1, MinSeq: 1, MaxSeq: 1,
		ChannelUpdatedAt: 20,
	}
	add := func(cid string, pinned int8, pinnedAt, lastMsgAt int64) {
		r := base
		r.Cid, r.Pinned, r.PinnedAt, r.LastMsgAt = cid, pinned, pinnedAt, lastMsgAt
		fs.convRows = append(fs.convRows, r)
	}
	add("s:a:1", 0, 0, 300)
	add("s:a:2", 0, 0, 100)
	add("s:a:3", 1, 500, 50)
	add("s:a:4", 1, 600, 10)

	svc := newTestService(t, fs)
	ctx := context.Background()

	// 第一页 limit=2：s:a:4, s:a:3；next_cursor 编码 s:a:3 的排序键。
	r1, err := svc.SyncConversations(ctx, "alice", &syncv1.SyncConversationsReq{Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(r1.Conversations) != 2 || r1.Conversations[0].Cid != "s:a:4" || r1.Conversations[1].Cid != "s:a:3" {
		t.Fatalf("第一页 = %+v", r1)
	}
	if r1.NextCursor == "" {
		t.Fatal("第一页应有 next_cursor")
	}
	if fs.lastConvLimit != 3 {
		t.Errorf("查询 limit = %d, want 3（limit+1 判 has_more）", fs.lastConvLimit)
	}
	if fs.lastConvCursor != nil {
		t.Errorf("第一页不应传游标: %+v", fs.lastConvCursor)
	}
	cur, err := decodeConvCursor(r1.NextCursor)
	if err != nil {
		t.Fatalf("解析 next_cursor: %v", err)
	}
	wantCur := ConvCursor{Pinned: 1, PinnedAt: 500, SortAt: 50, Cid: "s:a:3"}
	if cur != wantCur {
		t.Errorf("next_cursor 解码 = %+v, want %+v", cur, wantCur)
	}

	// 第二页：带上游标，返回 s:a:1, s:a:2。
	r2, err := svc.SyncConversations(ctx, "alice", &syncv1.SyncConversationsReq{Cursor: r1.NextCursor, Limit: 2})
	if err != nil {
		t.Fatal(err)
	}
	if len(r2.Conversations) != 2 || r2.Conversations[0].Cid != "s:a:1" || r2.Conversations[1].Cid != "s:a:2" {
		t.Fatalf("第二页 = %+v", r2)
	}
	if r2.NextCursor != "" {
		t.Errorf("最后一页 NextCursor = %q", r2.NextCursor)
	}
	if fs.lastConvCursor == nil || *fs.lastConvCursor != wantCur {
		t.Errorf("第二页游标 = %+v, want %+v", fs.lastConvCursor, wantCur)
	}

	// 空会话（last_msg_at=0）按频道创建时间倒序；相同时间按 cid 倒序。
	fs.convRows = []sqlcgen.ListUserConversationsSinceRow{
		{Cid: "s:empty:old", ConvType: 1, JoinedSeq: 1, UpdatedAt: 10, Type: 1, MemberCount: 2, InviteMode: 1, Status: 1, MinSeq: 1, ChannelUpdatedAt: 20, ChannelCreatedAt: 100},
		{Cid: "s:empty:new", ConvType: 1, JoinedSeq: 1, UpdatedAt: 10, Type: 1, MemberCount: 2, InviteMode: 1, Status: 1, MinSeq: 1, ChannelUpdatedAt: 20, ChannelCreatedAt: 200},
		{Cid: "s:tie:a", ConvType: 1, JoinedSeq: 1, UpdatedAt: 10, Type: 1, MemberCount: 2, InviteMode: 1, Status: 1, MinSeq: 1, ChannelUpdatedAt: 20, LastMsgAt: 50, ChannelCreatedAt: 10},
		{Cid: "s:tie:b", ConvType: 1, JoinedSeq: 1, UpdatedAt: 10, Type: 1, MemberCount: 2, InviteMode: 1, Status: 1, MinSeq: 1, ChannelUpdatedAt: 20, LastMsgAt: 50, ChannelCreatedAt: 10},
	}
	emptyResp, err := svc.SyncConversations(ctx, "alice", &syncv1.SyncConversationsReq{})
	if err != nil {
		t.Fatal(err)
	}
	gotCids := make([]string, len(emptyResp.Conversations))
	for i, c := range emptyResp.Conversations {
		gotCids[i] = c.Cid
	}
	wantCids := []string{"s:empty:new", "s:empty:old", "s:tie:b", "s:tie:a"}
	if strings.Join(gotCids, ",") != strings.Join(wantCids, ",") {
		t.Errorf("排序 = %v, want %v", gotCids, wantCids)
	}

	// limit 钳制到 200。
	fs.convRows = nil
	for i := 0; i < 205; i++ {
		cid := "s:a:" + string(rune('a'+i/100)) + string(rune('a'+i%100))
		fs.convRows = append(fs.convRows, sqlcgen.ListUserConversationsSinceRow{
			Cid: cid, ConvType: 1, JoinedSeq: 1, UpdatedAt: 10, Type: 1,
			MemberCount: 2, InviteMode: 1, Status: 1, MinSeq: 1, MaxSeq: 1,
			ChannelUpdatedAt: 20,
		})
	}
	big, err := svc.SyncConversations(ctx, "alice", &syncv1.SyncConversationsReq{Limit: 9999})
	if err != nil {
		t.Fatal(err)
	}
	if len(big.Conversations) != 200 || big.NextCursor == "" {
		t.Errorf("钳制 limit 响应条数 = %d next=%q, want 200 + cursor", len(big.Conversations), big.NextCursor)
	}

	// since_ts 回看 5 分钟：threshold = since - 300000，严格大于；返回仍按活跃时间倒序。
	fs.convRows = []sqlcgen.ListUserConversationsSinceRow{
		{Cid: "s:exact", ConvType: 1, JoinedSeq: 1, UpdatedAt: 700_000, Type: 1, MemberCount: 2, InviteMode: 1, Status: 1, MinSeq: 1, ChannelUpdatedAt: 700_000, LastMsgAt: 700_000},
		{Cid: "s:uc-new", ConvType: 1, JoinedSeq: 1, UpdatedAt: 700_001, Type: 1, MemberCount: 2, InviteMode: 1, Status: 1, MinSeq: 1, ChannelUpdatedAt: 0, LastMsgAt: 700_001},
		{Cid: "s:ch-new", ConvType: 1, JoinedSeq: 1, UpdatedAt: 0, Type: 1, MemberCount: 2, InviteMode: 1, Status: 1, MinSeq: 1, ChannelUpdatedAt: 700_001, LastMsgAt: 700_002},
		{Cid: "s:old", ConvType: 1, JoinedSeq: 1, UpdatedAt: 699_999, Type: 1, MemberCount: 2, InviteMode: 1, Status: 1, MinSeq: 1, ChannelUpdatedAt: 699_999, LastMsgAt: 699_999},
	}
	inc, err := svc.SyncConversations(ctx, "alice", &syncv1.SyncConversationsReq{SinceTs: 1_000_000})
	if err != nil {
		t.Fatal(err)
	}
	if fs.lastConvThreshold != 700_000 {
		t.Errorf("threshold = %d, want 700000", fs.lastConvThreshold)
	}
	if len(inc.Conversations) != 2 {
		t.Fatalf("增量会话数 = %d, want 2: %+v", len(inc.Conversations), inc.Conversations)
	}
	if inc.Conversations[0].Cid != "s:ch-new" || inc.Conversations[1].Cid != "s:uc-new" {
		t.Errorf("增量会话 = %s, %s", inc.Conversations[0].Cid, inc.Conversations[1].Cid)
	}
	// since_ts<=0 视为全量：threshold=-1，包含所有行（即使 updated_at=0）。
	all, err := svc.SyncConversations(ctx, "alice", &syncv1.SyncConversationsReq{SinceTs: 0})
	if err != nil || len(all.Conversations) != 4 || fs.lastConvThreshold != -1 {
		t.Errorf("全量响应 len=%d threshold=%d err=%v", len(all.Conversations), fs.lastConvThreshold, err)
	}
}

func TestSyncConversationsErrorsAndHandler(t *testing.T) {
	ctx := context.Background()
	fs := newFakeStore()
	svc := newTestService(t, fs)

	if _, err := svc.SyncConversations(ctx, "", &syncv1.SyncConversationsReq{}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Errorf("空 uid err = %v", err)
	}
	if _, err := svc.SyncConversations(ctx, "alice", nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Errorf("nil req err = %v", err)
	}
	var nilSvc *Service
	if _, err := nilSvc.SyncConversations(ctx, "alice", &syncv1.SyncConversationsReq{}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Errorf("nil Service err = %v", err)
	}

	// 非法游标：参数错误且不查询存储。
	for _, bad := range []string{"!!!not-base64", "bm90LWpzb24", encodeConvCursor(ConvCursor{Pinned: 0, PinnedAt: 1, SortAt: 2, Cid: ""})} {
		if _, err := svc.SyncConversations(ctx, "alice", &syncv1.SyncConversationsReq{Cursor: bad}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
			t.Errorf("非法游标 %q err = %v", bad, err)
		}
	}

	// 各种依赖错误。
	fs.failConvs = errors.New("db down")
	if _, err := svc.SyncConversations(ctx, "alice", &syncv1.SyncConversationsReq{}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Errorf("ListConversations 错误 err = %v", err)
	}
	fs.failConvs = nil

	fs.convRows = []sqlcgen.ListUserConversationsSinceRow{{
		Cid: "s:alice:bob", ConvType: 1, PeerUid: "bob", JoinedSeq: 1, UpdatedAt: 10,
		Type: 1, MemberCount: 2, InviteMode: 1, Status: 1, MinSeq: 1, MaxSeq: 2,
		LastMsgSeq: 2, ChannelUpdatedAt: 20,
	}}
	fs.failPeerRead = errors.New("peer db down")
	if _, err := svc.SyncConversations(ctx, "alice", &syncv1.SyncConversationsReq{}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Errorf("PeerReadSeq 错误 err = %v", err)
	}
	fs.failPeerRead = nil

	fs.failMessage = errors.New("msg db down")
	if _, err := svc.SyncConversations(ctx, "alice", &syncv1.SyncConversationsReq{}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Errorf("MessageBySeq 错误 err = %v", err)
	}
	fs.failMessage = nil
	// 消息不存在时 LastMsg 为空，不报错。
	fs.convRows[0].LastMsgSeq = 0

	fs.convRows = append(fs.convRows, sqlcgen.ListUserConversationsSinceRow{
		Cid: "g:100", ConvType: 2, JoinedSeq: 1, UpdatedAt: 10, Type: 2,
		MemberCount: 2, InviteMode: 1, Status: 1, MinSeq: 1, MaxSeq: 2,
		ChannelUpdatedAt: 20,
	})
	fs.failMember = errors.New("member db down")
	if _, err := svc.SyncConversations(ctx, "alice", &syncv1.SyncConversationsReq{}); !errs.IsCode(err, commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Errorf("ChannelMember 错误 err = %v", err)
	}
	fs.failMember = nil

	// Handler。
	if _, err := svc.HandleSyncConversations(ctx, nil); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Errorf("Handler nil err = %v", err)
	}
	if _, err := svc.HandleSyncConversations(ctx, &logic.Request{UID: "alice", Body: []byte{0xff}}); !errs.IsCode(err, commonv1.Code_CODE_INVALID_PARAM) {
		t.Errorf("Handler 非法 body err = %v", err)
	}
	body, _ := proto.Marshal(&syncv1.SyncConversationsReq{Limit: 10})
	pb, err := svc.HandleSyncConversations(ctx, &logic.Request{UID: "alice", Body: body})
	if err != nil {
		t.Fatalf("Handler: %v", err)
	}
	resp, ok := pb.(*syncv1.SyncConversationsResp)
	if !ok || len(resp.Conversations) != 2 || resp.SyncTs != testNow.UnixMilli() {
		t.Errorf("Handler 响应 = %T %+v", pb, pb)
	}
}

func TestConstructorsAndHelpers(t *testing.T) {
	if _, err := New(Options{}); err == nil {
		t.Error("缺 Store 应报错")
	}
	if _, err := NewMySQLStore(nil); err == nil {
		t.Error("NewMySQLStore(nil) 应报错")
	}
	// limit 钳制辅助。
	if clampLimit(0, 500) != 500 || clampLimit(10, 500) != 10 || clampLimit(501, 500) != 500 || clampLimit(math.MaxUint32, 200) != 200 {
		t.Error("clampLimit 行为不符")
	}
	// visibleStart / isTruncated 边界。
	if got := visibleStart(1, 0, 0); got != 1 {
		t.Errorf("visibleStart(1,0,0) = %d", got)
	}
	if got := visibleStart(2, 5, 3); got != 5 {
		t.Errorf("visibleStart(2,5,3) = %d, want 5", got)
	}
	if got := visibleStart(1, 1, 5); got != 6 {
		t.Errorf("visibleStart(1,1,5) = %d, want 6", got)
	}
	if got := visibleStart(1, 1, math.MaxUint64); got != math.MaxUint64 {
		t.Errorf("visibleStart clear 溢出 = %d", got)
	}
	if isTruncated(1, 0) || isTruncated(2, 1) || !isTruncated(3, 1) || isTruncated(1, math.MaxUint64) {
		t.Error("isTruncated 边界错误")
	}
	if _, ok := nextSeq(math.MaxUint64); ok {
		t.Error("nextSeq(MaxUint64) 应返回 false")
	}
	if null := nullStringBytes(sql.NullString{}); null != nil {
		t.Error("无效 NullString 应返回 nil")
	}
	if b := nullStringBytes(sql.NullString{String: "x", Valid: true}); string(b) != "x" {
		t.Errorf("nullStringBytes = %q", b)
	}
	if ev := messageFromDB(&sqlcgen.Message{Cid: "c", Seq: 1, Content: sql.NullString{}}); ev.Content != nil {
		t.Error("空 content 应为 nil")
	}
	// 游标编码/解码与排序键辅助。
	cur := ConvCursor{Pinned: 1, PinnedAt: 111, SortAt: 222, Cid: "g:1"}
	enc := encodeConvCursor(cur)
	got, err := decodeConvCursor(enc)
	if err != nil || got != cur {
		t.Errorf("游标 round-trip = %+v, %v", got, err)
	}
	if _, err := decodeConvCursor("!!!"); err == nil {
		t.Error("非法 base64 应报错")
	}
	if _, err := decodeConvCursor(base64.RawURLEncoding.EncodeToString([]byte("{"))); err == nil {
		t.Error("非法 JSON 应报错")
	}
	if _, err := decodeConvCursor(encodeConvCursor(ConvCursor{Cid: ""})); err == nil {
		t.Error("缺少 cid 应报错")
	}
	if _, err := decodeConvCursor(encodeConvCursor(ConvCursor{Pinned: 2, Cid: "c"})); err == nil {
		t.Error("非法 pinned 应报错")
	}
	if got := sortAtForRow(&sqlcgen.ListUserConversationsSinceRow{LastMsgAt: 0, ChannelCreatedAt: 50}); got != 50 {
		t.Errorf("空会话 sortAt = %d, want 50", got)
	}
	if got := sortAtForRow(&sqlcgen.ListUserConversationsSinceRow{LastMsgAt: 80, ChannelCreatedAt: 50}); got != 80 {
		t.Errorf("有消息 sortAt = %d, want 80", got)
	}
	row := &sqlcgen.ListUserConversationsSinceRow{Cid: "g:1", Pinned: 2, PinnedAt: 9, LastMsgAt: 7}
	if c := convCursorFromRow(row); c != (ConvCursor{Pinned: 1, PinnedAt: 9, SortAt: 7, Cid: "g:1"}) {
		t.Errorf("convCursorFromRow = %+v", c)
	}
}
