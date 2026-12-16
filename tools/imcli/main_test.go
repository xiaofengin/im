package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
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
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/gateway/framecode"
	"github.com/xiaofeng/im/server/tools/imcli/internal/client"
	"github.com/xiaofeng/im/server/tools/imcli/internal/state"
)

func TestUUIDv7(t *testing.T) {
	now := time.UnixMilli(0x0123456789ab)
	id, err := newUUIDv7At(now)
	if err != nil {
		t.Fatalf("newUUIDv7At: %v", err)
	}
	if len(id) != 36 || id[8] != '-' || id[13] != '-' || id[18] != '-' || id[23] != '-' {
		t.Fatalf("UUID 格式非法: %q", id)
	}
	if id[14] != '7' {
		t.Errorf("version 位 = %c, want 7", id[14])
	}
	switch id[19] {
	case '8', '9', 'a', 'b':
	default:
		t.Errorf("variant 位 = %c", id[19])
	}
	hexNoDash := strings.ReplaceAll(id, "-", "")
	if !strings.HasPrefix(hexNoDash, "0123456789ab") {
		t.Errorf("时间戳前缀 = %s", hexNoDash[:12])
	}
	other, err := newUUIDv7At(now)
	if err != nil || other == id {
		t.Errorf("随机部分应不同: %q vs %q (err=%v)", id, other, err)
	}
	live, err := newUUIDv7()
	if err != nil || len(live) != 36 || live[14] != '7' {
		t.Errorf("newUUIDv7 = %q, %v", live, err)
	}
}

func TestPlatformAndDeviceHelpers(t *testing.T) {
	cases := map[string]commonv1.Platform{
		"":        commonv1.Platform_PLATFORM_LINUX,
		"ios":     commonv1.Platform_PLATFORM_IOS,
		"ANDROID": commonv1.Platform_PLATFORM_ANDROID,
		"ipados":  commonv1.Platform_PLATFORM_IPADOS,
		"windows": commonv1.Platform_PLATFORM_WINDOWS,
		"macos":   commonv1.Platform_PLATFORM_MACOS,
		"darwin":  commonv1.Platform_PLATFORM_MACOS,
		"linux":   commonv1.Platform_PLATFORM_LINUX,
		"web":     commonv1.Platform_PLATFORM_WEB,
	}
	for in, want := range cases {
		got, err := parsePlatform(in)
		if err != nil || got != want {
			t.Errorf("parsePlatform(%q) = %v, %v; want %v", in, got, err, want)
		}
	}
	if _, err := parsePlatform("symbian"); err == nil {
		t.Error("未知平台应报错")
	}
	if got := sanitizeDevicePart("MacBook-Pro.local!!"); got != "MacBook-Prolocal" {
		t.Errorf("sanitizeDevicePart = %q", got)
	}
	if got := sanitizeDevicePart(strings.Repeat("a", 80)); len(got) != 40 {
		t.Errorf("sanitize 截断长度 = %d", len(got))
	}
	id1 := defaultDeviceID()
	id2 := defaultDeviceID()
	if !strings.HasPrefix(id1, "imcli-") || len(id1) > 64 || id1 == id2 {
		t.Errorf("defaultDeviceID = %q / %q", id1, id2)
	}
	if defaultPlatform() == "" {
		t.Error("defaultPlatform 为空")
	}
	if envOr("IMCLI_TEST_UNSET_ENV", "def") != "def" {
		t.Error("envOr 默认值错误")
	}
	t.Setenv("IMCLI_TEST_ENV", "v")
	if envOr("IMCLI_TEST_ENV", "def") != "v" {
		t.Error("envOr 未取环境变量")
	}
}

func writeTestKeys(t *testing.T) (dir, privPath, pubPath string) {
	t.Helper()
	priv, pub, err := auth.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	dir = t.TempDir()
	privPath = filepath.Join(dir, "jwt_private.pem")
	pubPath = filepath.Join(dir, "jwt_public.pem")
	if err := os.WriteFile(privPath, priv, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pubPath, pub, 0o600); err != nil {
		t.Fatal(err)
	}
	return dir, privPath, pubPath
}

func TestResolveToken(t *testing.T) {
	// --token 原样返回。
	g := globalOpts{token: "direct-token"}
	if tok, err := g.resolveToken(); err != nil || tok != "direct-token" {
		t.Errorf("passthrough = %q, %v", tok, err)
	}
	// 缺 token 与 uid。
	g = globalOpts{}
	if _, err := g.resolveToken(); err == nil {
		t.Error("缺 token/uid 应报错")
	}
	// TTL 非法。
	g = globalOpts{uid: "alice", tokenTTL: -time.Second}
	if _, err := g.resolveToken(); err == nil {
		t.Error("负 TTL 应报错")
	}
	// 密钥不存在。
	g = globalOpts{uid: "alice", tokenTTL: time.Hour, jwtIssuer: "im",
		jwtPrivate: filepath.Join(t.TempDir(), "no.pem"), jwtPublic: filepath.Join(t.TempDir(), "no2.pem")}
	if _, err := g.resolveToken(); err == nil {
		t.Error("缺密钥应报错")
	}
	// 正常签发并可被 auth 验证。
	_, priv, pub := writeTestKeys(t)
	g = globalOpts{uid: "alice", tokenTTL: time.Hour, jwtIssuer: "im", jwtPrivate: priv, jwtPublic: pub}
	tok, err := g.resolveToken()
	if err != nil {
		t.Fatalf("resolveToken: %v", err)
	}
	keys, err := auth.New(auth.Options{Issuer: "im", TTL: time.Hour, PrivateKey: priv, PublicKey: pub})
	if err != nil {
		t.Fatal(err)
	}
	claims, err := keys.Verify(tok)
	if err != nil || claims.UID != "alice" || claims.Role != auth.RoleUser || claims.TokenVersion != 1 {
		t.Errorf("claims = %+v, %v", claims, err)
	}
}

