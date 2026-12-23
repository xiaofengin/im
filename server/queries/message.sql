-- 消息、会话事件与"仅自己删除"。

-- name: InsertChannelEvent :exec
INSERT INTO channel_events (cid, seq, type, operator_uid, payload, created_at)
VALUES (?, ?, ?, ?, ?, ?);

-- name: GetChannelEvent :one
SELECT cid, seq, type, operator_uid, payload, created_at
FROM channel_events
WHERE cid = ? AND seq = ?;

-- name: ListChannelEvents :many
-- 按 seq 翻页拉取事件，用于 SYNC_CHANNEL_EVENTS（301）。
SELECT cid, seq, type, operator_uid, payload, created_at
FROM channel_events
WHERE cid = ? AND seq >= ? AND seq <= ?
ORDER BY seq
LIMIT ?;

-- name: InsertMessage :exec
INSERT INTO messages (
  cid, seq, msg_id, client_msg_id, sender_uid, type, content, status,
  version, msg_index, edited_at, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, 1, 0, ?, 0, ?, ?);

-- name: GetMessageBySeq :one
SELECT cid, seq, msg_id, client_msg_id, sender_uid, type, content, status,
       version, msg_index, edited_at, created_at, updated_at
FROM messages
WHERE cid = ? AND seq = ?;

-- name: GetMessageBySeqForUpdate :one
-- 编辑事务锁定目标消息，重新读取最新状态和版本。
SELECT cid, seq, msg_id, client_msg_id, sender_uid, type, content, status,
       version, msg_index, edited_at, created_at, updated_at
FROM messages
WHERE cid = ? AND seq = ?
FOR UPDATE;

-- name: GetMessageByClientID :one
-- 幂等：重复发送时命中 uk_client，直接返回已有的 seq / msg_id。
SELECT cid, seq, msg_id, client_msg_id, sender_uid, type, content, status,
       version, msg_index, edited_at, created_at, updated_at
FROM messages
WHERE cid = ? AND sender_uid = ? AND client_msg_id = ?;

-- name: ListMessages :many
-- 历史漫游：按 seq 区间正序返回当前状态。
SELECT cid, seq, msg_id, client_msg_id, sender_uid, type, content, status,
       version, msg_index, edited_at, created_at, updated_at
FROM messages
WHERE cid = ? AND seq >= ? AND seq <= ?
ORDER BY seq
LIMIT ?;

-- name: ListMessagesDesc :many
-- 从某个 seq 往前翻（客户端向上滚动）。
SELECT cid, seq, msg_id, client_msg_id, sender_uid, type, content, status,
       version, msg_index, edited_at, created_at, updated_at
FROM messages
WHERE cid = ? AND seq <= ?
ORDER BY seq DESC
LIMIT ?;

-- name: ListVisibleMessagesBefore :many
-- 304 向上翻页：只返回 clear_seq 之后且未被本人隐藏的消息，最新在前。
SELECT m.cid, m.seq, m.msg_id, m.client_msg_id, m.sender_uid, m.type, m.content, m.status,
       m.version, m.msg_index, m.edited_at, m.created_at, m.updated_at
FROM messages m
WHERE m.cid = sqlc.arg(cid)
  AND m.seq > sqlc.arg(clear_seq)
  AND (sqlc.arg(anchor_seq) = 0 OR m.seq < sqlc.arg(anchor_seq))
  AND NOT EXISTS (
    SELECT 1 FROM user_hidden_messages h
    WHERE h.uid = sqlc.arg(uid) AND h.cid = m.cid AND h.seq = m.seq
  )
ORDER BY m.seq DESC
LIMIT ?;

-- name: ListVisibleMessagesAfter :many
-- 304 向下补页：只返回 clear_seq 之后且未被本人隐藏的消息，按 seq 升序。
SELECT m.cid, m.seq, m.msg_id, m.client_msg_id, m.sender_uid, m.type, m.content, m.status,
       m.version, m.msg_index, m.edited_at, m.created_at, m.updated_at
FROM messages m
WHERE m.cid = sqlc.arg(cid)
  AND m.seq > sqlc.arg(clear_seq)
  AND m.seq > sqlc.arg(anchor_seq)
  AND NOT EXISTS (
    SELECT 1 FROM user_hidden_messages h
    WHERE h.uid = sqlc.arg(uid) AND h.cid = m.cid AND h.seq = m.seq
  )
ORDER BY m.seq
LIMIT ?;

-- name: EditMessage :execrows
-- 只允许消息作者修改状态正常的消息；时限和可编辑类型由事务校验。
UPDATE messages
SET content = ?, version = version + 1, edited_at = ?, updated_at = ?
WHERE cid = ? AND seq = ? AND status = 1 AND sender_uid = ?;

-- name: RecallMessage :execrows
UPDATE messages
SET status = 2, content = NULL, updated_at = ?
WHERE cid = ? AND seq = ? AND status = 1;

-- name: DeleteMessageForAll :execrows
UPDATE messages
SET status = 3, content = NULL, updated_at = ?
WHERE cid = ? AND seq = ? AND status IN (1, 2);

-- name: HideMessageForUser :execrows
-- 重复隐藏返回 0 行，不刷新 created_at，也不产生重复用户事件。
INSERT IGNORE INTO user_hidden_messages (uid, cid, seq, created_at)
VALUES (?, ?, ?, ?);

-- name: ListHiddenMessageSeqs :many
SELECT seq FROM user_hidden_messages WHERE uid = ? AND cid = ?;

-- name: DeleteMessagesBefore :execrows
-- janitor 按条数/时间清理：只删消息，事件由 DeleteChannelEventsBefore 清理。
DELETE FROM messages WHERE cid = ? AND seq < ? LIMIT ?;

-- name: DeleteChannelEventsBefore :execrows
DELETE FROM channel_events WHERE cid = ? AND seq < ? LIMIT ?;

-- name: DeleteHiddenMessagesBefore :execrows
DELETE FROM user_hidden_messages WHERE cid = ? AND seq < ? LIMIT ?;

-- name: DeleteMessagesOlderThan :execrows
DELETE FROM messages WHERE cid = ? AND created_at < ? LIMIT ?;

-- name: KeepFromSeq :one
-- 按条数保留的最大 seq 边界：msg_index <= msg_count - max_messages 的消息删掉。
SELECT MIN(seq) AS keep_from_seq
FROM messages
WHERE cid = ? AND msg_index > ?;
