package route_test

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/gateway/conn"
	"github.com/xiaofeng/im/server/internal/gateway/connmanager"
	"github.com/xiaofeng/im/server/internal/gateway/route"
	"github.com/xiaofeng/im/server/pkg/errs"
)

// ---------- 测试辅助 ----------

func newRegistry(t *testing.T) (*miniredis.Miniredis, *route.Registry) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	reg, err := route.NewRegistry(client)
	if err != nil {
		t.Fatal(err)
	}
	return mr, reg
}

func info(gw string, connID, loginAt int64) route.RouteInfo {
	return route.RouteInfo{GW: gw, ConnID: connID, LoginAt: loginAt}
}

func register(t *testing.T, reg *route.Registry, uid, dev string, ri route.RouteInfo, class string, limit int, mode route.Mode) route.RegisterResult {
	t.Helper()
	res, err := reg.Register(context.Background(), route.RegisterInput{
		UID: uid, DeviceID: dev, Info: ri, Class: class,
		Limit: limit, Mode: mode, TTL: time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// stubConn 实现 conn.Conn，记录关闭码。
type stubConn struct {
	id int64
	mu sync.Mutex
	// meta 由 SetMeta 写入；读取走 Meta。
	meta       conn.Meta
	closed     bool
	closeCode  int
	closeCount int
}

var stubSeq atomic.Int64

func newStub(uid, device string, platform int32) *stubConn {
	c := &stubConn{id: stubSeq.Add(1)}
	c.meta = conn.Meta{UID: uid, DeviceID: device, Platform: platform}
	return c
}

func (s *stubConn) Send(context.Context, *framev1.Frame) error { return nil }
func (s *stubConn) Close(code int, _ string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.closeCount++
	if s.closed {
		return
	}
	s.closed = true
	s.closeCode = code
}
func (s *stubConn) Closed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed
}
func (s *stubConn) closedWith() (bool, int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closed, s.closeCode
}
func (s *stubConn) ID() int64             { return s.id }
func (s *stubConn) RemoteAddr() string    { return "stub" }
func (s *stubConn) SetMeta(m conn.Meta)   { s.meta = m }
func (s *stubConn) Meta() conn.Meta       { return s.meta }
func (s *stubConn) LastActive() time.Time { return time.Now() }

// fakeProvider 提供可热切换的配置。
type fakeProvider struct {
	p atomic.Pointer[config.Config]
}

func (f *fakeProvider) Get() *config.Config  { return f.p.Load() }
func (f *fakeProvider) set(c *config.Config) { f.p.Store(c) }

func testConfig(mode string, limits map[string]int) *config.Config {
	c := config.Default()
	c.MultiDevice.Mode = mode
	c.MultiDevice.Limits = limits
	c.Gateway.RouteTTL = config.Duration(180 * time.Second)
	c.Gateway.RouteRenewInterval = config.Duration(time.Minute)
	return c
}

type kickCall struct {
	gw     string
	info   route.RouteInfo
	code   int
	uid    string
	device string
}

type fakeRemoteKicker struct {
	mu    sync.Mutex
	calls []kickCall
}

func (f *fakeRemoteKicker) Kick(_ context.Context, req route.KickRequest) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls = append(f.calls, kickCall{gw: req.GatewayID, info: req.Route, code: req.Code, uid: req.UID, device: req.DeviceID})
	return nil
}

func (f *fakeRemoteKicker) snapshot() []kickCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]kickCall(nil), f.calls...)
}

// fakeStore 记录续期调用，用于确定性地验证续期循环。
type fakeStore struct {
	mu         sync.Mutex
	renewCount int
	renewUIDs  []string
}

func (f *fakeStore) Register(context.Context, route.RegisterInput) (route.RegisterResult, error) {
	return route.RegisterResult{}, nil
}
func (f *fakeStore) Unregister(context.Context, string, string, int64) (bool, error) {
	return false, nil
}
func (f *fakeStore) Renew(_ context.Context, uids []string, _ time.Duration) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.renewCount++
	f.renewUIDs = append(f.renewUIDs, uids...)
	return nil
}
func (f *fakeStore) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.renewCount
}

func newManager(t *testing.T, reg route.Store, provider route.ConfigProvider, opts route.ManagerOptions) (*route.Manager, *connmanager.Manager) {
	t.Helper()
	mgr, err := connmanager.New()
	if err != nil {
		t.Fatal(err)
	}
	if opts.GatewayID == "" {
		opts.GatewayID = "gw-1"
	}
	m, err := route.NewManager(reg, mgr, provider, opts)
	if err != nil {
		t.Fatal(err)
	}
	return m, mgr
}

