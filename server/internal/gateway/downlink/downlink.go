// Package downlink 实现网关侧的 internal.Gateway gRPC 服务（P2-9）：
// Logic 通过 Push / Kick / Broadcast 把下行动作交给网关，由网关投递到
// 本机连接。
//
// Uplink 是网关调用 Logic 的 RPC，网关侧不实现；Server 嵌入
// UnimplementedGatewayServer，注册到 gRPC 服务器后只有 Push/Kick/
// Broadcast 可用。
//
// # 语义
//
//   - Push：按 targets（uid + 可选 device_id）推送 EVENT_PUSH（cmd 400，
//     非响应帧）。同一次 Push 内按连接去重，同一连接只发一次；发送失败
//     （连接已关/写队列满）计入未送达但不影响其他目标。
//   - Kick：踢掉某用户（可按 device_class / device_id 过滤）的连接。先发 KICK 通知帧
//     （cmd 103，KickNotify），再按 reason（CloseCode，0 默认 4002）关闭；
//     WSConn.Close 会先排空已入队的帧，客户端能收到通知。
//   - Broadcast：向本网关全部已鉴权在线连接广播 EVENT_PUSH，可按
//     device_class 过滤。
package downlink

import (
	"context"
	"errors"
	"log/slog"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	internalv1 "github.com/xiaofeng/im/server/gen/proto/im/rpc/v1"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/gateway/conn"
	"github.com/xiaofeng/im/server/internal/gateway/connmanager"
)

// 编译期确认实现了 Gateway 服务接口。
var _ internalv1.GatewayServer = (*Server)(nil)

const (
	// defaultKickCode 是 KickReq.reason 为 0 时的默认关闭码（被踢下线）。
	defaultKickCode = 4002
	kickReason      = "被踢下线"
)

// ConfigProvider 返回当前生效配置，用于 platform → device_class 映射。
type ConfigProvider interface {
	Get() *config.Config
}

// Options 是 New 的可选参数。
type Options struct {
	// Logger 可为 nil。
	Logger *slog.Logger
	// Now 注入时钟（KickNotify.at），仅供测试。
	Now func() time.Time
}

// Server 是网关侧下行 gRPC 服务。
type Server struct {
	internalv1.UnimplementedGatewayServer

	conns *connmanager.Manager
	cfg   ConfigProvider
	log   *slog.Logger
	now   func() time.Time
}

// New 创建下行服务。conns 与 cfg 不能为 nil。
func New(conns *connmanager.Manager, cfg ConfigProvider, opts Options) (*Server, error) {
	if conns == nil {
		return nil, errors.New("downlink: connmanager 不能为 nil")
	}
	if cfg == nil {
		return nil, errors.New("downlink: config provider 不能为 nil")
	}
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	now := opts.Now
	if now == nil {
		now = time.Now
	}
	return &Server{conns: conns, cfg: cfg, log: log, now: now}, nil
}

// Push 按 targets 投递事件。device_id 为空表示该用户全部在线设备。
func (s *Server) Push(ctx context.Context, req *internalv1.PushReq) (*internalv1.PushResp, error) {
	if req == nil {
		return nil, status.Error(codes.InvalidArgument, "PushReq 不能为空")
	}
	if req.GetEvents() == nil {
		return nil, status.Error(codes.InvalidArgument, "events 不能为空")
	}
	frame, err := eventPushFrame(req.GetEvents())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "序列化事件失败: %v", err)
	}

	seen := make(map[int64]struct{}, len(req.GetTargets()))
	var delivered uint32
	for _, t := range req.GetTargets() {
		if t == nil || t.GetUid() == "" {
			continue
		}
		if dev := t.GetDeviceId(); dev != "" {
			if c, ok := s.conns.GetByDevice(t.GetUid(), dev); ok {
				delivered += deliver(ctx, c, frame, seen)
			}
			continue
		}
		for _, c := range s.conns.ByUID(t.GetUid()) {
			delivered += deliver(ctx, c, frame, seen)
		}
	}
	return &internalv1.PushResp{Delivered: delivered}, nil
}

