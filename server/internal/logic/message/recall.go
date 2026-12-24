package message

import (
	"context"
	"errors"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/internal/logic/seqgen"
	"github.com/xiaofeng/im/server/internal/perm"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

const fallbackRecallWindowSec = 120

// HandleRecall 是 logic.Server 的 RECALL_MSG 处理器。
func (s *Service) HandleRecall(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb messagev1.RecallMsgReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return s.Recall(ctx, req.UID, &pb)
}

// Recall 撤回消息并写入可离线恢复的 message.recalled 事件。
func (s *Service) Recall(ctx context.Context, operatorUID string, req *messagev1.RecallMsgReq) (*messagev1.RecallMsgResp, error) {
	if s == nil {
		return nil, errs.Wrap(errors.New("message: Service 未初始化"), commonv1.Code_CODE_INTERNAL_ERROR, "")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求不能为空")
	}
	if err := validateRecallParams(operatorUID, req); err != nil {
		return nil, err
	}
	ch, err := s.store.GetChannel(ctx, req.Cid)
	if err != nil {
		return nil, wrapInternal(err)
	}
	if ch == nil {
		return nil, errs.ErrConvNotFound
	}
	if perm.RoleFromContext(ctx) == auth.RoleAdmin {
		if ch.Status != 1 {
			if ch.Type == 2 {
				return nil, errs.ErrGroupDismissed
			}
			return nil, errs.ErrConvNotFound
		}
	} else if err := s.checkChannel(ctx, operatorUID, ch); err != nil {
		return nil, err
	}
	m, err := s.store.GetMessageBySeq(ctx, req.Cid, req.Seq)
	if err != nil {
		return nil, wrapInternal(err)
	}
	unlimited, err := s.canManageGroup(ctx, ch, operatorUID)
	if err != nil {
		return nil, wrapInternal(err)
	}
	if perm.RoleFromContext(ctx) == auth.RoleAdmin {
		unlimited = true
	}
	now := s.clock().UnixMilli()
	windowSec := s.recallWindowSec()
	if err := validateRecallableMessage(m, operatorUID, now, windowSec, unlimited); err != nil {
		return nil, err
	}
	out, err := s.store.RecallMessage(ctx, RecallInput{
		CID: req.Cid, Seq: req.Seq, OperatorUID: operatorUID,
		Now: now, RecallWindowSec: windowSec, Unlimited: unlimited,
	})
	if errors.Is(err, seqgen.ErrChannelNotFound) {
		return nil, errs.ErrConvNotFound
	}
	if err != nil {
		return nil, wrapInternal(err)
	}
	s.publishAsync(ctx, ch, operatorUID, out.Event)
	return &messagev1.RecallMsgResp{Cid: req.Cid, Seq: out.EventSeq}, nil
}

func validateRecallParams(operatorUID string, req *messagev1.RecallMsgReq) error {
	if operatorUID == "" {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 不能为空")
	}
	if req.Cid == "" {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "cid 不能为空")
	}
	if utf8.RuneCountInString(req.Cid) > maxCIDLen {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "cid 过长")
	}
	if hasControl(req.Cid) {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "cid 含非法字符")
	}
	if req.Seq == 0 {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "seq 必须大于 0")
	}
	return nil
}

func (s *Service) recallWindowSec() uint32 {
	if s.cfg != nil {
		if cfg := s.cfg.Get(); cfg != nil {
			return cfg.Gateway.Client.RecallWindowSec
		}
	}
	return fallbackRecallWindowSec
}

func (s *Service) canManageGroup(ctx context.Context, ch *sqlcgen.Channel, operatorUID string) (bool, error) {
	if channelv1.ConvType(ch.Type) != channelv1.ConvType_CONV_TYPE_GROUP {
		return false, nil
	}
	if ch.OwnerUid == operatorUID {
		return true, nil
	}
	member, err := s.store.GetChannelMember(ctx, ch.Cid, operatorUID)
	if err != nil || member == nil {
		return false, err
	}
	return member.Role == 2 || member.Role == 3, nil
}

func validateRecallableMessage(m *sqlcgen.Message, operatorUID string, now int64, windowSec uint32, unlimited bool) error {
	if m == nil {
		return errs.ErrMsgNotFound
	}
	if m.Status != int8(messagev1.MsgStatus_MSG_STATUS_NORMAL) {
		return errs.ErrMsgGone
	}
	if unlimited {
		return nil
	}
	if m.SenderUid != operatorUID {
		return errs.ErrMsgForbidden
	}
	if windowSec == 0 || now-m.CreatedAt > int64(windowSec)*1000 {
		return errs.ErrRecallWindowExpired
	}
	return nil
}