// ---------- Registry ----------

func TestRegisterAndLookup(t *testing.T) {
	mr, reg := newRegistry(t)
	res := register(t, reg, "u1", "d1", info("gw-1", 42, 1000), "mobile", 1, route.ModeKick)
	if res.Rejected || res.Replaced != nil || len(res.Victims) != 0 {
		t.Fatalf("首次注册结果异常: %+v", res)
	}

	got, err := reg.Lookup(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("Lookup 返回 %d 条, want 1", len(got))
	}
	want := route.RouteInfo{GW: "gw-1", ConnID: 42, Class: "mobile", Platform: 0, LoginAt: 1000}
	if got[0] != want {
		t.Errorf("Lookup = %+v, want %+v", got[0], want)
	}
	// TTL 已设置（Register 传入 1 分钟）。
	if ttl := mr.TTL(route.KeyPrefix + "u1"); ttl <= 0 || ttl > time.Minute {
		t.Errorf("TTL = %v, want (0, 1m]", ttl)
	}
}

// conn_id 超过 2^53 时，Lua 的 number 会丢精度；值必须按字符串存储，
// 注销的比对删除才能正确工作。
func TestConnIDPrecision(t *testing.T) {
	const bigID = int64(9007199254740993) // 2^53 + 1
	mr, reg := newRegistry(t)
	register(t, reg, "u1", "d1", info("gw-1", bigID, 1), "mobile", 0, route.ModeKick)

	// 用相近但不相同的 ID 注销必须失败。
	if ok, err := reg.Unregister(context.Background(), "u1", "d1", bigID-1); err != nil || ok {
		t.Fatalf("错误 conn_id 不应删除: ok=%v err=%v", ok, err)
	}
	if !mr.Exists(route.KeyPrefix + "u1") {
		t.Fatal("路由键被误删")
	}
	// 正确的 ID 才能删除。
	if ok, err := reg.Unregister(context.Background(), "u1", "d1", bigID); err != nil || !ok {
		t.Fatalf("正确 conn_id 应删除: ok=%v err=%v", ok, err)
	}
	if mr.Exists(route.KeyPrefix + "u1") {
		t.Error("键应变空并删除")
	}
}

func TestUnregisterCompareDelete(t *testing.T) {
	mr, reg := newRegistry(t)
	register(t, reg, "u1", "d1", info("gw-1", 1, 1), "mobile", 0, route.ModeKick)
	register(t, reg, "u1", "d2", info("gw-1", 2, 2), "mobile", 0, route.ModeKick)

	// 旧连接（conn 0）的注销不得删掉新字段。
	if ok, _ := reg.Unregister(context.Background(), "u1", "d1", 99); ok {
		t.Error("比对删除不应命中")
	}
	got, _ := reg.Lookup(context.Background(), "u1")
	if len(got) != 2 {
		t.Fatalf("路由数 = %d, want 2", len(got))
	}

	if ok, _ := reg.Unregister(context.Background(), "u1", "d1", 1); !ok {
		t.Error("正确 conn_id 应删除")
	}
	got, _ = reg.Lookup(context.Background(), "u1")
	if len(got) != 1 || got[0].ConnID != 2 {
		t.Fatalf("剩余路由 = %+v", got)
	}
	// 还有 d2，键不应删除。
	if !mr.Exists(route.KeyPrefix + "u1") {
		t.Error("非空路由键不应删除")
	}
}

func TestSameDeviceReplacement(t *testing.T) {
	_, reg := newRegistry(t)
	register(t, reg, "u1", "d1", info("gw-1", 1, 1), "mobile", 1, route.ModeKick)
	res := register(t, reg, "u1", "d1", info("gw-1", 2, 2), "mobile", 1, route.ModeKick)
	if res.Replaced == nil || res.Replaced.ConnID != 1 {
		t.Fatalf("应返回被替换的旧路由, got %+v", res)
	}
	if res.Rejected {
		t.Error("同设备替换不应被判超限")
	}
	got, _ := reg.Lookup(context.Background(), "u1")
	if len(got) != 1 || got[0].ConnID != 2 {
		t.Fatalf("路由 = %+v, want 只有 conn 2", got)
	}
}

