package logic_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	internalv1 "github.com/xiaofeng/im/server/gen/proto/im/rpc/v1"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/discovery"
	"github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/pkg/errs"
)

// ---------- 测试辅助 ----------

type staticProvider struct{ cfg *config.Config }

func (s staticProvider) Get() *config.Config { return s.cfg }

func quietLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func strBody(t *testing.T, v string) []byte {
	t.Helper()
	b, err := proto.Marshal(&wrapperspb.StringValue{Value: v})
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func decodeStr(t *testing.T, b []byte) string {
	t.Helper()
	var v wrapperspb.StringValue
	if err := proto.Unmarshal(b, &v); err != nil {
		t.Fatalf("解析响应 body: %v", err)
	}
	return v.Value
}

type regCall struct {
	service, id, addr string
}

type fakeRegistrar struct {
	mu              sync.Mutex
	calls           []regCall
	registerErr     error
	deregisterCalls int
	closeCalls      int
	lost            chan struct{}
}

func newFakeRegistrar() *fakeRegistrar {
	return &fakeRegistrar{lost: make(chan struct{})}
}

func (f *fakeRegistrar) Register(_ context.Context, service, id, addr string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.registerErr != nil {
		return f.registerErr
	}
	f.calls = append(f.calls, regCall{service, id, addr})
	return nil
}
func (f *fakeRegistrar) Deregister(context.Context) error {
	f.mu.Lock()
	f.deregisterCalls++
	f.mu.Unlock()
	return nil
}
func (f *fakeRegistrar) Close() error {
	f.mu.Lock()
	f.closeCalls++
	f.mu.Unlock()
	return nil
}
func (f *fakeRegistrar) Lost() <-chan struct{} { return f.lost }
func (f *fakeRegistrar) snapshot() (calls []regCall, dereg, close int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]regCall(nil), f.calls...), f.deregisterCalls, f.closeCalls
}

func defaultConfig() *config.Config {
	cfg := config.Default()
	cfg.Logic.RequestTimeout = config.Duration(2 * time.Second)
	cfg.Logic.QueueSize = 64
	return cfg
}

// startLogic 启动一个真实 gRPC 的 Logic 服务并返回客户端。
func startLogic(t *testing.T, reg logic.Registrar, mutate func(*config.Config), setup func(*logic.Server)) (*logic.Server, internalv1.GatewayClient) {
	t.Helper()
	cfg := defaultConfig()
	if mutate != nil {
		mutate(cfg)
	}
	srv, err := logic.New(logic.Options{
		Config:     staticProvider{cfg: cfg},
		Logger:     quietLogger(),
		Registrar:  reg,
		InstanceID: "logic-test",
		ListenAddr: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatal(err)
	}
	if setup != nil {
		setup(srv)
	}
	if err := srv.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		_ = srv.Stop(ctx)
	})
	cc, err := grpc.NewClient(srv.GRPCAddr(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cc.Close() })
	return srv, internalv1.NewGatewayClient(cc)
}

type uplink struct {
	t      *testing.T
	ctx    context.Context
	cancel context.CancelFunc
	stream internalv1.Gateway_UplinkClient
}

func openUplink(t *testing.T, client internalv1.GatewayClient) *uplink {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	st, err := client.Uplink(ctx)
	if err != nil {
		cancel()
		t.Fatal(err)
	}
	t.Cleanup(cancel)
	return &uplink{t: t, ctx: ctx, cancel: cancel, stream: st}
}

func (u *uplink) send(uf *internalv1.UplinkFrame) {
	u.t.Helper()
	if err := u.stream.Send(uf); err != nil {
		u.t.Fatalf("Send: %v", err)
	}
}

func (u *uplink) recv() *internalv1.DownlinkFrame {
	u.t.Helper()
	f, err := u.stream.Recv()
	if err != nil {
		u.t.Fatalf("Recv: %v", err)
	}
	return f
}

func expectStarted(t *testing.T, ch <-chan string, want string) {
	t.Helper()
	select {
	case got := <-ch:
		if got != want {
			t.Fatalf("handler 启动顺序 = %q, want %q", got, want)
		}
	case <-time.After(2 * time.Second):
		t.Fatalf("等待 handler %q 启动超时", want)
	}
}

