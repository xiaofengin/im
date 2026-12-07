# 好友关系集成方案

> 版本：v0.4（与 [PLAN.md](../PLAN.md) v0.4 对应）
> 相关文档：[protocol.md](protocol.md) · [database.md](database.md) · [client-api.md](client-api.md) · [offline-recovery.md](offline-recovery.md)
>
> **IM 不实现好友系统**：好友关系、好友申请、黑名单全部由业务服务器管理。IM 只提供两个集成点：
> ① 首次发消息时回调业务服务器判断是否允许建立会话；② 业务服务器删除好友后，IM 拦截后续发送。

---

## 1. 职责边界

| 能力 | 业务服务器 | IM |
|---|---|---|
| 好友关系存储 | ✅ `friends` 表 | ❌ 不存 |
| 好友申请、验证 | ✅ 完整流程 | ❌ 不参与 |
| 黑名单 | ✅ 业务侧记录 | ❌ 不存、不拦截 |
| 加好友界面的数据 | ✅ | ❌ IM 无此接口 |
| 用户资料 | ✅ 权威数据 | 缓存展示用 |
| 首次发消息判定 | ✅ 回调返回 allow / deny | 发起回调、按结果决定是否建会话 |
| 删除好友后拦截发送 | ✅ 删除成功后通知 IM | 记录 `friend_deleted`，拦截发送 |

**结论**：客户端的好友列表、好友申请、拉黑等界面全部直连业务服务器，不经过 IM SDK。

---

## 2. 首次发消息回调

### 2.1 触发条件

`SEND_MSG` 的目标单聊会话**不存在**（双方从未有过会话）时触发。这是双方第一次聊天，IM 不知道业务上是否允许。

### 2.2 流程

```
A 给 B 发消息，IM 中没有 cid = s:a:b 的会话
  │
  ▼
IM 回调业务服务器：POST {single_chat.callback_url}
  请求体：{from_uid, to_uid, cid, client_msg_id, msg_type, request_id}
  签名：X-Im-Signature = HMAC-SHA256(secret, timestamp + body)
  超时：5 秒
  │
  ├─ 返回 {"allow": true}
  │    → IM 创建 channels 行 + 双方 user_conversations（friend_deleted=0）
  │    → 正常发送，客户端收到 SendMsgResp（seq、msg_id）
  │
  └─ 返回 {"allow": false, "code": 40013, "msg": "不是好友"}
       → IM 不创建任何数据
       → 客户端收到 40013（或业务服务器指定的 code）
```

详细的报文格式、签名、失败策略见 [protocol.md](protocol.md) §11.3。

### 2.3 配置

| 配置 | 默认 | 说明 |
|---|---|---|
| `single_chat.callback_on_first_message` | `false`（业务模式建议开启） | 是否回调业务服务器；开启时必须同时配置 `callback_url` 和 `callback_secret`，否则启动失败 |
| `single_chat.callback_url` | — | 业务服务器接口地址 |
| `single_chat.callback_secret` | — | HMAC 签名密钥 |
| `single_chat.callback_timeout_ms` | 5000 | 超时时间 |
| `single_chat.callback_fail_open` | `false` | 超时或回调失败时是否放行。默认拒绝，避免在业务状态未知时产生会话 |
| `single_chat.callback_cache_sec` | 60 | 同一对用户的回调结果缓存时间（允许和拒绝都缓存），避免高频重试打爆业务服务器 |

### 2.4 并发场景

```
A 和 B 同时第一次给对方发消息，两个 SEND_MSG 并发到达
  → 两个请求都触发回调（缓存还没写入）
  → 两个都返回 allow
  → 创建会话时使用 INSERT ... ON DUPLICATE KEY UPDATE，只有一个真正插入
  → 两个消息都成功，seq 连续
```

`channels` 的主键是 cid，`user_conversations` 的主键是 (uid, cid)，重复创建会被唯一键吸收，不会产生两条会话。

---

## 3. 删除好友后的发送拦截

### 3.1 流程

