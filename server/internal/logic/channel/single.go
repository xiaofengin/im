package channel

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/xiaofeng/im/server/internal/logic/channeltype"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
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

// Service 是频道创建与成员管理的业务逻辑。除可注入的时钟外无状态，并发安全。
type Service struct {
	types TypeProvider
	now   func() time.Time
}

// New 创建 Service。types 不能为 nil。
func New(types TypeProvider, opts ...Option) (*Service, error) {
	if types == nil {
		return nil, fmt.Errorf("%w: TypeProvider 不能为 nil", ErrInvalidArgument)
	}
	s := &Service{types: types, now: time.Now}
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
	Channel sqlcgen.Channel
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

	members := [2]string{low, high}
	for i, uid := range members {
		peer := members[1-i]
		_, err := q.GetUserConversation(ctx, sqlcgen.GetUserConversationParams{
			Uid: uid,
			Cid: cid,
		})
		switch {
		case err == nil:
			// 已存在：保留用户的已读、置顶、免打扰等状态，不覆盖。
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
		default:
			return nil, fmt.Errorf("channel: 查询用户会话(%s, %s): %w", uid, cid, err)
		}
	}

	return &SingleResult{
		CID:     cid,
		Members: members,
		Created: created,
		Channel: ch,
	}, nil
}
