// Package client 是 imcli 的 Go Core 协议客户端。
// 传输与请求响应统一复用 sdk/core，避免维护第二套 WebSocket 实现。
package client

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/xiaofeng/im/sdk/core/protocol"
	"github.com/xiaofeng/im/sdk/core/transport"
	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
)

const (
	Subprotocol  = transport.Subprotocol
	ProtoVersion = 1

	defaultReqTimeout   = 10 * time.Second
	defaultDialTimeout  = 10 * time.Second
	defaultEventsBuffer = 4096
)

type CloseError = transport.CloseError
type RPCError = protocol.RPCError

// Config 是连接配置。
type Config struct {
	URL        string
	Token      string
	DeviceID   string
	Platform   commonv1.Platform
	DeviceName string
	AppVersion string
	SDKVersion string
	// ProtoVersion 为 0 时使用 ProtoVersion（1）。
	ProtoVersion   uint32
	RequestTimeout time.Duration
	DialTimeout    time.Duration
	EventsBuffer   int
	Logger         *slog.Logger
}

// Client 封装 Go Core 的 transport 与 protocol 连接。
type Client struct {
	conn *protocol.Conn
	cfg  Config
	log  *slog.Logger
	auth *framev1.AuthResp

	events chan *eventv1.Event
	kicks  chan *framev1.KickNotify

	baseCtx    context.Context
	baseCancel context.CancelFunc
}

// Dial 通过 Go Core 建立 WebSocket 并完成 AUTH。
func Dial(ctx context.Context, cfg Config) (*Client, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if cfg.URL == "" {
		return nil, errors.New("client: URL 不能为空")
	}
	if cfg.Token == "" {
		return nil, errors.New("client: token 不能为空")
	}
	if cfg.DeviceID == "" {
		return nil, errors.New("client: device_id 不能为空")
	}
	if cfg.ProtoVersion == 0 {
		cfg.ProtoVersion = ProtoVersion
	}
	if cfg.RequestTimeout <= 0 {
		cfg.RequestTimeout = defaultReqTimeout
	}
	if cfg.DialTimeout <= 0 {
		cfg.DialTimeout = defaultDialTimeout
	}
	if cfg.EventsBuffer <= 0 {
		cfg.EventsBuffer = defaultEventsBuffer
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.Default()
	}
	dialer, err := transport.NewDialer(transport.Config{
		TCPTimeout: cfg.DialTimeout, HandshakeTimeout: cfg.DialTimeout, AuthTimeout: cfg.RequestTimeout,
	})
	if err != nil {
		return nil, err
	}
	ws, err := dialer.Dial(ctx, cfg.URL)
	if err != nil {
		return nil, err
	}
	pc, err := protocol.NewConn(ws, protocol.Options{RequestTimeout: cfg.RequestTimeout, EventBuffer: cfg.EventsBuffer})
	if err != nil {
		_ = ws.CloseNow()
		return nil, err
	}
	baseCtx, baseCancel := context.WithCancel(context.Background())
	c := &Client{
		conn: pc, cfg: cfg, log: cfg.Logger,
		events: make(chan *eventv1.Event, cfg.EventsBuffer), kicks: make(chan *framev1.KickNotify, 1),
		baseCtx: baseCtx, baseCancel: baseCancel,
	}
	go c.dispatchLoop()

	authCtx, cancel := context.WithTimeout(ctx, cfg.RequestTimeout)
	defer cancel()
	authResp := &framev1.AuthResp{}
	req := &framev1.AuthReq{
		Token: cfg.Token, DeviceId: cfg.DeviceID, Platform: cfg.Platform,
		DeviceName: cfg.DeviceName, AppVersion: cfg.AppVersion,
		SdkVersion: cfg.SDKVersion, ProtoVersion: cfg.ProtoVersion,
	}
	if err := c.Request(authCtx, framev1.Cmd_CMD_AUTH, req, authResp); err != nil {
		_ = pc.CloseNow()
		baseCancel()
		return nil, err
	}
	c.auth = authResp
	go c.pingLoop()
	return c, nil
}

// AuthResp 返回 AUTH 成功的响应。
func (c *Client) AuthResp() *framev1.AuthResp {
	if c == nil {
		return nil
	}
	return c.auth
}

// Events 返回 EVENT_PUSH 拆包后的事件流。
func (c *Client) Events() <-chan *eventv1.Event { return c.events }

// Kicks 返回 KICK 通知。
func (c *Client) Kicks() <-chan *framev1.KickNotify { return c.kicks }

// Done 在协议读循环结束时关闭。
func (c *Client) Done() <-chan struct{} { return c.conn.Done() }

// Err 返回协议连接结束原因。
func (c *Client) Err() error {
	if c == nil || c.conn == nil {
		return nil
	}
	return c.conn.Err()
}

func (c *Client) dispatchLoop() {
	defer close(c.events)
	defer close(c.kicks)
	for {
		select {
		case <-c.baseCtx.Done():
			return
		case frame, ok := <-c.conn.Events():
			if !ok {
				return
			}
			switch framev1.Cmd(frame.Cmd) {
			case framev1.Cmd_CMD_EVENT_PUSH:
				var push eventv1.EventPush
				if err := proto.Unmarshal(frame.Body, &push); err != nil {
					c.log.Warn("imcli 解析 EVENT_PUSH 失败", "err", err)
					continue
				}
				for _, ev := range push.Events {
					if ev == nil {
						continue
					}
					select {
					case c.events <- ev:
					default:
						c.log.Warn("imcli 事件缓冲已满，丢弃事件", "cid", ev.GetCid(), "channel_seq", ev.GetChannelSeq(), "user_seq", ev.GetUserSeq())
					}
				}
			case framev1.Cmd_CMD_KICK:
				var kick framev1.KickNotify
				if err := proto.Unmarshal(frame.Body, &kick); err != nil {
					c.log.Warn("imcli 解析 KICK 失败", "err", err)
					continue
				}
				select {
				case c.kicks <- &kick:
				default:
				}
			default:
				c.log.Debug("imcli 收到未处理的推送帧", "cmd", frame.Cmd)
			}
		}
	}
}

