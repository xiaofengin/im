package fanout_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/proto"

	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	internalv1 "github.com/xiaofeng/im/server/gen/proto/im/rpc/v1"
	"github.com/xiaofeng/im/server/internal/gateway/route"
	"github.com/xiaofeng/im/server/internal/logic/fanout"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

type fakeRoutes struct {
	mu      sync.Mutex
	routes  map[string][]route.RouteInfo
	err     error
	calls   int
	lastIDs []string
}

func newFakeRoutes() *fakeRoutes {
	return &fakeRoutes{routes: make(map[string][]route.RouteInfo)}
}

func (f *fakeRoutes) set(uid string, infos ...route.RouteInfo) {
	f.mu.Lock()
	f.routes[uid] = infos
	f.mu.Unlock()
}

func (f *fakeRoutes) LookupMany(_ context.Context, uids []string) (map[string][]route.RouteInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls++
	f.lastIDs = append([]string(nil), uids...)
	if f.err != nil {
		return nil, f.err
	}
	out := make(map[string][]route.RouteInfo, len(uids))
	for _, uid := range uids {
		if infos := f.routes[uid]; len(infos) > 0 {
			out[uid] = append([]route.RouteInfo(nil), infos...)
		}
	}
	return out, nil
}

func (f *fakeRoutes) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.calls
}

type pushRecord struct {
	gw      string
	targets []string
	events  []*eventv1.Event
	req     *internalv1.PushReq
}

type fakeClients struct {
	mu          sync.Mutex
	records     []pushRecord
	delivered   map[string]uint32
	pushErr     map[string]error
	providerErr map[string]error
	block       map[string]bool
}

func newFakeClients() *fakeClients {
	return &fakeClients{
		delivered:   make(map[string]uint32),
		pushErr:     make(map[string]error),
		providerErr: make(map[string]error),
		block:       make(map[string]bool),
	}
}

func (f *fakeClients) GatewayClient(_ context.Context, gw string) (internalv1.GatewayClient, error) {
	f.mu.Lock()
	err := f.providerErr[gw]
	f.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return &fakeGatewayClient{clients: f, gw: gw}, nil
}

func (f *fakeClients) recordsOf(gw string) []pushRecord {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []pushRecord
	for _, r := range f.records {
		if r.gw == gw {
			out = append(out, r)
		}
	}
	return out
}

func (f *fakeClients) totalRecords() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.records)
}

type fakeGatewayClient struct {
	clients *fakeClients
	gw      string
}

func (c *fakeGatewayClient) Push(ctx context.Context, in *internalv1.PushReq, _ ...grpc.CallOption) (*internalv1.PushResp, error) {
	c.clients.mu.Lock()
	block := c.clients.block[c.gw]
	c.clients.mu.Unlock()
	if block {
		<-ctx.Done()
		return nil, ctx.Err()
	}

	targets := make([]string, 0, len(in.GetTargets()))
	for _, t := range in.GetTargets() {
		targets = append(targets, t.GetUid()+"/"+t.GetDeviceId())
	}
	rec := pushRecord{
		gw:      c.gw,
		targets: targets,
		events:  append([]*eventv1.Event(nil), in.GetEvents().GetEvents()...),
		req:     in,
	}

	c.clients.mu.Lock()
	c.clients.records = append(c.clients.records, rec)
	err := c.clients.pushErr[c.gw]
	delivered := c.clients.delivered[c.gw]
	c.clients.mu.Unlock()
	if err != nil {
		return nil, err
	}
	return &internalv1.PushResp{Delivered: delivered}, nil
}

func (c *fakeGatewayClient) Uplink(context.Context, ...grpc.CallOption) (grpc.BidiStreamingClient[internalv1.UplinkFrame, internalv1.DownlinkFrame], error) {
	return nil, errors.New("not implemented")
}

func (c *fakeGatewayClient) Kick(context.Context, *internalv1.KickReq, ...grpc.CallOption) (*internalv1.KickResp, error) {
	return nil, errors.New("not implemented")
}

func (c *fakeGatewayClient) Broadcast(context.Context, *internalv1.BroadcastReq, ...grpc.CallOption) (*internalv1.BroadcastResp, error) {
	return nil, errors.New("not implemented")
}

func sampleEvent() *eventv1.Event {
	return &eventv1.Event{
		Type:        eventv1.EventType_EVENT_MESSAGE_NEW,
		Cid:         "s:alice:bob",
		ChannelSeq:  9,
		MsgIndex:    3,
		OperatorUid: "alice",
		CreatedAt:   123456,
		Payload: &eventv1.Event_MessageNew{MessageNew: &messagev1.Message{
			Cid: "s:alice:bob", Seq: 9, MsgId: 777, ClientMsgId: "c1",
			SenderUid: "alice", Type: messagev1.MsgType_MSG_TEXT,
			Status: messagev1.MsgStatus_MSG_STATUS_NORMAL, MsgIndex: 3, CreatedAt: 123456,
		}},
	}
}