```
业务服务器删除好友成功
  │
  ▼ POST /api/v1/conversations/{cid}/unfriend
IM：
  1. UPDATE user_conversations SET friend_deleted = 1, updated_at = ?
      WHERE cid = ? AND left_seq = 0;        -- 双方两行都置 1
  2. 下发用户事件 conversation.settings { cid, friend_deleted: true }
     给双方的所有在线设备
  3. 返回 200
  │
  ▼
此后任何一方发送消息：
  SEND_MSG → FriendDeletedCheck 查到 friend_deleted = 1
           → 返回 40012「好友关系已解除，无法发送消息」
           → 不写入任何数据
```

### 3.2 恢复好友关系

业务服务器重新确认好友后，调用 `POST /api/v1/conversations/{cid}/refriend`，把双方 `friend_deleted` 改回 0。之后恢复发送。

### 3.3 幂等与容错

| 情况 | 行为 |
|---|---|
| 会话不存在（从未聊过） | 返回 200，不做事（本来就没有会话可拦截） |
| 重复调用 unfriend / refriend | 幂等，返回 200 |
| 业务服务器删除好友失败但已通知 IM | 业务服务器应先完成自己的事务，再通知 IM；失败重试即可（幂等） |
| IM 通知失败 | 业务服务器需要重试队列；可用 `GET /conversations/{cid}` 查询当前状态对账 |

### 3.4 同步给客户端

`friend_deleted` 通过三条途径到达客户端：

1. **实时**：用户事件 202 `conversation.settings`，携带 `friend_deleted`
2. **同步**：`SYNC_CONVERSATIONS (302)` 返回的 `Conversation.friend_deleted`
3. **发送时**：收到 40012

客户端建议在该会话顶部提示「对方已不是你的好友」，并禁用输入框。

### 3.5 历史消息

`friend_deleted` 只拦截新的发送，**双方的会话历史、已读状态全部保留**。用户可以继续查看历史、向上翻页、本地搜索。会话仍然出现在会话列表中。

---

## 4. 与 IM 会话的关系

| 场景 | IM 行为 |
|---|---|
| 首次发消息，业务允许 | 创建会话，双方各一行 `user_conversations`，`friend_deleted=0` |
| 首次发消息，业务拒绝 | 不创建任何数据，返回 40013 |
| 已有会话，业务删好友 | `friend_deleted=1`，双方不能发，历史保留 |
| 已有会话，业务恢复好友 | `friend_deleted=0`，恢复发送 |
| 从未聊过，业务删好友（无会话） | 无操作（本来就没会话） |
| 业务预创建会话（如加好友后） | `POST /conversations` 幂等创建，`friend_deleted=0` |

---

## 5. 业务服务器需要实现的接口

| 接口 | 谁调 | 用途 |
|---|---|---|
| `POST {callback_url}` | IM → 业务 | 首次发消息判定，返回 `{allow, code?, msg?}` |
| `POST /api/v1/conversations/{cid}/unfriend` | 业务 → IM | 删除好友后标记拦截 |
| `POST /api/v1/conversations/{cid}/refriend` | 业务 → IM | 恢复好友后解除拦截 |
| `POST /api/v1/conversations` | 业务 → IM | 预创建单聊会话（可选） |

IM 侧的 REST 定义见 [protocol.md](protocol.md) §11.1，回调报文见 §11.3。

---

## 6. 错误码

| 码 | 含义 | 客户端提示 |
|---|---|---|
| 40012 | 好友关系已解除，无法发送消息 | 「对方已不是你的好友」 |
| 40013 | 业务服务器拒绝本次发送（首次发消息回调返回拒绝，或业务服务器指定的其他原因） | 使用服务端返回的 `msg`，或默认「发送失败」 |

> 40xxx 区段中 40001~40011 已废弃，编号保留不复用。

---

## 7. 客户端注意事项

1. 好友列表、好友申请、拉黑设置**直连业务服务器**，不通过 IM SDK。
2. 单聊会话的显示名、头像来自业务服务器的用户资料；IM 只缓存 `uid`。
3. 收到事件 202 且 `friend_deleted=true` 时，立即更新 UI（禁用输入框），不要等用户点击发送才发现。
4. 发送失败且错误码为 40012 时，不要把消息标记为「可重试」，重试也不会成功，除非业务侧恢复好友关系。
