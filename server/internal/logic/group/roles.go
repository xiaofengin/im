package group

import (
	"context"
	"errors"
	"math"

	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/internal/logic/channel"
	"github.com/xiaofeng/im/server/internal/perm"
	"github.com/xiaofeng/im/server/pkg/errs"
)

func (s *Service) HandleSetMemberRole(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb channelv1.SetMemberRoleReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return nil, s.SetMemberRole(ctx, req.UID, &pb)
}

func (s *Service) SetMemberRole(ctx context.Context, operatorUID string, req *channelv1.SetMemberRoleReq) error {
	if s == nil {
		return errs.Wrap(errors.New("group: Service 未初始化"), commonv1.Code_CODE_INTERNAL_ERROR, "")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if req == nil {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求不能为空")
	}
	if err := validateMemberRequest(operatorUID, req.Cid, []string{req.Uid}); err != nil {
		return err
	}
	if req.Role != 1 && req.Role != 2 {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "role 只能为 1 或 2")
	}
	if operatorUID == req.Uid {
		return errs.New(commonv1.Code_CODE_CANNOT_SELF, "不能修改自己的角色")
	}
	result, err := s.store.SetMemberRole(ctx, MemberRoleInput{
		CID: req.Cid, OperatorUID: operatorUID, PrincipalRole: perm.RoleFromContext(ctx), TargetUID: req.Uid, Role: int8(req.Role), Now: s.clock().UnixMilli(),
	})
	if err != nil {
		return wrapInternal(err)
	}
	if result.Event != nil {
		s.publishAsync(ctx, req.Cid, []*eventv1.Event{result.Event})
	}
	return nil
}

func (s *Service) HandleMuteMember(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb channelv1.MuteMemberReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return nil, s.MuteMember(ctx, req.UID, &pb)
}

func (s *Service) MuteMember(ctx context.Context, operatorUID string, req *channelv1.MuteMemberReq) error {
	if s == nil {
		return errs.Wrap(errors.New("group: Service 未初始化"), commonv1.Code_CODE_INTERNAL_ERROR, "")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if req == nil {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求不能为空")
	}
	if err := validateMemberRequest(operatorUID, req.Cid, []string{req.Uid}); err != nil {
		return err
	}
	if req.DurationSec < 0 {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "duration_sec 不能为负数")
	}
	if operatorUID == req.Uid {
		return errs.New(commonv1.Code_CODE_CANNOT_SELF, "不能禁言自己")
	}
	now := s.clock().UnixMilli()
	var until int64
	if req.DurationSec > 0 {
		if req.DurationSec > (math.MaxInt64-now)/1000 {
			return errs.New(commonv1.Code_CODE_INVALID_PARAM, "禁言时长溢出")
		}
		until = now + req.DurationSec*1000
	}
	result, err := s.store.MuteMember(ctx, MuteMemberInput{
		CID: req.Cid, OperatorUID: operatorUID, PrincipalRole: perm.RoleFromContext(ctx), TargetUID: req.Uid, MutedUntil: until, Now: now,
	})
	if err != nil {
		return wrapInternal(err)
	}
	if result.Event != nil {
		s.publishAsync(ctx, req.Cid, []*eventv1.Event{result.Event})
	}
	return nil
}

func (s *Service) HandleMuteAll(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb channelv1.MuteAllReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return nil, s.MuteAll(ctx, req.UID, &pb)
}

func (s *Service) MuteAll(ctx context.Context, operatorUID string, req *channelv1.MuteAllReq) error {
	if s == nil {
		return errs.Wrap(errors.New("group: Service 未初始化"), commonv1.Code_CODE_INTERNAL_ERROR, "")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if req == nil {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求不能为空")
	}
	if err := channel.ValidateUID(operatorUID); err != nil {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 非法")
	}
	if err := validateCID(req.Cid); err != nil {
		return err
	}
	result, err := s.store.MuteAll(ctx, MuteAllInput{
		CID: req.Cid, OperatorUID: operatorUID, PrincipalRole: perm.RoleFromContext(ctx), Muted: req.MuteAll, Now: s.clock().UnixMilli(),
	})
	if err != nil {
		return wrapInternal(err)
	}
	if result.Event != nil {
		s.publishAsync(ctx, req.Cid, []*eventv1.Event{result.Event})
	}
	return nil
}
