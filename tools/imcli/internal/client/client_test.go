package client

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
	"github.com/xiaofeng/im/server/internal/gateway/framecode"
)

type gatewayConfig struct {
	authResp  *framev1.AuthResp
	authCode  commonv1.Code
	authMsg   string
	authClose websocket.StatusCode
	onReady   func(ws *websocket.Conn)
	onFrame   func(ws *websocket.Conn, f *framev1.Frame) bool // true 表示已自行响应
}

type testGateway struct {
	t        *testing.T
	srv      *httptest.Server
	wsURL    string
	authReqs chan *framev1.AuthReq
	frames   chan *framev1.Frame
	cfg      gatewayConfig
}

func startTestGateway(t *testing.T, cfg gatewayConfig) *testGateway {
	t.Helper()
	g := &testGateway{
		t:        t,
		authReqs: make(chan *framev1.AuthReq, 8),
		frames:   make(chan *framev1.Frame, 256),
		cfg:      cfg,
	}
	g.srv = httptest.NewServer(http.HandlerFunc(g.serveWS))
	t.Cleanup(g.srv.Close)
	g.wsURL = "ws" + strings.TrimPrefix(g.srv.URL, "http") + "/ws"
	return g
}

func (g *testGateway) serveWS(w http.ResponseWriter, r *http.Request) {
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{Subprotocol}})
	if err != nil {
		g.t.Errorf("websocket.Accept: %v", err)
		return
	}
	defer ws.CloseNow()

	// 必须收到 AUTH。
	f, err := readClientFrame(ws)
	if err != nil {
		return
	}
	var req framev1.AuthReq
	if err := proto.Unmarshal(f.Body, &req); err != nil {
		g.t.Errorf("解析 AuthReq: %v", err)
		return
	}
	select {
	case g.authReqs <- &req:
	default:
	}
	if g.cfg.authCode != 0 {
		writeServerFrame(ws, &framev1.Frame{
			Cmd: f.Cmd, ReqId: f.ReqId, Flags: uint32(framev1.FrameFlag_FLAG_RESPONSE),
			Code: int32(g.cfg.authCode), Msg: g.cfg.authMsg,
		})
		closeCode := g.cfg.authClose
		if closeCode == 0 {
			closeCode = websocket.StatusPolicyViolation
		}
		_ = ws.Close(closeCode, g.cfg.authMsg)
		return
	}
	resp := g.cfg.authResp
	if resp == nil {
		resp = &framev1.AuthResp{Uid: "alice", HeartbeatSec: 30, UserSeq: 1}
	}
	body, _ := proto.Marshal(resp)
	writeServerFrame(ws, &framev1.Frame{
		Cmd: f.Cmd, ReqId: f.ReqId, Flags: uint32(framev1.FrameFlag_FLAG_RESPONSE), Body: body,
	})
	if g.cfg.onReady != nil {
		g.cfg.onReady(ws)
	}

	for {
		f, err := readClientFrame(ws)
		if err != nil {
			return
		}
		select {
		case g.frames <- f:
		default:
		}
		handled := false
		if g.cfg.onFrame != nil {
			handled = g.cfg.onFrame(ws, f)
		}
		if handled {
			if framev1.Cmd(f.Cmd) == framev1.Cmd_CMD_LOGOUT {
				_ = ws.Close(websocket.StatusNormalClosure, "bye")
				return
			}
			continue
		}
		writeServerFrame(ws, &framev1.Frame{
			Cmd: f.Cmd, ReqId: f.ReqId, Flags: uint32(framev1.FrameFlag_FLAG_RESPONSE),
		})
		if framev1.Cmd(f.Cmd) == framev1.Cmd_CMD_LOGOUT {
			_ = ws.Close(websocket.StatusNormalClosure, "bye")
			return
		}
	}
}

func readClientFrame(ws *websocket.Conn) (*framev1.Frame, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	typ, data, err := ws.Read(ctx)
	if err != nil {
		return nil, err
	}
	if typ != websocket.MessageBinary {
		return nil, errors.New("非二进制帧")
	}
	return framecode.UnmarshalLimit(data, 64<<10)
}

func writeServerFrame(ws *websocket.Conn, f *framev1.Frame) {
	data, err := framecode.Marshal(f)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = ws.Write(ctx, websocket.MessageBinary, data)
}

