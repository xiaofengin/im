# 通信协议

> 版本：v0.5（与 [PLAN.md](../PLAN.md) v0.5 对应；v0.5 补充 §7.1 token 与密钥轮换）
> 相关文档：[database.md](database.md)（表结构）· [client-api.md](client-api.md)（客户端 API）· [conversation.md](conversation.md)（会话创建，参考 Stream）

---

## 1. 传输层

| 项 | 约定 |
|---|---|
| 地址 | `wss://{host}/ws` |
| 子协议 | `Sec-WebSocket-Protocol: im.v1` |
| 帧类型 | 只用 Binary 帧，内容为 protobuf 编码的 `Frame`；Text 帧直接断开 |
| TLS | 1.2 及以上，优先 1.3 |
| 单帧上限 | 上行 64KB；下行 1MB（批量事件）。超出时上行连接被关闭，下行由服务端自动拆分 |
| 压缩 | 不启用 permessage-deflate。`body` 超过 1KB 时使用 gzip，并设置 `flags` 的 bit0 |
| 文件 | 不经过 WebSocket，通过预签名 URL 直传对象存储（cmd 705） |
| proto 包 | `im.v1`，文件位于 `api/proto/im/v1/` |

---

## 2. 帧结构

```protobuf
message Frame {
  uint32 cmd      = 1;  // 命令号，见 §4
  uint64 req_id   = 2;  // 请求 ID：客户端每个连接从 1 递增；响应原样带回；服务端主动推送时为 0
  uint32 flags    = 3;  // 见下表
  int32  code     = 4;  // 响应码：0=成功，其他见 §7（只在响应帧中使用）
  string msg      = 5;  // 错误说明（只用于调试，客户端不要直接展示）
  bytes  body     = 6;  // 请求 / 响应 / 推送的具体内容（protobuf）
  string trace_id = 7;  // 链路追踪 ID，客户端可以不填，由网关生成
}
```

| flags 位 | 含义 |
|---|---|
| bit0 (0x1) | body 已 gzip 压缩 |
| bit1 (0x2) | 这是一个响应帧（cmd 与请求相同，用 req_id 匹配） |

**规则**
- 响应帧与请求使用**同一个 cmd**，并设置 bit1。没有单独的「响应命令号」。
- `req_id` 只在单个连接内有效。重连后客户端从 1 重新计数，旧连接上的未完成请求一律视为失败（由 SDK 决定是否重试）。
- 名称说明：`req_id` 是请求编号，`seq` 只用于表示会话事件或用户事件的序号，两者不要混用。

---

## 3. 连接流程

```
客户端                                   服务端
  │── WebSocket 握手 (wss /ws) ─────────►│
  │── AUTH (cmd 100) ───────────────────►│  必须是第一帧，5 秒内未收到则关闭（4006）
  │◄── AUTH 响应 (uid, user_seq, 配置) ───│  失败时返回错误码并关闭（4001/4003/4004）
  │                                      │  鉴权成功后，服务端开始推送事件（cmd 400）
  │── SYNC_USER_EVENTS (300) ───────────►│  恢复流程，见 §9
  │── SYNC_CONVERSATIONS (302) ─────────►│
  │── SYNC_CHANNEL_EVENTS (301) ×N ─────►│
  │                                      │
  │── PING (101) 每 heartbeat_sec 秒 ─────►│  默认 30 秒，由 AUTH 响应下发
  │◄── PING 响应 ─────────────────────────│  10 秒未收到响应则判定断线
  │                                      │  服务端 90 秒内未收到任何帧则关闭
```

---

## 4. 命令表

「权限」列：`user` 表示所有已登录用户（另有业务规则，例如必须是群成员）；`admin` 表示持有管理员 JWT 的调用方（通过 REST API 签发，不存储在用户表中）。

### 4.1 连接（1xx）

| cmd | 名称 | 方向 | 请求体 | 响应体 | 权限 | 说明 |
|---|---|---|---|---|---|---|
| 100 | AUTH | C→S | `AuthReq` | `AuthResp` | — | 必须是第一帧 |
| 101 | PING | C→S | 空 | 空 | user | 心跳。任何其他帧也会刷新服务端的空闲计时 |
| 103 | KICK | S→C | — | — | — | 推送 `KickNotify`（原因、踢人设备的信息），随后关闭连接 |
| 104 | LOGOUT | C→S | `LogoutReq` | 空 | user | 标记设备已登出（不再推送），服务端随后以 1000 关闭连接 |
| 105 | REFRESH_TOKEN | C→S | `RefreshTokenReq` | `RefreshTokenResp` | user | token 到期前在当前连接上换新 token，不需要断开 |

### 4.2 消息（2xx）

| cmd | 名称 | 方向 | 请求体 | 响应体 | 权限 | 说明 |
|---|---|---|---|---|---|---|
| 200 | SEND_MSG | C→S | `SendMsgReq` | `SendMsgResp` | user | 按 `(cid, sender, client_msg_id)` 幂等；会话必须先创建（不存在返回 30001），见 [conversation.md](conversation.md) |
| 201 | EDIT_MSG | C→S | `EditMsgReq` | `EditMsgResp` | user | 只能编辑自己发的消息，并且在编辑时限内；产生事件 102 |
| 202 | RECALL_MSG | C→S | `RecallMsgReq` | `RecallMsgResp` | user | 本人在时限内；群主和群管理员可以不限时撤回成员的消息；admin 不受限制。产生事件 103 |
| 203 | DELETE_MSG | C→S | `DeleteMsgReq` | `DeleteMsgResp` | user / admin | `scope=SELF`：只对自己隐藏（事件 205）；`scope=ALL`：对所有人删除，**只有 admin 可用**（事件 104） |
| 204 | CLEAR_HISTORY | C→S | `ClearHistoryReq` | `ClearHistoryResp` | user | 清空自己在该会话的聊天记录（事件 203） |
| 205 | MARK_READ | C→S | `MarkReadReq` | `MarkReadResp` | user | 上报已读 seq；服务端 1 秒内合并写入（事件 201、301） |

