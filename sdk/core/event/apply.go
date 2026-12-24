package event

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"

	"github.com/xiaofeng/im/sdk/core/store"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
)

// StoreApplier 将协议事件应用到本地 SQLite，并推进幂等游标。
type StoreApplier struct {
	store *store.Store
	uid   string
}

// NewStoreApplier 创建事件应用器，uid 为当前登录用户。
func NewStoreApplier(st *store.Store, uid string) (*StoreApplier, error) {
	if st == nil {
		return nil, errors.New("event: Store 不能为 nil")
	}
	if uid == "" {
		return nil, errors.New("event: uid 不能为空")
	}
	return &StoreApplier{store: st, uid: uid}, nil
}

// ApplyChannelEvent 按 (cid,channel_seq) 幂等应用并推进游标。
func (a *StoreApplier) ApplyChannelEvent(ctx context.Context, ev *eventv1.Event) error {
	if a == nil || a.store == nil {
		return errors.New("event: StoreApplier 未初始化")
	}
	if ev == nil || ev.Cid == "" || ev.ChannelSeq == 0 {
		return errors.New("event: 频道事件缺少 cid 或 channel_seq")
	}
	conv, err := a.conversation(ctx, ev.Cid)
	if err != nil {
		return err
	}
	if ev.ChannelSeq <= conv.SyncedSeq {
		return nil
	}
	if err := a.applyChannelPayload(ctx, ev, conv); err != nil {
		return err
	}
	conv.SyncedSeq = ev.ChannelSeq
	return a.store.UpsertConversation(ctx, conv)
}

// ApplyUserEvent 按 user_seq 幂等应用并推进游标。
func (a *StoreApplier) ApplyUserEvent(ctx context.Context, ev *eventv1.Event) error {
	if a == nil || a.store == nil {
		return errors.New("event: StoreApplier 未初始化")
	}
	if ev == nil || ev.UserSeq == 0 {
		return errors.New("event: 用户事件缺少 user_seq")
	}
	current, err := a.userSeq()
	if err != nil {
		return err
	}
	if ev.UserSeq <= current {
		return nil
	}
	if err := a.applyUserPayload(ctx, ev); err != nil {
		return err
	}
	if ev.UserSeq > current {
		return a.store.SetMeta(ctx, "user_seq", strconv.FormatUint(ev.UserSeq, 10))
	}
	return nil
}

// ApplyInstantEvent 应用 peer.read 等瞬时事件，不推进持久化 seq。
func (a *StoreApplier) ApplyInstantEvent(ctx context.Context, ev *eventv1.Event) error {
	if ev == nil {
		return errors.New("event: 瞬时事件不能为 nil")
	}
	switch ev.Type {
	case eventv1.EventType_EVENT_PEER_READ:
		peer := ev.GetPeerRead()
		if peer == nil || peer.Cid == "" {
			return errors.New("event: peer.read 缺少 cid")
		}
		conv, err := a.conversation(ctx, peer.Cid)
		if err != nil {
			return err
		}
		if peer.ReadSeq > conv.PeerReadSeq {
			conv.PeerReadSeq = peer.ReadSeq
			return a.store.UpsertConversation(ctx, conv)
		}
	case eventv1.EventType_EVENT_CHANNEL_NOTIFY, eventv1.EventType_EVENT_CUSTOM_SIGNAL:
		return nil
	default:
		return fmt.Errorf("event: 不支持的瞬时事件类型 %s", ev.Type)
	}
	return nil
}

func (a *StoreApplier) duplicateChannel(ctx context.Context, ev *eventv1.Event) (bool, error) {
	conv, err := a.conversation(ctx, ev.Cid)
	if err != nil {
		return false, err
	}
	return ev.ChannelSeq <= conv.SyncedSeq, nil
}

func (a *StoreApplier) duplicateUser(ctx context.Context, ev *eventv1.Event) (bool, error) {
	current, err := a.userSeq()
	if err != nil {
		return false, err
	}
	return ev.UserSeq <= current, nil
}

