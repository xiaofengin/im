package group

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"time"
	"unicode/utf8"

	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/logic"
	"github.com/xiaofeng/im/server/internal/logic/channel"
	"github.com/xiaofeng/im/server/internal/logic/channeltype"
	"github.com/xiaofeng/im/server/internal/logic/seqgen"
	"github.com/xiaofeng/im/server/internal/perm"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

const (
	maxCIDLen       = 140
	maxGroupNameLen = 64
	maxAvatarLen    = 512
	maxNoticeLen    = 2048
	maxExtraLen     = 4096
	maxCreateReqLen = 64
	publishTimeout  = 5 * time.Second
)

type TypeProvider interface {
	Get(name string) (channeltype.Type, bool)
}

type IDGenerator interface {
	Next() (int64, error)
}

type EventPublisher interface {
	PublishEvent(ctx context.Context, recipients []string, event *eventv1.Event) error
}

type ChannelEventProducer interface {
	PublishChannelEvent(ctx context.Context, event *eventv1.Event) error
}

type UserEventProducer interface {
	PublishUserEvent(ctx context.Context, uid string, event *eventv1.Event) error
}

type Options struct {
	Store     Store
	IDs       IDGenerator
	Types     TypeProvider
	Publisher EventPublisher
	Kafka     ChannelEventProducer
	UserKafka UserEventProducer
	Logger    *slog.Logger
	Clock     func() time.Time
}

type Service struct {
	store     Store
	ids       IDGenerator
	types     TypeProvider
	pub       EventPublisher
	kafka     ChannelEventProducer
	userKafka UserEventProducer
	log       *slog.Logger
	clock     func() time.Time
}

func New(opts Options) (*Service, error) {
	if opts.Store == nil {
		return nil, errors.New("group: Store 不能为 nil")
	}
	if opts.IDs == nil {
		return nil, errors.New("group: IDGenerator 不能为 nil")
	}
	if opts.Types == nil {
		return nil, errors.New("group: TypeProvider 不能为 nil")
	}
	clock := opts.Clock
	if clock == nil {
		clock = time.Now
	}
	log := opts.Logger
	if log == nil {
		log = slog.Default()
	}
	return &Service{store: opts.Store, ids: opts.IDs, types: opts.Types, pub: opts.Publisher,
		kafka: opts.Kafka, userKafka: opts.UserKafka, log: log, clock: clock}, nil
}

func (s *Service) HandleCreateGroup(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb channelv1.CreateGroupReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return s.CreateGroup(ctx, req.UID, &pb)
}

func (s *Service) CreateGroup(ctx context.Context, ownerUID string, req *channelv1.CreateGroupReq) (*channelv1.Conversation, error) {
	if s == nil {
		return nil, errs.Wrap(errors.New("group: Service 未初始化"), commonv1.Code_CODE_INTERNAL_ERROR, "")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求不能为空")
	}
	if err := channel.ValidateUID(ownerUID); err != nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "uid 非法")
	}
	if err := validateGroupText(req.Name, "name", maxGroupNameLen, true); err != nil {
		return nil, err
	}
	if err := validateGroupText(req.Avatar, "avatar", maxAvatarLen, false); err != nil {
		return nil, err
	}
	if err := validateGroupText(req.Notice, "notice", maxNoticeLen, false); err != nil {
		return nil, err
	}
	if err := validateGroupText(req.CreateReqId, "create_req_id", maxCreateReqLen, false); err != nil {
		return nil, err
	}
	if len(req.Extra) > maxExtraLen {
		return nil, errs.Newf(commonv1.Code_CODE_INVALID_PARAM, "extra 不能超过 %d 字节", maxExtraLen)
	}
	typ, ok := s.types.Get(channeltype.Group)
	if !ok || !typ.Enabled {
		return nil, errs.New(commonv1.Code_CODE_MSG_FORBIDDEN, "群聊类型未启用")
	}
	members := make([]string, 0, len(req.MemberUids))
	seen := map[string]bool{ownerUID: true}
	for _, uid := range req.MemberUids {
		if err := channel.ValidateUID(uid); err != nil {
			return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "初始成员 uid 非法")
		}
		if seen[uid] {
			continue
		}
		seen[uid] = true
		members = append(members, uid)
	}
	if typ.MaxMembers < 0 || (typ.MaxMembers > 0 && len(members)+1 > typ.MaxMembers) {
		return nil, errs.ErrGroupFull
	}
	rawID, err := s.ids.Next()
	if err != nil {
		return nil, wrapInternal(err)
	}
	if rawID <= 0 {
		return nil, errs.New(commonv1.Code_CODE_INTERNAL_ERROR, "群 ID 生成失败")
	}
	result, err := s.store.CreateGroup(ctx, CreateInput{
		CID: fmt.Sprintf("g:%d", rawID), OwnerUID: ownerUID, Name: req.Name,
		Avatar: req.Avatar, Notice: req.Notice, Extra: req.Extra, MaxMembers: int32(typ.MaxMembers),
		InviteMode: 1, CreateReqID: req.CreateReqId, MemberUIDs: members, Now: s.clock().UnixMilli(),
	})
	if err != nil {
		return nil, wrapInternal(err)
	}
	s.publishAsync(ctx, result.Channel.Cid, result.Events)
	return conversationFromChannel(result.Channel, 3), nil
}