func expectNoStart(t *testing.T, ch <-chan string, d time.Duration) {
	t.Helper()
	select {
	case got := <-ch:
		t.Fatalf("不应启动的 handler 启动了: %q", got)
	case <-time.After(d):
	}
}

// ---------- 基础分发 ----------

func TestRequestDecode(t *testing.T) {
	r := &logic.Request{}
	var v wrapperspb.StringValue
	if err := r.Decode(&v); err != nil {
		t.Errorf("空 body Decode: %v", err)
	}
	r.Body = []byte{0xff, 0xff}
	if err := r.Decode(&wrapperspb.StringValue{}); err == nil {
		t.Error("非法 body Decode 应报错")
	}
}

func TestRegisterValidation(t *testing.T) {
	cfg := defaultConfig()
	srv, err := logic.New(logic.Options{Config: staticProvider{cfg}, Logger: quietLogger(), ListenAddr: "127.0.0.1:0"})
	if err != nil {
		t.Fatal(err)
	}
	h := func(context.Context, *logic.Request) (proto.Message, error) { return nil, nil }
	if err := srv.Register(framev1.Cmd_CMD_UNSPECIFIED, h); err == nil {
		t.Error("cmd 0 应报错")
	}
	if err := srv.Register(framev1.Cmd_CMD_SEND_MSG, nil); err == nil {
		t.Error("nil handler 应报错")
	}
	if err := srv.Register(framev1.Cmd_CMD_SEND_MSG, h); err != nil {
		t.Fatal(err)
	}
	if err := srv.Register(framev1.Cmd_CMD_SEND_MSG, h); err == nil {
		t.Error("重复注册应报错")
	}
	func() {
		defer func() {
			if recover() == nil {
				t.Error("MustRegister 重复注册应 panic")
			}
		}()
		srv.MustRegister(framev1.Cmd_CMD_SEND_MSG, h)
	}()
	if _, err := logic.New(logic.Options{}); err == nil {
		t.Error("nil Config 应报错")
	}
	if _, err := logic.New(logic.Options{Config: staticProvider{cfg: nil}}); err == nil {
		t.Error("空配置应报错")
	}
	empty := defaultConfig()
	empty.Logic.Listen = ""
	if _, err := logic.New(logic.Options{Config: staticProvider{cfg: empty}}); err == nil {
		t.Error("空监听地址应报错")
	}
}

func TestDispatchResponseAndFields(t *testing.T) {
	reqCh := make(chan logic.Request, 1)
	srv, client := startLogic(t, nil, nil, func(s *logic.Server) {
		s.MustRegister(framev1.Cmd_CMD_SEND_MSG, func(_ context.Context, req *logic.Request) (proto.Message, error) {
			var v wrapperspb.StringValue
			if err := req.Decode(&v); err != nil {
				return nil, err
			}
			reqCh <- *req
			return &wrapperspb.StringValue{Value: "echo:" + v.Value}, nil
		})
		s.MustRegister(framev1.Cmd_CMD_LOGOUT, func(context.Context, *logic.Request) (proto.Message, error) {
			return nil, nil
		})
	})
	_ = srv
	u := openUplink(t, client)

	u.send(&internalv1.UplinkFrame{
		Uid: "u1", DeviceId: "d1", ConnId: "conn-7",
		Cmd: uint32(framev1.Cmd_CMD_SEND_MSG), ReqId: 9,
		Body: strBody(t, "hi"), TraceId: "trace-1",
	})
	resp := u.recv()
	if resp.ConnId != "conn-7" || resp.Cmd != uint32(framev1.Cmd_CMD_SEND_MSG) ||
		resp.ReqId != 9 || resp.Code != 0 || resp.Msg != "" {
		t.Fatalf("响应帧 = %+v", resp)
	}
	if got := decodeStr(t, resp.Body); got != "echo:hi" {
		t.Errorf("响应 body = %q, want echo:hi", got)
	}

	gotReq := <-reqCh
	if gotReq.UID != "u1" || gotReq.DeviceID != "d1" || gotReq.ConnID != "conn-7" ||
		gotReq.Cmd != framev1.Cmd_CMD_SEND_MSG || gotReq.ReqID != 9 || gotReq.TraceID != "trace-1" {
		t.Errorf("handler 收到的 Request = %+v", gotReq)
	}

	// 空响应体：nil 响应序列化为空 body。
	u.send(&internalv1.UplinkFrame{
		Uid: "u1", ConnId: "conn-7", Cmd: uint32(framev1.Cmd_CMD_LOGOUT), ReqId: 10,
	})
	resp2 := u.recv()
	if resp2.Code != 0 || len(resp2.Body) != 0 || resp2.ReqId != 10 {
		t.Errorf("空响应帧 = %+v", resp2)
	}
}

