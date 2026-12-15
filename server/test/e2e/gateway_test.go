// Package e2e_test 用模拟客户端对网关做端到端集成测试（P2-13）。
//
// 测试不依赖外部服务：路由存 Redis 用 miniredis，Logic 用本地 gRPC 假服务，
// etcd 注册与发现用内存假实现，JWT 用真实 auth.Keys。覆盖：
//   - AUTH 握手、PING、上行转发与 Logic 下行响应/推送、下行 gRPC Push/Kick
//   - 准入 4010、鉴权失败关闭码、同设备替换 4005、多端策略 4002 / 11006
//   - 优雅下线：摘除先于关闭、4011 + spread、无 1006、新连接被 4011 拒绝
//   - 连接建立/断开无 goroutine 泄漏
package e2e_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/coder/websocket"
	"github.com/redis/go-redis/v9"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	internalv1 "github.com/xiaofeng/im/server/gen/proto/im/rpc/v1"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/discovery"
	gatewaypkg "github.com/xiaofeng/im/server/internal/gateway"
	"github.com/xiaofeng/im/server/internal/gateway/framecode"
	"github.com/xiaofeng/im/server/internal/gateway/route"
)

// ---------- 测试基础设施 ----------

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type staticProvider struct{ cfg *config.Config }

func (s staticProvider) Get() *config.Config { return s.cfg }

// fakeWatcher 模拟 etcd 服务发现：首次回调给出预设实例后阻塞到 ctx 取消。
type fakeWatcher struct {
	logic    []discovery.Instance
	gateways []discovery.Instance
}

func (w *fakeWatcher) Watch(ctx context.Context, service string, onChange func([]discovery.Instance)) error {
	if service == discovery.ServiceLogic {
		onChange(append([]discovery.Instance(nil), w.logic...))
	}
	<-ctx.Done()
	return nil
}

func (w *fakeWatcher) WatchInto(ctx context.Context, service string, dir *discovery.Directory) error {
	if service == discovery.ServiceGateway && len(w.gateways) > 0 {
		dir.Replace(service, w.gateways)
	}
	<-ctx.Done()
	return nil
}

// fakeRegistrar 模拟 discovery.Registry，记录注册/注销调用顺序。
type fakeRegistrar struct {
	mu              sync.Mutex
	registered      map[string]string
	deregisterCalls int
	closeCalls      int
	deregistered    chan struct{}
	onDeregister    func()
	lost            chan struct{}
}

func newFakeRegistrar() *fakeRegistrar {
	return &fakeRegistrar{
		registered:   make(map[string]string),
		deregistered: make(chan struct{}, 1),
		lost:         make(chan struct{}),
	}
}

func (r *fakeRegistrar) Register(_ context.Context, service, id, addr string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.registered[service+"/"+id] = addr
	return nil
}

func (r *fakeRegistrar) Deregister(_ context.Context) error {
	r.mu.Lock()
	r.deregisterCalls++
	cb := r.onDeregister
	r.mu.Unlock()
	select {
	case r.deregistered <- struct{}{}:
	default:
	}
	if cb != nil {
		cb()
	}
	return nil
}

func (r *fakeRegistrar) Close() error {
	r.mu.Lock()
	r.closeCalls++
	r.mu.Unlock()
	return nil
}

func (r *fakeRegistrar) Lost() <-chan struct{} { return r.lost }

func (r *fakeRegistrar) lookup(key string) (string, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	v, ok := r.registered[key]
	return v, ok
}

func (r *fakeRegistrar) counts() (deregister, close int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.deregisterCalls, r.closeCalls
}

// fakeLogic 是模拟 Logic 的 internal.Gateway gRPC 服务：回显业务请求并支持推送。
type fakeLogic struct {
	internalv1.UnimplementedGatewayServer
	addr      string
	gs        *grpc.Server
	lis       net.Listener
	connected chan struct{}
	received  chan *internalv1.UplinkFrame
	sendCh    chan *internalv1.DownlinkFrame
	stopOnce  sync.Once
}

func startFakeLogic(t *testing.T) *fakeLogic {
	t.Helper()
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	fl := &fakeLogic{
		addr:      lis.Addr().String(),
		lis:       lis,
		connected: make(chan struct{}, 16),
		received:  make(chan *internalv1.UplinkFrame, 256),
		sendCh:    make(chan *internalv1.DownlinkFrame, 32),
	}
	gs := grpc.NewServer()
	internalv1.RegisterGatewayServer(gs, fl)
	fl.gs = gs
	go func() { _ = gs.Serve(lis) }()
	return fl
}

