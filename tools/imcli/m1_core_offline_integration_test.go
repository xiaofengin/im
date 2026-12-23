//go:build integration

package main

import (
	"context"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	coreevent "github.com/xiaofeng/im/sdk/core/event"
	"github.com/xiaofeng/im/sdk/core/store"
	"github.com/xiaofeng/im/sdk/core/syncer"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/tools/imcli/internal/client"
)

func m1CoreTextContent(t *testing.T, text string) []byte {
	t.Helper()
	content, err := proto.Marshal(&messagev1.TextContent{Text: text})
	if err != nil {
		t.Fatal(err)
	}
	return content
}

func newCoreSyncer(t *testing.T, c *client.Client, st *store.Store, uid, cid string) *syncer.Syncer {
	t.Helper()
	applier, err := coreevent.NewStoreApplier(st, uid)
	if err != nil {
		t.Fatal(err)
	}
	s, err := syncer.New(c, st, applier, syncer.Options{OpenCIDs: []string{cid}})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestM1CoreOfflineEditAndRecallRecovery(t *testing.T) {
	env := newM1Env(t)
	alice, bob := env.uidBase+"a", env.uidBase+"b"
	cid := env.seedSingle(t, alice, bob)
	aliceClient := env.dial(t, alice, "alice-phone", commonv1.Platform_PLATFORM_IOS)
	bobClient := env.dial(t, bob, "bob-phone", commonv1.Platform_PLATFORM_IOS)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	first, err := aliceClient.SendText(ctx, cid, "original one", "core-offline-1")
	if err != nil {
		t.Fatal(err)
	}
	second, err := aliceClient.SendText(ctx, cid, "original two", "core-offline-2")
	if err != nil {
		t.Fatal(err)
	}
	dataDir := t.TempDir()
	st, err := store.Open(ctx, dataDir, bob)
	if err != nil {
		t.Fatalf("打开 Bob Core 数据库: %v", err)
	}
	if err := newCoreSyncer(t, bobClient, st, bob, cid).SyncAll(ctx); err != nil {
		t.Fatalf("Bob 初始 Core 同步: %v", err)
	}
	for _, seq := range []uint64{first.GetSeq(), second.GetSeq()} {
		msg, err := st.GetMessage(ctx, cid, seq)
		if err != nil || msg.Version != 0 || msg.Status != 1 {
			t.Fatalf("初始本地消息 seq=%d: %+v, %v", seq, msg, err)
		}
	}
	if err := bobClient.Close(); err != nil {
		t.Fatalf("Bob 断开连接: %v", err)
	}
	if err := st.Close(); err != nil {
		t.Fatalf("Bob 关闭数据库: %v", err)
	}

	edit := func(seq uint64, text string) {
		t.Helper()
		content := m1CoreTextContent(t, text)
		resp := &messagev1.EditMsgResp{}
		if err := aliceClient.Request(ctx, framev1.Cmd_CMD_EDIT_MSG, &messagev1.EditMsgReq{
			Cid: cid, Seq: seq, Content: content,
		}, resp); err != nil {
			t.Fatalf("离线期间编辑: %v", err)
		}
		if resp.Version != 1 {
			t.Fatalf("编辑版本 = %d", resp.Version)
		}
	}
	edit(first.GetSeq(), "edited offline")
	edit(second.GetSeq(), "edited then recalled")
	recallResp := &messagev1.RecallMsgResp{}
	if err := aliceClient.Request(ctx, framev1.Cmd_CMD_RECALL_MSG, &messagev1.RecallMsgReq{
		Cid: cid, Seq: second.GetSeq(),
	}, recallResp); err != nil {
		t.Fatalf("离线期间撤回: %v", err)
	}

	st, err = store.Open(ctx, dataDir, bob)
	if err != nil {
		t.Fatalf("重开 Bob Core 数据库: %v", err)
	}
	defer st.Close()
	bobClient = env.dial(t, bob, "bob-phone", commonv1.Platform_PLATFORM_IOS)
	coreSync := newCoreSyncer(t, bobClient, st, bob, cid)
	if err := coreSync.SyncAll(ctx); err != nil {
		t.Fatalf("Bob 离线恢复: %v", err)
	}

	edited, err := st.GetMessage(ctx, cid, first.GetSeq())
	if err != nil || edited.Status != 1 || edited.Version != 1 || edited.EditedAt == 0 ||
		string(edited.Content) != string(m1CoreTextContent(t, "edited offline")) {
		t.Fatalf("离线编辑后的本地消息 = %+v, %v", edited, err)
	}
	recalled, err := st.GetMessage(ctx, cid, second.GetSeq())
	if err != nil || recalled.Status != 2 || recalled.Version != 1 || recalled.EditedAt == 0 || recalled.Content != nil {
		t.Fatalf("离线撤回后的本地消息 = %+v, %v", recalled, err)
	}
	pages, err := st.PageMessages(ctx, cid, 0, "BEFORE", 20)
	if err != nil || len(pages) != 2 || pages[0].Seq != second.GetSeq() || pages[0].Status != 2 || pages[1].Seq != first.GetSeq() {
		t.Fatalf("恢复后的本地时间线 = %+v, %v", pages, err)
	}
	results, err := st.SearchLocal(ctx, store.SearchRequest{Keyword: "edited offline", CID: cid})
	if err != nil || len(results) != 1 || results[0].Seq != first.GetSeq() {
		t.Fatalf("编辑后的搜索 = %+v, %v", results, err)
	}
	for _, keyword := range []string{"original two", "edited then recalled"} {
		results, err = st.SearchLocal(ctx, store.SearchRequest{Keyword: keyword, CID: cid})
		if err != nil || len(results) != 0 {
			t.Fatalf("撤回后搜索 %q = %+v, %v", keyword, results, err)
		}
	}
	conv, err := st.GetConversation(ctx, cid)
	if err != nil || conv.SyncedSeq != recallResp.GetSeq() {
		t.Fatalf("恢复后的频道游标 = %+v, %v, want %d", conv, err, recallResp.GetSeq())
	}
	if err := coreSync.SyncAll(ctx); err != nil {
		t.Fatalf("重复恢复: %v", err)
	}
	recalled, err = st.GetMessage(ctx, cid, second.GetSeq())
	if err != nil || recalled.Version != 1 || recalled.Status != 2 || recalled.Content != nil {
		t.Fatalf("重复恢复改变状态: %+v, %v", recalled, err)
	}
}