func TestNewValidation(t *testing.T) {
	if _, err := fanout.New(fanout.Options{}); err == nil {
		t.Error("缺 Routes 应报错")
	}
	if _, err := fanout.New(fanout.Options{Routes: newFakeRoutes()}); err == nil {
		t.Error("缺 Clients 应报错")
	}
	p, err := fanout.New(fanout.Options{Routes: newFakeRoutes(), Clients: newFakeClients()})
	if err != nil {
		t.Fatal(err)
	}
	var nilPub *fanout.Publisher
	if _, err := nilPub.Publish(context.Background(), []string{"u1"}, sampleEvent()); err == nil {
		t.Error("nil Publisher Publish 应报错")
	}
	if err := nilPub.PublishEvent(context.Background(), []string{"u1"}, sampleEvent()); err == nil {
		t.Error("nil Publisher PublishEvent 应报错")
	}
	if _, err := p.Publish(context.Background(), []string{"u1"}); !errors.Is(err, fanout.ErrNoEvents) {
		t.Errorf("无事件 err = %v, want ErrNoEvents", err)
	}
	if _, err := p.Publish(context.Background(), []string{"u1"}, nil); !errors.Is(err, fanout.ErrNoEvents) {
		t.Errorf("全 nil 事件 err = %v, want ErrNoEvents", err)
	}
}

func TestPublishAggregatesByGateway(t *testing.T) {
	routes := newFakeRoutes()
	routes.set("u1",
		route.RouteInfo{GW: "gw-1", ConnID: 1, LoginAt: 1},
		route.RouteInfo{GW: "gw-1", ConnID: 2, LoginAt: 2}, // 同网关两台设备
		route.RouteInfo{GW: "gw-2", ConnID: 3, LoginAt: 3}, // 另一网关
	)
	routes.set("u2", route.RouteInfo{GW: "gw-1", ConnID: 4, LoginAt: 4})
	routes.set("u3",
		route.RouteInfo{GW: "gw-2", ConnID: 5, LoginAt: 5},
		route.RouteInfo{GW: "", ConnID: 6, LoginAt: 6}, // 损坏/无效路由被忽略
	)
	clients := newFakeClients()
	clients.delivered["gw-1"] = 3
	clients.delivered["gw-2"] = 2

	pub, err := fanout.New(fanout.Options{Routes: routes, Clients: clients, Logger: discardLogger()})
	if err != nil {
		t.Fatal(err)
	}
	ev := sampleEvent()
	res, err := pub.Publish(context.Background(),
		[]string{"u1", "u2", "u1", "u3", "u4", "", "u5"}, nil, ev)
	if err != nil {
		t.Fatalf("Publish: %v", err)
	}
	if res.Recipients != 5 || res.Gateways != 2 || res.Delivered != 5 {
		t.Errorf("Result = %+v, want Recipients=5 Gateways=2 Delivered=5", res)
	}
	wantIDs := []string{"u1", "u2", "u3", "u4", "u5"}
	if len(routes.lastIDs) != len(wantIDs) {
		t.Fatalf("LookupMany 收到 %v, want %v", routes.lastIDs, wantIDs)
	}
	for i := range wantIDs {
		if routes.lastIDs[i] != wantIDs[i] {
			t.Errorf("LookupMany uids[%d] = %q, want %q", i, routes.lastIDs[i], wantIDs[i])
		}
	}

	r1 := clients.recordsOf("gw-1")
	if len(r1) != 1 {
		t.Fatalf("gw-1 Push 次数 = %d, want 1", len(r1))
	}
	if got := strings.Join(r1[0].targets, ","); got != "u1/,u2/" {
		t.Errorf("gw-1 targets = %q, want u1/,u2/（去重且 device_id 为空）", got)
	}
	r2 := clients.recordsOf("gw-2")
	if len(r2) != 1 {
		t.Fatalf("gw-2 Push 次数 = %d, want 1", len(r2))
	}
	if got := strings.Join(r2[0].targets, ","); got != "u1/,u3/" {
		t.Errorf("gw-2 targets = %q, want u1/,u3/", got)
	}
	for _, rec := range append(r1, r2...) {
		if len(rec.events) != 1 || !proto.Equal(rec.events[0], ev) {
			t.Errorf("网关 %s 收到的事件不完整: %+v", rec.gw, rec.events)
		}
		if rec.req.GetEvents() == nil {
			t.Errorf("网关 %s PushReq.Events 为空", rec.gw)
		}
	}
}

func TestPublishNoRecipientsAndNoRoutes(t *testing.T) {
	routes := newFakeRoutes()
	clients := newFakeClients()
	pub, err := fanout.New(fanout.Options{Routes: routes, Clients: clients, Logger: discardLogger()})
	if err != nil {
		t.Fatal(err)
	}
	ev := sampleEvent()

	// 无接收者。
	res, err := pub.Publish(context.Background(), nil, ev)
	if err != nil || res != (fanout.Result{}) {
		t.Errorf("空接收者 = %+v, %v", res, err)
	}
	if routes.callCount() != 0 {
		t.Errorf("空接收者不应查询路由")
	}

	// 接收者全部离线。
	res, err = pub.Publish(context.Background(), []string{"offline1", "offline2"}, ev)
	if err != nil {
		t.Fatalf("离线投递: %v", err)
	}
	if res.Recipients != 2 || res.Gateways != 0 || res.Delivered != 0 {
		t.Errorf("离线 Result = %+v", res)
	}
	if clients.totalRecords() != 0 {
		t.Errorf("离线不应产生 Push 调用")
	}
}

