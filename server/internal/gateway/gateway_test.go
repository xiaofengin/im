package gateway_test

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/prometheus/client_golang/prometheus/testutil"
	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/discovery"
	gatewaypkg "github.com/xiaofeng/im/server/internal/gateway"
	"github.com/xiaofeng/im/server/internal/gateway/framecode"
	"github.com/xiaofeng/im/server/internal/gateway/route"
	"github.com/xiaofeng/im/server/pkg/metrics"
)

type staticProvider struct{ cfg *config.Config }

func (s staticProvider) Get() *config.Config { return s.cfg }

type noopStore struct{}

func (noopStore) Register(context.Context, route.RegisterInput) (route.RegisterResult, error) {
	return route.RegisterResult{}, nil
}
func (noopStore) Unregister(context.Context, string, string, int64) (bool, error) {
	return true, nil
}
func (noopStore) Renew(context.Context, []string, time.Duration) error { return nil }

type fakeVerifier struct{}

func (fakeVerifier) Verify(token string) (*auth.Claims, error) {
	if token == "bad" {
		return nil, errors.New("bad token")
	}
	return &auth.Claims{UID: "u1", TokenVersion: 1, Role: auth.RoleUser}, nil
}

type fakeRegistrar struct {
	registerErr error
	lost        chan struct{}
	registered  int
	closed      int
	enter       chan struct{}
	release     chan struct{}
}

func newFakeRegistrar() *fakeRegistrar { return &fakeRegistrar{lost: make(chan struct{})} }

func (f *fakeRegistrar) Register(context.Context, string, string, string) error {
	if f.registerErr != nil {
		return f.registerErr
	}
	f.registered++
	return nil
}
func (f *fakeRegistrar) Deregister(context.Context) error {
	if f.enter != nil {
		select {
		case f.enter <- struct{}{}:
		default:
		}
	}
	if f.release != nil {
		<-f.release
	}
	return nil
}
func (f *fakeRegistrar) Close() error          { f.closed++; return nil }
func (f *fakeRegistrar) Lost() <-chan struct{} { return f.lost }

func quietLogger() *slog.Logger { return slog.New(slog.NewTextHandler(io.Discard, nil)) }

func baseConfig() *config.Config {
	c := config.Default()
	c.Gateway.Drain = config.DrainConfig{
		BatchSize:     2,
		BatchInterval: config.Duration(time.Millisecond),
		Spread:        config.Duration(30 * time.Second),
		WaitTimeout:   config.Duration(time.Second),
	}
	return c
}

func testOptions(cfg *config.Config) gatewaypkg.Options {
	var seq atomic.Int64
	return gatewaypkg.Options{
		Config:     staticProvider{cfg: cfg},
		Logger:     quietLogger(),
		Version:    "test",
		Verifier:   fakeVerifier{},
		RouteStore: noopStore{},
		ConnID:     func() (int64, error) { return seq.Add(1), nil },
		GatewayID:  "gw-unit",
		WSAddr:     "127.0.0.1:0",
		GRPCAddr:   "127.0.0.1:0",
	}
}

func TestNewValidation(t *testing.T) {
	cfg := baseConfig()
	opts := testOptions(cfg)

	bad := opts
	bad.Config = nil
	if _, err := gatewaypkg.New(bad); err == nil {
		t.Error("nil Config 应报错")
	}
	bad = opts
	bad.Verifier = nil
	if _, err := gatewaypkg.New(bad); err == nil {
		t.Error("nil Verifier 应报错")
	}
	bad = opts
	bad.RouteStore = nil
	if _, err := gatewaypkg.New(bad); err == nil {
		t.Error("nil RouteStore 应报错")
	}
	bad = opts
	bad.ConnID = nil
	if _, err := gatewaypkg.New(bad); err == nil {
		t.Error("nil ConnID 应报错")
	}
	bad = opts
	bad.Config = staticProvider{cfg: nil}
	if _, err := gatewaypkg.New(bad); err == nil {
		t.Error("空配置应报错")
	}
	bad = opts
	bad.WSAddr = ""
	c := baseConfig()
	c.Gateway.Listen.WS = ""
	bad.Config = staticProvider{cfg: c}
	if _, err := gatewaypkg.New(bad); err == nil {
		t.Error("空 WS 地址应报错")
	}
	bad = opts
	bad.GRPCAddr = ""
	c = baseConfig()
	c.Gateway.Listen.GRPC = ""
	bad.Config = staticProvider{cfg: c}
	if _, err := gatewaypkg.New(bad); err == nil {
		t.Error("空 GRPC 地址应报错")
	}
}

