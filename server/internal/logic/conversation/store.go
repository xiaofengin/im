package conversation

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"

	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/logic/seqgen"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
)

// Store 是会话设置服务依赖的持久化接口，生产实现为 MySQLStore。
type Store interface {
	// GetChannel 查询会话；不存在返回 (nil, nil)。
	GetChannel(ctx context.Context, cid string) (*sqlcgen.Channel, error)
	// GetChannelMember 查询群成员；不存在返回 (nil, nil)。
	GetChannelMember(ctx context.Context, cid, uid string) (*sqlcgen.ChannelMember, error)
	// GetUserConversation 查询用户在会话中的关系；不存在返回 (nil, nil)。
	GetUserConversation(ctx context.Context, uid, cid string) (*sqlcgen.UserConversation, error)
	// UpdateSettings 在一个事务内更新置顶/免打扰，并写入 conversation.settings 用户事件。
	UpdateSettings(ctx context.Context, in SettingsInput) (*SettingsResult, error)
}

// SettingsInput 是一次会话设置更新的输入。
type SettingsInput struct {
	UID string
	CID string
	// Pinned / Muted 是客户端期望的目标状态（非增量切换）。
	Pinned bool
	Muted  bool
	// Now 是服务端毫秒时间戳，由 Service 统一取一次。
	Now int64
}

// SettingsResult 是一次会话设置更新的结果。
type SettingsResult struct {
	// Applied 表示设置确实发生变化并写入了用户事件。
	Applied bool
	// Pinned / PinnedAt / Muted 是落库后的有效设置（未变化时为当前值）。
	Pinned   bool
	PinnedAt int64
	Muted    bool
	// Event 是写入 user_events 的 conversation.settings 完整事件（Applied 时非 nil）。
	Event *eventv1.Event
}

// MySQLStore 基于 MySQL 实现 Store。
type MySQLStore struct {
	db    *sql.DB
	alloc *seqgen.Allocator
}

// NewMySQLStore 创建 MySQLStore。db 不能为 nil；alloc 为 nil 时使用 seqgen.New()。
func NewMySQLStore(db *sql.DB, alloc *seqgen.Allocator) (*MySQLStore, error) {
	if db == nil {
		return nil, errors.New("conversation: db 不能为 nil")
	}
	if alloc == nil {
		alloc = seqgen.New()
	}
	return &MySQLStore{db: db, alloc: alloc}, nil
}

var _ Store = (*MySQLStore)(nil)

func (s *MySQLStore) GetChannel(ctx context.Context, cid string) (*sqlcgen.Channel, error) {
	q := sqlcgen.New(s.db)
	ch, err := q.GetChannel(ctx, cid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("conversation: 查询会话 %s: %w", cid, err)
	}
	return &ch, nil
}

func (s *MySQLStore) GetChannelMember(ctx context.Context, cid, uid string) (*sqlcgen.ChannelMember, error) {
	q := sqlcgen.New(s.db)
	m, err := q.GetChannelMember(ctx, sqlcgen.GetChannelMemberParams{Cid: cid, Uid: uid})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("conversation: 查询群成员(%s, %s): %w", cid, uid, err)
	}
	return &m, nil
}

func (s *MySQLStore) GetUserConversation(ctx context.Context, uid, cid string) (*sqlcgen.UserConversation, error) {
	q := sqlcgen.New(s.db)
	uc, err := q.GetUserConversation(ctx, sqlcgen.GetUserConversationParams{Uid: uid, Cid: cid})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("conversation: 查询用户会话(%s, %s): %w", uid, cid, err)
	}
	return &uc, nil
}

