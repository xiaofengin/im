package api

import (
	"context"
	"errors"
	"testing"

	"github.com/xiaofeng/im/sdk/core/conn"
	"github.com/xiaofeng/im/sdk/core/store"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
)

func TestMethodDecodeErrors(t *testing.T) {
	c := &Client{}
	calls := []func([]byte, Callback){
		c.GetConversations, c.GetConversation, c.CreateConversation,
		c.GetMessagesLocal, c.GetMessagesRemote,
		c.EditMessage, c.RecallMessage, c.DeleteMessage, c.ClearHistory,
		c.MarkRead, c.SetConversationPinned, c.SetConversationMuted, c.SearchLocal,
	}
	for i, call := range calls {
		cb := newTestCallback()
		call([]byte{0xff, 0xfe}, cb)
		select {
		case err := <-cb.failure:
			if err == nil {
				t.Fatalf("第 %d 个方法错误为空", i)
			}
		default:
			t.Fatalf("第 %d 个方法未返回解码错误", i)
		}
	}
	cb := newTestCallback()
	if id := c.SendMessage([]byte{0xff, 0xfe}, cb); id != "" {
		t.Fatalf("非法 SendMessage 返回 id = %q", id)
	}
	select {
	case <-cb.failure:
	default:
		t.Fatal("SendMessage 未返回解码错误")
	}
}

func TestDeviceIDAndStoreDestroy(t *testing.T) {
	st, err := store.Open(context.Background(), t.TempDir(), "alice")
	if err != nil {
		t.Fatal(err)
	}
	first, err := deviceID(st)
	if err != nil || first == "" {
		t.Fatalf("deviceID = %q, %v", first, err)
	}
	second, err := deviceID(st)
	if err != nil || second != first {
		t.Fatalf("deviceID 不稳定 = %q/%q", first, second)
	}
	path := st.Path()
	if err := st.Destroy(); err != nil {
		t.Fatal(err)
	}
	if err := st.Destroy(); err != nil {
		t.Fatal(err)
	}
	if path == "" {
		t.Fatal("数据库路径为空")
	}
}

func TestListenerAndHelpers(t *testing.T) {
	l := &listener{}
	c := &Client{listener: l}
	c.transition(conn.StateConnected, 0)
	c.onEvent("test", &eventv1.Event{Type: eventv1.EventType_EVENT_CUSTOM_SIGNAL})
	if len(l.states) != 1 || l.states[0] != int(conn.StateConnected) || len(l.events) != 1 || l.events[0] != "test" {
		t.Fatalf("监听结果 = %v %v", l.states, l.events)
	}
	c.onEvent("empty", nil)
	if len(l.events) != 2 {
		t.Fatal("空事件未通知")
	}
	if c.GetConnectionState() != int(conn.StateConnected) {
		t.Fatal("状态读取错误")
	}
	success(nil, nil)
	success(nil, &framev1.Frame{})
	fail(nil, 1001, errors.New("x"))
	var nilClient *Client
	nilClient.SetAppState(true)
	nilClient.SetNetworkState(true, 1)
}

func TestNewClientDefaultsAndDeviceInfo(t *testing.T) {
	c, err := NewClient(mustPB(t, &framev1.SDKConfig{WsUrls: []string{"ws://127.0.0.1:1/ws"}}), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if c.cfg.HeartbeatSec != 30 || c.GetConnectionState() != 0 {
		t.Fatalf("默认配置 = %+v", c.cfg)
	}
	c.SetDeviceInfo(2, "android", "2.0", "1.0")
	c.SetListener(&listener{})
	c.SetTokenProvider(tokenProvider("token"))
	c.SetAppState(true)
	c.SetNetworkState(true, 1)
}