func (a *StoreApplier) applyChannelPayload(ctx context.Context, ev *eventv1.Event, conv *store.Conversation) error {
	switch ev.Type {
	case eventv1.EventType_EVENT_MESSAGE_NEW:
		msg := ev.GetMessageNew()
		if msg == nil {
			return errors.New("event: message.new 缺少消息")
		}
		clientID := msg.ClientMsgId
		if clientID == "" {
			clientID = fmt.Sprintf("server:%d", msg.MsgId)
		}
		local := &store.Message{
			CID: msg.Cid, Seq: msg.Seq, MsgID: msg.MsgId, ClientMsgID: clientID,
			SenderUID: msg.SenderUid, Type: int(msg.Type), Content: msg.Content,
			Status: int(msg.Status), SendStatus: 0, Version: int(msg.Version),
			MsgIndex: msg.MsgIndex, EditedAt: msg.EditedAt, CreatedAt: msg.CreatedAt,
		}
		if err := a.store.InsertMessages(ctx, []store.Message{*local}); err != nil {
			return err
		}
		conv.LastMsgSeq, conv.LastMsgAt = msg.Seq, msg.CreatedAt
		conv.MsgCount = maxUint64(conv.MsgCount, ev.MsgIndex, msg.MsgIndex)
	case eventv1.EventType_EVENT_MESSAGE_EDITED:
		edit := ev.GetMessageEdited()
		if edit == nil {
			return errors.New("event: message.edited 缺少载荷")
		}
		msg, err := a.store.GetMessage(ctx, ev.Cid, edit.Seq)
		if err != nil {
			return err
		}
		msg.Content = edit.Content
		msg.Version = int(edit.Version)
		msg.EditedAt = edit.EditedAt
		return a.store.UpdateMessage(ctx, msg)
	case eventv1.EventType_EVENT_MESSAGE_RECALLED:
		return a.store.SetMessageStatus(ctx, ev.Cid, ev.GetMessageRecalled().Seq, int(messagev1.MsgStatus_MSG_STATUS_RECALLED))
	case eventv1.EventType_EVENT_MESSAGE_DELETED:
		for _, seq := range ev.GetMessageDeleted().GetSeq() {
			if err := a.store.SetMessageStatus(ctx, ev.Cid, seq, int(messagev1.MsgStatus_MSG_STATUS_DELETED)); err != nil {
				return err
			}
		}
	case eventv1.EventType_EVENT_CHANNEL_CREATED:
		info := ev.GetChannelCreated()
		if info == nil {
			return errors.New("event: channel.created 缺少群资料")
		}
		conv.Name, conv.Avatar, conv.Notice = info.Name, info.Avatar, info.Notice
		conv.OwnerUID, conv.MemberCount, conv.MuteAll = info.OwnerUid, int(info.MemberCount), info.MuteAll
		conv.InviteMode, conv.Status, conv.Extra = int(info.InviteMode), int(info.Status), info.Extra
	case eventv1.EventType_EVENT_CHANNEL_UPDATED:
		update := ev.GetChannelUpdated()
		if update == nil {
			return errors.New("event: channel.updated 缺少载荷")
		}
		if update.Name != nil {
			conv.Name = *update.Name
		}
		if update.Avatar != nil {
			conv.Avatar = *update.Avatar
		}
		if update.Notice != nil {
			conv.Notice = *update.Notice
		}
		if update.InviteMode != nil {
			conv.InviteMode = int(*update.InviteMode)
		}
		if update.MuteAll != nil {
			conv.MuteAll = *update.MuteAll
		}
		if update.Extra != nil {
			conv.Extra = update.Extra
		}
	case eventv1.EventType_EVENT_CHANNEL_OWNER_TRANSFERRED:
		transfer := ev.GetChannelOwnerTransferred()
		if transfer == nil {
			return errors.New("event: owner.transferred 缺少载荷")
		}
		members, err := a.store.ListGroupMembers(ctx, ev.Cid)
		if err != nil {
			return err
		}
		var updates []store.GroupMember
		for i := range members {
			if members[i].UID == transfer.OldOwnerUid {
				members[i].Role = 1
				updates = append(updates, members[i])
			} else if members[i].UID == transfer.NewOwnerUid {
				members[i].Role = 3
				updates = append(updates, members[i])
			}
		}
		if len(updates) > 0 {
			if err := a.store.UpsertGroupMembers(ctx, updates); err != nil {
				return err
			}
		}
		conv.OwnerUID = transfer.NewOwnerUid
		if a.uid == transfer.OldOwnerUid {
			conv.MyRole = 1
		}
		if a.uid == transfer.NewOwnerUid {
			conv.MyRole = 3
		}
	case eventv1.EventType_EVENT_CHANNEL_DISMISSED:
		conv.Status = 2
	case eventv1.EventType_EVENT_MEMBER_ADDED:
		existing, err := a.store.ListGroupMembers(ctx, ev.Cid)
		if err != nil {
			return err
		}
		known := make(map[string]bool, len(existing))
		for _, member := range existing {
			known[member.UID] = true
		}
		for _, member := range ev.GetMembersAdded().GetMembers() {
			if member != nil && !known[member.Uid] {
				conv.MemberCount++
				known[member.Uid] = true
			}
		}
		if err := a.applyMembersAdded(ctx, ev); err != nil {
			return err
		}
		for _, member := range ev.GetMembersAdded().GetMembers() {
			if member != nil && member.Uid == a.uid {
				conv.Left = false
				conv.MyRole, conv.MyMutedUntil = int(member.Role), member.MutedUntil
			}
		}
	case eventv1.EventType_EVENT_MEMBER_REMOVED:
		existing, err := a.store.ListGroupMembers(ctx, ev.Cid)
		if err != nil {
			return err
		}
		known := make(map[string]bool, len(existing))
		for _, member := range existing {
			known[member.UID] = true
		}
		for _, uid := range ev.GetMembersRemoved().GetUids() {
			if known[uid] {
				conv.MemberCount--
				delete(known, uid)
			}
			if err := a.store.DeleteGroupMember(ctx, ev.Cid, uid); err != nil {
				return err
			}
			if uid == a.uid {
				conv.Left = true
			}
		}
	case eventv1.EventType_EVENT_MEMBER_UPDATED:
		update := ev.GetMemberUpdated()
		if update == nil {
			return errors.New("event: member.updated 缺少载荷")
		}
		member, err := a.groupMember(ctx, ev.Cid, update.Uid)
		if err != nil {
			return err
		}
		member.Role = int(update.Role)
		member.MutedUntil = update.MutedUntil
		if update.Uid == a.uid {
			conv.MyRole, conv.MyMutedUntil = member.Role, member.MutedUntil
		}
		if err := a.store.UpsertGroupMembers(ctx, []store.GroupMember{*member}); err != nil {
			return err
		}
	default:
		return fmt.Errorf("event: 不支持的频道事件类型 %s", ev.Type)
	}
	if conv.MemberCount < 0 {
		conv.MemberCount = 0
	}
	if ev.Type == eventv1.EventType_EVENT_MEMBER_ADDED || ev.Type == eventv1.EventType_EVENT_MEMBER_REMOVED ||
		ev.Type == eventv1.EventType_EVENT_MEMBER_UPDATED {
		if err := a.store.AdvanceMemberVersion(ctx, ev.Cid, ev.ChannelSeq); err != nil {
			return err
		}
	}
	conv.UpdatedAt = ev.CreatedAt
	return nil
}