func TestGatewayIDAndAddressOverrides(t *testing.T) {
	c := baseConfig()
	c.Gateway.ID = "from-config"
	c.Gateway.Listen.WS = ":18080"
	c.Gateway.Listen.GRPC = ":19091"
	opts := testOptions(c)
	opts.GatewayID = ""
	opts.WSAddr = ""
	opts.GRPCAddr = ""
	g, err := gatewaypkg.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	if g.GatewayID() != "from-config" {
		t.Errorf("GatewayID = %q, want from-config", g.GatewayID())
	}
	if g.WSAddr() != "" || g.GRPCAddr() != "" {
		t.Error("Start 前地址应为空")
	}
	if g.Draining() {
		t.Error("初始 Draining 应为 false")
	}
	// 未启动直接 Stop 应安全返回。
	if err := g.Stop(context.Background()); err != nil {
		t.Errorf("Stop before Start: %v", err)
	}
}

func TestStartStopAndHandlers(t *testing.T) {
	metrics.Init()
	cfg := baseConfig()
	opts := testOptions(cfg)
	g, err := gatewaypkg.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := g.Start(ctx); err != nil {
		t.Fatalf("Start: %v", err)
	}
	defer func() {
		if err := g.Stop(ctx); err != nil {
			t.Errorf("Stop: %v", err)
		}
	}()
	if err := g.Start(ctx); err == nil {
		t.Error("重复 Start 应报错")
	}

	// /healthz 可用。
	resp, err := http.Get("http://" + g.WSAddr() + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Errorf("healthz status = %d", resp.StatusCode)
	}

	// WebSocket：AUTH → PING 本地响应 → 业务帧无 Logic 时回 10006。
	wsURL := "ws://" + g.WSAddr() + "/ws"
	ws, _, err := websocket.Dial(ctx, wsURL, &websocket.DialOptions{Subprotocols: []string{"im.v1"}})
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()

	// AUTH
	authBody, _ := proto.Marshal(&framev1.AuthReq{
		Token: "ok", DeviceId: "d1", Platform: commonv1.Platform_PLATFORM_IOS, ProtoVersion: 1,
	})
	writeFrame := func(cmd framev1.Cmd, reqID uint64, body []byte) {
		t.Helper()
		data, err := framecode.Marshal(&framev1.Frame{Cmd: uint32(cmd), ReqId: reqID, Body: body})
		if err != nil {
			t.Fatal(err)
		}
		wctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		if err := ws.Write(wctx, websocket.MessageBinary, data); err != nil {
			t.Fatal(err)
		}
	}
	readFrame := func() *framev1.Frame {
		t.Helper()
		rctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		_, data, err := ws.Read(rctx)
		if err != nil {
			t.Fatal(err)
		}
		f, err := framecode.Unmarshal(data)
		if err != nil {
			t.Fatal(err)
		}
		return f
	}

	writeFrame(framev1.Cmd_CMD_AUTH, 1, authBody)
	af := readFrame()
	if af.Code != 0 || af.Cmd != uint32(framev1.Cmd_CMD_AUTH) || af.ReqId != 1 {
		t.Fatalf("AUTH 响应 = %+v", af)
	}

	// PING 被本地处理并计入 out 帧指标。
	out0 := testutil.ToFloat64(metrics.FramesTotal.WithLabelValues("out", "101"))
	writeFrame(framev1.Cmd_CMD_PING, 2, nil)
	pf := readFrame()
	if pf.Cmd != 101 || pf.ReqId != 2 || pf.Code != 0 ||
		pf.Flags&uint32(framev1.FrameFlag_FLAG_RESPONSE) == 0 {
		t.Fatalf("PING 响应 = %+v", pf)
	}
	if got := testutil.ToFloat64(metrics.FramesTotal.WithLabelValues("out", "101")); got != out0+1 {
		t.Errorf("PING 响应帧计数 = %v, want %v", got, out0+1)
	}

	// 无可用 Logic 时业务帧回 10006。
	writeFrame(framev1.Cmd_CMD_SEND_MSG, 3, []byte("x"))
	bf := readFrame()
	if bf.Code != int32(commonv1.Code_CODE_BUSY) || bf.ReqId != 3 ||
		bf.Flags&uint32(framev1.FrameFlag_FLAG_RESPONSE) == 0 {
		t.Fatalf("业务帧错误响应 = %+v", bf)
	}

	// GRPC 实际地址可拨号（下行服务已注册）。
	if g.GRPCAddr() == "" {
		t.Error("GRPCAddr 为空")
	}
}

