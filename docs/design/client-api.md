# 客户端 API

> 版本：v0.4（与 [PLAN.md](../PLAN.md) v0.4 对应）
> 相关文档：[protocol.md](protocol.md) · [database.md](database.md) · [conversation.md](conversation.md)（会话创建） · [offline-recovery.md](offline-recovery.md)
>
> **三端 API 完全同名同签名**：Go Core（gomobile 导出）、Swift 封装、Kotlin 封装、Flutter Dart API。本文档以 Go Core 导出接口为基准，原生封装层只做语言习惯的适配（async/await、Flow 等）。

---

## 1. 基础概念

### 1.1 回调模型

- 所有请求方法接受 `req`（请求结构体）+ `Callback`
- `Callback.OnSuccess(data []byte)`：成功，`data` 为响应 protobuf
- `Callback.OnError(code int, msg string)`：失败，`code` 为 §1.4 的错误码

### 1.2 Listener（事件推送）

```go
type Listener interface {
    OnConnectionState(state ConnectionState, reason string)
    OnEvent(eventType int, payload []byte)   // payload 为 Event protobuf
}
```

`OnEvent` 在 **Go 线程**上调用，原生封装层必须切回主线程再通知 UI。

### 1.3 生命周期

```
NewClient(config, dataDir)
  ↓ 创建实例（不做网络操作）
SetListener / SetTokenProvider
  ↓
Login(uid, cb)                    ← 开始连接
  ├─ Authenticated                ← 连接 + 鉴权成功
  ├─ Syncing                      ← 正在拉取离线数据
  └─ Connected                    ← 全部完成，可以正常使用
  ↓
Logout(cb)                        ← 主动断开并清除本地数据
  ↓
Closed
```

### 1.4 错误码

| 码 | 含义 |
|---|---|
| 0 | 成功 |
| 1xxx | SDK 本地错误（见下表） |
| 10xxx+ | 服务端错误码，见 [protocol.md](protocol.md) §7 |

| 本地码 | 含义 |
|---|---|
| 1001 | 网络不可用 |
| 1002 | 连接超时 |
| 1003 | 鉴权失败（token 无效且无法刷新） |
| 1004 | 服务不可用 |
| 1005 | 本地数据库错误 |
| 1006 | 请求被取消 |
| 1007 | 参数错误 |

---

## 2. Go Core 导出 API

### 2.1 初始化与登录

```go
// 创建客户端实例
func NewClient(config ClientConfig, dataDir string) (*Client, error)

type ClientConfig struct {
    AppID         string   // 应用标识
    WSURLs        []string // WebSocket 接入地址列表
    HeartbeatSec  int      // 心跳间隔（服务端 AUTH 响应会覆盖）
    LogLevel      int      // 0=Debug 1=Info 2=Warn 3=Error
}
// 日志默认写入 {dataDir}/logs/，按天滚动，保留最近 7 天

// 设置监听器（连接状态 + 事件）
func (c *Client) SetListener(listener Listener)

// 设置 token 提供者（SDK 在 token 过期时调用）
type TokenProvider interface {
    FetchToken(uid string) (token string, err error)
}
func (c *Client) SetTokenProvider(provider TokenProvider)

// 登录（异步，Callback 回调）
func (c *Client) Login(uid string, callback Callback)

// 登出（清除本地数据，关闭连接）
func (c *Client) Logout(callback Callback)

// 连接状态查询
type ConnectionState int
const (
    StateIdle ConnectionState = iota
    StateConnecting
    StateAuthenticating
    StateSyncing
    StateConnected
    StateReconnecting
    StateWaitingNetwork
    StateKicked
    StateBanned
    StateTokenExpired
    StateFatal
    StateClosed
)
func (c *Client) GetConnectionState() ConnectionState

// 前后台切换（由原生层调用）
func (c *Client) SetAppState(foreground bool)

// 网络状态变化（由原生层调用）
func (c *Client) SetNetworkState(available bool, networkType string)
```

### 2.2 消息操作