func TestMultiDeviceKick(t *testing.T) {
	_, reg := newRegistry(t)
	register(t, reg, "u1", "d1", info("gw-1", 1, 100), "mobile", 1, route.ModeKick)
	res := register(t, reg, "u1", "d2", info("gw-1", 2, 200), "mobile", 1, route.ModeKick)
	if len(res.Victims) != 1 || res.Victims[0].ConnID != 1 {
		t.Fatalf("应踢掉最早登录的 d1, got %+v", res.Victims)
	}
	got, _ := reg.Lookup(context.Background(), "u1")
	if len(got) != 1 || got[0].ConnID != 2 {
		t.Fatalf("路由 = %+v, want 只有 d2", got)
	}
}

// 超限多个时按登录时间从早到晚踢足够数量。
func TestMultiDeviceKickMultiple(t *testing.T) {
	_, reg := newRegistry(t)
	// 预置 3 个同类端设备（limit=2，注册第 4 个需踢 2 个）。
	register(t, reg, "u1", "d1", info("gw-1", 1, 100), "mobile", 0, route.ModeKick)
	register(t, reg, "u1", "d2", info("gw-1", 2, 300), "mobile", 0, route.ModeKick)
	register(t, reg, "u1", "d3", info("gw-1", 3, 200), "mobile", 0, route.ModeKick)

	res := register(t, reg, "u1", "d4", info("gw-1", 4, 400), "mobile", 2, route.ModeKick)
	if len(res.Victims) != 2 {
		t.Fatalf("应踢 2 个, got %+v", res.Victims)
	}
	// d1(100) 与 d3(200) 最早。
	if res.Victims[0].ConnID != 1 || res.Victims[1].ConnID != 3 {
		t.Errorf("被踢顺序 = %+v, want conn 1 然后 3", res.Victims)
	}
	got, _ := reg.Lookup(context.Background(), "u1")
	if len(got) != 2 || got[0].ConnID != 2 || got[1].ConnID != 4 {
		t.Fatalf("剩余 = %+v, want conn 2 与 4", got)
	}
}

func TestMultiDeviceReject(t *testing.T) {
	_, reg := newRegistry(t)
	register(t, reg, "u1", "d1", info("gw-1", 1, 100), "mobile", 1, route.ModeReject)
	res := register(t, reg, "u1", "d2", info("gw-1", 2, 200), "mobile", 1, route.ModeReject)
	if !res.Rejected {
		t.Fatal("超限时应拒绝新登录")
	}
	got, _ := reg.Lookup(context.Background(), "u1")
	if len(got) != 1 || got[0].ConnID != 1 {
		t.Fatalf("拒绝后路由不应变化, got %+v", got)
	}
}

func TestUnlimitedAndDifferentClass(t *testing.T) {
	_, reg := newRegistry(t)
	// limit=0 表示不限制。
	register(t, reg, "u1", "d1", info("gw-1", 1, 1), "mobile", 0, route.ModeKick)
	register(t, reg, "u1", "d2", info("gw-1", 2, 2), "mobile", 0, route.ModeKick)
	// mobile 已满，但 web 是独立类别。
	res := register(t, reg, "u1", "w1", info("gw-1", 3, 3), "web", 1, route.ModeKick)
	if len(res.Victims) != 0 || res.Rejected {
		t.Fatalf("不同端类型不应互相挤占: %+v", res)
	}
	got, _ := reg.Lookup(context.Background(), "u1")
	if len(got) != 3 {
		t.Fatalf("路由数 = %d, want 3", len(got))
	}
}

func TestCorruptValueTolerated(t *testing.T) {
	mr, reg := newRegistry(t)
	// 损坏的字段不参与计数，Lookup 跳过。
	mr.HSet(route.KeyPrefix+"u1", "bad", "not-json")
	res := register(t, reg, "u1", "d1", info("gw-1", 1, 1), "mobile", 1, route.ModeKick)
	if res.Rejected || len(res.Victims) != 0 {
		t.Fatalf("损坏值不应影响注册: %+v", res)
	}
	got, err := reg.Lookup(context.Background(), "u1")
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 {
		t.Fatalf("Lookup 应跳过损坏值, got %+v", got)
	}
	// 注销时损坏值会被防御性清理。
	if ok, _ := reg.Unregister(context.Background(), "u1", "bad", 1); !ok {
		t.Error("损坏字段应被清理")
	}
}

