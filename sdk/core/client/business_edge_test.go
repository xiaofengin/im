package client

import (
	"context"
	"errors"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/xiaofeng/im/sdk/core/store"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
)

func TestMessageContentAllTypes(t *testing.T) {
	a := &Attachment{URL: "url", ThumbURL: "thumb", CoverURL: "cover", Name: "file", Mime: "mime", Format: "mp4",
		Width: 100, Height: 200, Size: 300, DurationMS: 400}
	for _, tc := range []struct {
		name string
		typ  messagev1.MsgType
	}{
		{"图片", messagev1.MsgType_MSG_IMAGE},
		{"语音", messagev1.MsgType_MSG_VOICE},
		{"视频", messagev1.MsgType_MSG_VIDEO},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data, err := messageContent(SendMessageReq{CID: "g:1", Type: tc.typ, Attachment: a, Extra: []byte("extra")})
			if err != nil || len(data) == 0 {
				t.Fatalf("内容编码 = %x, %v", data, err)
			}
			switch tc.typ {
			case messagev1.MsgType_MSG_IMAGE:
				var got messagev1.ImageContent
				if err := proto.Unmarshal(data, &got); err != nil || got.Url != "url" || got.ThumbUrl != "thumb" || got.Width != 100 {
					t.Fatalf("图片 = %+v, %v", &got, err)
				}
			case messagev1.MsgType_MSG_VOICE:
				var got messagev1.VoiceContent
				if err := proto.Unmarshal(data, &got); err != nil || got.DurationMs != 400 {
					t.Fatalf("语音 = %+v, %v", &got, err)
				}
			case messagev1.MsgType_MSG_VIDEO:
				var got messagev1.VideoContent
				if err := proto.Unmarshal(data, &got); err != nil || got.CoverUrl != "cover" || got.DurationMs != 400 {
					t.Fatalf("视频 = %+v, %v", &got, err)
				}
			}
		})
	}

	data, err := messageContent(SendMessageReq{CID: "g:1", Type: messagev1.MsgType_MSG_COMMAND,
		Text: "cmd", CustomData: []byte("data"), Extra: []byte("extra")})
	if err != nil {
		t.Fatal(err)
	}
	var command messagev1.CommandContent
	if err := proto.Unmarshal(data, &command); err != nil || command.Text != "cmd" || string(command.Data) != "data" {
		t.Fatalf("命令 = %+v, %v", &command, err)
	}
	data, err = messageContent(SendMessageReq{CID: "g:1", Type: messagev1.MsgType_MSG_CUSTOM,
		CustomType: "typing", CustomData: []byte("data")})
	if err != nil {
		t.Fatal(err)
	}
	var custom messagev1.CustomContent
	if err := proto.Unmarshal(data, &custom); err != nil || custom.CustomType != "typing" || string(custom.Data) != "data" {
		t.Fatalf("自定义 = %+v, %v", &custom, err)
	}
	for _, typ := range []messagev1.MsgType{messagev1.MsgType_MSG_IMAGE, messagev1.MsgType_MSG_VOICE,
		messagev1.MsgType_MSG_VIDEO, messagev1.MsgType_MSG_FILE} {
		if _, err := messageContent(SendMessageReq{CID: "g:1", Type: typ}); err == nil {
			t.Fatalf("类型 %s 缺附件应报错", typ)
		}
	}
	if _, err := messageContent(SendMessageReq{Type: messagev1.MsgType_MSG_TEXT}); err == nil {
		t.Fatal("空 CID 应报错")
	}
}

func TestMarkReadNonTailAndError(t *testing.T) {
	c, st, r := newBusiness(t)
	if err := st.UpsertConversation(context.Background(), &store.Conversation{CID: "g:1", MaxSeq: 10, MsgCount: 10}); err != nil {
		t.Fatal(err)
	}
	if err := st.InsertMessages(context.Background(), []store.Message{{
		CID: "g:1", Seq: 3, ClientMsgID: "m3", SenderUID: "bob", Type: 1,
		Content: textContent(t, "three"), Status: 1, MsgIndex: 2,
	}}); err != nil {
		t.Fatal(err)
	}
	if _, err := c.MarkRead(context.Background(), "g:1", 3); err != nil {
		t.Fatal(err)
	}
	conv, _ := st.GetConversation(context.Background(), "g:1")
	if conv.ReadMsgIndex != 2 {
		t.Fatalf("非末尾已读映射 = %d", conv.ReadMsgIndex)
	}
	r.err = errors.New("rpc failed")
	if _, err := c.MarkRead(context.Background(), "g:1", 4); err == nil {
		t.Fatal("已读错误应返回")
	}
	if _, err := c.GetConversations(context.Background(), &syncv1.SyncConversationsReq{}); err == nil {
		t.Fatal("会话请求错误应返回")
	}
	if _, err := c.GetConversation(context.Background(), "g:1"); err == nil {
		t.Fatal("单会话请求错误应返回")
	}
	if _, err := c.GetMessagesRemote(context.Background(), GetMessagesReq{CID: "g:1"}); err == nil {
		t.Fatal("远程消息错误应返回")
	}
	if err := c.SetConversationPinned(context.Background(), "g:1", true); err == nil {
		t.Fatal("设置请求错误应返回")
	}
}

func TestNilClientMethods(t *testing.T) {
	var c *Client
	if _, err := c.GetConversations(context.Background(), nil); err == nil {
		t.Fatal("nil GetConversations 应报错")
	}
	if _, err := c.GetConversation(context.Background(), "g:1"); err == nil {
		t.Fatal("nil GetConversation 应报错")
	}
	if _, err := c.GetMessagesLocal(context.Background(), GetMessagesReq{}); err == nil {
		t.Fatal("nil GetMessagesLocal 应报错")
	}
	if _, err := c.GetMessagesRemote(context.Background(), GetMessagesReq{}); err == nil {
		t.Fatal("nil GetMessagesRemote 应报错")
	}
	if _, err := c.SendMessage(context.Background(), SendMessageReq{}); err == nil {
		t.Fatal("nil SendMessage 应报错")
	}
	if _, err := c.MarkRead(context.Background(), "g:1", 1); err == nil {
		t.Fatal("nil MarkRead 应报错")
	}
	if err := c.MarkConversationReadLocally(context.Background(), "g:1"); err == nil {
		t.Fatal("nil MarkConversationReadLocally 应报错")
	}
	if err := c.SetConversationPinned(context.Background(), "g:1", true); err == nil {
		t.Fatal("nil SetConversationPinned 应报错")
	}
	if err := c.SetConversationMuted(context.Background(), "g:1", true); err == nil {
		t.Fatal("nil SetConversationMuted 应报错")
	}
	if _, err := c.SearchLocal(context.Background(), store.SearchRequest{}); err == nil {
		t.Fatal("nil SearchLocal 应报错")
	}
}
