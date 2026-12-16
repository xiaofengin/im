// Package client 是 imcli 使用的临时 WebSocket 协议客户端（P3-14）。
//
// 直接按 docs/design/protocol.md 实现：二进制 WebSocket 帧（subprotocol
// im.v1）、AUTH 握手、按 req_id 匹配请求/响应、EVENT_PUSH 事件分发、PING
// 心跳与关闭码解析。P4 完成后 imcli 会切换到 Go Core SDK（P4-17），本包
// 届时删除。
package client

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/coder/websocket"
	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
	"github.com/xiaofeng/im/server/internal/gateway/framecode"
)

const (
	// Subprotocol 是网关要求的 WebSocket 子协议。
	Subprotocol = "im.v1"
	// ProtoVersion 是当前客户端实现的协议版本。
	ProtoVersion = 1
	// maxDownlinkBytes 是下行帧上限：协议约定下行批量事件最大 1MB，这里留出余量。
	maxDownlinkBytes    = 2 << 20
	defaultReqTimeout   = 10 * time.Second
	defaultDialTimeout  = 10 * time.Second
	defaultEventsBuffer = 4096
)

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
	// EventsBuffer 是事件通道缓冲大小，默认 4096。
	EventsBuffer int
	Logger       *slog.Logger
}

// RPCError 是服务端返回的业务错误帧（code != 0）。
type RPCError struct {
	Cmd  framev1.Cmd
	Code commonv1.Code
	Msg  string
}

func (e *RPCError) Error() string {
	name := e.Code.String()
	return fmt.Sprintf("cmd %d (%s) 失败: code=%d(%s) msg=%s", uint32(e.Cmd), e.Cmd.String(), int32(e.Code), name, e.Msg)
}

// CloseError 表示连接被关闭（携带 WebSocket 关闭码与原因）。
type CloseError struct {
	Code   websocket.StatusCode
	Reason string
}

func (e *CloseError) Error() string {
	return fmt.Sprintf("连接关闭: code=%d reason=%s", e.Code, e.Reason)
}

type rpcResult struct {
	frame *framev1.Frame
	err   error
}

// Client 是单条 WebSocket 连接上的协议客户端，并发安全（请求可并发）。
type Client struct {
	conn *websocket.Conn
	cfg  Config
	log  *slog.Logger

	auth *framev1.AuthResp

	nextReqID atomic.Uint64
	writeMu   sync.Mutex

	pendingMu sync.Mutex
	pending   map[uint64]chan rpcResult
	closed    bool
	loopErr   error

	events chan *eventv1.Event
	kicks  chan *framev1.KickNotify
	done   chan struct{}

	baseCtx    context.Context
	baseCancel context.CancelFunc
	closeOnce  sync.Once
}