func TestUnsupportedAndValidation(t *testing.T) {
	var calls atomic.Int32
	_, client := startLogic(t, nil, nil, func(s *logic.Server) {
		s.MustRegister(framev1.Cmd_CMD_SEND_MSG, func(context.Context, *logic.Request) (proto.Message, error) {
			calls.Add(1)
			return nil, nil
		})
	})
	u := openUplink(t, client)

	// 未注册命令 → 10005。
	u.send(&internalv1.UplinkFrame{Uid: "u1", ConnId: "c1", Cmd: 900, ReqId: 1})
	f := u.recv()
	if f.Code != int32(commonv1.Code_CODE_UNSUPPORTED_CMD) || f.Msg != "不支持的命令" || f.ReqId != 1 {
		t.Errorf("未注册命令响应 = %+v", f)
	}

	// 缺少 uid / conn_id → 10002，不调用 handler。
	u.send(&internalv1.UplinkFrame{Uid: "", ConnId: "c1", Cmd: 200, ReqId: 2})
	f = u.recv()
	if f.Code != int32(commonv1.Code_CODE_INVALID_PARAM) || f.ReqId != 2 {
		t.Errorf("缺 uid 响应 = %+v", f)
	}
	u.send(&internalv1.UplinkFrame{Uid: "u1", ConnId: "", Cmd: 200, ReqId: 3})
	f = u.recv()
	if f.Code != int32(commonv1.Code_CODE_INVALID_PARAM) || f.ReqId != 3 {
		t.Errorf("缺 conn_id 响应 = %+v", f)
	}
	if calls.Load() != 0 {
		t.Errorf("非法/未注册请求不应调用 handler，调用次数 = %d", calls.Load())
	}
}