func TestRunSimpleCommands(t *testing.T) {
	var out, errBuf bytes.Buffer
	if err := run([]string{"--version"}, strings.NewReader(""), &out, &errBuf); err != nil || !strings.Contains(out.String(), "imcli") {
		t.Errorf("--version = %q, %v", out.String(), err)
	}
	out.Reset()
	if err := run([]string{"help"}, strings.NewReader(""), &out, &errBuf); err != nil || !strings.Contains(out.String(), "用法") {
		t.Errorf("help = %q, %v", out.String(), err)
	}
	out.Reset()
	if err := run([]string{"--token", "abc", "token"}, strings.NewReader(""), &out, &errBuf); err != nil || strings.TrimSpace(out.String()) != "abc" {
		t.Errorf("token = %q, %v", out.String(), err)
	}
	if err := run([]string{}, strings.NewReader(""), &out, &errBuf); err == nil {
		t.Error("无命令应报错")
	}
	if err := run([]string{"bogus"}, strings.NewReader(""), &out, &errBuf); err == nil {
		t.Error("未知命令应报错")
	}
	if err := run([]string{"--uid", "u", "--token-ttl", "0s", "token"}, strings.NewReader(""), &out, &errBuf); err == nil {
		t.Error("非法 TTL 应报错")
	}
	if err := run([]string{"--timeout", "0s", "--token", "t", "--device-id", "d", "send", "--cid", "c", "--text", "x"}, strings.NewReader(""), &out, &errBuf); err == nil {
		t.Error("非法 timeout 应报错")
	}
	// 子命令参数错误。
	out.Reset()
	errBuf.Reset()
	if err := run([]string{"--token", "t", "send"}, strings.NewReader(""), &out, &errBuf); err == nil {
		t.Error("send 缺 cid 应报错")
	}
	if err := run([]string{"--token", "t", "mark-read", "--cid", "c"}, strings.NewReader(""), &out, &errBuf); err == nil {
		t.Error("mark-read 缺 seq 应报错")
	}
	if err := run([]string{"--token", "t", "conv-settings"}, strings.NewReader(""), &out, &errBuf); err == nil {
		t.Error("conv-settings 缺 cid 应报错")
	}
	if err := run([]string{"--token", "t", "conv-create"}, strings.NewReader(""), &out, &errBuf); err == nil {
		t.Error("conv-create 缺 peer 应报错")
	}
	if err := run([]string{"--token", "t", "chat"}, strings.NewReader(""), &out, &errBuf); err == nil {
		t.Error("chat 缺 cid 应报错")
	}
	if err := run([]string{"--token", "t", "--platform", "bogus", "ping"}, strings.NewReader(""), &out, &errBuf); err == nil {
		t.Error("非法 platform 应报错")
	}
}

func TestDialAndResolveWithGeneratedToken(t *testing.T) {
	// 使用本地签发 token 走完整 Dial。
	_, priv, pub := writeTestKeys(t)
	gw := startMainGateway(t, mainGWConfig{}, nil)
	g := globalOpts{
		url: gw.wsURL, uid: "alice", jwtIssuer: "im", jwtPrivate: priv, jwtPublic: pub,
		tokenTTL: time.Hour, deviceID: "d1", deviceName: "dev", platform: "linux",
		appVersion: "a", sdkVersion: "s", timeout: 2 * time.Second,
	}
	c, err := g.dial(context.Background(), newLogger(false, io.Discard))
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	if c.AuthResp().GetUid() != "alice" {
		t.Errorf("uid = %q", c.AuthResp().GetUid())
	}
	_ = c.Close()
}

// ---------- 极简测试网关 ----------

type mainGWConfig struct {
	authResp *framev1.AuthResp
	handle   func(ws *websocket.Conn, f *framev1.Frame) bool
}

type mainGW struct {
	t      *testing.T
	srv    *httptest.Server
	wsURL  string
	frames chan *framev1.Frame
}

func startMainGateway(t *testing.T, cfg mainGWConfig, onReady func(ws *websocket.Conn)) *mainGW {
	t.Helper()
	gw := &mainGW{t: t, frames: make(chan *framev1.Frame, 256)}
	gw.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{Subprotocols: []string{client.Subprotocol}})
		if err != nil {
			return
		}
		defer ws.CloseNow()
		f, err := readMainFrame(ws)
		if err != nil {
			return
		}
		resp := cfg.authResp
		if resp == nil {
			resp = &framev1.AuthResp{Uid: "alice", HeartbeatSec: 30, UserSeq: 1}
		}
		body, _ := proto.Marshal(resp)
		writeMainFrame(ws, &framev1.Frame{Cmd: f.Cmd, ReqId: f.ReqId,
			Flags: uint32(framev1.FrameFlag_FLAG_RESPONSE), Body: body})
		if onReady != nil {
			onReady(ws)
		}
		for {
			f, err := readMainFrame(ws)
			if err != nil {
				return
			}
			select {
			case gw.frames <- f:
			default:
			}
			handled := false
			if cfg.handle != nil {
				handled = cfg.handle(ws, f)
			}
			if !handled {
				writeMainFrame(ws, &framev1.Frame{Cmd: f.Cmd, ReqId: f.ReqId,
					Flags: uint32(framev1.FrameFlag_FLAG_RESPONSE)})
			}
			if framev1.Cmd(f.Cmd) == framev1.Cmd_CMD_LOGOUT {
				_ = ws.Close(websocket.StatusNormalClosure, "bye")
				return
			}
		}
	}))
	t.Cleanup(gw.srv.Close)
	gw.wsURL = "ws" + strings.TrimPrefix(gw.srv.URL, "http") + "/ws"
	return gw
}

func readMainFrame(ws *websocket.Conn) (*framev1.Frame, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	typ, data, err := ws.Read(ctx)
	if err != nil {
		return nil, err
	}
	if typ != websocket.MessageBinary {
		return nil, errors.New("not binary")
	}
	return framecode.UnmarshalLimit(data, 64<<10)
}

func writeMainFrame(ws *websocket.Conn, f *framev1.Frame) {
	data, err := framecode.Marshal(f)
	if err != nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = ws.Write(ctx, websocket.MessageBinary, data)
}

func replyMain(ws *websocket.Conn, f *framev1.Frame, code commonv1.Code, msg string, resp proto.Message) {
	var body []byte
	if resp != nil {
		body, _ = proto.Marshal(resp)
	}
	writeMainFrame(ws, &framev1.Frame{Cmd: f.Cmd, ReqId: f.ReqId,
		Flags: uint32(framev1.FrameFlag_FLAG_RESPONSE), Code: int32(code), Msg: msg, Body: body})
}

// ---------- CLI 命令端到端（假网关） ----------

func runCLI(t *testing.T, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	var out, errBuf bytes.Buffer
	err = run(args, strings.NewReader(""), &out, &errBuf)
	return out.String(), errBuf.String(), err
}