// Dial 建立 WebSocket 连接并完成 AUTH 握手。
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

	dialCtx := ctx
	var dialCancel context.CancelFunc
	if _, ok := ctx.Deadline(); !ok {
		dialCtx, dialCancel = context.WithTimeout(ctx, cfg.DialTimeout)
	}
	conn, _, err := websocket.Dial(dialCtx, cfg.URL, &websocket.DialOptions{
		Subprotocols: []string{Subprotocol},
	})
	if dialCancel != nil {
		dialCancel()
	}
	if err != nil {
		return nil, fmt.Errorf("client: 连接 %s: %w", cfg.URL, err)
	}
	conn.SetReadLimit(maxDownlinkBytes)

	baseCtx, baseCancel := context.WithCancel(context.Background())
	c := &Client{
		conn:       conn,
		cfg:        cfg,
		log:        cfg.Logger,
		pending:    make(map[uint64]chan rpcResult),
		events:     make(chan *eventv1.Event, cfg.EventsBuffer),
		kicks:      make(chan *framev1.KickNotify, 1),
		done:       make(chan struct{}),
		baseCtx:    baseCtx,
		baseCancel: baseCancel,
	}
	go c.readLoop()

	authCtx, cancel := context.WithTimeout(ctx, cfg.RequestTimeout)
	defer cancel()
	authResp := &framev1.AuthResp{}
	req := &framev1.AuthReq{
		Token:        cfg.Token,
		DeviceId:     cfg.DeviceID,
		Platform:     cfg.Platform,
		DeviceName:   cfg.DeviceName,
		AppVersion:   cfg.AppVersion,
		SdkVersion:   cfg.SDKVersion,
		ProtoVersion: cfg.ProtoVersion,
	}
	if err := c.Request(authCtx, framev1.Cmd_CMD_AUTH, req, authResp); err != nil {
		c.abort()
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

// Events 返回服务端推送的事件流（EVENT_PUSH 拆包后的事件），读循环结束时关闭。
func (c *Client) Events() <-chan *eventv1.Event { return c.events }

// Kicks 返回 KICK 通知（缓冲 1）。
func (c *Client) Kicks() <-chan *framev1.KickNotify { return c.kicks }

// Done 在连接读循环结束时关闭。
func (c *Client) Done() <-chan struct{} { return c.done }

// Err 返回连接结束的原因（正常关闭时为 *CloseError；未结束为 nil）。
func (c *Client) Err() error {
	if c == nil {
		return nil
	}
	c.pendingMu.Lock()
	defer c.pendingMu.Unlock()
	return c.loopErr
}

func (c *Client) readLoop() {
	var loopErr error
	defer func() {
		if loopErr == nil {
			loopErr = &CloseError{Code: websocket.StatusNormalClosure, Reason: "closed"}
		}
		c.pendingMu.Lock()
		c.closed = true
		c.loopErr = loopErr
		for id, ch := range c.pending {
			delete(c.pending, id)
			select {
			case ch <- rpcResult{err: loopErr}:
			default:
			}
		}
		close(c.done)
		close(c.events)
		close(c.kicks)
		c.pendingMu.Unlock()
	}()

	for {
		typ, data, err := c.conn.Read(c.baseCtx)
		if err != nil {
			loopErr = classifyClose(err)
			return
		}
		if typ != websocket.MessageBinary {
			c.log.Warn("imcli 收到非二进制帧，忽略", "type", typ)
			continue
		}
		f, err := framecode.UnmarshalLimit(data, maxDownlinkBytes)
		if err != nil {
			c.log.Warn("imcli 解析下行帧失败", "err", err)
			continue
		}
		c.dispatch(f)
	}
}

func classifyClose(err error) error {
	if err == nil {
		return nil
	}
	var ce websocket.CloseError
	if errors.As(err, &ce) {
		return &CloseError{Code: ce.Code, Reason: ce.Reason}
	}
	code := websocket.CloseStatus(err)
	if code == -1 {
		code = websocket.StatusAbnormalClosure
	}
	return &CloseError{Code: code, Reason: err.Error()}
}

func (c *Client) dispatch(f *framev1.Frame) {
	if f == nil {
		return
	}
	if f.Flags&uint32(framev1.FrameFlag_FLAG_RESPONSE) != 0 || f.ReqId != 0 {
		c.pendingMu.Lock()
		ch, ok := c.pending[f.ReqId]
		if ok {
			delete(c.pending, f.ReqId)
		}
		c.pendingMu.Unlock()
		if ok {
			select {
			case ch <- rpcResult{frame: f}:
			default:
			}
			return
		}
		if f.Flags&uint32(framev1.FrameFlag_FLAG_RESPONSE) != 0 {
			c.log.Debug("imcli 收到未知 req_id 的响应", "req_id", f.ReqId, "cmd", f.Cmd)
			return
		}
	}

	switch framev1.Cmd(f.Cmd) {
	case framev1.Cmd_CMD_EVENT_PUSH:
		var push eventv1.EventPush
		if err := proto.Unmarshal(f.Body, &push); err != nil {
			c.log.Warn("imcli 解析 EVENT_PUSH 失败", "err", err)
			return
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
		var kn framev1.KickNotify
		if err := proto.Unmarshal(f.Body, &kn); err != nil {
			c.log.Warn("imcli 解析 KICK 失败", "err", err)
			return
		}
		select {
		case c.kicks <- &kn:
		default:
		}
	default:
		c.log.Debug("imcli 收到未处理的推送帧", "cmd", f.Cmd)
	}
}

func (c *Client) writeFrame(ctx context.Context, f *framev1.Frame) error {
	data, err := framecode.Marshal(f)
	if err != nil {
		return fmt.Errorf("client: 编码帧: %w", err)
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if err := c.conn.Write(ctx, websocket.MessageBinary, data); err != nil {
		return fmt.Errorf("client: 写帧: %w", err)
	}
	return nil
}

// Request 发送一条请求并等待同 req_id 的响应。响应 code != 0 返回 *RPCError。
func (c *Client) Request(ctx context.Context, cmd framev1.Cmd, reqMsg, respMsg proto.Message) error {
	if c == nil || c.conn == nil {
		return errors.New("client: Client 未初始化")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if _, ok := ctx.Deadline(); !ok && c.cfg.RequestTimeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, c.cfg.RequestTimeout)
		defer cancel()
	}
	var body []byte
	if reqMsg != nil {
		var err error
		body, err = proto.Marshal(reqMsg)
		if err != nil {
			return fmt.Errorf("client: 序列化请求: %w", err)
		}
	}
	reqID := c.nextReqID.Add(1)
	ch := make(chan rpcResult, 1)
	c.pendingMu.Lock()
	if c.closed {
		err := c.loopErr
		c.pendingMu.Unlock()
		if err == nil {
			err = errors.New("client: 连接已关闭")
		}
		return err
	}
	c.pending[reqID] = ch
	c.pendingMu.Unlock()

	f := &framev1.Frame{Cmd: uint32(cmd), ReqId: reqID, Body: body}
	if err := c.writeFrame(ctx, f); err != nil {
		c.pendingMu.Lock()
		delete(c.pending, reqID)
		c.pendingMu.Unlock()
		return err
	}

	select {
	case <-ctx.Done():
		c.pendingMu.Lock()
		delete(c.pending, reqID)
		c.pendingMu.Unlock()
		return ctx.Err()
	case res := <-ch:
		if res.err != nil {
			return res.err
		}
		if res.frame == nil {
			return errors.New("client: 收到空响应")
		}
		if res.frame.Code != 0 {
			return &RPCError{
				Cmd:  cmd,
				Code: commonv1.Code(res.frame.Code),
				Msg:  res.frame.Msg,
			}
		}
		if respMsg != nil && len(res.frame.Body) > 0 {
			if err := proto.Unmarshal(res.frame.Body, respMsg); err != nil {
				return fmt.Errorf("client: 解析响应: %w", err)
			}
		}
		return nil
	}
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
		case <-c.done:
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
		case <-c.done:
			return
		default:
		}
		c.log.Warn("imcli PING 失败，关闭连接", "err", err)
		_ = c.conn.CloseNow()
		return
	}
}