func TestPublishLookupError(t *testing.T) {
	routes := newFakeRoutes()
	routes.err = errors.New("redis down")
	pub, err := fanout.New(fanout.Options{Routes: routes, Clients: newFakeClients(), Logger: discardLogger()})
	if err != nil {
		t.Fatal(err)
	}
	res, err := pub.Publish(context.Background(), []string{"u1", "u2"}, sampleEvent())
	if err == nil || !strings.Contains(err.Error(), "redis down") {
		t.Fatalf("查询路由错误未返回: %v", err)
	}
	if !strings.Contains(err.Error(), "fanout: 查询路由") {
		t.Errorf("错误缺少上下文: %v", err)
	}
	if res.Recipients != 2 {
		t.Errorf("Result.Recipients = %d, want 2", res.Recipients)
	}
}

func TestPublishPartialGatewayFailures(t *testing.T) {
	routes := newFakeRoutes()
	routes.set("u1", route.RouteInfo{GW: "gw-1"})
	routes.set("u2", route.RouteInfo{GW: "gw-2"})
	routes.set("u3", route.RouteInfo{GW: "gw-3"})
	routes.set("u4", route.RouteInfo{GW: "gw-4"})

	clients := newFakeClients()
	clients.pushErr["gw-1"] = errors.New("rpc failed")
	clients.providerErr["gw-2"] = errors.New("gateway not registered")
	clients.delivered["gw-3"] = 4
	clients.block["gw-4"] = true

	pub, err := fanout.New(fanout.Options{
		Routes: routes, Clients: clients, Logger: discardLogger(),
		PushTimeout: 30 * time.Millisecond,
	})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	res, err := pub.Publish(context.Background(), []string{"u1", "u2", "u3", "u4"}, sampleEvent())
	if time.Since(start) > time.Second {
		t.Errorf("超时网关拖慢了其他网关: %v", time.Since(start))
	}
	if err == nil {
		t.Fatal("部分网关失败应返回错误")
	}
	msg := err.Error()
	for _, want := range []string{"gw-1", "rpc failed", "gw-2", "gateway not registered", "gw-4"} {
		if !strings.Contains(msg, want) {
			t.Errorf("错误缺少 %q: %s", want, msg)
		}
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("超时网关应包装 context.DeadlineExceeded: %v", err)
	}
	if res.Gateways != 4 || res.Delivered != 4 {
		t.Errorf("Result = %+v, want Gateways=4 Delivered=4", res)
	}
	// 失败的网关不阻塞成功的网关 gw-3。
	if got := clients.recordsOf("gw-3"); len(got) != 1 || got[0].targets[0] != "u3/" {
		t.Errorf("gw-3 记录 = %+v", got)
	}
}

func TestPublishContextCanceledBeforePush(t *testing.T) {
	routes := newFakeRoutes()
	routes.set("u1", route.RouteInfo{GW: "gw-1"})
	clients := newFakeClients()
	pub, err := fanout.New(fanout.Options{Routes: routes, Clients: clients, Logger: discardLogger()})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = pub.Publish(ctx, []string{"u1"}, sampleEvent())
	if !errors.Is(err, context.Canceled) {
		t.Errorf("取消 ctx err = %v, want context.Canceled", err)
	}
	if clients.totalRecords() != 0 {
		t.Error("ctx 已取消不应发起 Push")
	}
}

func TestPublishEventConvenience(t *testing.T) {
	routes := newFakeRoutes()
	routes.set("u1", route.RouteInfo{GW: "gw-1"})
	clients := newFakeClients()
	clients.delivered["gw-1"] = 1
	pub, err := fanout.New(fanout.Options{Routes: routes, Clients: clients, Logger: discardLogger()})
	if err != nil {
		t.Fatal(err)
	}
	if err := pub.PublishEvent(context.Background(), []string{"u1"}, sampleEvent()); err != nil {
		t.Fatalf("PublishEvent: %v", err)
	}
	if got := clients.recordsOf("gw-1"); len(got) != 1 {
		t.Fatalf("Push 次数 = %d, want 1", len(got))
	}

	// 失败路径返回错误（并记录日志；使用 discard logger 避免噪音）。
	clients2 := newFakeClients()
	clients2.providerErr["gw-1"] = errors.New("not registered")
	pub2, err := fanout.New(fanout.Options{Routes: routes, Clients: clients2, Logger: discardLogger()})
	if err != nil {
		t.Fatal(err)
	}
	if err := pub2.PublishEvent(context.Background(), []string{"u1"}, sampleEvent()); err == nil {
		t.Error("失败时 PublishEvent 应返回错误")
	}
}
