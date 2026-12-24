package channel

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/logic/channeltype"
	"github.com/xiaofeng/im/server/internal/logic/seqgen"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
	"google.golang.org/protobuf/proto"
)

const (
	// singleJoinedSeq 是单聊 user_conversations.joined_seq 的取值。
	// 单聊事件从 seq 1 开始（包含 channel.created 事件 110），见 database.md §2.3。
	singleJoinedSeq uint64 = 1
)

var (
	// ErrInvalidArgument 表示调用参数错误（tx 为 nil 等）。
	ErrInvalidArgument = errors.New("channel: 参数非法")
	// ErrTypeDisabled 表示频道类型被配置禁用（或缺失）。
	ErrTypeDisabled = errors.New("channel: 频道类型未启用")
	// ErrChannelTypeMismatch 表示同 cid 的已有会话类型与预期不一致（数据异常）。
	ErrChannelTypeMismatch = errors.New("channel: 已有会话类型不一致")
	// ErrChannelUnavailable 表示已有会话不可用（status != 1）。
	ErrChannelUnavailable = errors.New("channel: 会话不可用")
)

// TypeProvider 返回频道类型当前配置（*channeltype.Registry 满足）。
type TypeProvider interface {
	Get(name string) (channeltype.Type, bool)
}

// Option 配置 Service。
type Option func(*Service)

// WithClock 注入时钟，仅供测试。
func WithClock(now func() time.Time) Option {
	return func(s *Service) {
		if now != nil {
			s.now = now
		}
	}
}

func WithSeqAllocator(alloc channelSeqAllocator) Option {
	return func(s *Service) {
		if alloc != nil {
			s.seq = alloc
		}
	}
}

// Service 是频道创建与成员管理的业务逻辑。除可注入的时钟外无状态，并发安全。
type Service struct {
	types TypeProvider
	now   func() time.Time
	seq   channelSeqAllocator
}

type channelSeqAllocator interface {
	AllocChannelSeq(ctx context.Context, tx *sql.Tx, cid string) (uint64, error)
}

// New 创建 Service。types 不能为 nil。
func New(types TypeProvider, opts ...Option) (*Service, error) {
	if types == nil {
		return nil, fmt.Errorf("%w: TypeProvider 不能为 nil", ErrInvalidArgument)
	}
	s := &Service{types: types, now: time.Now, seq: seqgen.New()}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	return s, nil
}

func (s *Service) nowMs() int64 {
	if s == nil || s.now == nil {
		return time.Now().UnixMilli()
	}
	return s.now().UnixMilli()
}

// SingleResult 是 CreateSingle 的结果。
type SingleResult struct {
	// CID 是按规则生成的单聊 id：s:{较小 uid}:{较大 uid}。
	CID string
	// Members 是两个成员，按 cid 规则排序（较小 uid 在前）。
	Members [2]string
	// Created 表示本次调用新建了 channels 行；false 表示会话已存在（幂等重入）。
	Created bool
	// Channel 是会话当前行（包含 max_seq / msg_count 等最新值）。
	Channel     sqlcgen.Channel
	Reactivated []string
	Event       *eventv1.Event
}

// txQueries 是 CreateSingle 用到的查询集合（*sqlcgen.Queries 满足）。
// 抽成接口便于在不依赖真实数据库的情况下做单元测试。
type txQueries interface {
	CreateChannel(ctx context.Context, arg sqlcgen.CreateChannelParams) (int64, error)
	GetChannel(ctx context.Context, cid string) (sqlcgen.Channel, error)
	GetUserConversation(ctx context.Context, arg sqlcgen.GetUserConversationParams) (sqlcgen.UserConversation, error)
	UpsertUserConversation(ctx context.Context, arg sqlcgen.UpsertUserConversationParams) error
}

var _ txQueries = (*sqlcgen.Queries)(nil)

