//go:build integration

package main

import (
	"context"
	"testing"
	"time"

	"github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	userv1 "github.com/xiaofeng/im/server/gen/proto/im/user/v1"
	"github.com/xiaofeng/im/server/internal/logic"
	pushpkg "github.com/xiaofeng/im/server/internal/push"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
)

func TestM1PushTokenLifecycleAndStaleCleanup(t *testing.T) {
	env := newM1Env(t)
	uid := env.uidBase + "pu"
	deviceID := "dev-push-lifecycle"
	c := env.dial(t, uid, deviceID, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	req := &userv1.SetPushTokenReq{Provider: "apns", Token: "tok-lifecycle-1"}
	if err := c.Request(ctx, framev1.Cmd_CMD_SET_PUSH_TOKEN, req, nil); err != nil {
		t.Fatalf("CMD_SET_PUSH_TOKEN: %v", err)
	}
	q := sqlcgen.New(env.db)
	rows, err := q.ListDevicesWithPushToken(ctx, uid)
	if err != nil || len(rows) != 1 || rows[0].PushToken != "tok-lifecycle-1" || rows[0].PushProvider != "apns" {
		t.Fatalf("token 绑定结果异常: rows=%+v err=%v", rows, err)
	}

	// CMD_LOGOUT 走真实 Logic 处理器（newM1Env 已包含 CMD_LOGOUT 注册）
	if err := c.Request(ctx, framev1.Cmd_CMD_LOGOUT, nil, nil); err != nil {
		t.Fatalf("CMD_LOGOUT: %v", err)
	}
	rows, err = q.ListDevicesWithPushToken(ctx, uid)
	if err != nil || len(rows) != 0 {
		t.Fatalf("登出后仍可推送: rows=%+v err=%v", rows, err)
	}
	var loggedOut int
	var tokAfter string
	if err := env.db.QueryRowContext(ctx, "SELECT logged_out, push_token FROM devices WHERE uid = ? AND device_id = ?", uid, deviceID).Scan(&loggedOut, &tokAfter); err != nil {
		t.Fatal(err)
	}
	if loggedOut != 1 || tokAfter != "" {
		t.Fatalf("登出数据库状态错误: logged_out=%d token=%q", loggedOut, tokAfter)
	}

	// 重新上报 token：EnsureDevicePush 应恢复 logged_out=0
	req2 := &userv1.SetPushTokenReq{Provider: "fcm", Token: "tok-lifecycle-2"}
	if err := c.Request(ctx, framev1.Cmd_CMD_SET_PUSH_TOKEN, req2, nil); err != nil {
		t.Fatalf("重新 CMD_SET_PUSH_TOKEN: %v", err)
	}
	rows, err = q.ListDevicesWithPushToken(ctx, uid)
	if err != nil || len(rows) != 1 || rows[0].PushToken != "tok-lifecycle-2" || rows[0].PushProvider != "fcm" {
		t.Fatalf("重新绑定后状态异常: rows=%+v err=%v", rows, err)
	}

	// 直连 TokenService 验证失效 token 与过期 token 清理（使用独立逻辑实例直调数据库逻辑等价方法）
	svc, err := pushpkg.NewTokenService(env.db)
	if err != nil {
		t.Fatal(err)
	}
	// provider 不匹配不应误删
	n, err := svc.InvalidateToken(ctx, "apns", "tok-lifecycle-2")
	if err != nil || n != 0 {
		t.Fatalf("错误 provider 清理不应命中: n=%d err=%v", n, err)
	}
	// 模拟另一个登出残留 token 行 + 一个超期未活跃行
	oldUID, freshUID := uid+"old", uid+"fresh"
	nowMs := time.Now().UnixMilli()
	for _, item := range []struct {
		u, dev, provider, token string
		lastActive              int64
	}{
		{oldUID, "d-old", "xiaomi", "tok-stale-old", nowMs - 40*24*3600*1000},
		{freshUID, "d-fresh", "fcm", "tok-fresh-keep", nowMs},
	} {
		_, err := env.db.ExecContext(ctx, `INSERT INTO devices (uid, device_id, platform, device_class, push_provider, push_token, logged_out, last_login_at, last_active_at)
			VALUES (?, ?, 2, 'mobile', ?, ?, 0, ?, ?)
			ON DUPLICATE KEY UPDATE push_token = VALUES(push_token), last_active_at = VALUES(last_active_at)`,
			item.u, item.dev, item.provider, item.token, nowMs, item.lastActive)
		if err != nil {
			t.Fatal(err)
		}
	}
	cleaned, err := svc.CleanupStaleTokens(ctx, 30*24*time.Hour, 100)
	if err != nil {
		t.Fatalf("CleanupStaleTokens: %v", err)
	}
	if cleaned < 1 {
		t.Fatalf("预期清理至少 1 个超期 token，实际 %d", cleaned)
	}
	freshRows, err := q.ListDevicesWithPushToken(ctx, freshUID)
	if err != nil || len(freshRows) != 1 || freshRows[0].PushToken != "tok-fresh-keep" {
		t.Fatalf("新鲜 token 不应被清理: %+v err=%v", freshRows, err)
	}
	oldRows, err := q.ListDevicesWithPushToken(ctx, oldUID)
	if err != nil || len(oldRows) != 0 {
		t.Fatalf("超期 token 应被清理: %+v err=%v", oldRows, err)
	}

	// HandleLogout 直接单测参数校验
	if _, err := svc.HandleLogout(context.Background(), &logic.Request{UID: uid, DeviceID: ""}); err == nil {
		t.Fatal("空 device_id 应返回参数错误")
	}
}
