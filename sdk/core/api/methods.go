package api

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	"github.com/xiaofeng/im/sdk/core/client"
	"github.com/xiaofeng/im/sdk/core/sender"
	"github.com/xiaofeng/im/sdk/core/store"
	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
)

// GetConversations 获取会话分页。
func (c *Client) GetConversations(reqPB []byte, cb Callback) {
	var req syncv1.SyncConversationsReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	go func() {
		resp, err := c.business.GetConversations(context.Background(), &req)
		if err != nil {
			fail(cb, 1001, err)
			return
		}
		success(cb, resp)
	}()
}

// GetConversation 获取单个会话。
func (c *Client) GetConversation(reqPB []byte, cb Callback) {
	var req channelv1.GetConversationReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	go func() {
		resp, err := c.business.GetConversation(context.Background(), req.Cid)
		if err != nil {
			fail(cb, 1001, err)
			return
		}
		success(cb, resp)
	}()
}

// CreateConversation 创建或恢复单聊会话。
func (c *Client) CreateConversation(reqPB []byte, cb Callback) {
	var req channelv1.CreateConversationReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	go func() {
		resp := &channelv1.Conversation{}
		if err := c.conn.Request(context.Background(), framev1.Cmd_CMD_CREATE_CONVERSATION, &req, resp); err != nil {
			fail(cb, 1001, err)
			return
		}
		if err := c.sync.SaveConversation(context.Background(), resp); err != nil {
			fail(cb, 1005, err)
			return
		}
		success(cb, resp)
	}()
}

// GetMessagesLocal 只查询本地历史。
func (c *Client) GetMessagesLocal(reqPB []byte, cb Callback) {
	var req syncv1.GetMessagesReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	go func() {
		messages, err := c.business.GetMessagesLocal(context.Background(), client.GetMessagesReq{
			CID: req.Cid, AnchorSeq: req.AnchorSeq, Direction: directionString(req.Direction), Limit: int(req.Limit),
		})
		if err != nil {
			fail(cb, 1001, err)
			return
		}
		success(cb, &syncv1.GetMessagesResp{Messages: toProtoMessages(messages)})
	}()
}

// GetMessagesRemote 拉取远端历史并落库。
func (c *Client) GetMessagesRemote(reqPB []byte, cb Callback) {
	var req syncv1.GetMessagesReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	go func() {
		resp := &syncv1.GetMessagesResp{}
		if err := c.conn.Request(context.Background(), framev1.Cmd_CMD_GET_MESSAGES, &req, resp); err != nil {
			fail(cb, 1001, err)
			return
		}
		if err := c.sync.SaveMessages(context.Background(), resp.Messages); err != nil {
			fail(cb, 1005, err)
			return
		}
		success(cb, resp)
	}()
}

// SendMessage 发送消息并立即返回 client_msg_id。
func (c *Client) SendMessage(reqPB []byte, cb Callback) string {
	var req messagev1.SendMsgReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return ""
	}
	if req.ClientMsgId == "" {
		id, err := uuid.NewV7()
		if err != nil {
			fail(cb, 1007, err)
			return ""
		}
		req.ClientMsgId = id.String()
	}
	go func() {
		result := c.sender.Send(context.Background(), sender.Request{
			CID: req.Cid, Type: req.Type, Content: req.Content, ClientMsgID: req.ClientMsgId,
		})
		if result.Err != nil {
			fail(cb, result.Code, result.Err)
			return
		}
		success(cb, &messagev1.SendMsgResp{
			Cid: req.Cid, Seq: result.Seq, MsgId: result.MsgID,
			CreatedAt: result.CreatedAt, ClientMsgId: req.ClientMsgId,
		})
	}()
	return req.ClientMsgId
}

// EditMessage 编辑消息。
func (c *Client) EditMessage(reqPB []byte, cb Callback) {
	var req messagev1.EditMsgReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	go c.simpleRequest(framev1.Cmd_CMD_EDIT_MSG, &req, &messagev1.EditMsgResp{}, cb)
}

