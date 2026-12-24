package app

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/xiaofeng/im/server/internal/config"
)

func TestAPIRoleStartStop(t *testing.T) {
	cfg := config.Default()
	cfg.API.Listen = "127.0.0.1:0"
	cfg.API.LogicAddrs = []string{"127.0.0.1:1"}
	cfg.API.Keys = map[string]string{"test-key": "test-secret"}
	cfg.MySQL.DSN = "im:im123456@tcp(127.0.0.1:3306)/im?charset=utf8mb4&parseTime=true&loc=Local"
	role, err := NewAPIRole(Deps{Cfg: cfg})
	if err != nil {
		t.Fatal(err)
	}
	r := role.(*apiRole)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := r.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer stopCancel()
		if err := r.Stop(stopCtx); err != nil {
			t.Errorf("Stop: %v", err)
		}
	}()

	resp, err := http.Get("http://" + r.Addr() + "/healthz")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var body map[string]string
	_ = json.NewDecoder(resp.Body).Decode(&body)
	if resp.StatusCode != http.StatusOK || body["status"] != "ok" {
		t.Fatalf("healthz = %d %v", resp.StatusCode, body)
	}

	payload := []byte(`{"type":"single","uid_a":"a","uid_b":"b"}`)
	unsigned, err := http.Post("http://"+r.Addr()+"/api/v1/conversations", "application/json", bytes.NewReader(payload))
	if err != nil {
		t.Fatal(err)
	}
	_ = unsigned.Body.Close()
	if unsigned.StatusCode != http.StatusUnauthorized {
		t.Fatalf("未签名请求状态码 = %d, want 401", unsigned.StatusCode)
	}
}
