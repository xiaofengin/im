package channeltype_test

import (
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/logic/channeltype"
)

// staticProvider 返回固定的配置指针，用于不涉及热更新的测试。
type staticProvider struct{ cfg *config.Config }

func (p staticProvider) Get() *config.Config { return p.cfg }

// swapProvider 允许测试在并发场景下原子替换配置快照。
type swapProvider struct{ ptr atomic.Pointer[config.Config] }

func newSwapProvider(cfg *config.Config) *swapProvider {
	p := &swapProvider{}
	p.ptr.Store(cfg)
	return p
}

func (p *swapProvider) Get() *config.Config { return p.ptr.Load() }
func (p *swapProvider) Set(cfg *config.Config) {
	p.ptr.Store(cfg)
}

func validConfig() *config.Config {
	cfg := config.Default()
	cfg.MySQL.DSN = "u:p@tcp(127.0.0.1:3306)/im"
	cfg.JWT.PrivateKey = "a.pem"
	cfg.JWT.PublicKey = "b.pem"
	return cfg
}

func mustNew(t *testing.T, p channeltype.Provider) *channeltype.Registry {
	t.Helper()
	r, err := channeltype.New(p, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return r
}

func TestBuiltinTypes(t *testing.T) {
	r := mustNew(t, staticProvider{cfg: validConfig()})

	want := []struct {
		name     string
		conv     channelv1.ConvType
		prefix   string
		max      int
		userSend bool
		read     bool
	}{
		{channeltype.Messaging, channelv1.ConvType_CONV_TYPE_SINGLE, "s:", 0, true, true},
		{channeltype.Group, channelv1.ConvType_CONV_TYPE_GROUP, "g:", 500, true, true},
		{channeltype.System, channelv1.ConvType_CONV_TYPE_SYSTEM, "n:", 0, false, false},
	}
	all := r.All()
	if len(all) != len(want) {
		t.Fatalf("All() 长度 = %d, want %d", len(all), len(want))
	}
	for i, w := range want {
		got := all[i]
		if got.Name != w.name {
			t.Errorf("All()[%d].Name = %q, want %q", i, got.Name, w.name)
		}
		if got.ConvType != w.conv {
			t.Errorf("%s.ConvType = %v, want %v", w.name, got.ConvType, w.conv)
		}
		if got.CIDPrefix != w.prefix {
			t.Errorf("%s.CIDPrefix = %q, want %q", w.name, got.CIDPrefix, w.prefix)
		}
		if got.Enabled != true {
			t.Errorf("%s.Enabled = false, want true", w.name)
		}
		if got.MaxMembers != w.max {
			t.Errorf("%s.MaxMembers = %d, want %d", w.name, got.MaxMembers, w.max)
		}
		wantThreshold := uint32(1000)
		if w.name == channeltype.Group {
			wantThreshold = 500
		}
		if got.FullPushThreshold != wantThreshold {
			t.Errorf("%s.FullPushThreshold = %d, want %d", w.name, got.FullPushThreshold, wantThreshold)
		}
		if got.AllowUserSend != w.userSend {
			t.Errorf("%s.AllowUserSend = %v, want %v", w.name, got.AllowUserSend, w.userSend)
		}
		if got.ReadReceipts != w.read {
			t.Errorf("%s.ReadReceipts = %v, want %v", w.name, got.ReadReceipts, w.read)
		}

		byName, ok := r.Get(w.name)
		if !ok || byName != got {
			t.Errorf("Get(%q) = %+v, %v; want %+v", w.name, byName, ok, got)
		}
		byConv, ok := r.ByConvType(w.conv)
		if !ok || byConv != got {
			t.Errorf("ByConvType(%v) = %+v, %v; want %+v", w.conv, byConv, ok, got)
		}
	}

	if _, ok := r.Get("unknown"); ok {
		t.Error("未知类型 Get 应返回 false")
	}
	for _, ct := range []channelv1.ConvType{
		channelv1.ConvType_CONV_TYPE_UNSPECIFIED,
		channelv1.ConvType_CONV_TYPE_LIVE,
		channelv1.ConvType(99),
	} {
		if _, ok := r.ByConvType(ct); ok {
			t.Errorf("未内置的 ConvType %v 应返回 false", ct)
		}
	}

	// All 返回副本：修改切片不应影响内部状态。
	all[0].Name = "hacked"
	if got, _ := r.Get(channeltype.Messaging); got.Name != channeltype.Messaging {
		t.Errorf("修改 All() 返回值污染了内部类型表: %+v", got)
	}

	names := r.Snapshot().Names()
	wantNames := []string{channeltype.Messaging, channeltype.Group, channeltype.System}
	if len(names) != len(wantNames) {
		t.Fatalf("Names() = %v", names)
	}
	for i := range names {
		if names[i] != wantNames[i] {
			t.Errorf("Names()[%d] = %q, want %q", i, names[i], wantNames[i])
		}
	}
}

func TestNilSnapshotSafe(t *testing.T) {
	var s *channeltype.Snapshot
	if _, ok := s.Get("group"); ok {
		t.Error("nil Snapshot.Get 应返回 false")
	}
	if _, ok := s.ByConvType(channelv1.ConvType_CONV_TYPE_GROUP); ok {
		t.Error("nil Snapshot.ByConvType 应返回 false")
	}
	if s.All() != nil {
		t.Error("nil Snapshot.All 应返回 nil")
	}
	if s.Names() != nil {
		t.Error("nil Snapshot.Names 应返回 nil")
	}
}

func TestNewValidation(t *testing.T) {
	if _, err := channeltype.New(nil, nil); err == nil {
		t.Error("nil Provider 应失败")
	}

	cfg := validConfig()
	if _, err := channeltype.New(staticProvider{cfg: nil}, nil); err == nil {
		t.Error("Provider 返回 nil 配置应失败")
	}

	cfg.ChannelTypes.Group.MaxMembers = -1
	if _, err := channeltype.New(staticProvider{cfg: cfg}, nil); err == nil {
		t.Error("max_members 为负数应失败")
	}
}

// 配置文件只写部分字段时，其余字段保留默认值（与全局配置加载语义一致）。
func TestPartialConfigOverride(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
	  "mysql": {"dsn": "u:p@tcp(127.0.0.1:3306)/im"},
	  "jwt": {"private_key": "a.pem", "public_key": "b.pem"},
	  "channel_types": {
	    "group": {"max_members": 200, "full_push_threshold": 150},
	    "system": {"allow_user_send": true}
	  }
	}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.ChannelTypes.Group.MaxMembers != 200 || cfg.ChannelTypes.Group.FullPushThreshold != 150 {
		t.Errorf("group 覆盖值未生效: %+v", cfg.ChannelTypes.Group)
	}
	if !cfg.ChannelTypes.Group.Enabled || !cfg.ChannelTypes.Group.AllowUserSend || !cfg.ChannelTypes.Group.ReadReceipts {
		t.Errorf("group 未给出的字段应保留默认值: %+v", cfg.ChannelTypes.Group)
	}
	if !cfg.ChannelTypes.System.AllowUserSend {
		t.Error("system.allow_user_send 应被覆盖为 true")
	}
	if cfg.ChannelTypes.System.ReadReceipts {
		t.Error("system.read_receipts 未给出时应保留默认 false")
	}
	if !cfg.ChannelTypes.Messaging.Enabled || cfg.ChannelTypes.Messaging.FullPushThreshold != 1000 {
		t.Errorf("messaging 未给出时应保留默认值: %+v", cfg.ChannelTypes.Messaging)
	}
}

