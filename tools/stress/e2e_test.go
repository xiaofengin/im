package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
)

func TestStressClientAuthSendAndPushLatency(t *testing.T) {
	var mu sync.Mutex
	var serverConns []*websocket.Conn
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{"im.v1"}})
		if err != nil {
			return
		}
		mu.Lock()
		serverConns = append(serverConns, ws)
		mu.Unlock()
		defer func() { _ = ws.CloseNow() }()
		ctx := context.Background()
		for {
			_, raw, err := ws.Read(ctx)
			if err != nil {
				return
			}
			var f framev1.Frame
			if proto.Unmarshal(raw, &f) != nil {
				continue
			}
			if f.Cmd == uint32(framev1.Cmd_CMD_AUTH) {
				resp, _ := proto.Marshal(&framev1.AuthResp{Uid: "u1"})
				out, _ := proto.Marshal(&framev1.Frame{Cmd: f.Cmd, ReqId: f.ReqId, Flags: uint32(framev1.FrameFlag_FLAG_RESPONSE), Body: resp})
				_ = ws.Write(ctx, websocket.MessageBinary, out)
			} else if f.Cmd == uint32(framev1.Cmd_CMD_SEND_MSG) {
				var s messagev1.SendMsgReq
				_ = proto.Unmarshal(f.Body, &s)
				ack, _ := proto.Marshal(&messagev1.SendMsgResp{Cid: s.Cid, Seq: 1})
				af, _ := proto.Marshal(&framev1.Frame{Cmd: f.Cmd, ReqId: f.ReqId, Flags: uint32(framev1.FrameFlag_FLAG_RESPONSE), Body: ack})
				_ = ws.Write(ctx, websocket.MessageBinary, af)
				// 广播给所有连接（包括发送者自身）模拟 group fanout
				push, _ := proto.Marshal(&eventv1.EventPush{Events: []*eventv1.Event{{
					Type: eventv1.EventType_EVENT_MESSAGE_NEW, Cid: s.Cid, ChannelSeq: 1,
					Payload: &eventv1.Event_MessageNew{MessageNew: &messagev1.Message{Cid: s.Cid, Type: 1, Content: s.Content}},
				}}})
				pf, _ := proto.Marshal(&framev1.Frame{Cmd: uint32(framev1.Cmd_CMD_EVENT_PUSH), Body: push})
				mu.Lock()
				for _, c := range serverConns {
					_ = c.Write(ctx, websocket.MessageBinary, pf)
				}
				mu.Unlock()
			}
		}
	}))
	defer srv.Close()

	m := newConnMetrics()
	hc := srv.Client()
	hc.Transport.(*http.Transport).DisableCompression = true
	_ = commonv1.Platform_PLATFORM_IOS
	wsURL := "ws" + strings.TrimPrefix(srv.URL, "http") + "/ws"
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	const n = 30
	clients := make([]*StressConn, n)
	for i := 0; i < n; i++ {
		c, err := dialAuth(ctx, wsURL, "tok", "u1", "dev", hc, m, "", 0)
		if err != nil {
			t.Fatalf("dialAuth: %v", err)
		}
		clients[i] = c
		defer c.Close()
	}
	for i := 0; i < 10; i++ {
		if _, err := clients[i].SendMsg(ctx, "g:1", "hello-stress"); err != nil {
			t.Fatalf("SendMsg: %v", err)
		}
	}
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		if DeltaSummary(m.e2eHist, nil).Count >= 50 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if DeltaSummary(m.ackHist, nil).Count != 10 {
		t.Fatalf("ACK 直方图计数应为 10，实际 %d", DeltaSummary(m.ackHist, nil).Count)
	}
	if m.MsgsReceived.Load() < 50 || DeltaSummary(m.e2eHist, nil).Count == 0 {
		t.Fatalf("未收到足够的广播消息或端到端延迟未统计: recv=%d", m.MsgsReceived.Load())
	}
}