### 4.3 同步与查询（3xx）

| cmd | 名称 | 方向 | 请求体 | 响应体 | 权限 | 说明 |
|---|---|---|---|---|---|---|
| 300 | SYNC_USER_EVENTS | C→S | `SyncUserEventsReq` | `SyncUserEventsResp` | user | 按 user_seq 拉取用户事件 |
| 301 | SYNC_CHANNEL_EVENTS | C→S | `SyncChannelEventsReq` | `SyncChannelEventsResp` | user（成员） | 按 channel_seq 拉取会话事件；只返回 `>= start_seq` 的事件 |
| 302 | SYNC_CONVERSATIONS | C→S | `SyncConversationsReq` | `SyncConversationsResp` | user | 增量拉取有变化的会话摘要；`since_ts=0` 表示全量 |
| 303 | GET_CONVERSATION | C→S | `GetConversationReq` | `Conversation` | user（成员） | 单个会话摘要 |
| 304 | GET_MESSAGES | C→S | `GetMessagesReq` | `GetMessagesResp` | user（成员） | 按 seq 分页拉取消息的**当前状态**（历史漫游、补大空洞） |
| 305 | GET_READ_RECEIPT | C→S | `GetReadReceiptReq` | `GetReadReceiptResp` | user（成员） | 群聊中某条消息的已读、未读人数和名单 |

### 4.4 服务端推送（4xx）

| cmd | 名称 | 方向 | 内容 | 说明 |
|---|---|---|---|---|
| 400 | EVENT_PUSH | S→C | `EventPush { repeated Event events }` | 所有事件都用这个命令下发；可以一次包含多个事件。**客户端不回 ACK**，可靠性由 seq 同步保证 |

### 4.5 会话与群组（5xx）

| cmd | 名称 | 方向 | 请求体 | 响应体 | 权限 | 说明 |
|---|---|---|---|---|---|---|
| 500 | SET_CONV_SETTINGS | C→S | `SetConvSettingsReq` | 空 | user（成员） | 置顶、免打扰（事件 202） |
| 501 | CREATE_CONVERSATION | C→S | `CreateConversationReq` | `Conversation` | user | 创建单聊会话（参考 Stream 的 channel.create）。`peer_uid` 必填、不能是自己；cid 按双方 uid 排序生成，幂等（事件 110） |
| 510 | CREATE_GROUP | C→S | `CreateGroupReq` | `Conversation` | user | 按 `create_req_id` 幂等（事件 110、120） |
| 511 | UPDATE_GROUP | C→S | `UpdateGroupReq` | 空 | 群主 / 群管理员 / admin | 名称、头像、公告、扩展字段、邀请方式（事件 111） |
| 512 | DISMISS_GROUP | C→S | `DismissGroupReq` | 空 | 群主 / admin | 事件 113 |
| 513 | TRANSFER_GROUP | C→S | `TransferGroupReq` | 空 | 群主 | 事件 112 |
| 514 | ADD_MEMBERS | C→S | `AddMembersReq` | `AddMembersResp` | 按 invite_mode | 返回成功和失败的名单（事件 120） |
| 515 | REMOVE_MEMBERS | C→S | `RemoveMembersReq` | 空 | 群主 / 群管理员 / admin | 群管理员只能移除普通成员（事件 121、204） |
| 516 | QUIT_GROUP | C→S | `QuitGroupReq` | 空 | 成员 | 群主需要先转让（事件 121、204） |
| 517 | SET_MEMBER_ROLE | C→S | `SetMemberRoleReq` | 空 | 群主 | 设置或取消群管理员（事件 122） |
| 518 | MUTE_MEMBER | C→S | `MuteMemberReq` | 空 | 群主 / 群管理员 | `duration_sec=0` 表示解除禁言（事件 122） |
| 519 | MUTE_ALL | C→S | `MuteAllReq` | 空 | 群主 / 群管理员 | 全员禁言开关（事件 111） |
| 520 | GET_GROUP | C→S | `GetGroupReq` | `GroupInfo` | user（成员） | 群资料 |
| 521 | GET_MEMBERS | C→S | `GetMembersReq` | `GetMembersResp` | user（成员） | 分页拉取全部成员；之后靠成员事件增量更新 |

群管理事务语义：CREATE_GROUP 使用 Snowflake 生成 `g:{id}`，非空 `create_req_id` 与创建者组成唯一幂等键，重复请求返回原群且不重复写事件；空值使用 NULL，可连续创建多个群。建群先写 seq=1 的 `channel.created`，再写 seq=2 的 `member.added`（含群主和去重后的初始成员），同步创建成员会话关系，初始人数不得超过频道类型上限。UPDATE_GROUP 仅群主/群管理员可操作，只写实际变化字段，空更新不分配 seq。TRANSFER_GROUP 仅群主可操作，目标必须是群成员，事务内同时更新 channels.owner_uid、原群主 role=1、新群主 role=3。DISMISS_GROUP 仅群主可操作，锁频道后先分配/写入解散事件，再更新 status=2 并提交；重复解散返回 30003，解散后禁止发送消息。所有事件写入 im.channel.events 并推送给群成员，离线通过 301 恢复。

