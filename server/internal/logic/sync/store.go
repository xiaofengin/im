package sync

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	syncv1 "github.com/xiaofeng/im/server/gen/proto/im/sync/v1"

	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
)

// Store 是同步服务依赖的只读数据访问接口，生产实现为 MySQLStore。
// 抽出接口便于在无数据库环境下做确定性单测。
type Store interface {
	// UserSeq 返回用户事件 seq 游标；用户还没有任何用户事件时返回 (nil, nil)。
	UserSeq(ctx context.Context, uid string) (*sqlcgen.UserSeq, error)
	// ListUserEvents 查询 [fromSeq, toSeq] 区间的用户事件，按 seq 升序，最多 limit 条。
	ListUserEvents(ctx context.Context, uid string, fromSeq, toSeq uint64, limit int) ([]sqlcgen.UserEvent, error)

	// Channel 查询会话；不存在返回 (nil, nil)。
	Channel(ctx context.Context, cid string) (*sqlcgen.Channel, error)
	// UserConversation 查询用户在会话中的关系；不存在返回 (nil, nil)。
	UserConversation(ctx context.Context, uid, cid string) (*sqlcgen.UserConversation, error)
	// ListChannelEvents 查询 [fromSeq, toSeq] 区间的会话事件，按 seq 升序，最多 limit 条。
	ListChannelEvents(ctx context.Context, cid string, fromSeq, toSeq uint64, limit int) ([]sqlcgen.ChannelEvent, error)
	// ListVisibleMessages 按方向查询当前消息，过滤 clear_seq 之前及本人隐藏消息。
	ListVisibleMessages(ctx context.Context, uid, cid string, direction syncv1.PageDirection, anchorSeq, clearSeq uint64, limit int) ([]sqlcgen.Message, error)

	// ListConversations 增量查询用户有变化的会话（left_seq = 0、
	// uc.updated_at > threshold 或 channel.updated_at > threshold），按会话列表
	// 排序（置顶 DESC → pinned_at DESC → 最后活跃时间 DESC → cid DESC）返回，
	// 最多 limit 条。cursor 为 nil 表示第一页，否则只返回排在 cursor 之后的会话。
	ListConversations(ctx context.Context, uid string, threshold int64, cursor *ConvCursor, limit int) ([]sqlcgen.ListUserConversationsSinceRow, error)
	// MessageBySeq 按 seq 查询消息当前状态；不存在返回 (nil, nil)。
	MessageBySeq(ctx context.Context, cid string, seq uint64) (*sqlcgen.Message, error)
	// PeerReadSeq 查询某用户在某会话的 read_seq；没有行时返回 0。
	PeerReadSeq(ctx context.Context, uid, cid string) (uint64, error)
	// ChannelMember 查询群成员；不存在返回 (nil, nil)。
	ChannelMember(ctx context.Context, cid, uid string) (*sqlcgen.ChannelMember, error)
}

// MySQLStore 基于 MySQL 实现 Store。
type MySQLStore struct {
	db *sql.DB
}

// NewMySQLStore 创建 MySQLStore。db 不能为 nil。
func NewMySQLStore(db *sql.DB) (*MySQLStore, error) {
	if db == nil {
		return nil, errors.New("sync: db 不能为 nil")
	}
	return &MySQLStore{db: db}, nil
}

var _ Store = (*MySQLStore)(nil)

func (s *MySQLStore) UserSeq(ctx context.Context, uid string) (*sqlcgen.UserSeq, error) {
	q := sqlcgen.New(s.db)
	row, err := q.GetUserSeq(ctx, uid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("sync: 查询用户 seq(%s): %w", uid, err)
	}
	return &row, nil
}

func (s *MySQLStore) ListUserEvents(ctx context.Context, uid string, fromSeq, toSeq uint64, limit int) ([]sqlcgen.UserEvent, error) {
	if limit <= 0 {
		return nil, nil
	}
	q := sqlcgen.New(s.db)
	rows, err := q.ListUserEvents(ctx, sqlcgen.ListUserEventsParams{
		Uid:   uid,
		Seq:   fromSeq,
		Seq_2: toSeq,
		Limit: int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("sync: 查询用户事件(%s, %d..%d): %w", uid, fromSeq, toSeq, err)
	}
	return rows, nil
}

func (s *MySQLStore) Channel(ctx context.Context, cid string) (*sqlcgen.Channel, error) {
	q := sqlcgen.New(s.db)
	row, err := q.GetChannel(ctx, cid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("sync: 查询会话 %s: %w", cid, err)
	}
	return &row, nil
}

func (s *MySQLStore) UserConversation(ctx context.Context, uid, cid string) (*sqlcgen.UserConversation, error) {
	q := sqlcgen.New(s.db)
	row, err := q.GetUserConversation(ctx, sqlcgen.GetUserConversationParams{Uid: uid, Cid: cid})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("sync: 查询用户会话(%s, %s): %w", uid, cid, err)
	}
	return &row, nil
}

