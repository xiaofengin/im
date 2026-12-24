package message

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"google.golang.org/protobuf/proto"

	commonv1 "github.com/xiaofeng/im/server/gen/proto/im/common/v1"
	eventv1 "github.com/xiaofeng/im/server/gen/proto/im/event/v1"
	messagev1 "github.com/xiaofeng/im/server/gen/proto/im/message/v1"
	"github.com/xiaofeng/im/server/internal/logic/seqgen"
	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
	"github.com/xiaofeng/im/server/pkg/errs"
)

// ErrDuplicateKey 表示写入 messages 时命中唯一索引（uk_client 并发幂等键，
// 或极罕见的 uk_msg_id 冲突）。调用方应重新按 client_msg_id 查询确认。
var ErrDuplicateKey = errors.New("message: 唯一键冲突")

const mysqlErrDupEntry = 1062

// Store 是消息服务依赖的持久化接口，生产实现为 MySQLStore。
type Store interface {
	// FindMessageByClientID 按 (cid, sender, client_msg_id) 查询已有消息；不存在返回 (nil, nil)。
	FindMessageByClientID(ctx context.Context, cid, senderUID, clientMsgID string) (*sqlcgen.Message, error)
	// GetChannel 查询会话；不存在返回 (nil, nil)。
	GetChannel(ctx context.Context, cid string) (*sqlcgen.Channel, error)
	// GetMessageBySeq 查询目标消息；不存在返回 (nil, nil)。
	GetMessageBySeq(ctx context.Context, cid string, seq uint64) (*sqlcgen.Message, error)
	// GetChannelMember 查询群成员；不存在返回 (nil, nil)。
	GetChannelMember(ctx context.Context, cid, uid string) (*sqlcgen.ChannelMember, error)
	// GetUser 查询用户资料与状态；不存在返回 (nil, nil)。
	GetUser(ctx context.Context, uid string) (*sqlcgen.User, error)
	// ListChannelMemberUIDs 返回群成员 uid 列表（按 uid 排序），用于在线扩散。
	ListChannelMemberUIDs(ctx context.Context, cid string) ([]string, error)
	// SendMessage 在一个事务内完成 seq 分配与消息/事件/已读落库。
	SendMessage(ctx context.Context, in SendInput) (*SendOutput, error)
	// EditMessage 在一个事务内校验并更新消息、分配事件 seq 并写入编辑事件。
	EditMessage(ctx context.Context, in EditInput) (*EditOutput, error)
	// RecallMessage 在一个事务内撤回消息并写入撤回事件。
	RecallMessage(ctx context.Context, in RecallInput) (*RecallOutput, error)
	// DeleteMessages 在一个事务内批量软删除并写入删除事件。
	DeleteMessages(ctx context.Context, in DeleteInput) (*DeleteOutput, error)
	// HideMessages 在一个事务内写入本人隐藏记录和 message.hidden 用户事件。
	HideMessages(ctx context.Context, in HideInput) (*HideOutput, error)
	// ClearHistory 在一个事务内推进 clear_seq、清零未读并写入 conversation.cleared。
	ClearHistory(ctx context.Context, in ClearHistoryInput) (*ClearHistoryOutput, error)
}

// SendInput 是一次消息落库的输入。
type SendInput struct {
	CID         string
	SenderUID   string
	ClientMsgID string
	MsgType     messagev1.MsgType
	Content     []byte
	MsgID       uint64
	// Now 是服务端毫秒时间戳，由 Service 统一取一次，供事件/消息/已读使用。
	Now int64
}

// SendOutput 是事务落库的结果。
type SendOutput struct {
	Seq       uint64
	MsgIndex  uint64
	CreatedAt int64
	// Event 是写入 channel_events 的完整事件，供在线扩散（fanout）直接复用，
	// 保证实时推送与离线同步看到的是同一份事件。
	Event *eventv1.Event
}

type EditInput struct {
	CID               string
	Seq               uint64
	SenderUID         string
	Content           []byte
	Now               int64
	EditWindowSec     uint32
	CustomEditEnabled bool
}

type EditOutput struct {
	EventSeq uint64
	Version  uint32
	EditedAt int64
	Event    *eventv1.Event
}