func (f *fakeLogic) stop() {
	f.stopOnce.Do(func() {
		f.gs.Stop()
		_ = f.lis.Close()
	})
}

func (f *fakeLogic) Uplink(stream internalv1.Gateway_UplinkServer) error {
	select {
	case f.connected <- struct{}{}:
	default:
	}
	recvCh := make(chan *internalv1.UplinkFrame, 16)
	errCh := make(chan error, 1)
	go func() {
		for {
			uf, err := stream.Recv()
			if err != nil {
				errCh <- err
				return
			}
			select {
			case recvCh <- uf:
			case <-stream.Context().Done():
				return
			}
		}
	}()
	for {
		select {
		case <-stream.Context().Done():
			return nil
		case err := <-errCh:
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		case uf := <-recvCh:
			select {
			case f.received <- uf:
			default:
			}
			// 默认回显：相同 conn_id/req_id/cmd/body 回给网关。
			resp := &internalv1.DownlinkFrame{
				ConnId: uf.ConnId,
				ReqId:  uf.ReqId,
				Cmd:    uf.Cmd,
				Code:   0,
				Body:   uf.Body,
			}
			if err := stream.Send(resp); err != nil {
				return err
			}
		case d := <-f.sendCh:
			if err := stream.Send(d); err != nil {
				return err
			}
		}
	}
}

func (f *fakeLogic) waitConnected(t *testing.T, timeout time.Duration) {
	t.Helper()
	select {
	case <-f.connected:
	case <-time.After(timeout):
		t.Fatal("等待网关建立上行流超时")
	}
}

func (f *fakeLogic) push(t *testing.T, d *internalv1.DownlinkFrame) {
	t.Helper()
	select {
	case f.sendCh <- d:
	case <-time.After(2 * time.Second):
		t.Fatal("向 Logic 模拟推送超时")
	}
}

func (f *fakeLogic) nextUplink(t *testing.T, timeout time.Duration) *internalv1.UplinkFrame {
	t.Helper()
	select {
	case uf := <-f.received:
		return uf
	case <-time.After(timeout):
		t.Fatal("等待 Logic 收到上行帧超时")
		return nil
	}
}

// ---------- 测试环境 ----------

type testEnv struct {
	t           *testing.T
	cfg         *config.Config
	gw          *gatewaypkg.Gateway
	wsURL       string
	logic       *fakeLogic
	keys        *auth.Keys
	routeReg    *route.Registry
	redisClient *redis.Client
	registrar   *fakeRegistrar
	ids         atomic.Int64
	stopOnce    sync.Once
	stopErr     error
}

func newTestKeys(t *testing.T) *auth.Keys {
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
	return keys
}

func defaultTestConfig() *config.Config {
	cfg := config.Default()
	cfg.Gateway.AuthTimeout = config.Duration(time.Second)
	cfg.Gateway.RouteTTL = config.Duration(time.Minute)
	cfg.Gateway.RouteRenewInterval = config.Duration(10 * time.Second)
	cfg.Gateway.Drain = config.DrainConfig{
		BatchSize:     2,
		BatchInterval: config.Duration(5 * time.Millisecond),
		Spread:        config.Duration(60 * time.Second),
		WaitTimeout:   config.Duration(2 * time.Second),
	}
	cfg.MultiDevice.Mode = "kick"
	cfg.MultiDevice.Limits = map[string]int{"mobile": 1, "pc": 1, "web": 3}
	return cfg
}

func newEnv(t *testing.T, mutate func(*config.Config)) *testEnv {
	t.Helper()
	cfg := defaultTestConfig()
	if mutate != nil {
		mutate(cfg)
	}

	mr := miniredis.RunT(t)
	rc := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rc.Close() })
	routeReg, err := route.NewRegistry(rc)
	if err != nil {
		t.Fatal(err)
	}
	keys := newTestKeys(t)
	logic := startFakeLogic(t)
	registrar := newFakeRegistrar()
	watcher := &fakeWatcher{
		logic: []discovery.Instance{{ID: "logic-1", Addr: logic.addr}},
	}

	env := &testEnv{
		t:           t,
		cfg:         cfg,
		logic:       logic,
		keys:        keys,
		routeReg:    routeReg,
		redisClient: rc,
		registrar:   registrar,
	}
	env.ids.Store(1000)

	gw, err := gatewaypkg.New(gatewaypkg.Options{
		Config:     staticProvider{cfg: cfg},
		Logger:     quietLogger(),
		Version:    "test",
		Verifier:   keys,
		RouteStore: routeReg,
		ConnID:     func() (int64, error) { return env.ids.Add(1), nil },
		Registrar:  registrar,
		Watcher:    watcher,
		GatewayID:  "gw-1",
		WSAddr:     "127.0.0.1:0",
		GRPCAddr:   "127.0.0.1:0",
	})
	if err != nil {
		logic.stop()
		t.Fatal(err)
	}
	if err := gw.Start(context.Background()); err != nil {
		logic.stop()
		t.Fatal(err)
	}
	env.gw = gw
	env.wsURL = "ws://" + gw.WSAddr() + "/ws"
	t.Cleanup(env.shutdown)
	return env
}

