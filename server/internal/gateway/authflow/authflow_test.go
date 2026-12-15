package authflow_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/gateway/authflow"
	"github.com/xiaofeng/im/server/internal/gateway/conn"
	"github.com/xiaofeng/im/server/pkg/errs"
)

// stubConn 记录 Send 的帧和 Close 的码。
type stubConn struct {
	mu          sync.Mutex
	meta        conn.Meta
	sent        []*framev1.Frame
	closeCode   int
	closeReason string
	closed      bool
	sendErr     error
}

func (s *stubConn) Send(_ context.Context, f *framev1.Frame) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.sendErr != nil {
		return s.sendErr
	}
	s.sent = append(s.sent, f)
	return nil
}

func (s *stubConn) Close(code int, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	s.closeCode = code
	s.closeReason = reason
}

func (s *stubConn) Closed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}
func (s *stubConn) ID() int64             { return 1 }
func (s *stubConn) RemoteAddr() string    { return "stub" }
func (s *stubConn) SetMeta(m conn.Meta)   { s.meta = m }
func (s *stubConn) Meta() conn.Meta       { return s.meta }
func (s *stubConn) LastActive() time.Time { return time.Now() }

func (s *stubConn) lastSent() *framev1.Frame {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.sent) == 0 {
		return nil
	}
	return s.sent[len(s.sent)-1]
}