// abort 强制关闭底层连接（不等待关闭握手）。
func (c *Client) abort() {
	c.baseCancel()
	if c.conn != nil {
		_ = c.conn.CloseNow()
	}
	select {
	case <-c.done:
	case <-time.After(2 * time.Second):
	}
}

// Close 发送正常关闭帧并关闭客户端。可重复调用。
func (c *Client) Close() error {
	if c == nil || c.conn == nil {
		return nil
	}
	var closeErr error
	c.closeOnce.Do(func() {
		closeErr = c.conn.Close(websocket.StatusNormalClosure, "bye")
		c.baseCancel()
		select {
		case <-c.done:
		case <-time.After(2 * time.Second):
			_ = c.conn.CloseNow()
		}
	})
	return closeErr
}

// Ping 发送一次 PING 请求。
func (c *Client) Ping(ctx context.Context) error {
	return c.Request(ctx, framev1.Cmd_CMD_PING, nil, nil)
}

// Logout 发送 LOGOUT 请求（服务端随后以 1000 关闭连接）。
func (c *Client) Logout(ctx context.Context) error {
	return c.Request(ctx, framev1.Cmd_CMD_LOGOUT, nil, nil)
}

// SendMsg 发送 SEND_MSG 请求。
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
		Cid:         cid,
		Type:        messagev1.MsgType_MSG_TEXT,
		Content:     content,
		ClientMsgId: clientMsgID,
	})
}

