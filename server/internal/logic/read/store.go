package read

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"

	channelv1 "github.com/xiaofeng/im/server/gen/proto/im/channel/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	"github.com/xiaofeng/im/server/internal/logic/seqgen"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
)

// Store 是已读服务依赖的持久化接口，生产实现为 MySQLStore。
type Store interface {
	// GetChannel 查询会话；不存在返回 (nil, nil)。
	GetChannel(ctx context.Context, cid string) (*sqlcgen.Channel, error)
	// GetChannelMember 查询群成员；不存在返回 (nil, nil)。
	GetChannelMember(ctx context.Context, cid, uid string) (*sqlcgen.ChannelMember, error)
	// GetUserConversation 查询用户在会话中的关系；不存在返回 (nil, nil)。
	GetUserConversation(ctx context.Context, uid, cid string) (*sqlcgen.UserConversation, error)
	// MessageBySeq 查询目标消息；不存在返回 (nil, nil)。
	MessageBySeq(ctx context.Context, cid string, seq uint64) (*sqlcgen.Message, error)
	// CountConversationReaders 统计 read_seq 不落后于目标 seq 的当前成员数。
	CountConversationReaders(ctx context.Context, cid string, seq uint64) (int64, error)
	// ListConversationReaders 按 uid 返回已读成员名单，最多 limit 人。
	ListConversationReaders(ctx context.Context, cid string, seq uint64, limit int) ([]string, error)
	// MarkRead 在一个事务内推进已读位置，并写入 conversation.read 用户事件。
	MarkRead(ctx context.Context, in MarkReadInput) (*MarkReadResult, error)
}

// MarkReadInput 是一次已读落库的输入。
type MarkReadInput struct {
	UID string
	CID string
	// Seq 是客户端上报的已读位置（调用方已按 channels.max_seq 钳制）。
	Seq uint64
	// Now 是服务端毫秒时间戳，由 Service 统一取一次。
	Now int64
}

// MarkReadResult 是一次已读落库的结果。
type MarkReadResult struct {
	// Applied 表示本次确实推进了已读位置并写入了用户事件。
	Applied bool
	// ConvType 是会话类型（用于判断是否需要推送 peer.read）。
	ConvType channelv1.ConvType
	// ReadSeq / ReadMsgIndex 是落库后的有效已读位置（未推进时为当前值）。
	ReadSeq      uint64
	ReadMsgIndex uint64
	// Event 是写入 user_events 的 conversation.read 完整事件（Applied 时非 nil）。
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
		return nil, errors.New("read: db 不能为 nil")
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
		return nil, fmt.Errorf("read: 查询会话 %s: %w", cid, err)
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
		return nil, fmt.Errorf("read: 查询群成员(%s, %s): %w", cid, uid, err)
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
		return nil, fmt.Errorf("read: 查询用户会话(%s, %s): %w", uid, cid, err)
	}
	return &uc, nil
}

func (s *MySQLStore) MessageBySeq(ctx context.Context, cid string, seq uint64) (*sqlcgen.Message, error) {
	m, err := sqlcgen.New(s.db).GetMessageBySeq(ctx, sqlcgen.GetMessageBySeqParams{Cid: cid, Seq: seq})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read: 查询回执消息(%s, %d): %w", cid, seq, err)
	}
	return &m, nil
}

func (s *MySQLStore) CountConversationReaders(ctx context.Context, cid string, seq uint64) (int64, error) {
	count, err := sqlcgen.New(s.db).CountConversationReaders(ctx, sqlcgen.CountConversationReadersParams{Cid: cid, ReadSeq: seq})
	if err != nil {
		return 0, fmt.Errorf("read: 统计已读成员 %s/%d: %w", cid, seq, err)
	}
	return count, nil
}

func (s *MySQLStore) ListConversationReaders(ctx context.Context, cid string, seq uint64, limit int) ([]string, error) {
	uids, err := sqlcgen.New(s.db).ListConversationReaders(ctx, sqlcgen.ListConversationReadersParams{Cid: cid, ReadSeq: seq, Limit: int32(limit)})
	if err != nil {
		return nil, fmt.Errorf("read: 查询已读名单 %s/%d: %w", cid, seq, err)
	}
	return uids, nil
}

