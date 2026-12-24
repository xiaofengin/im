package api

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/emptypb"

	"github.com/xiaofeng/im/sdk/core/store"
	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	framev1 "github.com/xiaofeng/im/server/gen/proto/im/frame/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
)

type groupPageState struct {
	version uint64
	full    bool
	members map[string]store.GroupMember
}

func (c *Client) doGroupRequest(cmd framev1.Cmd, req, resp proto.Message, cb Callback, after func() error) {
	go func() {
		if err := c.conn.Request(context.Background(), cmd, req, resp); err != nil {
			failRPC(cb, 1001, err)
			return
		}
		if after != nil {
			if err := after(); err != nil {
				fail(cb, 1005, err)
				return
			}
		}
		success(cb, resp)
	}()
}

// CreateGroup 创建群聊。
func (c *Client) CreateGroup(reqPB []byte, cb Callback) {
	var req channelv1.CreateGroupReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	if req.CreateReqId == "" {
		id, err := uuid.NewV7()
		if err != nil {
			fail(cb, 1007, err)
			return
		}
		req.CreateReqId = id.String()
	}
	resp := &channelv1.Conversation{}
	c.doGroupRequest(framev1.Cmd_CMD_CREATE_GROUP, &req, resp, cb, func() error {
		return c.sync.SaveConversation(context.Background(), resp)
	})
}

// UpdateGroup 修改群资料。
func (c *Client) UpdateGroup(reqPB []byte, cb Callback) {
	var req channelv1.UpdateGroupReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	resp := &emptypb.Empty{}
	c.doGroupRequest(framev1.Cmd_CMD_UPDATE_GROUP, &req, resp, cb, func() error {
		return c.updateConversation(req.Cid, func(conv *store.Conversation) {
			if req.Name != "" {
				conv.Name = req.Name
			}
			if req.Avatar != "" {
				conv.Avatar = req.Avatar
			}
			if req.Notice != "" {
				conv.Notice = req.Notice
			}
			if req.InviteMode != 0 {
				conv.InviteMode = int(req.InviteMode)
			}
			if req.Extra != nil {
				conv.Extra = req.Extra
			}
		})
	})
}

// DismissGroup 解散群聊。
func (c *Client) DismissGroup(reqPB []byte, cb Callback) {
	var req channelv1.DismissGroupReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	resp := &emptypb.Empty{}
	c.doGroupRequest(framev1.Cmd_CMD_DISMISS_GROUP, &req, resp, cb, func() error {
		return c.updateConversation(req.Cid, func(conv *store.Conversation) { conv.Status = 2 })
	})
}

// TransferGroup 转让群主。
func (c *Client) TransferGroup(reqPB []byte, cb Callback) {
	var req channelv1.TransferGroupReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	resp := &emptypb.Empty{}
	c.doGroupRequest(framev1.Cmd_CMD_TRANSFER_GROUP, &req, resp, cb, func() error {
		st, err := c.localStore()
		if err != nil {
			return err
		}
		members, err := st.ListGroupMembers(context.Background(), req.Cid)
		if err != nil {
			return err
		}
		for i := range members {
			if members[i].UID == req.NewOwnerUid {
				members[i].Role = 3
			} else if members[i].Role == 3 {
				members[i].Role = 1
			}
		}
		if err := st.UpsertGroupMembers(context.Background(), members); err != nil {
			return err
		}
		return c.updateConversation(req.Cid, func(conv *store.Conversation) { conv.OwnerUID = req.NewOwnerUid })
	})
}

// AddMembers 邀请成员。
func (c *Client) AddMembers(reqPB []byte, cb Callback) {
	var req channelv1.AddMembersReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	resp := &channelv1.AddMembersResp{}
	c.doGroupRequest(framev1.Cmd_CMD_ADD_MEMBERS, &req, resp, cb, func() error {
		st, err := c.localStore()
		if err != nil {
			return err
		}
		members := make([]store.GroupMember, 0, len(resp.AddedUids))
		for _, uid := range resp.AddedUids {
			members = append(members, store.GroupMember{CID: req.Cid, UID: uid, Role: 1})
		}
		if err := st.UpsertGroupMembers(context.Background(), members); err != nil {
			return err
		}
		return c.updateConversation(req.Cid, func(conv *store.Conversation) {
			conv.MemberCount += len(members)
		})
	})
}

