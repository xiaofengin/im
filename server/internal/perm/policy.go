package perm

import (
	"context"

	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/pkg/errs"
)

type Action string

const (
	ActionSendMessage   Action = "send_message"
	ActionEditMessage   Action = "edit_message"
	ActionRecall        Action = "recall"
	ActionDeleteAll     Action = "delete_all"
	ActionGroupUpdate   Action = "group_update"
	ActionGroupDismiss  Action = "group_dismiss"
	ActionGroupTransfer Action = "group_transfer"
	ActionMemberAdd     Action = "member_add"
	ActionMemberRemove  Action = "member_remove"
	ActionRoleSet       Action = "role_set"
	ActionMuteMember    Action = "mute_member"
	ActionMuteAll       Action = "mute_all"
	ActionGroupRead     Action = "group_read"
	ActionAdmin         Action = "admin"
)

type Principal struct {
	UID  string
	Role auth.Role
}

type Context struct {
	IsGroup       bool
	InviteMode    int8
	GroupRole     int8
	IsMember      bool
	IsOwner       bool
	TargetIsAdmin bool
	TargetIsOwner bool
}

type Policy struct{}

func (Policy) Authorize(p Principal, action Action, c Context) error {
	if p.Role == auth.RoleAdmin {
		return nil
	}
	if action == ActionAdmin {
		return errs.ErrAdminRequired
	}
	if c.IsGroup && !c.IsMember {
		return errs.ErrNotMember
	}
	isAdmin := c.IsOwner || c.GroupRole == 2 || c.GroupRole == 3
	switch action {
	case ActionSendMessage, ActionEditMessage, ActionRecall, ActionGroupRead:
		return nil
	case ActionDeleteAll, ActionGroupUpdate, ActionMemberRemove, ActionMuteAll, ActionMuteMember:
		if isAdmin {
			return nil
		}
	case ActionMemberAdd:
		if c.InviteMode == 1 || isAdmin {
			return nil
		}
	case ActionGroupDismiss, ActionGroupTransfer, ActionRoleSet:
		if c.IsOwner {
			return nil
		}
	}
	return errs.ErrNoAdminRole
}

func (Policy) CanRecallAny(p Principal, targetOwner bool) bool {
	return p.Role == auth.RoleAdmin
}

type roleContextKey struct{}

func WithRole(ctx context.Context, role auth.Role) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	if role == "" {
		role = auth.RoleUser
	}
	return context.WithValue(ctx, roleContextKey{}, role)
}

func RoleFromContext(ctx context.Context) auth.Role {
	if ctx != nil {
		if role, ok := ctx.Value(roleContextKey{}).(auth.Role); ok && (role == auth.RoleAdmin || role == auth.RoleUser) {
			return role
		}
	}
	return auth.RoleUser
}
