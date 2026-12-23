package store

import (
	"context"
	"errors"
	"fmt"
)

// PageMessages 按 BEFORE/AFTER 分页返回本地消息，过滤对所有人删除、本人隐藏和 clear_seq 之前的历史。
// 撤回消息保留在时间线中，供 UI 显示撤回占位。
func (s *Store) PageMessages(ctx context.Context, cid string, anchorSeq uint64, direction string, limit int) ([]Message, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("store: 数据库未初始化")
	}
	ctx = nonNilContext(ctx)
	if limit <= 0 {
		limit = 100
	}
	if limit > 100 {
		limit = 100
	}
	where := `m.cid=? AND m.status<>3 AND m.hidden=0 AND (m.seq=0 OR m.seq>COALESCE(c.clear_seq,0))`
	args := []any{cid}
	switch direction {
	case "BEFORE":
		if anchorSeq > 0 {
			where += ` AND m.seq<?`
			args = append(args, anchorSeq)
		}
		where += ` ORDER BY CASE WHEN m.seq=0 THEN 1 ELSE 0 END,m.seq DESC,m.local_id DESC`
	case "AFTER":
		where += ` AND m.seq>?`
		args = append(args, anchorSeq)
		where += ` ORDER BY m.seq,m.local_id`
	default:
		return nil, errors.New("store: direction 必须是 BEFORE 或 AFTER")
	}
	where += ` LIMIT ?`
	args = append(args, limit)
	rows, err := s.db.QueryContext(ctx, `SELECT `+messageSelectColumns+` FROM messages AS m
		LEFT JOIN conversations AS c ON c.cid=m.cid WHERE `+where, args...)
	if err != nil {
		return nil, fmt.Errorf("store: 分页查询消息: %w", err)
	}
	defer rows.Close()
	var out []Message
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, fmt.Errorf("store: 扫描分页消息: %w", err)
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}
