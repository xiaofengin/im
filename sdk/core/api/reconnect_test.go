package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
)

func startReconnectServer(t *testing.T, closeFirstCode websocket.StatusCode) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var conns atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		idx := conns.Add(1)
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
			if proto.Unmarshal(data, &req) != nil {
				return
			}
			var body proto.Message
			switch framev1.Cmd(req.Cmd) {
			case framev1.Cmd_CMD_AUTH:
				body = &framev1.AuthResp{Uid: "alice", HeartbeatSec: 30}
			case framev1.Cmd_CMD_SYNC_USER_EVENTS:
				body = &syncv1.SyncUserEventsResp{}
			case framev1.Cmd_CMD_SYNC_CONVERSATIONS:
				body = &syncv1.SyncConversationsResp{SyncTs: 100, Conversations: []*channelv1.Conversation{{Cid: "g:1", StartSeq: 1}}}
			case framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS:
				body = &syncv1.SyncChannelEventsResp{}
			default:
				body = &framev1.Frame{}
			}
			payload, _ := proto.Marshal(body)
			resp, _ := proto.Marshal(&framev1.Frame{Cmd: req.Cmd, ReqId: req.ReqId, Flags: uint32(framev1.FrameFlag_FLAG_RESPONSE), Body: payload})
			if ws.Write(context.Background(), websocket.MessageBinary, resp) != nil {
				return
			}
			if idx == 1 && closeFirstCode != 0 && framev1.Cmd(req.Cmd) == framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS {
				_ = ws.Close(closeFirstCode, "test-drop")
				return
			}
		}
	}))
	return srv, &conns
}

func TestClientAutoReconnectAfterServerDrop(t *testing.T) {
	srv, conns := startReconnectServer(t, websocket.StatusCode(1001))
	defer srv.Close()
	cfg, _ := proto.Marshal(&framev1.SDKConfig{WsUrls: []string{"ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"}, HeartbeatSec: 30})
	c, err := NewClient(cfg, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	l := &listener{}
	c.SetListener(l)
	c.SetTokenProvider(tokenProvider("token"))
	loginCB := newTestCallback()
	c.Login("alice", loginCB)
	loginCB.wait(t)
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		l.mu.Lock()
		recovered := 0
		for _, ev := range l.events {
			if ev == "connection.recovered" {
				recovered++
			}
		}
		l.mu.Unlock()
		if recovered >= 2 && c.GetConnectionState() == 4 && conns.Load() >= 2 {
			c.Logout(newTestCallback())
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	c.Logout(newTestCallback())
	t.Fatalf("未自动重连成功: state=%d conns=%d", c.GetConnectionState(), conns.Load())
}

func TestClientKickedDoesNotReconnect(t *testing.T) {
	srv, conns := startReconnectServer(t, websocket.StatusCode(4002))
	defer srv.Close()
	cfg, _ := proto.Marshal(&framev1.SDKConfig{WsUrls: []string{"ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"}, HeartbeatSec: 30})
	c, err := NewClient(cfg, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c.SetTokenProvider(tokenProvider("token"))
	kickLoginCB := newTestCallback()
	c.Login("alice", kickLoginCB)
	kickLoginCB.wait(t)

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if c.GetConnectionState() == 7 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if c.GetConnectionState() != 7 {
		t.Fatalf("踢下线状态 = %d, 期望 7", c.GetConnectionState())
	}
	time.Sleep(1200 * time.Millisecond)
	if c.GetConnectionState() != 7 || conns.Load() != 1 {
		t.Fatalf("踢下线后发生重连: state=%d conns=%d", c.GetConnectionState(), conns.Load())
	}
}

func TestClientLogoutStopsReconnect(t *testing.T) {
	var mu sync.Mutex
	attempts := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		attempts++
		first := attempts == 1
		mu.Unlock()
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"im.v1"}})
		if err != nil {
			return
		}
		defer ws.CloseNow()
		if first {
			for {
				_, data, err := ws.Read(context.Background())
				if err != nil {
					return
				}
				var req framev1.Frame
				if proto.Unmarshal(data, &req) != nil {
					return
				}
				var body proto.Message
				switch framev1.Cmd(req.Cmd) {
				case framev1.Cmd_CMD_AUTH:
					body = &framev1.AuthResp{Uid: "alice", HeartbeatSec: 30}
				case framev1.Cmd_CMD_SYNC_USER_EVENTS:
					body = &syncv1.SyncUserEventsResp{}
				case framev1.Cmd_CMD_SYNC_CONVERSATIONS:
					body = &syncv1.SyncConversationsResp{SyncTs: 100}
				case framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS:
					body = &syncv1.SyncChannelEventsResp{}
				default:
					body = &framev1.Frame{}
				}
				payload, _ := proto.Marshal(body)
				resp, _ := proto.Marshal(&framev1.Frame{Cmd: req.Cmd, ReqId: req.ReqId, Flags: uint32(framev1.FrameFlag_FLAG_RESPONSE), Body: payload})
				if ws.Write(context.Background(), websocket.MessageBinary, resp) != nil {
					return
				}
			}
		}
		// 后续重连请求全部挂起，模拟网络不可达
		<-r.Context().Done()
	}))
	defer srv.Close()
	cfg, _ := proto.Marshal(&framev1.SDKConfig{WsUrls: []string{"ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"}, HeartbeatSec: 30})
	c, err := NewClient(cfg, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c.SetTokenProvider(tokenProvider("token"))
	loginCB := newTestCallback()
	c.Login("alice", loginCB)
	loginCB.wait(t)

	c.mu.RLock()
	pc := c.conn
	c.mu.RUnlock()
	_ = pc.CloseNow()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		mu.Lock()
		n := attempts
		mu.Unlock()
		if n >= 2 {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	c.Logout(newTestCallback())
	mu.Lock()
	before := attempts
	mu.Unlock()
	time.Sleep(1500 * time.Millisecond)
	mu.Lock()
	after := attempts
	mu.Unlock()
	if c.GetConnectionState() != 11 || after > before+1 {
		t.Fatalf("登出后仍在重连: state=%d before=%d after=%d", c.GetConnectionState(), before, after)
	}
}
