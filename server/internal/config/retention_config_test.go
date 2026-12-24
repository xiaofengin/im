package config

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func baseRetentionCfg() *Config {
	c := Default()
	c.MySQL.DSN = "u:p@tcp(127.0.0.1:3306)/im"
	c.JWT.PrivateKey = "a.pem"
	c.JWT.PublicKey = "b.pem"
	return c
}

func TestRetentionDefaultsAndRuleForType(t *testing.T) {
	cfg := baseRetentionCfg()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("默认配置校验失败: %v", err)
	}
	if got := cfg.Retention.RuleForType(1); got.Days != 365 || got.MaxMessages != 10000 {
		t.Fatalf("单聊默认规则错误: %+v", got)
	}
	if got := cfg.Retention.RuleForType(2); got.Days != 365 || got.MaxMessages != 50000 {
		t.Fatalf("群聊默认规则错误: %+v", got)
	}
	if got := cfg.Retention.RuleForType(4); got.Days != 90 || got.MaxMessages != 1000 {
		t.Fatalf("系统默认规则错误: %+v", got)
	}
	if got := cfg.Retention.RuleForType(3); got.Days != 365 {
		t.Fatalf("未知类型应回落全局默认 365 天: %+v", got)
	}
	if cfg.Retention.EffectiveAttachmentDays() != 365 {
		t.Fatalf("默认附件生命周期应为 365 天: %d", cfg.Retention.EffectiveAttachmentDays())
	}
}

func TestRetentionValidateBounds(t *testing.T) {
	badCases := []func(*Config){
		func(c *Config) { c.Retention.RunAt = "25:61" },
		func(c *Config) { c.Retention.BatchSize = 5001 },
		func(c *Config) { c.Retention.Single.Days = -1 },
		func(c *Config) { c.Retention.Group.MaxMessages = -1 },
		func(c *Config) { c.Retention.BatchPause = -1 },
	}
	for i, mut := range badCases {
		c := baseRetentionCfg()
		mut(c)
		if err := c.Validate(); err == nil {
			t.Fatalf("第 %d 个非法 retention 配置应被拒绝", i)
		}
	}
	// 0 = 不限制应合法
	c := baseRetentionCfg()
	c.Retention.Single.Days = 0
	c.Retention.Single.MaxMessages = 0
	if err := c.Validate(); err != nil {
		t.Fatalf("days=0 表示不限制应合法: %v", err)
	}
}

func TestRetentionHotReloadViaStore(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	write := func(days int) {
		content := `{
		  "mysql": {"dsn": "u:p@tcp(127.0.0.1:3306)/im"},
		  "jwt": {"private_key": "a.pem", "public_key": "b.pem"},
		  "retention": {"single": {"days": ` + itoa(days) + `}}
		}`
		if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(7)
	s, err := LoadStore(path, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got := s.Get().Retention.RuleForType(1).Days; got != 7 {
		t.Fatalf("覆盖后单聊保留天数 = %d, 期望 7", got)
	}
	if got := s.Get().Retention.RuleForType(2).Days; got != 365 {
		t.Fatalf("未覆盖的群聊应保留全局默认 365 天: %d", got)
	}
	var notified atomic.Int32
	s.OnChange(func(_, _ *Config) { notified.Add(1) })
	write(14)
	if err := s.Reload(); err != nil {
		t.Fatal(err)
	}
	if got := s.Get().Retention.RuleForType(1).Days; got != 14 {
		t.Fatalf("热更新后单聊保留天数 = %d, 期望 14", got)
	}
	if notified.Load() == 0 {
		t.Fatal("热更新应触发 OnChange 通知")
	}
}