func TestErrorMappingAndPanicIsolation(t *testing.T) {
	timeoutStarted := make(chan struct{})
	_, client := startLogic(t, nil, func(c *config.Config) {
		c.Logic.RequestTimeout = config.Duration(40 * time.Millisecond)
	}, func(s *logic.Server) {
		s.MustRegister(framev1.Cmd_CMD_SEND_MSG, func(context.Context, *logic.Request) (proto.Message, error) {
			return nil, errs.New(commonv1.Code_CODE_CONV_NOT_FOUND, "")
		})
		s.MustRegister(framev1.Cmd_CMD_EDIT_MSG, func(context.Context, *logic.Request) (proto.Message, error) {
			return nil, errors.New("db connection refused secret detail")
		})
		s.MustRegister(framev1.Cmd_CMD_RECALL_MSG, func(ctx context.Context, _ *logic.Request) (proto.Message, error) {
			close(timeoutStarted)
			<-ctx.Done()
			return nil, ctx.Err()
		})
		s.MustRegister(framev1.Cmd_CMD_DELETE_MSG, func(context.Context, *logic.Request) (proto.Message, error) {
			panic("boom")
		})
		s.MustRegister(framev1.Cmd_CMD_MARK_READ, func(context.Context, *logic.Request) (proto.Message, error) {
			return &wrapperspb.StringValue{Value: string([]byte{0xff})}, nil
		})
		s.MustRegister(framev1.Cmd_CMD_PING, func(context.Context, *logic.Request) (proto.Message, error) {
			return &wrapperspb.StringValue{Value: "after"}, nil
		})
	})
	u := openUplink(t, client)

	cases := []struct {
		name    string
		cmd     framev1.Cmd
		code    commonv1.Code
		msg     string
		minWait time.Duration
	}{
		{"业务错误", framev1.Cmd_CMD_SEND_MSG, commonv1.Code_CODE_CONV_NOT_FOUND, "会话不存在", 0},
		{"普通错误脱敏", framev1.Cmd_CMD_EDIT_MSG, commonv1.Code_CODE_INTERNAL_ERROR, "服务内部错误", 0},
		{"处理超时", framev1.Cmd_CMD_RECALL_MSG, commonv1.Code_CODE_TIMEOUT, "服务端处理超时", 20 * time.Millisecond},
		{"panic 隔离", framev1.Cmd_CMD_DELETE_MSG, commonv1.Code_CODE_INTERNAL_ERROR, "服务内部错误", 0},
		{"序列化失败", framev1.Cmd_CMD_MARK_READ, commonv1.Code_CODE_INTERNAL_ERROR, "服务内部错误", 0},
	}
	for i, tc := range cases {
		reqID := uint64(i + 1)
		start := time.Now()
		u.send(&internalv1.UplinkFrame{Uid: "u1", ConnId: "c1", Cmd: uint32(tc.cmd), ReqId: reqID})
		f := u.recv()
		elapsed := time.Since(start)
		if f.Code != int32(tc.code) || f.Msg != tc.msg ||
			f.ReqId != reqID || f.Cmd != uint32(tc.cmd) || f.ConnId != "c1" {
			t.Errorf("%s: 响应 = %+v, want code=%d msg=%q", tc.name, f, tc.code, tc.msg)
		}
		if len(f.Body) != 0 {
			t.Errorf("%s: 错误响应不应携带 body", tc.name)
		}
		if tc.minWait > 0 && elapsed < tc.minWait {
			t.Errorf("%s: 耗时 %v, 应至少 %v", tc.name, elapsed, tc.minWait)
		}
		if strings.Contains(f.Msg, "secret") || strings.Contains(f.Msg, "boom") {
			t.Errorf("%s: 内部细节泄漏到响应: %q", tc.name, f.Msg)
		}
	}

	// panic / 错误之后同一流仍可正常处理。
	u.send(&internalv1.UplinkFrame{Uid: "u1", ConnId: "c1", Cmd: uint32(framev1.Cmd_CMD_PING), ReqId: 99})
	f := u.recv()
	if f.Code != 0 || f.ReqId != 99 || decodeStr(t, f.Body) != "after" {
		t.Errorf("panic 后续请求失败: %+v", f)
	}
	select {
	case <-timeoutStarted:
	default:
		t.Error("超时 handler 未被调用")
	}
}

// ---------- 同一 uid 顺序与不同 uid 并行 ----------

func TestPerUIDOrderingSingleStream(t *testing.T) {
	started := make(chan string, 8)
	release := make(chan struct{})
	_, client := startLogic(t, nil, nil, func(s *logic.Server) {
		s.MustRegister(framev1.Cmd_CMD_SEND_MSG, func(_ context.Context, req *logic.Request) (proto.Message, error) {
			var v wrapperspb.StringValue
			if err := req.Decode(&v); err != nil {
				return nil, err
			}
			started <- v.Value
			if v.Value == "block" {
				<-release
			}
			return &wrapperspb.StringValue{Value: v.Value}, nil
		})
	})
	u := openUplink(t, client)

	// 同一 uid：第一条阻塞，后续必须排队。
	u.send(&internalv1.UplinkFrame{Uid: "u1", ConnId: "c1", Cmd: 200, ReqId: 1, Body: strBody(t, "block")})
	expectStarted(t, started, "block")
	u.send(&internalv1.UplinkFrame{Uid: "u1", ConnId: "c1", Cmd: 200, ReqId: 2, Body: strBody(t, "same-uid")})
	// 不同 uid：不受阻塞，立即并行执行并先返回响应。
	u.send(&internalv1.UplinkFrame{Uid: "u2", ConnId: "c2", Cmd: 200, ReqId: 3, Body: strBody(t, "other-uid")})
	expectStarted(t, started, "other-uid")

	resp := u.recv()
	if resp.ReqId != 3 || decodeStr(t, resp.Body) != "other-uid" {
		t.Fatalf("不同 uid 响应应先到达: %+v", resp)
	}
	expectNoStart(t, started, 30*time.Millisecond) // same-uid 仍未开始

	close(release)
	expectStarted(t, started, "same-uid")
	r1 := u.recv()
	r2 := u.recv()
	if r1.ReqId != 1 || r2.ReqId != 2 {
		t.Fatalf("同一 uid 响应顺序 = %d, %d，want 1, 2", r1.ReqId, r2.ReqId)
	}
}