type RecallInput struct {
	CID             string
	Seq             uint64
	OperatorUID     string
	Now             int64
	RecallWindowSec uint32
	Unlimited       bool
}

type RecallOutput struct {
	EventSeq uint64
	Event    *eventv1.Event
}

type DeleteInput struct {
	CID         string
	Seqs        []uint64
	OperatorUID string
	Now         int64
	Authorized  bool
}

type DeleteOutput struct {
	EventSeq uint64
	Event    *eventv1.Event
}

type HideInput struct {
	UID  string
	CID  string
	Seqs []uint64
	Now  int64
}

type HideOutput struct {
	Applied bool
	Event   *eventv1.Event
}

type ClearHistoryInput struct {
	UID string
	CID string
	Now int64
}

type ClearHistoryOutput struct {
	Applied  bool
	ClearSeq uint64
	Event    *eventv1.Event
}

// MySQLStore 基于 MySQL 实现 Store。发送消息时在单一 READ COMMITTED 事务内
// 通过 seqgen 分配 seq 并写入 messages / channel_events / user_conversations。
type MySQLStore struct {
	db    *sql.DB
	alloc *seqgen.Allocator
}

// NewMySQLStore 创建 MySQLStore。db 不能为 nil；alloc 为 nil 时使用 seqgen.New()。
func NewMySQLStore(db *sql.DB, alloc *seqgen.Allocator) (*MySQLStore, error) {
	if db == nil {
		return nil, errors.New("message: db 不能为 nil")
	}
	if alloc == nil {
		alloc = seqgen.New()
	}
	return &MySQLStore{db: db, alloc: alloc}, nil
}

func (s *MySQLStore) FindMessageByClientID(ctx context.Context, cid, senderUID, clientMsgID string) (*sqlcgen.Message, error) {
	q := sqlcgen.New(s.db)
	m, err := q.GetMessageByClientID(ctx, sqlcgen.GetMessageByClientIDParams{
		Cid:         cid,
		SenderUid:   senderUID,
		ClientMsgID: clientMsgID,
	})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("message: 查询幂等消息: %w", err)
	}
	return &m, nil
}

func (s *MySQLStore) GetChannel(ctx context.Context, cid string) (*sqlcgen.Channel, error) {
	q := sqlcgen.New(s.db)
	ch, err := q.GetChannel(ctx, cid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("message: 查询会话 %s: %w", cid, err)
	}
	return &ch, nil
}

func (s *MySQLStore) GetMessageBySeq(ctx context.Context, cid string, seq uint64) (*sqlcgen.Message, error) {
	q := sqlcgen.New(s.db)
	m, err := q.GetMessageBySeq(ctx, sqlcgen.GetMessageBySeqParams{Cid: cid, Seq: seq})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("message: 查询消息(%s, %d): %w", cid, seq, err)
	}
	return &m, nil
}

func (s *MySQLStore) GetChannelMember(ctx context.Context, cid, uid string) (*sqlcgen.ChannelMember, error) {
	q := sqlcgen.New(s.db)
	m, err := q.GetChannelMember(ctx, sqlcgen.GetChannelMemberParams{Cid: cid, Uid: uid})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("message: 查询群成员(%s, %s): %w", cid, uid, err)
	}
	return &m, nil
}

func (s *MySQLStore) GetUser(ctx context.Context, uid string) (*sqlcgen.User, error) {
	q := sqlcgen.New(s.db)
	u, err := q.GetUser(ctx, uid)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("message: 查询用户 %s: %w", uid, err)
	}
	return &u, nil
}

func (s *MySQLStore) ListChannelMemberUIDs(ctx context.Context, cid string) ([]string, error) {
	q := sqlcgen.New(s.db)
	uids, err := q.ListChannelMemberUIDs(ctx, cid)
	if err != nil {
		return nil, fmt.Errorf("message: 查询群成员列表(%s): %w", cid, err)
	}
	return uids, nil
}

