// Package seqgen 在调用方的 MySQL 事务内分配连续的事件 seq（P3-3）。
//
// # 设计（docs/design/database.md §1.2）
//
// 会话事件 seq 通过 channels 行上的 LAST_INSERT_ID(max_seq + 1) 分配：
// UPDATE 推进 max_seq 的同时，把新值写入当前连接的 LAST_INSERT_ID()
// 会话变量，随后 SELECT LAST_INSERT_ID() 读出。用户事件 seq 同理在
// user_seqs 行上分配。
//
// 严格连续、不回退、不跳号依赖三个前提：
//
//  1. 所有语句在同一个事务内执行：事务回滚时 max_seq 一并回滚，下一条
//     写入会复用这个 seq，不会留下空洞；也保证 seq 与事件/消息行原子写入。
//  2. 所有语句在同一条连接上执行：LAST_INSERT_ID() 是连接级会话变量。
//     如果 UPDATE 和 SELECT 落到连接池里的不同连接，会读到其他连接的值。
//  3. 更新必须命中行：UPDATE ... WHERE cid = ? AND status = 1 影响 0 行时
//     LAST_INSERT_ID 不会被更新，直接 SELECT 会读到连接上残留的旧值。
//
// 因此本包所有方法只接受 *sql.Tx（而不是 *sql.DB），并在读取前检查
// RowsAffected，未命中时返回 ErrChannelNotFound。
//
// 同一会话的写入在 channels 行锁上串行，同一用户的写入在 user_seqs 行锁上
// 串行，因此并发分配天然排队、结果连续。调用方负责 Begin/Commit/Rollback，
// 并在同一事务中写入对应的事件与消息行。
//
// # 用法
//
//	tx, err := db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelReadCommitted})
//	if err != nil { ... }
//	defer tx.Rollback()
//	seq, err := alloc.AllocChannelSeqForMessage(ctx, tx, cid)
//	if err != nil { ... }
//	// 用 seq 写 channel_events / messages / 更新 user_conversations ...
//	err = tx.Commit()
package seqgen

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/xiaofeng/im/server/internal/store/sqlcgen"
)

var (
	// ErrChannelNotFound 表示 cid 对应的会话不存在或 status != 1（已解散）。
	// 此时不分配 seq，也不会读取连接上可能残留的 LAST_INSERT_ID。
	ErrChannelNotFound = errors.New("seqgen: 会话不存在或不可用")
	// ErrInvalidArgument 表示 tx 为 nil、cid/uid 为空等调用参数错误。
	ErrInvalidArgument = errors.New("seqgen: 参数非法")
	// ErrInvalidSeq 表示数据库返回的 LAST_INSERT_ID 不是正整数，属于数据异常。
	ErrInvalidSeq = errors.New("seqgen: 数据库返回的 seq 非法")
)

// Option 配置 Allocator。
type Option func(*Allocator)

// WithClock 注入时钟，仅供测试使用。
func WithClock(now func() time.Time) Option {
	return func(a *Allocator) {
		if now != nil {
			a.now = now
		}
	}
}

// Allocator 负责在事务内分配 seq。除可注入的时钟外无状态，可并发使用。
// 零值等价于 New()（默认使用 time.Now）。
type Allocator struct {
	now func() time.Time
}

// New 创建 Allocator。
func New(opts ...Option) *Allocator {
	a := &Allocator{now: time.Now}
	for _, opt := range opts {
		if opt != nil {
			opt(a)
		}
	}
	return a
}

func (a *Allocator) nowMs() int64 {
	if a != nil && a.now != nil {
		return a.now().UnixMilli()
	}
	return time.Now().UnixMilli()
}