func dialTest(t *testing.T, wsURL string, mutate func(*Config)) *Client {
	t.Helper()
	cfg := Config{
		URL: wsURL, Token: "tok", DeviceID: "dev-1",
		Platform: commonv1.Platform_PLATFORM_LINUX, DeviceName: "laptop",
		AppVersion: "app", SDKVersion: "sdk",
		RequestTimeout: 2 * time.Second, DialTimeout: 2 * time.Second,
		Logger: discardLogger(),
	}
	if mutate != nil {
		mutate(&cfg)
	}
	c, err := Dial(context.Background(), cfg)
	if err != nil {
		t.Fatalf("Dial: %v", err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return c
}

func TestDialAuthRequestAndResponse(t *testing.T) {
	g := startTestGateway(t, gatewayConfig{
		authResp: &framev1.AuthResp{Uid: "alice", HeartbeatSec: 15, UserSeq: 7, ServerTime: 123},
	})
	c := dialTest(t, g.wsURL, nil)
	if c.AuthResp().GetUid() != "alice" || c.AuthResp().GetUserSeq() != 7 || c.AuthResp().GetHeartbeatSec() != 15 {
		t.Errorf("AuthResp = %+v", c.AuthResp())
	}
	select {
	case req := <-g.authReqs:
		if req.GetToken() != "tok" || req.GetDeviceId() != "dev-1" ||
			req.GetPlatform() != commonv1.Platform_PLATFORM_LINUX || req.GetDeviceName() != "laptop" ||
			req.GetAppVersion() != "app" || req.GetSdkVersion() != "sdk" ||
			req.GetProtoVersion() != ProtoVersion {
			t.Errorf("AuthReq = %+v", req)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("服务端未收到 AUTH")
	}
}

func TestDialValidationAndAuthErrors(t *testing.T) {
	ctx := context.Background()
	if _, err := Dial(ctx, Config{}); err == nil {
		t.Error("空配置应报错")
	}
	if _, err := Dial(ctx, Config{URL: "ws://x", DeviceID: "d"}); err == nil {
		t.Error("空 token 应报错")
	}
	if _, err := Dial(ctx, Config{URL: "ws://x", Token: "t"}); err == nil {
		t.Error("空 device_id 应报错")
	}
	if _, err := Dial(ctx, Config{URL: "://bad", Token: "t", DeviceID: "d", DialTimeout: time.Second}); err == nil {
		t.Error("非法 URL 应报错")
	}

	g := startTestGateway(t, gatewayConfig{
		authCode: commonv1.Code_CODE_TOKEN_INVALID, authMsg: "token 无效", authClose: 4001,
	})
	_, err := Dial(ctx, Config{
		URL: g.wsURL, Token: "bad", DeviceID: "d",
		RequestTimeout: time.Second, DialTimeout: time.Second, Logger: discardLogger(),
	})
	var rpcErr *RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != commonv1.Code_CODE_TOKEN_INVALID {
		t.Fatalf("err = %v，期望 RPCError 11001", err)
	}
	if !strings.Contains(rpcErr.Error(), "CMD_AUTH") && !strings.Contains(rpcErr.Error(), "100") {
		t.Errorf("RPCError 文案 = %s", rpcErr.Error())
	}
}

func TestRequestResponseMatchingAndRPCError(t *testing.T) {
	var mu sync.Mutex
	got := make(map[string]*messagev1.MarkReadReq)
	g := startTestGateway(t, gatewayConfig{
		onFrame: func(ws *websocket.Conn, f *framev1.Frame) bool {
			switch framev1.Cmd(f.Cmd) {
			case framev1.Cmd_CMD_MARK_READ:
				var req messagev1.MarkReadReq
				if err := proto.Unmarshal(f.Body, &req); err != nil {
					return false
				}
				mu.Lock()
				got[req.GetCid()] = &req
				mu.Unlock()
				if req.GetCid() == "bad" {
					writeServerFrame(ws, &framev1.Frame{Cmd: f.Cmd, ReqId: f.ReqId,
						Flags: uint32(framev1.FrameFlag_FLAG_RESPONSE), Code: int32(commonv1.Code_CODE_INVALID_PARAM), Msg: "bad cid"})
					return true
				}
				body, _ := proto.Marshal(&messagev1.MarkReadResp{Cid: req.GetCid(), ReadSeq: req.GetSeq()})
				writeServerFrame(ws, &framev1.Frame{Cmd: f.Cmd, ReqId: f.ReqId,
					Flags: uint32(framev1.FrameFlag_FLAG_RESPONSE), Body: body})
				return true
			case framev1.Cmd_CMD_PING:
				// 不响应，用于超时测试。
				return true
			}
			return false
		},
	})
	c := dialTest(t, g.wsURL, nil)
	ctx := context.Background()

	// 并发请求，验证按 req_id 匹配各自响应。
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			cid := "s:a:" + string(rune('a'+i))
			resp, err := c.MarkRead(ctx, cid, uint64(i+1))
			if err != nil {
				t.Errorf("MarkRead %s: %v", cid, err)
				return
			}
			if resp.GetCid() != cid || resp.GetReadSeq() != uint64(i+1) {
				t.Errorf("响应串号: %+v", resp)
			}
		}(i)
	}
	wg.Wait()
	mu.Lock()
	n := len(got)
	mu.Unlock()
	if n != 10 {
		t.Errorf("服务端收到 %d 个请求, want 10", n)
	}

	// 业务错误。
	_, err := c.MarkRead(ctx, "bad", 1)
	var rpcErr *RPCError
	if !errors.As(err, &rpcErr) || rpcErr.Code != commonv1.Code_CODE_INVALID_PARAM || rpcErr.Msg != "bad cid" {
		t.Errorf("RPCError = %v", err)
	}

	// 请求超时。
	pctx, cancel := context.WithTimeout(ctx, 30*time.Millisecond)
	defer cancel()
	if err := c.Ping(pctx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("Ping 超时 err = %v", err)
	}
	// 超时后 pending 清理，后续请求仍可正常完成。
	if resp, err := c.MarkRead(ctx, "after", 9); err != nil || resp.GetReadSeq() != 9 {
		t.Errorf("超时后请求 = %+v, %v", resp, err)
	}
}

func TestEventsKickAndLargeFrame(t *testing.T) {
	bigText := strings.Repeat("x", 2000)
	var once sync.Once
	g := startTestGateway(t, gatewayConfig{
		authResp: &framev1.AuthResp{Uid: "alice", HeartbeatSec: 30},
		onReady: func(ws *websocket.Conn) {
			once.Do(func() {
				push := &eventv1.EventPush{Events: []*eventv1.Event{
					{
						Type: eventv1.EventType_EVENT_MESSAGE_NEW, Cid: "s:alice:bob", ChannelSeq: 5, MsgIndex: 2,
						OperatorUid: "bob", CreatedAt: 100,
						Payload: &eventv1.Event_MessageNew{MessageNew: &messagev1.Message{
							Cid: "s:alice:bob", Seq: 5, SenderUid: "bob",
							Type: messagev1.MsgType_MSG_TEXT, Content: mustText(t, bigText),
						}},
					},
					{
						Type: eventv1.EventType_EVENT_CONVERSATION_READ, Cid: "s:alice:bob", UserSeq: 3,
						Payload: &eventv1.Event_ConversationRead{ConversationRead: &eventv1.ConversationRead{
							Cid: "s:alice:bob", ReadSeq: 4, ReadMsgIndex: 2,
						}},
					},
				}}
				body, _ := proto.Marshal(push)
				writeServerFrame(ws, &framev1.Frame{Cmd: uint32(framev1.Cmd_CMD_EVENT_PUSH), Body: body})
				kickBody, _ := proto.Marshal(&framev1.KickNotify{Reason: 4002, ByDeviceName: "phone"})
				writeServerFrame(ws, &framev1.Frame{Cmd: uint32(framev1.Cmd_CMD_KICK), Body: kickBody})
			})
		},
	})
	c := dialTest(t, g.wsURL, nil)
	events := make([]*eventv1.Event, 0, 2)
	deadline := time.After(2 * time.Second)
	for len(events) < 2 {
		select {
		case ev, ok := <-c.Events():
			if !ok {
				t.Fatal("事件通道提前关闭")
			}
			events = append(events, ev)
		case <-deadline:
			t.Fatalf("只收到 %d 个事件", len(events))
		}
	}
	if events[0].GetType() != eventv1.EventType_EVENT_MESSAGE_NEW || events[0].GetChannelSeq() != 5 {
		t.Errorf("事件 0 = %+v", events[0])
	}
	var tc messagev1.TextContent
	if err := proto.Unmarshal(events[0].GetMessageNew().GetContent(), &tc); err != nil || tc.GetText() != bigText {
		t.Errorf("大事件文本解码不一致: len=%d err=%v", len(tc.GetText()), err)
	}
	if events[1].GetType() != eventv1.EventType_EVENT_CONVERSATION_READ || events[1].GetUserSeq() != 3 {
		t.Errorf("事件 1 = %+v", events[1])
	}
	select {
	case k := <-c.Kicks():
		if k.GetReason() != 4002 || k.GetByDeviceName() != "phone" {
			t.Errorf("Kick = %+v", k)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("未收到 KICK")
	}
}

func mustText(t *testing.T, s string) []byte {
	t.Helper()
	b, err := proto.Marshal(&messagev1.TextContent{Text: s})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestHighLevelMethods(t *testing.T) {
	var mu sync.Mutex
	seen := map[framev1.Cmd]proto.Message{}
	g := startTestGateway(t, gatewayConfig{
		authResp: &framev1.AuthResp{Uid: "alice", HeartbeatSec: 30},
		onFrame: func(ws *websocket.Conn, f *framev1.Frame) bool {
			cmd := framev1.Cmd(f.Cmd)
			var resp proto.Message
			switch cmd {
			case framev1.Cmd_CMD_SEND_MSG:
				var req messagev1.SendMsgReq
				if err := proto.Unmarshal(f.Body, &req); err != nil {
					return false
				}
				mu.Lock()
				seen[cmd] = req.ProtoReflect().Interface()
				mu.Unlock()
				if req.GetType() != messagev1.MsgType_MSG_TEXT || req.GetClientMsgId() != "c1" || req.GetCid() != "s:alice:bob" {
					_ = proto.Unmarshal(f.Body, &req)
				}
				var tc messagev1.TextContent
				_ = proto.Unmarshal(req.GetContent(), &tc)
				if tc.GetText() != "hello" {
					writeServerFrame(ws, &framev1.Frame{Cmd: f.Cmd, ReqId: f.ReqId,
						Flags: uint32(framev1.FrameFlag_FLAG_RESPONSE), Code: int32(commonv1.Code_CODE_MSG_INVALID), Msg: "text mismatch"})
					return true
				}
				resp = &messagev1.SendMsgResp{Cid: req.GetCid(), Seq: 9, MsgId: 99, CreatedAt: 1234, ClientMsgId: "c1"}
			case framev1.Cmd_CMD_MARK_READ:
				var req messagev1.MarkReadReq
				_ = proto.Unmarshal(f.Body, &req)
				mu.Lock()
				seen[cmd] = req.ProtoReflect().Interface()
				mu.Unlock()
				resp = &messagev1.MarkReadResp{Cid: req.GetCid(), ReadSeq: req.GetSeq()}
			case framev1.Cmd_CMD_SET_CONV_SETTINGS:
				var req channelv1.SetConvSettingsReq
				_ = proto.Unmarshal(f.Body, &req)
				mu.Lock()
				seen[cmd] = req.ProtoReflect().Interface()
				mu.Unlock()
				resp = nil
			case framev1.Cmd_CMD_SYNC_USER_EVENTS:
				var req syncv1.SyncUserEventsReq
				_ = proto.Unmarshal(f.Body, &req)
				mu.Lock()
				seen[cmd] = req.ProtoReflect().Interface()
				mu.Unlock()
				resp = &syncv1.SyncUserEventsResp{MaxSeq: req.GetSinceSeq() + 1, HasMore: false}
			case framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS:
				var req syncv1.SyncChannelEventsReq
				_ = proto.Unmarshal(f.Body, &req)
				mu.Lock()
				seen[cmd] = req.ProtoReflect().Interface()
				mu.Unlock()
				resp = &syncv1.SyncChannelEventsResp{MaxSeq: req.GetAfterSeq() + 2}
			case framev1.Cmd_CMD_SYNC_CONVERSATIONS:
				var req syncv1.SyncConversationsReq
				_ = proto.Unmarshal(f.Body, &req)
				mu.Lock()
				seen[cmd] = req.ProtoReflect().Interface()
				mu.Unlock()
				resp = &syncv1.SyncConversationsResp{SyncTs: 555, NextCursor: "cur"}
			case framev1.Cmd_CMD_CREATE_CONVERSATION:
				var req channelv1.CreateConversationReq
				_ = proto.Unmarshal(f.Body, &req)
				mu.Lock()
				seen[cmd] = req.ProtoReflect().Interface()
				mu.Unlock()
				resp = &channelv1.Conversation{Cid: "s:alice:" + req.GetPeerUid(), PeerUid: req.GetPeerUid()}
			default:
				return false
			}
			var body []byte
			if resp != nil {
				body, _ = proto.Marshal(resp)
			}
			writeServerFrame(ws, &framev1.Frame{Cmd: f.Cmd, ReqId: f.ReqId,
				Flags: uint32(framev1.FrameFlag_FLAG_RESPONSE), Body: body})
			return true
		},
	})
	c := dialTest(t, g.wsURL, nil)
	ctx := context.Background()

	sendResp, err := c.SendText(ctx, "s:alice:bob", "hello", "c1")
	if err != nil || sendResp.GetSeq() != 9 || sendResp.GetMsgId() != 99 || sendResp.GetCreatedAt() != 1234 {
		t.Fatalf("SendText = %+v, %v", sendResp, err)
	}
	readResp, err := c.MarkRead(ctx, "s:alice:bob", 9)
	if err != nil || readResp.GetReadSeq() != 9 {
		t.Fatalf("MarkRead = %+v, %v", readResp, err)
	}
	if err := c.SetConvSettings(ctx, "s:alice:bob", true, true); err != nil {
		t.Fatalf("SetConvSettings: %v", err)
	}
	ue, err := c.SyncUserEvents(ctx, 5, 100)
	if err != nil || ue.GetMaxSeq() != 6 {
		t.Fatalf("SyncUserEvents = %+v, %v", ue, err)
	}
	ce, err := c.SyncChannelEvents(ctx, "s:alice:bob", 7, 200)
	if err != nil || ce.GetMaxSeq() != 9 {
		t.Fatalf("SyncChannelEvents = %+v, %v", ce, err)
	}
	cv, err := c.SyncConversations(ctx, 1000, "cur", 50)
	if err != nil || cv.GetSyncTs() != 555 || cv.GetNextCursor() != "cur" {
		t.Fatalf("SyncConversations = %+v, %v", cv, err)
	}
	conv, err := c.CreateConversation(ctx, "bob")
	if err != nil || conv.GetCid() != "s:alice:bob" {
		t.Fatalf("CreateConversation = %+v, %v", conv, err)
	}
	if err := c.Logout(ctx); err != nil {
		t.Fatalf("Logout: %v", err)
	}
	// 等服务端关闭连接。
	select {
	case <-c.Done():
	case <-time.After(2 * time.Second):
		t.Fatal("Logout 后连接未关闭")
	}
	mu.Lock()
	defer mu.Unlock()
	if len(seen) != 7 {
		t.Errorf("服务端看到的请求种类 = %d, want 7", len(seen))
	}
	if req := seen[framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS].(*syncv1.SyncChannelEventsReq); req.GetLimit() != 200 || req.GetAfterSeq() != 7 {
		t.Errorf("SyncChannelEventsReq = %+v", req)
	}
	if req := seen[framev1.Cmd_CMD_SET_CONV_SETTINGS].(*channelv1.SetConvSettingsReq); !req.GetPinned() || !req.GetMuted() {
		t.Errorf("SetConvSettingsReq = %+v", req)
	}
}

func TestPingLoopAndAbnormalClose(t *testing.T) {
	pingCh := make(chan struct{}, 4)
	g := startTestGateway(t, gatewayConfig{
		authResp: &framev1.AuthResp{Uid: "alice", HeartbeatSec: 1},
		onFrame: func(ws *websocket.Conn, f *framev1.Frame) bool {
			if framev1.Cmd(f.Cmd) == framev1.Cmd_CMD_PING {
				pingCh <- struct{}{}
				return false // 默认回复空响应
			}
			return false
		},
	})
	c := dialTest(t, g.wsURL, nil)
	select {
	case <-pingCh:
	case <-time.After(3 * time.Second):
		t.Fatal("未收到自动 PING")
	}
	if err := c.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
	if err := c.Close(); err != nil {
		t.Errorf("重复 Close: %v", err)
	}

	// 服务端异常关闭（非正常关闭码），等待中的请求应返回 CloseError。
	g2 := startTestGateway(t, gatewayConfig{
		onReady: func(ws *websocket.Conn) {
			_ = ws.Close(websocket.StatusPolicyViolation, "kicked")
		},
		onFrame: func(ws *websocket.Conn, f *framev1.Frame) bool { return true }, // 不响应
	})
	c2, err := Dial(context.Background(), Config{
		URL: g2.wsURL, Token: "t", DeviceID: "d",
		RequestTimeout: 2 * time.Second, DialTimeout: 2 * time.Second, Logger: discardLogger(),
	})
	if err == nil {
		// 可能 auth 响应后立刻关闭：等待 done 并检查 Err。
		select {
		case <-c2.Done():
		case <-time.After(2 * time.Second):
			t.Fatal("连接未关闭")
		}
		var ce *CloseError
		if !errors.As(c2.Err(), &ce) {
			t.Errorf("Err = %v，期望 CloseError", c2.Err())
		}
		// 关闭后 Request 快速失败。
		if err := c2.Ping(context.Background()); err == nil {
			t.Error("关闭后 Ping 应失败")
		}
		_ = c2.Close()
	} else {
		var ce *CloseError
		if !errors.As(err, &ce) {
			t.Logf("Dial 返回错误: %v", err)
		}
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
