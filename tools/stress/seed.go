package main

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/xiaofeng/im/server/internal/logic/channel"
)

func userID(prefix string, idx int) string {
	return fmt.Sprintf("%s%06d", prefix, idx)
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// SeedUsers 批量幂等插入压测用户（uid 形如 <prefix>000000）。
func SeedUsers(ctx context.Context, db *sql.DB, prefix string, count int) error {
	now := time.Now().UnixMilli()
	const batch = 500
	for start := 0; start < count; start += batch {
		end := minInt(start+batch, count)
		vals := make([]string, 0, end-start)
		args := make([]any, 0, (end-start)*4)
		for i := start; i < end; i++ {
			vals = append(vals, "(?, ?, 1, 1, ?, ?)")
			args = append(args, userID(prefix, i), fmt.Sprintf("stress-%d", i), now, now)
		}
		q := "INSERT IGNORE INTO users (uid, nickname, status, token_version, created_at, updated_at) VALUES " + strings.Join(vals, ",")
		if _, err := db.ExecContext(ctx, q, args...); err != nil {
			return err
		}
	}
	return nil
}

func groupMemberIndices(g, groupSize, poolSize int) []int {
	out := make([]int, 0, groupSize)
	pool := maxInt(poolSize, 1)
	for m := 0; m < groupSize; m++ {
		out = append(out, (g*groupSize+m)%pool)
	}
	return out
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// SeedGroups 批量幂等创建压测群（cid = g:<groupPrefix><5位序号>），成员为 <userPrefix> 用户池中的轮转切片。
func SeedGroups(ctx context.Context, db *sql.DB, userPrefix, groupPrefix string, groupCount, groupSize, poolSize int) ([]string, error) {
	now := time.Now().UnixMilli()
	cids := make([]string, 0, groupCount)
	for g := 0; g < groupCount; g++ {
		cid := fmt.Sprintf("g:%s%05d", groupPrefix, g)
		cids = append(cids, cid)
		members := groupMemberIndices(g, groupSize, poolSize)
		_, err := db.ExecContext(ctx, `INSERT INTO channels
			(cid, type, name, avatar, notice, owner_uid, member_count, max_members, mute_all, invite_mode, status, min_seq, created_at, updated_at)
			VALUES (?, 2, ?, '', '', ?, ?, ?, 0, 1, 1, 1, ?, ?)
			ON DUPLICATE KEY UPDATE type = 2, status = 1, mute_all = 0, member_count = VALUES(member_count), max_members = VALUES(max_members)`,
			cid, fmt.Sprintf("stress-group-%d", g), userID(userPrefix, members[0]), groupSize, groupSize, now, now)
		if err != nil {
			return nil, fmt.Errorf("建群 channel %s: %w", cid, err)
		}
		for start := 0; start < len(members); start += 200 {
			end := minInt(start+200, len(members))
			mVals := make([]string, 0, end-start)
			mArgs := make([]any, 0, (end-start)*4)
			uVals := make([]string, 0, end-start)
			uArgs := make([]any, 0, (end-start)*4)
			for _, idx := range members[start:end] {
				uid := userID(userPrefix, idx)
				mVals = append(mVals, "(?, ?, 1, 1, ?)")
				mArgs = append(mArgs, cid, uid, now)
				uVals = append(uVals, "(?, ?, 2, '', 1, 0, 0, 0, 0, 0, 0, 0, ?, ?)")
				uArgs = append(uArgs, uid, cid, now, now)
			}
			if _, err := db.ExecContext(ctx, "INSERT IGNORE INTO channel_members (cid, uid, role, joined_seq, joined_at) VALUES "+strings.Join(mVals, ","), mArgs...); err != nil {
				return nil, err
			}
			if _, err := db.ExecContext(ctx, `INSERT IGNORE INTO user_conversations
				(uid, cid, conv_type, peer_uid, joined_seq, left_seq, clear_seq, read_seq, read_msg_index, pinned, pinned_at, muted, created_at, updated_at)
				VALUES `+strings.Join(uVals, ","), uArgs...); err != nil {
				return nil, err
			}
		}
	}
	return cids, nil
}

// EnsureSingleChannels 批量为压测用户对 (2k, 2k+1) 创建单聊 channel 与 user_conversations 行。
func EnsureSingleChannels(ctx context.Context, db *sql.DB, prefix string, poolSize int) ([]string, error) {
	now := time.Now().UnixMilli()
	var cids []string
	for i := 0; i+1 < poolSize; i += 2 {
		ua, ub := userID(prefix, i), userID(prefix, i+1)
		cid, err := channel.SingleCID(ua, ub)
		if err != nil {
			continue
		}
		cids = append(cids, cid)
		if len(cids)%500 == 0 {
			if err := insertSingleBatch(ctx, db, cids[len(cids)-500:], now); err != nil {
				return nil, err
			}
		}
	}
	if rem := len(cids) % 500; rem != 0 {
		if err := insertSingleBatch(ctx, db, cids[len(cids)-rem:], now); err != nil {
			return nil, err
		}
	}
	return cids, nil
}

func insertSingleBatch(ctx context.Context, db *sql.DB, cids []string, now int64) error {
	cVals := make([]string, 0, len(cids))
	cArgs := make([]any, 0, len(cids)*4)
	uVals := make([]string, 0, len(cids)*2)
	uArgs := make([]any, 0, len(cids)*8)
	for _, cid := range cids {
		a, b, err := channel.ParseSingleCID(cid)
		if err != nil {
			continue
		}
		cVals = append(cVals, "(?, 1, '', '', '', ?, 2, 2, 0, 1, 1, 1, ?, ?)")
		cArgs = append(cArgs, cid, a, now, now)
		for _, pair := range [][2]string{{a, b}, {b, a}} {
			uVals = append(uVals, "(?, ?, 1, ?, 1, 0, 0, 0, 0, 0, 0, 0, ?, ?)")
			uArgs = append(uArgs, pair[0], cid, pair[1], now, now)
		}
	}
	if len(cVals) == 0 {
		return nil
	}
	if _, err := db.ExecContext(ctx, `INSERT IGNORE INTO channels
		(cid, type, name, avatar, notice, owner_uid, member_count, max_members, mute_all, invite_mode, status, min_seq, created_at, updated_at) VALUES `+
		strings.Join(cVals, ","), cArgs...); err != nil {
		return err
	}
	_, err := db.ExecContext(ctx, `INSERT IGNORE INTO user_conversations
		(uid, cid, conv_type, peer_uid, joined_seq, left_seq, clear_seq, read_seq, read_msg_index, pinned, pinned_at, muted, created_at, updated_at) VALUES `+
		strings.Join(uVals, ","), uArgs...)
	return err
}
