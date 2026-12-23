package message

import (
	"context"
	"errors"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/pkg/errs"
)

// HandleClearHistory 是 logic.Server 的 CLEAR_HISTORY 处理器。
func (s *Service) HandleClearHistory(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb messagev1.ClearHistoryReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return s.ClearHistory(ctx, req.UID, &pb)
}

// ClearHistory 推进本人 clear_seq、清零未读并同步到本人所有设备。
func (s *Service) ClearHistory(ctx context.Context, uid string, req *messagev1.ClearHistoryReq) (*messagev1.ClearHistoryResp, error) {
	if s == nil {
		return nil, errs.Wrap(errors.New("message: Service 未初始化"), commonv1.Code_CODE_INTERNAL_ERROR, "")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求不能为空")
	}
	if uid == "" {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 不能为空")
	}
	if req.Cid == "" {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "cid 不能为空")
	}
	if utf8.RuneCountInString(req.Cid) > maxCIDLen {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "cid 过长")
	}
	if hasControl(req.Cid) {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "cid 含非法字符")
	}
	ch, err := s.store.GetChannel(ctx, req.Cid)
	if err != nil {
		return nil, wrapInternal(err)
	}
	if ch == nil {
		return nil, errs.ErrConvNotFound
	}
	if err := s.checkChannel(ctx, uid, ch); err != nil {
		return nil, err
	}
	out, err := s.store.ClearHistory(ctx, ClearHistoryInput{UID: uid, CID: req.Cid, Now: s.clock().UnixMilli()})
	if err != nil {
		return nil, wrapInternal(err)
	}
	if out.Applied {
		s.publishUserAsync(ctx, uid, out.Event)
	}
	return &messagev1.ClearHistoryResp{Cid: req.Cid, ClearSeq: out.ClearSeq}, nil
}