成员变更：ADD_MEMBERS 按 `invite_mode` 校验操作人，已在群或不存在的用户进入 `failed_uids`，其余成员共享一个 120 事件；超过 `max_members` 返回 30004。新成员的 `joined_seq=member.added.seq`、`read_seq=joined_seq`、`read_msg_index=channels.msg_count`，因此看不到入群前消息且未读为零。REMOVE_MEMBERS 要求管理权限，管理员只能移除普通成员，群主可移除管理员，全部目标在一个事务中完成并写单个 121(reason=1)；禁止用移除命令操作自己，主动退群使用 QUIT_GROUP(reason=2)，普通成员可退群，群主返回 30009。每次移除/退出同步更新 member_count 和本人 left_seq，并给退出用户单独写 204 用户事件；退出后 302 不再返回会话，301 返回空列表，其他成员通过 121 得知变化。

角色与禁言：SET_MEMBER_ROLE 仅群主可把普通成员与管理员（role 1/2）互相调整，不能修改群主角色；MUTE_MEMBER 要求管理权限，管理员只能禁言普通成员，群主可禁言管理员，禁止禁言自己或群主，`duration_sec=0` 解除禁言，其他正数计算 `muted_until=now+duration*1000`。每次实际角色变化写 `member.updated`(122)。MUTE_ALL 由群主/管理员切换，写 `channel.updated.mute_all`(111)。重复角色或禁言设置保持幂等，不消耗频道 seq；发送时由 `MutedCheck`（P7-5）统一拦截：个人禁言未到期（`muted_until > now`）返回 30005（群管理员亦不豁免，全局 admin 角色豁免）；全员禁言（`mute_all=1`）普通成员返回 30006，群主与群管理员及全局 admin 豁免；已过期的 `muted_until` 视为正常。`DisabledCheck` 读取 `users.status`，`status != 1` 返回 11003（未导入 `users` 行的纯 JWT 用户按默认 status=1 处理；查询数据库失败时 fail-closed 拒绝发送）。校验链顺序为 `ChannelCheck → DisabledCheck → MutedCheck → RateLimitCheck（P7-6）→ ExtraChecks → ModerationCheck（本期预留返回 nil）`，接口为 `message.Check`，可通过 `Options.ExtraChecks` 追加自定义校验。

群写扩散：`full_push_threshold` 默认 500 且可配置，成员数不超过阈值时直接 fanout，超过阈值时只写 `im.channel.events`，不在线直推。Logic 内嵌 `im-fanout-worker` 消费组，解码完整事件并只处理超过阈值的群消息操作（101～104），按当前成员查路由后扩散；小群、非群事件及其他管理事件即使出现在 topic 也跳过，避免双路径重复。记录处理成功后才提交位点，坏 protobuf 记录记录日志并跳过，处理失败不提交，停止时取消并关闭消费者。离线消息仍以 301 为可靠恢复来源。

大群读扩散：超过阈值时 worker 不逐条投递消息正文，而按 cid 合并 200ms 的瞬时 `channel.notify{cid,max_seq}`；窗口内只保留最新 max_seq，关闭时先停止消费并冲刷剩余通知。大群会话摘要的 unread_count 为 0，msg_count、已读位置和频道事件流保留，客户端通过 301 拉取完整消息。小群仍直接接收完整事件，单聊/系统通知不变。

群已读回执：GET_READ_RECEIPT 仅群成员可调用，目标消息必须存在且 `read_receipts=true`。按 `left_seq=0 AND read_seq>=目标seq` 统计当前成员，已退出成员不计入；发送者发送消息时自动推进自己的已读位置。成员数不超过 `full_push_threshold`（或阈值 0）时返回按 uid 排序的 `read_uids`，超过阈值时名单为空，仅返回 read_count/unread_count。

群资料与成员版本：GET_GROUP 返回完整 GroupInfo，GET_MEMBERS 按 `role DESC, joined_at` 分页，limit 默认/上限 200，cursor 为下一页 offset。`member_version` 定义为最近一条成员事件（120/121/122）的 channel_seq，无变化时为 0，不新增表字段。客户端先分页拉取全量成员及版本，再按成员事件增量应用新增、移除、角色和禁言变化；群满、角色和禁言的实际变更都会推进版本，重复操作不推进。

### 4.6 用户（7xx）

| cmd | 名称 | 方向 | 请求体 | 响应体 | 权限 | 说明 |
|---|---|---|---|---|---|---|
| 700 | GET_USERS | C→S | `GetUsersReq` | `GetUsersResp` | user | 批量获取公开资料，单次最多 100 个 |
| 701 | UPDATE_PROFILE | C→S | `UpdateProfileReq` | `User` | user | 由配置 `user.allow_client_update_profile` 控制是否允许（事件 230） |
| 702 | GET_SETTINGS | C→S | 空 | 空 | user | 预留；当前无用户级设置（返回空） |
| 703 | UPDATE_SETTINGS | C→S | `UpdateSettingsReq` | 空 | user | 预留；当前不生效 |
| 704 | SET_PUSH_TOKEN | C→S | `SetPushTokenReq` | 空 | user | token 为空表示取消推送 |
| 705 | GET_UPLOAD_URL | C→S | `GetUploadUrlReq` | `GetUploadUrlResp` | user | 获取对象存储的预签名上传地址 |

### 4.7 管理（8xx）

