package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
)

func TestClientLogoutSendsLogoutCmd(t *testing.T) {
	var logoutSeen atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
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
				body = &syncv1.SyncConversationsResp{SyncTs: 1, Conversations: []*channelv1.Conversation{{Cid: "g:1", StartSeq: 1}}}
			case framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS:
				body = &syncv1.SyncChannelEventsResp{}
			case framev1.Cmd_CMD_LOGOUT:
				logoutSeen.Add(1)
				body = &framev1.Frame{}
			default:
				body = &framev1.Frame{}
			}
			payload, _ := proto.Marshal(body)
			resp, _ := proto.Marshal(&framev1.Frame{Cmd: req.Cmd, ReqId: req.ReqId, Flags: uint32(framev1.FrameFlag_FLAG_RESPONSE), Body: payload})
			if ws.Write(context.Background(), websocket.MessageBinary, resp) != nil {
				return
			}
		}
	}))
	defer srv.Close()
	cfg, _ := proto.Marshal(&framev1.SDKConfig{WsUrls: []string{"ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"}})
	c, err := NewClient(cfg, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c.SetTokenProvider(tokenProvider("token"))
	loginCB := newTestCallback()
	c.Login("alice", loginCB)
	loginCB.wait(t)
	out := newTestCallback()
	c.Logout(out)
	_ = out.wait(t)
	if logoutSeen.Load() != 1 {
		t.Fatalf("CMD_LOGOUT 发送次数 = %d, 期望 1", logoutSeen.Load())
	}
	if c.GetConnectionState() != 11 {
		t.Fatalf("登出状态 = %d, 期望 11", c.GetConnectionState())
	}
}
