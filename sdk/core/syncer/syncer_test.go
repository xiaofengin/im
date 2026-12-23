package syncer

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/xiaofeng/im/sdk/core/store"
	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
)

type requesterFunc func(context.Context, framev1.Cmd, proto.Message, proto.Message) error

func (f requesterFunc) Request(ctx context.Context, cmd framev1.Cmd, req, resp proto.Message) error {
	return f(ctx, cmd, req, resp)
}

type queuedRequester struct {
	mu        sync.Mutex
	responses map[framev1.Cmd][]proto.Message
	requests  map[framev1.Cmd][]proto.Message
	last      map[framev1.Cmd]proto.Message
}

func newQueuedRequester() *queuedRequester {
	return &queuedRequester{responses: make(map[framev1.Cmd][]proto.Message), requests: make(map[framev1.Cmd][]proto.Message), last: make(map[framev1.Cmd]proto.Message)}
}

func (q *queuedRequester) Request(_ context.Context, cmd framev1.Cmd, req, resp proto.Message) error {
	q.mu.Lock()
	q.requests[cmd] = append(q.requests[cmd], proto.Clone(req))
	queue := q.responses[cmd]
	if len(queue) == 0 {
		last := q.last[cmd]
		q.mu.Unlock()
		if last == nil {
			return errors.New("no response")
		}
		proto.Merge(resp, last)
		return nil
	}
	q.responses[cmd] = queue[1:]
	q.last[cmd] = queue[0]
	q.mu.Unlock()
	proto.Merge(resp, queue[0])
	return nil
}

func (q *queuedRequester) requestsOf(cmd framev1.Cmd) []proto.Message {
	q.mu.Lock()
	defer q.mu.Unlock()
	return append([]proto.Message(nil), q.requests[cmd]...)
}

type recordingApplier struct {
	mu          sync.Mutex
	userSeqs    []uint64
	channelSeqs []uint64
}

func (a *recordingApplier) ApplyUserEvent(_ context.Context, ev *eventv1.Event) error {
	a.mu.Lock()
	a.userSeqs = append(a.userSeqs, ev.UserSeq)
	a.mu.Unlock()
	return nil
}

func (a *recordingApplier) ApplyChannelEvent(_ context.Context, ev *eventv1.Event) error {
	a.mu.Lock()
	a.channelSeqs = append(a.channelSeqs, ev.ChannelSeq)
	a.mu.Unlock()
	return nil
}

