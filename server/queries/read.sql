-- 已读上报（MARK_READ）事务内查询。

-- name: GetUserConversationForUpdate :one
SELECT uid, cid, conv_type, peer_uid, joined_seq, left_seq, clear_seq,
       read_seq, read_msg_index, pinned, pinned_at, muted, created_at, updated_at
FROM user_conversations
WHERE uid = ? AND cid = ?
FOR UPDATE;

-- name: GetMessageIndexAtSeq :many
-- 已读位置 seq 对应的消息累计序号：取 seq <= 已读位置的最新消息的 msg_index。
-- 返回 0 行表示该位置之前没有消息（例如 seq 落在首条消息之前的事件上）。
SELECT msg_index
FROM messages
WHERE cid = ? AND seq <= ?
ORDER BY seq DESC
LIMIT 1;
