package sync

import (
	"context"
	"testing"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	"github.com/xiaofeng/im/server/internal/logic/channeltype"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
)

type fakeSyncTypes struct{ threshold uint32 }

func (f fakeSyncTypes) ByConvType(channelv1.ConvType) (channeltype.Type, bool) {
	return channeltype.Type{FullPushThreshold: f.threshold}, true
}

func TestLargeGroupConversationUsesReadMode(t *testing.T) {
	fs := newFakeStore()
	svc, err := New(Options{Store: fs, Types: fakeSyncTypes{threshold: 500}})
	if err != nil {
		t.Fatal(err)
	}
	row := sqlcgen.ListUserConversationsSinceRow{
		Cid: "g:large", Type: 2, MemberCount: 501, MsgCount: 100, ReadMsgIndex: 10,
		MinSeq: 1, JoinedSeq: 1, MaxSeq: 100, Status: 1,
	}
	conv, err := svc.buildConversation(context.Background(), "bob", &row)
	if err != nil {
		t.Fatal(err)
	}
	if conv.UnreadCount != 0 || conv.MsgCount != 100 || conv.ReadMsgIndex != 10 {
		t.Fatalf("大群读扩散摘要 = %+v", conv)
	}
	row.MemberCount = 500
	conv, err = svc.buildConversation(context.Background(), "bob", &row)
	if err != nil {
		t.Fatal(err)
	}
	if conv.UnreadCount != 90 {
		t.Fatalf("小群未读数 = %d, want 90", conv.UnreadCount)
	}
}