// UpdateSettings 在单个 READ COMMITTED 事务内完成：
//
//  1. FOR UPDATE 锁定 user_conversations 行读取当前设置（行不存在或已退出
//     会话时返回 Applied=false，不写任何内容）；
//  2. 计算目标状态：
//     - pinned=true 且原来未置顶（或 pinned_at 为 0）时，pinned_at 取本次 now；
//     - 已经置顶且再次上报 pinned=true 时保留原 pinned_at（幂等、不改变列表顺序）；
//     - pinned=false 时 pinned_at 归零；
//     - muted 直接取目标值；
//  3. 目标状态与当前完全一致时不产生事件（幂等，不消耗 user_seq）；
//  4. UPDATE user_conversations 设置 pinned / pinned_at / muted / updated_at；
//  5. seqgen.AllocUserSeq 分配 user_seq，写 conversation.settings（202）用户事件
//     （payload 为完整 Event，与 SYNC_USER_EVENTS 共用同一份事实）；
//  6. COMMIT。任何一步失败回滚，user_seq 随事务回滚不跳号。
func (s *MySQLStore) UpdateSettings(ctx context.Context, in SettingsInput) (*SettingsResult, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("conversation: 开启事务: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	q := sqlcgen.New(tx)
	conv, err := q.GetUserConversationForUpdate(ctx, sqlcgen.GetUserConversationForUpdateParams{
		Uid: in.UID,
		Cid: in.CID,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return &SettingsResult{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("conversation: 锁定用户会话(%s, %s): %w", in.UID, in.CID, err)
	}
	if conv.LeftSeq > 0 {
		return &SettingsResult{
			Pinned:   conv.Pinned != 0,
			PinnedAt: conv.PinnedAt,
			Muted:    conv.Muted != 0,
		}, nil
	}

	targetPinned := int8(0)
	if in.Pinned {
		targetPinned = 1
	}
	targetMuted := int8(0)
	if in.Muted {
		targetMuted = 1
	}
	var targetPinnedAt int64
	if in.Pinned {
		if conv.Pinned != 0 && conv.PinnedAt > 0 {
			targetPinnedAt = conv.PinnedAt
		} else {
			targetPinnedAt = in.Now
		}
	}

	if conv.Pinned == targetPinned && conv.PinnedAt == targetPinnedAt && conv.Muted == targetMuted {
		return &SettingsResult{
			Pinned:   conv.Pinned != 0,
			PinnedAt: conv.PinnedAt,
			Muted:    conv.Muted != 0,
		}, nil
	}

	if err := q.UpdateConversationSettings(ctx, sqlcgen.UpdateConversationSettingsParams{
		Pinned:    targetPinned,
		PinnedAt:  targetPinnedAt,
		Muted:     targetMuted,
		UpdatedAt: in.Now,
		Uid:       in.UID,
		Cid:       in.CID,
	}); err != nil {
		return nil, fmt.Errorf("conversation: 更新会话设置: %w", err)
	}

	userSeq, err := s.alloc.AllocUserSeq(ctx, tx, in.UID)
	if err != nil {
		return nil, err
	}
	ev := &eventv1.Event{
		Type:        eventv1.EventType_EVENT_CONVERSATION_SETTINGS,
		Cid:         in.CID,
		UserSeq:     userSeq,
		OperatorUid: in.UID,
		CreatedAt:   in.Now,
		Payload: &eventv1.Event_ConversationSettings{
			ConversationSettings: &eventv1.ConversationSettings{
				Cid:      in.CID,
				Pinned:   in.Pinned,
				PinnedAt: targetPinnedAt,
				Muted:    in.Muted,
			},
		},
	}
	payload, err := proto.Marshal(ev)
	if err != nil {
		return nil, fmt.Errorf("conversation: 序列化 conversation.settings 事件: %w", err)
	}
	if err := q.InsertUserEvent(ctx, sqlcgen.InsertUserEventParams{
		Uid:       in.UID,
		Seq:       userSeq,
		Type:      int16(eventv1.EventType_EVENT_CONVERSATION_SETTINGS),
		Payload:   payload,
		CreatedAt: in.Now,
	}); err != nil {
		return nil, fmt.Errorf("conversation: 写入用户事件: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("conversation: 提交事务: %w", err)
	}
	return &SettingsResult{
		Applied:  true,
		Pinned:   in.Pinned,
		PinnedAt: targetPinnedAt,
		Muted:    in.Muted,
		Event:    ev,
	}, nil
}