func TestPerUIDOrderingAcrossStreams(t *testing.T) {
	started := make(chan string, 8)
	release := make(chan struct{})
	_, client := startLogic(t, nil, nil, func(s *logic.Server) {
		s.MustRegister(framev1.Cmd_CMD_SEND_MSG, func(_ context.Context, req *logic.Request) (proto.Message, error) {
			var v wrapperspb.StringValue
			if err := req.Decode(&v); err != nil {
				return nil, err
			}
			started <- v.Value
			if v.Value == "block" {
				<-release
			}
			return &wrapperspb.StringValue{Value: v.Value}, nil
		})
	})
	streamA := openUplink(t, client)
	streamB := openUplink(t, client)

	// 两条不同网关上行流上的同一 uid 也必须串行。
	streamB.send(&internalv1.UplinkFrame{Uid: "u1", ConnId: "c1", Cmd: 200, ReqId: 1, Body: strBody(t, "block")})
	expectStarted(t, started, "block")
	streamA.send(&internalv1.UplinkFrame{Uid: "u1", ConnId: "c2", Cmd: 200, ReqId: 2, Body: strBody(t, "second-cross")})
	expectNoStart(t, started, 30*time.Millisecond)

	// 不同 uid 在另一条流上仍可并行。
	streamA.send(&internalv1.UplinkFrame{Uid: "u2", ConnId: "c2", Cmd: 200, ReqId: 3, Body: strBody(t, "other-cross")})
	expectStarted(t, started, "other-cross")
	if f := streamA.recv(); f.ReqId != 3 || decodeStr(t, f.Body) != "other-cross" {
		t.Fatalf("other-cross 响应 = %+v", f)
	}

	close(release)
	expectStarted(t, started, "second-cross")
	if f := streamB.recv(); f.ReqId != 1 || decodeStr(t, f.Body) != "block" {
		t.Fatalf("streamB 响应 = %+v", f)
	}
	if f := streamA.recv(); f.ReqId != 2 || decodeStr(t, f.Body) != "second-cross" {
		t.Fatalf("streamA 响应 = %+v", f)
	}
}

func TestQueueFullReturnsBusy(t *testing.T) {
	started := make(chan string, 8)
	release := make(chan struct{})
	_, client := startLogic(t, nil, func(c *config.Config) {
		c.Logic.QueueSize = 1
	}, func(s *logic.Server) {
		s.MustRegister(framev1.Cmd_CMD_SEND_MSG, func(_ context.Context, req *logic.Request) (proto.Message, error) {
			var v wrapperspb.StringValue
			_ = req.Decode(&v)
			started <- v.Value
			if v.Value == "block" {
				<-release
			}
			return &wrapperspb.StringValue{Value: v.Value}, nil
		})
	})
	u := openUplink(t, client)

	u.send(&internalv1.UplinkFrame{Uid: "u1", ConnId: "c1", Cmd: 200, ReqId: 1, Body: strBody(t, "block")})
	expectStarted(t, started, "block")
	u.send(&internalv1.UplinkFrame{Uid: "u1", ConnId: "c1", Cmd: 200, ReqId: 2, Body: strBody(t, "queued")})
	u.send(&internalv1.UplinkFrame{Uid: "u1", ConnId: "c1", Cmd: 200, ReqId: 3, Body: strBody(t, "overflow")})

	// 队列满立即回 10006，不阻塞读流。
	f := u.recv()
	if f.ReqId != 3 || f.Code != int32(commonv1.Code_CODE_BUSY) || f.Msg != "服务繁忙，请稍后重试" {
		t.Fatalf("队列满响应 = %+v", f)
	}

	close(release)
	expectStarted(t, started, "queued")
	if f := u.recv(); f.ReqId != 1 || f.Code != 0 {
		t.Fatalf("req1 响应 = %+v", f)
	}
	if f := u.recv(); f.ReqId != 2 || f.Code != 0 {
		t.Fatalf("req2 响应 = %+v", f)
	}
	select {
	case v := <-started:
		t.Fatalf("溢出的请求不应被执行: %q", v)
	default:
	}
}