```go
// 发送消息（同一会话内串行，保证顺序；无连接时立即失败，不排队）
func (c *Client) SendMessage(req SendMessageReq, callback Callback) (clientMsgID string, err error)

type SendMessageReq struct {
    CID         string
    Type        int      // 1=文本 2=图片 3=语音 4=视频 5=文件 6=命令消息 100=自定义
    Text        string   // type=1、6 时使用
    Attachment  *Attachment // type=2~5 时使用（图片、语音、视频、文件）
    CustomType  string      // type=100 时使用
    CustomData  []byte      // type=100 时使用
    Extra       []byte      // 业务扩展字段（SDK 只透传）
}

// 编辑消息（仅本人，时限内）
func (c *Client) EditMessage(req EditMessageReq, callback Callback)

// 撤回消息
func (c *Client) RecallMessage(req RecallMessageReq, callback Callback)

// 删除消息
// scope: "self" = 仅自己删除（默认）；"all" = 对所有人删除（需要 admin 权限）
func (c *Client) DeleteMessage(req DeleteMessageReq, callback Callback)

// 清空会话历史记录（只清空自己的视图）
func (c *Client) ClearHistory(cid string, callback Callback)
```

### 2.3 会话列表与消息查询

```go
// 会话列表（增量分页，since_ts=0 表示全量）
func (c *Client) GetConversations(req SyncConversationsReq, callback Callback)

type SyncConversationsReq struct {
    SinceTs int64  // 0 = 全量；否则为上次返回的 sync_ts
    Cursor  string // 空 = 第一页
    Limit   int    // ≤ 200
}

// 单个会话详情
func (c *Client) GetConversation(cid string, callback Callback)

// 从本地数据库获取会话内消息
// 只返回已同步到本机的数据，不自动向服务端拉取
func (c *Client) GetMessagesLocal(req GetMessagesReq, callback Callback)

// 从服务端拉取会话内消息（历史漫游、补大空洞）
// 拉取成功后自动写入本地数据库并返回
func (c *Client) GetMessagesRemote(req GetMessagesReq, callback Callback)

type GetMessagesReq struct {
    CID        string
    AnchorSeq  uint64 // 分页锚点：0 = 最新一页
    Direction  string // "BEFORE" = 取比 anchorSeq 早的消息；"AFTER" = 取比 anchorSeq 晚的消息
    Limit      int    // ≤ 100
}

// 标记已读（合并上报，1 秒内多次调用只写一次服务端）
func (c *Client) MarkRead(cid string, seq uint64)

// 标记会话未读数清零（不影响服务端，只更新本地）
func (c *Client) MarkConversationReadLocally(cid string)

// 群聊中查询某条消息的已读情况（GET_READ_RECEIPT, cmd 305）
func (c *Client) GetReadReceipt(cid string, seq uint64, callback Callback)
// 返回 {read_count, unread_count, read_uids[]}；群成员超过配置阈值时 read_uids 为空，只返回人数
```

### 2.4 会话创建（参考 Stream 的 channel.create）

```go
// 创建单聊会话（聊天前必须先创建，见 conversation.md）
// 幂等：同一对用户的重复创建返回已有会话
// 错误：30010 不能对自己创建、30011 用户不存在
func (c *Client) CreateConversation(peerUID string, callback Callback)
```

### 2.5 会话设置

```go
// 置顶 / 取消置顶
func (c *Client) SetConversationPinned(cid string, pinned bool, callback Callback)

// 免打扰 / 取消免打扰
func (c *Client) SetConversationMuted(cid string, muted bool, callback Callback)
```

### 2.6 群组管理

```go
// 创建群聊
func (c *Client) CreateGroup(req CreateGroupReq, callback Callback)

type CreateGroupReq struct {
    Name       string
    Avatar     string
    Notice     string   // 群公告
    MemberUIDs []string // 初始成员（创建者自动为群主）
    Extra      []byte
}

// 修改群资料（名称、头像、公告、扩展字段）
func (c *Client) UpdateGroup(req UpdateGroupReq, callback Callback)

// 解散群（群主）
func (c *Client) DismissGroup(cid string, callback Callback)

// 转让群主
func (c *Client) TransferGroup(cid string, newOwnerUID string, callback Callback)

// 邀请成员（按 invite_mode 校验权限）
func (c *Client) AddMembers(cid string, uids []string, callback Callback)

// 移除成员（群主、群管理员，管理员只能移除普通成员）
func (c *Client) RemoveMembers(cid string, uids []string, callback Callback)

// 退出群聊
func (c *Client) QuitGroup(cid string, callback Callback)

// 设置 / 取消群管理员
func (c *Client) SetMemberRole(cid string, uid string, role int, callback Callback)
// role: 1=普通成员 2=群管理员

// 禁言群成员（群主、群管理员；durationSec=0 表示解除禁言）
func (c *Client) MuteMember(cid string, uid string, durationSec int64, callback Callback)

// 全员禁言开关（群主、群管理员）
func (c *Client) MuteAll(cid string, muteAll bool, callback Callback)

// 获取群信息
func (c *Client) GetGroup(cid string, callback Callback)

// 获取群成员（全量分页，之后靠事件增量更新）
func (c *Client) GetMembers(cid string, cursor string, limit int, callback Callback)
```