// SendMessage 在单个事务内完成：
//
//  1. seqgen.AllocChannelSeqForMessage 分配 channel_seq，并推进
//     channels.max_seq / msg_count / last_msg_seq / last_msg_at / updated_at；
//  2. 读回 channels.msg_count 作为 msg_index（同一事务内读到的是自己刚写入的值）；
//  3. INSERT messages（失败若命中唯一索引返回 ErrDuplicateKey）；
//  4. INSERT channel_events，payload 是完整 Event{type=message.new, payload=Message}；
//  5. 推进发送者 user_conversations.read_seq / read_msg_index（GREATEST，只前进）；
//  6. COMMIT。任何一步失败由 defer 回滚，seq 随事务回滚不会留下空洞。
func (s *MySQLStore) SendMessage(ctx context.Context, in SendInput) (*SendOutput, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("message: 开启事务: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	q := sqlcgen.New(tx)

	seq, err := s.alloc.AllocChannelSeqForMessage(ctx, tx, in.CID)
	if err != nil {
		return nil, err
	}

	// 同一事务内、拿着 channels 行锁读回最新 msg_count 作为本条消息的 msg_index。
	ch, err := q.GetChannel(ctx, in.CID)
	if err != nil {
		return nil, fmt.Errorf("message: 读取会话 %s: %w", in.CID, err)
	}
	msgIndex := ch.MsgCount

	// 写 messages 当前状态。content 为对应 MsgType 的 protobuf 原始字节。
	if err := q.InsertMessage(ctx, sqlcgen.InsertMessageParams{
		Cid:         in.CID,
		Seq:         seq,
		MsgID:       in.MsgID,
		ClientMsgID: in.ClientMsgID,
		SenderUid:   in.SenderUID,
		Type:        int16(in.MsgType),
		Content:     sql.NullString{String: string(in.Content), Valid: true},
		MsgIndex:    msgIndex,
		CreatedAt:   in.Now,
		UpdatedAt:   in.Now,
	}); err != nil {
		if isDuplicateKey(err) {
			return nil, ErrDuplicateKey
		}
		return nil, fmt.Errorf("message: 写入消息: %w", err)
	}

	msg := &messagev1.Message{
		Cid:         in.CID,
		Seq:         seq,
		MsgId:       in.MsgID,
		ClientMsgId: in.ClientMsgID,
		SenderUid:   in.SenderUID,
		Type:        in.MsgType,
		Content:     in.Content,
		Status:      messagev1.MsgStatus_MSG_STATUS_NORMAL,
		Version:     0,
		EditedAt:    0,
		MsgIndex:    msgIndex,
		CreatedAt:   in.Now,
	}
	payload, err := proto.Marshal(&eventv1.Event{
		Type:        eventv1.EventType_EVENT_MESSAGE_NEW,
		Cid:         in.CID,
		ChannelSeq:  seq,
		MsgIndex:    msgIndex,
		OperatorUid: in.SenderUID,
		CreatedAt:   in.Now,
		Payload:     &eventv1.Event_MessageNew{MessageNew: msg},
	})
	if err != nil {
		return nil, fmt.Errorf("message: 序列化 message.new 事件: %w", err)
	}
	if err := q.InsertChannelEvent(ctx, sqlcgen.InsertChannelEventParams{
		Cid:         in.CID,
		Seq:         seq,
		Type:        int16(eventv1.EventType_EVENT_MESSAGE_NEW),
		OperatorUid: in.SenderUID,
		Payload:     payload,
		CreatedAt:   in.Now,
	}); err != nil {
		return nil, fmt.Errorf("message: 写入会话事件: %w", err)
	}

	// 发送者自己的已读推进到这条消息：自己发的消息不计入自己的未读。
	// 用 GREATEST 只前进不回退（例如会话创建事件 seq 与已读初始化）。
	if err := q.AdvanceConversationRead(ctx, sqlcgen.AdvanceConversationReadParams{
		Seq:       seq,
		MsgIndex:  msgIndex,
		UpdatedAt: in.Now,
		Uid:       in.SenderUID,
		Cid:       in.CID,
	}); err != nil {
		return nil, fmt.Errorf("message: 推进发送者已读: %w", err)
	}

	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("message: 提交事务: %w", err)
	}
	return &SendOutput{
		Seq:       seq,
		MsgIndex:  msgIndex,
		CreatedAt: in.Now,
		Event: &eventv1.Event{
			Type:        eventv1.EventType_EVENT_MESSAGE_NEW,
			Cid:         in.CID,
			ChannelSeq:  seq,
			MsgIndex:    msgIndex,
			OperatorUid: in.SenderUID,
			CreatedAt:   in.Now,
			Payload:     &eventv1.Event_MessageNew{MessageNew: msg},
		},
	}, nil
}

