package api

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	"github.com/xiaofeng/im/sdk/core/store"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
)

type testCallback struct {
	success chan []byte
	failure chan error
}

func newTestCallback() *testCallback {
	return &testCallback{success: make(chan []byte, 1), failure: make(chan error, 1)}
}

func (c *testCallback) OnSuccess(data []byte) { c.success <- data }
func (c *testCallback) OnError(code int, msg string) {
	c.failure <- errors.New(msg)
}

func (c *testCallback) wait(t *testing.T) []byte {
	t.Helper()
	select {
	case data := <-c.success:
		return data
	case err := <-c.failure:
		t.Fatal(err)
	case <-time.After(5 * time.Second):
		t.Fatal("回调超时")
	}
	return nil
}

type tokenProvider string

func (p tokenProvider) FetchToken() (string, error) { return string(p), nil }

type listener struct {
	mu     sync.Mutex
	states []int
	events []string
}

func (l *listener) OnConnectionState(state, reason int) {
	l.mu.Lock()
	l.states = append(l.states, state)
	l.mu.Unlock()
}
func (l *listener) OnEvent(eventType string, _ []byte) {
	l.mu.Lock()
	l.events = append(l.events, eventType)
	l.mu.Unlock()
}

func startAPIServer(t *testing.T) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"im.v1"}})
		if err != nil {
			return
		}
		defer ws.CloseNow()
		for {
			_, data, err := ws.Read(context.Background())
			if err != nil {
				return
			}
			var req framev1.Frame
			if err := proto.Unmarshal(data, &req); err != nil {
				return
			}
			var body proto.Message
			switch framev1.Cmd(req.Cmd) {
			case framev1.Cmd_CMD_AUTH:
				body = &framev1.AuthResp{Uid: "alice", HeartbeatSec: 30}
			case framev1.Cmd_CMD_SYNC_USER_EVENTS:
				body = &syncv1.SyncUserEventsResp{}
			case framev1.Cmd_CMD_SYNC_CONVERSATIONS:
				body = &syncv1.SyncConversationsResp{SyncTs: 100,
					Conversations: []*channelv1.Conversation{{Cid: "g:1", StartSeq: 1}}}
			case framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS:
				body = &syncv1.SyncChannelEventsResp{}
			case framev1.Cmd_CMD_GET_CONVERSATION:
				body = &channelv1.Conversation{Cid: "g:1", StartSeq: 1}
			case framev1.Cmd_CMD_CREATE_CONVERSATION:
				body = &channelv1.Conversation{Cid: "g:1", StartSeq: 1}
			case framev1.Cmd_CMD_SEND_MSG:
				var send messagev1.SendMsgReq
				if err := proto.Unmarshal(req.Body, &send); err != nil {
					return
				}
				body = &messagev1.SendMsgResp{Cid: send.Cid, Seq: 1, MsgId: 100, CreatedAt: 100, ClientMsgId: send.ClientMsgId}
			case framev1.Cmd_CMD_GET_MESSAGES:
				body = &syncv1.GetMessagesResp{Messages: []*messagev1.Message{{
					Cid: "g:1", Seq: 1, MsgId: 100, ClientMsgId: "m1", SenderUid: "bob", Type: 1,
					Content: textPB(t, "hello"), Status: 1, CreatedAt: 100,
				}}}
			case framev1.Cmd_CMD_MARK_READ:
				body = &messagev1.MarkReadResp{ReadSeq: 1}
			case framev1.Cmd_CMD_EDIT_MSG:
				body = &messagev1.EditMsgResp{Cid: "g:1", Seq: 1, Version: 1, EditedAt: 200}
			case framev1.Cmd_CMD_RECALL_MSG:
				body = &messagev1.RecallMsgResp{Cid: "g:1", Seq: 2}
			case framev1.Cmd_CMD_DELETE_MSG:
				body = &messagev1.DeleteMsgResp{Cid: "g:1", Seq: []uint64{1}}
			case framev1.Cmd_CMD_CLEAR_HISTORY:
				body = &messagev1.ClearHistoryResp{Cid: "g:1", ClearSeq: 1}
			default:
				body = &framev1.Frame{}
			}
			payload, err := proto.Marshal(body)
			if err != nil {
				return
			}
			resp, err := proto.Marshal(&framev1.Frame{Cmd: req.Cmd, ReqId: req.ReqId,
				Flags: uint32(framev1.FrameFlag_FLAG_RESPONSE), Body: payload})
			if err != nil {
				return
			}
			if err := ws.Write(context.Background(), websocket.MessageBinary, resp); err != nil {
				return
			}
			if framev1.Cmd(req.Cmd) == framev1.Cmd_CMD_SEND_MSG {
				var send messagev1.SendMsgReq
				_ = proto.Unmarshal(req.Body, &send)
				eventBody, _ := proto.Marshal(&eventv1.EventPush{Events: []*eventv1.Event{{
					Type: eventv1.EventType_EVENT_MESSAGE_NEW, Cid: send.Cid, ChannelSeq: 1,
					Payload: &eventv1.Event_MessageNew{MessageNew: &messagev1.Message{
						Cid: send.Cid, Seq: 1, MsgId: 100, ClientMsgId: send.ClientMsgId,
						SenderUid: "bob", Type: 1, Content: send.Content, Status: 1, CreatedAt: 100,
					}},
				}}})
				pushFrame, _ := proto.Marshal(&framev1.Frame{Cmd: uint32(framev1.Cmd_CMD_EVENT_PUSH), Body: eventBody})
				if err := ws.Write(context.Background(), websocket.MessageBinary, pushFrame); err != nil {
					return
				}
			}
		}
	}))
}