// RemoveMembers 移除成员。
func (c *Client) RemoveMembers(reqPB []byte, cb Callback) {
	var req channelv1.RemoveMembersReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	resp := &emptypb.Empty{}
	c.doGroupRequest(framev1.Cmd_CMD_REMOVE_MEMBERS, &req, resp, cb, func() error {
		st, err := c.localStore()
		if err != nil {
			return err
		}
		for _, uid := range req.Uids {
			if err := st.DeleteGroupMember(context.Background(), req.Cid, uid); err != nil {
				return err
			}
		}
		return c.updateConversation(req.Cid, func(conv *store.Conversation) {
			conv.MemberCount -= len(req.Uids)
			if conv.MemberCount < 0 {
				conv.MemberCount = 0
			}
		})
	})
}

// QuitGroup 主动退群。
func (c *Client) QuitGroup(reqPB []byte, cb Callback) {
	var req channelv1.QuitGroupReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	resp := &emptypb.Empty{}
	c.doGroupRequest(framev1.Cmd_CMD_QUIT_GROUP, &req, resp, cb, func() error {
		return c.updateConversation(req.Cid, func(conv *store.Conversation) { conv.Left = true })
	})
}

// SetMemberRole 设置群成员角色。
func (c *Client) SetMemberRole(reqPB []byte, cb Callback) {
	var req channelv1.SetMemberRoleReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	resp := &emptypb.Empty{}
	c.doGroupRequest(framev1.Cmd_CMD_SET_MEMBER_ROLE, &req, resp, cb, func() error {
		return c.updateGroupMember(req.Cid, req.Uid, func(m *store.GroupMember) { m.Role = int(req.Role) })
	})
}

// MuteMember 禁言或解除禁言群成员。
func (c *Client) MuteMember(reqPB []byte, cb Callback) {
	var req channelv1.MuteMemberReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	resp := &emptypb.Empty{}
	c.doGroupRequest(framev1.Cmd_CMD_MUTE_MEMBER, &req, resp, cb, func() error {
		var until int64
		if req.DurationSec > 0 {
			until = time.Now().Add(time.Duration(req.DurationSec) * time.Second).UnixMilli()
		}
		return c.updateGroupMember(req.Cid, req.Uid, func(m *store.GroupMember) { m.MutedUntil = until })
	})
}

// MuteAll 设置全员禁言。
func (c *Client) MuteAll(reqPB []byte, cb Callback) {
	var req channelv1.MuteAllReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	resp := &emptypb.Empty{}
	c.doGroupRequest(framev1.Cmd_CMD_MUTE_ALL, &req, resp, cb, func() error {
		return c.updateConversation(req.Cid, func(conv *store.Conversation) { conv.MuteAll = req.MuteAll })
	})
}

// GetGroup 获取群资料并更新本地缓存。
func (c *Client) GetGroup(reqPB []byte, cb Callback) {
	var req channelv1.GetGroupReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	resp := &channelv1.GroupInfo{}
	c.doGroupRequest(framev1.Cmd_CMD_GET_GROUP, &req, resp, cb, func() error {
		st, err := c.localStore()
		if err != nil {
			return err
		}
		conv, err := st.GetConversation(context.Background(), req.Cid)
		if errors.Is(err, context.Canceled) {
			return err
		}
		if conv == nil || err != nil {
			conv = &store.Conversation{CID: req.Cid, StartSeq: 1}
		}
		conv.Type = int(channelv1.ConvType_CONV_TYPE_GROUP)
		conv.Name, conv.Avatar, conv.Notice = resp.Name, resp.Avatar, resp.Notice
		conv.OwnerUID, conv.MemberCount, conv.MuteAll = resp.OwnerUid, int(resp.MemberCount), resp.MuteAll
		conv.InviteMode, conv.Status, conv.Extra = int(resp.InviteMode), int(resp.Status), resp.Extra
		if err := st.UpsertConversation(context.Background(), conv); err != nil {
			return err
		}
		return st.AdvanceMemberVersion(context.Background(), req.Cid, resp.MemberVersion)
	})
}