// shutdown 停止网关与模拟依赖（可重复调用）。
func (e *testEnv) shutdown() {
	e.stopOnce.Do(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		e.stopErr = e.gw.Stop(ctx)
		e.logic.stop()
		_ = e.redisClient.Close()
	})
}

func (e *testEnv) token(t *testing.T, uid string) string {
	t.Helper()
	tok, _, err := e.keys.Issue(uid, auth.IssueOptions{})
	if err != nil {
		t.Fatal(err)
	}
	return tok
}

func waitUntil(t *testing.T, timeout time.Duration, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if cond() {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
	t.Fatalf("等待超时: %s", what)
}

func routeConnID(t *testing.T, reg *route.Registry, uid string) (int64, bool) {
	t.Helper()
	routes, err := reg.Lookup(context.Background(), uid)
	if err != nil {
		t.Fatal(err)
	}
	if len(routes) == 0 {
		return 0, false
	}
	return routes[0].ConnID, true
}

func waitRouteConnID(t *testing.T, reg *route.Registry, uid string, want int64) {
	t.Helper()
	waitUntil(t, 2*time.Second, fmt.Sprintf("uid=%s 路由指向 conn %d", uid, want), func() bool {
		id, ok := routeConnID(t, reg, uid)
		return ok && id == want
	})
}

func waitNoRoute(t *testing.T, reg *route.Registry, uid string) {
	t.Helper()
	waitUntil(t, 2*time.Second, fmt.Sprintf("uid=%s 路由已注销", uid), func() bool {
		_, ok := routeConnID(t, reg, uid)
		return !ok
	})
}

// ---------- 模拟客户端 ----------

type simClient struct {
	t       *testing.T
	ws      *websocket.Conn
	ctx     context.Context
	cancel  context.CancelFunc
	mu      sync.Mutex
	pending map[uint64]chan *framev1.Frame
	pushes  chan *framev1.Frame
	done    chan struct{}
	err     error
	nextReq uint64
}

func dialClient(t *testing.T, wsURL string) *simClient {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	ws, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{
		Subprotocols: []string{"im.v1"},
	})
	if err != nil {
		cancel()
		t.Fatalf("拨号 %s: %v", wsURL, err)
	}
	c := &simClient{
		t:       t,
		ws:      ws,
		ctx:     ctx,
		cancel:  cancel,
		pending: make(map[uint64]chan *framev1.Frame),
		pushes:  make(chan *framev1.Frame, 64),
		done:    make(chan struct{}),
	}
	go c.readLoop()
	t.Cleanup(func() {
		c.cancel()
		_ = ws.CloseNow()
	})
	return c
}

func (c *simClient) readLoop() {
	defer close(c.done)
	for {
		typ, data, err := c.ws.Read(c.ctx)
		if err != nil {
			c.mu.Lock()
			c.err = err
			c.mu.Unlock()
			return
		}
		if typ != websocket.MessageBinary {
			continue
		}
		f, err := framecode.Unmarshal(data)
		if err != nil {
			continue
		}
		if f.Flags&uint32(framev1.FrameFlag_FLAG_RESPONSE) != 0 && f.ReqId != 0 {
			c.mu.Lock()
			ch := c.pending[f.ReqId]
			delete(c.pending, f.ReqId)
			c.mu.Unlock()
			if ch != nil {
				ch <- f
				continue
			}
		}
		select {
		case c.pushes <- f:
		case <-c.ctx.Done():
			return
		}
	}
}