// testEnv 准备真实的 auth.Keys 和 Flow。
type testEnv struct {
	keys *auth.Keys
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	priv, pub, err := auth.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	privPath := filepath.Join(dir, "priv.pem")
	pubPath := filepath.Join(dir, "pub.pem")
	if err := os.WriteFile(privPath, priv, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(pubPath, pub, 0o644); err != nil {
		t.Fatal(err)
	}
	keys, err := auth.New(auth.Options{
		Issuer:     "im",
		PrivateKey: privPath,
		PublicKey:  pubPath,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &testEnv{keys: keys}
}

func (e *testEnv) token(t *testing.T, uid string) string {
	t.Helper()
	tok, _, err := e.keys.Issue(uid, auth.IssueOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func testConfig() authflow.Config {
	return authflow.Config{
		Timeout:      time.Second,
		ProtoVersion: 1,
		HeartbeatSec: 30,
		Client: &framev1.ClientConfig{
			RecallWindowSec: 120, EditWindowSec: 900,
			TextMaxLen: 5000, GroupFullPushThreshold: 1000,
		},
	}
}

func authFrame(t *testing.T, tok string, protoVer uint32) *framev1.Frame {
	t.Helper()
	body, err := proto.Marshal(&framev1.AuthReq{
		Token:        tok,
		DeviceId:     "dev-1",
		Platform:     commonv1.Platform_PLATFORM_IOS,
		DeviceName:   "iPhone 15",
		AppVersion:   "1.0.0",
		SdkVersion:   "1.0.0",
		ProtoVersion: protoVer,
	})
	if err != nil {
		t.Fatal(err)
	}
	return &framev1.Frame{Cmd: uint32(framev1.Cmd_CMD_AUTH), ReqId: 9, Body: body}
}

func TestSuccess(t *testing.T) {
	env := newTestEnv(t)
	f, err := authflow.New(env.keys, nil, testConfig(), nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &stubConn{}
	var innerCalls atomicInt
	h := f.Handler(c, func(_ context.Context, _ conn.Conn, f *framev1.Frame) error {
		innerCalls.Add(1)
		return nil
	})

	if err := h(context.Background(), c, authFrame(t, env.token(t, "u1"), 1)); err != nil {
		t.Fatal(err)
	}

	// Meta 已写入。
	m := c.Meta()
	if m.UID != "u1" || m.DeviceID != "dev-1" || m.ProtoVer != 1 {
		t.Errorf("Meta = %+v", m)
	}
	if m.Extra["role"] != "user" || m.Extra["tv"] != "1" {
		t.Errorf("Meta.Extra = %v", m.Extra)
	}
	if m.AuthedAt.IsZero() {
		t.Error("AuthedAt 未设置")
	}

	// 回了 AuthResp。
	resp := c.lastSent()
	if resp == nil {
		t.Fatal("没有收到响应帧")
	}
	if resp.Cmd != uint32(framev1.Cmd_CMD_AUTH) || resp.ReqId != 9 {
		t.Errorf("响应头 %+v", resp)
	}
	if resp.Flags&uint32(framev1.FrameFlag_FLAG_RESPONSE) == 0 {
		t.Error("响应应置 FLAG_RESPONSE")
	}
	if resp.Code != 0 {
		t.Errorf("code = %d, want 0", resp.Code)
	}
	var ar framev1.AuthResp
	if err := proto.Unmarshal(resp.Body, &ar); err != nil {
		t.Fatal(err)
	}
	if ar.Uid != "u1" || ar.HeartbeatSec != 30 {
		t.Errorf("AuthResp = %+v", &ar)
	}
	if ar.Config == nil || ar.Config.TextMaxLen != 5000 {
		t.Errorf("AuthResp.Config = %+v", &ar.Config)
	}
	if ar.ServerTime == 0 {
		t.Error("server_time 未设置")
	}

	// 鉴权后的帧转交 inner。
	if err := h(context.Background(), c, &framev1.Frame{Cmd: 101}); err != nil {
		t.Fatal(err)
	}
	if innerCalls.Load() != 1 {
		t.Errorf("inner 收到 %d 帧, want 1", innerCalls.Load())
	}
}

func TestTimeout(t *testing.T) {
	env := newTestEnv(t)
	cfg := testConfig()
	cfg.Timeout = 60 * time.Millisecond
	f, err := authflow.New(env.keys, nil, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &stubConn{}
	h := f.Handler(c, func(context.Context, conn.Conn, *framev1.Frame) error { return nil })
	_ = h // 一条帧都不发

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) && !c.Closed() {
		time.Sleep(5 * time.Millisecond)
	}
	if !c.Closed() {
		t.Fatal("鉴权超时后连接应被关闭")
	}
	if c.closeCode != 4006 {
		t.Errorf("closeCode = %d, want 4006", c.closeCode)
	}
}

func TestFirstFrameNotAuth(t *testing.T) {
	env := newTestEnv(t)
	f, _ := authflow.New(env.keys, nil, testConfig(), nil)
	c := &stubConn{}
	h := f.Handler(c, func(context.Context, conn.Conn, *framev1.Frame) error { return nil })

	err := h(context.Background(), c, &framev1.Frame{Cmd: uint32(framev1.Cmd_CMD_PING), ReqId: 1})
	if err != nil {
		t.Fatal(err)
	}
	resp := c.lastSent()
	if resp == nil || resp.Code != int32(commonv1.Code_CODE_UNAUTHENTICATED) {
		t.Fatalf("响应 = %+v, want 11005", resp)
	}
	if c.closeCode != 4001 {
		t.Errorf("closeCode = %d, want 4001", c.closeCode)
	}
}

func TestBadToken(t *testing.T) {
	env := newTestEnv(t)
	f, _ := authflow.New(env.keys, nil, testConfig(), nil)
	c := &stubConn{}
	h := f.Handler(c, func(context.Context, conn.Conn, *framev1.Frame) error { return nil })

	h(context.Background(), c, authFrame(t, "garbage-token", 1))
	resp := c.lastSent()
	if resp == nil || resp.Code != int32(commonv1.Code_CODE_TOKEN_INVALID) {
		t.Fatalf("响应 = %+v, want 11001", resp)
	}
	if c.closeCode != 4001 {
		t.Errorf("closeCode = %d, want 4001", c.closeCode)
	}
}

func TestExpiredToken(t *testing.T) {
	// 时钟注入：签发时「现在」是 future，校验时「现在」是 future+2h，
	// 于是 exp（future+1min）必然过期。
	priv, pub, err := auth.GenerateKey()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	privPath := filepath.Join(dir, "p.pem")
	pubPath := filepath.Join(dir, "u.pem")
	os.WriteFile(privPath, priv, 0o600)
	os.WriteFile(pubPath, pub, 0o644)

	future := time.Now().Add(2 * time.Hour)
	keys, err := auth.New(auth.Options{
		Issuer: "im", PrivateKey: privPath, PublicKey: pubPath,
		Now: func() time.Time { return future },
	})
	if err != nil {
		t.Fatal(err)
	}
	tok, _, err := keys.Issue("u1", auth.IssueOptions{TTL: time.Minute})
	if err != nil {
		t.Fatal(err)
	}

	expired, err := auth.New(auth.Options{
		Issuer: "im", PrivateKey: privPath, PublicKey: pubPath,
		Now: func() time.Time { return future.Add(2 * time.Hour) },
	})
	if err != nil {
		t.Fatal(err)
	}

	f, _ := authflow.New(expired, nil, testConfig(), nil)
	c := &stubConn{}
	h := f.Handler(c, func(context.Context, conn.Conn, *framev1.Frame) error { return nil })
	h(context.Background(), c, authFrame(t, tok, 1))
	resp := c.lastSent()
	if resp == nil || resp.Code != int32(commonv1.Code_CODE_TOKEN_EXPIRED) {
		t.Fatalf("响应 = %+v, want 11002", resp)
	}
	if c.closeCode != 4001 {
		t.Errorf("closeCode = %d, want 4001", c.closeCode)
	}
}

func TestProtoVersionMismatch(t *testing.T) {
	env := newTestEnv(t)
	f, _ := authflow.New(env.keys, nil, testConfig(), nil)
	c := &stubConn{}
	h := f.Handler(c, func(context.Context, conn.Conn, *framev1.Frame) error { return nil })

	h(context.Background(), c, authFrame(t, env.token(t, "u1"), 99))
	resp := c.lastSent()
	if resp == nil || resp.Code != int32(commonv1.Code_CODE_SDK_TOO_OLD) {
		t.Fatalf("响应 = %+v, want 11004", resp)
	}
	if c.closeCode != 4004 {
		t.Errorf("closeCode = %d, want 4004", c.closeCode)
	}
}

func TestMissingDeviceID(t *testing.T) {
	env := newTestEnv(t)
	f, _ := authflow.New(env.keys, nil, testConfig(), nil)
	c := &stubConn{}
	h := f.Handler(c, func(context.Context, conn.Conn, *framev1.Frame) error { return nil })

	body, _ := proto.Marshal(&framev1.AuthReq{Token: env.token(t, "u1"), ProtoVersion: 1})
	h(context.Background(), c, &framev1.Frame{Cmd: 100, Body: body})
	resp := c.lastSent()
	if resp == nil || resp.Code != int32(commonv1.Code_CODE_INVALID_PARAM) {
		t.Fatalf("响应 = %+v, want 10002", resp)
	}
	if c.closeCode != 4001 {
		t.Errorf("closeCode = %d, want 4001", c.closeCode)
	}
}

// user_seq 查询成功：值原样下发；查询失败：按 0 下发且不断开。
func TestUserSeq(t *testing.T) {
	env := newTestEnv(t)

	okSeq := &seqQuerier{seq: 42}
	f, _ := authflow.New(env.keys, okSeq, testConfig(), nil)
	c := &stubConn{}
	h := f.Handler(c, func(context.Context, conn.Conn, *framev1.Frame) error { return nil })
	h(context.Background(), c, authFrame(t, env.token(t, "u1"), 1))
	var ar framev1.AuthResp
	if resp := c.lastSent(); resp != nil {
		proto.Unmarshal(resp.Body, &ar)
	}
	if ar.UserSeq != 42 {
		t.Errorf("user_seq = %d, want 42", ar.UserSeq)
	}

	badSeq := &seqQuerier{err: errors.New("db down")}
	f2, _ := authflow.New(env.keys, badSeq, testConfig(), nil)
	c2 := &stubConn{}
	h2 := f2.Handler(c2, func(context.Context, conn.Conn, *framev1.Frame) error { return nil })
	h2(context.Background(), c2, authFrame(t, env.token(t, "u1"), 1))
	if c2.closed {
		t.Error("user_seq 查询失败不应断开连接")
	}
	var ar2 framev1.AuthResp
	if resp := c2.lastSent(); resp != nil {
		proto.Unmarshal(resp.Body, &ar2)
	}
	if ar2.UserSeq != 0 {
		t.Errorf("user_seq = %d, want 0", ar2.UserSeq)
	}
}

// 响应 Send 失败（连接已死）：应关闭连接而不是挂着。
func TestReplySendFailure(t *testing.T) {
	env := newTestEnv(t)
	f, _ := authflow.New(env.keys, nil, testConfig(), nil)
	c := &stubConn{sendErr: errors.New("queue full")}
	h := f.Handler(c, func(context.Context, conn.Conn, *framev1.Frame) error { return nil })
	h(context.Background(), c, authFrame(t, env.token(t, "u1"), 1))
	if !c.closed {
		t.Error("回包失败应关闭连接")
	}
}

type seqQuerier struct {
	seq uint64
	err error
}

func (q *seqQuerier) UserSeq(_ context.Context, _ string) (uint64, error) {
	return q.seq, q.err
}

type atomicInt struct {
	v  int
	mu sync.Mutex
}

func (a *atomicInt) Add(n int) {
	a.mu.Lock()
	a.v += n
	a.mu.Unlock()
}
func (a *atomicInt) Load() int {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.v
}

// OnAuthenticated 在 Meta 写入后、AuthResp 之前调用。
func TestOnAuthenticatedHook(t *testing.T) {
	env := newTestEnv(t)
	cfg := testConfig()
	var called atomicInt
	cfg.OnAuthenticated = func(_ context.Context, c conn.Conn) error {
		if got := c.Meta().UID; got != "u1" {
			t.Errorf("钩子里 Meta.UID = %q, want u1", got)
		}
		called.Add(1)
		return nil
	}
	f, err := authflow.New(env.keys, nil, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &stubConn{}
	h := f.Handler(c, func(context.Context, conn.Conn, *framev1.Frame) error { return nil })

	if err := h(context.Background(), c, authFrame(t, env.token(t, "u1"), 1)); err != nil {
		t.Fatal(err)
	}
	if called.Load() != 1 {
		t.Fatalf("钩子调用 %d 次, want 1", called.Load())
	}
	if resp := c.lastSent(); resp == nil || resp.Code != 0 {
		t.Fatalf("鉴权应成功, resp=%+v", resp)
	}
}

// 钩子拒绝登录（例如同类端超限）：回 11006，关闭 4002，不发 AuthResp。
func TestOnAuthenticatedHookReject(t *testing.T) {
	env := newTestEnv(t)
	cfg := testConfig()
	cfg.OnAuthenticated = func(context.Context, conn.Conn) error {
		return errs.New(commonv1.Code_CODE_DEVICE_LIMIT, "同类端在线设备数已达上限（mobile）")
	}
	f, _ := authflow.New(env.keys, nil, cfg, nil)
	c := &stubConn{}
	h := f.Handler(c, func(context.Context, conn.Conn, *framev1.Frame) error { return nil })

	if err := h(context.Background(), c, authFrame(t, env.token(t, "u1"), 1)); err != nil {
		t.Fatal(err)
	}
	resp := c.lastSent()
	if resp == nil || resp.Code != int32(commonv1.Code_CODE_DEVICE_LIMIT) {
		t.Fatalf("响应 = %+v, want 11006", resp)
	}
	if len(resp.Body) != 0 {
		t.Error("拒绝登录不应回 AuthResp")
	}
	if c.closeCode != 4002 {
		t.Errorf("closeCode = %d, want 4002", c.closeCode)
	}
}

// 非 *errs.Error 一律按内部错误处理，不泄漏底层信息。
func TestOnAuthenticatedHookInternalError(t *testing.T) {
	env := newTestEnv(t)
	cfg := testConfig()
	cfg.OnAuthenticated = func(context.Context, conn.Conn) error {
		return errors.New("redis exploded")
	}
	f, _ := authflow.New(env.keys, nil, cfg, nil)
	c := &stubConn{}
	h := f.Handler(c, func(context.Context, conn.Conn, *framev1.Frame) error { return nil })

	h(context.Background(), c, authFrame(t, env.token(t, "u1"), 1))
	resp := c.lastSent()
	if resp == nil || resp.Code != int32(commonv1.Code_CODE_INTERNAL_ERROR) {
		t.Fatalf("响应 = %+v, want 10001", resp)
	}
	if resp.Msg != "服务内部错误" {
		t.Errorf("msg = %q, 不应泄漏内部错误", resp.Msg)
	}
	if c.closeCode != 1001 {
		t.Errorf("closeCode = %d, want 1001", c.closeCode)
	}
}

// Bind：超时在 bind 之前触发时，bind 后补发 4006 关闭。
func TestBindTimeoutBeforeBind(t *testing.T) {
	env := newTestEnv(t)
	cfg := testConfig()
	cfg.Timeout = 30 * time.Millisecond
	f, err := authflow.New(env.keys, nil, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, bind := f.Bind(func(context.Context, conn.Conn, *framev1.Frame) error { return nil })

	time.Sleep(60 * time.Millisecond)
	c := &stubConn{}
	bind(c)
	if !c.Closed() {
		t.Fatal("超时后 bind 应关闭连接")
	}
	if c.closeCode != 4006 {
		t.Errorf("closeCode = %d, want 4006", c.closeCode)
	}
}

// Bind：bind 之前已完成鉴权，超时不再关闭连接。
func TestBindAuthBeforeBindNoTimeout(t *testing.T) {
	env := newTestEnv(t)
	cfg := testConfig()
	cfg.Timeout = 40 * time.Millisecond
	f, err := authflow.New(env.keys, nil, cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	c := &stubConn{}
	h, bind := f.Bind(func(context.Context, conn.Conn, *framev1.Frame) error { return nil })
	if err := h(context.Background(), c, authFrame(t, env.token(t, "u1"), 1)); err != nil {
		t.Fatal(err)
	}
	bind(c)
	time.Sleep(80 * time.Millisecond)
	if c.Closed() {
		t.Fatalf("鉴权成功后不应超时关闭，closeCode=%d", c.closeCode)
	}
}