在 Go Core 的 gomobile 导出层（`sdk/core/api`）中，以上方法统一为 `Method(reqPB []byte, callback Callback)`，请求与响应类型对应上表 protobuf；`CreateGroup` 在 `create_req_id` 为空时自动生成 UUID v7。群查询同时更新本地成员缓存：`GetGroup` 只推进 `member_version`；`GetMembers` 从空游标开始的分页在最后一页执行整批替换，并通过 SQLite 事务内的版本守卫避免覆盖较新的成员事件。群事件（110/111/112/113、120/121/122）同步维护会话资料、群主角色、member_count、成员缓存和版本号；角色/禁言/移除事件幂等应用。

### 2.7 用户与设置

```go
// 批量获取用户公开资料
func (c *Client) GetUsers(uids []string, callback Callback)

// 修改自己的资料（昵称、头像、扩展字段）
func (c *Client) UpdateProfile(req UpdateProfileReq, callback Callback)

// 上报推送 token（由原生层获取后调用；传空字符串表示取消推送）
func (c *Client) SetPushToken(token string, provider string, callback Callback)

// 获取文件上传预签名 URL
func (c *Client) GetUploadURL(req GetUploadURLRequest, callback Callback)

type GetUploadURLRequest struct {
    FileName    string
    FileSize    int64
    MimeType    string
    MessageType int // 2=图片 3=语音 4=视频 5=文件
}
```

### 2.8 本地搜索

```go
// 本地全文搜索（只搜索已同步到本机的消息）
func (c *Client) SearchLocal(req SearchLocalReq, callback Callback)

type SearchLocalReq struct {
    Keyword  string
    CID      string // 空 = 全部会话
    Sender   string // 空 = 全部发送者
    MsgType  int    // 0 = 全部类型
    Before   int64  // 0 = 不限时间
    After    int64  // 0 = 不限时间
    Limit    int    // ≤ 50
}
```

### 2.9 自定义信令（预留）

```go
// 透传给目标在线用户（不存储、不保证送达）
// 用于音视频信令等场景
func (c *Client) SendCustomSignal(req CustomSignalReq, callback Callback)

type CustomSignalReq struct {
    TargetUID string
    CID       string // 关联的会话（可为空）
    Payload   []byte // 业务自定义内容
}
```

---

## 3. 事件结构

所有事件通过 `Listener.OnEvent(eventType int, payload []byte)` 推送，`payload` 为 `Event` protobuf。事件类型码见 [protocol.md](protocol.md) §5.2。

| 事件码 | 名称 | 客户端处理 |
|---|---|---|
| 101 | message.new | 插入本地消息表，更新会话列表的 last_msg 和未读数；如果当前正打开该会话则自动已读 |
| 102 | message.edited | 更新本地消息的 content、version、edited_at |
| 103 | message.recalled | 更新本地消息的 status=2、清空 content；时间线保留撤回占位 |
| 104 | message.deleted | 更新本地消息的 status=3、清空 content，并从时间线移除 |
| 201 | conversation.read | 更新本人该会话的 read_seq（自己其他端已读，本端未读数清零） |
| 202 | conversation.settings | 更新置顶、免打扰 |
| 203 | conversation.cleared | 清空该会话的本地消息，更新 clear_seq |
| 204 | conversation.left | 标记会话已退出（被移除或主动退群），不再出现在会话列表 |
| 205 | message.hidden | 本地隐藏这些消息（仅自己删除） |
| 110 | channel.created | 建群成功：写入本地会话和成员，显示在会话列表 |
| 111 | channel.updated | 更新群名称、头像、公告、扩展字段、邀请方式、全员禁言 |
| 112 | channel.owner_transferred | 更新群主 uid，本地 my_role 按新群主调整 |
| 113 | channel.dismissed | 标记会话「已解散」，禁止发送，保留历史供查看 |
| 120 | member.added | 更新本地成员列表；若包含自己，创建/恢复会话 |
| 121 | member.removed | 更新本地成员列表；若包含自己，标记会话已退出（同事件 204） |
| 122 | member.updated | 更新成员角色、禁言到期；若为自己，更新 my_role/my_muted_until |
| 230 | user.profile_updated | 更新本人资料 |

