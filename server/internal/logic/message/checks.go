package message

import (
	"context"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

// Check 是发送前校验链中的一环（PLAN §7.4）。任一环节返回非 nil 错误即终止发送。
type Check interface {
	Name() string
	Check(ctx context.Context, sc *SendContext) error
}

// SendContext 是发送前校验上下文，在链内各 Check 之间共享已查询的会话信息。
type SendContext struct {
	SenderUID string
	Req       *messagev1.SendMsgReq
	Channel   *sqlcgen.Channel
	IsAdmin   bool // 来自 JWT 的全局 admin 角色（非群内管理员）
}

// ChannelCheck 会话存在（30001）、状态正常、类型启用与成员身份校验。
type ChannelCheck struct{ svc *Service }

func (ChannelCheck) Name() string { return "ChannelCheck" }
func (c ChannelCheck) Check(ctx context.Context, sc *SendContext) error {
	ch := sc.Channel
	if ch == nil {
		var err error
		ch, err = c.svc.store.GetChannel(ctx, sc.Req.Cid)
		if err != nil {
			return wrapInternal(err)
		}
		if ch == nil {
			return errs.ErrConvNotFound
		}
		sc.Channel = ch
	}
	return c.svc.checkChannel(ctx, sc.SenderUID, ch)
}

// DisabledCheck users.status == 1（无 users 行视为默认正常，兼容纯 JWT 未导入用户）。
type DisabledCheck struct{ svc *Service }

func (DisabledCheck) Name() string { return "DisabledCheck" }
func (c DisabledCheck) Check(ctx context.Context, sc *SendContext) error {
	u, err := c.svc.store.GetUser(ctx, sc.SenderUID)
	if err != nil {
		return wrapInternal(err)
	}
	if u != nil && u.Status != 1 {
		return errs.New(commonv1.Code_CODE_ACCOUNT_DISABLED, "账号已被禁用")
	}
	return nil
}

// MutedCheck 群禁言检查：
//   - 个人禁言（muted_until > now）：普通成员与群管理员均返回 30005；全局 admin 角色豁免。
//   - 全员禁言（mute_all != 0）：群主（owner_uid）与群管理员（role>=2）及全局 admin 豁免，其余成员返回 30006。
//   - 已过期的 muted_until 视为未禁言。
type MutedCheck struct{ svc *Service }

func (MutedCheck) Name() string { return "MutedCheck" }
func (c MutedCheck) Check(ctx context.Context, sc *SendContext) error {
	if sc.Channel == nil || channelv1.ConvType(sc.Channel.Type) != channelv1.ConvType_CONV_TYPE_GROUP {
		return nil
	}
	if sc.IsAdmin {
		return nil
	}
	member, err := c.svc.store.GetChannelMember(ctx, sc.Channel.Cid, sc.SenderUID)
	if err != nil {
		return wrapInternal(err)
	}
	now := c.svc.clock().UnixMilli()
	if member != nil && member.MutedUntil > now {
		return errs.ErrYouAreMuted
	}
	if sc.Channel.MuteAll != 0 {
		if sc.Channel.OwnerUid == sc.SenderUID || (member != nil && member.Role >= 2) {
			return nil
		}
		return errs.ErrGroupMuted
	}
	return nil
}

// ModerationCheck 内容审核预留接口（本期不做审核，默认返回 nil）。
type ModerationCheck struct{}

func (ModerationCheck) Name() string                              { return "ModerationCheck" }
func (ModerationCheck) Check(context.Context, *SendContext) error { return nil }

func (s *Service) buildChecks(extra []Check) []Check {
	checks := []Check{
		ChannelCheck{svc: s},
		DisabledCheck{svc: s},
		MutedCheck{svc: s},
		NewRateLimitCheck(s),
	}
	checks = append(checks, extra...)
	checks = append(checks, ModerationCheck{})
	return checks
}

// Checks 返回当前生效的发送前校验链（只读）。
func (s *Service) Checks() []Check {
	return append([]Check(nil), s.checks...)
}