func TestConfigValidationRejectsNegativeMaxMembers(t *testing.T) {
	cases := []struct {
		name   string
		mutate func(*config.ChannelTypesConfig)
	}{
		{"messaging", func(c *config.ChannelTypesConfig) { c.Messaging.MaxMembers = -1 }},
		{"group", func(c *config.ChannelTypesConfig) { c.Group.MaxMembers = -1 }},
		{"system", func(c *config.ChannelTypesConfig) { c.System.MaxMembers = -1 }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := validConfig()
			tc.mutate(&cfg.ChannelTypes)
			if err := cfg.Validate(); err == nil {
				t.Fatal("负数 max_members 应被 Validate 拒绝")
			}
		})
	}
	if err := validConfig().Validate(); err != nil {
		t.Fatalf("默认配置应合法: %v", err)
	}
}

// config.Store 热加载后，Registry 不需要显式 Reload 也能在下次读取看到新值；
// 配置未变化时复用缓存的 Snapshot。
func TestHotReloadWithConfigStore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	write := func(groupMax int, groupEnabled bool) {
		t.Helper()
		content := `{
		  "mysql": {"dsn": "u:p@tcp(127.0.0.1:3306)/im"},
		  "jwt": {"private_key": "a.pem", "public_key": "b.pem"},
		  "channel_types": {
		    "group": {"enabled": ` + boolLit(groupEnabled) + `, "max_members": ` + itoa(groupMax) + `}
		  }
		}`
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(300, true)

	store, err := config.LoadStore(path, nil)
	if err != nil {
		t.Fatalf("LoadStore: %v", err)
	}
	defer store.Close()

	r, err := channeltype.New(store, nil)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	snap1 := r.Snapshot()
	if g, _ := r.Get(channeltype.Group); g.MaxMembers != 300 || !g.Enabled {
		t.Fatalf("初始 group = %+v", g)
	}
	// 配置指针未变化时返回同一份缓存快照。
	if r.Snapshot() != snap1 {
		t.Error("配置未变化时应复用缓存的 Snapshot")
	}

	// 合法改动：Reload config.Store（热加载路径最终也是原子替换指针）。
	write(800, false)
	if err := store.Reload(); err != nil {
		t.Fatalf("store.Reload: %v", err)
	}
	g, ok := r.Get(channeltype.Group)
	if !ok {
		t.Fatal("group 应存在")
	}
	if g.MaxMembers != 800 || g.Enabled {
		t.Errorf("热更新后 group = %+v, want max=800 enabled=false", g)
	}
	if g.FullPushThreshold != 500 || !g.AllowUserSend {
		t.Errorf("热更新未涉及的字段应沿用上次值: %+v", g)
	}
	if r.Snapshot() == snap1 {
		t.Error("配置指针变化后应生成新的 Snapshot")
	}

	// 非法改动被 config.Store 的 Validate 拒绝，当前配置与快照都不变。
	write(-5, true)
	if err := store.Reload(); err == nil {
		t.Fatal("非法配置的 Reload 应失败")
	}
	if g, _ := r.Get(channeltype.Group); g.MaxMembers != 800 || g.Enabled {
		t.Errorf("非法更新后应保留旧配置: %+v", g)
	}
}

