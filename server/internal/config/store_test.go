package config

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func validDefaults() *Config {
	cfg := Default()
	cfg.MySQL.DSN = "u:p@tcp(127.0.0.1:3306)/im"
	cfg.JWT.PrivateKey = "a.pem"
	cfg.JWT.PublicKey = "b.pem"
	return cfg
}

func TestLoadStoreFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
	  "server": {"name": "store-test"},
	  "mysql": {"dsn": "u:p@tcp(127.0.0.1:3306)/im"},
	  "jwt": {"private_key": "a.pem", "public_key": "b.pem"}
	}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}

	s, err := LoadStore(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	cfg := s.Get()
	if cfg.Server.Name != "store-test" {
		t.Errorf("server.name = %q", cfg.Server.Name)
	}
	// 未出现的字段保留默认值。
	if cfg.Observability.Metrics.Addr != ":9090" {
		t.Errorf("metrics.addr = %q, want 默认 :9090", cfg.Observability.Metrics.Addr)
	}
}

func TestLoadStoreStaticWithoutPath(t *testing.T) {
	// path 为空且必填项缺失时应与 Load("") 一样报错。
	if _, err := LoadStore("", nil); err == nil {
		t.Fatal("静态模式缺少必填项应报错")
	}

	t.Setenv("IM_MYSQL_DSN", "u:p@tcp(127.0.0.1:3306)/im")
	t.Setenv("IM_JWT_PRIVATE_KEY", "a.pem")
	t.Setenv("IM_JWT_PUBLIC_KEY", "b.pem")
	s, err := LoadStore("", nil)
	if err != nil {
		t.Fatal(err)
	}
	if s.Get().MySQL.DSN != "u:p@tcp(127.0.0.1:3306)/im" {
		t.Errorf("静态模式未应用环境变量: %q", s.Get().MySQL.DSN)
	}
	// 静态 Store 的方法不应 panic。
	s.OnChange(func(_, _ *Config) { t.Error("静态 Store 不应触发回调") })
	if err := s.Watch(t.Context()); err != nil {
		t.Errorf("静态 Watch: %v", err)
	}
	if err := s.Reload(); err != nil {
		t.Errorf("静态 Reload: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Errorf("静态 Close: %v", err)
	}
}

// 热更新：文件变化 → 新配置生效；非法内容 → 保留旧值。
func TestLoadStoreHotReload(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	write := func(conns int) {
		t.Helper()
		content := `{
		  "mysql": {"dsn": "u:p@tcp(127.0.0.1:3306)/im"},
		  "jwt": {"private_key": "a.pem", "public_key": "b.pem"},
		  "multi_device": {"limits": {"web": ` + itoa(conns) + `}}
		}`
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(3)

	s, err := LoadStore(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got := s.Get().MultiDevice.Limits["web"]; got != 3 {
		t.Fatalf("初始 web = %d, want 3", got)
	}

	// 合法更新生效。
	var seen atomic.Int64
	s.OnChange(func(_, next *Config) { seen.Store(int64(next.MultiDevice.Limits["web"])) })
	write(8)
	if err := s.Reload(); err != nil {
		t.Fatal(err)
	}
	if got := s.Get().MultiDevice.Limits["web"]; got != 8 {
		t.Errorf("热更新后 web = %d, want 8", got)
	}
	if got := seen.Load(); got != 8 {
		t.Errorf("回调收到 web = %d, want 8", got)
	}

	// 非法更新（tracing.ratio 越界 → 校验失败）保留旧值。
	// 注意：从文件中删掉某个字段会继承上一次加载的值而不是内置默认值，
	// 所以这里用非法值而不是缺字段来触发校验失败。
	if err := os.WriteFile(path, []byte(`{"observability": {"tracing": {"ratio": 2}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := s.Reload(); err == nil {
		t.Fatal("非法配置应使 Reload 失败")
	}
	if got := s.Get().MultiDevice.Limits["web"]; got != 8 {
		t.Errorf("校验失败后 web = %d, want 保留 8", got)
	}
}

// 环境变量在每次热加载后覆盖文件值。
func TestLoadStoreEnvBeatsFileOnReload(t *testing.T) {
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

	s, err := LoadStore(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if s.Get().MySQL.DSN != "from-env" {
		t.Fatalf("初始 dsn = %q, want from-env", s.Get().MySQL.DSN)
	}

	if err := s.Reload(); err != nil {
		t.Fatal(err)
	}
	if s.Get().MySQL.DSN != "from-env" {
		t.Errorf("Reload 后 dsn = %q, want from-env", s.Get().MySQL.DSN)
	}
}

// 默认值完整合法（与 TestDefaultIsValid 互补，覆盖新增的可观测性段）。
func TestObservabilityDefaults(t *testing.T) {
	cfg := validDefaults()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("默认可观测性配置应合法: %v", err)
	}

	cfg.Observability.Metrics.Enabled = true
	cfg.Observability.Metrics.Addr = ""
	if err := cfg.Validate(); err == nil {
		t.Error("启用 metrics 但 addr 为空应报错")
	}

	cfg = validDefaults()
	cfg.Observability.Tracing.Enabled = true
	cfg.Observability.Tracing.Endpoint = ""
	if err := cfg.Validate(); err == nil {
		t.Error("启用 tracing 但 endpoint 为空应报错")
	}

	cfg = validDefaults()
	cfg.Observability.Tracing.Ratio = 1.5
	if err := cfg.Validate(); err == nil {
		t.Error("ratio > 1 应报错")
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var buf [20]byte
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

// splitCSV 处理多余空格与空段。
func TestSplitCSV(t *testing.T) {
	t.Setenv("IM_KAFKA_BROKERS", "a:9092, b:9092,,c:9092, ")
	t.Setenv("IM_JWT_PRIVATE_KEY", "a.pem")
	t.Setenv("IM_JWT_PUBLIC_KEY", "b.pem")
	t.Setenv("IM_MYSQL_DSN", "u:p@tcp(h)/im")

	cfg, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"a:9092", "b:9092", "c:9092"}
	if len(cfg.Kafka.Brokers) != len(want) {
		t.Fatalf("brokers = %v, want %v", cfg.Kafka.Brokers, want)
	}
	for i, b := range want {
		if cfg.Kafka.Brokers[i] != b {
			t.Errorf("brokers[%d] = %q, want %q", i, cfg.Kafka.Brokers[i], b)
		}
	}
}

// Kafka/Etcd 的 CSV 环境变量覆盖在热加载路径上同样生效。
func TestLoadStoreCSVEnv(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	content := `{
	  "mysql": {"dsn": "u:p@tcp(127.0.0.1:3306)/im"},
	  "jwt": {"private_key": "a.pem", "public_key": "b.pem"}
	}`
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("IM_ETCD_ENDPOINTS", "e1:2379,e2:2379")

	s, err := LoadStore(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got := len(s.Get().Etcd.Endpoints); got != 2 {
		t.Errorf("etcd endpoints = %v", s.Get().Etcd.Endpoints)
	}
}
