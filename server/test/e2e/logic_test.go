package e2e_test

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/wrapperspb"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/discovery"
	gatewaypkg "github.com/xiaofeng/im/server/internal/gateway"
	"github.com/xiaofeng/im/server/internal/gateway/route"
	logicpkg "github.com/xiaofeng/im/server/internal/logic"
)

// 真实网关 → 真实 Logic gRPC 服务 → 网关 → 客户端的端到端冒烟测试。
func TestGatewayToLogicEndToEnd(t *testing.T) {
	cfg := defaultTestConfig()
	cfg.Logic.RequestTimeout = config.Duration(2 * time.Second)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	logicSrv, err := logicpkg.New(logicpkg.Options{
		Config:     staticProvider{cfg: cfg},
		Logger:     quietLogger(),
		InstanceID: "logic-e2e",
		ListenAddr: "127.0.0.1:0",
	})
	if err != nil {
		t.Fatal(err)
	}
	logicSrv.MustRegister(framev1.Cmd_CMD_GET_SETTINGS, func(_ context.Context, req *logicpkg.Request) (proto.Message, error) {
		var in wrapperspb.StringValue
		if err := req.Decode(&in); err != nil {
			return nil, err
		}
		return &wrapperspb.StringValue{Value: "settings:" + in.Value}, nil
	})
	if err := logicSrv.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 2*time.Second)
		defer stopCancel()
		_ = logicSrv.Stop(stopCtx)
	})

	mr := miniredis.RunT(t)
	rc := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = rc.Close() })
	routeReg, err := route.NewRegistry(rc)
	if err != nil {
		t.Fatal(err)
	}
	keys := newTestKeys(t)
	registrar := newFakeRegistrar()
	watcher := &fakeWatcher{
		logic: []discovery.Instance{{ID: "logic-e2e", Addr: logicSrv.GRPCAddr()}},
	}
	var ids atomic.Int64
	ids.Store(2000)
	gw, err := gatewaypkg.New(gatewaypkg.Options{
		Config:     staticProvider{cfg: cfg},
		Logger:     quietLogger(),
		Version:    "test",
		Verifier:   keys,
		RouteStore: routeReg,
		ConnID:     func() (int64, error) { return ids.Add(1), nil },
		Registrar:  registrar,
		Watcher:    watcher,
		GatewayID:  "gw-e2e",
		WSAddr:     "127.0.0.1:0",
		GRPCAddr:   "127.0.0.1:0",
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := gw.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer stopCancel()
		_ = gw.Stop(stopCtx)
	})

	tok, _, err := keys.Issue("u1", auth.IssueOptions{})
	if err != nil {
		t.Fatal(err)
	}
	c := dialClient(t, "ws://"+gw.WSAddr()+"/ws")
	c.mustAuth(ctx, tok, "d1", commonv1.Platform_PLATFORM_IOS)

	// 上行流建立是异步的，建立前网关会回 10006，重试即可。
	body, err := proto.Marshal(&wrapperspb.StringValue{Value: "x"})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(2 * time.Second)
	var resp *framev1.Frame
	for {
		f, err := c.call(ctx, framev1.Cmd_CMD_GET_SETTINGS, body)
		if err != nil {
			t.Fatalf("call: %v", err)
		}
		if f.Code == 0 {
			resp = f
			break
		}
		if f.Code != int32(commonv1.Code_CODE_BUSY) || time.Now().After(deadline) {
			t.Fatalf("业务请求失败: code=%d msg=%q", f.Code, f.Msg)
		}
		time.Sleep(5 * time.Millisecond)
	}
	var out wrapperspb.StringValue
	if err := proto.Unmarshal(resp.Body, &out); err != nil {
		t.Fatalf("解析响应: %v", err)
	}
	if out.Value != "settings:x" {
		t.Errorf("响应 = %q, want settings:x", out.Value)
	}

	// 未注册命令的错误码原样回到客户端。
	f, err := c.call(ctx, framev1.Cmd_CMD_SEND_MSG, nil)
	if err != nil {
		t.Fatal(err)
	}
	if f.Code != int32(commonv1.Code_CODE_UNSUPPORTED_CMD) || f.Msg != "不支持的命令" {
		t.Errorf("未注册命令响应 = %+v", f)
	}
}
