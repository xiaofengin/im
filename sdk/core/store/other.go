package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strconv"
)

// AddHistoryGaps 批量记录大历史空洞。
func (s *Store) AddHistoryGaps(ctx context.Context, gaps []HistoryGap) error {
	return s.WithTx(ctx, func(tx *sql.Tx) error {
		for _, gap := range gaps {
			if gap.CID == "" || gap.FromSeq == 0 || gap.FromSeq > gap.ToSeq {
				return errors.New("store: 非法历史空洞范围")
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO history_gaps(cid,from_seq,to_seq) VALUES(?,?,?)
				ON CONFLICT(cid,from_seq) DO UPDATE SET to_seq=excluded.to_seq`, gap.CID, gap.FromSeq, gap.ToSeq); err != nil {
				return fmt.Errorf("store: 保存历史空洞: %w", err)
			}
		}
		return nil
	})
}

// ListHistoryGaps 按起点顺序返回空洞。
func (s *Store) ListHistoryGaps(ctx context.Context, cid string) ([]HistoryGap, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("store: 数据库未初始化")
	}
	ctx = nonNilContext(ctx)
	rows, err := s.db.QueryContext(ctx, `SELECT cid,from_seq,to_seq FROM history_gaps WHERE cid=? ORDER BY from_seq`, cid)
	if err != nil {
		return nil, fmt.Errorf("store: 查询历史空洞: %w", err)
	}
	defer rows.Close()
	var out []HistoryGap
	for rows.Next() {
		var gap HistoryGap
		if err := rows.Scan(&gap.CID, &gap.FromSeq, &gap.ToSeq); err != nil {
			return nil, fmt.Errorf("store: 扫描历史空洞: %w", err)
		}
		out = append(out, gap)
	}
	return out, rows.Err()
}

// DeleteHistoryGap 删除已补齐的历史空洞。
func (s *Store) DeleteHistoryGap(ctx context.Context, cid string, fromSeq uint64) error {
	return s.WithTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM history_gaps WHERE cid=? AND from_seq=?`, cid, fromSeq)
		if err != nil {
			return fmt.Errorf("store: 删除历史空洞: %w", err)
		}
		return nil
	})
}

// UpsertUsers 批量保存用户资料缓存。
func (s *Store) UpsertUsers(ctx context.Context, users []User) error {
	return s.WithTx(ctx, func(tx *sql.Tx) error {
		for _, u := range users {
			if u.UID == "" {
				return errors.New("store: 用户 uid 不能为空")
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO users(uid,nickname,avatar,extra,updated_at,fetched_at) VALUES(?,?,?,?,?,?)
				ON CONFLICT(uid) DO UPDATE SET nickname=excluded.nickname,avatar=excluded.avatar,
				extra=excluded.extra,updated_at=excluded.updated_at,fetched_at=excluded.fetched_at`,
				u.UID, u.Nickname, u.Avatar, u.Extra, u.UpdatedAt, u.FetchedAt)
			if err != nil {
				return fmt.Errorf("store: 保存用户 %s: %w", u.UID, err)
			}
		}
		return nil
	})
}

// GetUser 查询用户资料缓存。
func (s *Store) GetUser(ctx context.Context, uid string) (*User, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("store: 数据库未初始化")
	}
	ctx = nonNilContext(ctx)
	var u User
	err := s.db.QueryRowContext(ctx, `SELECT uid,nickname,avatar,extra,updated_at,fetched_at FROM users WHERE uid=?`, uid).
		Scan(&u.UID, &u.Nickname, &u.Avatar, &u.Extra, &u.UpdatedAt, &u.FetchedAt)
	if err != nil {
		return nil, fmt.Errorf("store: 查询用户 %s: %w", uid, err)
	}
	return &u, nil
}

// UpsertGroupMembers 批量保存群成员。
func (s *Store) UpsertGroupMembers(ctx context.Context, members []GroupMember) error {
	return s.WithTx(ctx, func(tx *sql.Tx) error {
		for _, m := range members {
			if m.CID == "" || m.UID == "" {
				return errors.New("store: 群成员 cid/uid 不能为空")
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO group_members(cid,uid,role,muted_until,inviter_uid,joined_at) VALUES(?,?,?,?,?,?)
				ON CONFLICT(cid,uid) DO UPDATE SET role=excluded.role,muted_until=excluded.muted_until,
				inviter_uid=excluded.inviter_uid,joined_at=excluded.joined_at`,
				m.CID, m.UID, m.Role, m.MutedUntil, m.InviterUID, m.JoinedAt)
			if err != nil {
				return fmt.Errorf("store: 保存群成员 %s/%s: %w", m.CID, m.UID, err)
			}
		}
		return nil
	})
}

// ListGroupMembers 按 uid 返回群成员。
func (s *Store) ListGroupMembers(ctx context.Context, cid string) ([]GroupMember, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("store: 数据库未初始化")
	}
	ctx = nonNilContext(ctx)
	rows, err := s.db.QueryContext(ctx, `SELECT cid,uid,role,muted_until,inviter_uid,joined_at FROM group_members WHERE cid=? ORDER BY uid`, cid)
	if err != nil {
		return nil, fmt.Errorf("store: 查询群成员: %w", err)
	}
	defer rows.Close()
	var out []GroupMember
	for rows.Next() {
		var m GroupMember
		if err := rows.Scan(&m.CID, &m.UID, &m.Role, &m.MutedUntil, &m.InviterUID, &m.JoinedAt); err != nil {
			return nil, fmt.Errorf("store: 扫描群成员: %w", err)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

// DeleteGroupMember 删除退群或被移除的成员。
func (s *Store) DeleteGroupMember(ctx context.Context, cid, uid string) error {
	return s.WithTx(ctx, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM group_members WHERE cid=? AND uid=?`, cid, uid)
		if err != nil {
			return fmt.Errorf("store: 删除群成员: %w", err)
		}
		return nil
	})
}

func memberVersionKey(cid string) string { return "group_member_version:" + cid }

// ReplaceGroupMembers 按版本整批替换缓存；若本地已有更新事件版本则保持现状。
func (s *Store) ReplaceGroupMembers(ctx context.Context, cid string, members []GroupMember, version uint64) error {
	if cid == "" {
		return errors.New("store: cid 不能为空")
	}
	for _, m := range members {
		if m.UID == "" {
			return errors.New("store: 群成员 uid 不能为空")
		}
	}
	key := memberVersionKey(cid)
	return s.WithTx(ctx, func(tx *sql.Tx) error {
		var currentRaw string
		err := tx.QueryRowContext(ctx, `SELECT value FROM meta WHERE key=?`, key).Scan(&currentRaw)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if currentRaw != "" {
			current, parseErr := strconv.ParseUint(currentRaw, 10, 64)
			if parseErr != nil {
				return parseErr
			}
			if current > version {
				return nil
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM group_members WHERE cid=?`, cid); err != nil {
			return fmt.Errorf("store: 清空群成员缓存: %w", err)
		}
		for _, m := range members {
			m.CID = cid
			if _, err := tx.ExecContext(ctx, `INSERT INTO group_members(cid,uid,role,muted_until,inviter_uid,joined_at) VALUES(?,?,?,?,?,?)
				ON CONFLICT(cid,uid) DO UPDATE SET role=excluded.role,muted_until=excluded.muted_until,
				inviter_uid=excluded.inviter_uid,joined_at=excluded.joined_at`,
				m.CID, m.UID, m.Role, m.MutedUntil, m.InviterUID, m.JoinedAt); err != nil {
				return fmt.Errorf("store: 保存群成员 %s: %w", m.UID, err)
			}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO meta(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`,
			key, strconv.FormatUint(version, 10))
		return err
	})
}

func (s *Store) AdvanceMemberVersion(ctx context.Context, cid string, version uint64) error {
	if cid == "" {
		return errors.New("store: cid 不能为空")
	}
	key := memberVersionKey(cid)
	return s.WithTx(ctx, func(tx *sql.Tx) error {
		var currentRaw string
		err := tx.QueryRowContext(ctx, `SELECT value FROM meta WHERE key=?`, key).Scan(&currentRaw)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		current, _ := strconv.ParseUint(currentRaw, 10, 64)
		if current >= version {
			return nil
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO meta(key,value) VALUES(?,?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`,
			key, strconv.FormatUint(version, 10))
		return err
	})
}

func (s *Store) MemberVersion(ctx context.Context, cid string) (uint64, error) {
	raw, err := s.Meta(ctx, memberVersionKey(cid))
	if errors.Is(err, sql.ErrNoRows) || raw == "" {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	return strconv.ParseUint(raw, 10, 64)
}