// GetMembers 获取一页群成员并更新本地缓存。
func (c *Client) GetMembers(reqPB []byte, cb Callback) {
	var req channelv1.GetMembersReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	resp := &channelv1.GetMembersResp{}
	c.doGroupRequest(framev1.Cmd_CMD_GET_MEMBERS, &req, resp, cb, func() error {
		return c.recordGroupPage(req.Cid, req.Cursor, resp)
	})
}

// GetReadReceipt 查询群消息已读回执。
func (c *Client) GetReadReceipt(reqPB []byte, cb Callback) {
	var req messagev1.GetReadReceiptReq
	if err := proto.Unmarshal(reqPB, &req); err != nil {
		fail(cb, 1007, err)
		return
	}
	resp := &messagev1.GetReadReceiptResp{}
	c.doGroupRequest(framev1.Cmd_CMD_GET_READ_RECEIPT, &req, resp, cb, nil)
}

func (c *Client) recordGroupPage(cid, cursor string, resp *channelv1.GetMembersResp) error {
	st, err := c.localStore()
	if err != nil {
		return err
	}
	c.mu.Lock()
	if c.groupPages == nil {
		c.groupPages = make(map[string]*groupPageState)
	}
	state := c.groupPages[cid]
	if cursor == "" || state == nil {
		state = &groupPageState{version: resp.MemberVersion, full: cursor == "", members: make(map[string]store.GroupMember)}
		c.groupPages[cid] = state
	}
	page := make([]store.GroupMember, 0, len(resp.Members))
	for _, pb := range resp.Members {
		if pb == nil {
			continue
		}
		member := store.GroupMember{CID: cid, UID: pb.Uid, Role: int(pb.Role), MutedUntil: pb.MutedUntil,
			InviterUID: pb.InviterUid, JoinedAt: pb.JoinedAt}
		state.members[pb.Uid] = member
		page = append(page, member)
	}
	if resp.MemberVersion > state.version {
		state.version = resp.MemberVersion
	}
	version := state.version
	full := state.full
	final := resp.NextCursor == ""
	var snapshot []store.GroupMember
	if final {
		delete(c.groupPages, cid)
		if full {
			for _, member := range state.members {
				snapshot = append(snapshot, member)
			}
		}
	}
	c.mu.Unlock()
	if !final || len(snapshot) == 0 && !full {
		if err := st.UpsertGroupMembers(context.Background(), page); err != nil {
			return err
		}
		return st.AdvanceMemberVersion(context.Background(), cid, resp.MemberVersion)
	}
	return st.ReplaceGroupMembers(context.Background(), cid, snapshot, version)
}

func (c *Client) updateConversation(cid string, fn func(*store.Conversation)) error {
	st, err := c.localStore()
	if err != nil {
		return err
	}
	conv, err := st.GetConversation(context.Background(), cid)
	if err != nil || conv == nil {
		conv = &store.Conversation{CID: cid, StartSeq: 1}
	}
	fn(conv)
	return st.UpsertConversation(context.Background(), conv)
}

func (c *Client) updateGroupMember(cid, uid string, fn func(*store.GroupMember)) error {
	st, err := c.localStore()
	if err != nil {
		return err
	}
	members, err := st.ListGroupMembers(context.Background(), cid)
	if err != nil {
		return err
	}
	member := &store.GroupMember{CID: cid, UID: uid}
	for i := range members {
		if members[i].UID == uid {
			member = &members[i]
			break
		}
	}
	fn(member)
	return st.UpsertGroupMembers(context.Background(), []store.GroupMember{*member})
}
