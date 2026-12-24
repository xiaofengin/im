//go:build integration

package main

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	sdkapi "github.com/xiaofeng/im/sdk/core/api"
	"github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	userv1 "github.com/xiaofeng/im/server/gen/proto/im/user/v1"
	"github.com/xiaofeng/im/server/internal/auth"
)

func TestM1PushTokenAndHTTPDNSInjection(t *testing.T) {
	env := newM1Env(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	uidA := env.uidBase + "pa"
	uidB := env.uidBase + "pb"
	devA := env.uidBase + "-push-dev1"
	devB := env.uidBase + "-push-dev2"

	cA := env.dial(t, uidA, devA, commonv1.Platform_PLATFORM_IOS)
	cB := env.dial(t, uidB, devB, commonv1.Platform_PLATFORM_ANDROID)

	// 1) 设备尚未在 devices 表中时直接上报 APNs token -> EnsureDevicePush 自动建设备行
	tokAPNS := "apns-0123456789abcdef"
	if err := cA.Request(ctx, framev1.Cmd_CMD_SET_PUSH_TOKEN, &userv1.SetPushTokenReq{Token: tokAPNS, Provider: "APNS"}, nil); err != nil {
		t.Fatalf("上报 APNs token 失败: %v", err)
	}
	var gotProvider, gotToken string
	if err := env.db.QueryRowContext(ctx, "SELECT push_provider, push_token FROM devices WHERE uid = ? AND device_id = ?", uidA, devA).Scan(&gotProvider, &gotToken); err != nil {
		t.Fatalf("devices 行未写入: %v", err)
	}
	if gotProvider != "apns" || gotToken != tokAPNS {
		t.Fatalf("APNs 落库值不匹配: provider=%s token=%s", gotProvider, gotToken)
	}

	// 2) 同一推送 token 被另一个用户/设备使用 -> 旧绑定被清理（ClearOtherPushTokens）
	if err := cB.Request(ctx, framev1.Cmd_CMD_SET_PUSH_TOKEN, &userv1.SetPushTokenReq{Token: tokAPNS, Provider: "apns"}, nil); err != nil {
		t.Fatalf("换用户绑定 token 失败: %v", err)
	}
	_ = env.db.QueryRowContext(ctx, "SELECT push_token FROM devices WHERE uid = ? AND device_id = ?", uidA, devA).Scan(&gotToken)
	if gotToken != "" {
		t.Fatalf("同一推送 token 重复绑定后旧设备未清理: %q", gotToken)
	}
	_ = env.db.QueryRowContext(ctx, "SELECT push_token FROM devices WHERE uid = ? AND device_id = ?", uidB, devB).Scan(&gotToken)
	if gotToken != tokAPNS {
		t.Fatalf("新设备未持有 token: %q", gotToken)
	}

	// 3) 非法 provider 返回 10002；token 为空清除绑定
	if err := cB.Request(ctx, framev1.Cmd_CMD_SET_PUSH_TOKEN, &userv1.SetPushTokenReq{Token: "x", Provider: "bogus"}, nil); err == nil {
		t.Fatal("非法 provider 应返回参数错误")
	} else {
		expectRPCCode(t, err, commonv1.Code_CODE_INVALID_PARAM)
	}
	if err := cB.Request(ctx, framev1.Cmd_CMD_SET_PUSH_TOKEN, &userv1.SetPushTokenReq{Token: "", Provider: "apns"}, nil); err != nil {
		t.Fatalf("清除 token 失败: %v", err)
	}
	_ = env.db.QueryRowContext(ctx, "SELECT push_token FROM devices WHERE uid = ? AND device_id = ?", uidB, devB).Scan(&gotToken)
	if gotToken != "" {
		t.Fatalf("清除后 token 仍非空: %q", gotToken)
	}

	// 4) Go Core SetPushToken 与 SetHTTPDNS 注入端到端：用假域名连接，HTTPDNS 返回真实网关 IP，登录成功
	realHostPort := env.cfg.Gateway.Listen.WS
	sdkC, err := sdkapi.NewClient(mustProto(t, &framev1.SDKConfig{WsUrls: []string{"ws://im-httpdns-fake.invalid/ws"}}), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	sdkUID := env.uidBase + "phttp"
	sdkC.SetTokenProvider(tokenProviderFunc(func() (string, error) {
		tok, _, err := env.keys.Issue(sdkUID, auth.IssueOptions{Role: auth.RoleUser})
		return tok, err
	}))
	httpDNSCalled := false
	sdkC.SetHTTPDNS(httpDNSResolverFunc(func(seedsJSON string) (string, error) {
		httpDNSCalled = true
		out, _ := json.Marshal([]string{"ws://" + realHostPort + "/ws"})
		return string(out), nil
	}))
	loginCB := &cbChan{ch: make(chan cbResult, 1)}
	sdkC.Login(sdkUID, loginCB)
	if res := <-loginCB.ch; res.code != 0 {
		t.Fatalf("HTTPDNS 注入后登录失败: code=%d msg=%s", res.code, res.msg)
	}
	if !httpDNSCalled {
		t.Fatal("HTTPDNS 注入函数未被 Go 竞速建连调用")
	}

	// 已登录状态下通过 Go Core SetPushToken 上报并核对 MySQL
	pushCB := &cbChan{ch: make(chan cbResult, 1)}
	pushPB, _ := proto.Marshal(&userv1.SetPushTokenReq{Token: "go-core-token-xyz", Provider: "apns"})
	sdkC.SetPushToken(pushPB, pushCB)
	if r := <-pushCB.ch; r.code != 0 {
		t.Fatalf("Go Core SetPushToken 失败: %+v", r)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		var cnt int
		if err := env.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM devices WHERE uid = ? AND push_token = 'go-core-token-xyz'", sdkUID).Scan(&cnt); err == nil && cnt == 1 {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	var cnt int
	_ = env.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM devices WHERE uid = ? AND push_token = 'go-core-token-xyz'", sdkUID).Scan(&cnt)
	if cnt != 1 {
		t.Fatalf("Go Core 上报 token 未在 MySQL 查到, count=%d", cnt)
	}
}

type httpDNSResolverFunc func(string) (string, error)

func (f httpDNSResolverFunc) Resolve(s string) (string, error) { return f(s) }
