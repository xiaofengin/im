package group

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/perm"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

func (s *MySQLStore) AddMembers(ctx context.Context, in AddMembersInput) (*AddMembersResult, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("group: 开启邀请事务: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	q := sqlcgen.New(tx)
	ch, err := lockActiveGroup(ctx, q, in.CID)
	if err != nil {
		return nil, err
	}
	operator, err := q.GetChannelMember(ctx, sqlcgen.GetChannelMemberParams{Cid: in.CID, Uid: in.OperatorUID})
	operatorPtr := &operator
	if errors.Is(err, sql.ErrNoRows) {
		if in.PrincipalRole != auth.RoleAdmin {
			return nil, errs.ErrNotMember
		}
		operatorPtr = nil
	} else if err != nil {
		return nil, fmt.Errorf("group: 邀请时查询操作人: %w", err)
	}
	if err := checkGroupAction(in.PrincipalRole, ch, operatorPtr, in.OperatorUID, perm.ActionMemberAdd); err != nil {
		return nil, err
	}
	result := &AddMembersResult{}
	seen := make(map[string]bool, len(in.UIDs))
	for _, uid := range in.UIDs {
		if seen[uid] {
			continue
		}
		seen[uid] = true
		_, err := q.GetChannelMember(ctx, sqlcgen.GetChannelMemberParams{Cid: in.CID, Uid: uid})
		if err == nil {
			result.FailedUIDs = append(result.FailedUIDs, uid)
			continue
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("group: 邀请时查询成员 %s: %w", uid, err)
		}
		if _, err := q.GetUser(ctx, uid); errors.Is(err, sql.ErrNoRows) {
			result.FailedUIDs = append(result.FailedUIDs, uid)
			continue
		} else if err != nil {
			return nil, fmt.Errorf("group: 邀请时查询用户 %s: %w", uid, err)
		}
		result.AddedUIDs = append(result.AddedUIDs, uid)
	}
	if len(result.AddedUIDs) == 0 {
		return result, nil
	}
	if ch.MaxMembers > 0 && int(ch.MemberCount)+len(result.AddedUIDs) > int(ch.MaxMembers) {
		return nil, errs.ErrGroupFull
	}
	seq, err := s.alloc.AllocChannelSeq(ctx, tx, in.CID)
	if err != nil {
		return nil, err
	}
	payload := &eventv1.MembersAdded{}
	for _, uid := range result.AddedUIDs {
		payload.Members = append(payload.Members, &channelv1.GroupMember{
			Uid: uid, Role: 1, InviterUid: in.OperatorUID, JoinedAt: in.Now,
		})
		if err := addMember(ctx, q, in.CID, in.OperatorUID, uid, 1, seq, ch.MsgCount, in.Now); err != nil {
			return nil, err
		}
	}
	if err := q.UpdateChannelMemberCount(ctx, sqlcgen.UpdateChannelMemberCountParams{
		MemberCount: ch.MemberCount + int32(len(result.AddedUIDs)), UpdatedAt: in.Now, Cid: in.CID,
	}); err != nil {
		return nil, fmt.Errorf("group: 更新邀请后的成员数: %w", err)
	}
	event := &eventv1.Event{
		Type: eventv1.EventType_EVENT_MEMBER_ADDED, Cid: in.CID, ChannelSeq: seq,
		OperatorUid: in.OperatorUID, CreatedAt: in.Now,
		Payload: &eventv1.Event_MembersAdded{MembersAdded: payload},
	}
	if err := insertEvent(ctx, q, event); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("group: 提交邀请: %w", err)
	}
	result.Event = event
	return result, nil
}

