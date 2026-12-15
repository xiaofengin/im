package app

import (
	"context"
	"testing"

	"github.com/xiaofeng/im/server/internal/config"
)

func TestGatewayRoleBasics(t *testing.T) {
	deps := testDeps()
	r, err := NewGatewayRole(deps)
	if err != nil {
		t.Fatal(err)
	}
	if r.Name() != "gateway" {
		t.Errorf("Name = %q, want gateway", r.Name())
	}
	fr, ok := r.(fatalReporter)
	if !ok || fr.Fatal() == nil {
		t.Error("gateway 角色应实现 fatalReporter 且 Fatal 非 nil")
	}
	// 未 Start 直接 Stop 应安全返回；重复 Stop 返回 nil。
	if err := r.Stop(context.Background()); err != nil {
		t.Errorf("Stop before Start: %v", err)
	}
	if err := r.Stop(context.Background()); err != nil {
		t.Errorf("重复 Stop: %v", err)
	}
	// 缺少 Auth 时 Start 返回明确错误。
	if err := r.Start(context.Background()); err == nil {
		t.Error("Auth 未初始化时 Start 应报错")
	}
}

func TestConfigProviderStaticAndStore(t *testing.T) {
	cfg := config.Default()
	p := configProvider{static: cfg}
	if p.Get() != cfg {
		t.Error("静态 provider 应返回 Cfg")
	}
}