func (s *MySQLStore) ListChannelEvents(ctx context.Context, cid string, fromSeq, toSeq uint64, limit int) ([]sqlcgen.ChannelEvent, error) {
	if limit <= 0 {
		return nil, nil
	}
	q := sqlcgen.New(s.db)
	rows, err := q.ListChannelEvents(ctx, sqlcgen.ListChannelEventsParams{
		Cid:   cid,
		Seq:   fromSeq,
		Seq_2: toSeq,
		Limit: int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("sync: 查询会话事件(%s, %d..%d): %w", cid, fromSeq, toSeq, err)
	}
	return rows, nil
}

func (s *MySQLStore) ListVisibleMessages(ctx context.Context, uid, cid string, direction syncv1.PageDirection, anchorSeq, clearSeq uint64, limit int) ([]sqlcgen.Message, error) {
	if limit <= 0 {
		return nil, nil
	}
	q := sqlcgen.New(s.db)
	if direction == syncv1.PageDirection_PAGE_AFTER {
		rows, err := q.ListVisibleMessagesAfter(ctx, sqlcgen.ListVisibleMessagesAfterParams{
			Cid: cid, Uid: uid, AnchorSeq: anchorSeq, ClearSeq: clearSeq, Limit: int32(limit),
		})
		if err != nil {
			return nil, fmt.Errorf("sync: 向后查询可见消息(%s): %w", cid, err)
		}
		return rows, nil
	}
	rows, err := q.ListVisibleMessagesBefore(ctx, sqlcgen.ListVisibleMessagesBeforeParams{
		Cid: cid, Uid: uid, AnchorSeq: anchorSeq, ClearSeq: clearSeq, Limit: int32(limit),
	})
	if err != nil {
		return nil, fmt.Errorf("sync: 向前查询可见消息(%s): %w", cid, err)
	}
	return rows, nil
}

func (s *MySQLStore) ListConversations(ctx context.Context, uid string, threshold int64, cursor *ConvCursor, limit int) ([]sqlcgen.ListUserConversationsSinceRow, error) {
	if limit <= 0 {
		return nil, nil
	}
	q := sqlcgen.New(s.db)
	params := sqlcgen.ListUserConversationsSinceParams{
		Uid:         uid,
		UpdatedAt:   threshold,
		UpdatedAt_2: threshold,
		HasCursor:   int64(0),
		Limit:       int32(limit),
	}
	if cursor != nil {
		params.HasCursor = int64(1)
		params.CursorPinned = cursor.Pinned
		params.CursorPinnedAt = cursor.PinnedAt
		params.CursorSortAt = cursor.SortAt
		params.CursorCid = cursor.Cid
	}
	rows, err := q.ListUserConversationsSince(ctx, params)
	if err != nil {
		return nil, fmt.Errorf("sync: 查询用户会话增量(%s): %w", uid, err)
	}
	return rows, nil
}

func (s *MySQLStore) MessageBySeq(ctx context.Context, cid string, seq uint64) (*sqlcgen.Message, error) {
	q := sqlcgen.New(s.db)
	row, err := q.GetMessageBySeq(ctx, sqlcgen.GetMessageBySeqParams{Cid: cid, Seq: seq})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("sync: 查询消息(%s, %d): %w", cid, seq, err)
	}
	return &row, nil
}

func (s *MySQLStore) PeerReadSeq(ctx context.Context, uid, cid string) (uint64, error) {
	q := sqlcgen.New(s.db)
	seq, err := q.GetPeerReadSeq(ctx, sqlcgen.GetPeerReadSeqParams{Uid: uid, Cid: cid})
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, fmt.Errorf("sync: 查询对方已读(%s, %s): %w", uid, cid, err)
	}
	return seq, nil
}

func (s *MySQLStore) ChannelMember(ctx context.Context, cid, uid string) (*sqlcgen.ChannelMember, error) {
	q := sqlcgen.New(s.db)
	row, err := q.GetChannelMember(ctx, sqlcgen.GetChannelMemberParams{Cid: cid, Uid: uid})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("sync: 查询群成员(%s, %s): %w", cid, uid, err)
	}
	return &row, nil
}