导出方法在服务端 ACK 后先更新本机 SQLite 再回调：编辑同步 content/version/edited_at 和搜索索引，撤回/删除同步 status，SELF（含默认 `DELETE_SCOPE_UNSPECIFIED`）设置 hidden，CLEAR_HISTORY 推进 clear_seq。事件重放保持幂等。UI 时间线过滤 status=3、hidden 和 clear_seq 之前的历史；status=2 保留撤回占位，编辑消息可依据 version/edited_at 显示「已编辑」。
| 301 | peer.read | 单聊：对方已读，更新 peer_read_seq（UI 显示「已读」） |
| 302 | channel.notify | 大群：有新消息，SDK 自动用 SYNC_CHANNEL_EVENTS (301) 拉取，不通知 UI |
| 303 | custom.signal | 透传给业务层 |

---

## 4. 连接状态与恢复流程

```
Connected ──网络中断──► Reconnecting（指数退避：1s, 2s, 4s... 最大 60s）
    │                        │
    │◄──网络恢复──────────────┘
    │
    │── 服务端踢人（4002）──► Kicked（不重连，通知上层）
    │── 账号禁用（4003）──► Banned（不重连）
    │── token 过期且无法刷新 ──► TokenExpired（通知上层重新登录）
    │
    └─► 恢复流程（自动）：
        ① 重新连接 + 鉴权
        ② SYNC_USER_EVENTS（拉取离线期间的用户事件）
        ③ SYNC_CONVERSATIONS（会话增量）
        ④ SYNC_CHANNEL_EVENTS（当前打开的会话优先）
        ⑤ 触发 Listener.OnEvent(0, "connection.recovered")
```

**连接状态枚举**：

| 状态 | UI 建议展示 |
|---|---|
| StateConnected | 正常，无提示 |
| StateConnecting / StateReconnecting（< 3 秒） | 不提示 |
| StateConnecting / StateReconnecting（≥ 3 秒） | 「连接中...」 |
| StateSyncing | 「同步消息中...」（可选） |
| StateWaitingNetwork | 「网络不可用，请检查网络设置」 |
| StateKicked | 「你的账号已在其他设备登录」（按踢人原因展示） |
| StateBanned | 「账号已被限制使用」 |
| StateTokenExpired | 「登录已过期，请重新登录」 |

---

## 5. 三端封装层适配

| 平台 | 异步风格 | 事件流 | 线程 |
|---|---|---|---|
| **Swift（iOS）** | `async/await` 挂起函数 | `AsyncStream<ClientEvent>` | 回调切回主线程 |
| **Kotlin（Android）** | 挂起函数 | `Flow<ClientEvent>`（callbackFlow） | 回调切到 `Dispatchers.Main` |
| **Flutter（Dart）** | `Future` | `Stream<ClientEvent>`（EventChannel） | UI 线程 |

### Swift 示例

```swift
let client = try IMClient(config: config, dataDir: dir)
client.setListener(self)
try await client.login(uid: "u1001")

let req = SendMessageReq(cid: "s:u1001:u1002", type: 1, text: "你好")
let resp = try await client.sendMessage(req)
```

### Kotlin 示例

```kotlin
val client = IMClient(config, dir)
client.setListener(listener)
client.login("u1001").await()

val req = SendMessageReq(cid = "s:u1001:u1002", type = 1, text = "你好")
val resp = client.sendMessage(req).await()
```

### Flutter 示例

```dart
final client = IMClient(config, dir);
client.setListener(listener);
await client.login("u1001");

final req = SendMessageReq(cid: "s:u1001:u1002", type: 1, text: "你好");
final resp = await client.sendMessage(req);
```

---

## 6. 错误处理约定