func (a *StoreApplier) applyMembersAdded(ctx context.Context, ev *eventv1.Event) error {
	members := ev.GetMembersAdded().GetMembers()
	batch := make([]store.GroupMember, 0, len(members))
	for _, pb := range members {
		if pb == nil {
			continue
		}
		batch = append(batch, store.GroupMember{CID: ev.Cid, UID: pb.Uid, Role: int(pb.Role),
			MutedUntil: pb.MutedUntil, InviterUID: pb.InviterUid, JoinedAt: pb.JoinedAt})
	}
	if len(batch) > 0 {
		return a.store.UpsertGroupMembers(ctx, batch)
	}
	return nil
}

func (a *StoreApplier) applyUserPayload(ctx context.Context, ev *eventv1.Event) error {
	switch ev.Type {
	case eventv1.EventType_EVENT_CONVERSATION_READ:
		read := ev.GetConversationRead()
		if read == nil {
			return errors.New("event: conversation.read 缺少 cid")
		}
		conv, err := a.conversation(ctx, read.Cid)
		if err != nil {
			return err
		}
		conv.ReadSeq = maxUint64(conv.ReadSeq, read.ReadSeq)
		conv.ReadMsgIndex = maxUint64(conv.ReadMsgIndex, read.ReadMsgIndex)
		return a.store.UpsertConversation(ctx, conv)
	case eventv1.EventType_EVENT_CONVERSATION_SETTINGS:
		settings := ev.GetConversationSettings()
		if settings == nil {
			return errors.New("event: conversation.settings 缺少 cid")
		}
		conv, err := a.conversation(ctx, settings.Cid)
		if err != nil {
			return err
		}
		conv.Pinned, conv.PinnedAt, conv.Muted = settings.Pinned, settings.PinnedAt, settings.Muted
		if !settings.Pinned {
			conv.PinnedAt = 0
		}
		return a.store.UpsertConversation(ctx, conv)
	case eventv1.EventType_EVENT_CONVERSATION_CLEARED:
		cleared := ev.GetConversationCleared()
		if cleared == nil {
			return errors.New("event: conversation.cleared 缺少 cid")
		}
		return a.store.ClearHistory(ctx, cleared.Cid, cleared.ClearSeq)
	case eventv1.EventType_EVENT_CONVERSATION_LEFT:
		left := ev.GetConversationLeft()
		if left == nil {
			return errors.New("event: conversation.left 缺少 cid")
		}
		conv, err := a.conversation(ctx, left.Cid)
		if err != nil {
			return err
		}
		conv.Left = true
		return a.store.UpsertConversation(ctx, conv)
	case eventv1.EventType_EVENT_MESSAGE_HIDDEN:
		hidden := ev.GetMessageHidden()
		if hidden == nil {
			return errors.New("event: message.hidden 缺少 cid")
		}
		for _, seq := range hidden.GetSeq() {
			if err := a.store.HideMessage(ctx, hidden.Cid, seq); err != nil {
				return err
			}
		}
	case eventv1.EventType_EVENT_USER_PROFILE_UPDATED:
		profile := ev.GetUserProfileUpdated()
		if profile == nil {
			return errors.New("event: user.profile_updated 缺少用户")
		}
		return a.store.UpsertUsers(ctx, []store.User{{UID: profile.Uid, Nickname: profile.Nickname,
			Avatar: profile.Avatar, Extra: profile.Extra, UpdatedAt: profile.UpdatedAt, FetchedAt: ev.CreatedAt}})
	default:
		return fmt.Errorf("event: 不支持的用户事件类型 %s", ev.Type)
	}
	return nil
}

func (a *StoreApplier) conversation(ctx context.Context, cid string) (*store.Conversation, error) {
	conv, err := a.store.GetConversation(ctx, cid)
	if errors.Is(err, sql.ErrNoRows) {
		return &store.Conversation{CID: cid, StartSeq: 1}, nil
	}
	return conv, err
}

func (a *StoreApplier) groupMember(ctx context.Context, cid, uid string) (*store.GroupMember, error) {
	members, err := a.store.ListGroupMembers(ctx, cid)
	if err != nil {
		return nil, err
	}
	for i := range members {
		if members[i].UID == uid {
			return &members[i], nil
		}
	}
	return &store.GroupMember{CID: cid, UID: uid}, nil
}

func (a *StoreApplier) userSeq() (uint64, error) {
	raw, err := a.store.Meta(context.Background(), "user_seq")
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	if raw == "" {
		return 0, nil
	}
	return strconv.ParseUint(raw, 10, 64)
}

func maxUint64(values ...uint64) uint64 {
	var max uint64
	for _, value := range values {
		if value > max {
			max = value
		}
	}
	return max
}
