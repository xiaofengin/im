package client

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/xiaofeng/im/sdk/core/sender"
	"github.com/xiaofeng/im/sdk/core/store"
	"github.com/xiaofeng/im/sdk/core/syncer"
	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
)

// Attachment 描述图片、语音、视频和文件内容。
type Attachment struct {
	URL        string
	ThumbURL   string
	CoverURL   string
	Name       string
	Mime       string
	Format     string
	Width      uint32
	Height     uint32
	Size       uint64
	DurationMS uint32
}

// SendMessageReq 是业务发送请求。
type SendMessageReq struct {
	CID         string
	Type        messagev1.MsgType
	Text        string
	Attachment  *Attachment
	CustomType  string
	CustomData  []byte
	Extra       []byte
	ClientMsgID string
	LocalExtra  []byte
}

// GetMessagesReq 是本地或远程历史分页请求。
type GetMessagesReq struct {
	CID       string
	AnchorSeq uint64
	Direction string
	Limit     int
}

// Client 提供会话、消息和设置业务接口。
type Client struct {
	requester syncer.Requester
	store     *store.Store
	sender    *sender.Sender
	syncer    *syncer.Syncer
}

// NewClient 创建业务客户端。
func NewClient(requester syncer.Requester, st *store.Store, snd *sender.Sender, sync *syncer.Syncer) (*Client, error) {
	if requester == nil || st == nil || snd == nil || sync == nil {
		return nil, errors.New("client: requester、store、sender、syncer 均不能为空")
	}
	return &Client{requester: requester, store: st, sender: snd, syncer: sync}, nil
}

// GetConversations 拉取一页会话摘要并写入本地。
func (c *Client) GetConversations(ctx context.Context, req *syncv1.SyncConversationsReq) (*syncv1.SyncConversationsResp, error) {
	if c == nil {
		return nil, errors.New("client: 未初始化")
	}
	if req == nil {
		req = &syncv1.SyncConversationsReq{}
	}
	if req.Limit == 0 || req.Limit > 200 {
		req.Limit = 200
	}
	resp := &syncv1.SyncConversationsResp{}
	if err := c.requester.Request(ctx, framev1.Cmd_CMD_SYNC_CONVERSATIONS, req, resp); err != nil {
		return nil, err
	}
	for _, conv := range resp.Conversations {
		if conv != nil {
			if err := c.syncer.SaveConversation(ctx, conv); err != nil {
				return nil, err
			}
		}
	}
	return resp, nil
}

// GetConversation 拉取并保存单个会话摘要。
func (c *Client) GetConversation(ctx context.Context, cid string) (*channelv1.Conversation, error) {
	if c == nil || cid == "" {
		return nil, errors.New("client: cid 不能为空")
	}
	resp := &channelv1.Conversation{}
	if err := c.requester.Request(ctx, framev1.Cmd_CMD_GET_CONVERSATION, &channelv1.GetConversationReq{Cid: cid}, resp); err != nil {
		return nil, err
	}
	if err := c.syncer.SaveConversation(ctx, resp); err != nil {
		return nil, err
	}
	return resp, nil
}

// GetMessagesLocal 只查询本地历史，不发起网络请求。
func (c *Client) GetMessagesLocal(ctx context.Context, req GetMessagesReq) ([]store.Message, error) {
	if c == nil {
		return nil, errors.New("client: 未初始化")
	}
	if req.Direction == "" {
		req.Direction = "BEFORE"
	}
	return c.store.PageMessages(ctx, req.CID, req.AnchorSeq, req.Direction, req.Limit)
}

// GetMessagesRemote 拉取服务端消息并写入本地后返回同页数据。
func (c *Client) GetMessagesRemote(ctx context.Context, req GetMessagesReq) ([]store.Message, error) {
	if c == nil {
		return nil, errors.New("client: 未初始化")
	}
	if req.Direction == "" {
		req.Direction = "BEFORE"
	}
	direction := syncv1.PageDirection_PAGE_BEFORE
	if req.Direction == "AFTER" {
		direction = syncv1.PageDirection_PAGE_AFTER
	}
	resp := &syncv1.GetMessagesResp{}
	if err := c.requester.Request(ctx, framev1.Cmd_CMD_GET_MESSAGES, &syncv1.GetMessagesReq{
		Cid: req.CID, AnchorSeq: req.AnchorSeq, Direction: direction, Limit: uint32(req.Limit),
	}, resp); err != nil {
		return nil, err
	}
	if err := c.syncer.SaveMessages(ctx, resp.Messages); err != nil {
		return nil, err
	}
	return c.store.PageMessages(ctx, req.CID, req.AnchorSeq, req.Direction, req.Limit)
}

// SendMessage 构造 protobuf 内容并调用串行发送器。
func (c *Client) SendMessage(ctx context.Context, req SendMessageReq) (sender.Result, error) {
	if c == nil {
		return sender.Result{Code: sender.CodeInvalidArgument, SendStatus: 2}, errors.New("client: 未初始化")
	}
	content, err := messageContent(req)
	if err != nil {
		return sender.Result{Code: sender.CodeInvalidArgument, SendStatus: 2, Err: err}, err
	}
	return c.sender.Send(ctx, sender.Request{
		CID: req.CID, Type: req.Type, Content: content,
		ClientMsgID: req.ClientMsgID, LocalExtra: req.LocalExtra,
	}), nil
}

