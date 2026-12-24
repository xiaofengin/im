package sync

import (
	"context"
	"errors"

	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/internal/perm"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

const maxMessageLimit = 100

// HandleGetMessages 是 logic.Server 的 GET_MESSAGES (304) 处理器。
func (s *Service) HandleGetMessages(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb syncv1.GetMessagesReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return s.GetMessages(ctx, req.UID, &pb)
}

// GetMessages 按方向分页返回当前消息，过滤本人隐藏和 clear_seq 之前的历史。
func (s *Service) GetMessages(ctx context.Context, uid string, req *syncv1.GetMessagesReq) (*syncv1.GetMessagesResp, error) {
	if s == nil {
		return nil, errs.Wrap(errors.New("sync: Service 未初始化"), commonv1.Code_CODE_INTERNAL_ERROR, "")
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
	if err := validateCID(req.Cid); err != nil {
		return nil, err
	}
	direction := req.Direction
	if direction == syncv1.PageDirection_PAGE_DIRECTION_UNSPECIFIED {
		direction = syncv1.PageDirection_PAGE_BEFORE
	}
	if direction != syncv1.PageDirection_PAGE_BEFORE && direction != syncv1.PageDirection_PAGE_AFTER {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "分页方向非法")
	}
	limit := clampLimit(req.Limit, maxMessageLimit)
	ch, err := s.store.Channel(ctx, req.Cid)
	if err != nil {
		return nil, wrapInternal(err)
	}
	if ch == nil {
		return nil, errs.ErrConvNotFound
	}
	isAdmin := perm.RoleFromContext(ctx) == auth.RoleAdmin
	uc, err := s.store.UserConversation(ctx, uid, req.Cid)
	if err != nil {
		return nil, wrapInternal(err)
	}
	if uc == nil && !isAdmin {
		return nil, errs.ErrNotMember
	}
	if uc == nil {
		uc = &sqlcgen.UserConversation{Uid: uid, Cid: req.Cid, JoinedSeq: 1}
	}
	startSeq := visibleStart(ch.MinSeq, uc.JoinedSeq, uc.ClearSeq)
	resp := &syncv1.GetMessagesResp{StartSeq: startSeq}
	if uc.LeftSeq > 0 && !isAdmin {
		return resp, nil
	}
	// 查询下界对齐 start_seq：seq > startSeq-1 即 seq >= startSeq，保证 min_seq 先于物理清理推进时也绝不返回越界旧消息。
	floor := startSeq - 1
	if startSeq == 0 {
		floor = 0
	}
	rows, err := s.store.ListVisibleMessages(ctx, uid, req.Cid, direction, req.AnchorSeq, floor, limit+1)
	if err != nil {
		return nil, wrapInternal(err)
	}
	if len(rows) > limit {
		resp.HasMore = true
		rows = rows[:limit]
	}
	if direction == syncv1.PageDirection_PAGE_BEFORE && ch.MinSeq > 1 && ch.MinSeq > uc.ClearSeq && !resp.HasMore {
		resp.Expired = true
	}
	resp.Messages = make([]*messagev1.Message, 0, len(rows))
	for i := range rows {
		resp.Messages = append(resp.Messages, messageFromDB(&rows[i]))
	}
	return resp, nil
}
