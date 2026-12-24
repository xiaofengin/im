-- Webhook 死信记录查询。

-- name: InsertWebhookDeadLetter :exec
INSERT INTO webhook_dead_letters (
  webhook_id, event_type, cid, seq, payload, last_error, attempts, created_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListWebhookDeadLetters :many
SELECT id, webhook_id, event_type, cid, seq, payload, last_error, attempts, created_at
FROM webhook_dead_letters
WHERE webhook_id = ?
ORDER BY id DESC
LIMIT ?;