// MarkRead 上报已读位置（MARK_READ，cmd 205）。
func (c *Client) MarkRead(ctx context.Context, cid string, seq uint64) (*messagev1.MarkReadResp, error) {
	resp := &messagev1.MarkReadResp{}
	if err := c.Request(ctx, framev1.Cmd_CMD_MARK_READ, &messagev1.MarkReadReq{Cid: cid, Seq: seq}, resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// SetConvSettings 设置会话置顶/免打扰（SET_CONV_SETTINGS，cmd 500）。
func (c *Client) SetConvSettings(ctx context.Context, cid string, pinned, muted bool) error {
	return c.Request(ctx, framev1.Cmd_CMD_SET_CONV_SETTINGS, &channelv1.SetConvSettingsReq{
		Cid: cid, Pinned: pinned, Muted: muted,
	}, nil)
}

// SyncUserEvents 拉取用户事件（SYNC_USER_EVENTS，cmd 300）。
func (c *Client) SyncUserEvents(ctx context.Context, sinceSeq uint64, limit uint32) (*syncv1.SyncUserEventsResp, error) {
	resp := &syncv1.SyncUserEventsResp{}
	req := &syncv1.SyncUserEventsReq{SinceSeq: sinceSeq, Limit: limit}
	if err := c.Request(ctx, framev1.Cmd_CMD_SYNC_USER_EVENTS, req, resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// SyncChannelEvents 拉取会话事件（SYNC_CHANNEL_EVENTS，cmd 301）。
func (c *Client) SyncChannelEvents(ctx context.Context, cid string, afterSeq uint64, limit uint32) (*syncv1.SyncChannelEventsResp, error) {
	resp := &syncv1.SyncChannelEventsResp{}
	req := &syncv1.SyncChannelEventsReq{Cid: cid, AfterSeq: afterSeq, Limit: limit}
	if err := c.Request(ctx, framev1.Cmd_CMD_SYNC_CHANNEL_EVENTS, req, resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// SyncConversations 拉取会话摘要（SYNC_CONVERSATIONS，cmd 302）。
func (c *Client) SyncConversations(ctx context.Context, sinceTs int64, cursor string, limit uint32) (*syncv1.SyncConversationsResp, error) {
	resp := &syncv1.SyncConversationsResp{}
	req := &syncv1.SyncConversationsReq{SinceTs: sinceTs, Cursor: cursor, Limit: limit}
	if err := c.Request(ctx, framev1.Cmd_CMD_SYNC_CONVERSATIONS, req, resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// CreateConversation 创建单聊会话（CREATE_CONVERSATION，cmd 501）。
// 服务端在 P7-2 之前可能返回 10005（不支持的命令）。
func (c *Client) CreateConversation(ctx context.Context, peerUID string) (*channelv1.Conversation, error) {
	resp := &channelv1.Conversation{}
	req := &channelv1.CreateConversationReq{PeerUid: peerUID}
	if err := c.Request(ctx, framev1.Cmd_CMD_CREATE_CONVERSATION, req, resp); err != nil {
		return nil, err
	}
	return resp, nil
}
