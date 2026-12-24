package route

import (
	"context"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
)

func TestRegistrySetAppStateAndLookupDeviceMap(t *testing.T) {
	mr := miniredis.RunT(t)
	rdb := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	defer rdb.Close()
	reg, err := NewRegistry(rdb)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err := reg.Register(ctx, RegisterInput{
		UID: "u1", DeviceID: "d1", Class: "mobile", TTL: 180 * time.Second,
		Info: RouteInfo{GW: "gw1", ConnID: 12345, Platform: 1, LoginAt: 1000},
	}); err != nil {
		t.Fatal(err)
	}

	dm, err := reg.LookupDeviceMap(ctx, "u1")
	if err != nil || len(dm) != 1 || dm["d1"].GW != "gw1" || dm["d1"].AppState != "" {
		t.Fatalf("初始路由 map 异常: %+v err=%v", dm, err)
	}
	if err := reg.SetAppState(ctx, "u1", "d1", "background"); err != nil {
		t.Fatal(err)
	}
	dm, err = reg.LookupDeviceMap(ctx, "u1")
	if err != nil || dm["d1"].AppState != "background" || dm["d1"].ConnID != 12345 {
		t.Fatalf("更新后台状态后异常: %+v err=%v", dm, err)
	}
	// 不存在的设备不应被创建路由字段
	if err := reg.SetAppState(ctx, "u1", "missing", "background"); err != nil {
		t.Fatal(err)
	}
	dm, _ = reg.LookupDeviceMap(ctx, "u1")
	if len(dm) != 1 {
		t.Fatalf("离线设备不应写入新字段: %+v", dm)
	}
	if err := reg.SetAppState(ctx, "u1", "d1", "bad-state"); err == nil {
		t.Fatal("非法 app_state 应报错")
	}
}
