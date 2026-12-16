-- 用户事件与多端同步。

-- name: GetUserSeq :one
SELECT uid, max_seq, min_seq, updated_at FROM user_seqs WHERE uid = ?;

-- name: AllocUserSeq :exec
-- 首次插入时把 max_seq 设为 1，并用 LAST_INSERT_ID(1) 让同一连接能读到它。
INSERT INTO user_seqs (uid, max_seq, updated_at)
VALUES (?, LAST_INSERT_ID(1), ?)
ON DUPLICATE KEY UPDATE
  max_seq    = LAST_INSERT_ID(max_seq + 1),
  updated_at = VALUES(updated_at);

-- name: UpdateUserMinSeq :exec
UPDATE user_seqs SET min_seq = GREATEST(min_seq, ?) WHERE uid = ?;

-- name: InsertUserEvent :exec
INSERT INTO user_events (uid, seq, type, payload, created_at) VALUES (?, ?, ?, ?, ?);

-- name: ListUserEvents :many
SELECT uid, seq, type, payload, created_at
FROM user_events
WHERE uid = ? AND seq >= ? AND seq <= ?
ORDER BY seq
LIMIT ?;

-- name: DeleteUserEventsBefore :execrows
DELETE FROM user_events WHERE uid = ? AND seq < ? LIMIT ?;

-- name: DeleteUserEventsOlderThan :execrows
DELETE FROM user_events WHERE uid = ? AND created_at < ? LIMIT ?;

-- name: GetUserConversation :one
SELECT uid, cid, conv_type, peer_uid, joined_seq, left_seq, clear_seq,
       read_seq, read_msg_index, pinned, pinned_at, muted, created_at, updated_at
FROM user_conversations
WHERE uid = ? AND cid = ?;

-- name: UpsertUserConversation :exec
-- 创建会话 / 重新入群：left_seq 置 0、joined_seq 用新事件 seq、
-- read_msg_index 取当时 channels.msg_count（否则入群前的消息会被算成未读）。
INSERT INTO user_conversations (
  uid, cid, conv_type, peer_uid, joined_seq, left_seq, clear_seq,
  read_seq, read_msg_index, pinned, pinned_at, muted, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, 0, 0, ?, ?, 0, 0, 0, ?, ?)
ON DUPLICATE KEY UPDATE
  conv_type      = VALUES(conv_type),
  peer_uid       = VALUES(peer_uid),
  joined_seq     = VALUES(joined_seq),
  left_seq       = 0,
  clear_seq      = 0,
  read_seq       = VALUES(read_seq),
  read_msg_index = VALUES(read_msg_index),
  updated_at     = VALUES(updated_at);

-- name: LeaveUserConversation :exec
-- 退群/被移除：记下可见终点，行保留（历史仍可查）。
UPDATE user_conversations
SET left_seq = ?, updated_at = ?
WHERE uid = ? AND cid = ?;

-- name: MarkConversationRead :exec
UPDATE user_conversations
SET read_seq = ?, read_msg_index = ?, updated_at = ?
WHERE uid = ? AND cid = ? AND read_seq < ?;

-- name: AdvanceConversationRead :exec
-- 发送消息后推进发送者自己的已读位置；只前进不回退（GREATEST）。
UPDATE user_conversations
SET read_seq      = GREATEST(read_seq, sqlc.arg(seq)),
    read_msg_index = GREATEST(read_msg_index, sqlc.arg(msg_index)),
    updated_at     = sqlc.arg(updated_at)
WHERE uid = sqlc.arg(uid) AND cid = sqlc.arg(cid);

-- name: ClearConversationHistory :exec
-- 清空后未读数必须归零，否则列表上会一直显示红点。
UPDATE user_conversations
SET clear_seq = ?, read_seq = ?, read_msg_index = ?, updated_at = ?
WHERE uid = ? AND cid = ?;

-- name: UpdateConversationSettings :exec
UPDATE user_conversations
SET pinned = ?, pinned_at = ?, muted = ?, updated_at = ?
WHERE uid = ? AND cid = ?;

-- name: ListUserConversationsSince :many
-- 会话增量同步（302）：since_ts 已由上层回看 5 分钟，且整轮分页保持不变。
-- 列表排序：置顶在前（pinned DESC），置顶内部按置顶时间倒序（pinned_at DESC），
-- 其余按最后活跃时间倒序：GREATEST(last_msg_at, channel.created_at)，
-- 空会话 last_msg_at=0 时退化为按创建时间排序；最后用 cid 倒序保证分页稳定。
-- 游标为四元组 (pinned, pinned_at, sort_at, cid)；has_cursor=0 表示第一页。
SELECT uc.cid, uc.conv_type, uc.peer_uid, uc.joined_seq, uc.left_seq, uc.clear_seq,
       uc.read_seq, uc.read_msg_index, uc.pinned, uc.pinned_at, uc.muted,
       uc.created_at, uc.updated_at,
       c.type, c.name, c.avatar, c.notice, c.extra, c.owner_uid, c.member_count,
       c.mute_all, c.invite_mode, c.status, c.max_seq, c.min_seq, c.msg_count,
       c.last_msg_seq, c.last_msg_at, c.updated_at AS channel_updated_at,
       c.created_at AS channel_created_at
FROM user_conversations uc
JOIN channels c ON c.cid = uc.cid
WHERE uc.uid = ?
  AND uc.left_seq = 0
  AND (uc.updated_at > ? OR c.updated_at > ?)
  AND (
    sqlc.arg(has_cursor) = 0
    OR uc.pinned < sqlc.arg(cursor_pinned)
    OR (uc.pinned = sqlc.arg(cursor_pinned) AND uc.pinned_at < sqlc.arg(cursor_pinned_at))
    OR (uc.pinned = sqlc.arg(cursor_pinned) AND uc.pinned_at = sqlc.arg(cursor_pinned_at)
        AND GREATEST(c.last_msg_at, c.created_at) < sqlc.arg(cursor_sort_at))
    OR (uc.pinned = sqlc.arg(cursor_pinned) AND uc.pinned_at = sqlc.arg(cursor_pinned_at)
        AND GREATEST(c.last_msg_at, c.created_at) = sqlc.arg(cursor_sort_at)
        AND uc.cid < sqlc.arg(cursor_cid))
  )
ORDER BY uc.pinned DESC, uc.pinned_at DESC, GREATEST(c.last_msg_at, c.created_at) DESC, uc.cid DESC
LIMIT ?;

-- name: CountConversationReaders :one
-- 群聊某条消息的已读人数（成员数超过阈值时只返回人数，不返回名单）。
SELECT COUNT(*) AS reader_count
FROM user_conversations
WHERE cid = ? AND left_seq = 0 AND read_seq >= ?;

-- name: ListConversationReaders :many
SELECT uid FROM user_conversations
WHERE cid = ? AND left_seq = 0 AND read_seq >= ?
ORDER BY uid
LIMIT ?;

-- name: GetPeerReadSeq :one
-- 单聊对方已读位置。
SELECT read_seq FROM user_conversations WHERE uid = ? AND cid = ?;

-- name: GetJanitorProgress :one
SELECT task, cursor_val, run_id, updated_at FROM janitor_progress WHERE task = ?;

-- name: UpsertJanitorProgress :exec
INSERT INTO janitor_progress (task, cursor_val, run_id, updated_at)
VALUES (?, ?, ?, ?)
ON DUPLICATE KEY UPDATE
  cursor_val = VALUES(cursor_val),
  run_id     = VALUES(run_id),
  updated_at = VALUES(updated_at);