// CreateSingle 在当前事务内幂等创建单聊会话，并确保双方的 user_conversations 行存在。
//
// 语义（docs/design/conversation.md、database.md §2.3）：
//
//   - cid 按双方 uid 排序生成 s:{较小}:{较大}；重复调用（包括参数顺序颠倒）
//     返回同一个会话，Created=false。
//   - 新建 channels 行：type=1（单聊）、member_count=2、status=1，
//     create_req_id 为 NULL（不参与群建幂等唯一键），created_at=updated_at=now。
//   - 新建时为双方各写一行 user_conversations：conv_type=1、peer_uid=对方、
//     joined_seq=1、read_seq=1、read_msg_index=当前 msg_count（新会话为 0），
//     保证新会话没有未读。
//   - 幂等重入时不覆盖已存在的 user_conversations（保留 read_seq/read_msg_index、
//     pinned、muted、clear_seq 等用户状态）；如果某个成员的行缺失则补写。
//   - messaging 频道类型被禁用时返回 ErrTypeDisabled。
//
// 调用方必须传入 *sql.Tx，并在同一事务中完成后续写入（例如 P7-2 的
// channel.created 事件 110）；任何一步失败都应回滚整个事务。
func (s *Service) CreateSingle(ctx context.Context, tx *sql.Tx, uidA, uidB string) (*SingleResult, error) {
	if tx == nil {
		return nil, fmt.Errorf("%w: tx 不能为 nil", ErrInvalidArgument)
	}
	return s.createSingle(ctx, sqlcgen.New(tx), uidA, uidB)
}

func (s *Service) createSingle(ctx context.Context, q txQueries, uidA, uidB string) (*SingleResult, error) {
	if s == nil || s.types == nil {
		return nil, fmt.Errorf("%w: Service 未初始化", ErrInvalidArgument)
	}
	if q == nil {
		return nil, fmt.Errorf("%w: tx 不能为 nil", ErrInvalidArgument)
	}

	typ, ok := s.types.Get(channeltype.Messaging)
	if !ok {
		return nil, fmt.Errorf("%w: 缺少 %s 类型配置", ErrTypeDisabled, channeltype.Messaging)
	}
	if !typ.Enabled {
		return nil, fmt.Errorf("%w: %s", ErrTypeDisabled, channeltype.Messaging)
	}

	cid, err := SingleCID(uidA, uidB)
	if err != nil {
		return nil, err
	}
	low, high, err := ParseSingleCID(cid)
	if err != nil {
		// SingleCID 刚生成，理论上不可达。
		return nil, err
	}
	convType := int8(typ.ConvType)
	now := s.nowMs()

	affected, err := q.CreateChannel(ctx, sqlcgen.CreateChannelParams{
		Cid:         cid,
		Type:        convType,
		MemberCount: 2,
		MaxMembers:  int32(typ.MaxMembers),
		MuteAll:     0,
		InviteMode:  1,
		CreatedAt:   now,
		UpdatedAt:   now,
	})
	if err != nil {
		return nil, fmt.Errorf("channel: 创建单聊 %s: %w", cid, err)
	}
	created := affected > 0

	ch, err := q.GetChannel(ctx, cid)
	if err != nil {
		return nil, fmt.Errorf("channel: 读取单聊 %s: %w", cid, err)
	}
	if ch.Type != convType {
		return nil, fmt.Errorf("%w: cid=%s type=%d want=%d", ErrChannelTypeMismatch, cid, ch.Type, convType)
	}
	if ch.Status != 1 {
		return nil, fmt.Errorf("%w: cid=%s status=%d", ErrChannelUnavailable, cid, ch.Status)
	}

	var reactivated []string
	members := [2]string{low, high}
	for i, uid := range members {
		peer := members[1-i]
		existing, err := q.GetUserConversation(ctx, sqlcgen.GetUserConversationParams{
			Uid: uid,
			Cid: cid,
		})
		switch {
		case err == nil:
			if existing.LeftSeq > 0 {
				reactivated = append(reactivated, uid)
			}
		case errors.Is(err, sql.ErrNoRows):
			if err := q.UpsertUserConversation(ctx, sqlcgen.UpsertUserConversationParams{
				Uid:          uid,
				Cid:          cid,
				ConvType:     convType,
				PeerUid:      peer,
				JoinedSeq:    singleJoinedSeq,
				ReadSeq:      singleJoinedSeq,
				ReadMsgIndex: ch.MsgCount,
				CreatedAt:    now,
				UpdatedAt:    now,
			}); err != nil {
				return nil, fmt.Errorf("channel: 写入用户会话(%s, %s): %w", uid, cid, err)
			}
			reactivated = append(reactivated, uid)
		default:
			return nil, fmt.Errorf("channel: 查询用户会话(%s, %s): %w", uid, cid, err)
		}
	}

	return &SingleResult{
		CID: cid, Members: members, Created: created, Channel: ch, Reactivated: reactivated,
	}, nil
}

