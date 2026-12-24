package message

import (
	"context"
	"errors"
	"sort"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/internal/logic/seqgen"
	"github.com/xiaofeng/im/server/internal/perm"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

// HandleDelete 是 logic.Server 的 DELETE_MSG 处理器。
func (s *Service) HandleDelete(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb messagev1.DeleteMsgReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return s.Delete(ctx, req.UID, &pb)
}

// Delete 按 scope 对所有人批量软删除，或仅隐藏操作人自己的消息。
func (s *Service) Delete(ctx context.Context, operatorUID string, req *messagev1.DeleteMsgReq) (*messagev1.DeleteMsgResp, error) {
	if s == nil {
		return nil, errs.Wrap(errors.New("message: Service 未初始化"), commonv1.Code_CODE_INTERNAL_ERROR, "")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求不能为空")
	}
	if req.Scope == messagev1.DeleteScope_DELETE_SCOPE_UNSPECIFIED || req.Scope == messagev1.DeleteScope_DELETE_SCOPE_SELF {
		return s.hide(ctx, operatorUID, req)
	}
	seqs, err := validateDeleteParams(operatorUID, req)
	if err != nil {
		return nil, err
	}
	ch, err := s.store.GetChannel(ctx, req.Cid)
	if err != nil {
		return nil, wrapInternal(err)
	}
	if ch == nil {
		return nil, errs.ErrConvNotFound
	}
	isAdmin := perm.RoleFromContext(ctx) == auth.RoleAdmin
	if isAdmin {
		if ch.Status != 1 {
			if ch.Type == 2 {
				return nil, errs.ErrGroupDismissed
			}
			return nil, errs.ErrConvNotFound
		}
	} else if err := s.checkChannel(ctx, operatorUID, ch); err != nil {
		return nil, err
	}
	authorized, err := s.canManageGroup(ctx, ch, operatorUID)
	if err != nil {
		return nil, wrapInternal(err)
	}
	if perm.RoleFromContext(ctx) == auth.RoleAdmin {
		authorized = true
	}
	if !authorized {
		return nil, errs.ErrMsgForbidden
	}
	for _, seq := range seqs {
		m, err := s.store.GetMessageBySeq(ctx, req.Cid, seq)
		if err != nil {
			return nil, wrapInternal(err)
		}
		if err := validateDeletableMessage(m); err != nil {
			return nil, err
		}
	}
	out, err := s.store.DeleteMessages(ctx, DeleteInput{
		CID: req.Cid, Seqs: seqs, OperatorUID: operatorUID, Now: s.clock().UnixMilli(), Authorized: true,
	})
	if errors.Is(err, seqgen.ErrChannelNotFound) {
		return nil, errs.ErrConvNotFound
	}
	if err != nil {
		return nil, wrapInternal(err)
	}
	s.publishAsync(ctx, ch, operatorUID, out.Event)
	return &messagev1.DeleteMsgResp{Cid: req.Cid, Seq: seqs}, nil
}

func validateDeleteParams(operatorUID string, req *messagev1.DeleteMsgReq) ([]uint64, error) {
	if req.Scope != messagev1.DeleteScope_DELETE_SCOPE_ALL {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "scope 必须为 ALL")
	}
	return normalizeDeleteParams(operatorUID, req.Cid, req.Seq)
}

func normalizeDeleteParams(operatorUID, cid string, input []uint64) ([]uint64, error) {
	if operatorUID == "" {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 不能为空")
	}
	if cid == "" {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "cid 不能为空")
	}
	if utf8.RuneCountInString(cid) > maxCIDLen {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "cid 过长")
	}
	if hasControl(cid) {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "cid 含非法字符")
	}
	if len(input) == 0 {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "seq 列表不能为空")
	}
	seqs := append([]uint64(nil), input...)
	sort.Slice(seqs, func(i, j int) bool { return seqs[i] < seqs[j] })
	for i, seq := range seqs {
		if seq == 0 {
			return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "seq 必须大于 0")
		}
		if i > 0 && seqs[i-1] == seq {
			return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "seq 列表不能重复")
		}
	}
	return seqs, nil
}

func validateDeletableMessage(m *sqlcgen.Message) error {
	if m == nil {
		return errs.ErrMsgNotFound
	}
	if m.Status != int8(messagev1.MsgStatus_MSG_STATUS_NORMAL) &&
		m.Status != int8(messagev1.MsgStatus_MSG_STATUS_RECALLED) {
		return errs.ErrMsgGone
	}
	return nil
}