func newTestSyncer(t *testing.T, requester Requester, applier Applier, opts Options) (*Syncer, *store.Store) {
	t.Helper()
	st, err := store.Open(context.Background(), t.TempDir(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	s, err := New(requester, st, applier, opts)
	if err != nil {
		t.Fatal(err)
	}
	return s, st
}

func TestSyncUserEventsPaginationAndTruncated(t *testing.T) {
	q := newQueuedRequester()
	q.responses[framev1.Cmd_CMD_SYNC_USER_EVENTS] = []proto.Message{
		&syncv1.SyncUserEventsResp{Truncated: true, MinSeq: 6, MaxSeq: 7, HasMore: true,
			Events: []*eventv1.Event{{UserSeq: 6}, {UserSeq: 7}}},
		&syncv1.SyncUserEventsResp{MaxSeq: 8, Events: []*eventv1.Event{{UserSeq: 7}, {UserSeq: 8}}},
	}
	a := &recordingApplier{}
	s, st := newTestSyncer(t, q, a, Options{})
	if err := st.SetMeta(context.Background(), "user_seq", "5"); err != nil {
		t.Fatal(err)
	}
	truncated, err := s.SyncUserEvents(context.Background())
	if err != nil || !truncated {
		t.Fatalf("truncated=%v err=%v", truncated, err)
	}
	if len(a.userSeqs) != 3 || a.userSeqs[0] != 6 || a.userSeqs[1] != 7 || a.userSeqs[2] != 8 {
		t.Fatalf("用户事件顺序 = %v", a.userSeqs)
	}
	if got, _ := st.Meta(context.Background(), "user_seq"); got != "8" {
		t.Fatalf("user_seq = %q", got)
	}
}

func TestSyncConversationsPaginationAndBaseline(t *testing.T) {
	q := newQueuedRequester()
	last := &messagev1.Message{Cid: "g:1", Seq: 9, MsgId: 99, ClientMsgId: "m9", SenderUid: "u1", Type: 1,
		Content: mustText(t, "last"), Status: 1, CreatedAt: 99}
	q.responses[framev1.Cmd_CMD_SYNC_CONVERSATIONS] = []proto.Message{
		&syncv1.SyncConversationsResp{SyncTs: 100, NextCursor: "next",
			Conversations: []*channelv1.Conversation{{Cid: "g:1", StartSeq: 5, LastMsg: last}, {Cid: "g:2", StartSeq: 1}}},
		&syncv1.SyncConversationsResp{SyncTs: 100, Conversations: []*channelv1.Conversation{{Cid: "g:3", StartSeq: 1}}},
	}
	s, st := newTestSyncer(t, q, noopApplier{}, Options{})
	if err := st.UpsertConversation(context.Background(), &store.Conversation{CID: "g:1", SyncedSeq: 20}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetMeta(context.Background(), "conv_sync_ts", "50"); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncConversations(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	requests := q.requestsOf(framev1.Cmd_CMD_SYNC_CONVERSATIONS)
	if len(requests) != 2 || requests[0].(*syncv1.SyncConversationsReq).SinceTs != 50 || requests[1].(*syncv1.SyncConversationsReq).Cursor != "next" {
		t.Fatalf("会话分页请求 = %+v", requests)
	}
	conv, err := st.GetConversation(context.Background(), "g:1")
	if err != nil || conv.SyncedSeq != 20 {
		t.Fatalf("已有频道游标 = %d, %v", conv.SyncedSeq, err)
	}
	conv, _ = st.GetConversation(context.Background(), "g:3")
	if conv == nil {
		t.Fatal("g:3 未写入")
	}
	if _, err := st.GetMessage(context.Background(), "g:1", 9); err != nil {
		t.Fatalf("最后消息未写入: %v", err)
	}
	if got, _ := st.Meta(context.Background(), "conv_sync_ts"); got != "100" {
		t.Fatalf("conv_sync_ts = %q", got)
	}
}

func TestSyncChannelNormalTruncatedAndNoProgress(t *testing.T) {
	q := newQueuedRequester()
	q.responses[framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS] = []proto.Message{
		&syncv1.SyncChannelEventsResp{MaxSeq: 3, HasMore: true,
			Events: []*eventv1.Event{{Cid: "g:1", ChannelSeq: 2}, {Cid: "g:1", ChannelSeq: 3}}},
		&syncv1.SyncChannelEventsResp{MaxSeq: 4, Events: []*eventv1.Event{{Cid: "g:1", ChannelSeq: 2}, {Cid: "g:1", ChannelSeq: 4}}},
	}
	a := &recordingApplier{}
	s, st := newTestSyncer(t, q, a, Options{})
	if err := st.UpsertConversation(context.Background(), &store.Conversation{CID: "g:1", MaxSeq: 4, SyncedSeq: 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncChannel(context.Background(), "g:1"); err != nil {
		t.Fatal(err)
	}
	conv, _ := st.GetConversation(context.Background(), "g:1")
	if conv.SyncedSeq != 4 || len(a.channelSeqs) != 3 {
		t.Fatalf("synced=%d events=%v", conv.SyncedSeq, a.channelSeqs)
	}

	q2 := newQueuedRequester()
	q2.responses[framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS] = []proto.Message{
		&syncv1.SyncChannelEventsResp{Truncated: true, StartSeq: 5, MaxSeq: 5,
			Events: []*eventv1.Event{{Cid: "g:2", ChannelSeq: 5}}},
	}
	s2, st2 := newTestSyncer(t, q2, noopApplier{}, Options{})
	if err := st2.UpsertConversation(context.Background(), &store.Conversation{CID: "g:2", MaxSeq: 5, SyncedSeq: 0}); err != nil {
		t.Fatal(err)
	}
	if err := s2.SyncChannel(context.Background(), "g:2"); err != nil {
		t.Fatal(err)
	}
	conv2, _ := st2.GetConversation(context.Background(), "g:2")
	if conv2.SyncedSeq != 5 {
		t.Fatalf("截断后 synced_seq = %d", conv2.SyncedSeq)
	}

	q3 := newQueuedRequester()
	q3.responses[framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS] = []proto.Message{&syncv1.SyncChannelEventsResp{HasMore: true}}
	s3, st3 := newTestSyncer(t, q3, noopApplier{}, Options{})
	if err := st3.UpsertConversation(context.Background(), &store.Conversation{CID: "g:3"}); err != nil {
		t.Fatal(err)
	}
	if err := s3.SyncChannel(context.Background(), "g:3"); err == nil {
		t.Fatal("空页未推进应报错")
	}
}

type failingApplier struct {
	recordingApplier
	fail bool
}

func (a *failingApplier) ApplyChannelEvent(ctx context.Context, ev *eventv1.Event) error {
	if a.fail && ev.ChannelSeq == 2 {
		return errors.New("apply failed")
	}
	return a.recordingApplier.ApplyChannelEvent(ctx, ev)
}

func TestApplyErrorKeepsCursorAndResume(t *testing.T) {
	q := newQueuedRequester()
	q.responses[framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS] = []proto.Message{
		&syncv1.SyncChannelEventsResp{MaxSeq: 3, Events: []*eventv1.Event{{Cid: "g:1", ChannelSeq: 2}, {Cid: "g:1", ChannelSeq: 3}}},
	}
	a := &failingApplier{fail: true}
	s, st := newTestSyncer(t, q, a, Options{})
	if err := st.UpsertConversation(context.Background(), &store.Conversation{CID: "g:1", MaxSeq: 3, SyncedSeq: 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncChannel(context.Background(), "g:1"); err == nil {
		t.Fatal("应用失败应返回错误")
	}
	conv, _ := st.GetConversation(context.Background(), "g:1")
	if conv.SyncedSeq != 1 {
		t.Fatalf("失败后游标被推进: %d", conv.SyncedSeq)
	}
	a.fail = false
	if err := s.SyncChannel(context.Background(), "g:1"); err != nil {
		t.Fatal(err)
	}
	conv, _ = st.GetConversation(context.Background(), "g:1")
	if conv.SyncedSeq != 3 {
		t.Fatalf("恢复后游标 = %d", conv.SyncedSeq)
	}
}

func TestApplyRealtimeFillsGap(t *testing.T) {
	q := newQueuedRequester()
	q.responses[framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS] = []proto.Message{
		&syncv1.SyncChannelEventsResp{MaxSeq: 3,
			Events: []*eventv1.Event{{Cid: "g:1", ChannelSeq: 2}, {Cid: "g:1", ChannelSeq: 3}}},
	}
	a := &recordingApplier{}
	s, st := newTestSyncer(t, q, a, Options{})
	if err := st.UpsertConversation(context.Background(), &store.Conversation{CID: "g:1", MaxSeq: 3, SyncedSeq: 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.ApplyRealtime(context.Background(), &eventv1.Event{Cid: "g:1", ChannelSeq: 3}); err != nil {
		t.Fatal(err)
	}
	if len(a.channelSeqs) != 2 || a.channelSeqs[0] != 2 || a.channelSeqs[1] != 3 {
		t.Fatalf("实时补拉事件 = %v", a.channelSeqs)
	}
	if err := s.ApplyRealtime(context.Background(), &eventv1.Event{Cid: "g:1", ChannelSeq: 3}); err != nil {
		t.Fatal(err)
	}
	if len(a.channelSeqs) != 2 {
		t.Fatalf("重复实时事件被重复应用: %v", a.channelSeqs)
	}
}

func TestLargeGapLatestPageAndLoadGap(t *testing.T) {
	q := newQueuedRequester()
	q.responses[framev1.Cmd_CMD_GET_MESSAGES] = []proto.Message{
		&syncv1.GetMessagesResp{StartSeq: 1, Messages: []*messagev1.Message{
			{Cid: "g:1", Seq: 240, MsgId: 240, ClientMsgId: "m240", SenderUid: "u1", Type: 1, Content: mustText(t, "240"), Status: 1},
			{Cid: "g:1", Seq: 245, MsgId: 245, ClientMsgId: "m245", SenderUid: "u1", Type: 1, Content: mustText(t, "245"), Status: 1},
			{Cid: "g:1", Seq: 250, MsgId: 250, ClientMsgId: "m250", SenderUid: "u1", Type: 1, Content: mustText(t, "250"), Status: 1},
		}},
	}
	s, st := newTestSyncer(t, q, noopApplier{}, Options{})
	if err := st.UpsertConversation(context.Background(), &store.Conversation{CID: "g:1", MaxSeq: 250, SyncedSeq: 0}); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncChannel(context.Background(), "g:1"); err != nil {
		t.Fatal(err)
	}
	conv, _ := st.GetConversation(context.Background(), "g:1")
	if conv.SyncedSeq != 250 {
		t.Fatalf("大空洞后 synced_seq = %d", conv.SyncedSeq)
	}
	gaps, err := st.ListHistoryGaps(context.Background(), "g:1")
	if err != nil || len(gaps) != 1 || gaps[0].FromSeq != 1 || gaps[0].ToSeq != 249 {
		t.Fatalf("history_gaps = %+v, %v", gaps, err)
	}
	if len(q.requestsOf(framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS)) != 0 {
		t.Fatal("大空洞不应逐页拉取全部频道事件")
	}

	q.responses[framev1.Cmd_CMD_GET_MESSAGES] = []proto.Message{
		&syncv1.GetMessagesResp{HasMore: true, Messages: messageRange("g:1", 1, 100)},
		&syncv1.GetMessagesResp{Messages: messageRange("g:1", 101, 249)},
	}
	if err := s.LoadHistoryGap(context.Background(), gaps[0]); err != nil {
		t.Fatal(err)
	}
	gaps, _ = st.ListHistoryGaps(context.Background(), "g:1")
	if len(gaps) != 0 {
		t.Fatalf("补齐后空洞未删除: %+v", gaps)
	}
	if _, err := st.GetMessage(context.Background(), "g:1", 1); err != nil {
		t.Fatalf("首条历史消息未写入: %v", err)
	}
	if _, err := st.GetMessage(context.Background(), "g:1", 249); err != nil {
		t.Fatalf("末条历史消息未写入: %v", err)
	}
}

func TestSyncChannelsPriorityAndConcurrency(t *testing.T) {
	q := newQueuedRequester()
	q.responses[framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS] = []proto.Message{&syncv1.SyncChannelEventsResp{MaxSeq: 0}}
	s, st := newTestSyncer(t, q, noopApplier{}, Options{OpenCIDs: []string{"g:6", "g:7"}, MaxConcurrent: 2})
	for i := 1; i <= 8; i++ {
		cid := fmt.Sprintf("g:%d", i)
		if err := st.UpsertConversation(context.Background(), &store.Conversation{CID: cid}); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.SyncChannels(context.Background(), s.opts.OpenCIDs); err != nil {
		t.Fatal(err)
	}
	if got := len(q.requestsOf(framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS)); got != 8 {
		t.Fatalf("懒加载请求数 = %d", got)
	}
	requests := q.requestsOf(framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS)
	firstTwo := map[string]bool{
		requests[0].(*syncv1.SyncChannelEventsReq).Cid: true,
		requests[1].(*syncv1.SyncChannelEventsReq).Cid: true,
	}
	if !firstTwo["g:6"] || !firstTwo["g:7"] {
		t.Fatalf("优先级错误: %v %v", requests[0], requests[1])
	}
}

func TestValidation(t *testing.T) {
	if _, err := New(nil, nil, nil, Options{}); err == nil {
		t.Fatal("nil 依赖应报错")
	}
	st, err := store.Open(context.Background(), t.TempDir(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := New(requesterFunc(func(context.Context, framev1.Cmd, proto.Message, proto.Message) error { return nil }),
		st, nil, Options{MaxConcurrent: -1}); err == nil {
		t.Fatal("负并发应报错")
	}
	s, _ := New(newQueuedRequester(), st, nil, Options{})
	if err := s.ApplyRealtime(context.Background(), nil); err == nil {
		t.Fatal("nil 实时事件应报错")
	}
	if err := s.LoadHistoryGap(context.Background(), store.HistoryGap{}); err == nil {
		t.Fatal("非法空洞应报错")
	}
}

func messageRange(cid string, from, to uint64) []*messagev1.Message {
	var out []*messagev1.Message
	for seq := from; seq <= to; seq++ {
		out = append(out, &messagev1.Message{Cid: cid, Seq: seq, MsgId: seq, ClientMsgId: fmt.Sprintf("m%d", seq),
			SenderUid: "u1", Type: 1, Content: []byte{0x0a, 0x01, 0x78}, Status: 1})
	}
	return out
}

func mustText(t *testing.T, text string) []byte {
	t.Helper()
	data, err := proto.Marshal(&messagev1.TextContent{Text: text})
	if err != nil {
		t.Fatal(err)
	}
	return data
}