| cmd | 名称 | 方向 | 请求体 | 响应体 | 权限 | 说明 |
|---|---|---|---|---|---|---|
| 800 | ADMIN_DISABLE_USER | C→S | `AdminDisableUserReq` | 空 | admin | 禁用账号，立即断开该用户所有连接（4003） |
| 801 | ADMIN_ENABLE_USER | C→S | `AdminEnableUserReq` | 空 | admin | 解除禁用 |
| 802 | ADMIN_KICK_USER | C→S | `AdminKickUserReq` | 空 | admin | 踢下线（可指定端类型），不禁用账号 |
| 803 | ADMIN_SEND_NOTICE | C→S | `AdminSendNoticeReq` | 空 | admin | 向指定用户的系统通知会话（`system:{uid}`）发送通知 |

> 对所有人删除消息用 203（`scope=ALL`），解散任意群用 512，admin 调用时都不受群角色限制。

### 4.8 自定义信令（9xx）

| cmd | 名称 | 方向 | 请求体 | 响应体 | 权限 | 说明 |
|---|---|---|---|---|---|---|
| 900 | CUSTOM_SIGNAL | C→S | `CustomSignalReq` | `CustomSignalResp` | user | 透传给在线用户（事件 303），不存储、不保证送达。为音视频信令等预留 |

### 4.9 预留

| 范围 | 用途 |
|---|---|
| 内容审核 | 本期不定义命令。服务端在 SEND_MSG / EDIT_MSG 路径上预留审核接口，被拦截时返回 50xxx 错误码（见 §7） |

---

## 5. 事件

### 5.1 事件结构

```protobuf
message Event {
  uint32 type          = 1;  // 事件类型码，见 §5.2
  string cid           = 2;  // 会话相关事件填写
  uint64 channel_seq   = 3;  // 会话事件：本事件的 channel_seq；其他为 0
  uint64 user_seq      = 4;  // 用户事件：本事件的 user_seq；其他为 0
  uint64 msg_index     = 5;  // 会话事件：本事件发生后会话的消息累计数（用于计算未读）
  string operator_uid  = 6;  // 操作人
  int64  created_at    = 7;  // 毫秒时间戳（服务端时间）
  oneof payload { ... }      // 与 type 对应，见 §5.2「载荷」列
}
```

### 5.2 事件类型

**会话事件**（带 `channel_seq`，存储，可通过 301 同步）

| 码 | 名称 | 载荷 | 接收者 | 触发 |
|---|---|---|---|---|
| 101 | message.new | `Message` | 会话成员 | 200、REST 代发、803 |
| 102 | message.edited | `MessageEdited { seq, content, version, edited_at }` | 会话成员 | 201 |
| 103 | message.recalled | `MessageRecalled { seq }` | 会话成员 | 202 |
| 104 | message.deleted | `MessageDeleted { repeated seq }` | 会话成员 | 203（scope=ALL） |
| 110 | channel.created | `GroupInfo` | 群成员 | 510 |
| 111 | channel.updated | `ChannelUpdated`（只包含有变化的字段：name、avatar、notice、extra、invite_mode、mute_all） | 群成员 | 511、519 |
| 112 | channel.owner_transferred | `OwnerTransferred { old_owner_uid, new_owner_uid }` | 群成员 | 513 |
| 113 | channel.dismissed | 空 | 群成员 | 512 |
| 120 | member.added | `MembersAdded { repeated GroupMember members }` | 群成员（含新成员） | 510、514 |
| 121 | member.removed | `MembersRemoved { repeated uid, reason: KICKED/QUIT }` | 群成员（含被移除者的在线推送） | 515、516 |
| 122 | member.updated | `MemberUpdated { uid, role, muted_until }` | 群成员 | 517、518 |

**用户事件**（带 `user_seq`，存储，可通过 300 同步，用于多端同步）

| 码 | 名称 | 载荷 | 接收者 | 触发 |
|---|---|---|---|---|
| 201 | conversation.read | `ConversationRead { cid, read_seq, read_msg_index }` | 本人所有设备 | 205 |
| 202 | conversation.settings | `ConversationSettings { cid, pinned, pinned_at, muted }` | 本人所有设备 | 500 |
| 203 | conversation.cleared | `ConversationCleared { cid, clear_seq }` | 本人所有设备 | 204 |
| 204 | conversation.left | `ConversationLeft { cid, reason: KICKED/QUIT }` | 被移除者 / 退群者的所有设备 | 515、516 |
| 205 | message.hidden | `MessageHidden { cid, repeated seq }` | 本人所有设备 | 203（scope=SELF） |
| 230 | user.profile_updated | `User` | 本人所有设备 | 701、REST |

**瞬时事件**（不存储，只推给在线连接，不保证送达）

| 码 | 名称 | 载荷 | 接收者 | 说明 |
|---|---|---|---|---|
| 301 | peer.read | `PeerRead { cid, uid, read_seq }` | 单聊对方 | 对方实时看到「已读」。离线时由 `SYNC_CONVERSATIONS`（cmd 302）返回的 `peer_read_seq` 补齐 |
| 302 | channel.notify | `ChannelNotify { cid, max_seq }` | 大群（成员数超过 `full_push_threshold`）的在线成员 | 代替逐条推送完整消息；同一个群 200ms 内只发一次，客户端收到后用 `SYNC_CHANNEL_EVENTS`（cmd 301）拉取 |
| 303 | custom.signal | `CustomSignal { from_uid, cid, payload }` | 目标在线用户 | 900 透传 |

---

## 6. WebSocket 关闭码