func TestCLISendAndMarkReadAndPing(t *testing.T) {
	var mu sync.Mutex
	var sendReq *messagev1.SendMsgReq
	var readReq *messagev1.MarkReadReq
	gw := startMainGateway(t, mainGWConfig{
		handle: func(ws *websocket.Conn, f *framev1.Frame) bool {
			switch framev1.Cmd(f.Cmd) {
			case framev1.Cmd_CMD_SEND_MSG:
				var req messagev1.SendMsgReq
				_ = proto.Unmarshal(f.Body, &req)
				mu.Lock()
				sendReq = &req
				mu.Unlock()
				replyMain(ws, f, 0, "", &messagev1.SendMsgResp{
					Cid: req.GetCid(), Seq: 9, MsgId: 99, CreatedAt: 1234, ClientMsgId: req.GetClientMsgId(),
				})
				return true
			case framev1.Cmd_CMD_MARK_READ:
				var req messagev1.MarkReadReq
				_ = proto.Unmarshal(f.Body, &req)
				mu.Lock()
				readReq = &req
				mu.Unlock()
				replyMain(ws, f, 0, "", &messagev1.MarkReadResp{Cid: req.GetCid(), ReadSeq: req.GetSeq()})
				return true
			}
			return false
		},
	}, nil)
	base := []string{"--url", gw.wsURL, "--token", "tok", "--device-id", "d1"}

	// 人类可读输出。
	out, _, err := runCLI(t, append(base, "send", "--cid", "s:alice:bob", "--text", "hello")...)
	if err != nil {
		t.Fatalf("send: %v", err)
	}
	if !strings.Contains(out, "ACK cid=s:alice:bob seq=9 msg_id=99 created_at=1234") {
		t.Errorf("send 输出 = %q", out)
	}
	mu.Lock()
	req := sendReq
	mu.Unlock()
	if req == nil || req.GetType() != messagev1.MsgType_MSG_TEXT || len(req.GetClientMsgId()) != 36 ||
		req.GetClientMsgId()[14] != '7' {
		t.Errorf("SendMsgReq = %+v", req)
	}
	var tc messagev1.TextContent
	if err := proto.Unmarshal(req.GetContent(), &tc); err != nil || tc.GetText() != "hello" {
		t.Errorf("文本内容 = %q, %v", tc.GetText(), err)
	}

	// 位置参数 + 指定 client_msg_id。
	if _, _, err := runCLI(t, append(base, "send", "--cid", "s:alice:bob", "--client-msg-id", "c1", "hello", "world")...); err != nil {
		t.Fatalf("send positional: %v", err)
	}
	mu.Lock()
	req = sendReq
	mu.Unlock()
	if req.GetClientMsgId() != "c1" {
		t.Errorf("client_msg_id = %q", req.GetClientMsgId())
	}
	if err := proto.Unmarshal(req.GetContent(), &tc); err != nil || tc.GetText() != "hello world" {
		t.Errorf("位置参数文本 = %q", tc.GetText())
	}

	// --json 输出 protojson。
	out, _, err = runCLI(t, append([]string{"--json"}, append(base, "send", "--cid", "s:alice:bob", "--text", "j", "--client-msg-id", "c2")...)...)
	if err != nil {
		t.Fatalf("send json: %v", err)
	}
	if !strings.Contains(out, `"seq":"9"`) || !strings.Contains(out, `"cid":"s:alice:bob"`) {
		t.Errorf("json 输出 = %q", out)
	}

	// mark-read。
	out, _, err = runCLI(t, append(base, "mark-read", "--cid", "s:alice:bob", "--seq", "7")...)
	if err != nil || !strings.Contains(out, "MARK_READ cid=s:alice:bob read_seq=7") {
		t.Errorf("mark-read 输出 = %q, %v", out, err)
	}
	mu.Lock()
	rr := readReq
	mu.Unlock()
	if rr == nil || rr.GetCid() != "s:alice:bob" || rr.GetSeq() != 7 {
		t.Errorf("MarkReadReq = %+v", rr)
	}

	// ping（默认回复空响应）。
	out, _, err = runCLI(t, append(base, "ping")...)
	if err != nil || !strings.Contains(out, "PONG uid=alice") {
		t.Errorf("ping 输出 = %q, %v", out, err)
	}

	// conv-settings / conv-create。
	var settingsReq *channelv1.SetConvSettingsReq
	gw2 := startMainGateway(t, mainGWConfig{
		handle: func(ws *websocket.Conn, f *framev1.Frame) bool {
			if framev1.Cmd(f.Cmd) == framev1.Cmd_CMD_SET_CONV_SETTINGS {
				var req channelv1.SetConvSettingsReq
				_ = proto.Unmarshal(f.Body, &req)
				mu.Lock()
				settingsReq = &req
				mu.Unlock()
				replyMain(ws, f, 0, "", nil)
				return true
			}
			if framev1.Cmd(f.Cmd) == framev1.Cmd_CMD_CREATE_CONVERSATION {
				var req channelv1.CreateConversationReq
				_ = proto.Unmarshal(f.Body, &req)
				replyMain(ws, f, 0, "", &channelv1.Conversation{Cid: "s:alice:" + req.GetPeerUid(), PeerUid: req.GetPeerUid()})
				return true
			}
			return false
		},
	}, nil)
	base2 := []string{"--url", gw2.wsURL, "--token", "tok", "--device-id", "d1"}
	out, _, err = runCLI(t, append(base2, "conv-settings", "--cid", "g:1", "--pinned", "--muted")...)
	if err != nil || !strings.Contains(out, "OK SET_CONV_SETTINGS cid=g:1 pinned=true muted=true") {
		t.Errorf("conv-settings 输出 = %q, %v", out, err)
	}
	mu.Lock()
	sr := settingsReq
	mu.Unlock()
	if sr == nil || !sr.GetPinned() || !sr.GetMuted() {
		t.Errorf("SetConvSettingsReq = %+v", sr)
	}
	out, _, err = runCLI(t, append(base2, "conv-create", "--peer", "bob")...)
	if err != nil || !strings.Contains(out, "CONV cid=s:alice:bob") {
		t.Errorf("conv-create 输出 = %q, %v", out, err)
	}
}