func messageContent(req SendMessageReq) ([]byte, error) {
	if req.CID == "" {
		return nil, errors.New("client: cid 不能为空")
	}
	var msg proto.Message
	switch req.Type {
	case messagev1.MsgType_MSG_TEXT:
		msg = &messagev1.TextContent{Text: req.Text, Extra: req.Extra}
	case messagev1.MsgType_MSG_IMAGE:
		a := req.Attachment
		if a == nil {
			return nil, errors.New("client: 图片附件不能为空")
		}
		msg = &messagev1.ImageContent{Url: a.URL, ThumbUrl: a.ThumbURL, Width: a.Width, Height: a.Height,
			Size: a.Size, Format: a.Format, Extra: req.Extra}
	case messagev1.MsgType_MSG_VOICE:
		a := req.Attachment
		if a == nil {
			return nil, errors.New("client: 语音附件不能为空")
		}
		msg = &messagev1.VoiceContent{Url: a.URL, DurationMs: a.DurationMS, Size: a.Size, Format: a.Format, Extra: req.Extra}
	case messagev1.MsgType_MSG_VIDEO:
		a := req.Attachment
		if a == nil {
			return nil, errors.New("client: 视频附件不能为空")
		}
		msg = &messagev1.VideoContent{Url: a.URL, CoverUrl: a.CoverURL, DurationMs: a.DurationMS,
			Width: a.Width, Height: a.Height, Size: a.Size, Extra: req.Extra}
	case messagev1.MsgType_MSG_FILE:
		a := req.Attachment
		if a == nil {
			return nil, errors.New("client: 文件附件不能为空")
		}
		msg = &messagev1.FileContent{Url: a.URL, Name: a.Name, Size: a.Size, Mime: a.Mime, Extra: req.Extra}
	case messagev1.MsgType_MSG_COMMAND:
		msg = &messagev1.CommandContent{Text: req.Text, Data: req.CustomData, Extra: req.Extra}
	case messagev1.MsgType_MSG_CUSTOM:
		msg = &messagev1.CustomContent{CustomType: req.CustomType, Data: req.CustomData, Extra: req.Extra}
	default:
		return nil, fmt.Errorf("client: 不支持的消息类型 %s", req.Type)
	}
	data, err := proto.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("client: 编码消息内容: %w", err)
	}
	return data, nil
}

// MarkRead 上报已读，成功后更新本地已读位置。
func (c *Client) MarkRead(ctx context.Context, cid string, seq uint64) (*messagev1.MarkReadResp, error) {
	if c == nil || cid == "" {
		return nil, errors.New("client: cid 不能为空")
	}
	resp := &messagev1.MarkReadResp{}
	if err := c.requester.Request(ctx, framev1.Cmd_CMD_MARK_READ, &messagev1.MarkReadReq{Cid: cid, Seq: seq}, resp); err != nil {
		return nil, err
	}
	conv, err := c.conversation(ctx, cid)
	if err != nil {
		return nil, err
	}
	conv.ReadSeq = resp.ReadSeq
	if seq >= conv.MaxSeq {
		conv.ReadMsgIndex = conv.MsgCount
	} else if msg, err := c.store.GetMessage(ctx, cid, seq); err == nil {
		conv.ReadMsgIndex = msg.MsgIndex
	}
	if err := c.store.UpsertConversation(ctx, conv); err != nil {
		return nil, err
	}
	return resp, nil
}

// MarkConversationReadLocally 只清零本地未读，不发起网络请求。
func (c *Client) MarkConversationReadLocally(ctx context.Context, cid string) error {
	if c == nil || cid == "" {
		return errors.New("client: cid 不能为空")
	}
	conv, err := c.conversation(ctx, cid)
	if err != nil {
		return err
	}
	conv.ReadSeq, conv.ReadMsgIndex = conv.MaxSeq, conv.MsgCount
	return c.store.UpsertConversation(ctx, conv)
}

// SetConversationPinned 设置置顶。
func (c *Client) SetConversationPinned(ctx context.Context, cid string, pinned bool) error {
	return c.setSettings(ctx, cid, &pinned, nil)
}

// SetConversationMuted 设置免打扰。
func (c *Client) SetConversationMuted(ctx context.Context, cid string, muted bool) error {
	return c.setSettings(ctx, cid, nil, &muted)
}

func (c *Client) setSettings(ctx context.Context, cid string, pinned, muted *bool) error {
	if c == nil || cid == "" {
		return errors.New("client: cid 不能为空")
	}
	conv, err := c.conversation(ctx, cid)
	if err != nil {
		return err
	}
	wasPinned := conv.Pinned
	if pinned != nil {
		conv.Pinned = *pinned
	}
	if muted != nil {
		conv.Muted = *muted
	}
	if err := c.requester.Request(ctx, framev1.Cmd_CMD_SET_CONV_SETTINGS,
		&channelv1.SetConvSettingsReq{Cid: cid, Pinned: conv.Pinned, Muted: conv.Muted}, nil); err != nil {
		return err
	}
	if pinned != nil && !*pinned {
		conv.PinnedAt = 0
	} else if pinned != nil && *pinned && !wasPinned {
		conv.PinnedAt = time.Now().UnixMilli()
	}
	return c.store.UpsertConversation(ctx, conv)
}

// SearchLocal 搜索本地消息。
func (c *Client) SearchLocal(ctx context.Context, req store.SearchRequest) ([]store.Message, error) {
	if c == nil {
		return nil, errors.New("client: 未初始化")
	}
	return c.store.SearchLocal(ctx, req)
}

func (c *Client) conversation(ctx context.Context, cid string) (*store.Conversation, error) {
	conv, err := c.store.GetConversation(ctx, cid)
	if errors.Is(err, sql.ErrNoRows) {
		return &store.Conversation{CID: cid, StartSeq: 1}, nil
	}
	return conv, err
}