// AllocChannelSeq 为非消息会话事件（编辑、撤回、删除、成员变化等）分配 seq。
//
// 只推进 channels.max_seq 与 updated_at，不改变 msg_count、last_msg_seq、
// last_msg_at，因此不影响的未读数。返回新分配的 seq（>= 1）。
// 会话不存在或已解散时返回 ErrChannelNotFound。
func (a *Allocator) AllocChannelSeq(ctx context.Context, tx *sql.Tx, cid string) (uint64, error) {
	if tx == nil {
		return 0, fmt.Errorf("%w: tx 不能为 nil", ErrInvalidArgument)
	}
	if cid == "" {
		return 0, fmt.Errorf("%w: cid 不能为空", ErrInvalidArgument)
	}
	q := sqlcgen.New(tx)
	now := a.nowMs()
	affected, err := q.AllocChannelSeq(ctx, sqlcgen.AllocChannelSeqParams{
		UpdatedAt: now,
		Cid:       cid,
	})
	if err != nil {
		return 0, fmt.Errorf("seqgen: 分配会话 seq(%s): %w", cid, err)
	}
	if affected == 0 {
		return 0, fmt.Errorf("%w: cid=%s", ErrChannelNotFound, cid)
	}
	return readLastInsertID(ctx, q)
}

// AllocChannelSeqForMessage 为 message.new 分配 seq。
//
// 同时推进 max_seq、msg_count + 1、last_msg_seq（新 seq）、last_msg_at 与
// updated_at。返回新分配的 seq（>= 1）。会话不存在或已解散时返回
// ErrChannelNotFound。
func (a *Allocator) AllocChannelSeqForMessage(ctx context.Context, tx *sql.Tx, cid string) (uint64, error) {
	if tx == nil {
		return 0, fmt.Errorf("%w: tx 不能为 nil", ErrInvalidArgument)
	}
	if cid == "" {
		return 0, fmt.Errorf("%w: cid 不能为空", ErrInvalidArgument)
	}
	q := sqlcgen.New(tx)
	now := a.nowMs()
	affected, err := q.AllocChannelSeqForMessage(ctx, sqlcgen.AllocChannelSeqForMessageParams{
		LastMsgAt: now,
		UpdatedAt: now,
		Cid:       cid,
	})
	if err != nil {
		return 0, fmt.Errorf("seqgen: 分配消息 seq(%s): %w", cid, err)
	}
	if affected == 0 {
		return 0, fmt.Errorf("%w: cid=%s", ErrChannelNotFound, cid)
	}
	return readLastInsertID(ctx, q)
}

// AllocUserSeq 为用户事件分配 seq。
//
// 首次分配时插入 user_seqs 行并返回 1；之后自增返回。返回的 seq（>= 1）
// 用于写入 user_events。
func (a *Allocator) AllocUserSeq(ctx context.Context, tx *sql.Tx, uid string) (uint64, error) {
	if tx == nil {
		return 0, fmt.Errorf("%w: tx 不能为 nil", ErrInvalidArgument)
	}
	if uid == "" {
		return 0, fmt.Errorf("%w: uid 不能为空", ErrInvalidArgument)
	}
	q := sqlcgen.New(tx)
	now := a.nowMs()
	if err := q.AllocUserSeq(ctx, sqlcgen.AllocUserSeqParams{
		Uid:       uid,
		UpdatedAt: now,
	}); err != nil {
		return 0, fmt.Errorf("seqgen: 分配用户事件 seq(%s): %w", uid, err)
	}
	return readLastInsertID(ctx, q)
}

// readLastInsertID 读取同一事务/连接上最近一次 LAST_INSERT_ID(expr) 的结果。
func readLastInsertID(ctx context.Context, q *sqlcgen.Queries) (uint64, error) {
	seq, err := q.LastInsertID(ctx)
	if err != nil {
		return 0, fmt.Errorf("seqgen: 读取 LAST_INSERT_ID: %w", err)
	}
	if seq <= 0 {
		return 0, fmt.Errorf("%w: %d", ErrInvalidSeq, seq)
	}
	return uint64(seq), nil
}