func TestCLISyncAndStateAndDedupe(t *testing.T) {
	var mu sync.Mutex
	var calls []framev1.Cmd
	var userSince []uint64
	var convSince []int64
	var chanAfter []uint64
	channelEvent := func(seq uint64) *eventv1.Event {
		return &eventv1.Event{
			Type: eventv1.EventType_EVENT_MESSAGE_NEW, Cid: "s:alice:bob", ChannelSeq: seq, MsgIndex: seq,
			OperatorUid: "bob", CreatedAt: 100 + int64(seq),
			Payload: &eventv1.Event_MessageNew{MessageNew: &messagev1.Message{
				Cid: "s:alice:bob", Seq: seq, SenderUid: "bob", MsgId: seq, ClientMsgId: "c",
				Type: messagev1.MsgType_MSG_TEXT, Content: mustMarshalText(t, "m"),
				Status: messagev1.MsgStatus_MSG_STATUS_NORMAL, MsgIndex: seq,
			}},
		}
	}
	userEv := &eventv1.Event{
		Type: eventv1.EventType_EVENT_CONVERSATION_READ, Cid: "s:alice:bob", UserSeq: 1,
		Payload: &eventv1.Event_ConversationRead{ConversationRead: &eventv1.ConversationRead{
			Cid: "s:alice:bob", ReadSeq: 1, ReadMsgIndex: 1,
		}},
	}
	gw := startMainGateway(t, mainGWConfig{
		handle: func(ws *websocket.Conn, f *framev1.Frame) bool {
			cmd := framev1.Cmd(f.Cmd)
			mu.Lock()
			calls = append(calls, cmd)
			mu.Unlock()
			switch cmd {
			case framev1.Cmd_CMD_SYNC_USER_EVENTS:
				var req syncv1.SyncUserEventsReq
				_ = proto.Unmarshal(f.Body, &req)
				mu.Lock()
				userSince = append(userSince, req.GetSinceSeq())
				first := len(userSince) == 1
				mu.Unlock()
				resp := &syncv1.SyncUserEventsResp{MaxSeq: req.GetSinceSeq(), MinSeq: 1}
				if first && req.GetSinceSeq() == 0 {
					resp.Events = []*eventv1.Event{userEv}
					resp.MaxSeq = 1
				}
				replyMain(ws, f, 0, "", resp)
				return true
			case framev1.Cmd_CMD_SYNC_CONVERSATIONS:
				var req syncv1.SyncConversationsReq
				_ = proto.Unmarshal(f.Body, &req)
				mu.Lock()
				convSince = append(convSince, req.GetSinceTs())
				first := len(convSince) == 1
				mu.Unlock()
				resp := &syncv1.SyncConversationsResp{SyncTs: 5000}
				if first && req.GetSinceTs() == 0 {
					resp.Conversations = []*channelv1.Conversation{{
						Cid: "s:alice:bob", Type: channelv1.ConvType_CONV_TYPE_SINGLE, PeerUid: "bob",
						StartSeq: 1, MaxSeq: 2, MsgCount: 2, ReadSeq: 1, ReadMsgIndex: 1, UnreadCount: 1,
						LastMsg: &messagev1.Message{Seq: 2}, LastMsgAt: 120,
					}}
				}
				replyMain(ws, f, 0, "", resp)
				return true
			case framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS:
				var req syncv1.SyncChannelEventsReq
				_ = proto.Unmarshal(f.Body, &req)
				mu.Lock()
				chanAfter = append(chanAfter, req.GetAfterSeq())
				first := len(chanAfter) == 1
				mu.Unlock()
				resp := &syncv1.SyncChannelEventsResp{MaxSeq: req.GetAfterSeq(), StartSeq: 1}
				if first && req.GetAfterSeq() == 0 {
					resp.Events = []*eventv1.Event{channelEvent(1), channelEvent(2)}
					resp.MaxSeq = 2
				}
				replyMain(ws, f, 0, "", resp)
				return true
			}
			return false
		},
	}, nil)
	statePath := filepath.Join(t.TempDir(), "state.json")
	base := []string{"--url", gw.wsURL, "--token", "tok", "--device-id", "d1", "--state", statePath}

	out, _, err := runCLI(t, append(base, "sync", "--cid", "s:alice:bob")...)
	if err != nil {
		t.Fatalf("sync #1: %v", err)
	}
	for _, want := range []string{
		"[event] conversation.read", "[event] message.new", "CONV cid=s:alice:bob", "SYNC_OK",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("sync 输出缺少 %q: %s", want, out)
		}
	}
	if strings.Count(out, "message.new") != 2 {
		t.Errorf("应输出 2 条 message.new: %s", out)
	}
	// 事件顺序：seq=1 在 seq=2 之前。
	if strings.Index(out, "seq=1 ") > strings.Index(out, "seq=2 ") {
		t.Errorf("消息顺序错误: %s", out)
	}
	st, err := state.Load(statePath)
	if err != nil {
		t.Fatal(err)
	}
	if st.UserSeqValue() != 1 || st.ConvSyncTsValue() != 5000 {
		t.Errorf("游标 = %d/%d", st.UserSeqValue(), st.ConvSyncTsValue())
	}
	conv, ok := st.Conversation("s:alice:bob")
	if !ok || conv.SyncedSeq != 2 || conv.LastMsgSeq != 2 || conv.ReadSeq != 1 || conv.UnreadCount != 1 {
		t.Errorf("会话状态 = %+v", conv)
	}

	// 第二次同步：使用持久化游标，服务端不再返回事件，不重复输出。
	out, _, err = runCLI(t, append(base, "sync", "--cid", "s:alice:bob")...)
	if err != nil {
		t.Fatalf("sync #2: %v", err)
	}
	if strings.Contains(out, "message.new") || strings.Contains(out, "conversation.read") {
		t.Errorf("第二次同步不应重复输出事件: %s", out)
	}
	if !strings.Contains(out, "SYNC_OK") {
		t.Errorf("第二次同步缺少 SYNC_OK: %s", out)
	}
	mu.Lock()
	if len(userSince) < 2 || userSince[1] != 1 {
		t.Errorf("第二次 user since = %v", userSince)
	}
	if len(convSince) < 2 || convSince[1] != 5000 {
		t.Errorf("第二次 conv since = %v", convSince)
	}
	if len(chanAfter) < 2 || chanAfter[1] != 2 {
		t.Errorf("第二次 channel after = %v", chanAfter)
	}

	// --full 忽略本地游标重拉。
	userSince = nil
	convSince = nil
	chanAfter = nil
	mu.Unlock()
	_, _, err = runCLI(t, append(base, "--full", "sync", "--cid", "s:alice:bob")...)
	if err != nil {
		t.Fatalf("sync full: %v", err)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(userSince) == 0 || userSince[0] != 0 || len(convSince) == 0 || convSince[0] != 0 || len(chanAfter) == 0 || chanAfter[0] != 0 {
		t.Errorf("full 应从 0 开始: user=%v conv=%v chan=%v", userSince, convSince, chanAfter)
	}
}

