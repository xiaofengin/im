package syncer

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/xiaofeng/im/sdk/core/store"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
)

func TestSyncChannelTruncatedSkipsExpiredRangeWithoutGapOrRefetch(t *testing.T) {
	q := newQueuedRequester()
	q.responses[framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS] = []proto.Message{
		&syncv1.SyncChannelEventsResp{
			Truncated: true, StartSeq: 50, MaxSeq: 52, HasMore: false,
			Events: []*eventv1.Event{
				{Cid: "g:exp", ChannelSeq: 50}, {Cid: "g:exp", ChannelSeq: 51}, {Cid: "g:exp", ChannelSeq: 52},
			},
		},
		&syncv1.SyncChannelEventsResp{
			Truncated: false, StartSeq: 50, MaxSeq: 53, HasMore: false,
			Events: []*eventv1.Event{{Cid: "g:exp", ChannelSeq: 53}},
		},
	}
	a := &recordingApplier{}
	s, st := newTestSyncer(t, q, a, Options{LargeGapThreshold: 1000})
	ctx := context.Background()
	if err := st.UpsertConversation(ctx, &store.Conversation{CID: "g:exp", MaxSeq: 52, SyncedSeq: 5, StartSeq: 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.SyncChannel(ctx, "g:exp"); err != nil {
		t.Fatalf("截断同步不应当作空洞报错: %v", err)
	}
	conv, err := st.GetConversation(ctx, "g:exp")
	if err != nil {
		t.Fatal(err)
	}
	if conv.SyncedSeq != 52 || conv.StartSeq != 50 {
		t.Fatalf("截断后会话游标异常: synced=%d start=%d, 期望 52/50", conv.SyncedSeq, conv.StartSeq)
	}
	gaps, err := st.ListHistoryGaps(ctx, "g:exp")
	if err != nil || len(gaps) != 0 {
		t.Fatalf("已过期被清理区间 6..49 不应记为历史空洞: gaps=%v err=%v", gaps, err)
	}
	reqs := q.requestsOf(framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS)
	if len(reqs) != 1 {
		t.Fatalf("首次截断应只发 1 次同步请求，实际 %d", len(reqs))
	}

	// 再同步一条：应从 52 之后继续拉，绝不回头重拉 6..49
	if err := s.SyncChannel(ctx, "g:exp"); err != nil {
		t.Fatalf("截断后增量同步失败: %v", err)
	}
	reqs = q.requestsOf(framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS)
	if len(reqs) != 2 || reqs[1].(*syncv1.SyncChannelEventsReq).AfterSeq != 52 {
		t.Fatalf("第二次同步请求游标异常: %+v", reqs[1])
	}
}
