-- 会话、成员与 seq 分配。
--
-- seq 用 MySQL 的 LAST_INSERT_ID(expr) 在 UPDATE 的同时把值写进会话变量，
-- 随后 SELECT LAST_INSERT_ID() 读取。同一个事务内、同一条连接上，
-- 这个值不会被其他连接影响，因此 seq 严格连续、不跳号（见 database.md §1.2）。

-- name: CreateChannel :execrows
-- 返回影响行数：1=新建，0=已存在（ON DUPLICATE KEY UPDATE cid = cid 无变化）。
INSERT INTO channels (
  cid, type, name, avatar, notice, extra, owner_uid, member_count, max_members,
  mute_all, invite_mode, status, created_at, updated_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?)
ON DUPLICATE KEY UPDATE cid = cid;

-- name: CreateGroupChannel :execresult
-- 建群需要幂等键：同一创建者重复提交只建一个群。
-- 单聊走 CreateChannel（create_req_id 为 NULL，不参与唯一键）。
INSERT INTO channels (
  cid, type, name, avatar, notice, extra, owner_uid, member_count, max_members,
  mute_all, invite_mode, status, create_req_id, created_at, updated_at
) VALUES (?, 2, ?, ?, ?, ?, ?, ?, ?, 0, ?, 1, ?, ?, ?)
ON DUPLICATE KEY UPDATE cid = cid;

-- name: GetChannel :one
SELECT cid, type, name, avatar, notice, extra, owner_uid, member_count, max_members,
       mute_all, invite_mode, status, max_seq, min_seq, msg_count, last_msg_seq,
       last_msg_at, create_req_id, created_at, updated_at
FROM channels
WHERE cid = ?;

-- name: GetGroupByCreateReq :one
-- 建群幂等查询：同一创建者的 create_req_id 只对应一个群。
SELECT cid, type, name, avatar, notice, extra, owner_uid, member_count, max_members,
       mute_all, invite_mode, status, max_seq, min_seq, msg_count, last_msg_seq,
       last_msg_at, create_req_id, created_at, updated_at
FROM channels
WHERE owner_uid = ? AND create_req_id = ?;

-- name: GetChannelForUpdate :one
-- 群管理事务锁定频道，复核状态和角色后再写事件。
SELECT cid, type, name, avatar, notice, extra, owner_uid, member_count, max_members,
       mute_all, invite_mode, status, max_seq, min_seq, msg_count, last_msg_seq,
       last_msg_at, create_req_id, created_at, updated_at
FROM channels
WHERE cid = ?
FOR UPDATE;

-- name: GetChannels :many
SELECT cid, type, name, avatar, notice, extra, owner_uid, member_count, max_members,
       mute_all, invite_mode, status, max_seq, min_seq, msg_count, last_msg_seq,
       last_msg_at, create_req_id, created_at, updated_at
FROM channels
WHERE cid IN (sqlc.slice('cids'));

-- name: UpdateChannel :exec
UPDATE channels
SET name = ?, avatar = ?, notice = ?, extra = ?, invite_mode = ?, updated_at = ?
WHERE cid = ? AND status = 1;

-- name: UpdateChannelMuteAll :exec
UPDATE channels SET mute_all = ?, updated_at = ? WHERE cid = ? AND status = 1;

-- name: UpdateChannelMemberCount :exec
UPDATE channels SET member_count = ?, updated_at = ? WHERE cid = ?;

-- name: TransferChannelOwner :exec
UPDATE channels SET owner_uid = ?, updated_at = ? WHERE cid = ? AND status = 1;

-- name: DismissChannel :exec
-- 解散群：只改状态，消息与事件保留到保留期结束，审计与对账需要。
UPDATE channels SET status = 2, updated_at = ? WHERE cid = ? AND status = 1;

-- name: AllocChannelSeq :execrows
-- 非消息事件（编辑、撤回、成员变化等）只推进 seq，不影响未读数。
UPDATE channels
SET max_seq = LAST_INSERT_ID(max_seq + 1), updated_at = ?
WHERE cid = ? AND status = 1;

-- name: AllocChannelSeqForMessage :execrows
-- message.new 专用：同时推进 msg_count / last_msg_seq / last_msg_at。
-- MySQL 按从左到右顺序求值，last_msg_seq 拿到的是 +1 之后的值。
UPDATE channels
SET max_seq      = LAST_INSERT_ID(max_seq + 1),
    msg_count    = msg_count + 1,
    last_msg_seq = max_seq,
    last_msg_at  = ?,
    updated_at   = ?
WHERE cid = ? AND status = 1;

-- name: LastInsertID :one
-- 读取同一连接上最近一次 LAST_INSERT_ID(expr) 的结果。
SELECT LAST_INSERT_ID() AS seq;

-- name: UpdateChannelMinSeq :exec
UPDATE channels SET min_seq = GREATEST(min_seq, ?) WHERE cid = ?;

-- name: ListChannelsForRetention :many
-- janitor 按更新时间游标扫描需要清理的会话。
SELECT cid, type, msg_count, updated_at
FROM channels
WHERE type = ? AND updated_at > ?
ORDER BY updated_at
LIMIT ?;

-- name: AddChannelMember :exec
INSERT INTO channel_members (cid, uid, role, muted_until, inviter_uid, joined_seq, joined_at)
VALUES (?, ?, ?, 0, ?, ?, ?)
ON DUPLICATE KEY UPDATE
  role        = VALUES(role),
  muted_until = 0,
  inviter_uid = VALUES(inviter_uid),
  joined_seq  = VALUES(joined_seq),
  joined_at   = VALUES(joined_at);

-- name: RemoveChannelMember :exec
DELETE FROM channel_members WHERE cid = ? AND uid = ?;

-- name: GetChannelMember :one
SELECT cid, uid, role, muted_until, inviter_uid, joined_seq, joined_at
FROM channel_members
WHERE cid = ? AND uid = ?;

-- name: ListChannelMembers :many
SELECT cid, uid, role, muted_until, inviter_uid, joined_seq, joined_at
FROM channel_members
WHERE cid = ?
ORDER BY role DESC, joined_at
LIMIT ? OFFSET ?;

-- name: SetChannelMemberRole :exec
UPDATE channel_members SET role = ? WHERE cid = ? AND uid = ?;

-- name: MuteChannelMember :exec
UPDATE channel_members SET muted_until = ? WHERE cid = ? AND uid = ?;

-- name: ListChannelMemberUIDs :many
-- 在线扩散（fanout）等只读成员 uid 的场景，按 uid 排序保证输出稳定。
SELECT uid FROM channel_members WHERE cid = ? ORDER BY uid;

-- name: GetChannelMemberVersion :one
-- 成员列表版本：使用最近一条成员事件 seq，不额外维护版本字段。
SELECT COALESCE(MAX(seq), 0) AS member_version
FROM channel_events
WHERE cid = ? AND type IN (120, 121, 122);

-- name: CountChannelMembers :one
SELECT COUNT(*) AS member_count FROM channel_members WHERE cid = ?;