func textPB(t *testing.T, text string) []byte {
	t.Helper()
	data, err := proto.Marshal(&messagev1.TextContent{Text: text})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestClientLifecycleAndMethods(t *testing.T) {
	srv := startAPIServer(t)
	defer srv.Close()
	cfg, _ := proto.Marshal(&framev1.SDKConfig{WsUrls: []string{"ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"}, HeartbeatSec: 30})
	c, err := NewClient(cfg, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	l := &listener{}
	c.SetListener(l)
	c.SetTokenProvider(tokenProvider("token"))
	c.SetDeviceInfo(1, "test", "1.0", "1.0")
	cb := newTestCallback()
	c.Login("alice", cb)
	var auth framev1.AuthResp
	if err := proto.Unmarshal(cb.wait(t), &auth); err != nil || auth.Uid != "alice" {
		t.Fatalf("AUTH = %+v, %v", &auth, err)
	}
	if c.GetConnectionState() != 4 {
		t.Fatalf("连接状态 = %d", c.GetConnectionState())
	}

	sendCB := newTestCallback()
	id := c.SendMessage(mustPB(t, &messagev1.SendMsgReq{Cid: "g:1", Type: 1, Content: textPB(t, "hello"), ClientMsgId: "client"}), sendCB)
	if id != "client" {
		t.Fatalf("client_msg_id = %q", id)
	}
	var ack messagev1.SendMsgResp
	if err := proto.Unmarshal(sendCB.wait(t), &ack); err != nil || ack.Seq != 1 {
		t.Fatalf("发送 ACK = %+v, %v", &ack, err)
	}

	conversationsCB := newTestCallback()
	c.GetConversations(mustPB(t, &syncv1.SyncConversationsReq{}), conversationsCB)
	var conversations syncv1.SyncConversationsResp
	if err := proto.Unmarshal(conversationsCB.wait(t), &conversations); err != nil || len(conversations.Conversations) != 1 {
		t.Fatalf("会话列表 = %+v, %v", &conversations, err)
	}
	conversationCB := newTestCallback()
	c.GetConversation(mustPB(t, &channelv1.GetConversationReq{Cid: "g:1"}), conversationCB)
	var conversation channelv1.Conversation
	if err := proto.Unmarshal(conversationCB.wait(t), &conversation); err != nil || conversation.Cid != "g:1" {
		t.Fatalf("单会话 = %+v, %v", &conversation, err)
	}
	createCB := newTestCallback()
	c.CreateConversation(mustPB(t, &channelv1.CreateConversationReq{PeerUid: "bob"}), createCB)
	if err := proto.Unmarshal(createCB.wait(t), &conversation); err != nil {
		t.Fatal(err)
	}

	remoteCB := newTestCallback()
	c.GetMessagesRemote(mustPB(t, &syncv1.GetMessagesReq{Cid: "g:1"}), remoteCB)
	var remote syncv1.GetMessagesResp
	if err := proto.Unmarshal(remoteCB.wait(t), &remote); err != nil || len(remote.Messages) != 1 {
		t.Fatalf("远程消息 = %+v, %v", &remote, err)
	}
	localCB := newTestCallback()
	c.GetMessagesLocal(mustPB(t, &syncv1.GetMessagesReq{Cid: "g:1"}), localCB)
	var local syncv1.GetMessagesResp
	if err := proto.Unmarshal(localCB.wait(t), &local); err != nil || len(local.Messages) != 1 {
		t.Fatalf("本地消息 = %+v, %v", &local, err)
	}
	searchCB := newTestCallback()
	c.SearchLocal(mustPB(t, &messagev1.SearchLocalReq{Keyword: "hello", Cid: "g:1"}), searchCB)
	if err := proto.Unmarshal(searchCB.wait(t), &local); err != nil || len(local.Messages) != 1 {
		t.Fatalf("搜索 = %+v, %v", &local, err)
	}

	readCB := newTestCallback()
	c.MarkRead(mustPB(t, &messagev1.MarkReadReq{Cid: "g:1", Seq: 1}), readCB)
	var read messagev1.MarkReadResp
	if err := proto.Unmarshal(readCB.wait(t), &read); err != nil || read.ReadSeq != 1 {
		t.Fatalf("已读 = %+v, %v", &read, err)
	}
	pinCB := newTestCallback()
	c.SetConversationPinned(mustPB(t, &channelv1.SetConvSettingsReq{Cid: "g:1", Pinned: true}), pinCB)
	_ = pinCB.wait(t)
	muteCB := newTestCallback()
	c.SetConversationMuted(mustPB(t, &channelv1.SetConvSettingsReq{Cid: "g:1", Muted: true}), muteCB)
	_ = muteCB.wait(t)

	editCB := newTestCallback()
	c.EditMessage(mustPB(t, &messagev1.EditMsgReq{Cid: "g:1", Seq: 1, Content: textPB(t, "edited")}), editCB)
	_ = editCB.wait(t)
	msg, err := c.store.GetMessage(context.Background(), "g:1", 1)
	if err != nil || msg.Version != 1 || msg.EditedAt != 200 || string(msg.Content) != string(textPB(t, "edited")) {
		t.Fatalf("编辑后的本地消息 = %+v, %v", msg, err)
	}
	editedSearchCB := newTestCallback()
	c.SearchLocal(mustPB(t, &messagev1.SearchLocalReq{Keyword: "edited", Cid: "g:1"}), editedSearchCB)
	if err := proto.Unmarshal(editedSearchCB.wait(t), &local); err != nil || len(local.Messages) != 1 {
		t.Fatalf("编辑后搜索 = %+v, %v", &local, err)
	}
	recallCB := newTestCallback()
	c.RecallMessage(mustPB(t, &messagev1.RecallMsgReq{Cid: "g:1", Seq: 1}), recallCB)
	_ = recallCB.wait(t)
	msg, err = c.store.GetMessage(context.Background(), "g:1", 1)
	if err != nil || msg.Status != 2 || msg.Content != nil {
		t.Fatalf("撤回后的本地消息 = %+v, %v", msg, err)
	}
	recalledSearchCB := newTestCallback()
	c.SearchLocal(mustPB(t, &messagev1.SearchLocalReq{Keyword: "edited", Cid: "g:1"}), recalledSearchCB)
	if err := proto.Unmarshal(recalledSearchCB.wait(t), &local); err != nil || len(local.Messages) != 0 {
		t.Fatalf("撤回后搜索 = %+v, %v", &local, err)
	}
	if err := c.store.InsertMessages(context.Background(), []store.Message{{
		CID: "g:1", Seq: 2, ClientMsgID: "m2", SenderUID: "bob", Type: 1,
		Content: textPB(t, "delete all"), Status: 1, CreatedAt: 100,
	}}); err != nil {
		t.Fatal(err)
	}
	deleteAllCB := newTestCallback()
	c.DeleteMessage(mustPB(t, &messagev1.DeleteMsgReq{
		Cid: "g:1", Seq: []uint64{2}, Scope: messagev1.DeleteScope_DELETE_SCOPE_ALL,
	}), deleteAllCB)
	_ = deleteAllCB.wait(t)
	msg, err = c.store.GetMessage(context.Background(), "g:1", 2)
	if err != nil || msg.Status != 3 || msg.Content != nil {
		t.Fatalf("对所有人删除后的本地消息 = %+v, %v", msg, err)
	}
	deleteCB := newTestCallback()
	c.DeleteMessage(mustPB(t, &messagev1.DeleteMsgReq{Cid: "g:1", Seq: []uint64{1}}), deleteCB)
	_ = deleteCB.wait(t)
	msg, err = c.store.GetMessage(context.Background(), "g:1", 1)
	if err != nil || !msg.Hidden || msg.Status != 2 {
		t.Fatalf("仅自己删除后的本地消息 = %+v, %v", msg, err)
	}
	clearCB := newTestCallback()
	c.ClearHistory(mustPB(t, &messagev1.ClearHistoryReq{Cid: "g:1"}), clearCB)
	_ = clearCB.wait(t)
	conv, err := c.store.GetConversation(context.Background(), "g:1")
	if err != nil || conv.ClearSeq != 1 {
		t.Fatalf("清空后的本地会话 = %+v, %v", conv, err)
	}
	pages, err := c.store.PageMessages(context.Background(), "g:1", 0, "BEFORE", 20)
	if err != nil || len(pages) != 0 {
		t.Fatalf("生命周期后的本地时间线 = %+v, %v", pages, err)
	}

	c.SetAppState(true)
	c.SetNetworkState(true, 1)
	path := c.store.Path()
	logoutCB := newTestCallback()
	c.Logout(logoutCB)
	_ = logoutCB.wait(t)
	if c.GetConnectionState() != 11 {
		t.Fatalf("登出状态 = %d", c.GetConnectionState())
	}
	if path == "" {
		t.Fatal("数据库路径为空")
	}
	if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("登出后数据库仍存在: %v", err)
	}
	l.mu.Lock()
	if len(l.events) == 0 || l.events[0] != "connection.recovered" {
		t.Fatalf("事件 = %v", l.events)
	}
	foundMessage := false
	for _, eventType := range l.events {
		if eventType == "EVENT_MESSAGE_NEW" {
			foundMessage = true
		}
	}
	if !foundMessage {
		t.Fatalf("缺少下行消息事件: %v", l.events)
	}
	l.mu.Unlock()
	secondLogout := newTestCallback()
	c.Logout(secondLogout)
	_ = secondLogout.wait(t)
}

func TestClientValidation(t *testing.T) {
	if _, err := NewClient(nil, ""); err == nil {
		t.Fatal("空配置应报错")
	}
	if _, err := NewClient(mustPB(t, &framev1.SDKConfig{}), t.TempDir()); err == nil {
		t.Fatal("空 ws_urls 应报错")
	}
	c, err := NewClient(mustPB(t, &framev1.SDKConfig{WsUrls: []string{"ws://127.0.0.1:1/ws"}}), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	cb := newTestCallback()
	c.Login("alice", cb)
	select {
	case <-cb.failure:
	case <-time.After(2 * time.Second):
		t.Fatal("未配置 TokenProvider 应失败")
	}
	c.SetTokenProvider(tokenProvider(""))
	cb = newTestCallback()
	c.Login("alice", cb)
	select {
	case <-cb.failure:
	case <-time.After(2 * time.Second):
		t.Fatal("空 token 应失败")
	}
}

func mustPB(t *testing.T, msg proto.Message) []byte {
	t.Helper()
	data, err := proto.Marshal(msg)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
