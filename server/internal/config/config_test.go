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
