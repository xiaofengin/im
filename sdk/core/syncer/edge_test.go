package syncer

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/xiaofeng/im/sdk/core/store"
	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
)

func TestSyncAll(t *testing.T) {
	q := newQueuedRequester()
	q.responses[framev1.Cmd_CMD_SYNC_USER_EVENTS] = []proto.Message{
		&syncv1.SyncUserEventsResp{Truncated: true, MinSeq: 1, MaxSeq: 1, Events: []*eventv1.Event{{UserSeq: 1}}},
	}
	q.responses[framev1.Cmd_CMD_SYNC_CONVERSATIONS] = []proto.Message{
		&syncv1.SyncConversationsResp{SyncTs: 100, Conversations: []*channelv1.Conversation{{Cid: "g:1", StartSeq: 1}}},
	}
	q.responses[framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS] = []proto.Message{
		&syncv1.SyncChannelEventsResp{MaxSeq: 1, Events: []*eventv1.Event{{Cid: "g:1", ChannelSeq: 1}}},
	}
	s, st := newTestSyncer(t, q, noopApplier{}, Options{})
	if err := s.SyncAll(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got, _ := st.Meta(context.Background(), "user_seq"); got != "1" {
		t.Fatalf("user_seq = %q", got)
	}
	if got, _ := st.Meta(context.Background(), "conv_sync_ts"); got != "100" {
		t.Fatalf("conv_sync_ts = %q", got)
	}
	conv, _ := st.GetConversation(context.Background(), "g:1")
	if conv.SyncedSeq != 1 {
		t.Fatalf("synced_seq = %d", conv.SyncedSeq)
	}
}

func TestSyncChannelsEmpty(t *testing.T) {
	s, _ := newTestSyncer(t, newQueuedRequester(), nil, Options{})
	if err := s.SyncChannels(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
}

func TestMetaValidationAndFullConversations(t *testing.T) {
	q := newQueuedRequester()
	q.responses[framev1.Cmd_CMD_SYNC_CONVERSATIONS] = []proto.Message{&syncv1.SyncConversationsResp{SyncTs: 100}}
	s, st := newTestSyncer(t, q, nil, Options{})
	if err := st.SetMeta(context.Background(), "user_seq", "bad"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SyncUserEvents(context.Background()); err == nil {
		t.Fatal("非法 user_seq 应报错")
	}
	if err := st.SetMeta(context.Background(), "conv_sync_ts", "bad"); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncConversations(context.Background(), false); err == nil {
		t.Fatal("非法 conv_sync_ts 应报错")
	}
	if err := s.SyncConversations(context.Background(), true); err != nil {
		t.Fatal(err)
	}
}

func TestLatestPageEmptyAndEmptyHistory(t *testing.T) {
	q := newQueuedRequester()
	q.responses[framev1.Cmd_CMD_GET_MESSAGES] = []proto.Message{&syncv1.GetMessagesResp{}}
	q.responses[framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS] = []proto.Message{&syncv1.SyncChannelEventsResp{}}
	s, st := newTestSyncer(t, q, nil, Options{})
	if err := st.UpsertConversation(context.Background(), &store.Conversation{CID: "g:1", MaxSeq: 250, SyncedSeq: 0}); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncChannel(context.Background(), "g:1"); err != nil {
		t.Fatal(err)
	}
	if err := st.AddHistoryGaps(context.Background(), []store.HistoryGap{{CID: "g:1", FromSeq: 5, ToSeq: 10}}); err != nil {
		t.Fatal(err)
	}
	if err := s.LoadHistoryGap(context.Background(), store.HistoryGap{CID: "g:1", FromSeq: 5, ToSeq: 10}); err != nil {
		t.Fatal(err)
	}
	gaps, _ := st.ListHistoryGaps(context.Background(), "g:1")
	if len(gaps) != 0 {
		t.Fatalf("空历史页未删除空洞: %+v", gaps)
	}
}

func TestPaginationNoProgressAndMismatch(t *testing.T) {
	q := newQueuedRequester()
	q.responses[framev1.Cmd_CMD_SYNC_USER_EVENTS] = []proto.Message{&syncv1.SyncUserEventsResp{HasMore: true}}
	s, _ := newTestSyncer(t, q, nil, Options{})
	if _, err := s.SyncUserEvents(context.Background()); err == nil {
		t.Fatal("用户事件空页未推进应报错")
	}

	q2 := newQueuedRequester()
	q2.responses[framev1.Cmd_CMD_SYNC_CONVERSATIONS] = []proto.Message{&syncv1.SyncConversationsResp{SyncTs: 100, NextCursor: "same"}}
	s2, _ := newTestSyncer(t, q2, nil, Options{})
	if err := s2.SyncConversations(context.Background(), true); err == nil {
		t.Fatal("会话游标不推进应报错")
	}

	q3 := newQueuedRequester()
	q3.responses[framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS] = []proto.Message{
		&syncv1.SyncChannelEventsResp{Events: []*eventv1.Event{{Cid: "other", ChannelSeq: 1}}},
	}
	s3, st3 := newTestSyncer(t, q3, nil, Options{})
	if err := st3.UpsertConversation(context.Background(), &store.Conversation{CID: "g:1"}); err != nil {
		t.Fatal(err)
	}
	if err := s3.SyncChannel(context.Background(), "g:1"); err == nil {
		t.Fatal("cid 不匹配应报错")
	}
}

func TestHistoryGapNoProgress(t *testing.T) {
	q := newQueuedRequester()
	q.responses[framev1.Cmd_CMD_GET_MESSAGES] = []proto.Message{
		&syncv1.GetMessagesResp{HasMore: true, Messages: []*messagev1.Message{{Cid: "g:1", Seq: 5, MsgId: 5, ClientMsgId: "m5", SenderUid: "u1", Type: 1, Content: mustText(t, "x"), Status: 1}}},
		&syncv1.GetMessagesResp{HasMore: true, Messages: []*messagev1.Message{{Cid: "g:1", Seq: 5, MsgId: 5, ClientMsgId: "m5", SenderUid: "u1", Type: 1, Content: mustText(t, "x"), Status: 1}}},
	}
	s, st := newTestSyncer(t, q, nil, Options{})
	if err := st.AddHistoryGaps(context.Background(), []store.HistoryGap{{CID: "g:1", FromSeq: 5, ToSeq: 10}}); err != nil {
		t.Fatal(err)
	}
	if err := s.LoadHistoryGap(context.Background(), store.HistoryGap{CID: "g:1", FromSeq: 5, ToSeq: 10}); err == nil {
		t.Fatal("历史分页不推进应报错")
	}
}

func TestRequestErrors(t *testing.T) {
	failure := errors.New("network")
	requester := requesterFunc(func(context.Context, framev1.Cmd, proto.Message, proto.Message) error { return failure })
	s, _ := newTestSyncer(t, requester, nil, Options{})
	if _, err := s.SyncUserEvents(context.Background()); !errors.Is(err, failure) {
		t.Fatalf("请求错误 = %v", err)
	}
	if err := s.SyncConversations(context.Background(), true); !errors.Is(err, failure) {
		t.Fatalf("会话请求错误 = %v", err)
	}
	if err := s.SyncChannel(context.Background(), "g:1"); !errors.Is(err, failure) {
		t.Fatalf("频道请求错误 = %v", err)
	}
}
