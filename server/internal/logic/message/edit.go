package message

import (
	"context"
	"errors"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/internal/logic/seqgen"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

const fallbackEditWindowSec = 900

// HandleEdit 是 logic.Server 的 EDIT_MSG 处理器。
func (s *Service) HandleEdit(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb messagev1.EditMsgReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return s.Edit(ctx, req.UID, &pb)
}

// Edit 修改本人消息，递增版本并写入可离线恢复的 message.edited 事件。
func (s *Service) Edit(ctx context.Context, senderUID string, req *messagev1.EditMsgReq) (*messagev1.EditMsgResp, error) {
	if s == nil {
		return nil, errs.Wrap(errors.New("message: Service 未初始化"), commonv1.Code_CODE_INTERNAL_ERROR, "")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求不能为空")
	}
	if err := validateEditParams(senderUID, req); err != nil {
		return nil, err
	}
	ch, err := s.store.GetChannel(ctx, req.Cid)
	if err != nil {
		return nil, wrapInternal(err)
	}
	if ch == nil {
		return nil, errs.ErrConvNotFound
	}
	if err := s.checkChannel(ctx, senderUID, ch); err != nil {
		return nil, err
	}
	m, err := s.store.GetMessageBySeq(ctx, req.Cid, req.Seq)
	if err != nil {
		return nil, wrapInternal(err)
	}
	windowSec, customEnabled := s.editSettings()
	now := s.clock().UnixMilli()
	if err := validateEditableMessage(m, senderUID, now, windowSec, customEnabled); err != nil {
		return nil, err
	}
	if err := s.validateContent(messagev1.MsgType(m.Type), req.Content); err != nil {
		return nil, err
	}
	out, err := s.store.EditMessage(ctx, EditInput{
		CID: req.Cid, Seq: req.Seq, SenderUID: senderUID, Content: req.Content,
		Now: now, EditWindowSec: windowSec, CustomEditEnabled: customEnabled,
	})
	if errors.Is(err, seqgen.ErrChannelNotFound) {
		return nil, errs.ErrConvNotFound
	}
	if err != nil {
		return nil, wrapInternal(err)
	}
	s.publishAsync(ctx, ch, senderUID, out.Event)
	return &messagev1.EditMsgResp{
		Cid: req.Cid, Seq: req.Seq, Version: out.Version, EditedAt: out.EditedAt,
	}, nil
}

func validateEditParams(senderUID string, req *messagev1.EditMsgReq) error {
	if senderUID == "" {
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

func (s *Service) editSettings() (uint32, bool) {
	if s.cfg != nil {
		if cfg := s.cfg.Get(); cfg != nil {
			return cfg.Gateway.Client.EditWindowSec, cfg.Gateway.Client.CustomEditEnabled
		}
	}
	return fallbackEditWindowSec, false
}

func validateEditableMessage(m *sqlcgen.Message, senderUID string, now int64, windowSec uint32, customEnabled bool) error {
	if m == nil {
		return errs.ErrMsgNotFound
	}
	if m.SenderUid != senderUID {
		return errs.ErrMsgForbidden
	}
	if m.Status != int8(messagev1.MsgStatus_MSG_STATUS_NORMAL) {
		return errs.ErrMsgGone
	}
	typ := messagev1.MsgType(m.Type)
	if typ != messagev1.MsgType_MSG_TEXT && (typ != messagev1.MsgType_MSG_CUSTOM || !customEnabled) {
		return errs.ErrMsgTypeNotEditable
	}
	if windowSec == 0 || now-m.CreatedAt > int64(windowSec)*1000 {
		return errs.ErrEditWindowExpired
	}
	return nil
}
