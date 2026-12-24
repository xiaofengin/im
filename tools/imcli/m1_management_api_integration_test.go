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

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	"github.com/xiaofeng/im/server/internal/api"
	"github.com/xiaofeng/im/server/internal/app"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/tools/imcli/internal/client"
)

func TestM1ManagementAPIServerToServer(t *testing.T) {
	env := newM1Env(t)
	cfg := config.Default()
	cfg.MySQL.DSN = env.cfg.MySQL.DSN
	cfg.JWT = env.cfg.JWT
	cfg.API.Listen = "127.0.0.1:0"
	cfg.API.LogicAddrs = []string{env.cfg.Logic.Listen}
	cfg.API.Keys = map[string]string{"biz": "biz-secret"}
	if err := cfg.Validate(); err != nil {
		t.Fatal(err)
	}
	role, err := app.NewAPIRole(app.Deps{Cfg: cfg, Log: env.log, Auth: env.keys})
	if err != nil {
		t.Fatal(err)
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

	deadline := time.Now().Add(10 * time.Second)
	for {
		conn, derr := net.DialTimeout("tcp", env.cfg.Logic.Listen, 200*time.Millisecond)
		if derr == nil {
			_ = conn.Close()
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("等待 Logic 端口超时: %v", derr)
		}
		time.Sleep(50 * time.Millisecond)
	}

	addr := role.(interface{ Addr() string }).Addr()
	rest := func(method, path string, body any) (int, map[string]any) {
		var raw []byte
		if body != nil {
			raw, _ = json.Marshal(body)
		}
		req, err := http.NewRequest(method, "http://"+addr+path, bytes.NewReader(raw))
		if err != nil {
			t.Fatal(err)
		}
		ts := strconv.FormatInt(time.Now().Unix(), 10)
		req.Header.Set(api.HeaderAPIKey, "biz")
		req.Header.Set(api.HeaderTimestamp, ts)
		req.Header.Set(api.HeaderSignature, api.Sign("biz-secret", method, path, ts, "", raw))
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(resp.Body)
		var m map[string]any
		_ = json.Unmarshal(data, &m)
		return resp.StatusCode, m
	}

	u1 := env.uidBase + "s1"
	u2 := env.uidBase + "s2"
	u3 := env.uidBase + "s3"
	if code, m := rest(http.MethodPost, "/api/v1/users", map[string]any{
		"users": []map[string]any{{"uid": u1, "nickname": "S1"}, {"uid": u2, "nickname": "S2"}, {"uid": u3, "nickname": "S3"}},
	}); code != 200 {
		t.Fatalf("导入用户失败: %d %v", code, m)
	}

	// 1) 签发 token 并用它在真实网关完成 WS AUTH
	code, m := rest(http.MethodPost, "/api/v1/tokens", map[string]any{"uid": u1})
	if code != 200 {
		t.Fatalf("签发 token 失败: %d %v", code, m)
	}
	tok := m["data"].(map[string]any)["token"].(string)
	claims, err := env.keys.Verify(tok)
	if err != nil || claims.UID != u1 {
		t.Fatalf("签发的 token 校验失败: %v", err)
	}
	wsClient, err := client.Dial(context.Background(), client.Config{
		URL: env.wsURL, Token: tok, DeviceID: "rest-token-dev", Platform: commonv1.Platform_PLATFORM_IOS,
		RequestTimeout: 5 * time.Second, DialTimeout: 5 * time.Second, Logger: env.log,
	})
	if err != nil {
		t.Fatalf("REST 签发 token 无法通过网关鉴权: %v", err)
	}
	_ = wsClient.Close()

	// 2) 创建单聊会话并代发消息（含幂等重试与未创建会话 30001）
	code, m = rest(http.MethodPost, "/api/v1/conversations", map[string]any{"type": "single", "uid_a": u1, "uid_b": u2})
	if code != 200 {
		t.Fatalf("创建单聊失败: %d %v", code, m)
	}
	cid := m["data"].(map[string]any)["cid"].(string)

	code, m = rest(http.MethodPost, "/api/v1/messages", map[string]any{
		"from_uid": u1, "cid": cid, "text": "hello rest", "client_msg_id": "rest-cm-1",
	})
	seq1 := m["data"].(map[string]any)["seq"]
	if code != 200 || seq1 != float64(2) {
		t.Fatalf("代发消息失败: %d %v", code, m)
	}
	_, m = rest(http.MethodPost, "/api/v1/messages", map[string]any{
		"from_uid": u1, "cid": cid, "text": "hello rest", "client_msg_id": "rest-cm-1",
	})
	if m["data"].(map[string]any)["seq"] != seq1 {
		t.Fatalf("相同 client_msg_id 未幂等返回原 seq: %v", m)
	}
	_, m = rest(http.MethodPost, "/api/v1/messages", map[string]any{"from_uid": u2, "cid": cid, "text": "reply"})
	if m["data"].(map[string]any)["seq"] != float64(3) {
		t.Fatalf("第二条消息 seq 错误: %v", m)
	}

	uncreatedUID := env.uidBase + "nobody"
	code, m = rest(http.MethodPost, "/api/v1/messages", map[string]any{"from_uid": u1, "to_uid": uncreatedUID, "text": "x"})
	if code != http.StatusNotFound || m["code"] != float64(30001) {
		t.Fatalf("未创建会话代发应 30001: %d %v", code, m)
	}

	// 3) 查询消息（非成员 operator_uid 查询会话全部消息）、会话列表、会话详情
	code, m = rest(http.MethodGet, fmt.Sprintf("/api/v1/conversations/%s/messages?direction=after&anchor_seq=0", cid), nil)
	msgs := m["data"].(map[string]any)["messages"].([]any)
	if code != 200 || len(msgs) != 2 {
		t.Fatalf("REST 查询消息数量错误: %d len=%d body=%v", code, len(msgs), m)
	}
	code, m = rest(http.MethodGet, "/api/v1/conversations?uid="+u1, nil)
	convs := m["data"].(map[string]any)["conversations"].([]any)
	if code != 200 || len(convs) == 0 {
		t.Fatalf("REST 查询会话列表失败: %d %v", code, m)
	}
	code, m = rest(http.MethodGet, "/api/v1/conversations/"+cid, nil)
	if code != 200 || m["data"].(map[string]any)["cid"] != cid {
		t.Fatalf("REST 查询会话详情失败: %d %v", code, m)
	}

	// 4) 建群、加人、查成员、移除成员、群详情、系统通知
	code, m = rest(http.MethodPost, "/api/v1/groups", map[string]any{
		"owner_uid": u1, "name": "管理群", "member_uids": []string{u2}, "create_req_id": "grp-" + u1,
	})
	if code != 200 {
		t.Fatalf("建群失败: %d %v", code, m)
	}
	gid := m["data"].(map[string]any)["cid"].(string)
	if code, _ = rest(http.MethodPost, "/api/v1/groups/"+gid+"/members", map[string]any{"action": "add", "uids": []string{u3}}); code != 200 {
		t.Fatal("REST 加群成员失败")
	}
	_, m = rest(http.MethodGet, "/api/v1/groups/"+gid+"/members?limit=100", nil)
	members := m["data"].(map[string]any)["members"].([]any)
	if len(members) != 3 {
		t.Fatalf("加人后群成员数 = %d, want 3", len(members))
	}
	if code, _ = rest(http.MethodPost, "/api/v1/groups/"+gid+"/members", map[string]any{"action": "remove", "operator_uid": u1, "uids": []string{u3}}); code != 200 {
		t.Fatal("REST 移除群成员失败")
	}
	_, m = rest(http.MethodGet, "/api/v1/groups/"+gid+"/members?limit=100", nil)
	if got := len(m["data"].(map[string]any)["members"].([]any)); got != 2 {
		t.Fatalf("移除后群成员数 = %d, want 2", got)
	}
	_, m = rest(http.MethodGet, "/api/v1/groups/"+gid, nil)
	if m["data"].(map[string]any)["name"] != "管理群" {
		t.Fatalf("群详情名称错误: %v", m)
	}
	code, m = rest(http.MethodPost, "/api/v1/messages", map[string]any{
		"from_uid": "system", "cid": gid, "type": "system", "title": "公告", "text": "系统通知正文",
	})
	if code != 200 {
		t.Fatalf("REST 发送系统通知失败: %d %v", code, m)
	}

	// 5) token_version 递增与用户禁用/启用
	_, m = rest(http.MethodPost, "/api/v1/users/"+u1+"/revoke-tokens", nil)
	if m["data"].(map[string]any)["token_version"] != float64(2) {
		t.Fatalf("token_version 未递增到 2: %v", m)
	}
	_, m = rest(http.MethodPost, "/api/v1/users/"+u3+"/status", map[string]any{"status": 2})
	if m["data"].(map[string]any)["status"] != float64(2) {
		t.Fatalf("用户禁用失败: %v", m)
	}
	_, m = rest(http.MethodPost, "/api/v1/users/"+u3+"/status", map[string]any{"status": 1})
	if m["data"].(map[string]any)["status"] != float64(1) {
		t.Fatalf("用户启用失败: %v", m)
	}
}
