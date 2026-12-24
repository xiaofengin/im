//go:build integration

package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"testing"
	"time"

	"github.com/xiaofeng/im/server/internal/api"
	"github.com/xiaofeng/im/server/internal/app"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/logic/channel"
)

func TestM1APIRoleCreateConversationOverLogicGRPC(t *testing.T) {
	env := newM1Env(t)
	cfg := config.Default()
	cfg.API.Listen = "127.0.0.1:0"
	cfg.API.LogicAddrs = []string{env.cfg.Logic.Listen}
	cfg.API.Keys = map[string]string{"biz": "biz-secret"}
	cfg.API.RatePerSecond = 100
	cfg.API.RateBurst = 200
	cfg.MySQL.DSN = env.cfg.MySQL.DSN
	cfg.JWT = env.cfg.JWT
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	role, err := app.NewAPIRole(app.Deps{Cfg: cfg, Log: env.log})
	if err != nil {
		t.Fatal(err)
	}
	// 等待 Logic gRPC 端口可连接
	deadline := time.Now().Add(10 * time.Second)
	for {
		conn, derr := net.DialTimeout("tcp", env.cfg.Logic.Listen, 200*time.Millisecond)
		if derr == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待 Logic 端口就绪超时: %v", derr)
		}
		time.Sleep(50 * time.Millisecond)
	}

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := role.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		sctx, scancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer scancel()
		_ = role.Stop(sctx)
	})

	type addrGetter interface{ Addr() string }
	addr := role.(addrGetter).Addr()
	base := "http://" + addr

	callREST := func(key, secret string, body []byte, signOK bool) (int, map[string]any) {
		req, err := http.NewRequest(http.MethodPost, base+"/api/v1/conversations", bytes.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		if signOK {
			req.Header.Set(api.HeaderAPIKey, key)
			req.Header.Set(api.HeaderTimestamp, ts)
			req.Header.Set(api.HeaderSignature, api.Sign(secret, http.MethodPost, "/api/v1/conversations", ts, "", body))
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		return resp.StatusCode, m
	}

	uidA := env.uidBase + "ra"
	uidB := env.uidBase + "rb"
	body := []byte(fmt.Sprintf(`{"type":"single","uid_a":%q,"uid_b":%q}`, uidA, uidB))

	// 无签名 401
	if code, _ := callREST("", "", body, false); code != http.StatusUnauthorized {
		t.Fatalf("无签名状态码 = %d, want 401", code)
	}

	// 签名创建单聊成功，并触发真实事件与 MySQL 落库
	code, m := callREST("biz", "biz-secret", body, true)
	if code != http.StatusOK || m["code"] != float64(0) {
		t.Fatalf("创建单聊失败: %d %v", code, m)
	}
	wantCID, err := channel.SingleCID(uidA, uidB)
	if err != nil {
		t.Fatal(err)
	}
	data := m["data"].(map[string]any)
	if data["cid"] != wantCID {
		t.Fatalf("cid = %v, want %s", data["cid"], wantCID)
	}

	// 幂等重复创建成功且 max_seq 不增长（110 事件只写一次）
	_, m2 := callREST("biz", "biz-secret", body, true)
	if data2 := m2["data"].(map[string]any); data2["max_seq"] != data["max_seq"] {
		t.Fatalf("重复创建 max_seq 变化: %v vs %v", data, data2)
	}

	// 自己和自己单聊返回 30010 与 HTTP 400
	selfBody := []byte(fmt.Sprintf(`{"type":"single","uid_a":%q,"uid_b":%q}`, uidA, uidA))
	code, m3 := callREST("biz", "biz-secret", selfBody, true)
	if code != http.StatusBadRequest || m3["code"] != float64(30010) {
		t.Fatalf("self 会话错误映射 = %d %v", code, m3)
	}

	// 通过 REST 建群（owner 与成员均为新 uid，验证 role=admin 经 Uplink 透传）
	groupBody := []byte(fmt.Sprintf(`{"type":"group","owner_uid":%q,"name":"REST群","member_uids":[%q]}`, uidA, uidB))
	code, mg := callREST("biz", "biz-secret", groupBody, true)
	if code != http.StatusOK || mg["code"] != float64(0) {
		t.Fatalf("REST 建群失败: %d %v", code, mg)
	}
	gid := mg["data"].(map[string]any)["cid"].(string)
	var count int
	if err := env.db.QueryRowContext(context.Background(), "SELECT COUNT(*) FROM channel_members WHERE cid = ?", gid).Scan(&count); err != nil || count != 2 {
		t.Fatalf("群成员落库 count=%d err=%v", count, err)
	}
}
