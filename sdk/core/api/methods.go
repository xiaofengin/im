package api

import (
	"context"
	"database/sql"
	"errors"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	"github.com/xiaofeng/im/sdk/core/client"
	"github.com/xiaofeng/im/sdk/core/protocol"
	"github.com/xiaofeng/im/sdk/core/sender"
	"github.com/xiaofeng/im/sdk/core/store"
	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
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
			failRPC(cb, 1001, err)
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
			failRPC(cb, 1001, err)
			return
		}
		success(cb, resp)
	}()
}

// CodeConvNotFound 是会话不存在的业务错误码（30001），UI 收到后应引导创建会话。
const CodeConvNotFound = int(commonv1.Code_CODE_CONV_NOT_FOUND)

// CreateConversation 创建或恢复单聊会话（cmd 501）。
// 成功后写入本地会话库再回调 Conversation；未登录/断连时回调本地错误码 1001 而不是 panic。
func (c *Client) CreateConversation(reqPB []byte, cb Callback) {
	var req channelv1.CreateConversationReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, sender.CodeInvalidArgument, err)
		return
	}
	c.mu.RLock()
	pc, syncerSvc := c.conn, c.sync
	c.mu.RUnlock()
	if pc == nil || syncerSvc == nil {
		fail(cb, sender.CodeNetworkUnavailable, errors.New("api: 尚未登录或连接未建立，无法创建会话"))
		return
	}
	go func() {
		resp := &channelv1.Conversation{}
		if err := pc.Request(context.Background(), framev1.Cmd_CMD_CREATE_CONVERSATION, &req, resp); err != nil {
			var rpcErr *protocol.RPCError
			if errors.As(err, &rpcErr) {
				fail(cb, int(rpcErr.Code), err)
			} else {
				fail(cb, sender.CodeNetworkUnavailable, err)
			}
			return
		}
		if err := syncerSvc.SaveConversation(context.Background(), resp); err != nil {
			fail(cb, sender.CodeDatabase, err)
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
		dir := directionString(req.Direction)
		messages, err := c.business.GetMessagesLocal(context.Background(), client.GetMessagesReq{
			CID: req.Cid, AnchorSeq: req.AnchorSeq, Direction: dir, Limit: int(req.Limit),
		})
		if err != nil {
			failRPC(cb, 1001, err)
			return
		}
		resp := &syncv1.GetMessagesResp{Messages: toProtoMessages(messages)}
		if dir == "BEFORE" {
			resp.Expired = c.localRetentionExpired(req.Cid, req.AnchorSeq, messages)
		}
		success(cb, resp)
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
			failRPC(cb, 1001, err)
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
	go func() {
		resp := &messagev1.EditMsgResp{}
		if err := c.conn.Request(context.Background(), framev1.Cmd_CMD_EDIT_MSG, &req, resp); err != nil {
			failRPC(cb, 1001, err)
			return
		}
		st, err := c.localStore()
		if err == nil {
			err = applyLocalEdit(st, &req, resp)
		}
		if err != nil {
			fail(cb, 1005, err)
			return
		}
		success(cb, resp)
	}()
}

// RecallMessage 撤回消息。
func (c *Client) RecallMessage(reqPB []byte, cb Callback) {
	var req messagev1.RecallMsgReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	go func() {
		resp := &messagev1.RecallMsgResp{}
		if err := c.conn.Request(context.Background(), framev1.Cmd_CMD_RECALL_MSG, &req, resp); err != nil {
			failRPC(cb, 1001, err)
			return
		}
		st, err := c.localStore()
		if err == nil {
			err = st.SetMessageStatus(context.Background(), req.Cid, req.Seq, int(messagev1.MsgStatus_MSG_STATUS_RECALLED))
		}
		if err != nil {
			fail(cb, 1005, err)
			return
		}
		success(cb, resp)
	}()
}

// DeleteMessage 删除消息。
func (c *Client) DeleteMessage(reqPB []byte, cb Callback) {
	var req messagev1.DeleteMsgReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	go func() {
		resp := &messagev1.DeleteMsgResp{}
		if err := c.conn.Request(context.Background(), framev1.Cmd_CMD_DELETE_MSG, &req, resp); err != nil {
			failRPC(cb, 1001, err)
			return
		}
		st, err := c.localStore()
		if err == nil {
			for _, seq := range req.Seq {
				if req.Scope == messagev1.DeleteScope_DELETE_SCOPE_ALL {
					err = st.SetMessageStatus(context.Background(), req.Cid, seq, int(messagev1.MsgStatus_MSG_STATUS_DELETED))
				} else {
					err = st.HideMessage(context.Background(), req.Cid, seq)
				}
				if err != nil {
					break
				}
			}
		}
		if err != nil {
			fail(cb, 1005, err)
			return
		}
		success(cb, resp)
	}()
}

// ClearHistory 清空当前用户的会话历史。
func (c *Client) ClearHistory(reqPB []byte, cb Callback) {
	var req messagev1.ClearHistoryReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	go func() {
		resp := &messagev1.ClearHistoryResp{}
		if err := c.conn.Request(context.Background(), framev1.Cmd_CMD_CLEAR_HISTORY, &req, resp); err != nil {
			failRPC(cb, 1001, err)
			return
		}
		st, err := c.localStore()
		if err == nil {
			err = st.ClearHistory(context.Background(), req.Cid, resp.ClearSeq)
		}
		if err != nil {
			fail(cb, 1005, err)
			return
		}
		success(cb, resp)
	}()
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
			failRPC(cb, 1001, err)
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
			failRPC(cb, 1001, err)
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
			failRPC(cb, 1001, err)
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
			failRPC(cb, 1001, err)
			return
		}
		success(cb, &syncv1.GetMessagesResp{Messages: toProtoMessages(messages)})
	}()
}

// localRetentionExpired 判断本地历史是否已加载到服务端保留边界 min_seq 且本地无更早缓存消息。
func (c *Client) localRetentionExpired(cid string, anchorSeq uint64, page []store.Message) bool {
	st, err := c.localStore()
	if err != nil {
		return false
	}
	ctx := context.Background()
	conv, err := st.GetConversation(ctx, cid)
	if err != nil || conv == nil {
		return false
	}
	// StartSeq 必须真正代表服务端保留截断（而非用户自身 clear_seq）且 >1 才表示有更早消息被过期
	if conv.StartSeq <= 1 || conv.StartSeq <= conv.ClearSeq+1 {
		return false
	}
	earlier, err := st.PageMessages(ctx, cid, conv.StartSeq, "BEFORE", 1)
	if err != nil || len(earlier) > 0 {
		return false
	}
	if len(page) == 0 {
		return true
	}
	var minSeq uint64 = ^uint64(0)
	for _, m := range page {
		if m.Seq > 0 && m.Seq < minSeq {
			minSeq = m.Seq
		}
	}
	return minSeq <= conv.StartSeq || (anchorSeq > 0 && anchorSeq <= conv.StartSeq)
}

func (c *Client) localStore() (*store.Store, error) {
	if c == nil || c.store == nil {
		return nil, errors.New("api: 本地数据库未初始化")
	}
	return c.store, nil
}

func applyLocalEdit(st *store.Store, req *messagev1.EditMsgReq, resp *messagev1.EditMsgResp) error {
	msg, err := st.GetMessage(context.Background(), req.Cid, req.Seq)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err != nil {
		return err
	}
	msg.Content = req.Content
	msg.Version = int(resp.Version)
	msg.EditedAt = resp.EditedAt
	return st.UpdateMessage(context.Background(), msg)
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