| 场景 | SDK 行为 |
|---|---|
| 网络错误（本地码 1001/1002） | 自动重试（连接恢复后）；如果请求已发出但未收到响应，SDK 自动重发（幂等键保证不重复） |
| 服务端返回 10006（服务繁忙） | 指数退避重试，最多 3 次 |
| 服务端返回业务错误（如 30001 会话不存在、30002 不是成员） | 不重试，直接回调 OnError（透传业务错误码），并把本地消息 `send_status` 标记为失败 2；30001 时回调 `code=30001` 且文案明确包含「请先创建会话（调用 CreateConversation）」引导（Go 层可用 `errors.Is(err, sender.ErrConversationNotFound)` 判断，原生层判断 `code == 30001`），不隐式自动建群/建单聊，也不自动重发。调用 `CreateConversation`（cmd 501）创建会话成功并写入本地后，由用户或 UI 用**同一 `client_msg_id`** 重发即可幂等成功（P7-12 已端到端验证首条失败不占 seq） |
| 发送消息时连接断开（无连接） | 不排队、不落发件箱，立即回调 `OnError(1001, "网络不可用")`，消息标记为发送失败，由 UI 提示用户重试 |
| 请求已发出但连接中断 | 结果未知：SDK 标为「发送中」，重连后**不自动重发**，由调用方决定是否用同一 `client_msg_id` 重试（服务端幂等，不会重复） |
| 请求超时（10 秒无响应） | 本地码 1002；可重试的请求自动重试 |

---

## 7. 文件上传与自动附件消息（P12-5）

- `SDKConfig.api_url` 配置 REST API 根地址（如 `https://im-api.example.com`）；`UploadFileWithBaseURL` / `SendMessageWithAttachmentBaseURL` 也可临时覆盖。
- 鉴权：SDK 复用 `TokenProvider.FetchToken()` 获取**当前用户 JWT**，通过 `Authorization: Bearer <jwt>` 调用 `/api/v1/files/*`。**移动端/桌面端绝不持有业务方 HMAC 密钥**（管理端 API 仍只接受 API Key + HMAC）。
- `UploadFile(reqPB []byte, cb Callback) string`：参数为 `im.user.v1.UploadFileReq`（支持 `data` 内存字节或 `file_path` 本地路径），返回任务 ID，立即异步执行：
  - 小于服务端 `multipart_threshold` 走单 PUT 预签名直传；大文件自动走 S3 分片上传（分片大小以服务端 `part_size` 为准）。
  - 进度：通过 `SetUploadProgress` 注册 `UploadProgress` 接口，`OnUploadProgress(taskID, sent, total)` 回调，字节数单调不减。
  - 取消：`CancelUpload(taskID)` 取消 context，立即中止在途请求并尽力通知服务端 `AbortMultipart`。
  - 失败重试：`max_retries` 控制单个分片/请求重试次数（负数默认 2 次）；重试前调用 `/files/parts` 查询 S3 `ListParts`，若分片其实已上传成功则直接复用 ETag 避免重复传输，同时刷新可能过期的预签名 URL。
  - 完成后返回 `UploadFileResp`：`object_key`、长期有效的 `url`（`/api/v1/files/download?key=...` 302 跳转到最新预签名 GET，不会因预签名 1h 过期导致历史图片失效）、`thumb_url`、原图宽高及按 `message_type` 生成的 `image_content` / `file_content` / `voice_content` protobuf。
- `SendMessageWithAttachment(reqPB []byte, cb Callback) string`（`im.message.v1.SendWithAttachmentReq`）：先执行上述上传，再用上传结果构造 `ImageContent`/`FileContent`/`VoiceContent`/`VideoContent` 并走同一 `sender.Sender` 串行发送链路（上传阶段也可通过返回的 `client_msg_id` 调 `CancelUpload` 取消；一旦开始发送不再接受取消）。重试同一消息应传相同 `client_msg_id`，服务端幂等不会重复入库。
- 原生层下载带 `url` 的附件时：请求 `/files/download` 携带 `Authorization: Bearer` 跟随 302 跳转，但跳转到 S3/MinIO 预签名 URL 后必须移除 `Authorization` 头（S3 预签名禁止同时存在 query 签名与 Authorization header）。

补充（P7-12）：

- `Client.CreateConversation`：调用前先检查已登录连接，未登录时异步回调本地错误码 `1001`（不 panic）；请求非法 protobuf 回调 `1007`；服务端业务错误（如自聊 `30010`）透传原业务错误码，网络/断连回调 `1001`，数据库落本地失败回调 `1005`。成功返回服务端 `Conversation` 并先 `SaveConversation` 写入本地 SQLite 再回调。
- `api.CodeConvNotFound = 30001` 常量可直接用于原生/导出层错误码比较。
