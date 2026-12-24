-- 数据保留 janitor 查询（P10-2 / P10-3）。

-- name: ListChannelsRetentionPage :many
-- 复合游标 (updated_at, cid) 分页扫描全部会话，避免同毫秒 updated_at 并列时漏行。
SELECT cid, type, msg_count, max_seq, min_seq, updated_at
FROM channels
WHERE (updated_at > sqlc.arg(cursor_updated_at) OR (updated_at = sqlc.arg(cursor_updated_at) AND cid > sqlc.arg(cursor_cid)))
ORDER BY updated_at, cid
LIMIT ?;

-- name: FirstMessageSeqForKeepCount :one
-- 条数上限对应的最小保留 seq：删除 msg_index <= threshold 的消息，保留第一条 msg_index > threshold 的 seq。
SELECT seq FROM messages
WHERE cid = ? AND msg_index > ?
ORDER BY seq
LIMIT 1;

-- name: FirstMessageSeqForKeepTime :one
-- 时间保留对应的最小保留 seq：保留第一条 created_at >= cutoff_ms 的消息。
SELECT seq FROM messages
WHERE cid = ? AND created_at >= ?
ORDER BY seq
LIMIT 1;

-- name: AdvanceChannelMinSeq :execrows
-- 删除完成后推进 channels.min_seq（单调不回退）。
UPDATE channels SET min_seq = GREATEST(min_seq, CAST(sqlc.arg(min_seq) AS UNSIGNED)) WHERE cid = sqlc.arg(cid);

-- name: ListUserSeqsRetentionPage :many
-- 按 uid 主键游标分页扫描用户 seq 计数行，用于清理 user_events。
SELECT uid, max_seq, min_seq FROM user_seqs
WHERE uid > sqlc.arg(cursor_uid)
ORDER BY uid
LIMIT ?;

-- name: FirstUserEventSeqForKeepTime :one
SELECT seq FROM user_events
WHERE uid = ? AND created_at >= ?
ORDER BY seq
LIMIT 1;

-- name: AdvanceUserMinSeq :execrows
UPDATE user_seqs SET min_seq = GREATEST(min_seq, CAST(sqlc.arg(min_seq) AS UNSIGNED)) WHERE uid = sqlc.arg(uid);