| 码 | 含义 | 客户端行为 |
|---|---|---|
| 1000 / 1001 | 正常关闭 | 退避重连（登出时不重连） |
| 1006 | 异常断开（未收到关闭帧） | 退避重连 |
| 4001 | token 无效或过期 | 调用 TokenProvider 获取新 token 后立即重连；获取失败则进入「需要重新登录」状态 |
| 4002 | 被同类端的新设备踢下线 | **不重连**，通知上层 |
| 4003 | 账号被禁用 | **不重连**，通知上层 |
| 4004 | SDK 版本过低 | **不重连**，提示升级 |
| 4005 | 同一设备建立了新连接，旧连接被替换 | **不重连** |
| 4006 | 鉴权超时（5 秒内没有发送 AUTH） | 退避重连 |
| 4007 | 协议错误（Text 帧、帧过大、无法解析） | 退避重连，并上报日志 |
| 4010 | 服务端过载 | 按关闭原因中的 `retry_after` 秒等待后重连 |
| 4011 | 服务端迁移（发版） | 在关闭原因中的 `spread` 秒内随机延迟后重连 |

关闭原因（close reason）为 JSON，例如 `{"retry_after":12}`、`{"spread":60}`，最长 123 字节。

---

## 7. 错误码

`0` 表示成功。客户端 SDK 本地产生的错误码在 1xxx 范围，见 [client-api.md](client-api.md) §1.4。

| 码 | 含义 |
|---|---|
| **10xxx 通用** | |
| 10001 | 服务内部错误 |
| 10002 | 参数错误 |
| 10003 | 请求过于频繁 |
| 10004 | 服务端处理超时 |
| 10005 | 不支持的命令 |
| 10006 | 服务繁忙，请稍后重试 |
| **11xxx 鉴权** | |
| 11001 | token 无效 |
| 11002 | token 已过期 |
| 11003 | 账号已被禁用 |
| 11004 | SDK 版本过低 |
| 11005 | 未鉴权（AUTH 之前发送了其他命令） |
| 11006 | 同类端在线设备数已达上限（配置为拒绝新登录时） |
| **20xxx 消息** | |
| 20001 | 消息不存在（或已过期清理） |
| 20002 | 消息内容非法或超长 |
| 20003 | 超过撤回时限 |
| 20004 | 超过编辑时限 |
| 20005 | 无权操作这条消息 |
| 20006 | 该类型的消息不允许编辑 |
| 20007 | 消息已撤回或已删除 |
| **30xxx 会话与群组** | |
| 30001 | 会话不存在 |
| 30002 | 你不是该会话的成员 |
| 30003 | 群已解散 |
| 30004 | 群人数已达上限 |
| 30005 | 你已被禁言 |
| 30006 | 全员禁言中 |
| 30007 | 没有群管理权限 |
| 30008 | 用户已经在群中 |
| 30009 | 群主不能退群，请先转让群主 |
| 30010 | 不能对自己执行该操作 |
| 30011 | 用户不存在 |
| **40xxx 预留** | |
| 40001~40013 | 原好友关系相关错误码，已废弃，编号保留不复用 |
| **50xxx 内容审核（预留）** | |
| 50001 | 内容违规，发送失败（本期不会返回） |
| **60xxx 权限** | |
| 60001 | 需要管理员权限 |

### 7.1 token（JWT）

token 由业务服务器通过 REST `POST /users/{uid}/token` 签发，客户端在 AUTH 帧里原样提交。

- 算法：**ES256**（ECDSA P-256）。网关只持有公钥，无法伪造 token；拒绝 `alg=none` 与 HS*。
- 头部携带 `kid`（公钥 SHA-256 缩略的前 128 位，base64url），用于密钥轮换。
- 载荷：

| 字段 | 说明 |
|---|---|
| `uid` | 用户 ID，与 `sub` 相同 |
| `tv` | `token_version`，与 `users.token_version` 比对；该值 +1 即让该用户所有旧 token 失效 |
| `role` | `user` / `admin` |
| `iss` / `iat` / `nbf` / `exp` | 标准声明；`exp` 必填，`nbf` 允许客户端时钟慢 30 秒 |

- 有效期默认 `jwt.access_ttl`（24h），由 REST 签发时可覆盖。
- **不放 `device_id`**：设备信息由 AUTH 帧上传，token 不绑定设备，换设备无需重新登录；
  同类端数量限制由网关按 D8 策略执行。
- 校验失败统一关闭 4001：`exp` 过期返回 11002，其余（签名、kid、iss、字段缺失）返回 11001。

**密钥轮换**（不重启、不踢人）：

1. 生成新密钥对，`jwt.private_key` / `jwt.public_key` 指向新密钥；
2. 旧公钥加入 `jwt.public_keys`；
3. 新 token 用新 `kid` 签发，旧 token 按 `kid` 用旧公钥验签，继续有效；
4. 等 `≥ access_ttl` 后，旧 token 全部过期，从 `jwt.public_keys` 移除旧公钥。

同一时刻可以保留多把旧公钥，支持连续多次轮换。

---

## 8. 主要数据结构

只列字段，完整定义以 `api/proto/im/v1/*.proto` 为准。时间字段一律为毫秒时间戳（int64）。

### 8.1 连接

**AuthReq**

| 字段 | 类型 | 说明 |
|---|---|---|
| token | string | 业务服务器通过 REST 接口签发的 JWT |
| device_id | string | SDK 首次安装生成的 UUID，持久保存 |
| platform | enum | 1=iOS 2=Android 3=iPadOS 4=Windows 5=macOS 6=Linux 7=Web |
| device_name | string | 例如「iPhone 15」，用于被踢通知中显示 |
| app_version / sdk_version | string | |
| proto_version | uint32 | 当前为 1 |

