-- 离线推送：角标未读计算查询（P9-3）。

-- name: ListUserBadgeUnreads :many
-- 角标排除免打扰（muted = 1）与已离开会话（left_seq <> 0）；
-- 返回 msg_count 与 read_msg_index 由上层按 max(0, msg_count - read_msg_index) 累加，
-- 避免 MySQL SUM 返回 DECIMAL 映射为 interface{}。
SELECT c.msg_count, uc.read_msg_index
FROM user_conversations uc
JOIN channels c ON c.cid = uc.cid
WHERE uc.uid = ? AND uc.left_seq = 0 AND uc.muted = 0;