func TestRenew(t *testing.T) {
	mr, reg := newRegistry(t)
	ctx := context.Background()
	if _, err := reg.Register(ctx, route.RegisterInput{
		UID: "u1", DeviceID: "d1", Info: info("gw-1", 1, 1),
		Class: "mobile", TTL: 2 * time.Second,
	}); err != nil {
		t.Fatal(err)
	}

	mr.FastForward(time.Second)
	if err := reg.Renew(ctx, []string{"u1", "not-exist"}, 2*time.Second); err != nil {
		t.Fatal(err)
	}
	mr.FastForward(1500 * time.Millisecond) // 距续期 1.5s，仍在 TTL 内
	if !mr.Exists(route.KeyPrefix + "u1") {
		t.Fatal("续期后不应过期")
	}
	mr.FastForward(time.Second) // 累计 2.5s，超过 TTL
	if mr.Exists(route.KeyPrefix + "u1") {
		t.Fatal("未续期应过期")
	}
}

func TestRegistryValidation(t *testing.T) {
	if _, err := route.NewRegistry(nil); err == nil {
		t.Error("nil client 应报错")
	}
	_, reg := newRegistry(t)
	ctx := context.Background()
	if _, err := reg.Register(ctx, route.RegisterInput{DeviceID: "d"}); err == nil {
		t.Error("空 uid 应报错")
	}
	if _, err := reg.Register(ctx, route.RegisterInput{UID: "u", DeviceID: "d"}); err == nil {
		t.Error("空 gw 应报错")
	}
}

// ---------- Manager ----------

func TestManagerRegisterAndOnClose(t *testing.T) {
	_, reg := newRegistry(t)
	provider := &fakeProvider{}
	provider.set(testConfig("kick", map[string]int{"mobile": 1}))
	m, mgr := newManager(t, reg, provider, route.ManagerOptions{})
	ctx := context.Background()

	c := newStub("u1", "d1", int32(commonv1.Platform_PLATFORM_IOS))
	if err := m.Register(ctx, c); err != nil {
		t.Fatal(err)
	}
	if _, ok := mgr.Get(c.ID()); !ok {
		t.Fatal("连接应已加入 ConnManager")
	}
	routes, _ := reg.Lookup(ctx, "u1")
	if len(routes) != 1 || routes[0].ConnID != c.ID() || routes[0].GW != "gw-1" {
		t.Fatalf("路由 = %+v", routes)
	}

	m.OnClose(c)
	if _, ok := mgr.Get(c.ID()); ok {
		t.Error("OnClose 应摘除本地索引")
	}
	if routes, _ := reg.Lookup(ctx, "u1"); len(routes) != 0 {
		t.Errorf("OnClose 应注销路由, got %+v", routes)
	}
}

func TestManagerSameDeviceKick(t *testing.T) {
	_, reg := newRegistry(t)
	provider := &fakeProvider{}
	provider.set(testConfig("kick", map[string]int{"mobile": 1}))
	m, _ := newManager(t, reg, provider, route.ManagerOptions{})
	ctx := context.Background()

	c1 := newStub("u1", "d1", int32(commonv1.Platform_PLATFORM_IOS))
	c2 := newStub("u1", "d1", int32(commonv1.Platform_PLATFORM_IOS))
	if err := m.Register(ctx, c1); err != nil {
		t.Fatal(err)
	}
	if err := m.Register(ctx, c2); err != nil {
		t.Fatal(err)
	}
	if closed, code := c1.closedWith(); !closed || code != route.CloseReplaced {
		t.Errorf("旧连接应 4005 关闭, closed=%v code=%d", closed, code)
	}
	if closed, _ := c2.closedWith(); closed {
		t.Error("新连接不应被关闭")
	}
	routes, _ := reg.Lookup(ctx, "u1")
	if len(routes) != 1 || routes[0].ConnID != c2.ID() {
		t.Fatalf("路由 = %+v, want 新连接", routes)
	}
}

func TestManagerMultiDeviceKick(t *testing.T) {
	_, reg := newRegistry(t)
	provider := &fakeProvider{}
	provider.set(testConfig("kick", map[string]int{"mobile": 1}))
	m, mgr := newManager(t, reg, provider, route.ManagerOptions{})
	ctx := context.Background()

	c1 := newStub("u1", "d1", int32(commonv1.Platform_PLATFORM_IOS))
	c2 := newStub("u1", "d2", int32(commonv1.Platform_PLATFORM_ANDROID))
	if err := m.Register(ctx, c1); err != nil {
		t.Fatal(err)
	}
	if err := m.Register(ctx, c2); err != nil {
		t.Fatal(err)
	}
	if closed, code := c1.closedWith(); !closed || code != route.CloseKicked {
		t.Errorf("最早登录设备应 4002 关闭, closed=%v code=%d", closed, code)
	}
	if closed, _ := c2.closedWith(); closed {
		t.Error("新连接不应被关闭")
	}
	// 模拟被踢连接的读循环退出。
	m.OnClose(c1)
	if mgr.Len() != 1 {
		t.Errorf("ConnManager 连接数 = %d, want 1", mgr.Len())
	}
	routes, _ := reg.Lookup(ctx, "u1")
	if len(routes) != 1 || routes[0].ConnID != c2.ID() {
		t.Fatalf("路由 = %+v", routes)
	}
}