// deliver 投递一帧并按连接去重。返回 1 表示成功入队。
func deliver(ctx context.Context, c conn.Conn, f *framev1.Frame, seen map[int64]struct{}) uint32 {
	if c == nil {
		return 0
	}
	id := c.ID()
	if _, dup := seen[id]; dup {
		return 0
	}
	seen[id] = struct{}{}
	if err := c.Send(ctx, f); err != nil {
		return 0
	}
	return 1
}

// Kick 踢掉指定用户的连接；device_class / device_id 非空时只踢匹配的连接。
// 先发送 KICK 通知帧再关闭连接。
func (s *Server) Kick(ctx context.Context, req *internalv1.KickReq) (*internalv1.KickResp, error) {
	if req == nil || req.GetUid() == "" {
		return nil, status.Error(codes.InvalidArgument, "uid 不能为空")
	}
	code := int(req.GetReason())
	if code == 0 {
		code = defaultKickCode
	}
	body, err := proto.Marshal(&framev1.KickNotify{
		Reason: uint32(code),
		At:     s.now().UnixMilli(),
	})
	if err != nil {
		return nil, status.Errorf(codes.Internal, "序列化 KickNotify 失败: %v", err)
	}
	notice := &framev1.Frame{Cmd: uint32(framev1.Cmd_CMD_KICK), Body: body}

	var kicked uint32
	for _, c := range s.conns.ByUID(req.GetUid()) {
		if dev := req.GetDeviceId(); dev != "" && c.Meta().DeviceID != dev {
			continue
		}
		if class := req.GetDeviceClass(); class != "" && s.classOf(c) != class {
			continue
		}
		// 先入队通知再发关闭信号：WSConn 写循环在关闭时会先排空队列再发
		// WebSocket 关闭帧，客户端能收到 103 通知。
		_ = c.Send(ctx, notice)
		c.Close(code, kickReason)
		kicked++
	}
	return &internalv1.KickResp{Kicked: kicked}, nil
}

// Broadcast 向本网关全部已鉴权在线连接广播事件，可按端类型过滤。
func (s *Server) Broadcast(ctx context.Context, req *internalv1.BroadcastReq) (*internalv1.BroadcastResp, error) {
	if req == nil || req.GetEvents() == nil {
		return nil, status.Error(codes.InvalidArgument, "events 不能为空")
	}
	frame, err := eventPushFrame(req.GetEvents())
	if err != nil {
		return nil, status.Errorf(codes.Internal, "序列化事件失败: %v", err)
	}
	class := req.GetDeviceClass()
	var delivered uint32
	s.conns.Range(func(c conn.Conn) bool {
		if c.Meta().UID == "" {
			return true // 未鉴权连接不接收推送
		}
		if class != "" && s.classOf(c) != class {
			return true
		}
		if c.Send(ctx, frame) == nil {
			delivered++
		}
		return true
	})
	return &internalv1.BroadcastResp{Delivered: delivered}, nil
}

// eventPushFrame 构造 EVENT_PUSH 推送帧（非响应帧：req_id=0，不置 FLAG_RESPONSE）。
func eventPushFrame(events *eventv1.EventPush) (*framev1.Frame, error) {
	body, err := proto.Marshal(events)
	if err != nil {
		return nil, err
	}
	return &framev1.Frame{
		Cmd:  uint32(framev1.Cmd_CMD_EVENT_PUSH),
		Body: body,
	}, nil
}

// classOf 返回连接的端类型：优先用 Meta.DeviceClass，否则按配置把
// platform 映射为端类型。
func (s *Server) classOf(c conn.Conn) string {
	meta := c.Meta()
	if meta.DeviceClass != "" {
		return meta.DeviceClass
	}
	if cfg := s.cfg.Get(); cfg != nil {
		return cfg.MultiDevice.ClassOf(meta.Platform)
	}
	return ""
}
