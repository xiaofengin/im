package config

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDefaultIsValid(t *testing.T) {
	cfg := Default()
	cfg.MySQL.DSN = "u:p@tcp(127.0.0.1:3306)/im"
	cfg.JWT.PrivateKey = "priv.pem"
	cfg.JWT.PublicKey = "pub.pem"
	if err := cfg.Validate(); err != nil {
		t.Fatalf("默认配置应该合法: %v", err)
	}
}

func TestLoadDefaultsOnly(t *testing.T) {
	// 不传配置文件时，只做校验；默认值缺少 DSN 和 JWT，应该报错。
	_, err := Load("")
	if err == nil {
		t.Fatal("缺少必填项时 Load 应该失败")
	}
}

func TestLoadFileOverridesDefaults(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
	  "server": {"name": "test-im", "shutdown_timeout": "10s"},
	  "mysql": {"dsn": "u:p@tcp(127.0.0.1:3306)/im"},
	  "jwt": {"private_key": "a.pem", "public_key": "b.pem"},
	  "retention": {"single": {"days": 30, "max_messages": 100}}
	}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}

	if cfg.Server.Name != "test-im" {
		t.Errorf("server.name = %q, want test-im", cfg.Server.Name)
	}
	if got := cfg.Server.ShutdownTimeout.Std(); got != 10*time.Second {
		t.Errorf("shutdown_timeout = %v, want 10s", got)
	}
	// 未在文件中出现的字段应保留默认值。
	if got := cfg.Server.RoleStopTimeout.Std(); got != 30*time.Second {
		t.Errorf("role_stop_timeout 应保留默认 30s, got %v", got)
	}
	if cfg.Retention.Single.Days != 30 || cfg.Retention.Single.MaxMessages != 100 {
		t.Errorf("retention.single = %+v", cfg.Retention.Single)
	}
	// 其他保留规则保留默认值。
	if cfg.Retention.Group.Days != 365 {
		t.Errorf("retention.group.days 应保留默认 365, got %d", cfg.Retention.Group.Days)
	}
}