func TestManagerReject(t *testing.T) {
	_, reg := newRegistry(t)
	provider := &fakeProvider{}
	provider.set(testConfig("reject", map[string]int{"mobile": 1}))
	m, mgr := newManager(t, reg, provider, route.ManagerOptions{})
	ctx := context.Background()

	c1 := newStub("u1", "d1", int32(commonv1.Platform_PLATFORM_IOS))
	c2 := newStub("u1", "d2", int32(commonv1.Platform_PLATFORM_ANDROID))
	if err := m.Register(ctx, c1); err != nil {
		t.Fatal(err)
	}
	err := m.Register(ctx, c2)
	if err == nil {
		t.Fatal("超限且 reject 模式应返回错误")
	}
	var e *errs.Error
	if !errors.As(err, &e) || e.Code() != commonv1.Code_CODE_DEVICE_LIMIT {
		t.Fatalf("错误码 = %v, want 11006", err)
	}
	if _, ok := mgr.Get(c2.ID()); ok {
		t.Error("被拒绝的连接应从 ConnManager 摘除")
	}
	if closed, _ := c2.closedWith(); closed {
		t.Error("Manager 不负责关闭被拒绝的连接（由 authflow 回错误帧并关闭）")
	}
	routes, _ := reg.Lookup(ctx, "u1")
	if len(routes) != 1 || routes[0].ConnID != c1.ID() {
		t.Fatalf("路由不应变化, got %+v", routes)
	}
}

// 配置热更新：下一次登录立即使用新的数量与策略。
func TestManagerHotReload(t *testing.T) {
	_, reg := newRegistry(t)
	provider := &fakeProvider{}
	provider.set(testConfig("kick", map[string]int{"mobile": 2}))
	m, _ := newManager(t, reg, provider, route.ManagerOptions{})
	ctx := context.Background()

	c1 := newStub("u1", "d1", int32(commonv1.Platform_PLATFORM_IOS))
	c2 := newStub("u1", "d2", int32(commonv1.Platform_PLATFORM_ANDROID))
	if err := m.Register(ctx, c1); err != nil {
		t.Fatal(err)
	}
	if err := m.Register(ctx, c2); err != nil {
		t.Fatal(err)
	}
	if closed, _ := c1.closedWith(); closed {
		t.Fatal("limit=2 时两个设备都应在线")
	}

	// 改成 reject + limit=1：下一次登录被拒，已有的两个连接不动。
	provider.set(testConfig("reject", map[string]int{"mobile": 1}))
	c3 := newStub("u1", "d3", int32(commonv1.Platform_PLATFORM_IOS))
	if err := m.Register(ctx, c3); err == nil {
		t.Fatal("热更新后应按 reject 拒绝")
	}
	if closed, _ := c2.closedWith(); closed {
		t.Error("热更新不应影响已在线连接")
	}
}

func TestManagerRemoteKick(t *testing.T) {
	_, reg := newRegistry(t)
	ctx := context.Background()
	// 同一设备已在另一台网关上登录。
	if _, err := reg.Register(ctx, route.RegisterInput{
		UID: "u1", DeviceID: "d1", Info: info("gw-2", 777, 1),
		Class: "mobile", TTL: time.Minute,
	}); err != nil {
		t.Fatal(err)
	}
	kicker := &fakeRemoteKicker{}
	provider := &fakeProvider{}
	provider.set(testConfig("kick", map[string]int{"mobile": 1}))
	m, _ := newManager(t, reg, provider, route.ManagerOptions{RemoteKicker: kicker})

	c := newStub("u1", "d1", int32(commonv1.Platform_PLATFORM_IOS))
	if err := m.Register(ctx, c); err != nil {
		t.Fatal(err)
	}
	calls := kicker.snapshot()
	if len(calls) != 1 || calls[0].gw != "gw-2" || calls[0].code != route.CloseReplaced ||
		calls[0].uid != "u1" || calls[0].device != "d1" {
		t.Fatalf("跨网关踢人 = %+v, want gw-2/4005 u1/d1", calls)
	}
}