func TestStartFailureCleansUp(t *testing.T) {
	cfg := baseConfig()
	opts := testOptions(cfg)
	reg := newFakeRegistrar()
	reg.registerErr = fmt.Errorf("etcd down")
	opts.Registrar = reg
	g, err := gatewaypkg.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Start(context.Background()); err == nil {
		t.Fatal("注册失败时 Start 应返回错误")
	}
	// 失败后 Stop 安全。
	if err := g.Stop(context.Background()); err != nil {
		t.Errorf("Stop after failed Start: %v", err)
	}
}

func TestFatalOnLeaseLost(t *testing.T) {
	cfg := baseConfig()
	opts := testOptions(cfg)
	reg := newFakeRegistrar()
	opts.Registrar = reg
	g, err := gatewaypkg.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer g.Stop(context.Background())
	if reg.registered != 1 {
		t.Errorf("registered = %d, want 1", reg.registered)
	}
	close(reg.lost)
	select {
	case err := <-g.Fatal():
		if err == nil {
			t.Error("Fatal 错误不应为 nil")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("租约丢失未上报 Fatal")
	}
}

type errWatcher struct {
	logic []discovery.Instance
}

func (w *errWatcher) Watch(_ context.Context, service string, onChange func([]discovery.Instance)) error {
	if service == discovery.ServiceLogic {
		onChange(w.logic)
	}
	return errors.New("watch failed")
}

func (w *errWatcher) WatchInto(_ context.Context, service string, dir *discovery.Directory) error {
	dir.Replace(service, []discovery.Instance{{ID: "gw-2", Addr: "127.0.0.1:1"}})
	return errors.New("watch failed")
}

// 缺省 Logger / GatewayID 回退与 Watcher 回调路径。
func TestDefaultsAndWatcherPaths(t *testing.T) {
	cfg := baseConfig()
	cfg.Gateway.ID = ""
	opts := testOptions(cfg)
	opts.Logger = nil
	opts.GatewayID = ""
	opts.Watcher = &errWatcher{logic: []discovery.Instance{{ID: "logic-1", Addr: "127.0.0.1:2"}}}
	g, err := gatewaypkg.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	if g.GatewayID() == "" {
		t.Error("GatewayID 回退结果不应为空")
	}
	if err := g.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := g.Conns(); got != 0 {
		t.Errorf("Conns = %d, want 0", got)
	}
	// 等待 watcher 回调与 watchWG 退出（Watch 返回错误后 goroutine 结束）。
	time.Sleep(20 * time.Millisecond)
	if err := g.Stop(context.Background()); err != nil {
		t.Errorf("Stop: %v", err)
	}
}

func TestNewAdmitConfigError(t *testing.T) {
	cfg := baseConfig()
	cfg.Gateway.Admit.HandshakeRate = 0
	if _, err := gatewaypkg.New(testOptions(cfg)); err == nil {
		t.Error("HandshakeRate=0 时 New 应报错")
	}
}

// 下线中拒绝新连接（4011）；并发 Stop 等待超时路径；停掉后第二次 Stop 幂等。
func TestDrainingRejectsNewConnectionAndConcurrentStop(t *testing.T) {
	cfg := baseConfig()
	cfg.Gateway.Drain.Spread = config.Duration(30 * time.Second)
	opts := testOptions(cfg)
	reg := newFakeRegistrar()
	reg.enter = make(chan struct{}, 1)
	reg.release = make(chan struct{})
	opts.Registrar = reg
	g, err := gatewaypkg.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Start(context.Background()); err != nil {
		t.Fatal(err)
	}

	stopDone := make(chan error, 1)
	go func() { stopDone <- g.Stop(context.Background()) }()
	select {
	case <-reg.enter:
	case <-time.After(2 * time.Second):
		t.Fatal("等待 Deregister 进入超时")
	}
	if !g.Draining() {
		t.Error("进入 Deregister 后 Draining 应为 true")
	}

	// 新连接应收到 4011 + spread。
	ws, _, err := websocket.Dial(context.Background(), "ws://"+g.WSAddr()+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	_, _, err = ws.Read(context.Background())
	var ce websocket.CloseError
	if !errors.As(err, &ce) || int(ce.Code) != 4011 || ce.Reason != `{"spread":30}` {
		t.Fatalf("下线中拒绝新连接 = %v, want 4011 {\"spread\":30}", err)
	}

	// 并发 Stop 在等待期间被 ctx 取消。
	waitCtx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if err := g.Stop(waitCtx); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("并发 Stop wait err = %v, want DeadlineExceeded", err)
	}

	close(reg.release)
	select {
	case err := <-stopDone:
		if err != nil {
			t.Fatalf("Stop: %v", err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("等待 Stop 完成超时")
	}
	if err := g.Stop(context.Background()); err != nil {
		t.Errorf("重复 Stop: %v", err)
	}
}

// 准入超限时连接被 4010 关闭。
func TestHandleWSAdmissionReject(t *testing.T) {
	cfg := baseConfig()
	cfg.Gateway.Admit.HandshakeRate = 0.001
	cfg.Gateway.Admit.HandshakeBurst = 1
	cfg.Gateway.Admit.RetryAfterMinSec = 1
	cfg.Gateway.Admit.RetryAfterMaxSec = 1
	g, err := gatewaypkg.New(testOptions(cfg))
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer g.Stop(context.Background())

	ws1, _, err := websocket.Dial(context.Background(), "ws://"+g.WSAddr()+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws1.CloseNow()

	ws2, _, err := websocket.Dial(context.Background(), "ws://"+g.WSAddr()+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws2.CloseNow()
	_, _, err = ws2.Read(context.Background())
	var ce websocket.CloseError
	if !errors.As(err, &ce) || int(ce.Code) != 4010 {
		t.Fatalf("第二次握手 = %v, want 4010", err)
	}
}

// ConnID 生成失败时以 1011 关闭。
func TestHandleWSConnIDError(t *testing.T) {
	cfg := baseConfig()
	opts := testOptions(cfg)
	opts.ConnID = func() (int64, error) { return 0, errors.New("id generator down") }
	g, err := gatewaypkg.New(opts)
	if err != nil {
		t.Fatal(err)
	}
	if err := g.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	defer g.Stop(context.Background())

	ws, _, err := websocket.Dial(context.Background(), "ws://"+g.WSAddr()+"/ws", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.CloseNow()
	_, _, err = ws.Read(context.Background())
	var ce websocket.CloseError
	if !errors.As(err, &ce) || int(ce.Code) != 1011 {
		t.Fatalf("ConnID 失败关闭 = %v, want 1011", err)
	}
}