// Request 发送一条请求并等待响应。
func (c *Client) Request(ctx context.Context, cmd framev1.Cmd, reqMsg, respMsg proto.Message) error {
	if c == nil || c.conn == nil {
		return errors.New("client: Client 未初始化")
	}
	return c.conn.Request(ctx, cmd, reqMsg, respMsg)
}

func (c *Client) pingLoop() {
	interval := 30 * time.Second
	if c.auth != nil && c.auth.GetHeartbeatSec() > 0 {
		interval = time.Duration(c.auth.GetHeartbeatSec()) * time.Second
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-c.baseCtx.Done():
			return
		case <-c.Done():
			return
		case <-t.C:
		}
		ctx, cancel := context.WithTimeout(c.baseCtx, 10*time.Second)
		err := c.Ping(ctx)
		cancel()
		if err == nil {
			continue
		}
		select {
		case <-c.Done():
			return
		default:
		}
		c.log.Warn("imcli PING 失败，关闭连接", "err", err)
		_ = c.conn.CloseNow()
		return
	}
}

// Close 正常关闭连接。
func (c *Client) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	c.baseCancel()
	return c.conn.Close()
}

// Ping 发送一次 PING。
func (c *Client) Ping(ctx context.Context) error {
	return c.Request(ctx, framev1.Cmd_CMD_PING, nil, nil)
}

// Logout 发送 LOGOUT。
func (c *Client) Logout(ctx context.Context) error {
	return c.Request(ctx, framev1.Cmd_CMD_LOGOUT, nil, nil)
}

// SendMsg 发送 SEND_MSG。
func (c *Client) SendMsg(ctx context.Context, req *messagev1.SendMsgReq) (*messagev1.SendMsgResp, error) {
	resp := &messagev1.SendMsgResp{}
	if err := c.Request(ctx, framev1.Cmd_CMD_SEND_MSG, req, resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// SendText 发送一条文本消息。
func (c *Client) SendText(ctx context.Context, cid, text, clientMsgID string) (*messagev1.SendMsgResp, error) {
	content, err := proto.Marshal(&messagev1.TextContent{Text: text})
	if err != nil {
		return nil, fmt.Errorf("client: 序列化文本内容: %w", err)
	}
	return c.SendMsg(ctx, &messagev1.SendMsgReq{
		Cid: cid, Type: messagev1.MsgType_MSG_TEXT,
		Content: content, ClientMsgId: clientMsgID,
	})
}

// MarkRead 上报已读位置。
func (c *Client) MarkRead(ctx context.Context, cid string, seq uint64) (*messagev1.MarkReadResp, error) {
	resp := &messagev1.MarkReadResp{}
	if err := c.Request(ctx, framev1.Cmd_CMD_MARK_READ, &messagev1.MarkReadReq{Cid: cid, Seq: seq}, resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// SetConvSettings 设置会话置顶/免打扰。
func (c *Client) SetConvSettings(ctx context.Context, cid string, pinned, muted bool) error {
	return c.Request(ctx, framev1.Cmd_CMD_SET_CONV_SETTINGS, &channelv1.SetConvSettingsReq{
		Cid: cid, Pinned: pinned, Muted: muted,
	}, nil)
}

// SyncUserEvents 拉取用户事件。
func (c *Client) SyncUserEvents(ctx context.Context, sinceSeq uint64, limit uint32) (*syncv1.SyncUserEventsResp, error) {
	resp := &syncv1.SyncUserEventsResp{}
	req := &syncv1.SyncUserEventsReq{SinceSeq: sinceSeq, Limit: limit}
	if err := c.Request(ctx, framev1.Cmd_CMD_SYNC_USER_EVENTS, req, resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// SyncChannelEvents 拉取会话事件。
func (c *Client) SyncChannelEvents(ctx context.Context, cid string, afterSeq uint64, limit uint32) (*syncv1.SyncChannelEventsResp, error) {
	resp := &syncv1.SyncChannelEventsResp{}
	req := &syncv1.SyncChannelEventsReq{Cid: cid, AfterSeq: afterSeq, Limit: limit}
	if err := c.Request(ctx, framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS, req, resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// SyncConversations 拉取会话摘要。
func (c *Client) SyncConversations(ctx context.Context, sinceTs int64, cursor string, limit uint32) (*syncv1.SyncConversationsResp, error) {
	resp := &syncv1.SyncConversationsResp{}
	req := &syncv1.SyncConversationsReq{SinceTs: sinceTs, Cursor: cursor, Limit: limit}
	if err := c.Request(ctx, framev1.Cmd_CMD_SYNC_CONVERSATIONS, req, resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// CreateConversation 创建单聊会话。
func (c *Client) CreateConversation(ctx context.Context, peerUID string) (*channelv1.Conversation, error) {
	resp := &channelv1.Conversation{}
	req := &channelv1.CreateConversationReq{PeerUid: peerUID}
	if err := c.Request(ctx, framev1.Cmd_CMD_CREATE_CONVERSATION, req, resp); err != nil {
		return nil, err
	}
	return resp, nil
}
