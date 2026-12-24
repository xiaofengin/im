package group

import (
	"context"
	"errors"
	"strconv"

	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	"github.com/xiaofeng/im/server/internal/auth"
	"github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/internal/logic/channel"
	"github.com/xiaofeng/im/server/internal/perm"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

func (s *Service) HandleGetGroup(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb channelv1.GetGroupReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return s.GetGroup(ctx, req.UID, &pb)
}

func (s *Service) GetGroup(ctx context.Context, uid string, req *channelv1.GetGroupReq) (*channelv1.GroupInfo, error) {
	if s == nil {
		return nil, errs.Wrap(errors.New("group: Service 未初始化"), commonv1.Code_CODE_INTERNAL_ERROR, "")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求不能为空")
	}
	if err := channel.ValidateUID(uid); err != nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 非法")
	}
	if err := validateCID(req.Cid); err != nil {
		return nil, err
	}
	ch, err := s.readableGroup(ctx, uid, req.Cid)
	if err != nil {
		return nil, err
	}
	version, err := s.store.MemberVersion(ctx, req.Cid)
	if err != nil {
		return nil, wrapInternal(err)
	}
	return &channelv1.GroupInfo{
		Cid: ch.Cid, Name: ch.Name, Avatar: ch.Avatar, Notice: ch.Notice, OwnerUid: ch.OwnerUid,
		MemberCount: uint32(ch.MemberCount), MaxMembers: uint32(ch.MaxMembers), MuteAll: ch.MuteAll != 0,
		InviteMode: uint32(ch.InviteMode), Status: uint32(ch.Status), Extra: nullBytes(ch.Extra),
		CreatedAt: ch.CreatedAt, MemberVersion: version,
	}, nil
}

func (s *Service) HandleGetMembers(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb channelv1.GetMembersReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return s.GetMembers(ctx, req.UID, &pb)
}

func (s *Service) GetMembers(ctx context.Context, uid string, req *channelv1.GetMembersReq) (*channelv1.GetMembersResp, error) {
	if s == nil {
		return nil, errs.Wrap(errors.New("group: Service 未初始化"), commonv1.Code_CODE_INTERNAL_ERROR, "")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求不能为空")
	}
	if err := channel.ValidateUID(uid); err != nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 非法")
	}
	if err := validateCID(req.Cid); err != nil {
		return nil, err
	}
	offset := 0
	if req.Cursor != "" {
		parsed, err := strconv.ParseUint(req.Cursor, 10, 32)
		if err != nil {
			return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "成员分页游标非法")
		}
		offset = int(parsed)
	}
	if _, err := s.readableGroup(ctx, uid, req.Cid); err != nil {
		return nil, err
	}
	limit := int(req.Limit)
	if limit <= 0 || limit > 200 {
		limit = 200
	}
	rows, err := s.store.ListMembers(ctx, req.Cid, limit+1, offset)
	if err != nil {
		return nil, wrapInternal(err)
	}
	hasMore := len(rows) > limit
	if hasMore {
		rows = rows[:limit]
	}
	resp := &channelv1.GetMembersResp{}
	for _, member := range rows {
		resp.Members = append(resp.Members, &channelv1.GroupMember{
			Uid: member.Uid, Role: uint32(member.Role), MutedUntil: member.MutedUntil,
			InviterUid: member.InviterUid, JoinedAt: member.JoinedAt,
		})
	}
	if hasMore {
		resp.NextCursor = strconv.Itoa(offset + len(rows))
	}
	resp.MemberVersion, err = s.store.MemberVersion(ctx, req.Cid)
	if err != nil {
		return nil, wrapInternal(err)
	}
	return resp, nil
}

func (s *Service) readableGroup(ctx context.Context, uid, cid string) (*sqlcgen.Channel, error) {
	ch, err := s.store.Channel(ctx, cid)
	if err != nil {
		return nil, wrapInternal(err)
	}
	if ch == nil || ch.Type != 2 {
		return nil, errs.ErrConvNotFound
	}
	if ch.Status != 1 {
		return nil, errs.ErrGroupDismissed
	}
	if perm.RoleFromContext(ctx) == auth.RoleAdmin {
		return ch, nil
	}
	member, err := s.store.ChannelMember(ctx, cid, uid)
	if err != nil {
		return nil, wrapInternal(err)
	}
	if member == nil {
		return nil, errs.ErrNotMember
	}
	return ch, nil
}
