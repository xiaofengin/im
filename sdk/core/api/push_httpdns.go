package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/xiaofeng/im/sdk/core/conn"
	protocolpkg "github.com/xiaofeng/im/sdk/core/protocol"
	"github.com/xiaofeng/im/sdk/core/sender"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	userv1 "github.com/xiaofeng/im/server/gen/proto/im/user/v1"
	"google.golang.org/protobuf/proto"
)

// HTTPDNSResolver 由原生层（iOS/Android）注入自定义域名解析能力，绕过系统 DNS。
// 接口参数/返回值只用 gomobile 支持的 string：入参为种子 URL 的 JSON 数组字符串，
// 返回值为解析后同 scheme 候选 URL 的 JSON 数组字符串（或返回 error）。
type HTTPDNSResolver interface {
	Resolve(seedsJSON string) (string, error)
}

type httpDNSBridge struct {
	resolver HTTPDNSResolver
}

// 编译期确认满足 conn.HTTPDNS。
var _ conn.HTTPDNS = (*httpDNSBridge)(nil)

func (b *httpDNSBridge) Resolve(ctx context.Context, urls []string) ([]string, error) {
	if b == nil || b.resolver == nil {
		return nil, errors.New("api: HTTPDNS resolver 未设置")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	rawIn, err := json.Marshal(urls)
	if err != nil {
		return nil, err
	}
	out, err := b.resolver.Resolve(string(rawIn))
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	var resolved []string
	if err := json.Unmarshal([]byte(out), &resolved); err != nil {
		return nil, fmt.Errorf("api: HTTPDNS 返回非 JSON 字符串数组: %w", err)
	}
	if len(resolved) == 0 {
		return nil, errors.New("api: HTTPDNS 返回空地址列表")
	}
	return resolved, nil
}

// SetHTTPDNS 注入原生 HTTPDNS 解析器；传 nil 恢复默认系统 DNS。
// 在下一次 Login 竞速建连时生效（HTTPDNS 异常时 EndpointSource 自动回退缓存或静态种子地址）。
func (c *Client) SetHTTPDNS(resolver HTTPDNSResolver) {
	if c == nil {
		return
	}
	c.mu.Lock()
	c.httpDNS = resolver
	c.mu.Unlock()
}

// SetPushToken 通过 WS CMD_SET_PUSH_TOKEN (704) 上报或清除本设备的推送 token。
// reqPB 为 userv1.SetPushTokenReq；token 为空表示清除推送绑定。
func (c *Client) SetPushToken(reqPB []byte, cb Callback) {
	var req userv1.SetPushTokenReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, sender.CodeInvalidArgument, err)
		return
	}
	c.mu.RLock()
	pc := c.conn
	c.mu.RUnlock()
	if pc == nil {
		fail(cb, sender.CodeNetworkUnavailable, errors.New("api: 未登录连接，无法上报推送 token"))
		return
	}
	go func() {
		err := pc.Request(context.Background(), framev1.Cmd_CMD_SET_PUSH_TOKEN, &req, nil)
		if err != nil {
			var rpcErr *protocolpkg.RPCError
			if errors.As(err, &rpcErr) {
				fail(cb, int(rpcErr.Code), err)
			} else {
				fail(cb, sender.CodeNetworkUnavailable, err)
			}
			return
		}
		success(cb, nil)
	}()
}
