package downlink_test

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	internalv1 "github.com/xiaofeng/im/server/gen/proto/im/rpc/v1"
	"github.com/xiaofeng/im/server/internal/discovery"
	"github.com/xiaofeng/im/server/internal/gateway/connmanager"
	"github.com/xiaofeng/im/server/internal/gateway/downlink"
	"github.com/xiaofeng/im/server/internal/gateway/route"
)

type fakeResolver struct {
	mu   sync.RWMutex
	addr map[string]string
}

func newFakeResolver() *fakeResolver {
	return &fakeResolver{addr: make(map[string]string)}
}

func (r *fakeResolver) set(service, id, addr string) {
	r.mu.Lock()
	if addr == "" {
		delete(r.addr, service+"/"+id)
	} else {
		r.addr[service+"/"+id] = addr
	}
	r.mu.Unlock()
}

func (r *fakeResolver) Resolve(service, id string) (string, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	addr, ok := r.addr[service+"/"+id]
	return addr, ok
}

// startDownlinkServer 启动一个真实的 internal.Gateway gRPC 服务。
func startDownlinkServer(t *testing.T) (addr string, srv *downlink.Server, cm *connmanager.Manager) {
	t.Helper()
	srv, cm = setup(t)
	lis, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	gs := grpc.NewServer()
	internalv1.RegisterGatewayServer(gs, srv)
	go func() { _ = gs.Serve(lis) }()
	t.Cleanup(func() {
		gs.Stop()
		_ = lis.Close()
	})
	return lis.Addr().String(), srv, cm
}

func TestClientPoolValidation(t *testing.T) {
	if _, err := downlink.NewClientPool(downlink.ClientPoolOptions{}); err == nil {
		t.Error("nil resolver 应报错")
	}
	r := newFakeResolver()
	pool, err := downlink.NewClientPool(downlink.ClientPoolOptions{Resolver: r})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	ctx := context.Background()
	if _, err := pool.GatewayClient(ctx, ""); err == nil {
		t.Error("空网关 ID 应报错")
	}
	if _, err := pool.GatewayClient(ctx, "gw-missing"); !errors.Is(err, downlink.ErrGatewayNotFound) {
		t.Errorf("未注册网关 err = %v, want ErrGatewayNotFound", err)
	}
}

func TestClientPoolReuseAndAddressChange(t *testing.T) {
	addr1, _, cm1 := startDownlinkServer(t)
	addr2, _, cm2 := startDownlinkServer(t)
	// 给两个服务各放一个连接，验证 RPC 落到正确的网关。
	c1 := add(t, cm1, newStub("u1", "d1", commonv1.Platform_PLATFORM_IOS))
	c2 := add(t, cm2, newStub("u1", "d1", commonv1.Platform_PLATFORM_IOS))

	r := newFakeResolver()
	r.set(discovery.ServiceGateway, "gw-1", addr1)

	var dials atomic.Int32
	pool, err := downlink.NewClientPool(downlink.ClientPoolOptions{
		Resolver: r,
		DialOptions: []grpc.DialOption{
			grpc.WithTransportCredentials(insecure.NewCredentials()),
			grpc.WithContextDialer(func(ctx context.Context, addr string) (net.Conn, error) {
				dials.Add(1)
				return (&net.Dialer{}).DialContext(ctx, "tcp", addr)
			}),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := pool.GatewayClient(ctx, "gw-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client.Kick(ctx, &internalv1.KickReq{Uid: "u1"}); err != nil {
		t.Fatalf("Kick 1: %v", err)
	}
	if closed, code := c1.CloseResult(); !closed || code != 4002 {
		t.Fatalf("c1 closed=%v code=%d, want 4002", closed, code)
	}

	// 同一地址再次获取应复用连接（不产生新的拨号）。
	client2, err := pool.GatewayClient(ctx, "gw-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client2.Kick(ctx, &internalv1.KickReq{Uid: "nobody"}); err != nil {
		t.Fatalf("Kick 2: %v", err)
	}
	if got := dials.Load(); got != 1 {
		t.Errorf("同地址复用连接时拨号次数 = %d, want 1", got)
	}

	// 地址变化：新建到 gw-1 新地址的连接并关闭旧连接。
	r.set(discovery.ServiceGateway, "gw-1", addr2)
	client3, err := pool.GatewayClient(ctx, "gw-1")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := client3.Kick(ctx, &internalv1.KickReq{Uid: "u1"}); err != nil {
		t.Fatalf("Kick 3: %v", err)
	}
	if closed, code := c2.CloseResult(); !closed || code != 4002 {
		t.Fatalf("地址变化后 RPC 应到达新网关: c2 closed=%v code=%d", closed, code)
	}
	if dials.Load() < 2 {
		t.Errorf("地址变化后应重新拨号，当前拨号次数 %d", dials.Load())
	}

	if err := pool.Close(); err != nil {
		t.Errorf("Close: %v", err)
	}
	if err := pool.Close(); err != nil {
		t.Errorf("第二次 Close: %v", err)
	}
	if _, err := pool.GatewayClient(ctx, "gw-1"); !errors.Is(err, downlink.ErrClientPoolClosed) {
		t.Errorf("关闭后 GatewayClient err = %v, want ErrClientPoolClosed", err)
	}
}

func TestClientPoolConcurrent(t *testing.T) {
	addr1, _, _ := startDownlinkServer(t)
	addr2, _, _ := startDownlinkServer(t)
	r := newFakeResolver()
	r.set(discovery.ServiceGateway, "gw-1", addr1)
	r.set(discovery.ServiceGateway, "gw-2", addr2)
	pool, err := downlink.NewClientPool(downlink.ClientPoolOptions{Resolver: r})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := "gw-1"
			if i%2 == 1 {
				id = "gw-2"
			}
			for j := 0; j < 10; j++ {
				client, err := pool.GatewayClient(ctx, id)
				if err != nil {
					t.Errorf("GatewayClient: %v", err)
					return
				}
				if _, err := client.Kick(ctx, &internalv1.KickReq{Uid: "nobody"}); err != nil {
					t.Errorf("Kick: %v", err)
					return
				}
			}
		}(i)
	}
	wg.Wait()
}

// ClientPool + Directory + RemoteKicker 全链路：发现地址 → 连接 → 跨网关踢人 RPC。
func TestClientPoolWithRemoteKicker(t *testing.T) {
	addr, _, _ := startDownlinkServer(t)
	dir := discovery.NewDirectory()
	dir.Replace(discovery.ServiceGateway, []discovery.Instance{{ID: "gw-2", Addr: addr}})

	pool, err := downlink.NewClientPool(downlink.ClientPoolOptions{Resolver: dir})
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	kicker, err := downlink.NewRemoteKicker(pool, nil)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	// 目标网关没有该连接也应成功（kicked=0），证明 RPC 走通。
	if err := kicker.Kick(ctx, route.KickRequest{
		GatewayID: "gw-2", UID: "u1", DeviceID: "d1", Code: route.CloseKicked,
	}); err != nil {
		t.Fatalf("RemoteKicker.Kick: %v", err)
	}
}