func (s *MySQLStore) EditMessage(ctx context.Context, in EditInput) (*EditOutput, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("message: 开启编辑事务: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	q := sqlcgen.New(tx)
	m, err := q.GetMessageBySeqForUpdate(ctx, sqlcgen.GetMessageBySeqForUpdateParams{Cid: in.CID, Seq: in.Seq})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errs.ErrMsgNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("message: 锁定编辑消息(%s, %d): %w", in.CID, in.Seq, err)
	}
	if err := validateEditableMessage(&m, in.SenderUID, in.Now, in.EditWindowSec, in.CustomEditEnabled); err != nil {
		return nil, err
	}
	if m.Version < 0 || m.Version == 1<<31-1 {
		return nil, errs.New(commonv1.Code_CODE_INTERNAL_ERROR, "消息版本号异常")
	}
	rows, err := q.EditMessage(ctx, sqlcgen.EditMessageParams{
		Content:   sql.NullString{String: string(in.Content), Valid: true},
		EditedAt:  in.Now,
		UpdatedAt: in.Now,
		Cid:       in.CID,
		Seq:       in.Seq,
		SenderUid: in.SenderUID,
	})
	if err != nil {
		return nil, fmt.Errorf("message: 更新消息内容: %w", err)
	}
	if rows != 1 {
		return nil, errs.ErrMsgGone
	}
	version := uint32(m.Version + 1)
	eventSeq, err := s.alloc.AllocChannelSeq(ctx, tx, in.CID)
	if err != nil {
		return nil, err
	}
	event := &eventv1.Event{
		Type:        eventv1.EventType_EVENT_MESSAGE_EDITED,
		Cid:         in.CID,
		ChannelSeq:  eventSeq,
		OperatorUid: in.SenderUID,
		CreatedAt:   in.Now,
		Payload: &eventv1.Event_MessageEdited{MessageEdited: &eventv1.MessageEdited{
			Seq: in.Seq, Content: in.Content, Version: version, EditedAt: in.Now,
		}},
	}
	payload, err := proto.Marshal(event)
	if err != nil {
		return nil, fmt.Errorf("message: 序列化 message.edited 事件: %w", err)
	}
	if err := q.InsertChannelEvent(ctx, sqlcgen.InsertChannelEventParams{
		Cid: in.CID, Seq: eventSeq, Type: int16(eventv1.EventType_EVENT_MESSAGE_EDITED),
		OperatorUid: in.SenderUID, Payload: payload, CreatedAt: in.Now,
	}); err != nil {
		return nil, fmt.Errorf("message: 写入编辑事件: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("message: 提交编辑事务: %w", err)
	}
	return &EditOutput{EventSeq: eventSeq, Version: version, EditedAt: in.Now, Event: event}, nil
}

func (s *MySQLStore) RecallMessage(ctx context.Context, in RecallInput) (*RecallOutput, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("message: 开启撤回事务: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	q := sqlcgen.New(tx)
	m, err := q.GetMessageBySeqForUpdate(ctx, sqlcgen.GetMessageBySeqForUpdateParams{Cid: in.CID, Seq: in.Seq})
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errs.ErrMsgNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("message: 锁定撤回消息(%s, %d): %w", in.CID, in.Seq, err)
	}
	if err := validateRecallableMessage(&m, in.OperatorUID, in.Now, in.RecallWindowSec, in.Unlimited); err != nil {
		return nil, err
	}
	rows, err := q.RecallMessage(ctx, sqlcgen.RecallMessageParams{UpdatedAt: in.Now, Cid: in.CID, Seq: in.Seq})
	if err != nil {
		return nil, fmt.Errorf("message: 撤回消息: %w", err)
	}
	if rows != 1 {
		return nil, errs.ErrMsgGone
	}
	eventSeq, err := s.alloc.AllocChannelSeq(ctx, tx, in.CID)
	if err != nil {
		return nil, err
	}
	event := &eventv1.Event{
		Type:        eventv1.EventType_EVENT_MESSAGE_RECALLED,
		Cid:         in.CID,
		ChannelSeq:  eventSeq,
		OperatorUid: in.OperatorUID,
		CreatedAt:   in.Now,
		Payload: &eventv1.Event_MessageRecalled{MessageRecalled: &eventv1.MessageRecalled{
			Seq: in.Seq,
		}},
	}
	payload, err := proto.Marshal(event)
	if err != nil {
		return nil, fmt.Errorf("message: 序列化 message.recalled 事件: %w", err)
	}
	if err := q.InsertChannelEvent(ctx, sqlcgen.InsertChannelEventParams{
		Cid: in.CID, Seq: eventSeq, Type: int16(eventv1.EventType_EVENT_MESSAGE_RECALLED),
		OperatorUid: in.OperatorUID, Payload: payload, CreatedAt: in.Now,
	}); err != nil {
		return nil, fmt.Errorf("message: 写入撤回事件: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("message: 提交撤回事务: %w", err)
	}
	return &RecallOutput{EventSeq: eventSeq, Event: event}, nil
}

func (s *MySQLStore) DeleteMessages(ctx context.Context, in DeleteInput) (*DeleteOutput, error) {
	if !in.Authorized {
		return nil, errs.ErrMsgForbidden
	}
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("message: 开启删除事务: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	q := sqlcgen.New(tx)
	for _, seq := range in.Seqs {
		m, err := q.GetMessageBySeqForUpdate(ctx, sqlcgen.GetMessageBySeqForUpdateParams{Cid: in.CID, Seq: seq})
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errs.ErrMsgNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("message: 锁定删除消息(%s, %d): %w", in.CID, seq, err)
		}
		if err := validateDeletableMessage(&m); err != nil {
			return nil, err
		}
		rows, err := q.DeleteMessageForAll(ctx, sqlcgen.DeleteMessageForAllParams{UpdatedAt: in.Now, Cid: in.CID, Seq: seq})
		if err != nil {
			return nil, fmt.Errorf("message: 删除消息(%s, %d): %w", in.CID, seq, err)
		}
		if rows != 1 {
			return nil, errs.ErrMsgGone
		}
	}
	eventSeq, err := s.alloc.AllocChannelSeq(ctx, tx, in.CID)
	if err != nil {
		return nil, err
	}
	event := &eventv1.Event{
		Type:        eventv1.EventType_EVENT_MESSAGE_DELETED,
		Cid:         in.CID,
		ChannelSeq:  eventSeq,
		OperatorUid: in.OperatorUID,
		CreatedAt:   in.Now,
		Payload: &eventv1.Event_MessageDeleted{MessageDeleted: &eventv1.MessageDeleted{
			Seq: append([]uint64(nil), in.Seqs...),
		}},
	}
	payload, err := proto.Marshal(event)
	if err != nil {
		return nil, fmt.Errorf("message: 序列化 message.deleted 事件: %w", err)
	}
	if err := q.InsertChannelEvent(ctx, sqlcgen.InsertChannelEventParams{
		Cid: in.CID, Seq: eventSeq, Type: int16(eventv1.EventType_EVENT_MESSAGE_DELETED),
		OperatorUid: in.OperatorUID, Payload: payload, CreatedAt: in.Now,
	}); err != nil {
		return nil, fmt.Errorf("message: 写入删除事件: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("message: 提交删除事务: %w", err)
	}
	return &DeleteOutput{EventSeq: eventSeq, Event: event}, nil
}

func (s *MySQLStore) HideMessages(ctx context.Context, in HideInput) (*HideOutput, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("message: 开启隐藏事务: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	q := sqlcgen.New(tx)
	hidden := make([]uint64, 0, len(in.Seqs))
	for _, seq := range in.Seqs {
		_, err := q.GetMessageBySeq(ctx, sqlcgen.GetMessageBySeqParams{Cid: in.CID, Seq: seq})
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errs.ErrMsgNotFound
		}
		if err != nil {
			return nil, fmt.Errorf("message: 查询隐藏消息(%s, %d): %w", in.CID, seq, err)
		}
		rows, err := q.HideMessageForUser(ctx, sqlcgen.HideMessageForUserParams{
			Uid: in.UID, Cid: in.CID, Seq: seq, CreatedAt: in.Now,
		})
		if err != nil {
			return nil, fmt.Errorf("message: 隐藏消息(%s, %d): %w", in.CID, seq, err)
		}
		if rows == 1 {
			hidden = append(hidden, seq)
		}
	}
	if len(hidden) == 0 {
		return &HideOutput{}, nil
	}
	userSeq, err := s.alloc.AllocUserSeq(ctx, tx, in.UID)
	if err != nil {
		return nil, err
	}
	event := &eventv1.Event{
		Type:        eventv1.EventType_EVENT_MESSAGE_HIDDEN,
		Cid:         in.CID,
		UserSeq:     userSeq,
		OperatorUid: in.UID,
		CreatedAt:   in.Now,
		Payload: &eventv1.Event_MessageHidden{MessageHidden: &eventv1.MessageHidden{
			Cid: in.CID, Seq: hidden,
		}},
	}
	payload, err := proto.Marshal(event)
	if err != nil {
		return nil, fmt.Errorf("message: 序列化 message.hidden 事件: %w", err)
	}
	if err := q.InsertUserEvent(ctx, sqlcgen.InsertUserEventParams{
		Uid: in.UID, Seq: userSeq, Type: int16(eventv1.EventType_EVENT_MESSAGE_HIDDEN),
		Payload: payload, CreatedAt: in.Now,
	}); err != nil {
		return nil, fmt.Errorf("message: 写入隐藏用户事件: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("message: 提交隐藏事务: %w", err)
	}
	return &HideOutput{Applied: true, Event: event}, nil
}

func (s *MySQLStore) ClearHistory(ctx context.Context, in ClearHistoryInput) (*ClearHistoryOutput, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
	if err != nil {
		return nil, fmt.Errorf("message: 开启清空事务: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	q := sqlcgen.New(tx)
	ch, err := q.GetChannel(ctx, in.CID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, errs.ErrConvNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("message: 清空时读取会话 %s: %w", in.CID, err)
	}
	conv, err := q.GetUserConversationForUpdate(ctx, sqlcgen.GetUserConversationForUpdateParams{Uid: in.UID, Cid: in.CID})
	if errors.Is(err, sql.ErrNoRows) || conv.LeftSeq > 0 {
		return nil, errs.ErrNotMember
	}
	if err != nil {
		return nil, fmt.Errorf("message: 清空时锁定用户会话(%s, %s): %w", in.UID, in.CID, err)
	}
	if ch.MaxSeq <= conv.ClearSeq {
		return &ClearHistoryOutput{ClearSeq: conv.ClearSeq}, nil
	}
	clearSeq := ch.MaxSeq
	if err := q.ClearConversationHistory(ctx, sqlcgen.ClearConversationHistoryParams{
		ClearSeq: clearSeq, ReadSeq: clearSeq, ReadMsgIndex: ch.MsgCount,
		UpdatedAt: in.Now, Uid: in.UID, Cid: in.CID,
	}); err != nil {
		return nil, fmt.Errorf("message: 更新 clear_seq: %w", err)
	}
	userSeq, err := s.alloc.AllocUserSeq(ctx, tx, in.UID)
	if err != nil {
		return nil, err
	}
	event := &eventv1.Event{
		Type:        eventv1.EventType_EVENT_CONVERSATION_CLEARED,
		Cid:         in.CID,
		UserSeq:     userSeq,
		OperatorUid: in.UID,
		CreatedAt:   in.Now,
		Payload: &eventv1.Event_ConversationCleared{ConversationCleared: &eventv1.ConversationCleared{
			Cid: in.CID, ClearSeq: clearSeq,
		}},
	}
	payload, err := proto.Marshal(event)
	if err != nil {
		return nil, fmt.Errorf("message: 序列化 conversation.cleared 事件: %w", err)
	}
	if err := q.InsertUserEvent(ctx, sqlcgen.InsertUserEventParams{
		Uid: in.UID, Seq: userSeq, Type: int16(eventv1.EventType_EVENT_CONVERSATION_CLEARED),
		Payload: payload, CreatedAt: in.Now,
	}); err != nil {
		return nil, fmt.Errorf("message: 写入清空用户事件: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return nil, fmt.Errorf("message: 提交清空事务: %w", err)
	}
	return &ClearHistoryOutput{Applied: true, ClearSeq: clearSeq, Event: event}, nil
}

func isDuplicateKey(err error) bool {
	var me *mysqlDriver.MySQLError
	return errors.As(err, &me) && me.Number == mysqlErrDupEntry
}
