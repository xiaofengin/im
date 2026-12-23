package read

import (
	"context"
	"errors"
	"math"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/pkg/errs"
)

// HandleGetReadReceipt 是 logic.Server 的 GET_READ_RECEIPT 处理器。
func (s *Service) HandleGetReadReceipt(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb messagev1.GetReadReceiptReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return s.GetReadReceipt(ctx, req.UID, &pb)
}

// GetReadReceipt 返回群消息的已读人数、未读人数和小群已读名单。
func (s *Service) GetReadReceipt(ctx context.Context, uid string, req *messagev1.GetReadReceiptReq) (*messagev1.GetReadReceiptResp, error) {
	if s == nil {
		return nil, errs.Wrap(errors.New("read: Service 未初始化"), commonv1.Code_CODE_INTERNAL_ERROR, "")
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
	if utf8.RuneCountInString(req.Cid) > maxCIDLen || hasControl(req.Cid) {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "cid 非法")
	}
	if req.Seq == 0 {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "seq 必须大于 0")
	}
	ch, _, err := s.checkConversation(ctx, uid, req.Cid)
	if err != nil {
		return nil, err
	}
	if channelv1.ConvType(ch.Type) != channelv1.ConvType_CONV_TYPE_GROUP {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "只有群聊支持已读回执")
	}
	if s.types != nil {
		typ, ok := s.types.ByConvType(channelv1.ConvType_CONV_TYPE_GROUP)
		if !ok || !typ.ReadReceipts {
			return nil, errs.New(commonv1.Code_CODE_UNSUPPORTED_CMD, "群已读回执未启用")
		}
	}
	msg, err := s.store.MessageBySeq(ctx, req.Cid, req.Seq)
	if err != nil {
		return nil, wrapInternal(err)
	}
	if msg == nil {
		return nil, errs.ErrMsgNotFound
	}
	count, err := s.store.CountConversationReaders(ctx, req.Cid, req.Seq)
	if err != nil {
		return nil, wrapInternal(err)
	}
	if count < 0 {
		count = 0
	}
	if count > math.MaxUint32 {
		count = math.MaxUint32
	}
	resp := &messagev1.GetReadReceiptResp{ReadCount: uint32(count)}
	if int64(ch.MemberCount) > count {
		resp.UnreadCount = uint32(int64(ch.MemberCount) - count)
	}
	threshold := uint32(0)
	if s.types != nil {
		if typ, ok := s.types.ByConvType(channelv1.ConvType_CONV_TYPE_GROUP); ok {
			threshold = typ.FullPushThreshold
		}
	}
	if threshold == 0 || ch.MemberCount <= int32(threshold) {
		resp.ReadUids, err = s.store.ListConversationReaders(ctx, req.Cid, req.Seq, int(ch.MemberCount))
		if err != nil {
			return nil, wrapInternal(err)
		}
	}
	return resp, nil
}