func (s *MySQLStore) RemoveMember(ctx context.Context, in RemoveMemberInput) (*RemoveMemberResult, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("group: 开启移除事务: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	q := sqlcgen.New(tx)
	ch, err := lockActiveGroup(ctx, q, in.CID)
	if err != nil {
		return nil, err
	}
	if in.Reason == 2 && ch.OwnerUid == in.OperatorUID {
		return nil, errs.ErrOwnerCannotQuit
	}
	operator, err := q.GetChannelMember(ctx, sqlcgen.GetChannelMemberParams{Cid: in.CID, Uid: in.OperatorUID})
	operatorPtr := &operator
	if errors.Is(err, sql.ErrNoRows) {
		if in.PrincipalRole != auth.RoleAdmin {
			return nil, errs.ErrNotMember
		}
		operatorPtr = nil
	} else if err != nil {
		return nil, fmt.Errorf("group: 移除时查询操作人: %w", err)
	}
	if in.Reason == 1 {
		if err := checkGroupAction(in.PrincipalRole, ch, operatorPtr, in.OperatorUID, perm.ActionMemberRemove); err != nil {
			return nil, err
		}
	}
	for _, targetUID := range in.TargetUIDs {
		if in.Reason == 1 && in.OperatorUID == targetUID {
			return nil, errs.New(commonv1.Code_CODE_CANNOT_SELF, "请使用主动退群")
		}
		target, err := q.GetChannelMember(ctx, sqlcgen.GetChannelMemberParams{Cid: in.CID, Uid: targetUID})
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errs.ErrNotMember
		}
		if err != nil {
			return nil, fmt.Errorf("group: 查询移除目标 %s: %w", targetUID, err)
		}
		if in.Reason == 1 && in.PrincipalRole != auth.RoleAdmin && target.Role >= 2 && ch.OwnerUid != in.OperatorUID {
			return nil, errs.ErrNoAdminRole
		}
		if err := q.RemoveChannelMember(ctx, sqlcgen.RemoveChannelMemberParams{Cid: in.CID, Uid: targetUID}); err != nil {
			return nil, fmt.Errorf("group: 移除成员 %s: %w", targetUID, err)
		}
	}
	if err := q.UpdateChannelMemberCount(ctx, sqlcgen.UpdateChannelMemberCountParams{
		MemberCount: ch.MemberCount - int32(len(in.TargetUIDs)), UpdatedAt: in.Now, Cid: in.CID,
	}); err != nil {
		return nil, fmt.Errorf("group: 更新移除后的成员数: %w", err)
	}
	seq, err := s.alloc.AllocChannelSeq(ctx, tx, in.CID)
	if err != nil {
		return nil, err
	}
	channelEvent := &eventv1.Event{
		Type: eventv1.EventType_EVENT_MEMBER_REMOVED, Cid: in.CID, ChannelSeq: seq,
		OperatorUid: in.OperatorUID, CreatedAt: in.Now,
		Payload: &eventv1.Event_MembersRemoved{MembersRemoved: &eventv1.MembersRemoved{
			Uids: append([]string(nil), in.TargetUIDs...), Reason: in.Reason,
		}},
	}
	if err := insertEvent(ctx, q, channelEvent); err != nil {
		return nil, err
	}
	result := &RemoveMemberResult{ChannelEvent: channelEvent, TargetUIDs: append([]string(nil), in.TargetUIDs...)}
	for _, targetUID := range in.TargetUIDs {
		if err := q.LeaveUserConversation(ctx, sqlcgen.LeaveUserConversationParams{
			LeftSeq: seq, UpdatedAt: in.Now, Uid: targetUID, Cid: in.CID,
		}); err != nil {
			return nil, fmt.Errorf("group: 更新退出会话 %s: %w", targetUID, err)
		}
		userSeq, err := s.alloc.AllocUserSeq(ctx, tx, targetUID)
		if err != nil {
			return nil, err
		}
		userEvent := &eventv1.Event{
			Type: eventv1.EventType_EVENT_CONVERSATION_LEFT, Cid: in.CID, UserSeq: userSeq,
			OperatorUid: in.OperatorUID, CreatedAt: in.Now,
			Payload: &eventv1.Event_ConversationLeft{ConversationLeft: &eventv1.ConversationLeft{
				Cid: in.CID, Reason: in.Reason,
			}},
		}
		payload, err := proto.Marshal(userEvent)
		if err != nil {
			return nil, fmt.Errorf("group: 序列化退出用户事件: %w", err)
		}
		if err := q.InsertUserEvent(ctx, sqlcgen.InsertUserEventParams{
			Uid: targetUID, Seq: userSeq, Type: int16(eventv1.EventType_EVENT_CONVERSATION_LEFT),
			Payload: payload, CreatedAt: in.Now,
		}); err != nil {
			return nil, fmt.Errorf("group: 写入退出用户事件 %s: %w", targetUID, err)
		}
		result.UserEvents = append(result.UserEvents, userEvent)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("group: 提交移除: %w", err)
	}
	return result, nil
}