**AuthResp**

| 字段 | 类型 | 说明 |
|---|---|---|
| uid | string | |
| server_time | int64 | 用于客户端校准时间 |
| heartbeat_sec | uint32 | 心跳间隔 |
| user_seq | uint64 | 当前最大用户事件 seq |
| config | `ClientConfig` | 客户端需要知道的配置：撤回时限、编辑时限、文本最大长度、各会话类型的 `full_push_threshold` 等 |

**KickNotify**：`reason`（同关闭码）、`by_platform`、`by_device_name`、`at`。

### 8.2 消息

**Message**

| 字段 | 类型 | 说明 |
|---|---|---|
| cid | string | 会话 ID |
| seq | uint64 | 会话内序号（channel_seq），会话内唯一、连续 |
| msg_id | uint64 | 全局唯一 ID（Snowflake） |
| client_msg_id | string | 客户端生成（UUID v7），幂等键 |
| sender_uid | string | |
| type | uint32 | 消息类型，见下表 |
| content | bytes | 对应类型的 protobuf，见下表 |
| status | enum | 1=正常 2=已撤回 3=已删除（撤回和删除后 content 为空） |
| version | uint32 | 编辑次数，0 表示未编辑 |
| edited_at | int64 | |
| msg_index | uint64 | 该消息的未读计数值 = 发送时的 `channels.msg_count` |
| created_at | int64 | 服务端时间 |

**消息类型与内容**

| type | 名称 | 内容字段 | 可编辑 |
|---|---|---|---|
| 1 | 文本 | `text`（≤ 5000 字符，可配置） | ✓ |
| 2 | 图片 | `url, thumb_url, width, height, size, format` | ✗ |
| 3 | 语音 | `url, duration_ms, size, format` | ✗ |
| 4 | 视频 | `url, cover_url, duration_ms, width, height, size` | ✗ |
| 5 | 文件 | `url, name, size, mime` | ✗ |
| 6 | 命令消息 | `text`（≤ 500 字符）, `data`（bytes，业务扩展，SDK 只透传） | ✗ |
| 100 | 自定义 | `custom_type`（业务自定义的子类型字符串）, `data`（bytes，SDK 只透传） | ✓（可配置） |
| 1000 | 系统通知 | `title, text, data`（只能由 admin 或 REST 发送） | ✗ |

服务端按 `type` 解码对应 Content，并执行以下字段校验：
- `content` 为 1～64KiB；文本按 Unicode 字符数限制，命令消息的 `text` 和 `data` 至少一个非空。
- 媒体与文件 URL 必须是有效的 HTTP(S) URL，最长 2048 字节；`thumb_url`、`cover_url` 可空，非空时执行相同校验。
- 图片/视频的宽高、语音/视频的 `duration_ms`、图片/语音/视频/文件的 `size` 必须大于 0；图片和语音的 `format` 必填。
- 文件名最长 255 字符，不能为空白或包含控制字符、路径分隔符；MIME 必须符合标准格式且最长 128 字节。
- `custom_type` 必填，最长 64 字符且不能含控制字符；`data`、`extra` 为业务扩展，服务端原样透传。

`EDIT_MSG` 仅允许消息作者编辑状态正常的文本消息；自定义消息由 `gateway.client.custom_edit_enabled` 控制（默认关闭）。编辑时限由 `gateway.client.edit_window_sec` 控制（默认 900 秒，0 表示禁止编辑），到达边界时刻仍可编辑。事务内锁消息并重复校验后递增 `version`、写入 `edited_at`，再分配新频道 seq 写入 `message.edited`；该事件不改变 `msg_count`、未读数或 `last_msg_seq`，在线成员实时接收，离线成员通过 301 恢复。

`RECALL_MSG` 允许消息作者在 `gateway.client.recall_window_sec`（默认 120 秒，0 表示禁止本人撤回）内撤回；群主和群管理员（role 2/3）不受作者与时限限制。事务内锁消息并重复校验后将 `status` 置为 2、`content` 置空，再分配新频道 seq 写入 `message.recalled`。ACK 的 `seq` 是撤回事件的新 seq，载荷中的 `seq` 才是目标消息；撤回不改变未读统计，重复撤回返回 20007。

`DELETE_MSG(scope=ALL)` 在当前 WS 权限模型中仅群主和群管理员可调用。目标 seq 去重并按升序写入响应和单个 `message.deleted` 事件；正常与已撤回消息均可删除，全部目标在一个事务内锁行复核并更新为 `status=3/content=NULL`，任一失败整批回滚。未读统计不变，在线成员实时接收，离线成员通过 301 恢复。全局 admin（JWT `role=admin`）不受成员身份与群角色限制，权限声明由网关在 AUTH 验签后通过 `UplinkFrame.role` 传给 Logic，客户端不能直接伪造。

`DELETE_MSG(scope=SELF，含默认 UNSPECIFIED)` 只写入操作人的 `user_hidden_messages`，不改变全局消息状态或内容，也不占用频道 seq。事务按排序后的 seq 验证消息存在并用 `INSERT IGNORE` 写入新隐藏项，再分配一个本人 `user_seq` 写入 `message.hidden{cid, repeated seq}`；重复项不产生事件，部分重复批次只包含新增项，失败整批回滚。事件通过 `im.user.events` 和本人全部在线设备下发，其他成员不可见。301 仍返回完整连续频道事件流，隐藏状态由客户端结合 205 应用；304 历史查询过滤隐藏消息。

