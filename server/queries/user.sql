-- 用户与设备查询。

-- name: GetUser :one
SELECT uid, nickname, avatar, extra, status, token_version, created_at, updated_at
FROM users
WHERE uid = ?;

-- name: GetUsers :many
SELECT uid, nickname, avatar, extra, status, token_version, created_at, updated_at
FROM users
WHERE uid IN (sqlc.slice('uids'));

-- name: UpsertUser :exec
INSERT INTO users (uid, nickname, avatar, extra, status, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?)
ON DUPLICATE KEY UPDATE
  nickname = VALUES(nickname),
  avatar   = VALUES(avatar),
  extra    = VALUES(extra),
  updated_at = VALUES(updated_at);

-- name: UpdateUserProfile :exec
UPDATE users
SET nickname = ?, avatar = ?, extra = ?, updated_at = ?
WHERE uid = ?;

-- name: SetUserStatus :exec
UPDATE users SET status = ?, updated_at = ? WHERE uid = ?;

-- name: BumpTokenVersion :exec
-- 让该用户已签发的所有 token 失效（REST /users/{uid}/revoke-tokens）。
UPDATE users SET token_version = token_version + 1, updated_at = ? WHERE uid = ?;

-- name: UpsertDevice :exec
INSERT INTO devices (
  uid, device_id, platform, device_class, device_name, app_version, sdk_version,
  push_provider, push_token, logged_out, last_login_at, last_active_at
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON DUPLICATE KEY UPDATE
  platform       = VALUES(platform),
  device_class   = VALUES(device_class),
  device_name    = VALUES(device_name),
  app_version    = VALUES(app_version),
  sdk_version    = VALUES(sdk_version),
  logged_out     = 0,
  last_login_at  = VALUES(last_login_at),
  last_active_at = VALUES(last_active_at);

-- name: ListDevices :many
SELECT uid, device_id, platform, device_class, device_name, app_version, sdk_version,
       push_provider, push_token, logged_out, last_login_at, last_active_at
FROM devices
WHERE uid = ?
ORDER BY last_login_at DESC;

-- name: SetPushToken :exec
UPDATE devices SET push_provider = ?, push_token = ? WHERE uid = ? AND device_id = ?;

-- name: ClearPushToken :exec
UPDATE devices SET push_token = '' WHERE uid = ? AND device_id = ?;

-- name: ClearOtherPushTokens :exec
-- 同一个推送 token 只能属于一个用户（换账号登录的情况）。
UPDATE devices SET push_token = '' WHERE push_token = ? AND (uid <> ? OR device_id <> ?);

-- name: LogoutDevice :exec
UPDATE devices SET logged_out = 1 WHERE uid = ? AND device_id = ?;

-- name: TouchDevice :exec
UPDATE devices SET last_active_at = ? WHERE uid = ? AND device_id = ?;

-- name: EnsureDevicePush :exec
-- 推送 token 上报时确保设备行存在；已存在时不覆盖登录时间与登录态字段。
INSERT INTO devices (
  uid, device_id, platform, device_class, device_name, app_version, sdk_version,
  push_provider, push_token, logged_out, last_login_at, last_active_at
) VALUES (?, ?, ?, ?, '', '', '', '', '', 0, ?, ?)
ON DUPLICATE KEY UPDATE logged_out = 0, platform = VALUES(platform), last_active_at = VALUES(last_active_at);

-- name: LogoutDevicePush :execrows
-- 登出：标记设备已登出并立即清除推送绑定，避免登出后仍收到推送。
UPDATE devices SET logged_out = 1, push_token = '', push_provider = '' WHERE uid = ? AND device_id = ?;

-- name: ClearPushTokenByProviderToken :execrows
-- 推送通道返回 token 失效（APNs 410 / FCM UNREGISTERED 等）时按 provider+token 精确清理。
UPDATE devices SET push_token = '', push_provider = '' WHERE push_provider = ? AND push_token = ?;

-- name: ListDevicesWithPushToken :many
-- 查询某用户当前可推送且未登出的设备推送记录。
SELECT uid, device_id, platform, device_class, push_provider, push_token
FROM devices
WHERE uid = ? AND push_token <> '' AND push_provider <> '' AND logged_out = 0;

-- name: ListPushTokensByUIDs :many
-- 推送角色按收件人批量拉取有效推送 token。
SELECT uid, device_id, platform, device_class, push_provider, push_token
FROM devices
WHERE uid IN (sqlc.slice('uids')) AND push_token <> '' AND push_provider <> '' AND logged_out = 0;

-- name: ClearStalePushTokens :execrows
-- 定时清理已登出或长期未活跃设备残留的推送 token（小批量限速）。
UPDATE devices SET push_token = '', push_provider = ''
WHERE push_token <> '' AND (logged_out = 1 OR last_active_at < ?)
LIMIT ?;
