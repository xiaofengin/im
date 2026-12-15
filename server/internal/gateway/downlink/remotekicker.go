package downlink

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	internalv1 "github.com/xiaofeng/im/server/gen/proto/im/rpc/v1"
	"github.com/xiaofeng/im/server/internal/gateway/route"
)

// ClientProvider 按网关 ID 提供 internal.Gateway 客户端（拿到连接即可，
// 连接池/服务发现由 P2-10 的 etcd 发现实现）。
type ClientProvider interface {
	GatewayClient(ctx context.Context, gatewayID string) (internalv1.GatewayClient, error)
}

// RemoteKicker 实现 route.RemoteKicker：把跨网关踢人请求通过目标网关
// 的 internal.Gateway.Kick RPC 送达（P2-5 留的跨网关装配点）。
type RemoteKicker struct {
	clients ClientProvider
	log     *slog.Logger
}

// NewRemoteKicker 创建跨网关踢人客户端。clients 不能为 nil。
func NewRemoteKicker(clients ClientProvider, log *slog.Logger) (*RemoteKicker, error) {
	if clients == nil {
		return nil, errors.New("downlink: client provider 不能为 nil")
	}
	if log == nil {
		log = slog.Default()
	}
	return &RemoteKicker{clients: clients, log: log}, nil
}

// Kick 实现 route.RemoteKicker。按 uid + device_id 精确踢掉目标连接，
// reason 作为关闭码透传。
func (k *RemoteKicker) Kick(ctx context.Context, req route.KickRequest) error {
	if req.GatewayID == "" {
		return errors.New("downlink: 目标网关 ID 为空")
	}
	client, err := k.clients.GatewayClient(ctx, req.GatewayID)
	if err != nil {
		return fmt.Errorf("downlink: 获取网关 %s 客户端: %w", req.GatewayID, err)
	}
	resp, err := client.Kick(ctx, &internalv1.KickReq{
		Uid:      req.UID,
		DeviceId: req.DeviceID,
		Reason:   uint32(req.Code),
	})
	if err != nil {
		return fmt.Errorf("downlink: 踢人 RPC 到网关 %s: %w", req.GatewayID, err)
	}
	k.log.DebugContext(ctx, "跨网关踢人完成",
		"gw", req.GatewayID, "uid", req.UID, "device", req.DeviceID,
		"code", req.Code, "kicked", resp.GetKicked())
	return nil
}

// 编译期确认实现 route.RemoteKicker。
var _ route.RemoteKicker = (*RemoteKicker)(nil)