func TestLoadRejectsInvalidDuration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bad.json")
	if err := os.WriteFile(path, []byte(`{"server":{"shutdown_timeout":"abc"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := Load(path); err == nil {
		t.Fatal("非法时长应导致解析失败")
	}
}

func TestEnvOverridesFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
	  "mysql": {"dsn": "from-file"},
	  "jwt": {"private_key": "a.pem", "public_key": "b.pem"}
	}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	t.Setenv("IM_MYSQL_DSN", "from-env")
	t.Setenv("IM_LOG_LEVEL", "debug")

	cfg, err := Load(path)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.MySQL.DSN != "from-env" {
		t.Errorf("mysql.dsn = %q, want from-env", cfg.MySQL.DSN)
	}
	if cfg.Log.Level != "debug" {
		t.Errorf("log.level = %q, want debug", cfg.Log.Level)
	}
}

func TestDurationRoundTrip(t *testing.T) {
	var d Duration
	if err := d.UnmarshalJSON([]byte(`"90s"`)); err != nil {
		t.Fatal(err)
	}
	if d.Std() != 90*time.Second {
		t.Fatalf("got %v", d.Std())
	}

	if err := d.UnmarshalJSON([]byte(`1500000000`)); err != nil {
		t.Fatal(err)
	}
	if d.Std() != 1500*time.Millisecond {
		t.Fatalf("数字应按纳秒解释, got %v", d.Std())
	}
}

func TestSnowflakeConfigValidation(t *testing.T) {
	base := func() *Config {
		cfg := Default()
		cfg.MySQL.DSN = "u:p@tcp(127.0.0.1:3306)/im"
		cfg.JWT.PrivateKey = "a.pem"
		cfg.JWT.PublicKey = "b.pem"
		return cfg
	}

	if got := Default().Snowflake.NodeID; got != -1 {
		t.Errorf("默认 node_id = %d, want -1（从 etcd 自动分配）", got)
	}

	cases := []struct {
		name    string
		nodeID  int64
		ttl     Duration
		wantErr bool
	}{
		{"自动分配", -1, Duration(30 * time.Second), false},
		{"固定节点号下界", 0, Duration(30 * time.Second), false},
		{"固定节点号上界", 1023, Duration(30 * time.Second), false},
		{"节点号过小", -2, Duration(30 * time.Second), true},
		{"节点号过大", 1024, Duration(30 * time.Second), true},
		{"租约为零", 1, 0, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base()
			cfg.Snowflake.NodeID = tc.nodeID
			cfg.Snowflake.EtcdLeaseTTL = tc.ttl
			err := cfg.Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

// 多端策略与路由 TTL 的默认值与校验。
func TestMultiDeviceAndRouteValidation(t *testing.T) {
	base := func() *Config {
		cfg := Default()
		cfg.MySQL.DSN = "u:p@tcp(127.0.0.1:3306)/im"
		cfg.JWT.PrivateKey = "a.pem"
		cfg.JWT.PublicKey = "b.pem"
		return cfg
	}

	cfg := base()
	if cfg.MultiDevice.Mode != "kick" {
		t.Errorf("默认 mode = %q, want kick", cfg.MultiDevice.Mode)
	}
	if got := cfg.MultiDevice.Limits["mobile"]; got != 1 {
		t.Errorf("默认 mobile 上限 = %d, want 1", got)
	}
	if got := cfg.MultiDevice.Limits["web"]; got != 3 {
		t.Errorf("默认 web 上限 = %d, want 3", got)
	}
	if cfg.MultiDevice.PlatformClass["1"] != "mobile" {
		t.Errorf("platform 1 应映射到 mobile, got %q", cfg.MultiDevice.PlatformClass["1"])
	}
	if cfg.Gateway.RouteTTL.Std() != 180*time.Second {
		t.Errorf("默认 route_ttl = %v", cfg.Gateway.RouteTTL.Std())
	}

	cases := []struct {
		name    string
		mutate  func(*Config)
		wantErr bool
	}{
		{"合法 kick", func(c *Config) { c.MultiDevice.Mode = "kick" }, false},
		{"合法 reject", func(c *Config) { c.MultiDevice.Mode = "reject" }, false},
		{"空 mode 走默认", func(c *Config) { c.MultiDevice.Mode = "" }, false},
		{"非法 mode", func(c *Config) { c.MultiDevice.Mode = "queue" }, true},
		{"负数上限", func(c *Config) { c.MultiDevice.Limits["pc"] = -1 }, true},
		{"零上限表示不限制", func(c *Config) { c.MultiDevice.Limits["pc"] = 0 }, false},
		{"空端类型名", func(c *Config) { c.MultiDevice.PlatformClass["9"] = "" }, true},
		{"route_ttl 为零", func(c *Config) { c.Gateway.RouteTTL = 0 }, true},
		{"续期周期为零", func(c *Config) { c.Gateway.RouteRenewInterval = 0 }, true},
		{"续期周期不小于 TTL", func(c *Config) { c.Gateway.RouteRenewInterval = c.Gateway.RouteTTL }, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := base()
			tc.mutate(c)
			err := c.Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

// 握手准入配置的默认值与校验。
func TestAdmitConfigValidation(t *testing.T) {
	base := func() *Config {
		cfg := Default()
		cfg.MySQL.DSN = "u:p@tcp(127.0.0.1:3306)/im"
		cfg.JWT.PrivateKey = "a.pem"
		cfg.JWT.PublicKey = "b.pem"
		return cfg
	}
	a := base().Gateway.Admit
	if a.HandshakeRate != 2000 || a.HandshakeBurst != 2000 {
		t.Errorf("默认握手限流 = %v/%d, want 2000/2000", a.HandshakeRate, a.HandshakeBurst)
	}
	if a.RetryAfterMinSec != 1 || a.RetryAfterMaxSec != 10 {
		t.Errorf("默认 retry_after 区间 = [%d,%d], want [1,10]", a.RetryAfterMinSec, a.RetryAfterMaxSec)
	}

	cases := []struct {
		name    string
		mutate  func(*AdmitConfig)
		wantErr bool
	}{
		{"合法", func(*AdmitConfig) {}, false},
		{"速率过小", func(a *AdmitConfig) { a.HandshakeRate = 0 }, true},
		{"容量为零", func(a *AdmitConfig) { a.HandshakeBurst = 0 }, true},
		{"retry 下界为零", func(a *AdmitConfig) { a.RetryAfterMinSec = 0 }, true},
		{"retry 上界小于下界", func(a *AdmitConfig) { a.RetryAfterMaxSec = a.RetryAfterMinSec - 1 }, true},
		{"retry 上下界相等", func(a *AdmitConfig) { a.RetryAfterMaxSec = a.RetryAfterMinSec }, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base()
			tc.mutate(&cfg.Gateway.Admit)
			err := cfg.Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

// 单连接防护配置的默认值与校验。
func TestGatewayLimitsConfigValidation(t *testing.T) {
	base := func() *Config {
		cfg := Default()
		cfg.MySQL.DSN = "u:p@tcp(127.0.0.1:3306)/im"
		cfg.JWT.PrivateKey = "a.pem"
		cfg.JWT.PublicKey = "b.pem"
		return cfg
	}
	l := base().Gateway.Limits
	if l.FrameRate != 50 || l.FrameBurst != 50 || l.FrameRejectLimit != 20 {
		t.Errorf("默认限流 = rate %v burst %d reject %d, want 50/50/20", l.FrameRate, l.FrameBurst, l.FrameRejectLimit)
	}
	if l.MaxFrameBytes != 64<<10 || l.SendQueueSize != 256 || l.WriteTimeout.Std() != 10*time.Second {
		t.Errorf("默认帧/队列/写超时 = %d/%d/%v", l.MaxFrameBytes, l.SendQueueSize, l.WriteTimeout.Std())
	}

	cases := []struct {
		name    string
		mutate  func(*GatewayLimitsConfig)
		wantErr bool
	}{
		{"合法", func(*GatewayLimitsConfig) {}, false},
		{"帧速率为零", func(l *GatewayLimitsConfig) { l.FrameRate = 0 }, true},
		{"突发为零", func(l *GatewayLimitsConfig) { l.FrameBurst = 0 }, true},
		{"拒绝阈值为零", func(l *GatewayLimitsConfig) { l.FrameRejectLimit = 0 }, true},
		{"帧上限为零", func(l *GatewayLimitsConfig) { l.MaxFrameBytes = 0 }, true},
		{"队列为零", func(l *GatewayLimitsConfig) { l.SendQueueSize = 0 }, true},
		{"写超时为零", func(l *GatewayLimitsConfig) { l.WriteTimeout = 0 }, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base()
			tc.mutate(&cfg.Gateway.Limits)
			err := cfg.Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

// 上行转发配置的默认值与校验。
func TestUplinkConfigValidation(t *testing.T) {
	base := func() *Config {
		cfg := Default()
		cfg.MySQL.DSN = "u:p@tcp(127.0.0.1:3306)/im"
		cfg.JWT.PrivateKey = "a.pem"
		cfg.JWT.PublicKey = "b.pem"
		return cfg
	}
	u := base().Gateway.Uplink
	if u.QueueSize != 1024 || u.DrainTimeout.Std() != 5*time.Second {
		t.Errorf("默认 uplink = %d/%v, want 1024/5s", u.QueueSize, u.DrainTimeout.Std())
	}
	for _, tc := range []struct {
		name    string
		mutate  func(*UplinkConfig)
		wantErr bool
	}{
		{"合法", func(*UplinkConfig) {}, false},
		{"队列为零", func(u *UplinkConfig) { u.QueueSize = 0 }, true},
		{"排空超时为零", func(u *UplinkConfig) { u.DrainTimeout = 0 }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base()
			tc.mutate(&cfg.Gateway.Uplink)
			err := cfg.Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

// ClassOf：platform 数值 → 配置中的端类型。
func TestMultiDeviceClassOf(t *testing.T) {
	m := Default().MultiDevice
	if got := m.ClassOf(1); got != "mobile" {
		t.Errorf("iOS ClassOf = %q, want mobile", got)
	}
	if got := m.ClassOf(4); got != "pc" {
		t.Errorf("Windows ClassOf = %q, want pc", got)
	}
	if got := m.ClassOf(7); got != "web" {
		t.Errorf("Web ClassOf = %q, want web", got)
	}
	if got := m.ClassOf(99); got != "" {
		t.Errorf("未配置 platform ClassOf = %q, want 空", got)
	}
}

// etcd 服务注册租约配置的默认值与校验。
func TestEtcdRegisterTTLValidation(t *testing.T) {
	base := func() *Config {
		cfg := Default()
		cfg.MySQL.DSN = "u:p@tcp(127.0.0.1:3306)/im"
		cfg.JWT.PrivateKey = "a.pem"
		cfg.JWT.PublicKey = "b.pem"
		return cfg
	}
	if got := base().Etcd.RegisterTTL.Std(); got != 30*time.Second {
		t.Errorf("默认 etcd.register_ttl = %v, want 30s", got)
	}
	cfg := base()
	cfg.Etcd.RegisterTTL = 0
	if err := cfg.Validate(); err == nil {
		t.Error("register_ttl 为零应校验失败")
	}
	cfg = base()
	cfg.Etcd.RegisterTTL = Duration(10 * time.Second)
	if err := cfg.Validate(); err != nil {
		t.Errorf("register_ttl 合法时不应失败: %v", err)
	}
}

// 优雅下线配置的默认值与校验。
func TestDrainConfigValidation(t *testing.T) {
	base := func() *Config {
		cfg := Default()
		cfg.MySQL.DSN = "u:p@tcp(127.0.0.1:3306)/im"
		cfg.JWT.PrivateKey = "a.pem"
		cfg.JWT.PublicKey = "b.pem"
		return cfg
	}
	d := base().Gateway.Drain
	if d.BatchSize != 1000 || d.BatchInterval.Std() != 100*time.Millisecond ||
		d.Spread.Std() != 60*time.Second || d.WaitTimeout.Std() != 15*time.Second {
		t.Errorf("默认 drain = %+v, want 1000/100ms/60s/15s", d)
	}
	for _, tc := range []struct {
		name    string
		mutate  func(*DrainConfig)
		wantErr bool
	}{
		{"合法", func(*DrainConfig) {}, false},
		{"批次大小为零", func(d *DrainConfig) { d.BatchSize = 0 }, true},
		{"批次间隔为零", func(d *DrainConfig) { d.BatchInterval = 0 }, true},
		{"spread 为零", func(d *DrainConfig) { d.Spread = 0 }, true},
		{"等待超时为零", func(d *DrainConfig) { d.WaitTimeout = 0 }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base()
			tc.mutate(&cfg.Gateway.Drain)
			err := cfg.Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

// 网关监听地址配置的默认值与校验。
func TestGatewayListenValidation(t *testing.T) {
	base := func() *Config {
		cfg := Default()
		cfg.MySQL.DSN = "u:p@tcp(127.0.0.1:3306)/im"
		cfg.JWT.PrivateKey = "a.pem"
		cfg.JWT.PublicKey = "b.pem"
		return cfg
	}
	l := base().Gateway.Listen
	if l.WS != ":8080" || l.GRPC != ":9091" {
		t.Errorf("默认监听 = %+v, want :8080 / :9091", l)
	}
	for _, tc := range []struct {
		name    string
		mutate  func(*GatewayListenConfig)
		wantErr bool
	}{
		{"合法", func(*GatewayListenConfig) {}, false},
		{"WS 为空", func(l *GatewayListenConfig) { l.WS = "" }, true},
		{"GRPC 为空", func(l *GatewayListenConfig) { l.GRPC = "" }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base()
			tc.mutate(&cfg.Gateway.Listen)
			err := cfg.Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}

// Logic 配置的默认值与校验。
func TestLogicConfigValidation(t *testing.T) {
	base := func() *Config {
		cfg := Default()
		cfg.MySQL.DSN = "u:p@tcp(127.0.0.1:3306)/im"
		cfg.JWT.PrivateKey = "a.pem"
		cfg.JWT.PublicKey = "b.pem"
		return cfg
	}
	l := base().Logic
	if l.Listen != ":9100" || l.RequestTimeout.Std() != 10*time.Second || l.QueueSize != 256 {
		t.Errorf("默认 logic = %+v, want :9100/10s/256", l)
	}
	for _, tc := range []struct {
		name    string
		mutate  func(*LogicConfig)
		wantErr bool
	}{
		{"合法", func(*LogicConfig) {}, false},
		{"监听为空", func(l *LogicConfig) { l.Listen = "" }, true},
		{"超时为零", func(l *LogicConfig) { l.RequestTimeout = 0 }, true},
		{"队列为零", func(l *LogicConfig) { l.QueueSize = 0 }, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			cfg := base()
			tc.mutate(&cfg.Logic)
			err := cfg.Validate()
			if (err != nil) != tc.wantErr {
				t.Fatalf("Validate() err = %v, wantErr %v", err, tc.wantErr)
			}
		})
	}
}