// CreateSingleWithEvent 在 CreateSingle 基础上为新建或恢复写入 channel.created(110)。
// 已存在且双方均未 left 时不产生事件；left_seq>0 的成员在新事件 seq 处恢复，保留其他成员状态。
func (s *Service) CreateSingleWithEvent(ctx context.Context, tx *sql.Tx, uidA, uidB, operatorUID string) (*SingleResult, error) {
	if tx == nil {
		return nil, fmt.Errorf("%w: tx 不能为 nil", ErrInvalidArgument)
	}
	if uidA == uidB {
		return nil, errs.New(commonv1.Code_CODE_CANNOT_SELF, "不能与自己创建单聊")
	}
	result, err := s.CreateSingle(ctx, tx, uidA, uidB)
	if err != nil {
		return nil, err
	}
	if !result.Created && len(result.Reactivated) == 0 {
		return result, nil
	}
	seq, err := s.seq.AllocChannelSeq(ctx, tx, result.CID)
	if err != nil {
		return nil, fmt.Errorf("channel: 分配创建事件 seq: %w", err)
	}
	q := sqlcgen.New(tx)
	for _, uid := range result.Reactivated {
		peer := uidB
		if uid == uidB {
			peer = uidA
		}
		if err := q.UpsertUserConversation(ctx, sqlcgen.UpsertUserConversationParams{
			Uid: uid, Cid: result.CID, ConvType: 1, PeerUid: peer,
			JoinedSeq: seq, ReadSeq: seq, ReadMsgIndex: result.Channel.MsgCount,
			CreatedAt: s.nowMs(), UpdatedAt: s.nowMs(),
		}); err != nil {
			return nil, fmt.Errorf("channel: 恢复用户会话 %s: %w", uid, err)
		}
	}
	now := s.nowMs()
	event := &eventv1.Event{
		Type: eventv1.EventType_EVENT_CHANNEL_CREATED, Cid: result.CID, ChannelSeq: seq,
		OperatorUid: operatorUID, CreatedAt: now,
		Payload: &eventv1.Event_ChannelCreated{ChannelCreated: &channelv1.GroupInfo{
			Cid: result.CID, Name: result.Channel.Name, Avatar: result.Channel.Avatar,
			Notice: result.Channel.Notice, MemberCount: 2, Status: 1, CreatedAt: result.Channel.CreatedAt,
		}},
	}
	payload, err := proto.Marshal(event)
	if err != nil {
		return nil, fmt.Errorf("channel: 序列化 channel.created: %w", err)
	}
	if err := q.InsertChannelEvent(ctx, sqlcgen.InsertChannelEventParams{
		Cid: result.CID, Seq: seq, Type: int16(eventv1.EventType_EVENT_CHANNEL_CREATED),
		OperatorUid: operatorUID, Payload: payload, CreatedAt: now,
	}); err != nil {
		return nil, fmt.Errorf("channel: 写入 channel.created 事件: %w", err)
	}
	result.Channel.MaxSeq = seq
	result.Event = event
	return result, nil
}