// RecallMessage 撤回消息。
func (c *Client) RecallMessage(reqPB []byte, cb Callback) {
	var req messagev1.RecallMsgReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	go c.simpleRequest(framev1.Cmd_CMD_RECALL_MSG, &req, &messagev1.RecallMsgResp{}, cb)
}

// DeleteMessage 删除消息。
func (c *Client) DeleteMessage(reqPB []byte, cb Callback) {
	var req messagev1.DeleteMsgReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	go c.simpleRequest(framev1.Cmd_CMD_DELETE_MSG, &req, &messagev1.DeleteMsgResp{}, cb)
}

// ClearHistory 清空当前用户的会话历史。
func (c *Client) ClearHistory(reqPB []byte, cb Callback) {
	var req messagev1.ClearHistoryReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	go c.simpleRequest(framev1.Cmd_CMD_CLEAR_HISTORY, &req, &messagev1.ClearHistoryResp{}, cb)
}

// MarkRead 上报已读。
func (c *Client) MarkRead(reqPB []byte, cb Callback) {
	var req messagev1.MarkReadReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	go func() {
		resp, err := c.business.MarkRead(context.Background(), req.Cid, req.Seq)
		if err != nil {
			fail(cb, 1001, err)
			return
		}
		success(cb, resp)
	}()
}

// SetConversationPinned 设置置顶。
func (c *Client) SetConversationPinned(reqPB []byte, cb Callback) {
	var req channelv1.SetConvSettingsReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	go func() {
		if err := c.business.SetConversationPinned(context.Background(), req.Cid, req.Pinned); err != nil {
			fail(cb, 1001, err)
			return
		}
		success(cb, nil)
	}()
}

// SetConversationMuted 设置免打扰。
func (c *Client) SetConversationMuted(reqPB []byte, cb Callback) {
	var req channelv1.SetConvSettingsReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	go func() {
		if err := c.business.SetConversationMuted(context.Background(), req.Cid, req.Muted); err != nil {
			fail(cb, 1001, err)
			return
		}
		success(cb, nil)
	}()
}

// SearchLocal 本地全文搜索。
func (c *Client) SearchLocal(reqPB []byte, cb Callback) {
	var req messagev1.SearchLocalReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	go func() {
		messages, err := c.business.SearchLocal(context.Background(), store.SearchRequest{
			Keyword: req.Keyword, CID: req.Cid, SenderUID: req.SenderUid,
			MsgType: int(req.MsgType), Before: req.Before, After: req.After, Limit: int(req.Limit),
		})
		if err != nil {
			fail(cb, 1001, err)
			return
		}
		success(cb, &syncv1.GetMessagesResp{Messages: toProtoMessages(messages)})
	}()
}

func (c *Client) simpleRequest(cmd framev1.Cmd, req, resp proto.Message, cb Callback) {
	if err := c.conn.Request(context.Background(), cmd, req, resp); err != nil {
		fail(cb, 1001, err)
		return
	}
	success(cb, resp)
}

func directionString(direction syncv1.PageDirection) string {
	if direction == syncv1.PageDirection_PAGE_AFTER {
		return "AFTER"
	}
	return "BEFORE"
}

func toProtoMessages(messages []store.Message) []*messagev1.Message {
	out := make([]*messagev1.Message, 0, len(messages))
	for _, m := range messages {
		out = append(out, &messagev1.Message{
			Cid: m.CID, Seq: m.Seq, MsgId: m.MsgID, ClientMsgId: m.ClientMsgID,
			SenderUid: m.SenderUID, Type: messagev1.MsgType(m.Type), Content: m.Content,
			Status: messagev1.MsgStatus(m.Status), Version: uint32(m.Version),
			MsgIndex: m.MsgIndex, EditedAt: m.EditedAt, CreatedAt: m.CreatedAt,
		})
	}
	return out
}
