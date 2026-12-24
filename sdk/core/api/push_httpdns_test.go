package api

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/xiaofeng/im/sdk/core/conn"
	"google.golang.org/protobuf/proto"

	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	userv1 "github.com/xiaofeng/im/server/gen/proto/im/user/v1"
)

type stubHTTPDNS struct {
	out  string
	err  error
	seen []string
}

func (s *stubHTTPDNS) Resolve(seedsJSON string) (string, error) {
	return s.out, s.err
}

func TestHTTPDNSBridge(t *testing.T) {
	bridge := &httpDNSBridge{resolver: &stubHTTPDNS{out: `["wss://ip1/ws","wss://ip2/ws"]`}}
	var _ conn.HTTPDNS = bridge
	got, err := bridge.Resolve(context.Background(), []string{"wss://gw.example.com/ws"})
	if err != nil || len(got) != 2 || got[0] != "wss://ip1/ws" {
		t.Fatalf("HTTPDNS 解析结果异常: %v %v", got, err)
	}

	badJSON := &httpDNSBridge{resolver: &stubHTTPDNS{out: `not-json`}}
	if _, err := badJSON.Resolve(context.Background(), []string{"a"}); err == nil {
		t.Fatal("非 JSON 返回应报错")
	}
	emptyList := &httpDNSBridge{resolver: &stubHTTPDNS{out: `[]`}}
	if _, err := emptyList.Resolve(context.Background(), []string{"a"}); err == nil {
		t.Fatal("空地址列表应报错（让 EndpointSource 回退缓存/种子）")
	}
	wantErr := errors.New("httpdns timeout")
	errBridge := &httpDNSBridge{resolver: &stubHTTPDNS{err: wantErr}}
	if _, err := errBridge.Resolve(context.Background(), []string{"a"}); !errors.Is(err, wantErr) {
		t.Fatalf("原生错误应透传: %v", err)
	}

	// 取消的 context 不调用原生层
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := bridge.Resolve(ctx, []string{"a"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("已取消 ctx 应直接返回 Canceled: %v", err)
	}
}

func TestSetPushTokenBeforeLoginAndHTTPDNSSet(t *testing.T) {
	c, err := NewClient(mustPB(t, &framev1.SDKConfig{WsUrls: []string{"ws://127.0.0.1:1/ws"}}), t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer c.cleanup(false)
	c.SetHTTPDNS(&stubHTTPDNS{out: `["wss://1.2.3.4/ws"]`})
	c.SetHTTPDNS(nil)

	pb, _ := proto.Marshal(&userv1.SetPushTokenReq{Token: "tok", Provider: "apns"})
	cb := newTestCallback()
	c.SetPushToken(pb, cb)
	select {
	case err := <-cb.failure:
		if err == nil {
			t.Fatal("未登录上报推送 token 应失败")
		}
	case <-time.After(time.Second):
		t.Fatal("SetPushToken 回调超时")
	}
}
