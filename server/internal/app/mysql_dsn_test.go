package app

import (
	"strings"
	"testing"

	"github.com/xiaofeng/im/server/internal/config"
)

func TestBuildMySQLDSNInterpolateAndPoolDefaults(t *testing.T) {
	cfg := config.Default()
	if cfg.MySQL.MaxOpenConns != 200 || cfg.MySQL.MaxIdleConns != 50 {
		t.Fatalf("调优后连接池默认值应为 200/50，实际 %+v", cfg.MySQL)
	}
	c := config.MySQLConfig{DSN: "u:p@tcp(127.0.0.1:3306)/im?charset=utf8mb4", InterpolateParams: true}
	dsn := buildMySQLDSN(c)
	if !strings.Contains(dsn, "interpolateParams=true") || !strings.Contains(dsn, "charset=utf8mb4") {
		t.Fatalf("开启 InterpolateParams 后 DSN 异常: %s", dsn)
	}
	// 已有 interpolateParams 参数不重复添加
	c2 := config.MySQLConfig{DSN: dsn, InterpolateParams: true}
	if strings.Count(buildMySQLDSN(c2), "interpolateParams=") != 1 {
		t.Fatal("已包含 interpolateParams 时不应重复追加")
	}
	// 未开启时不修改
	c3 := config.MySQLConfig{DSN: "u:p@tcp(h:3306)/db", InterpolateParams: false}
	if buildMySQLDSN(c3) != c3.DSN {
		t.Fatal("未开启时不应修改 DSN")
	}
}