// 未装配 RemoteKicker 时只记日志，不影响注册。
func TestManagerRemoteKickNotWired(t *testing.T) {
	_, reg := newRegistry(t)
	ctx := context.Background()
	if _, err := reg.Register(ctx, route.RegisterInput{
		UID: "u1", DeviceID: "d1", Info: info("gw-2", 777, 1),
		Class: "mobile", TTL: time.Minute,
	}); err != nil {
		t.Fatal(err)
	}
	provider := &fakeProvider{}
	provider.set(testConfig("kick", map[string]int{"mobile": 1}))
	m, _ := newManager(t, reg, provider, route.ManagerOptions{})
	if err := m.Register(ctx, newStub("u1", "d1", 1)); err != nil {
		t.Fatalf("跨网关踢人未装配不应导致注册失败: %v", err)
	}
}

// 旧连接的 OnClose 不得删掉新连接的路由（比对删除的端到端验证）。
func TestManagerOnCloseStale(t *testing.T) {
	_, reg := newRegistry(t)
	provider := &fakeProvider{}
	provider.set(testConfig("kick", map[string]int{"mobile": 1}))
	m, _ := newManager(t, reg, provider, route.ManagerOptions{})
	ctx := context.Background()

	c1 := newStub("u1", "d1", int32(commonv1.Platform_PLATFORM_IOS))
	c2 := newStub("u1", "d1", int32(commonv1.Platform_PLATFORM_IOS))
	if err := m.Register(ctx, c1); err != nil {
		t.Fatal(err)
	}
	if err := m.Register(ctx, c2); err != nil {
		t.Fatal(err)
	}
	// c1 已被替换并踢下线，它的关闭回调晚到。
	m.OnClose(c1)
	routes, _ := reg.Lookup(ctx, "u1")
	if len(routes) != 1 || routes[0].ConnID != c2.ID() {
		t.Fatalf("旧连接 OnClose 误删了新路由: %+v", routes)
	}

	m.OnClose(c2)
	if routes, _ := reg.Lookup(ctx, "u1"); len(routes) != 0 {
		t.Fatalf("新连接 OnClose 应注销路由, got %+v", routes)
	}
}

// Redis 不可用时注册 fail-open：登录继续，只记日志。
func TestManagerFailOpen(t *testing.T) {
	mr, reg := newRegistry(t)
	provider := &fakeProvider{}
	provider.set(testConfig("kick", map[string]int{"mobile": 1}))
	m, mgr := newManager(t, reg, provider, route.ManagerOptions{})

	mr.Close() // 模拟 Redis 故障
	c := newStub("u1", "d1", int32(commonv1.Platform_PLATFORM_IOS))
	if err := m.Register(context.Background(), c); err != nil {
		t.Fatalf("Redis 故障不应阻断登录: %v", err)
	}
	if _, ok := mgr.Get(c.ID()); !ok {
		t.Error("连接应已加入 ConnManager")
	}
	// OnClose 同样不能 panic/阻塞太久，仅记日志。
	m.OnClose(c)
}

// 续期循环：按配置周期调用 Renew；Stop 后不再续期。
// 用 fakeStore 观察调用次数，避免依赖 miniredis 的虚拟时钟。
func TestManagerRenewLoop(t *testing.T) {
	store := &fakeStore{}
	provider := &fakeProvider{}
	cfg := testConfig("kick", map[string]int{"mobile": 1})
	cfg.Gateway.RouteRenewInterval = config.Duration(time.Second)
	provider.set(cfg)
	m, mgr := newManager(t, store, provider, route.ManagerOptions{})

	c := newStub("u1", "d1", int32(commonv1.Platform_PLATFORM_IOS))
	if _, _, err := mgr.Add(c); err != nil {
		t.Fatal(err)
	}

	m.Start(context.Background())
	m.Start(context.Background()) // 幂等

	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) && store.count() == 0 {
		time.Sleep(10 * time.Millisecond)
	}
	if store.count() == 0 {
		t.Fatal("续期循环应至少调用一次 Renew")
	}

	m.Stop()
	m.Stop() // 幂等
	n := store.count()
	time.Sleep(1200 * time.Millisecond) // 跨越一个周期
	if got := store.count(); got != n {
		t.Errorf("Stop 后仍续期了 %d 次", got-n)
	}
}

func TestNewManagerValidation(t *testing.T) {
	_, reg := newRegistry(t)
	mgr, _ := connmanager.New()
	provider := &fakeProvider{}
	provider.set(testConfig("kick", nil))
	if _, err := route.NewManager(nil, mgr, provider, route.ManagerOptions{GatewayID: "g"}); err == nil {
		t.Error("nil registry 应报错")
	}
	if _, err := route.NewManager(reg, nil, provider, route.ManagerOptions{GatewayID: "g"}); err == nil {
		t.Error("nil connmanager 应报错")
	}
	if _, err := route.NewManager(reg, mgr, nil, route.ManagerOptions{GatewayID: "g"}); err == nil {
		t.Error("nil config 应报错")
	}
	if _, err := route.NewManager(reg, mgr, provider, route.ManagerOptions{}); err == nil {
		t.Error("空 gateway id 应报错")
	}
}

