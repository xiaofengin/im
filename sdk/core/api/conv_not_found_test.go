package api

import (
	"testing"
	"time"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
)

func TestCreateConversationBeforeLoginAndInvalidPB(t *testing.T) {
	c, err := NewClient(mustPB(t, &framev1.SDKConfig{WsUrls: []string{"ws://127.0.0.1:1/ws"}}), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer c.cleanup(false)

	cb := newTestCallback()
	c.CreateConversation(mustPB(t, &channelv1.CreateConversationReq{PeerUid: "bob"}), cb)
	select {
	case err := <-cb.failure:
		if err == nil {
			t.Fatal("未登录创建会话应返回错误")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("未登录创建会话回调超时（疑似 panic）")
	}

	cb2 := newTestCallback()
	c.CreateConversation([]byte{0xff, 0xfe}, cb2)
	select {
	case err := <-cb2.failure:
		if err == nil {
			t.Fatal("非法 protobuf 应返回参数错误")
		}
	case <-time.After(time.Second):
		t.Fatal("非法参数回调超时")
	}
}