func (s *Service) HandleUpdateGroup(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb channelv1.UpdateGroupReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return nil, s.UpdateGroup(ctx, req.UID, &pb)
}

func (s *Service) UpdateGroup(ctx context.Context, operatorUID string, req *channelv1.UpdateGroupReq) error {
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
	if req.InviteMode > 2 {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "invite_mode 非法")
	}
	if err := validateGroupText(req.Name, "name", maxGroupNameLen, false); err != nil {
		return err
	}
	if err := validateGroupText(req.Avatar, "avatar", maxAvatarLen, false); err != nil {
		return err
	}
	if err := validateGroupText(req.Notice, "notice", maxNoticeLen, false); err != nil {
		return err
	}
	if len(req.Extra) > maxExtraLen {
		return errs.Newf(commonv1.Code_CODE_INVALID_PARAM, "extra 不能超过 %d 字节", maxExtraLen)
	}
	result, err := s.store.UpdateGroup(ctx, UpdateInput{
		CID: req.Cid, OperatorUID: operatorUID, PrincipalRole: perm.RoleFromContext(ctx), Name: optionalString(req.Name),
		Avatar: optionalString(req.Avatar), Notice: optionalString(req.Notice),
		InviteMode: int8(req.InviteMode), Extra: req.Extra, ExtraSet: req.Extra != nil, Now: s.clock().UnixMilli(),
	})
	if err != nil {
		return wrapInternal(err)
	}
	if result.Event != nil {
		s.publishAsync(ctx, req.Cid, []*eventv1.Event{result.Event})
	}
	return nil
}

func (s *Service) HandleDismissGroup(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb channelv1.DismissGroupReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return nil, s.DismissGroup(ctx, req.UID, &pb)
}

func (s *Service) DismissGroup(ctx context.Context, operatorUID string, req *channelv1.DismissGroupReq) error {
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
	result, err := s.store.DismissGroup(ctx, AdminInput{CID: req.Cid, OperatorUID: operatorUID, PrincipalRole: perm.RoleFromContext(ctx), Now: s.clock().UnixMilli()})
	if err != nil {
		return wrapInternal(err)
	}
	s.publishAsync(ctx, req.Cid, []*eventv1.Event{result.Event})
	return nil
}

func (s *Service) HandleTransferGroup(ctx context.Context, req *logic.Request) (proto.Message, error) {
	if req == nil {
		return nil, errs.New(commonv1.Code_CODE_INVALID_PARAM, "请求为空")
	}
	var pb channelv1.TransferGroupReq
	if err := req.Decode(&pb); err != nil {
		return nil, errs.Wrap(err, commonv1.Code_CODE_INVALID_PARAM, "请求参数解析失败")
	}
	return nil, s.TransferGroup(ctx, req.UID, &pb)
}