func (c *simClient) call(ctx context.Context, cmd framev1.Cmd, body []byte) (*framev1.Frame, error) {
	c.mu.Lock()
	c.nextReq++
	reqID := c.nextReq
	ch := make(chan *framev1.Frame, 1)
	c.pending[reqID] = ch
	c.mu.Unlock()

	payload, err := framecode.Marshal(&framev1.Frame{
		Cmd:   uint32(cmd),
		ReqId: reqID,
		Body:  body,
	})
	if err != nil {
		return nil, err
	}
	if err := c.ws.Write(ctx, websocket.MessageBinary, payload); err != nil {
		c.mu.Lock()
		delete(c.pending, reqID)
		c.mu.Unlock()
		return nil, err
	}
	select {
	case f := <-ch:
		return f, nil
	case <-c.done:
		c.mu.Lock()
		err := c.err
		c.mu.Unlock()
		return nil, fmt.Errorf("连接已关闭: %w", err)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (c *simClient) auth(ctx context.Context, token, device string, platform commonv1.Platform, protoVer uint32) (*framev1.Frame, error) {
	body, err := proto.Marshal(&framev1.AuthReq{
		Token:        token,
		DeviceId:     device,
		Platform:     platform,
		DeviceName:   "test-device",
		AppVersion:   "1.0.0",
		SdkVersion:   "1.0.0",
		ProtoVersion: protoVer,
	})
	if err != nil {
		return nil, err
	}
	return c.call(ctx, framev1.Cmd_CMD_AUTH, body)
}

func (c *simClient) mustAuth(ctx context.Context, token, device string, platform commonv1.Platform) *framev1.AuthResp {
	c.t.Helper()
	f, err := c.auth(ctx, token, device, platform, 1)
	if err != nil {
		c.t.Fatalf("AUTH 请求失败: %v", err)
	}
	if f.Code != 0 {
		c.t.Fatalf("AUTH 失败 code=%d msg=%q", f.Code, f.Msg)
	}
	if f.Flags&uint32(framev1.FrameFlag_FLAG_RESPONSE) == 0 {
		c.t.Fatal("AUTH 响应未置 FLAG_RESPONSE")
	}
	var resp framev1.AuthResp
	if err := proto.Unmarshal(f.Body, &resp); err != nil {
		c.t.Fatalf("解析 AuthResp: %v", err)
	}
	return &resp
}

func (c *simClient) nextPush(ctx context.Context) (*framev1.Frame, error) {
	select {
	case f := <-c.pushes:
		return f, nil
	case <-c.done:
		c.mu.Lock()
		err := c.err
		c.mu.Unlock()
		return nil, fmt.Errorf("连接已关闭: %w", err)
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// waitClose 等待服务端关闭连接并返回 CloseError（不是关闭帧的错误直接失败）。
func (c *simClient) waitClose(timeout time.Duration) websocket.CloseError {
	c.t.Helper()
	select {
	case <-c.done:
	case <-time.After(timeout):
		c.t.Fatal("等待服务端关闭连接超时")
	}
	c.mu.Lock()
	err := c.err
	c.mu.Unlock()
	var ce websocket.CloseError
	if !errors.As(err, &ce) {
		c.t.Fatalf("连接关闭但不是 WebSocket CloseError: %v", err)
	}
	return ce
}

func (c *simClient) expectClose(timeout time.Duration, code int, reason string) websocket.CloseError {
	c.t.Helper()
	ce := c.waitClose(timeout)
	if int(ce.Code) != code {
		c.t.Fatalf("关闭码 = %d, want %d (reason=%q)", ce.Code, code, ce.Reason)
	}
	if reason != "" && ce.Reason != reason {
		c.t.Fatalf("关闭原因 = %q, want %q", ce.Reason, reason)
	}
	return ce
}

// callOK 发请求并断言响应 code=0、body 一致。
func (c *simClient) callOK(ctx context.Context, cmd framev1.Cmd, body []byte) *framev1.Frame {
	c.t.Helper()
	f, err := c.call(ctx, cmd, body)
	if err != nil {
		c.t.Fatalf("call cmd=%d: %v", cmd, err)
	}
	if f.Code != 0 {
		c.t.Fatalf("cmd=%d code=%d msg=%q", cmd, f.Code, f.Msg)
	}
	if f.Cmd != uint32(cmd) || f.Flags&uint32(framev1.FrameFlag_FLAG_RESPONSE) == 0 {
		c.t.Fatalf("响应帧 = %+v", f)
	}
	if len(body) > 0 && string(f.Body) != string(body) {
		c.t.Fatalf("响应 body = %q, want %q", f.Body, body)
	}
	return f
}

// ---------- 测试用例 ----------

func TestGatewayAuthForwardAndDownlink(t *testing.T) {
	env := newEnv(t, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	env.logic.waitConnected(t, 2*time.Second)

	c := dialClient(t, env.wsURL)
	resp := c.mustAuth(ctx, env.token(t, "u1"), "d1", commonv1.Platform_PLATFORM_IOS)
	if resp.Uid != "u1" || resp.HeartbeatSec != 30 {
		t.Fatalf("AuthResp = %+v", resp)
	}
	if resp.Config == nil || resp.Config.TextMaxLen != 5000 {
		t.Fatalf("AuthResp.Config = %+v", resp.Config)
	}
	waitUntil(t, 2*time.Second, "网关在线连接数=1", func() bool { return env.gw.Conns() == 1 })
	if addr, ok := env.registrar.lookup(discovery.ServiceGateway + "/gw-1"); !ok || addr != env.gw.GRPCAddr() {
		t.Fatalf("etcd 注册地址 = %q (ok=%v), want %q", addr, ok, env.gw.GRPCAddr())
	}

	// PING 由网关本地回响应，不转发到 Logic。
	ping := c.callOK(ctx, framev1.Cmd_CMD_PING, nil)
	if len(ping.Body) != 0 {
		t.Errorf("PING 响应 body 应为空: %q", ping.Body)
	}
	select {
	case uf := <-env.logic.received:
		t.Fatalf("PING 不应转发到 Logic: %+v", uf)
	default:
	}

	// 业务帧上行到 Logic，响应经同一条流回到客户端。
	c.callOK(ctx, framev1.Cmd_CMD_SEND_MSG, []byte("hello"))
	uf := env.logic.nextUplink(t, 2*time.Second)
	if uf.Uid != "u1" || uf.DeviceId != "d1" || uf.Cmd != uint32(framev1.Cmd_CMD_SEND_MSG) {
		t.Fatalf("Logic 收到 UplinkFrame = %+v", uf)
	}
	if string(uf.Body) != "hello" || uf.ConnId == "" {
		t.Fatalf("UplinkFrame body/conn_id = %q/%q", uf.Body, uf.ConnId)
	}
	connID, err := strconv.ParseInt(uf.ConnId, 10, 64)
	if err != nil {
		t.Fatal(err)
	}
	waitRouteConnID(t, env.routeReg, "u1", connID)

	// Logic 沿上行流主动推送 EVENT_PUSH（req_id=0）。
	ev := &eventv1.EventPush{Events: []*eventv1.Event{
		{Type: 101, Cid: "s:u1:u2", ChannelSeq: 1, CreatedAt: 123},
	}}
	evBody, err := proto.Marshal(ev)
	if err != nil {
		t.Fatal(err)
	}
	env.logic.push(t, &internalv1.DownlinkFrame{
		ConnId: uf.ConnId,
		ReqId:  0,
		Cmd:    uint32(framev1.Cmd_CMD_EVENT_PUSH),
		Body:   evBody,
	})
	push, err := c.nextPush(ctx)
	if err != nil {
		t.Fatalf("等待上行流推送: %v", err)
	}
	if push.Cmd != uint32(framev1.Cmd_CMD_EVENT_PUSH) || push.ReqId != 0 ||
		push.Flags&uint32(framev1.FrameFlag_FLAG_RESPONSE) != 0 {
		t.Fatalf("推送帧头 = %+v", push)
	}
	var gotEv eventv1.EventPush
	if err := proto.Unmarshal(push.Body, &gotEv); err != nil {
		t.Fatal(err)
	}
	if !proto.Equal(&gotEv, ev) {
		t.Fatalf("推送事件 = %+v, want %+v", &gotEv, ev)
	}

	// 下行 gRPC 服务：Logic 直接调用 Push / Kick。
	cc, err := grpc.NewClient(env.gw.GRPCAddr(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cc.Close() })
	dc := internalv1.NewGatewayClient(cc)

	pr, err := dc.Push(ctx, &internalv1.PushReq{
		Targets: []*internalv1.PushTarget{{Uid: "u1"}},
		Events:  ev,
	})
	if err != nil {
		t.Fatalf("Push RPC: %v", err)
	}
	if pr.Delivered != 1 {
		t.Errorf("Push Delivered = %d, want 1", pr.Delivered)
	}
	push2, err := c.nextPush(ctx)
	if err != nil || push2.Cmd != uint32(framev1.Cmd_CMD_EVENT_PUSH) {
		t.Fatalf("Push 下行帧 = %+v, err=%v", push2, err)
	}

	kr, err := dc.Kick(ctx, &internalv1.KickReq{Uid: "u1", Reason: 4003})
	if err != nil {
		t.Fatalf("Kick RPC: %v", err)
	}
	if kr.Kicked != 1 {
		t.Errorf("Kick Kicked = %d, want 1", kr.Kicked)
	}
	kn, err := c.nextPush(ctx)
	if err != nil {
		t.Fatalf("等待 KickNotify: %v", err)
	}
	if kn.Cmd != uint32(framev1.Cmd_CMD_KICK) {
		t.Fatalf("KickNotify cmd = %d, want 103", kn.Cmd)
	}
	var notify framev1.KickNotify
	if err := proto.Unmarshal(kn.Body, &notify); err != nil {
		t.Fatal(err)
	}
	if notify.Reason != 4003 {
		t.Errorf("KickNotify.reason = %d, want 4003", notify.Reason)
	}
	c.expectClose(3*time.Second, 4003, "被踢下线")
	waitNoRoute(t, env.routeReg, "u1")
}

func TestGatewayAdmissionAndAuthFailures(t *testing.T) {
	t.Run("准入超限 4010", func(t *testing.T) {
		env := newEnv(t, func(c *config.Config) {
			c.Gateway.Admit.HandshakeRate = 0.001
			c.Gateway.Admit.HandshakeBurst = 1
			c.Gateway.Admit.RetryAfterMinSec = 2
			c.Gateway.Admit.RetryAfterMaxSec = 2
		})
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		// 第一次握手消耗唯一令牌；鉴权失败 4001 不影响后续握手计数。
		c1 := dialClient(t, env.wsURL)
		f, err := c1.auth(ctx, "bad-token", "d1", commonv1.Platform_PLATFORM_IOS, 1)
		if err != nil {
			t.Fatalf("AUTH 请求: %v", err)
		}
		if f.Code != int32(commonv1.Code_CODE_TOKEN_INVALID) {
			t.Errorf("错误码 = %d, want 11001", f.Code)
		}
		c1.expectClose(2*time.Second, 4001, "")

		// 第二次握手应被准入拒绝：4010 + retry_after。
		c2 := dialClient(t, env.wsURL)
		ce := c2.expectClose(3*time.Second, 4010, "")
		var m map[string]int
		if err := json.Unmarshal([]byte(ce.Reason), &m); err != nil {
			t.Fatalf("4010 关闭原因不是 JSON: %q", ce.Reason)
		}
		if m["retry_after"] != 2 {
			t.Errorf("retry_after = %d, want 2", m["retry_after"])
		}
	})

	t.Run("协议版本不匹配 4004", func(t *testing.T) {
		env := newEnv(t, nil)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		c := dialClient(t, env.wsURL)
		f, err := c.auth(ctx, env.token(t, "u1"), "d1", commonv1.Platform_PLATFORM_IOS, 2)
		if err != nil {
			t.Fatal(err)
		}
		if f.Code != int32(commonv1.Code_CODE_SDK_TOO_OLD) {
			t.Errorf("错误码 = %d, want 11004", f.Code)
		}
		c.expectClose(2*time.Second, 4004, "协议版本不兼容")
	})

	t.Run("鉴权超时 4006", func(t *testing.T) {
		env := newEnv(t, func(c *config.Config) {
			c.Gateway.AuthTimeout = config.Duration(50 * time.Millisecond)
		})
		c := dialClient(t, env.wsURL)
		c.expectClose(2*time.Second, 4006, "鉴权超时")
	})
}

func TestGatewayDevicePolicy(t *testing.T) {
	t.Run("同设备替换 4005 与多端踢最早 4002", func(t *testing.T) {
		env := newEnv(t, nil)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		env.logic.waitConnected(t, 2*time.Second)

		c1 := dialClient(t, env.wsURL)
		c1.mustAuth(ctx, env.token(t, "u1"), "d1", commonv1.Platform_PLATFORM_IOS)
		// 记录第一条连接的 conn_id。
		c1.callOK(ctx, framev1.Cmd_CMD_SEND_MSG, []byte("a"))
		uf1 := env.logic.nextUplink(t, 2*time.Second)
		id1, _ := strconv.ParseInt(uf1.ConnId, 10, 64)
		waitRouteConnID(t, env.routeReg, "u1", id1)

		// 同设备重连：旧连接 4005。
		c2 := dialClient(t, env.wsURL)
		c2.mustAuth(ctx, env.token(t, "u1"), "d1", commonv1.Platform_PLATFORM_IOS)
		c1.expectClose(3*time.Second, 4005, "同一设备建立了新连接")
		c2.callOK(ctx, framev1.Cmd_CMD_SEND_MSG, []byte("b"))
		uf2 := env.logic.nextUplink(t, 2*time.Second)
		id2, _ := strconv.ParseInt(uf2.ConnId, 10, 64)
		if id2 == id1 {
			t.Fatal("新连接应有新的 conn_id")
		}
		waitRouteConnID(t, env.routeReg, "u1", id2)
		waitUntil(t, time.Second, "连接数=1", func() bool { return env.gw.Conns() == 1 })

		// 同类端（mobile）超限 limit=1：踢最早登录的 d1（4002）。
		c3 := dialClient(t, env.wsURL)
		c3.mustAuth(ctx, env.token(t, "u1"), "d2", commonv1.Platform_PLATFORM_ANDROID)
		c2.expectClose(3*time.Second, 4002, "被同类端的新设备踢下线")
		c3.callOK(ctx, framev1.Cmd_CMD_SEND_MSG, []byte("c"))
		uf3 := env.logic.nextUplink(t, 2*time.Second)
		id3, _ := strconv.ParseInt(uf3.ConnId, 10, 64)
		waitRouteConnID(t, env.routeReg, "u1", id3)
	})

	t.Run("reject 模式 11006 + 4002", func(t *testing.T) {
		env := newEnv(t, func(c *config.Config) {
			c.MultiDevice.Mode = "reject"
		})
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		env.logic.waitConnected(t, 2*time.Second)

		c1 := dialClient(t, env.wsURL)
		c1.mustAuth(ctx, env.token(t, "u1"), "d1", commonv1.Platform_PLATFORM_IOS)

		c2 := dialClient(t, env.wsURL)
		f, err := c2.auth(ctx, env.token(t, "u1"), "d2", commonv1.Platform_PLATFORM_ANDROID, 1)
		if err != nil {
			t.Fatal(err)
		}
		if f.Code != int32(commonv1.Code_CODE_DEVICE_LIMIT) {
			t.Errorf("错误码 = %d, want 11006", f.Code)
		}
		c2.expectClose(3*time.Second, 4002, "")
		// 原连接不受影响。
		c1.callOK(ctx, framev1.Cmd_CMD_PING, nil)
	})
}

func TestGatewayGracefulShutdownNo1006(t *testing.T) {
	const n = 4
	env := newEnv(t, func(c *config.Config) {
		c.Gateway.Drain = config.DrainConfig{
			BatchSize:     1,
			BatchInterval: config.Duration(60 * time.Millisecond),
			Spread:        config.Duration(60 * time.Second),
			WaitTimeout:   config.Duration(2 * time.Second),
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	env.logic.waitConnected(t, 2*time.Second)

	clients := make([]*simClient, 0, n)
	for i := 0; i < n; i++ {
		c := dialClient(t, env.wsURL)
		c.mustAuth(ctx, env.token(t, fmt.Sprintf("u%d", i)), fmt.Sprintf("d%d", i), commonv1.Platform_PLATFORM_IOS)
		clients = append(clients, c)
	}
	waitUntil(t, 2*time.Second, "4 条在线连接", func() bool { return env.gw.Conns() == n })

	observedConnsAtDeregister := make(chan int, 1)
	env.registrar.mu.Lock()
	env.registrar.onDeregister = func() {
		observedConnsAtDeregister <- env.gw.Conns()
	}
	env.registrar.mu.Unlock()

	stopDone := make(chan error, 1)
	go func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer stopCancel()
		stopDone <- env.gw.Stop(stopCtx)
	}()

	// 摘除 etcd 发生在关闭任何连接之前。
	select {
	case got := <-observedConnsAtDeregister:
		if got != n {
			t.Errorf("摘除时在线连接数 = %d, want %d（应先摘除再发 4011）", got, n)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("等待 etcd 摘除超时")
	}
	if !env.gw.Draining() {
		t.Error("下线开始后 Draining 应为 true")
	}

	// 下线期间新连接应收到 4011 + spread，而不是被静默拒绝或 1006。
	late := dialClient(t, env.wsURL)
	late.expectClose(3*time.Second, 4011, `{"spread":60}`)

	// 全部既有客户端收到 4011 + spread，绝无 1006。
	for i, c := range clients {
		ce := c.waitClose(5 * time.Second)
		if int(ce.Code) == 1006 {
			t.Errorf("客户端 %d 收到 1006", i)
		}
		if int(ce.Code) != 4011 || ce.Reason != `{"spread":60}` {
			t.Errorf("客户端 %d 关闭 = %d %q, want 4011 {\"spread\":60}", i, ce.Code, ce.Reason)
		}
	}

	select {
	case err := <-stopDone:
		if err != nil {
			t.Fatalf("Gateway.Stop: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("等待 Stop 完成超时")
	}
	if env.gw.Conns() != 0 {
		t.Errorf("Stop 后仍有 %d 条连接", env.gw.Conns())
	}
	dereg, closes := env.registrar.counts()
	if dereg != 1 || closes != 1 {
		t.Errorf("registrar 调用: deregister=%d close=%d, want 1/1", dereg, closes)
	}
	if err := env.gw.Stop(context.Background()); err != nil {
		t.Errorf("重复 Stop 应返回 nil: %v", err)
	}
}

// 大量连接建立/断开并停止网关后，goroutine 应回落到基线附近（无泄漏）。
func TestGatewayGoroutineLeak(t *testing.T) {
	runtime.GC()
	time.Sleep(30 * time.Millisecond)
	baseline := runtime.NumGoroutine()

	const n = 40
	env := newEnv(t, func(c *config.Config) {
		c.Gateway.Drain = config.DrainConfig{
			BatchSize:     20,
			BatchInterval: config.Duration(time.Millisecond),
			Spread:        config.Duration(30 * time.Second),
			WaitTimeout:   config.Duration(2 * time.Second),
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	env.logic.waitConnected(t, 2*time.Second)

	clients := make([]*simClient, 0, n)
	for i := 0; i < n; i++ {
		c := dialClient(t, env.wsURL)
		c.mustAuth(ctx, env.token(t, fmt.Sprintf("leak-u%d", i)), fmt.Sprintf("leak-d%d", i), commonv1.Platform_PLATFORM_IOS)
		clients = append(clients, c)
	}
	waitUntil(t, 5*time.Second, "40 条在线连接", func() bool { return env.gw.Conns() == n })
	for _, c := range clients {
		c.callOK(ctx, framev1.Cmd_CMD_PING, nil)
	}

	// 停网关（同时验证 4011 下线和资源释放）。
	env.shutdown()
	if env.stopErr != nil {
		t.Fatalf("Gateway.Stop: %v", env.stopErr)
	}
	for i, c := range clients {
		select {
		case <-c.done:
		case <-time.After(3 * time.Second):
			t.Fatalf("客户端 %d 未关闭", i)
		}
	}

	waitUntil(t, 5*time.Second, "goroutine 回落到基线附近", func() bool {
		return runtime.NumGoroutine() <= baseline+25
	})
	if got := runtime.NumGoroutine(); got > baseline+25 {
		t.Errorf("goroutine 泄漏: baseline=%d, now=%d", baseline, got)
	}
}

// 连接规模验证（默认跳过，避免常规单测过重）：
//
//	IM_E2E_CONNS=2000 go test -run TestGatewayScaleConnections ./test/e2e/
//
// 用于压测前初步验证大量连接下的稳定性和 goroutine 数量；完整 5 万连接
// 压测由 tools/stress（P13-1）完成。
func TestGatewayScaleConnections(t *testing.T) {
	nStr := os.Getenv("IM_E2E_CONNS")
	if nStr == "" {
		t.Skip("设置 IM_E2E_CONNS=N 运行连接规模验证")
	}
	n, err := strconv.Atoi(nStr)
	if err != nil || n <= 0 {
		t.Fatalf("非法 IM_E2E_CONNS=%q", nStr)
	}
	env := newEnv(t, func(c *config.Config) {
		c.Gateway.Admit.HandshakeBurst = n + 100
		c.Gateway.Admit.HandshakeRate = float64(n + 100)
		c.Gateway.Drain = config.DrainConfig{
			BatchSize:     500,
			BatchInterval: config.Duration(5 * time.Millisecond),
			Spread:        config.Duration(60 * time.Second),
			WaitTimeout:   config.Duration(10 * time.Second),
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	env.logic.waitConnected(t, 2*time.Second)

	clients := make([]*simClient, 0, n)
	for i := 0; i < n; i++ {
		c := dialClient(t, env.wsURL)
		c.mustAuth(ctx, env.token(t, fmt.Sprintf("scale-u%d", i)), fmt.Sprintf("scale-d%d", i), commonv1.Platform_PLATFORM_IOS)
		clients = append(clients, c)
	}
	waitUntil(t, 30*time.Second, "全部连接鉴权完成", func() bool { return env.gw.Conns() == n })
	if g := runtime.NumGoroutine(); g > n*4+1000 {
		t.Errorf("goroutine 数异常: %d（%d 连接）", g, n)
	}
	env.shutdown()
	if env.stopErr != nil {
		t.Fatalf("Gateway.Stop: %v", env.stopErr)
	}
	for i, c := range clients {
		select {
		case <-c.done:
		case <-time.After(10 * time.Second):
			t.Fatalf("客户端 %d 未被关闭", i)
		}
	}
}
