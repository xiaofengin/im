//go:build integration

package main

import (
	"net"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	sdkapi "github.com/xiaofeng/im/sdk/core/api"
	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/logic/channel"
)

func TestM1SDK30001GuideCreateAndRetrySameClientMsgID(t *testing.T) {
	env := newM1Env(t)
	alice, bob := env.uidBase+"ca", env.uidBase+"cb"

	cfgPB, err := proto.Marshal(&framev1.SDKConfig{WsUrls: []string{env.wsURL}})
	if err != nil {
		t.Fatal(err)
	}
	client, err := sdkapi.NewClient(cfgPB, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	client.SetTokenProvider(tokenProviderFunc(func() (string, error) {
		tok, _, err := env.keys.Issue(alice, auth.IssueOptions{Role: auth.RoleUser})
		return tok, err
	}))
	// 等待网关 WS 端口可连接
	wsHostPort := strings.TrimPrefix(env.wsURL, "ws://")
	if idx := strings.IndexByte(wsHostPort, '/'); idx >= 0 {
		wsHostPort = wsHostPort[:idx]
	}
	waitDeadline := time.Now().Add(10 * time.Second)
	for {
		conn, derr := net.DialTimeout("tcp", wsHostPort, 200*time.Millisecond)
		if derr == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(waitDeadline) {
			t.Fatalf("等待网关 WS 端口就绪超时: %v", derr)
		}
		time.Sleep(50 * time.Millisecond)
	}

	loginCB := &cbChan{ch: make(chan cbResult, 1)}
	client.Login(alice, loginCB)
	_ = loginCB.wait(t)
	t.Cleanup(func() {
		lc := &cbChan{ch: make(chan cbResult, 1)}
		client.Logout(lc)
		select {
		case <-lc.ch:
		default:
		}
	})

	wantCID, err := channel.SingleCID(alice, bob)
	if err != nil {
		t.Fatal(err)
	}
	textContent, _ := proto.Marshal(&messagev1.TextContent{Text: "first contact after create"})
	const cmID = "p7-12-same-cmid"

	// 1) 未创建会话直接发消息 -> 30001 + 引导文案
	sendCB := &cbChan{ch: make(chan cbResult, 2)}
	client.SendMessage(mustProto(t, &messagev1.SendMsgReq{
		Cid: wantCID, Type: messagev1.MsgType_MSG_TEXT, Content: textContent, ClientMsgId: cmID,
	}), sendCB)
	r1 := <-sendCB.ch
	if r1.code != int(commonv1.Code_CODE_CONV_NOT_FOUND) {
		t.Fatalf("未创建会话发送错误码 = %d (%s), want 30001", r1.code, r1.msg)
	}
	if !strings.Contains(r1.msg, "CreateConversation") {
		t.Fatalf("30001 错误消息未包含引导文案: %s", r1.msg)
	}

	// 2) 调用 CreateConversation 创建会话 -> 返回会话且写入本地库
	ccCB := &cbChan{ch: make(chan cbResult, 1)}
	client.CreateConversation(mustProto(t, &channelv1.CreateConversationReq{PeerUid: bob}), ccCB)
	conv := &channelv1.Conversation{}
	if err := proto.Unmarshal(ccCB.wait(t), conv); err != nil {
		t.Fatal(err)
	}
	if conv.GetCid() != wantCID || conv.GetPeerUid() != bob {
		t.Fatalf("创建会话返回不匹配: %+v want cid=%s", conv, wantCID)
	}
	listCB := &cbChan{ch: make(chan cbResult, 1)}
	client.GetConversations(mustProto(t, &syncv1.SyncConversationsReq{Limit: 50}), listCB)
	convs := &syncv1.SyncConversationsResp{}
	if err := proto.Unmarshal(listCB.wait(t), convs); err != nil {
		t.Fatalf("查询会话列表失败: %v", err)
	}
	foundConv := false
	for _, c := range convs.GetConversations() {
		if c.GetCid() == wantCID {
			foundConv = true
		}
	}
	if !foundConv {
		t.Fatalf("会话列表未包含新创建会话 %s", wantCID)
	}

	// 3) 用同一 client_msg_id 重发 -> 成功且不产生重复消息
	retryCB := &cbChan{ch: make(chan cbResult, 1)}
	client.SendMessage(mustProto(t, &messagev1.SendMsgReq{
		Cid: wantCID, Type: messagev1.MsgType_MSG_TEXT, Content: textContent, ClientMsgId: cmID,
	}), retryCB)
	sendResp := &messagev1.SendMsgResp{}
	if err := proto.Unmarshal(retryCB.wait(t), sendResp); err != nil {
		t.Fatal(err)
	}
	if sendResp.GetClientMsgId() != cmID || sendResp.GetSeq() == 0 {
		t.Fatalf("重发 ACK 异常: %+v", sendResp)
	}
	// 再发一条确认 seq 只前进一次（首条未落库不占 seq）
	nextCB := &cbChan{ch: make(chan cbResult, 1)}
	client.SendMessage(mustProto(t, &messagev1.SendMsgReq{
		Cid: wantCID, Type: messagev1.MsgType_MSG_TEXT,
		Content: mustProto(t, &messagev1.TextContent{Text: "second"}), ClientMsgId: "p7-12-next",
	}), nextCB)
	secondResp := &messagev1.SendMsgResp{}
	_ = proto.Unmarshal(nextCB.wait(t), secondResp)
	if secondResp.GetSeq() != sendResp.GetSeq()+1 {
		t.Fatalf("失败尝试不应占用消息 seq: first=%d second=%d", sendResp.GetSeq(), secondResp.GetSeq())
	}

	// 4) 自己与自己创建会话返回 30010（RPC 业务码原样透传）
	selfCB := &cbChan{ch: make(chan cbResult, 1)}
	client.CreateConversation(mustProto(t, &channelv1.CreateConversationReq{PeerUid: alice}), selfCB)
	selfErr := <-selfCB.ch
	if selfErr.code != int(commonv1.Code_CODE_CANNOT_SELF) {
		t.Fatalf("自聊创建错误码 = %d (%s), want 30010", selfErr.code, selfErr.msg)
	}

	// 从服务端确认 cmID 只落库一条
	getRemoteCB := &cbChan{ch: make(chan cbResult, 1)}
	client.GetMessagesRemote(mustProto(t, &syncv1.GetMessagesReq{
		Cid: wantCID, Direction: syncv1.PageDirection_PAGE_AFTER, AnchorSeq: 0, Limit: 50,
	}), getRemoteCB)
	msgs := &syncv1.GetMessagesResp{}
	if err := proto.Unmarshal(getRemoteCB.wait(t), msgs); err != nil {
		t.Fatal(err)
	}
	countCM := 0
	for _, m := range msgs.GetMessages() {
		if m.GetClientMsgId() == cmID {
			countCM++
		}
	}
	if countCM != 1 {
		t.Fatalf("同一 client_msg_id 在服务端出现 %d 次, want 1", countCM)
	}
}
