//go:build integration

package main

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/redis/go-redis/v9"
	"google.golang.org/protobuf/proto"

	coreapi "github.com/xiaofeng/im/sdk/core/api"
	"github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/gateway/route"
	"github.com/xiaofeng/im/server/internal/push"
)

func TestM1PushAppStateViaPingUpdatesRouteDecision(t *testing.T) {
	env := newM1Env(t)
	uid := env.uidBase + "bg"
	readyDeadline := time.Now().Add(15 * time.Second)
	for {
		conn, err := net.DialTimeout("tcp", env.cfg.Gateway.Listen.WS, 200*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(readyDeadline) {
			t.Fatalf("网关未就绪: %v", err)
		}
		time.Sleep(100 * time.Millisecond)
	}

	cfgPB, err := proto.Marshal(&framev1.SDKConfig{WsUrls: []string{env.wsURL}, HeartbeatSec: 2})
	if err != nil {
		t.Fatal(err)
	}
	c, err := coreapi.NewClient(cfgPB, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	c.SetTokenProvider(pushTokenProvider{keys: env.keys, uid: uid})
	c.SetDeviceInfo(1, "ios-bg-phone", "1.0", "0.1")
	cb := &syncCallback{done: make(chan error, 1)}
	c.Login(uid, cb)
	if err := cb.wait(15 * time.Second); err != nil {
		t.Fatalf("登录失败: %v", err)
	}
	defer c.Logout(&syncCallback{done: make(chan error, 1)})

	rdb := redis.NewClient(&redis.Options{Addr: env.cfg.Redis.Addr})
	defer rdb.Close()
	reg, err := route.NewRegistry(rdb)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	readAppState := func() (string, bool) {
		dm, err := reg.LookupDeviceMap(ctx, uid)
		if err != nil || len(dm) != 1 {
			return "", false
		}
		for _, ri := range dm {
			return ri.AppState, true
		}
		return "", false
	}

	c.SetAppState(false)
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if st, ok := readAppState(); ok && st == "background" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	st, ok := readAppState()
	if !ok || st != "background" {
		t.Fatalf("SetAppState(false) 后 Redis app_state = %q, 期望 background", st)
	}
	// 对推送决策的闭环验证：该移动设备在线但后台 → 仍需离线厂商推送
	dm, _ := reg.LookupDeviceMap(ctx, uid)
	online := make(map[string]push.OnlineRoute, len(dm))
	dmDev := ""
	for did, ri := range dm {
		online[did] = push.OnlineRoute{Class: ri.Class, Platform: ri.Platform, AppState: ri.AppState}
		dmDev = did
	}
	dev := push.DeviceToken{DeviceID: dmDev, DeviceClass: "mobile"}
	if !push.ShouldPushToDevice(dev, online, false) {
		t.Fatal("App 后台移动设备应被判定为需要推送")
	}

	c.SetAppState(true)
	deadline = time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if st, ok := readAppState(); ok && st == "foreground" {
			break
		}
		time.Sleep(50 * time.Millisecond)
	}
	if st, _ := readAppState(); st != "foreground" {
		t.Fatalf("SetAppState(true) 后 app_state = %q, 期望 foreground", st)
	}
}

type pushTokenProvider struct {
	keys *auth.Keys
	uid  string
}

func (p pushTokenProvider) FetchToken() (string, error) {
	tok, _, err := p.keys.Issue(p.uid, auth.IssueOptions{})
	return tok, err
}
