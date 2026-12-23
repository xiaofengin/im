package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

const conversationColumns = `cid,type,name,avatar,peer_uid,status,owner_uid,member_count,mute_all,
invite_mode,notice,extra,my_role,my_muted_until,"left",max_seq,synced_seq,start_seq,msg_count,
read_seq,read_msg_index,peer_read_seq,clear_seq,pinned,pinned_at,muted,last_msg_seq,last_msg_at,updated_at`

// UpsertConversation 全量保存会话，但 synced_seq 只前进不回退。
func (s *Store) UpsertConversation(ctx context.Context, c *Conversation) error {
	if c == nil || c.CID == "" {
		return errors.New("store: 会话 cid 不能为空")
	}
	if c.StartSeq == 0 {
		c.StartSeq = 1
	}
	if c.UpdatedAt == 0 {
		c.UpdatedAt = nowMillis()
	}
	return s.WithTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO conversations (`+conversationColumns+`)
			VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)
			ON CONFLICT(cid) DO UPDATE SET
			type=excluded.type,name=excluded.name,avatar=excluded.avatar,peer_uid=excluded.peer_uid,
			status=excluded.status,owner_uid=excluded.owner_uid,member_count=excluded.member_count,
			mute_all=excluded.mute_all,invite_mode=excluded.invite_mode,notice=excluded.notice,extra=excluded.extra,
			my_role=excluded.my_role,my_muted_until=excluded.my_muted_until,"left"=excluded."left",
			max_seq=excluded.max_seq,synced_seq=MAX(conversations.synced_seq,excluded.synced_seq),
			start_seq=excluded.start_seq,msg_count=excluded.msg_count,read_seq=excluded.read_seq,
			read_msg_index=excluded.read_msg_index,peer_read_seq=excluded.peer_read_seq,clear_seq=excluded.clear_seq,
			pinned=excluded.pinned,pinned_at=excluded.pinned_at,muted=excluded.muted,
			last_msg_seq=excluded.last_msg_seq,last_msg_at=excluded.last_msg_at,updated_at=excluded.updated_at`,
			c.CID, c.Type, c.Name, c.Avatar, c.PeerUID, c.Status, c.OwnerUID, c.MemberCount, boolInt(c.MuteAll),
			c.InviteMode, c.Notice, c.Extra, c.MyRole, c.MyMutedUntil, boolInt(c.Left), c.MaxSeq, c.SyncedSeq,
			c.StartSeq, c.MsgCount, c.ReadSeq, c.ReadMsgIndex, c.PeerReadSeq, c.ClearSeq, boolInt(c.Pinned),
			c.PinnedAt, boolInt(c.Muted), c.LastMsgSeq, c.LastMsgAt, c.UpdatedAt)
		if err != nil {
			return fmt.Errorf("store: 保存会话 %s: %w", c.CID, err)
		}
		return nil
	})
}

// GetConversation 查询单个会话。
func (s *Store) GetConversation(ctx context.Context, cid string) (*Conversation, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("store: 数据库未初始化")
	}
	ctx = nonNilContext(ctx)
	row := s.db.QueryRowContext(ctx, `SELECT `+conversationColumns+` FROM conversations WHERE cid=?`, cid)
	c, err := scanConversation(row)
	if err != nil {
		return nil, fmt.Errorf("store: 查询会话 %s: %w", cid, err)
	}
	return c, nil
}

// ListConversations 按置顶、置顶时间和最后活跃时间倒序返回。
func (s *Store) ListConversations(ctx context.Context, limit int) ([]Conversation, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("store: 数据库未初始化")
	}
	ctx = nonNilContext(ctx)
	if limit <= 0 {
		limit = 200
	}
	if limit > 1000 {
		limit = 1000
	}
	rows, err := s.db.QueryContext(ctx, `SELECT `+conversationColumns+` FROM conversations
		ORDER BY pinned DESC, pinned_at DESC, last_msg_at DESC, cid DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("store: 查询会话列表: %w", err)
	}
	defer rows.Close()
	var out []Conversation
	for rows.Next() {
		c, err := scanConversation(rows)
		if err != nil {
			return nil, fmt.Errorf("store: 扫描会话: %w", err)
		}
		out = append(out, *c)
	}
	return out, rows.Err()
}

type scanner interface {
	Scan(dest ...any) error
}

func scanConversation(row scanner) (*Conversation, error) {
	var c Conversation
	var muteAll, left, pinned, muted int
	err := row.Scan(&c.CID, &c.Type, &c.Name, &c.Avatar, &c.PeerUID, &c.Status, &c.OwnerUID,
		&c.MemberCount, &muteAll, &c.InviteMode, &c.Notice, &c.Extra, &c.MyRole, &c.MyMutedUntil,
		&left, &c.MaxSeq, &c.SyncedSeq, &c.StartSeq, &c.MsgCount, &c.ReadSeq, &c.ReadMsgIndex,
		&c.PeerReadSeq, &c.ClearSeq, &pinned, &c.PinnedAt, &muted, &c.LastMsgSeq, &c.LastMsgAt, &c.UpdatedAt)
	if err != nil {
		return nil, err
	}
	c.MuteAll, c.Left, c.Pinned, c.Muted = muteAll != 0, left != 0, pinned != 0, muted != 0
	return &c, nil
}