// reject 模式只拒绝真正的「新设备」；同一设备重连（Redis 里有旧字段，
// 或本网关刚替换了本地旧连接）必须放行。
func TestRejectAllowsSameDeviceReconnect(t *testing.T) {
	_, reg := newRegistry(t)
	ctx := context.Background()
	// 两个设备先在线（limit=0 预置）。
	register(t, reg, "u1", "d1", info("gw-1", 1, 100), "mobile", 0, route.ModeKick)
	register(t, reg, "u1", "d2", info("gw-1", 2, 200), "mobile", 0, route.ModeKick)

	// 配置改成 reject + limit=1 后，d1 重连：Redis 里有旧字段 → 放行。
	res, err := reg.Register(ctx, route.RegisterInput{
		UID: "u1", DeviceID: "d1", Info: info("gw-1", 10, 300),
		Class: "mobile", Limit: 1, Mode: route.ModeReject, TTL: time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Rejected {
		t.Fatal("同设备重连不应被 reject")
	}

	// Redis 里旧字段丢失（注册时 Redis 故障）但本网关替换了本地旧连接：
	// ReplacingExisting 让脚本仍按重连处理。
	register(t, reg, "u1", "d3", info("gw-1", 3, 400), "mobile", 0, route.ModeKick)
	res, err = reg.Register(ctx, route.RegisterInput{
		UID: "u1", DeviceID: "d3", Info: info("gw-1", 30, 500),
		Class: "mobile", Limit: 1, Mode: route.ModeReject,
		ReplacingExisting: true, TTL: time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	if res.Rejected {
		t.Fatal("本地已替换旧连接时不应 reject")
	}

	// 真正的新设备仍然被拒。
	res, err = reg.Register(ctx, route.RegisterInput{
		UID: "u1", DeviceID: "d9", Info: info("gw-1", 90, 900),
		Class: "mobile", Limit: 1, Mode: route.ModeReject, TTL: time.Minute,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !res.Rejected {
		t.Fatal("新设备超限应被 reject")
	}
}

// 本地替换了旧连接但 Redis 路由丢失时，reject 模式也不能把新连接拒掉
// （否则旧连接已被摘除、新连接又失败，会留下僵尸连接）。
func TestManagerRejectLocalReplacement(t *testing.T) {
	mr, reg := newRegistry(t)
	ctx := context.Background()
	provider := &fakeProvider{}
	provider.set(testConfig("kick", map[string]int{"mobile": 2}))
	m, _ := newManager(t, reg, provider, route.ManagerOptions{})

	c1 := newStub("u1", "d1", int32(commonv1.Platform_PLATFORM_IOS))
	c2 := newStub("u1", "d2", int32(commonv1.Platform_PLATFORM_ANDROID))
	if err := m.Register(ctx, c1); err != nil {
		t.Fatal(err)
	}
	if err := m.Register(ctx, c2); err != nil {
		t.Fatal(err)
	}

	// 模拟 d1 的路由字段丢失（例如旧连接注册时 Redis 故障）。
	mr.HDel(route.KeyPrefix+"u1", "d1")
	provider.set(testConfig("reject", map[string]int{"mobile": 1}))

	c3 := newStub("u1", "d1", int32(commonv1.Platform_PLATFORM_IOS))
	if err := m.Register(ctx, c3); err != nil {
		t.Fatalf("同设备本地替换不应被 reject: %v", err)
	}
	if closed, code := c1.closedWith(); !closed || code != route.CloseReplaced {
		t.Errorf("旧连接应被 4005 替换, closed=%v code=%d", closed, code)
	}
}

// 同一设备并发登录：本地索引与 Redis 路由必须最终指向同一条连接。
// 没有 per-device 串行化时，Add 与 Redis 写入的交错会让两者分裂。
func TestManagerConcurrentRegister(t *testing.T) {
	_, reg := newRegistry(t)
	provider := &fakeProvider{}
	provider.set(testConfig("kick", map[string]int{"mobile": 1}))
	m, mgr := newManager(t, reg, provider, route.ManagerOptions{})
	ctx := context.Background()

	const n = 200
	var wg sync.WaitGroup
	errsCh := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c := newStub("u1", "d1", int32(commonv1.Platform_PLATFORM_IOS))
			if err := m.Register(ctx, c); err != nil {
				errsCh <- err
			}
		}()
	}
	wg.Wait()
	close(errsCh)
	for err := range errsCh {
		t.Fatalf("并发注册失败: %v", err)
	}

	conns := mgr.ByUID("u1")
	if len(conns) != 1 {
		t.Fatalf("本地索引残留 %d 条连接, want 1", len(conns))
	}
	routes, err := reg.Lookup(ctx, "u1")
	if err != nil {
		t.Fatal(err)
	}
	if len(routes) != 1 {
		t.Fatalf("Redis 路由 %d 条, want 1", len(routes))
	}
	if routes[0].ConnID != conns[0].ID() {
		t.Fatalf("路由指向 conn %d，本地索引却是 conn %d", routes[0].ConnID, conns[0].ID())
	}
}

// 验收标准：快速重连 1000 次，路由始终指向最新连接（旧连接的 OnClose
// 比对删除不会误删新路由）。
func TestManagerRapidReconnect1000RouteLatest(t *testing.T) {
	_, reg := newRegistry(t)
	provider := &fakeProvider{}
	provider.set(testConfig("kick", map[string]int{"mobile": 1}))
	m, mgr := newManager(t, reg, provider, route.ManagerOptions{})
	ctx := context.Background()

	var prev *stubConn
	for i := 0; i < 1000; i++ {
		c := newStub("u1", "d1", int32(commonv1.Platform_PLATFORM_IOS))
		if err := m.Register(ctx, c); err != nil {
			t.Fatalf("第 %d 次注册: %v", i, err)
		}
		routes, err := reg.Lookup(ctx, "u1")
		if err != nil {
			t.Fatalf("第 %d 次 Lookup: %v", i, err)
		}
		if len(routes) != 1 || routes[0].ConnID != c.ID() {
			t.Fatalf("第 %d 次路由 = %+v, want conn %d", i, routes, c.ID())
		}
		if prev != nil {
			m.OnClose(prev) // 旧连接关闭晚于新连接注册
			routes, err = reg.Lookup(ctx, "u1")
			if err != nil {
				t.Fatalf("第 %d 次 Lookup(旧连接关闭后): %v", i, err)
			}
			if len(routes) != 1 || routes[0].ConnID != c.ID() {
				t.Fatalf("第 %d 次旧连接 OnClose 后路由 = %+v, want conn %d", i, routes, c.ID())
			}
		}
		prev = c
	}
	conns := mgr.ByUID("u1")
	if len(conns) != 1 || conns[0].ID() != prev.ID() {
		t.Fatalf("最终本地索引 %d 条，want conn %d", len(conns), prev.ID())
	}
}

func TestLookupMany(t *testing.T) {
	mr, reg := newRegistry(t)
	ctx := context.Background()

	// 空列表直接返回空 map。
	empty, err := reg.LookupMany(ctx, nil)
	if err != nil || len(empty) != 0 {
		t.Fatalf("LookupMany(nil) = %v, %v", empty, err)
	}

	register(t, reg, "u1", "d1", info("gw-1", 1, 1), "mobile", 1, route.ModeKick)
	register(t, reg, "u1", "d2", info("gw-2", 2, 2), "pc", 1, route.ModeKick)
	register(t, reg, "u2", "d1", info("gw-1", 3, 3), "mobile", 1, route.ModeKick)
	mr.HSet(route.KeyPrefix+"u2", "bad", "not-json")

	got, err := reg.LookupMany(ctx, []string{"u1", "u2", "u3"})
	if err != nil {
		t.Fatalf("LookupMany: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("应返回 2 个有路由的用户, got %v", got)
	}
	if len(got["u1"]) != 2 {
		t.Fatalf("u1 路由数 = %d, want 2", len(got["u1"]))
	}
	if got["u1"][0].GW != "gw-1" || got["u1"][1].GW != "gw-2" {
		t.Errorf("u1 应按 LoginAt 排序: %+v", got["u1"])
	}
	if len(got["u2"]) != 1 || got["u2"][0].GW != "gw-1" {
		t.Errorf("u2 应跳过损坏字段并保留有效路由: %+v", got["u2"])
	}
	if _, ok := got["u3"]; ok {
		t.Error("离线用户不应出现在结果中")
	}

	// 上下文取消时返回错误。
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := reg.LookupMany(cctx, []string{"u1"}); err == nil {
		t.Error("取消的 ctx 应返回错误")
	}
}
