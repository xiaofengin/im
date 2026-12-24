package gateway

import (
	"context"
	"net/http"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	"github.com/xiaofeng/im/server/internal/config"
	"github.com/xiaofeng/im/server/internal/gateway/authflow"
	"github.com/xiaofeng/im/server/internal/gateway/conn"
	"github.com/xiaofeng/im/server/internal/gateway/drain"
	"github.com/xiaofeng/im/server/pkg/errs"
	"github.com/xiaofeng/im/server/pkg/metrics"
)

// handleWS 是 /ws 的 HTTP 处理函数：升级 → 准入 → 鉴权 → 创建 WSConn。
func (g *Gateway) handleWS(w http.ResponseWriter, r *http.Request) {
	ws, err := websocket.Accept(w, r, &websocket.AcceptOptions{
		Subprotocols: []string{"im.v1"},
	})
	if err != nil {
		g.log.Debug("WebSocket 升级失败", "remote", r.RemoteAddr, "err", err)
		return
	}

	// 下线中：已完成升级，以 4011 + spread 原因关闭，客户端不会收到 1006。
	if g.drainer.Draining() {
		metrics.CloseCodeInc(drain.CloseMigrating)
		_ = ws.Close(websocket.StatusCode(drain.CloseMigrating), g.drainer.Reason())
		return
	}

	if !g.admit.Check(ws) {
		return // 已以 4010 + retry_after 关闭
	}

	id, err := g.connID()
	if err != nil {
		g.log.Error("生成 conn_id 失败", "remote", r.RemoteAddr, "err", err)
		_ = ws.Close(websocket.StatusInternalError, "conn id")
		return
	}

	conf := g.cfg.Get()
	flow, err := authflow.New(g.verifier, g.userSeq, g.flowConfig(conf), g.log)
	if err != nil {
		g.log.Error("创建鉴权器失败", "err", err)
		_ = ws.Close(websocket.StatusInternalError, "auth init")
		return
	}

	handler, bind := flow.Bind(g.handleFrame)
	c, err := conn.NewWSConn(ws, id, r.RemoteAddr, wsConfigFrom(conf), handler, g.onClose)
	if err != nil {
		g.log.Error("创建连接失败", "conn", id, "err", err)
		_ = ws.Close(websocket.StatusInternalError, "conn init")
		return
	}
	bind(c)
}

// flowConfig 从当前配置构造单连接的鉴权配置。
func (g *Gateway) flowConfig(conf *config.Config) authflow.Config {
	client := conf.Gateway.Client
	return authflow.Config{
		Timeout:      time.Duration(conf.Gateway.AuthTimeout),
		ProtoVersion: conf.Gateway.ProtoVersion,
		HeartbeatSec: conf.Gateway.HeartbeatSec,
		Client: &framev1.ClientConfig{
			RecallWindowSec:        client.RecallWindowSec,
			EditWindowSec:          client.EditWindowSec,
			TextMaxLen:             client.TextMaxLen,
			GroupFullPushThreshold: client.GroupFullPushThreshold,
		},
		OnAuthenticated: func(ctx context.Context, c conn.Conn) error {
			if g.drainer.Draining() {
				return errs.Newf(commonv1.Code_CODE_BUSY, "服务正在迁移，请稍后重连")
			}
			return g.routeMgr.Register(ctx, c)
		},
	}
}

func wsConfigFrom(conf *config.Config) conn.WSConfig {
	lim := conf.Gateway.Limits
	return conn.WSConfig{
		SendQueueSize:    lim.SendQueueSize,
		WriteTimeout:     time.Duration(lim.WriteTimeout),
		MaxFrameBytes:    lim.MaxFrameBytes,
		FrameRate:        lim.FrameRate,
		FrameBurst:       lim.FrameBurst,
		FrameRejectLimit: lim.FrameRejectLimit,
	}
}

// handleFrame 处理鉴权后的帧：PING 本地回响应（可携带 PingReq 上报前后台状态），其余转发给 Logic。
func (g *Gateway) handleFrame(ctx context.Context, c conn.Conn, f *framev1.Frame) error {
	if f.Cmd == uint32(framev1.Cmd_CMD_PING) {
		if len(f.Body) > 0 && g.routeMgr != nil {
			var req framev1.PingReq
			if err := proto.Unmarshal(f.Body, &req); err == nil && req.Background != nil {
				appState := "foreground"
				if req.GetBackground() {
					appState = "background"
				}
				meta := c.Meta()
				if meta.UID != "" && meta.DeviceID != "" {
					if err := g.routeMgr.SetAppState(ctx, meta.UID, meta.DeviceID, appState); err != nil {
						g.log.DebugContext(ctx, "更新路由前后台状态失败", "uid", meta.UID, "err", err)
					}
				}
			}
		}
		return c.Send(ctx, &framev1.Frame{
			Cmd:     f.Cmd,
			ReqId:   f.ReqId,
			Flags:   uint32(framev1.FrameFlag_FLAG_RESPONSE),
			TraceId: f.TraceId,
		})
	}
	if err := g.uplinkMgr.Forward(c, f); err != nil {
		// Forward 失败时已向客户端回 10006，这里只记录日志，不抛给读循环
		// （抛错会变成 4007 关闭连接）。
		g.log.WarnContext(ctx, "上行转发失败",
			"conn", c.ID(), "uid", c.Meta().UID, "cmd", f.Cmd, "req_id", f.ReqId, "err", err)
	}
	return nil
}

// onClose 在连接完全关闭后清理本地索引与 Redis 路由（比对删除）。
func (g *Gateway) onClose(c conn.Conn) {
	g.routeMgr.OnClose(c)
}
