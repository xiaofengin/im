package group

import (
	"context"
	"errors"

	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/internal/logic/channel"
	"github.com/xiaofeng/im/server/internal/perm"
	"github.com/xiaofeng/im/server/pkg/errs"
)

func (s *Service) HandleAddMembers(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb channelv1.AddMembersReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return s.AddMembers(ctx, req.UID, &pb)
}

func (s *Service) AddMembers(ctx context.Context, operatorUID string, req *channelv1.AddMembersReq) (*channelv1.AddMembersResp, error) {
	if s == nil {
		return nil, errs.Wrap(errors.New("group: Service 未初始化"), commonv1.Code_CODE_INTERNAL_ERROR, "")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求不能为空")
	}
	if err := validateMemberRequest(operatorUID, req.Cid, req.Uids); err != nil {
		return nil, err
	}
	result, err := s.store.AddMembers(ctx, AddMembersInput{
		CID: req.Cid, OperatorUID: operatorUID, PrincipalRole: perm.RoleFromContext(ctx), UIDs: req.Uids, Now: s.clock().UnixMilli(),
	})
	if err != nil {
		return nil, wrapInternal(err)
	}
	if result.Event != nil {
		s.publishAsync(ctx, req.Cid, []*eventv1.Event{result.Event})
	}
	return &channelv1.AddMembersResp{AddedUids: result.AddedUIDs, FailedUids: result.FailedUIDs}, nil
}

func (s *Service) HandleRemoveMembers(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb channelv1.RemoveMembersReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return nil, s.RemoveMembers(ctx, req.UID, &pb)
}

func (s *Service) RemoveMembers(ctx context.Context, operatorUID string, req *channelv1.RemoveMembersReq) error {
	if s == nil {
		return errs.Wrap(errors.New("group: Service 未初始化"), commonv1.Code_CODE_INTERNAL_ERROR, "")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if req == nil {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求不能为空")
	}
	if err := validateMemberRequest(operatorUID, req.Cid, req.Uids); err != nil {
		return err
	}
	result, err := s.store.RemoveMember(ctx, RemoveMemberInput{
		CID: req.Cid, OperatorUID: operatorUID, PrincipalRole: perm.RoleFromContext(ctx), TargetUIDs: req.Uids, Reason: 1, Now: s.clock().UnixMilli(),
	})
	if err != nil {
		return wrapInternal(err)
	}
	s.publishMemberRemoval(ctx, req.Cid, result)
	return nil
}

func (s *Service) HandleQuitGroup(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb channelv1.QuitGroupReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return nil, s.QuitGroup(ctx, req.UID, &pb)
}

func (s *Service) QuitGroup(ctx context.Context, uid string, req *channelv1.QuitGroupReq) error {
	if s == nil {
		return errs.Wrap(errors.New("group: Service 未初始化"), commonv1.Code_CODE_INTERNAL_ERROR, "")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if req == nil {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求不能为空")
	}
	if err := channel.ValidateUID(uid); err != nil {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 非法")
	}
	if err := validateCID(req.Cid); err != nil {
		return err
	}
	result, err := s.store.RemoveMember(ctx, RemoveMemberInput{
		CID: req.Cid, OperatorUID: uid, PrincipalRole: perm.RoleFromContext(ctx), TargetUIDs: []string{uid}, Reason: 2, Now: s.clock().UnixMilli(),
	})
	if err != nil {
		return wrapInternal(err)
	}
	s.publishMemberRemoval(ctx, req.Cid, result)
	return nil
}

func validateMemberRequest(operatorUID, cid string, uids []string) error {
	if err := channel.ValidateUID(operatorUID); err != nil {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 非法")
	}
	if err := validateCID(cid); err != nil {
		return err
	}
	if len(uids) == 0 {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "成员列表不能为空")
	}
	for _, uid := range uids {
		if err := channel.ValidateUID(uid); err != nil {
			return errs.New(commonv1.Code_CODE_INVALID_PARAM, "成员 uid 非法")
		}
	}
	return nil
}

func (s *Service) publishMemberRemoval(ctx context.Context, cid string, result *RemoveMemberResult) {
	if result == nil {
		return
	}
	if result.ChannelEvent != nil {
		s.publishAsync(ctx, cid, []*eventv1.Event{result.ChannelEvent})
	}
	for i, event := range result.UserEvents {
		if event != nil && i < len(result.TargetUIDs) {
			s.publishUserAsync(ctx, result.TargetUIDs[i], event)
		}
	}
}

func (s *Service) publishUserAsync(ctx context.Context, uid string, event *eventv1.Event) {
	if (s.pub == nil && s.userKafka == nil) || uid == "" || event == nil {
		return
	}
	base := context.WithoutCancel(ctx)
	go func() {
		fctx, cancel := context.WithTimeout(base, publishTimeout)
		defer cancel()
		if s.userKafka != nil {
			if err := s.userKafka.PublishUserEvent(fctx, uid, event); err != nil {
				s.log.WarnContext(fctx, "Kafka 用户事件写入失败", "uid", uid, "event_type", event.GetType(), "err", err)
			}
		}
		if s.pub != nil {
			_ = s.pub.PublishEvent(fctx, []string{uid}, event)
		}
	}()
}