`CLEAR_HISTORY` 在一个事务内锁定本人会话关系，以当时 `channels.max_seq` 推进 `clear_seq`，同时设置 `read_seq=max_seq`、`read_msg_index=msg_count`，将未读数清零并写入 `conversation.cleared`。没有新频道事件的重复清空保持幂等，不消耗 `user_seq`；新消息或编辑等非消息事件后可再次推进。301/302 使用 `start_seq=max(min_seq,joined_seq,clear_seq+1)`；304 同时过滤 `seq<=clear_seq` 与 `user_hidden_messages`，BEFORE 返回降序、AFTER 返回升序，anchor=0 表示最新一页。

所有内容都带 `extra`（bytes），业务扩展用，SDK 只透传。客户端遇到不认识的 type，显示「当前版本不支持此消息」，不能丢弃，也不能崩溃。

群内的成员变化、改名等提示（「A 邀请 B 加入群聊」）**不是消息**，由客户端根据会话事件 110~122 生成，不计入未读。

### 8.3 会话

**Conversation**（302、303 返回）

| 字段 | 类型 | 说明 |
|---|---|---|
| cid | string | |
| type | enum | 1=单聊 2=群聊 4=系统通知（3 预留：聊天室） |
| name / avatar | string | 群聊为群资料；单聊为空，客户端用对方的用户资料展示 |
| peer_uid | string | 单聊对方 uid |
| status | enum | 1=正常 2=已解散 |
| owner_uid / member_count / mute_all / invite_mode / notice | | 群聊字段 |
| max_seq | uint64 | 会话当前最大 seq |
| start_seq | uint64 | **本人可见的最小 seq** = max(保留期清理后的 min_seq, 入群时的 joined_seq, clear_seq + 1) |
| msg_count | uint64 | 消息累计数 |
| read_seq / read_msg_index | uint64 | 本人已读位置 |
| unread_count | uint32 | = msg_count − read_msg_index（服务端计算后返回，方便使用） |
| peer_read_seq | uint64 | 单聊：对方已读到的 seq |
| clear_seq | uint64 | |
| pinned / pinned_at / muted | | 本人的会话设置 |
| my_role / my_muted_until | | 本人在群里的角色和禁言到期时间 |
| last_msg | `Message` | 最后一条消息（seq 小于 start_seq 时为空） |
| last_msg_at | int64 | 用于排序 |
| extra | bytes | 群扩展字段 |

### 8.4 群组

**CreateConversationReq**：`peer_uid`

**GroupInfo**：`cid, name, avatar, notice, owner_uid, member_count, max_members, mute_all, invite_mode(1=所有成员 2=仅群主和群管理员), status, extra, created_at`

**GroupMember**：`uid, role(1=成员 2=群管理员 3=群主), muted_until, inviter_uid, joined_at`

### 8.5 用户

**User**：`uid, nickname, avatar, extra, updated_at`（对外只返回公开资料）

### 8.6 同步请求与响应

| 结构 | 字段 |
|---|---|
| `SyncUserEventsReq` | `since_seq`（不含）, `limit`（≤ 500） |
| `SyncUserEventsResp` | `events[]`, `max_seq`, `has_more`, `truncated`（判定条件 `min_seq > since_seq + 1`）, `min_seq` |
| `SyncChannelEventsReq` | `cid`, `after_seq`（不含）, `limit`（≤ 500） |
| `SyncChannelEventsResp` | `events[]`, `max_seq`, `has_more`, `truncated`（判定条件 `start_seq > after_seq + 1`）, `start_seq` |
| `SyncConversationsReq` | `since_ts`（0=全量）, `cursor`, `limit`（≤ 200） |
| `SyncConversationsResp` | `conversations[]`, `next_cursor`, `sync_ts`（下次增量同步时作为 since_ts） |
| `GetMessagesReq` | `cid`, `anchor_seq`, `direction`（BEFORE / AFTER）, `limit`（≤ 100） |
| `GetMessagesResp` | `messages[]`, `has_more`, `start_seq` |
| `SendMsgResp` | `cid`, `seq`, `msg_id`, `created_at`, `client_msg_id`（回显，便于客户端匹配） |
| `GetReadReceiptReq` | `cid`, `seq` |
| `GetReadReceiptResp` | `read_count`, `unread_count`, `read_uids[]`（超过配置阈值时为空，只返回人数） |

---

## 9. 同步规则（客户端必须遵守）

1. **事件按 `(cid, channel_seq)` 或 `user_seq` 幂等应用**：已经应用过的 seq 直接丢弃。实时推送和同步结果谁先到都没关系。
2. **seq 连续，无跳号**：channel_seq 和 user_seq 由数据库事务分配，严格连续。收到的 seq 大于「本地已连续应用的 seq + 1」时，就是空洞，用 `SYNC_CHANNEL_EVENTS`（301）/ `SYNC_USER_EVENTS`（300）补齐。**本地游标初始值必须对齐可见起点**：新会话 `synced_seq = start_seq − 1`，否则首条事件会被误判为空洞。
3. **truncated**：服务端判定条件是 `min_seq > since_seq + 1`（用户事件）或 `start_seq > after_seq + 1`（会话事件）。**不能用 `min_seq > since_seq`**，否则新用户（since_seq=0、min_seq=1）会被误判为截断。触发时返回 `truncated=true`。这时：
   - 用户事件被截断 → 全量重新拉取会话（302，since_ts=0）
   - 会话事件被截断 → 从 `start_seq` 开始，不再把之前的区间当作空洞
