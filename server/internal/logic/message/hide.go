package message

import (
	"context"

	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/pkg/errs"
)

func (s *Service) hide(ctx context.Context, operatorUID string, req *messagev1.DeleteMsgReq) (*messagev1.DeleteMsgResp, error) {
	seqs, err := normalizeDeleteParams(operatorUID, req.Cid, req.Seq)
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
	if err := s.checkChannel(ctx, operatorUID, ch); err != nil {
		return nil, err
	}
	out, err := s.store.HideMessages(ctx, HideInput{
		UID: operatorUID, CID: req.Cid, Seqs: seqs, Now: s.clock().UnixMilli(),
	})
	if err != nil {
		return nil, wrapInternal(err)
	}
	if out.Applied {
		s.publishUserAsync(ctx, operatorUID, out.Event)
	}
	return &messagev1.DeleteMsgResp{Cid: req.Cid, Seq: seqs}, nil
}
