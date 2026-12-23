package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

const messageColumns = `cid,seq,local_id,msg_id,client_msg_id,sender_uid,type,content,status,
send_status,version,msg_index,hidden,local_extra,edited_at,created_at`

// InsertMessages 在一个事务中批量插入；幂等键或 (cid,seq) 冲突的记录被忽略。
func (s *Store) InsertMessages(ctx context.Context, messages []Message) error {
	return s.WithTx(ctx, func(tx *sql.Tx) error {
		for i := range messages {
			m := &messages[i]
			if m.CID == "" || m.ClientMsgID == "" || m.SenderUID == "" {
				return errors.New("store: 消息 cid/client_msg_id/sender_uid 不能为空")
			}
			if m.CreatedAt == 0 {
				m.CreatedAt = nowMillis()
			}
			result, err := tx.ExecContext(ctx, `INSERT INTO messages
				(cid,seq,msg_id,client_msg_id,sender_uid,type,content,status,send_status,version,msg_index,hidden,local_extra,edited_at,created_at)
				VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT DO NOTHING`,
				m.CID, m.Seq, m.MsgID, m.ClientMsgID, m.SenderUID, m.Type, m.Content, m.Status,
				m.SendStatus, m.Version, m.MsgIndex, boolInt(m.Hidden), m.LocalExtra, m.EditedAt, m.CreatedAt)
			if err != nil {
				return fmt.Errorf("store: 插入消息 %s/%d: %w", m.CID, m.Seq, err)
			}
			if affected, err := result.RowsAffected(); err == nil && affected == 0 {
				continue
			}
			if err := syncMessageTextIndex(ctx, tx, *m); err != nil {
				return fmt.Errorf("store: 索引消息 %s/%d: %w", m.CID, m.Seq, err)
			}
		}
		return nil
	})
}

// UpdateMessage 按幂等键更新单条消息，并同步全文索引。
func (s *Store) UpdateMessage(ctx context.Context, m *Message) error {
	if m == nil || m.CID == "" || m.ClientMsgID == "" || m.SenderUID == "" {
		return errors.New("store: 消息 cid/client_msg_id/sender_uid 不能为空")
	}
	return s.WithTx(ctx, func(tx *sql.Tx) error {
		result, err := tx.ExecContext(ctx, `UPDATE messages SET seq=?,msg_id=?,content=?,status=?,send_status=?,
			version=?,msg_index=?,hidden=?,local_extra=?,edited_at=?,created_at=?
			WHERE cid=? AND client_msg_id=? AND sender_uid=?`,
			m.Seq, m.MsgID, m.Content, m.Status, m.SendStatus, m.Version, m.MsgIndex,
			boolInt(m.Hidden), m.LocalExtra, m.EditedAt, m.CreatedAt, m.CID, m.ClientMsgID, m.SenderUID)
		if err != nil {
			return fmt.Errorf("store: 更新消息 %s/%s: %w", m.CID, m.ClientMsgID, err)
		}
		if affected, err := result.RowsAffected(); err == nil && affected == 0 {
			return sql.ErrNoRows
		}
		return syncMessageTextIndex(ctx, tx, *m)
	})
}

// GetMessage 按会话与服务端 seq 查询消息。
func (s *Store) GetMessage(ctx context.Context, cid string, seq uint64) (*Message, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("store: 数据库未初始化")
	}
	ctx = nonNilContext(ctx)
	m, err := scanMessage(s.db.QueryRowContext(ctx, `SELECT `+messageColumns+` FROM messages WHERE cid=? AND seq=?`, cid, seq))
	if err != nil {
		return nil, fmt.Errorf("store: 查询消息 %s/%d: %w", cid, seq, err)
	}
	return m, nil
}

// ListMessages 按时间线返回消息，未送达消息排在已送达消息之后。
func (s *Store) ListMessages(ctx context.Context, cid string, limit int) ([]Message, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("store: 数据库未初始化")
	}
	ctx = nonNilContext(ctx)
	if limit <= 0 {
		limit = 100
	}
	if limit > 1000 {
		limit = 1000
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+messageColumns+` FROM messages WHERE cid=?
		ORDER BY CASE WHEN seq=0 THEN 1 ELSE 0 END, seq, local_id LIMIT ?`, cid, limit)
	if err != nil {
		return nil, fmt.Errorf("store: 查询消息列表: %w", err)
	}
	defer rows.Close()
	var out []Message
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, fmt.Errorf("store: 扫描消息: %w", err)
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

// SetMessageStatus 更新消息撤回/删除状态；撤回或删除时清除内容。
func (s *Store) SetMessageStatus(ctx context.Context, cid string, seq uint64, status int) error {
	return s.WithTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE messages SET status=?,content=CASE WHEN ?=1 THEN content ELSE NULL END WHERE cid=? AND seq=?`, status, status, cid, seq)
		if err != nil {
			return fmt.Errorf("store: 更新消息状态 %s/%d: %w", cid, seq, err)
		}
		if status != 1 {
			if _, err := tx.ExecContext(ctx, `DELETE FROM messages_fts WHERE local_id IN
				(SELECT local_id FROM messages WHERE cid=? AND seq=?)`, cid, seq); err != nil {
				return fmt.Errorf("store: 清理消息索引 %s/%d: %w", cid, seq, err)
			}
		}
		return nil
	})
}

func scanMessage(row scanner) (*Message, error) {
	var m Message
	var hidden int
	err := row.Scan(&m.CID, &m.Seq, &m.LocalID, &m.MsgID, &m.ClientMsgID, &m.SenderUID,
		&m.Type, &m.Content, &m.Status, &m.SendStatus, &m.Version, &m.MsgIndex,
		&hidden, &m.LocalExtra, &m.EditedAt, &m.CreatedAt)
	if err != nil {
		return nil, err
	}
	m.Hidden = hidden != 0
	return &m, nil
}