// ---------- 生命周期与 etcd ----------

func TestStartStopAndRegistrar(t *testing.T) {
	reg := newFakeRegistrar()
	srv, client := startLogic(t, reg, nil, func(s *logic.Server) {
		s.MustRegister(framev1.Cmd_CMD_PING, func(context.Context, *logic.Request) (proto.Message, error) {
			return &wrapperspb.StringValue{Value: "ok"}, nil
		})
	})
	calls, _, _ := reg.snapshot()
	if len(calls) != 1 || calls[0].service != discovery.ServiceLogic ||
		calls[0].id != "logic-test" || calls[0].addr != srv.GRPCAddr() {
		t.Fatalf("注册参数 = %+v, want logic/logic-test/%s", calls, srv.GRPCAddr())
	}
	if srv.InstanceID() != "logic-test" {
		t.Errorf("InstanceID = %q", srv.InstanceID())
	}
	if err := srv.Start(context.Background()); err == nil {
		t.Error("重复 Start 应报错")
	}

	u := openUplink(t, client)
	u.send(&internalv1.UplinkFrame{Uid: "u1", ConnId: "c1", Cmd: 101, ReqId: 1})
	if f := u.recv(); f.Code != 0 || decodeStr(t, f.Body) != "ok" {
		t.Fatalf("PING 响应 = %+v", f)
	}

	if err := srv.Stop(context.Background()); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	_, dereg, closed := reg.snapshot()
	if dereg != 1 || closed != 1 {
		t.Errorf("registrar 调用 dereg=%d close=%d, want 1/1", dereg, closed)
	}
	if err := srv.Stop(context.Background()); err != nil {
		t.Errorf("重复 Stop: %v", err)
	}
}

func TestRegistrarLostReportsFatal(t *testing.T) {
	reg := newFakeRegistrar()
	srv, _ := startLogic(t, reg, nil, nil)
	close(reg.lost)
	select {
	case err := <-srv.Fatal():
		if err == nil {
			t.Error("Fatal 错误不应为 nil")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("租约丢失未上报 Fatal")
	}
}

func TestStartRegisterError(t *testing.T) {
	reg := newFakeRegistrar()
	reg.registerErr = errors.New("etcd down")
	cfg := defaultConfig()
	srv, err := logic.New(logic.Options{
		Config:     staticProvider{cfg},
		Logger:     quietLogger(),
		Registrar:  reg,
		ListenAddr: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := srv.Start(context.Background()); err == nil {
		t.Fatal("注册失败时 Start 应返回错误")
	}
	if err := srv.Stop(context.Background()); err != nil {
		t.Errorf("失败后 Stop: %v", err)
	}
}

// 服务停止应取消处理中的 handler，并等待上行流退出。
func TestStopCancelsInFlightHandler(t *testing.T) {
	started := make(chan struct{})
	handlerDone := make(chan struct{})
	cfg := defaultConfig()
	srv, err := logic.New(logic.Options{
		Config:     staticProvider{cfg},
		Logger:     quietLogger(),
		ListenAddr: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatal(err)
	}
	srv.MustRegister(framev1.Cmd_CMD_SEND_MSG, func(ctx context.Context, _ *logic.Request) (proto.Message, error) {
		close(started)
		<-ctx.Done()
		close(handlerDone)
		return nil, ctx.Err()
	})
	if err := srv.Start(context.Background()); err != nil {
		t.Fatal(err)
	}
	cc, err := grpc.NewClient(srv.GRPCAddr(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	defer cc.Close()
	client := internalv1.NewGatewayClient(cc)
	u := openUplink(t, client)
	u.send(&internalv1.UplinkFrame{Uid: "u1", ConnId: "c1", Cmd: 200, ReqId: 1})

	select {
	case <-started:
	case <-time.After(2 * time.Second):
		t.Fatal("handler 未启动")
	}

	stopCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	start := time.Now()
	if err := srv.Stop(stopCtx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Errorf("Stop 耗时 %v，未及时取消处理中请求", elapsed)
	}
	select {
	case <-handlerDone:
	case <-time.After(time.Second):
		t.Fatal("handler 未收到取消")
	}
}