func (s *Service) TransferGroup(ctx context.Context, operatorUID string, req *channelv1.TransferGroupReq) error {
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
	if err := channel.ValidateUID(req.NewOwnerUid); err != nil {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "新群主 uid 非法")
	}
	if err := validateCID(req.Cid); err != nil {
		return err
	}
	result, err := s.store.TransferGroup(ctx, TransferInput{
		CID: req.Cid, OperatorUID: operatorUID, PrincipalRole: perm.RoleFromContext(ctx), NewOwnerUID: req.NewOwnerUid, Now: s.clock().UnixMilli(),
	})
	if err != nil {
		return wrapInternal(err)
	}
	s.publishAsync(ctx, req.Cid, []*eventv1.Event{result.Event})
	return nil
}

func (s *Service) publishAsync(ctx context.Context, cid string, events []*eventv1.Event) {
	if (s.pub == nil && s.kafka == nil) || cid == "" || len(events) == 0 {
		return
	}
	base := context.WithoutCancel(ctx)
	go func() {
		fctx, cancel := context.WithTimeout(base, publishTimeout)
		defer cancel()
		recipients := []string(nil)
		if s.pub != nil {
			var err error
			recipients, err = s.store.ListChannelMemberUIDs(fctx, cid)
			if err != nil {
				s.log.WarnContext(fctx, "群事件接收者查询失败", "cid", cid, "err", err)
			}
		}
		for _, event := range events {
			if event == nil {
				continue
			}
			if s.kafka != nil {
				if err := s.kafka.PublishChannelEvent(fctx, event); err != nil {
					s.log.WarnContext(fctx, "Kafka 群事件写入失败", "cid", cid, "event_type", event.GetType(), "err", err)
				}
			}
			if s.pub != nil && len(recipients) > 0 {
				_ = s.pub.PublishEvent(fctx, recipients, event)
			}
		}
	}()
}

func conversationFromChannel(ch *sqlcgen.Channel, role uint32) *channelv1.Conversation {
	return &channelv1.Conversation{
		Cid: ch.Cid, Type: channelv1.ConvType_CONV_TYPE_GROUP, Name: ch.Name, Avatar: ch.Avatar,
		Status: uint32(ch.Status), OwnerUid: ch.OwnerUid, MemberCount: uint32(ch.MemberCount),
		MuteAll: ch.MuteAll != 0, InviteMode: uint32(ch.InviteMode), Notice: ch.Notice,
		Extra: nullBytes(ch.Extra), MyRole: role, MaxSeq: ch.MaxSeq, StartSeq: 1,
		MsgCount: ch.MsgCount, ReadSeq: ch.MaxSeq, ReadMsgIndex: ch.MsgCount,
		LastMsgAt: ch.LastMsgAt,
	}
}

func nullBytes(v sql.NullString) []byte {
	if !v.Valid {
		return nil
	}
	return []byte(v.String)
}

func optionalString(v string) *string {
	if v == "" {
		return nil
	}
	return &v
}

func validateCID(cid string) error {
	if cid == "" {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "cid 不能为空")
	}
	if utf8.RuneCountInString(cid) > maxCIDLen || hasControl(cid) {
		return errs.New(commonv1.Code_CODE_INVALID_PARAM, "cid 非法")
	}
	return nil
}

func validateGroupText(value, field string, max int, required bool) error {
	if required && value == "" {
		return errs.Newf(commonv1.Code_CODE_INVALID_PARAM, "%s 不能为空", field)
	}
	if utf8.RuneCountInString(value) > max {
		return errs.Newf(commonv1.Code_CODE_INVALID_PARAM, "%s 过长", field)
	}
	if hasControl(value) {
		return errs.Newf(commonv1.Code_CODE_INVALID_PARAM, "%s 含非法字符", field)
	}
	return nil
}

func hasControl(value string) bool {
	for i := 0; i < len(value); i++ {
		if value[i] < 0x20 || value[i] == 0x7f {
			return true
		}
	}
	return false
}

func wrapInternal(err error) error {
	if err == nil {
		return nil
	}
	var ee *errs.Error
	if errors.As(err, &ee) {
		return err
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return err
	}
	if errors.Is(err, seqgen.ErrChannelNotFound) {
		return errs.ErrConvNotFound
	}
	return errs.Wrap(err, commonv1.Code_CODE_INTERNAL_ERROR, "")
}
