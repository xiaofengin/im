package client

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/xiaofeng/im/sdk/core/sender"
	"github.com/xiaofeng/im/sdk/core/store"
	"github.com/xiaofeng/im/sdk/core/syncer"
	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
)

func textContent(t *testing.T, text string) []byte {
	t.Helper()
	data, err := proto.Marshal(&messagev1.TextContent{Text: text})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

type businessRequester struct {
	t     *testing.T
	calls []framev1.Cmd
	err   error
}

func (r *businessRequester) Err() error { return r.err }

func (r *businessRequester) Request(_ context.Context, cmd framev1.Cmd, req, resp proto.Message) error {
	r.calls = append(r.calls, cmd)
	if r.err != nil {
		return r.err
	}
	switch cmd {
	case framev1.Cmd_CMD_SEND_MSG:
		proto.Merge(resp, &messagev1.SendMsgResp{Seq: 42, MsgId: 99, CreatedAt: 12345})
	case framev1.Cmd_CMD_SYNC_CONVERSATIONS:
		proto.Merge(resp, &syncv1.SyncConversationsResp{SyncTs: 100, Conversations: []*channelv1.Conversation{{Cid: "g:1", StartSeq: 5}}})
	case framev1.Cmd_CMD_GET_CONVERSATION:
		proto.Merge(resp, &channelv1.Conversation{Cid: "g:2", StartSeq: 1})
	case framev1.Cmd_CMD_GET_MESSAGES:
		proto.Merge(resp, &syncv1.GetMessagesResp{Messages: []*messagev1.Message{{
			Cid: "g:1", Seq: 5, MsgId: 5, ClientMsgId: "m5", SenderUid: "bob", Type: 1,
			Content: textContent(r.t, "remote"), Status: 1, CreatedAt: 500,
		}}})
	case framev1.Cmd_CMD_MARK_READ:
		proto.Merge(resp, &messagev1.MarkReadResp{ReadSeq: 5})
	}
	return nil
}

func newBusiness(t *testing.T) (*Client, *store.Store, *businessRequester) {
	t.Helper()
	st, err := store.Open(context.Background(), t.TempDir(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	r := &businessRequester{t: t}
	snd, _ := sender.New(r, st, "alice")
	sync, _ := syncer.New(r, st, nil, syncer.Options{})
	c, err := NewClient(r, st, snd, sync)
	if err != nil {
		t.Fatal(err)
	}
	return c, st, r
}

func TestConversationQueries(t *testing.T) {
	c, st, r := newBusiness(t)
	resp, err := c.GetConversations(context.Background(), &syncv1.SyncConversationsReq{Limit: 1000})
	if err != nil || len(resp.Conversations) != 1 {
		t.Fatalf("会话响应 = %+v, %v", resp, err)
	}
	if _, err := c.GetConversation(context.Background(), "g:2"); err != nil {
		t.Fatal(err)
	}
	conv, err := st.GetConversation(context.Background(), "g:1")
	if err != nil || conv.SyncedSeq != 4 {
		t.Fatalf("本地会话 = %+v, %v", conv, err)
	}
	if _, err := st.GetConversation(context.Background(), "g:2"); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 2 {
		t.Fatalf("请求数 = %d", len(r.calls))
	}
}

func TestMessagesLocalAndRemote(t *testing.T) {
	c, st, _ := newBusiness(t)
	if err := st.UpsertConversation(context.Background(), &store.Conversation{CID: "g:1", ClearSeq: 2}); err != nil {
		t.Fatal(err)
	}
	messages := []store.Message{
		{CID: "g:1", Seq: 1, ClientMsgID: "m1", SenderUID: "bob", Type: 1, Content: textContent(t, "one"), Status: 1},
		{CID: "g:1", Seq: 2, ClientMsgID: "m2", SenderUID: "bob", Type: 1, Content: textContent(t, "two"), Status: 1},
		{CID: "g:1", Seq: 3, ClientMsgID: "m3", SenderUID: "bob", Type: 1, Content: textContent(t, "three"), Status: 1},
		{CID: "g:1", Seq: 4, ClientMsgID: "m4", SenderUID: "bob", Type: 1, Content: textContent(t, "four"), Status: 1},
		{CID: "g:1", Seq: 0, ClientMsgID: "pending", SenderUID: "bob", Type: 1, Content: textContent(t, "pending"), Status: 1, SendStatus: 1},
	}
	if err := st.InsertMessages(context.Background(), messages); err != nil {
		t.Fatal(err)
	}
	if err := st.HideMessage(context.Background(), "g:1", 2); err != nil {
		t.Fatal(err)
	}
	got, err := c.GetMessagesLocal(context.Background(), GetMessagesReq{CID: "g:1"})
	if err != nil || len(got) != 3 || got[0].Seq != 4 || got[1].Seq != 3 || got[2].Seq != 0 {
		t.Fatalf("本地分页 = %+v, %v", got, err)
	}
	got, err = c.GetMessagesLocal(context.Background(), GetMessagesReq{CID: "g:1", AnchorSeq: 3, Direction: "AFTER"})
	if err != nil || len(got) != 1 || got[0].Seq != 4 {
		t.Fatalf("AFTER 分页 = %+v, %v", got, err)
	}
	got, err = c.GetMessagesRemote(context.Background(), GetMessagesReq{CID: "g:1", AnchorSeq: 4, Direction: "AFTER"})
	if err != nil || len(got) != 1 || got[0].Seq != 5 {
		t.Fatalf("远程分页 = %+v, %v", got, err)
	}
	if _, err := st.GetMessage(context.Background(), "g:1", 5); err != nil {
		t.Fatalf("远程消息未落库: %v", err)
	}
}

func TestSendMessageContent(t *testing.T) {
	c, st, r := newBusiness(t)
	result, err := c.SendMessage(context.Background(), SendMessageReq{CID: "g:1", Type: messagev1.MsgType_MSG_TEXT, Text: "hello", ClientMsgID: "text"})
	if err != nil || result.Seq != 42 {
		t.Fatalf("发送结果 = %+v, %v", result, err)
	}
	msg, err := st.GetMessage(context.Background(), "g:1", 42)
	if err != nil || msg.ClientMsgID != "text" {
		t.Fatalf("发送消息 = %+v, %v", msg, err)
	}
	var text messagev1.TextContent
	if err := proto.Unmarshal(msg.Content, &text); err != nil || text.Text != "hello" {
		t.Fatalf("文本内容 = %q, %v", text.Text, err)
	}

	result, err = c.SendMessage(context.Background(), SendMessageReq{
		CID: "g:2", Type: messagev1.MsgType_MSG_FILE, ClientMsgID: "file",
		Attachment: &Attachment{Name: "report.pdf", URL: "s3://report"},
	})
	if err != nil || result.Seq != 42 {
		t.Fatalf("文件发送 = %+v, %v", result, err)
	}
	msg, _ = st.GetMessage(context.Background(), "g:2", 42)
	var file messagev1.FileContent
	if err := proto.Unmarshal(msg.Content, &file); err != nil || file.Name != "report.pdf" {
		t.Fatalf("文件内容 = %q, %v", file.Name, err)
	}
	if len(r.calls) != 2 {
		t.Fatalf("发送请求数 = %d", len(r.calls))
	}
}

func TestMarkReadAndSettings(t *testing.T) {
	c, st, _ := newBusiness(t)
	if err := st.UpsertConversation(context.Background(), &store.Conversation{CID: "g:1", MaxSeq: 5, MsgCount: 5}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.MarkRead(context.Background(), "g:1", 5); err != nil {
		t.Fatal(err)
	}
	conv, _ := st.GetConversation(context.Background(), "g:1")
	if conv.ReadSeq != 5 || conv.ReadMsgIndex != 5 {
		t.Fatalf("已读状态 = %+v", conv)
	}
	if err := c.MarkConversationReadLocally(context.Background(), "g:1"); err != nil {
		t.Fatal(err)
	}
	if err := c.SetConversationPinned(context.Background(), "g:1", true); err != nil {
		t.Fatal(err)
	}
	if err := c.SetConversationMuted(context.Background(), "g:1", true); err != nil {
		t.Fatal(err)
	}
	conv, _ = st.GetConversation(context.Background(), "g:1")
	if !conv.Pinned || conv.PinnedAt == 0 || !conv.Muted {
		t.Fatalf("设置状态 = %+v", conv)
	}
	if err := c.SetConversationPinned(context.Background(), "g:1", false); err != nil {
		t.Fatal(err)
	}
	conv, _ = st.GetConversation(context.Background(), "g:1")
	if conv.Pinned || conv.PinnedAt != 0 || !conv.Muted {
		t.Fatalf("取消置顶状态 = %+v", conv)
	}
}

func TestSearchAndValidation(t *testing.T) {
	c, st, _ := newBusiness(t)
	if err := st.InsertMessages(context.Background(), []store.Message{{
		CID: "g:1", Seq: 1, ClientMsgID: "m1", SenderUID: "bob", Type: 1,
		Content: textContent(t, "中文搜索"), Status: 1,
	}}); err != nil {
		t.Fatal(err)
	}
	got, err := c.SearchLocal(context.Background(), store.SearchRequest{Keyword: "搜索", CID: "g:1"})
	if err != nil || len(got) != 1 {
		t.Fatalf("搜索结果 = %d, %v", len(got), err)
	}
	if _, err := NewClient(nil, nil, nil, nil); err == nil {
		t.Fatal("nil 依赖应报错")
	}
	if _, err := c.SendMessage(context.Background(), SendMessageReq{CID: "g:1", Type: messagev1.MsgType_MSG_SYSTEM, Text: "x"}); err == nil {
		t.Fatal("系统消息不应允许客户端发送")
	}
	if _, err := c.GetMessagesLocal(context.Background(), GetMessagesReq{CID: "g:1", Direction: "BAD"}); err == nil {
		t.Fatal("非法 direction 应报错")
	}
}