4. **大空洞**：单个会话的空洞超过 200 条时，不补中间部分，用 304 拉取最新一页，并在本地记录「此处有更早的消息」。用户向上翻时再按需加载。
5. **会话增量**：302 使用服务端返回的 `sync_ts`，服务端内部会多回看 5 分钟，所以可能返回重复的会话，客户端覆盖更新即可。
6. **恢复顺序**：鉴权 → 300 → 302 → 301（当前打开的会话优先，其余按会话列表顺序，最多同时 5 个请求）。

---

## 10. 默认限流

| 维度 | 默认值 | 超出时 |
|---|---|---|
| 单连接所有帧 | 50 帧/秒 | 10003；持续超出则断开 |
| 单用户发送消息 | 20 条/秒（`logic.rate_limit.send_per_second`，burst 默认 20，热更新，0 关闭） | 10003（全局 admin 角色豁免） |
| 单网关新握手 | 按压测结果配置（初定 2000/秒） | 关闭码 4010 |
| 同步类请求 | 单连接 10 个并发 | 10006 |

全部可以在配置文件中调整。

---

## 11. 服务端 REST API（供业务服务器调用）

- 地址前缀：`https://{host}/api/v1`
- 鉴权（业务方管理接口）：请求头 `X-API-Key`、`X-Timestamp`（Unix 秒）、`X-Signature`、可选 `X-Nonce`；`X-Signature = hex(HMAC-SHA256(secret, method + "\n" + requestURI(含 query) + "\n" + timestamp + "\n" + nonce + "\n" + hex(SHA256(body))))`；时间戳偏差超过 5 分钟拒绝，nonce 在窗口内防重放；按 API Key 令牌桶限流返回 429/10003。
- 文件上传/下载接口（`/api/v1/files/*`）额外支持终端用户 `Authorization: Bearer <用户JWT>`，限流按 uid 隔离。
- 响应：`{"code": 0, "msg": "", "data": {...}}`，错误码与 §7 相同

**HTTP 状态码**：响应体里的 `code` 才是权威错误码；HTTP 状态码只用于网关、监控和通用 HTTP 客户端库的粗分类，**调用方不要按状态码判断具体错误**。

| HTTP | 对应错误码 |
|---|---|
| 200 | 0 |
| 400 | 10002、10005、20002、30004、30008、30010 |
| 401 | 11001、11002、11005 |
| 403 | 11003、20005、30002、30005、30006、30007、30009、60001 |
| 404 | 20001、30001、30011 |
| 409 | 11004、20003、20004、20006、30003 |
| 410 | 20007（消息已撤回或已删除） |
| 422 | 50001 |
| 429 | 10003、11006 |
| 500 | 10001 及其他未列出的码 |
| 503 | 10006 |
| 504 | 10004 |

### 11.1 接口清单

以下路径均挂载在 `/api/v1` 前缀下（完整机器可读定义见服务端 `/openapi.json`，P12-1/P12-2/P12-4 已实现）：

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/tokens` | 签发用户 token（body: uid, role=user/admin, ttl_sec；用户未建档时自动建档） |
| POST | `/users` | 批量导入或更新用户（body: users，单次 1–100） |
| GET | `/users/{uid}` | 查询用户资料、status 与 token_version |
| PUT | `/users/{uid}` | 更新用户资料（nickname/avatar/extra） |
| POST | `/users/{uid}/status` | 设置用户状态（status: 1 正常 / 2 禁用） |
| POST | `/users/{uid}/revoke-tokens` | 使所有旧 token 失效（token_version + 1） |
| POST | `/messages` | 代发消息（from_uid + cid 或 to_uid，text 或 content base64，支持 MSG_SYSTEM 系统通知） |
| GET | `/conversations?uid=` | 增量查询指定用户的会话列表 |
| GET | `/conversations/{cid}` | 查询单个会话摘要，供业务服务器对账 |
| GET | `/conversations/{cid}/messages` | 查询会话消息（anchor_seq/direction/limit） |
| POST | `/conversations` | 创建会话（type=single 或 group），幂等。见 [conversation.md](conversation.md) |
| POST | `/groups` | 建群（owner_uid、member_uids 等） |
| GET | `/groups/{cid}` | 查询群详情 |
| POST | `/groups/{cid}/members` | 管理群成员（action=add/remove） |
| GET | `/groups/{cid}/members` | 分页查询群成员 |
| POST | `/files/uploads` | 申请预签名上传（单 PUT 或 S3 分片） |
| POST | `/files/parts` | 断点续传：返回已上传分片与缺失分片 URL |
| POST | `/files/complete` | 合并分片并生成图片缩略图，返回下载地址 |
| POST | `/files/abort` | 中止未完成的分片上传 |
| GET | `/files/download?key=` | 长期有效下载地址（302 跳转最新预签名 GET） |

### 11.2 Webhook（IM → 业务服务器）

服务端推送给业务服务器，带签名，失败指数退避重试。事件列表：
`message.new`、`message.recalled`、`message.deleted`、`group.created`、`group.dismissed`、`member.added`、`member.removed`。可以在配置中按事件订阅。


---

## 12. 版本兼容

1. proto 只追加字段，不删除、不修改编号（CI 中由 `buf breaking` 检查）。
2. 新增命令或事件时，老客户端收到不认识的事件类型直接忽略，收到不认识的消息类型显示占位。
3. 不兼容的改动才提升 `proto_version`。服务端至少同时支持当前版本和上一个版本。
4. 新增错误码时，老客户端按「未知错误」处理。