func mustMarshalText(t *testing.T, s string) []byte {
	t.Helper()
	b, err := proto.Marshal(&messagev1.TextContent{Text: s})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func TestRunnerHandleEventDedupeGapAndAutoRead(t *testing.T) {
	var mu sync.Mutex
	var readReqs []*messagev1.MarkReadReq
	var syncRequests int
	gw := startMainGateway(t, mainGWConfig{
		authResp: &framev1.AuthResp{Uid: "alice", HeartbeatSec: 30},
		handle: func(ws *websocket.Conn, f *framev1.Frame) bool {
			switch framev1.Cmd(f.Cmd) {
			case framev1.Cmd_CMD_MARK_READ:
				var req messagev1.MarkReadReq
				_ = proto.Unmarshal(f.Body, &req)
				mu.Lock()
				readReqs = append(readReqs, &req)
				mu.Unlock()
				replyMain(ws, f, 0, "", &messagev1.MarkReadResp{Cid: req.GetCid(), ReadSeq: req.GetSeq()})
				return true
			case framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS:
				var req syncv1.SyncChannelEventsReq
				_ = proto.Unmarshal(f.Body, &req)
				mu.Lock()
				syncRequests++
				mu.Unlock()
				// 补齐 seq=1,2,3。
				var evs []*eventv1.Event
				for seq := req.GetAfterSeq() + 1; seq <= 3; seq++ {
					evs = append(evs, &eventv1.Event{
						Type: eventv1.EventType_EVENT_MESSAGE_NEW, Cid: req.GetCid(), ChannelSeq: seq,
						Payload: &eventv1.Event_MessageNew{MessageNew: &messagev1.Message{
							Cid: req.GetCid(), Seq: seq, SenderUid: "bob",
							Type: messagev1.MsgType_MSG_TEXT, Content: mustMarshalText(t, "hi"),
						}},
					})
				}
				replyMain(ws, f, 0, "", &syncv1.SyncChannelEventsResp{
					Events: evs, MaxSeq: 3, HasMore: false, StartSeq: 1, Truncated: req.GetAfterSeq() == 0 && false,
				})
				return true
			}
			return false
		},
	}, nil)
	st, _ := state.Load("")
	st.ApplyConversation(&channelv1.Conversation{Cid: "s:alice:bob", StartSeq: 1})
	var outBuf bytes.Buffer
	out := newPrinter(&outBuf, false)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	c, err := client.Dial(ctx, client.Config{
		URL: gw.wsURL, Token: "tok", DeviceID: "d1",
		RequestTimeout: time.Second, DialTimeout: time.Second,
		Logger: newLogger(false, io.Discard),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	r := &runner{c: c, st: st, out: out, log: newLogger(false, io.Discard), selfUID: "alice"}

	ev := func(seq uint64) *eventv1.Event {
		return &eventv1.Event{
			Type: eventv1.EventType_EVENT_MESSAGE_NEW, Cid: "s:alice:bob", ChannelSeq: seq,
			Payload: &eventv1.Event_MessageNew{MessageNew: &messagev1.Message{
				Cid: "s:alice:bob", Seq: seq, SenderUid: "bob",
				Type: messagev1.MsgType_MSG_TEXT, Content: mustMarshalText(t, "x"),
			}},
		}
	}
	// 正常事件：打印、更新状态、自动已读。
	if err := r.handleEvent(ctx, ev(1), "s:alice:bob", true); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	reads := len(readReqs)
	mu.Unlock()
	if reads != 1 || readReqs[0].GetSeq() != 1 {
		t.Fatalf("自动已读 = %v", readReqs)
	}
	if conv, _ := st.Conversation("s:alice:bob"); conv.SyncedSeq != 1 || conv.LastMsgSeq != 1 || conv.ReadSeq != 1 {
		t.Errorf("状态 = %+v", conv)
	}
	// 重复事件：不打印、不重复已读。
	beforeLen := outBuf.Len()
	if err := r.handleEvent(ctx, ev(1), "s:alice:bob", true); err != nil {
		t.Fatal(err)
	}
	if outBuf.Len() != beforeLen {
		t.Error("重复事件不应输出")
	}
	mu.Lock()
	if len(readReqs) != 1 {
		t.Errorf("重复事件不应再次 MARK_READ: %d", len(readReqs))
	}
	mu.Unlock()

	// 空洞事件 seq=3：触发 SYNC_CHANNEL_EVENTS 补齐 1..3，按顺序输出且不重复。
	if err := r.handleEvent(ctx, ev(3), "s:alice:bob", false); err != nil {
		t.Fatal(err)
	}
	mu.Lock()
	syncs := syncRequests
	mu.Unlock()
	if syncs != 1 {
		t.Errorf("空洞补齐请求数 = %d, want 1", syncs)
	}
	if conv, _ := st.Conversation("s:alice:bob"); conv.SyncedSeq != 3 {
		t.Errorf("补齐后 synced = %d", conv.SyncedSeq)
	}
	if n := strings.Count(outBuf.String(), "message.new"); n != 3 {
		t.Errorf("message.new 输出次数 = %d, want 3（1 + 补齐 2,3）: %s", n, outBuf.String())
	}

	// 用户事件：正常应用、重复去重、空洞触发同步（服务端未实现 300 时返回空响应也不阻塞）。
	uev := &eventv1.Event{
		Type: eventv1.EventType_EVENT_CONVERSATION_SETTINGS, Cid: "s:alice:bob", UserSeq: 1,
		Payload: &eventv1.Event_ConversationSettings{ConversationSettings: &eventv1.ConversationSettings{
			Cid: "s:alice:bob", Pinned: true, Muted: true,
		}},
	}
	if err := r.handleEvent(ctx, uev, "", false); err != nil {
		t.Fatal(err)
	}
	if st.UserSeqValue() != 1 {
		t.Errorf("UserSeq = %d", st.UserSeqValue())
	}
	if conv, _ := st.Conversation("s:alice:bob"); !conv.Pinned || !conv.Muted {
		t.Errorf("settings 未应用: %+v", conv)
	}
	before := outBuf.Len()
	if err := r.handleEvent(ctx, uev, "", false); err != nil {
		t.Fatal(err)
	}
	if outBuf.Len() != before {
		t.Error("重复用户事件不应输出")
	}
	// 空洞用户事件：触发 syncUser（默认网关回复空 resp，不报错）。
	uevGap := &eventv1.Event{
		Type: eventv1.EventType_EVENT_CONVERSATION_READ, Cid: "s:alice:bob", UserSeq: 5,
		Payload: &eventv1.Event_ConversationRead{ConversationRead: &eventv1.ConversationRead{
			Cid: "s:alice:bob", ReadSeq: 3, ReadMsgIndex: 1,
		}},
	}
	if err := r.handleEvent(ctx, uevGap, "", false); err != nil {
		t.Fatal(err)
	}
	if st.UserSeqValue() != 5 {
		t.Errorf("用户事件空洞后 UserSeq = %d", st.UserSeqValue())
	}

	// 瞬时事件（peer.read）只输出不推进游标。
	before = outBuf.Len()
	transient := &eventv1.Event{
		Type: eventv1.EventType_EVENT_PEER_READ, Cid: "s:alice:bob",
		Payload: &eventv1.Event_PeerRead{PeerRead: &eventv1.PeerRead{Cid: "s:alice:bob", Uid: "bob", ReadSeq: 4}},
	}
	if err := r.handleEvent(ctx, transient, "", false); err != nil {
		t.Fatal(err)
	}
	if outBuf.Len() == before || !strings.Contains(outBuf.String(), "peer.read") {
		t.Error("瞬时事件应被打印")
	}
	if err := r.handleEvent(ctx, nil, "", false); err != nil {
		t.Fatal(err)
	}
}

func TestCLIChatInteractive(t *testing.T) {
	var mu sync.Mutex
	var sent []string
	gw := startMainGateway(t, mainGWConfig{
		handle: func(ws *websocket.Conn, f *framev1.Frame) bool {
			if framev1.Cmd(f.Cmd) == framev1.Cmd_CMD_SEND_MSG {
				var req messagev1.SendMsgReq
				_ = proto.Unmarshal(f.Body, &req)
				var tc messagev1.TextContent
				_ = proto.Unmarshal(req.GetContent(), &tc)
				mu.Lock()
				sent = append(sent, tc.GetText())
				mu.Unlock()
				replyMain(ws, f, 0, "", &messagev1.SendMsgResp{Cid: req.GetCid(), Seq: uint64(len(sent)), MsgId: 1, ClientMsgId: req.GetClientMsgId()})
				return true
			}
			return false
		},
	}, nil)
	var out, errBuf bytes.Buffer
	err := run([]string{"--url", gw.wsURL, "--token", "tok", "--device-id", "d1",
		"chat", "--cid", "s:alice:bob", "--no-sync"},
		strings.NewReader("hello\n\nworld\n"), &out, &errBuf)
	if err != nil {
		t.Fatalf("chat: %v (stderr=%s)", err, errBuf.String())
	}
	mu.Lock()
	got := append([]string(nil), sent...)
	mu.Unlock()
	if len(got) != 2 || got[0] != "hello" || got[1] != "world" {
		t.Errorf("chat 发送 = %v", got)
	}
	if !strings.Contains(out.String(), "ACK cid=s:alice:bob seq=1") || !strings.Contains(out.String(), "seq=2") {
		t.Errorf("chat 输出 = %s", out.String())
	}
}

func TestPrinterVariants(t *testing.T) {
	types := []eventv1.EventType{
		eventv1.EventType_EVENT_MESSAGE_NEW, eventv1.EventType_EVENT_MESSAGE_EDITED,
		eventv1.EventType_EVENT_MESSAGE_RECALLED, eventv1.EventType_EVENT_MESSAGE_DELETED,
		eventv1.EventType_EVENT_CHANNEL_CREATED, eventv1.EventType_EVENT_CHANNEL_UPDATED,
		eventv1.EventType_EVENT_CHANNEL_OWNER_TRANSFERRED, eventv1.EventType_EVENT_CHANNEL_DISMISSED,
		eventv1.EventType_EVENT_MEMBER_ADDED, eventv1.EventType_EVENT_MEMBER_REMOVED,
		eventv1.EventType_EVENT_MEMBER_UPDATED, eventv1.EventType_EVENT_CONVERSATION_READ,
		eventv1.EventType_EVENT_CONVERSATION_SETTINGS, eventv1.EventType_EVENT_CONVERSATION_CLEARED,
		eventv1.EventType_EVENT_CONVERSATION_LEFT, eventv1.EventType_EVENT_MESSAGE_HIDDEN,
		eventv1.EventType_EVENT_USER_PROFILE_UPDATED, eventv1.EventType_EVENT_PEER_READ,
		eventv1.EventType_EVENT_CHANNEL_NOTIFY, eventv1.EventType_EVENT_CUSTOM_SIGNAL,
	}
	for _, et := range types {
		if name := eventName(et); name == "" || strings.HasPrefix(name, "EVENT_") {
			t.Errorf("eventName(%v) = %q", et, name)
		}
	}
	if got := eventName(eventv1.EventType(9999)); got == "" {
		t.Error("未知事件名不应为空")
	}

	var buf bytes.Buffer
	p := newPrinter(&buf, false)
	p.Event(&eventv1.Event{
		Type: eventv1.EventType_EVENT_CONVERSATION_READ, UserSeq: 1,
		Payload: &eventv1.Event_ConversationRead{ConversationRead: &eventv1.ConversationRead{
			Cid: "s:a:b", ReadSeq: 2, ReadMsgIndex: 1,
		}},
	})
	p.Event(&eventv1.Event{
		Type: eventv1.EventType_EVENT_CONVERSATION_SETTINGS, UserSeq: 2,
		Payload: &eventv1.Event_ConversationSettings{ConversationSettings: &eventv1.ConversationSettings{
			Cid: "s:a:b", Pinned: true, PinnedAt: 10, Muted: true,
		}},
	})
	p.Event(&eventv1.Event{
		Type:    eventv1.EventType_EVENT_PEER_READ,
		Payload: &eventv1.Event_PeerRead{PeerRead: &eventv1.PeerRead{Cid: "s:a:b", Uid: "bob", ReadSeq: 3}},
	})
	p.Event(&eventv1.Event{
		Type: eventv1.EventType_EVENT_MESSAGE_NEW, Cid: "s:a:b", ChannelSeq: 4,
		Payload: &eventv1.Event_MessageNew{MessageNew: &messagev1.Message{
			Cid: "s:a:b", Seq: 4, SenderUid: "bob", Type: messagev1.MsgType_MSG_TEXT,
			Content: mustMarshalText(t, "hi"), Status: messagev1.MsgStatus_MSG_STATUS_NORMAL,
		}},
	})
	p.Event(&eventv1.Event{Type: eventv1.EventType_EVENT_CHANNEL_UPDATED, Cid: "g:1", ChannelSeq: 5})
	p.Event(nil)
	p.Auth(&framev1.AuthResp{Uid: "u", UserSeq: 2, HeartbeatSec: 3})
	p.Kick(&framev1.KickNotify{Reason: 4002, ByDeviceName: "phone"})
	p.SendAck(&messagev1.SendMsgResp{Cid: "c", Seq: 1})
	p.MarkReadAck(&messagev1.MarkReadResp{Cid: "c", ReadSeq: 1})
	p.Conversation(&channelv1.Conversation{Cid: "c", Type: channelv1.ConvType_CONV_TYPE_SINGLE, UnreadCount: 1})
	p.Info("hello", "k", "v")
	p.SendAck(nil)
	p.MarkReadAck(nil)
	p.Conversation(nil)
	p.Auth(nil)
	p.Kick(nil)
	var nilP *printer
	nilP.Event(&eventv1.Event{})
	nilP.protoLine(nil, func() string { return "" })
	text := buf.String()
	for _, want := range []string{
		"conversation.read", "conversation.settings", "peer.read", "message.new",
		"channel.updated", "AUTH_OK", "KICK", "ACK cid=c", "MARK_READ cid=c", "CONV cid=c", "hello k=v",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("输出缺少 %q: %s", want, text)
		}
	}

	// JSON 模式：事件 protojson 行 + Info jsonLine。
	var jbuf bytes.Buffer
	jp := newPrinter(&jbuf, true)
	jp.Event(&eventv1.Event{
		Type:    eventv1.EventType_EVENT_PEER_READ,
		Payload: &eventv1.Event_PeerRead{PeerRead: &eventv1.PeerRead{Cid: "c", Uid: "u", ReadSeq: 2}},
	})
	jp.Info("done", "a", 1, "b", "x", 123)
	jp.protoLine(&messagev1.SendMsgResp{Cid: "c", Seq: 1}, func() string { return "" })
	lines := strings.Split(strings.TrimSpace(jbuf.String()), "\n")
	if len(lines) != 3 {
		t.Fatalf("json 行数 = %d: %q", len(lines), jbuf.String())
	}
	if !strings.HasPrefix(lines[0], "{") || !strings.Contains(lines[0], `"EVENT_PEER_READ"`) {
		t.Errorf("json 事件行 = %q", lines[0])
	}
	if !strings.Contains(lines[1], `"info":"done"`) || !strings.Contains(lines[1], `"a":1`) {
		t.Errorf("json Info 行 = %q", lines[1])
	}
}

func TestCLIListenAutoReadAndJSON(t *testing.T) {
	var mu sync.Mutex
	var readReqs []*messagev1.MarkReadReq
	gw := startMainGateway(t, mainGWConfig{
		authResp: &framev1.AuthResp{Uid: "alice", HeartbeatSec: 30},
		handle: func(ws *websocket.Conn, f *framev1.Frame) bool {
			if framev1.Cmd(f.Cmd) == framev1.Cmd_CMD_MARK_READ {
				var req messagev1.MarkReadReq
				_ = proto.Unmarshal(f.Body, &req)
				mu.Lock()
				readReqs = append(readReqs, &req)
				mu.Unlock()
				replyMain(ws, f, 0, "", &messagev1.MarkReadResp{Cid: req.GetCid(), ReadSeq: req.GetSeq()})
				go func() {
					time.Sleep(40 * time.Millisecond)
					_ = ws.Close(websocket.StatusNormalClosure, "done")
				}()
				return true
			}
			return false
		},
	}, func(ws *websocket.Conn) {
		ev := &eventv1.Event{
			Type: eventv1.EventType_EVENT_MESSAGE_NEW, Cid: "s:alice:bob", ChannelSeq: 1,
			Payload: &eventv1.Event_MessageNew{MessageNew: &messagev1.Message{
				Cid: "s:alice:bob", Seq: 1, SenderUid: "bob",
				Type: messagev1.MsgType_MSG_TEXT, Content: mustMarshalText(t, "ping"),
			}},
		}
		push, _ := proto.Marshal(&eventv1.EventPush{Events: []*eventv1.Event{ev}})
		writeMainFrame(ws, &framev1.Frame{Cmd: uint32(framev1.Cmd_CMD_EVENT_PUSH), Body: push})
	})
	out, _, err := runCLI(t, "--url", gw.wsURL, "--token", "tok", "--device-id", "d1",
		"listen", "--cid", "s:alice:bob", "--no-sync", "--auto-read")
	// 服务端主动关闭，listen 以关闭错误返回；输出中应有事件与自动已读。
	if err == nil {
		t.Log("listen 正常退出（连接被服务端关闭）")
	}
	if !strings.Contains(out, "message.new") || !strings.Contains(out, "MARK_READ cid=s:alice:bob read_seq=1") {
		t.Errorf("listen 输出 = %q (err=%v)", out, err)
	}
	mu.Lock()
	got := append([]*messagev1.MarkReadReq(nil), readReqs...)
	mu.Unlock()
	if len(got) != 1 || got[0].GetSeq() != 1 {
		t.Errorf("自动已读请求 = %v", got)
	}

	// --json 模式至少输出一行包含 EVENT_MESSAGE_NEW 的 JSON。
	out, _, _ = runCLI(t, "--json", "--url", gw.wsURL, "--token", "tok", "--device-id", "d1",
		"listen", "--cid", "s:alice:bob", "--no-sync")
	if !strings.Contains(out, `"EVENT_MESSAGE_NEW"`) {
		t.Errorf("listen json 输出 = %q", out)
	}
}

func TestRunnerSyncPaginationTruncatedAndErrors(t *testing.T) {
	var mu sync.Mutex
	var chanAfter []uint64
	var markReads []uint64
	var userCalls int
	gw := startMainGateway(t, mainGWConfig{
		authResp: &framev1.AuthResp{Uid: "alice", HeartbeatSec: 30},
		handle: func(ws *websocket.Conn, f *framev1.Frame) bool {
			switch framev1.Cmd(f.Cmd) {
			case framev1.Cmd_CMD_SYNC_USER_EVENTS:
				var req syncv1.SyncUserEventsReq
				_ = proto.Unmarshal(f.Body, &req)
				mu.Lock()
				userCalls++
				call := userCalls
				mu.Unlock()
				switch {
				case call == 1:
					// 第一页 has_more=true，有一个用户事件；同时标记 truncated。
					ev := &eventv1.Event{
						Type: eventv1.EventType_EVENT_CONVERSATION_READ, Cid: "s:alice:bob", UserSeq: 1,
						Payload: &eventv1.Event_ConversationRead{ConversationRead: &eventv1.ConversationRead{
							Cid: "s:alice:bob", ReadSeq: 1, ReadMsgIndex: 1,
						}},
					}
					replyMain(ws, f, 0, "", &syncv1.SyncUserEventsResp{
						Events: []*eventv1.Event{ev}, MaxSeq: 1, HasMore: true, Truncated: true, MinSeq: 1,
					})
				default:
					ev := &eventv1.Event{
						Type: eventv1.EventType_EVENT_CONVERSATION_SETTINGS, Cid: "s:alice:bob", UserSeq: 2,
						Payload: &eventv1.Event_ConversationSettings{ConversationSettings: &eventv1.ConversationSettings{
							Cid: "s:alice:bob", Pinned: true,
						}},
					}
					replyMain(ws, f, 0, "", &syncv1.SyncUserEventsResp{
						Events: []*eventv1.Event{ev}, MaxSeq: 2, HasMore: false, MinSeq: 1,
					})
				}
				return true
			case framev1.Cmd_CMD_SYNC_CONVERSATIONS:
				var req syncv1.SyncConversationsReq
				_ = proto.Unmarshal(f.Body, &req)
				if req.GetCursor() == "" {
					replyMain(ws, f, 0, "", &syncv1.SyncConversationsResp{
						Conversations: []*channelv1.Conversation{{Cid: "s:alice:bob", StartSeq: 1, UnreadCount: 0}},
						NextCursor:    "next-cursor",
						SyncTs:        888,
					})
				} else {
					if req.GetCursor() != "next-cursor" || req.GetSinceTs() != 0 {
						replyMain(ws, f, commonv1.Code_CODE_INVALID_PARAM, "cursor/since mismatch", nil)
						return true
					}
					replyMain(ws, f, 0, "", &syncv1.SyncConversationsResp{
						Conversations: []*channelv1.Conversation{{Cid: "s:alice:carol", StartSeq: 1}},
						SyncTs:        888,
					})
				}
				return true
			case framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS:
				var req syncv1.SyncChannelEventsReq
				_ = proto.Unmarshal(f.Body, &req)
				mu.Lock()
				chanAfter = append(chanAfter, req.GetAfterSeq())
				mu.Unlock()
				mkEv := func(seq uint64) *eventv1.Event {
					return &eventv1.Event{
						Type: eventv1.EventType_EVENT_MESSAGE_NEW, Cid: req.GetCid(), ChannelSeq: seq,
						Payload: &eventv1.Event_MessageNew{MessageNew: &messagev1.Message{
							Cid: req.GetCid(), Seq: seq, SenderUid: "bob",
							Type: messagev1.MsgType_MSG_TEXT, Content: mustMarshalText(t, "m"),
						}},
					}
				}
				if req.GetAfterSeq() == 0 {
					// 截断：从 start_seq=5 开始，第一页 has_more。
					replyMain(ws, f, 0, "", &syncv1.SyncChannelEventsResp{
						Events: []*eventv1.Event{mkEv(5)}, MaxSeq: 5, HasMore: true,
						Truncated: true, StartSeq: 5,
					})
				} else {
					replyMain(ws, f, 0, "", &syncv1.SyncChannelEventsResp{
						Events: []*eventv1.Event{mkEv(6)}, MaxSeq: 6, HasMore: false, StartSeq: 5,
					})
				}
				return true
			case framev1.Cmd_CMD_MARK_READ:
				var req messagev1.MarkReadReq
				_ = proto.Unmarshal(f.Body, &req)
				mu.Lock()
				markReads = append(markReads, req.GetSeq())
				mu.Unlock()
				replyMain(ws, f, 0, "", &messagev1.MarkReadResp{Cid: req.GetCid(), ReadSeq: req.GetSeq()})
				return true
			}
			return false
		},
	}, nil)
	st, _ := state.Load("")
	st.SetConvSyncTs(777) // 截断后应改为全量 since_ts=0
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var outBuf bytes.Buffer
	out := newPrinter(&outBuf, false)
	c, err := client.Dial(ctx, client.Config{
		URL: gw.wsURL, Token: "tok", DeviceID: "d1",
		RequestTimeout: time.Second, DialTimeout: time.Second,
		Logger: newLogger(false, io.Discard),
	})
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = c.Close() }()
	r := &runner{c: c, st: st, out: out, log: newLogger(false, io.Discard), selfUID: "alice", limit: 10}
	if err := r.syncAll(ctx, "s:alice:bob", false, true); err != nil {
		t.Fatalf("syncAll: %v", err)
	}
	if st.UserSeqValue() != 2 || st.ConvSyncTsValue() != 888 {
		t.Errorf("游标 = %d/%d", st.UserSeqValue(), st.ConvSyncTsValue())
	}
	if _, ok := st.Conversation("s:alice:carol"); !ok {
		t.Error("第二页会话未应用")
	}
	conv, _ := st.Conversation("s:alice:bob")
	if conv.SyncedSeq != 6 || conv.LastMsgSeq != 6 || conv.ReadSeq != 6 {
		t.Errorf("会话状态 = %+v", conv)
	}
	if strings.Count(outBuf.String(), "message.new") != 2 {
		t.Errorf("应输出两页共 2 条 message.new: %s", outBuf.String())
	}
	if !strings.Contains(outBuf.String(), "CONV cid=s:alice:carol") {
		t.Error("缺少第二页会话输出")
	}
	mu.Lock()
	if len(chanAfter) != 2 || chanAfter[0] != 0 || chanAfter[1] != 5 {
		t.Errorf("channel after = %v", chanAfter)
	}
	if len(markReads) != 1 || markReads[0] != 6 {
		t.Errorf("autoRead 应只上报最新 seq=6: %v", markReads)
	}
	mu.Unlock()

	// 错误路径：服务端返回业务错误时 sync 应失败。
	gwErr := startMainGateway(t, mainGWConfig{
		handle: func(ws *websocket.Conn, f *framev1.Frame) bool {
			if framev1.Cmd(f.Cmd) == framev1.Cmd_CMD_SYNC_USER_EVENTS {
				replyMain(ws, f, commonv1.Code_CODE_INTERNAL_ERROR, "boom", nil)
				return true
			}
			return false
		},
	}, nil)
	_, _, err = runCLI(t, "--url", gwErr.wsURL, "--token", "tok", "--device-id", "d1", "sync")
	if err == nil {
		t.Error("sync 服务端错误应返回错误")
	}
	// consumeEvents：ctx 已取消时直接返回 nil。
	cErr, err := client.Dial(context.Background(), client.Config{
		URL: gwErr.wsURL, Token: "tok", DeviceID: "d1",
		RequestTimeout: time.Second, DialTimeout: time.Second,
		Logger: newLogger(false, io.Discard),
	})
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer func() { _ = cErr.Close() }()
	cctx, ccancel := context.WithCancel(context.Background())
	ccancel()
	rErr := &runner{c: cErr, st: st, out: out, log: newLogger(false, io.Discard), selfUID: "alice"}
	if err := rErr.consumeEvents(cctx, "", false, nil); err != nil {
		t.Errorf("取消 ctx 的 consumeEvents = %v", err)
	}
	// 同步失败：syncAll 返回错误。
	if err := rErr.syncAll(ctx, "s:alice:bob", true, false); err == nil {
		t.Error("syncAll 服务端错误应返回错误")
	}
}