// 自定义 Provider 返回非法配置时保留上一次生效的快照，不把坏配置暴露给调用方；
// Reload 显式返回错误。
func TestInvalidReloadKeepsLastSnapshot(t *testing.T) {
	valid := validConfig()
	valid.ChannelTypes.Group.MaxMembers = 123
	p := newSwapProvider(valid)
	r := mustNew(t, p)

	bad := validConfig()
	bad.ChannelTypes.Group.MaxMembers = -7
	p.Set(bad)

	if g, ok := r.Get(channeltype.Group); !ok || g.MaxMembers != 123 {
		t.Fatalf("非法配置下应保留旧快照, got %+v ok=%v", g, ok)
	}
	// 同一非法指针再次读取不会改变结果。
	if g, _ := r.Get(channeltype.Group); g.MaxMembers != 123 {
		t.Errorf("再次读取后退化: %+v", g)
	}
	if err := r.Reload(); err == nil {
		t.Error("Reload 遇到非法配置应返回错误")
	}
	if g, _ := r.Get(channeltype.Group); g.MaxMembers != 123 {
		t.Errorf("失败的 Reload 不应改变旧快照: %+v", g)
	}

	// Provider 返回 nil 配置同样保留旧快照。
	p.Set(nil)
	if g, _ := r.Get(channeltype.Group); g.MaxMembers != 123 {
		t.Errorf("nil 配置下应保留旧快照: %+v", g)
	}

	// 恢复合法配置后（指针必须不同）生效。
	good := validConfig()
	good.ChannelTypes.Group.MaxMembers = 456
	p.Set(good)
	if g, _ := r.Get(channeltype.Group); g.MaxMembers != 456 {
		t.Errorf("恢复合法配置后应生效, got %+v", g)
	}
	if err := r.Reload(); err != nil {
		t.Fatalf("合法配置 Reload: %v", err)
	}
}

func TestConcurrentReadAndHotReload(t *testing.T) {
	cfgA := validConfig()
	cfgA.ChannelTypes.Group.MaxMembers = 100
	cfgB := validConfig()
	cfgB.ChannelTypes.Group.MaxMembers = 200

	p := newSwapProvider(cfgA)
	r := mustNew(t, p)

	var wg sync.WaitGroup
	stop := make(chan struct{})
	for range 8 {
		wg.Go(func() {
			for {
				select {
				case <-stop:
					return
				default:
				}
				g, ok := r.Get(channeltype.Group)
				if !ok || (g.MaxMembers != 100 && g.MaxMembers != 200) {
					t.Errorf("并发读取到非法值: %+v ok=%v", g, ok)
					return
				}
				byConv, ok := r.ByConvType(channelv1.ConvType_CONV_TYPE_GROUP)
				if !ok || byConv.Name != channeltype.Group {
					t.Errorf("按 ConvType 反查失败: %+v ok=%v", byConv, ok)
					return
				}
				all := r.All()
				if len(all) != 3 || all[1].Name != channeltype.Group {
					t.Errorf("All(): %+v", all)
					return
				}
				if snap := r.Snapshot(); snap == nil {
					t.Error("Snapshot 为 nil")
					return
				}
			}
		})
	}

	for i := range 200 {
		if i%2 == 0 {
			p.Set(cfgB)
		} else {
			p.Set(cfgA)
		}
		if err := r.Reload(); err != nil {
			t.Errorf("Reload: %v", err)
		}
	}
	close(stop)
	wg.Wait()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [24]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func boolLit(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
