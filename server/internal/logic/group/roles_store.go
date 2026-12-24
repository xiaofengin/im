package group

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/perm"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

func (s *MySQLStore) SetMemberRole(ctx context.Context, in MemberRoleInput) (*EventResult, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("group: 开启角色事务: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	q := sqlcgen.New(tx)
	ch, err := lockActiveGroup(ctx, q, in.CID)
	if err != nil {
		return nil, err
	}
	if err := checkGroupAction(in.PrincipalRole, ch, nil, in.OperatorUID, perm.ActionRoleSet); err != nil {
		return nil, err
	}
	if ch.OwnerUid == in.TargetUID {
		return nil, errs.New(commonv1.Code_CODE_CANNOT_SELF, "不能修改群主角色")
	}
	target, err := q.GetChannelMember(ctx, sqlcgen.GetChannelMemberParams{Cid: in.CID, Uid: in.TargetUID})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errs.ErrNotMember
	}
	if err != nil {
		return nil, fmt.Errorf("group: 查询角色目标: %w", err)
	}
	if target.Role == in.Role {
		return &EventResult{}, nil
	}
	if err := q.SetChannelMemberRole(ctx, sqlcgen.SetChannelMemberRoleParams{Role: in.Role, Cid: in.CID, Uid: in.TargetUID}); err != nil {
		return nil, fmt.Errorf("group: 设置成员角色: %w", err)
	}
	result, err := allocEvent(ctx, s.alloc, tx, in.CID, in.OperatorUID, in.Now,
		eventv1.EventType_EVENT_MEMBER_UPDATED, &eventv1.Event_MemberUpdated{MemberUpdated: &eventv1.MemberUpdated{
			Uid: in.TargetUID, Role: uint32(in.Role), MutedUntil: target.MutedUntil,
		}})
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("group: 提交角色变更: %w", err)
	}
	return result, nil
}

func (s *MySQLStore) MuteMember(ctx context.Context, in MuteMemberInput) (*EventResult, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("group: 开启禁言事务: %w", err)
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
		return nil, fmt.Errorf("group: 禁言时查询操作人: %w", err)
	}
	if err := checkGroupAction(in.PrincipalRole, ch, operatorPtr, in.OperatorUID, perm.ActionMuteMember); err != nil {
		return nil, err
	}
	if in.PrincipalRole != auth.RoleAdmin && ch.OwnerUid == in.TargetUID {
		return nil, errs.New(commonv1.Code_CODE_NO_ADMIN_ROLE, "不能禁言群主")
	}
	if in.OperatorUID == in.TargetUID {
		return nil, errs.New(commonv1.Code_CODE_CANNOT_SELF, "不能禁言自己")
	}
	target, err := q.GetChannelMember(ctx, sqlcgen.GetChannelMemberParams{Cid: in.CID, Uid: in.TargetUID})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errs.ErrNotMember
	}
	if err != nil {
		return nil, fmt.Errorf("group: 查询禁言目标: %w", err)
	}
	if in.PrincipalRole != auth.RoleAdmin && target.Role >= 2 && ch.OwnerUid != in.OperatorUID {
		return nil, errs.ErrNoAdminRole
	}
	if target.MutedUntil == in.MutedUntil {
		return &EventResult{}, nil
	}
	if err := q.MuteChannelMember(ctx, sqlcgen.MuteChannelMemberParams{
		MutedUntil: in.MutedUntil, Cid: in.CID, Uid: in.TargetUID,
	}); err != nil {
		return nil, fmt.Errorf("group: 设置成员禁言: %w", err)
	}
	result, err := allocEvent(ctx, s.alloc, tx, in.CID, in.OperatorUID, in.Now,
		eventv1.EventType_EVENT_MEMBER_UPDATED, &eventv1.Event_MemberUpdated{MemberUpdated: &eventv1.MemberUpdated{
			Uid: in.TargetUID, Role: uint32(target.Role), MutedUntil: in.MutedUntil,
		}})
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("group: 提交成员禁言: %w", err)
	}
	return result, nil
}

func (s *MySQLStore) MuteAll(ctx context.Context, in MuteAllInput) (*EventResult, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("group: 开启全员禁言事务: %w", err)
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
		return nil, fmt.Errorf("group: 全员禁言时查询操作人: %w", err)
	}
	if err := checkGroupAction(in.PrincipalRole, ch, operatorPtr, in.OperatorUID, perm.ActionMuteAll); err != nil {
		return nil, err
	}
	current := ch.MuteAll != 0
	if current == in.Muted {
		return &EventResult{}, nil
	}
	value := int8(0)
	if in.Muted {
		value = 1
	}
	if err := q.UpdateChannelMuteAll(ctx, sqlcgen.UpdateChannelMuteAllParams{
		MuteAll: value, UpdatedAt: in.Now, Cid: in.CID,
	}); err != nil {
		return nil, fmt.Errorf("group: 设置全员禁言: %w", err)
	}
	result, err := allocEvent(ctx, s.alloc, tx, in.CID, in.OperatorUID, in.Now,
		eventv1.EventType_EVENT_CHANNEL_UPDATED, &eventv1.Event_ChannelUpdated{
			ChannelUpdated: &eventv1.ChannelUpdated{MuteAll: &in.Muted},
		})
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("group: 提交全员禁言: %w", err)
	}
	return result, nil
}