// MarkRead 在单个 READ COMMITTED 事务内完成：
//
//  1. 读取通道，钳制已读位置到 channels.max_seq；
//  2. FOR UPDATE 锁定 user_conversations 行，读取当前已读状态（行不存在或
//     已退出会话时视为无需处理，返回 Applied=false）；
//  3. 把 seq 映射为 read_msg_index：若已读到通道末尾直接取 channels.msg_count，
//     否则取 messages 中 seq <= 目标位置的最新一条的 msg_index（没有消息时
//     保持原 read_msg_index 不回退）；
//  4. GREATEST 推进 read_seq / read_msg_index 与 updated_at；
//  5. seqgen.AllocUserSeq 分配 user_seq，写 conversation.read 用户事件
//     （payload 为完整 Event，与 SYNC_USER_EVENTS 共用同一份事实）；
//  6. COMMIT。任何一步失败回滚，user_seq 随事务回滚不跳号。
func (s *MySQLStore) MarkRead(ctx context.Context, in MarkReadInput) (*MarkReadResult, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("read: 开启事务: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	q := sqlcgen.New(tx)
	ch, err := q.GetChannel(ctx, in.CID)
	if errors.Is(err, sql.ErrNoRows) {
		return &MarkReadResult{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read: 读取会话 %s: %w", in.CID, err)
	}
	convType := channelv1.ConvType(ch.Type)

	conv, err := q.GetUserConversationForUpdate(ctx, sqlcgen.GetUserConversationForUpdateParams{
		Uid: in.UID,
		Cid: in.CID,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return &MarkReadResult{ConvType: convType}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("read: 锁定用户会话(%s, %s): %w", in.UID, in.CID, err)
	}
	if conv.LeftSeq > 0 {
		return &MarkReadResult{
			ConvType:     convType,
			ReadSeq:      conv.ReadSeq,
			ReadMsgIndex: conv.ReadMsgIndex,
		}, nil
	}

	target := in.Seq
	if target > ch.MaxSeq {
		target = ch.MaxSeq
	}
	if target == 0 || target < conv.ReadSeq {
		return &MarkReadResult{
			ConvType:     convType,
			ReadSeq:      conv.ReadSeq,
			ReadMsgIndex: conv.ReadMsgIndex,
		}, nil
	}

	var msgIndex uint64
	if target >= ch.MaxSeq {
		msgIndex = ch.MsgCount
	} else {
		rows, err := q.GetMessageIndexAtSeq(ctx, sqlcgen.GetMessageIndexAtSeqParams{Cid: in.CID, Seq: target})
		if err != nil {
			return nil, fmt.Errorf("read: 查询已读位置对应消息序号(%s, %d): %w", in.CID, target, err)
		}
		if len(rows) > 0 {
			msgIndex = rows[0]
		}
	}
	// 只前进不回退：已读过的消息序号不会被清理或映射缺失拉低。
	if msgIndex < conv.ReadMsgIndex {
		msgIndex = conv.ReadMsgIndex
	}
	if msgIndex > ch.MsgCount {
		msgIndex = ch.MsgCount
	}
	if target == conv.ReadSeq && msgIndex <= conv.ReadMsgIndex {
		return &MarkReadResult{
			ConvType:     convType,
			ReadSeq:      conv.ReadSeq,
			ReadMsgIndex: conv.ReadMsgIndex,
		}, nil
	}

	if err := q.AdvanceConversationRead(ctx, sqlcgen.AdvanceConversationReadParams{
		Seq:       target,
		MsgIndex:  msgIndex,
		UpdatedAt: in.Now,
		Uid:       in.UID,
		Cid:       in.CID,
	}); err != nil {
		return nil, fmt.Errorf("read: 推进已读位置: %w", err)
	}

	userSeq, err := s.alloc.AllocUserSeq(ctx, tx, in.UID)
	if err != nil {
		return nil, err
	}
	ev := &eventv1.Event{
		Type:        eventv1.EventType_EVENT_CONVERSATION_READ,
		Cid:         in.CID,
		UserSeq:     userSeq,
		OperatorUid: in.UID,
		CreatedAt:   in.Now,
		Payload: &eventv1.Event_ConversationRead{ConversationRead: &eventv1.ConversationRead{
			Cid:          in.CID,
			ReadSeq:      target,
			ReadMsgIndex: msgIndex,
		}},
	}
	payload, err := proto.Marshal(ev)
	if err != nil {
		return nil, fmt.Errorf("read: 序列化 conversation.read 事件: %w", err)
	}
	if err := q.InsertUserEvent(ctx, sqlcgen.InsertUserEventParams{
		Uid:       in.UID,
		Seq:       userSeq,
		Type:      int16(eventv1.EventType_EVENT_CONVERSATION_READ),
		Payload:   payload,
		CreatedAt: in.Now,
	}); err != nil {
		return nil, fmt.Errorf("read: 写入用户事件: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("read: 提交事务: %w", err)
	}
	return &MarkReadResult{
		Applied:      true,
		ConvType:     convType,
		ReadSeq:      target,
		ReadMsgIndex: msgIndex,
		Event:        ev,
	}, nil
}
