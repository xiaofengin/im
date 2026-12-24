package api

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/xiaofeng/im/sdk/core/store"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
)

func TestGetMessagesLocalExpiredHint(t *testing.T) {
	srv := startAPIServer(t)
	defer srv.Close()
	cfg, _ := proto.Marshal(&framev1.SDKConfig{WsUrls: []string{"ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"}, HeartbeatSec: 30})
	c, err := NewClient(cfg, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer c.cleanup(false)
	c.SetTokenProvider(tokenProvider("token"))
	loginCB := newTestCallback()
	c.Login("alice", loginCB)
	loginCB.wait(t)

	ctx := context.Background()
	upsertConv := func(startSeq, clearSeq uint64) {
		if err := c.store.UpsertConversation(ctx, &store.Conversation{CID: "g:exp", Type: 2, StartSeq: startSeq, ClearSeq: clearSeq, MaxSeq: 11, SyncedSeq: 11}); err != nil {
			t.Fatal(err)
		}
	}
	ins := func(seq uint64) {
		if err := c.store.InsertMessages(ctx, []store.Message{{CID: "g:exp", Seq: seq, ClientMsgID: fmt.Sprintf("m-%d", seq), SenderUID: "bob", Type: 1, Status: 1, CreatedAt: 1}}); err != nil {
			t.Fatal(err)
		}
	}
	localQuery := func() *syncv1.GetMessagesResp {
		cb := newTestCallback()
		c.GetMessagesLocal(mustPB(t, &syncv1.GetMessagesReq{Cid: "g:exp", Direction: syncv1.PageDirection_PAGE_BEFORE, Limit: 20}), cb)
		var out syncv1.GetMessagesResp
		if err := proto.Unmarshal(cb.wait(t), &out); err != nil {
			t.Fatal(err)
		}
		return &out
	}

	upsertConv(1, 0)
	ins(10)
	ins(11)
	if r := localQuery(); r.Expired {
		t.Fatalf("未截断（StartSeq=1）不应提示 Expired: %+v", r)
	}

	upsertConv(10, 0)
	if r := localQuery(); !r.Expired || len(r.Messages) != 2 {
		t.Fatalf("加载到 min_seq 边界且无更早本地缓存时 Expired 应为 true: %+v", r)
	}

	// 本地仍缓存更早消息（seq=5 < StartSeq）时不提示已过期
	ins(5)
	if r := localQuery(); r.Expired {
		t.Fatalf("本地仍有更早缓存消息时不应标记 Expired: %+v", r)
	}

	// 用户自身 clear_seq=12 高于 StartSeq-1：边界来自用户清空而非服务端过期，不提示 Expired
	upsertConv(10, 12)
	if r := localQuery(); r.Expired {
		t.Fatalf("用户 clear_seq 边界不应提示服务端已过期: %+v", r)
	}
}
