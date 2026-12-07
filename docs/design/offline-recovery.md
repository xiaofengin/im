# 离线消息下发：用户从离线到在线的恢复逻辑

> 版本：v0.4（与 [PLAN.md](../PLAN.md) v0.4 对应）
> 前置阅读：[protocol.md](protocol.md)（命令与事件定义）· [database.md](database.md)（表结构与 seq 分配）· [client-api.md](client-api.md)（SDK 恢复流程）

---

## 1. 场景定义

「离线」指用户的**所有设备**都没有活跃的 WebSocket 连接。中间的任何时刻，只要有一台设备在线，就不算离线——那台在线设备已经实时收到了所有事件，其他设备上线时走多端同步（见 §7），不是离线恢复。

本文档描述的是：**用户所有设备都断开后，又重新建立第一条连接时，服务端如何把离线期间的消息和事件完整、有序、不重复地推给客户端。**

```
时间轴：

  T0          T1（断开）        T2（重连）       T3
  │───────────│─────────────────│────────────────│
  在线         离线期间            恢复中            恢复正常
              消息和事件           拉取 + 推送        实时推送
              持续写入服务端        补全本地数据
```

---

## 2. 服务端存储模型（为什么不会丢）

离线期间，**每个会话只存一份消息**，不区分在线还是离线用户。

```
离线期间发生的事件，按类型分别写入：

  消息（message.new）           → channel_events（PB，含完整 Message）
                               → messages（当前状态，供查询）

  消息操作（edited/recalled/    → channel_events（新 seq，不占 msg_count）
            deleted/member 等）

  用户事件（read/settings/      → user_events（PB）
            会话设置等）

  每条事件都带 channel_seq 或 user_seq，由 MySQL 事务分配，严格连续、不回退。
```

**关键设计**

| 设计 | 说明 |
|---|---|
| 事件表是事实来源 | `channel_events` 记录所有变化（包括撤回、编辑、删除），客户端按 seq 拉取后重放，最终状态一定正确 |
| `msg_count` 只增不减 | 只统计 `message.new` 事件。撤回和删除不占 msg_count，所以未读数不受消息操作影响 |
| 发送者已读自动推进 | 发送消息时，发送者的 `read_seq` 和 `read_msg_index` 同事务推进到这条消息。自己发的消息永远不会计入自己的未读 |
| seq 连续无跳号 | MySQL 行锁分配，不存在 Redis 跳号问题，客户端可以直接用「seq + 1」判断空洞 |

---

## 3. 服务端下发逻辑

用户重连后，服务端**不主动推送**离线消息，而是等客户端发起同步请求。这样设计的理由：

1. 服务端不知道客户端本地已经同步到了哪里，主动推送容易重复或遗漏
2. 客户端知道自己本地有什么、缺什么，由客户端主导拉取更精确
3. 同步请求可以分页、可以并发，不会因为一次性推送大量数据撑爆连接

### 3.1 三个同步命令

| 命令 | 作用 | 服务端处理 |
|---|---|---|
| `SYNC_USER_EVENTS (300)` | 拉取离线期间的用户事件 | 从 `user_events` 按 `uid + seq > since_seq` 查询，分页返回 |
| `SYNC_CONVERSATIONS (302)` | 增量拉取有变化的会话 | 关联查询 `user_conversations JOIN channels`，按 `updated_at` 过滤 |
| `SYNC_CHANNEL_EVENTS (301)` | 按会话拉取离线期间的会话事件 | 从 `channel_events` 按 `cid + seq > after_seq` 查询，分页返回 |

### 3.2 服务端处理流程

```
客户端发送 SYNC_USER_EVENTS (since_seq = 本地已应用的最大 user_seq)
  │
  ▼
服务端：
  1. 读取 user_events 表：SELECT * FROM user_events
     WHERE uid = ? AND seq > ? ORDER BY seq LIMIT 500
  2. 判断是否被截断（min_seq > since_seq + 1）
     → truncated = true，同时返回 min_seq
     （注意不能用 since_seq < min_seq：新用户 since_seq=0、min_seq=1 会被误判）
  3. 返回 {events[], max_seq, has_more, truncated, min_seq}
  4. 如果 has_more，客户端用 max_seq 作为新的 since_seq 继续拉
```

```
客户端发送 SYNC_CONVERSATIONS (since_ts = 上次返回的 sync_ts)
  │
  ▼
服务端：
  1. 关联查询：
     SELECT uc.*, c.* FROM user_conversations uc
       JOIN channels c ON c.cid = uc.cid
     WHERE uc.uid = ?
       AND (uc.updated_at > ? - 5min OR c.updated_at > ? - 5min)
     ORDER BY uc.cid
     LIMIT 200           -- 用 cid 做游标分页
  2. 对每个会话计算 start_seq 和 unread_count（见 §3.3）
  3. 返回 {conversations[], next_cursor, sync_ts}
```

```
客户端发送 SYNC_CHANNEL_EVENTS (cid, after_seq = 本地已应用的最大 channel_seq)
  │
  ▼
服务端：
  1. 校验成员身份
     - 不是成员（从未加入）：返回 30002
     - 已退出（left_seq > 0）：返回空列表 + has_more=false；
       退出这个事实由 SYNC_USER_EVENTS 的 conversation.left 事件（204）告知，
       不会出现在会话事件的响应里
  2. 读取 channel_events：
     SELECT * FROM channel_events
     WHERE cid = ? AND seq > ? AND seq >= start_seq AND seq <= end_seq
     ORDER BY seq LIMIT 500
     start_seq = max(min_seq, joined_seq, clear_seq + 1)
     end_seq   = left_seq > 0 ? left_seq : channels.max_seq   -- 本人可见终点
  3. 判断是否被截断（start_seq > after_seq + 1）
     → truncated = true，返回真实的 start_seq
     （after_seq=0、start_seq=1 时不截断，这是新建会话的正常情况）
  4. 返回 {events[], max_seq, has_more, truncated, start_seq}
```

### 3.3 会话摘要中的关键字段计算

`SYNC_CONVERSATIONS` 返回的每个 `Conversation` 结构里，以下字段是服务端实时计算的：

| 字段 | 计算方式 |
|---|---|
| `start_seq` | `max(channels.min_seq, joined_seq, clear_seq + 1)` |
| `max_seq` | `channels.max_seq` |
| `msg_count` | `channels.msg_count` |
| `read_seq` | `user_conversations.read_seq` |
| `read_msg_index` | `user_conversations.read_msg_index` |
| `unread_count` | `msg_count − read_msg_index`（离开会话后为 0） |
| `peer_read_seq` | 单聊：对方那行 `user_conversations.read_seq` |
| `last_msg` | 按 `last_msg_seq` 从 `messages` 查出当前状态 |

---

## 4. 客户端恢复流程

### 4.1 完整时序

```
客户端                                               服务端
  │                                                    │
  │── ① 建立 WebSocket 连接 ──────────────────────────►│
  │── ② AUTH (token, device_id) ─────────────────────►│
  │◄── AUTH 响应 (uid, user_seq, heartbeat_sec) ──────│
  │                                                    │
  │  【阶段一：拉取用户事件】                            │
  │── ③ SYNC_USER_EVENTS (since_seq = 本地meta.user_seq)►│
  │◄── {events[], max_seq, has_more, truncated} ──────│
  │   （如果 has_more，用 max_seq 继续拉，直到拉完）      │
  │                                                    │
  │  【阶段二：拉取会话增量】                            │
  │── ④ SYNC_CONVERSATIONS (since_ts = 本地meta.conv_sync_ts)►│
  │◄── {conversations[], next_cursor, sync_ts} ───────│
  │   （如果 next_cursor 不为空，继续拉，直到拉完）       │
  │                                                    │
  │  【阶段三：拉取各会话的离线事件】                     │
  │   （只处理服务端返回的会话，即 left_seq = 0 的会话；   │
  │     新会话初始化 synced_seq = start_seq - 1，        │
  │     保证第一个事件的 seq 恰好等于 synced_seq + 1，     │
  │     不会被误判为空洞；当前打开的会话优先，最多 5 并发） │
  │── ⑤ SYNC_CHANNEL_EVENTS (cid=A, after_seq=100) ──►│
  │── ⑤ SYNC_CHANNEL_EVENTS (cid=B, after_seq=45) ───►│
  │◄── {events[], max_seq, has_more, truncated} ──────│
  │   （每个会话独立分页，直到拉完）                      │
  │                                                    │
  │  【阶段四：完成】                                    │
  │   更新 meta.user_seq = max_seq                     │
  │   更新 meta.conv_sync_ts = sync_ts                  │
  │   更新每个会话的 conversations.synced_seq = max_seq  │
  │   触发 Listener.OnEvent(0, "connection.recovered") │
  │   状态变为 Connected                                │
  │                                                    │
  │◄── ⑥ 此后服务端实时推送 EVENT_PUSH (cmd 400) ──────│
```

### 4.2 本地状态记录

SDK 在 `meta` 表中维护三个关键游标：

| meta key | 含义 | 更新时机 |
|---|---|---|
| `user_seq` | 已连续应用到的最大用户事件 seq | 每次应用用户事件后更新 |
| `conv_sync_ts` | 上次会话增量同步的服务器时间戳 | 每次 SYNC_CONVERSATIONS 响应后更新 |
| 每个会话的 `synced_seq` | 该会话已连续应用到的最大 channel_seq | 每次应用该会话的事件后更新 |

### 4.3 空洞检测

```
客户端收到一个 channel_seq = N 的事件时：

  如果 N == synced_seq + 1：
      正常，直接应用，synced_seq = N

  如果 N > synced_seq + 1：
      出现空洞 [synced_seq+1, N-1]
      → 触发 SYNC_CHANNEL_EVENTS(after_seq = synced_seq) 拉取缺失部分
      → 应用完后继续处理当前事件

  如果 N <= synced_seq：
      重复事件，直接丢弃
```

**为什么 seq 连续就能直接检测？**
因为 seq 由 MySQL 事务分配，同一个会话内的 seq 严格连续（1, 2, 3, ...），不存在跳号。所以客户端收到 `synced_seq + 2` 时，可以百分百确定 `synced_seq + 1` 缺失了。

**初始值必须对齐 start_seq**
- 新建本地会话时，`synced_seq = start_seq − 1`（通常 start_seq=1，即 synced_seq=0）
- 入群时 `start_seq = joined_seq`，所以 `synced_seq = joined_seq − 1`，第一条拉到的入群事件 seq 恰好等于 joined_seq，不触发空洞
- 清空历史后 `start_seq = clear_seq + 1`，同样设置 `synced_seq = clear_seq`
- 如果初始化为 0 却把 start_seq 当作起点，客户端会把 `[1, start_seq−1]` 误判为永久空洞，反复请求一段根本不存在的事件

---

## 5. 各场景的完整处理

### 5.1 新消息

```
离线期间：A 给 B 发了 3 条消息（seq 101, 102, 103）

B 重连后：
  ① SYNC_CONVERSATIONS 返回该会话，max_seq=103, msg_count=53, unread_count=3
  ② SYNC_CHANNEL_EVENTS(after_seq=100) 返回 3 个 message.new 事件
  ③ SDK 按顺序写入本地 messages 表，更新 conversations.synced_seq = 103
  ④ UI 显示 3 条新消息，未读数 = 3
```

### 5.2 消息被撤回

```
离线期间：A 发了消息（seq 101），然后撤回了（seq 102，事件 message.recalled）

B 重连后：
  ① SYNC_CHANNEL_EVENTS(after_seq=100) 返回两个事件：
     - 事件 channel_seq=101，type=message.new，载荷是完整 Message（seq=101）
     - 事件 channel_seq=102，type=message.recalled，载荷 MessageRecalled { seq=101 }
       （载荷里的 seq 指的是被撤回的那条消息）
  ② SDK 先写入消息 101，然后处理撤回事件：
     - 把本地消息 101 的 status 改为「已撤回」，清空 content
     - conversations.synced_seq = 102
  ③ UI 显示「对方撤回了一条消息」
```

> **关键**：撤回不占 msg_count，所以 `msg_count` 只统计了 message.new（1 条）。unread_count 的计算不受影响。

### 5.3 消息被编辑

```
离线期间：A 发了消息（seq 101），然后编辑了（seq 102，事件 message.edited）

B 重连后：
  ① SYNC_CHANNEL_EVENTS(after_seq=100) 返回两个事件
  ② SDK 先写入消息 101，然后处理编辑事件：
     - 更新本地消息的 content、version、edited_at
     - conversations.synced_seq = 102
  ③ UI 显示编辑后的内容，标注「已编辑」
```

### 5.4 消息被删除（对所有人）

```
离线期间：管理员删除了 A 发的消息（seq 101），删除事件 seq=102

B 重连后：
  ① SYNC_CHANNEL_EVENTS(after_seq=100) 返回两个事件
  ② SDK 写入消息 101，然后处理删除事件：
     - 从本地 messages 表删除 seq=101 的记录
     - conversations.synced_seq = 102
  ③ UI 不再显示这条消息
```

### 5.5 对方已读

```
离线期间：B 读了 A 发的消息（read_seq 推进到 103）

A 重连后：
  ① SYNC_USER_EVENTS 返回 conversation.read { cid, read_seq=103, read_msg_index=50 }
  ② SDK 更新本地 conversations 表中该会话的 read_seq 和 read_msg_index
  ③ A 的单聊页面显示「已读」（peer_read_seq 已更新）

  同时 B 重连后：
  ① SYNC_CONVERSATIONS 返回该会话，read_seq=103, unread_count=0
  ② 本地未读数清零
```

### 5.6 群成员变化

```
离线期间：A 被拉进了一个群（事件 member.added, channel_seq=1）
          群里发了 5 条消息（seq 2~6）
          A 被设置了禁言（事件 member.updated, seq=7）

A 重连后：
  ① SYNC_CONVERSATIONS 返回新会话（因为 channels.updated_at 变了）
     start_seq = joined_seq = 1（A 只能看到入群后的消息）
     unread_count = 5
  ② SYNC_CHANNEL_EVENTS(after_seq=0) 返回 7 个事件：
     - member.added（自己入群）
     - message.new × 5
     - member.updated（自己被禁言）
  ③ SDK 依次应用，最终状态正确：
     - 会话出现在列表中，未读 5 条
     - 5 条消息按序写入本地
     - 自己的禁言状态更新（UI 显示禁言提示）
```

### 5.7 被移出群聊

```
离线期间：B 被群主移出了群聊（member.removed 事件）
          同时收到 user_events 中的 conversation.left 事件

B 重连后：
  ① SYNC_USER_EVENTS 返回 conversation.left { cid, reason=KICKED }
  ② SDK 标记本地该会话 left=1，从会话列表移除（或显示「你已退出该群」）
  ③ SYNC_CONVERSATIONS 不再返回该会话（服务端只返回 left_seq = 0 的会话）
  ④ 如果 B 尝试 SYNC_CHANNEL_EVENTS，服务端返回空列表（left_seq > 0，不再下发）
```

### 5.8 好友关系被业务服务器解除

```
离线期间：业务服务器删除了 A 和 B 的好友关系，并调用 IM 的
          POST /conversations/{cid}/unfriend
          → IM 把双方 user_conversations.friend_deleted 置 1
          → 下发用户事件 conversation.settings { cid, ..., friend_deleted=true }

B 重连后：
  ① SYNC_USER_EVENTS 返回 conversation.settings 事件
  ② SDK 更新本地会话的 friend_deleted = 1
  ③ 会话仍在列表里，顶部显示「对方已不是你的好友」，输入框禁用
  ④ 如果 B 仍然尝试发送（比如旧界面），SEND_MSG 返回 40012，
     消息标记为发送失败

  若期间 B 尝试发消息（离线状态）：
  SDK 立即返回 1001 网络不可用，消息标记为发送失败，不会进入队列；
  B 上线后若手动重试，服务端返回 40012，仍标记为发送失败
```

### 5.9 首次给从未聊过的用户发消息（离线恢复无关，但同一条路径）

```
场景：A 第一次给 B 发消息，IM 中没有 cid = s:a:b 的会话

发送时：
  ① SEND_MSG → IM 发现无会话
  ② 回调业务服务器 POST {single_chat.callback_url}（5 秒超时）
  ③ allow=true  → IM 创建会话 + 双方 user_conversations，正常发送
     allow=false → 返回 40013（或业务服务器指定的 code），消息发送失败

  另一端的 B 不在线的话：
  之后 B 上线，SYNC_CONVERSATIONS 会返回这个新会话，
  SYNC_CHANNEL_EVENTS 拉到那条消息，与普通离线消息一致。
```

### 5.10 数据已被清理

```
场景：B 离线超过 1 年（保留期），服务端已清理了旧消息

B 重连后：
  ① SYNC_CHANNEL_EVENTS(after_seq=50)，但该会话的 start_seq 已经变成 500
  ② 服务端检测到 after_seq(50) < start_seq(500)，返回：
     { events[], max_seq=510, truncated=true, start_seq=500 }
  ③ SDK 收到 truncated=true 后：
     - 不再把 [50, 499] 当作空洞
     - 从 start_seq=500 开始应用返回的事件
     - 在会话列表显示「历史消息已过期」
  ④ 用户向上翻历史时，加载到 start_seq 处停止，提示无法查看更早的消息
```

---

## 6. 边界场景

### 6.1 第一次安装（无任何本地数据）

```
所有 meta 值为初始状态：
  user_seq = 0
  conv_sync_ts = 0

客户端行为：
  ① SYNC_USER_EVENTS(since_seq=0) → 拉取全部用户事件
     （如果 truncated=true，说明有事件已被清理，需要全量拉取会话）
  ② SYNC_CONVERSATIONS(since_ts=0) → 全量拉取所有会话
  ③ 对每个会话，SYNC_CHANNEL_EVENTS(after_seq=0) → 拉取全部历史事件
     （大群和消息量大的会话可能会拉很多页，SDK 按优先级排序）
```

### 6.2 本地数据被清空（重装 App）

```
与第一次安装相同，since_seq 和 since_ts 都是 0。
服务端会返回全部数据，客户端重建本地数据库。
```

### 6.3 离线时间超过用户事件保留期

```
user_events 保留 30 天，B 离线 60 天

B 重连后：
  ① SYNC_USER_EVENTS(since_seq=X)
  ② 服务端发现 X < user_seqs.min_seq，返回 truncated=true
  ③ SDK 处理：
     - 用 SYNC_CONVERSATIONS(since_ts=0) 全量重新拉取会话摘要并覆盖本地元数据
       （不要删除本地 messages 表：消息内容不受用户事件截断影响）
     - 各会话的 synced_seq 保持当前值，不需要重新拉取会话事件
     - 从返回的 sync_ts 和新的 user_seq 继续增量同步
```

### 6.4 多端同时上线

```
B 的手机和电脑同时重连

处理：
  两个连接分别独立执行恢复流程，互不影响
  服务端把事件推给两个连接（因为两个都在线路由中）
  各自的 SDK 独立更新本地数据
  不会出现冲突，因为写入是按 (cid, seq) 幂等的
```

### 6.5 恢复过程中断

```
B 在拉取 SYNC_CHANNEL_EVENTS 的过程中网络又断了

处理：
  ① SDK 记录已应用的 max_seq（已经更新到 conversations.synced_seq）
  ② 网络恢复后，重新走完整恢复流程
  ③ SYNC_USER_EVENTS(since_seq = 上次成功应用的 user_seq)
  ④ SYNC_CONVERSATIONS(since_ts = 上次成功返回的 sync_ts)
  ⑤ SYNC_CHANNEL_EVENTS(after_seq = 上次成功应用的 synced_seq)
  ⑥ 因为幂等，重复应用的事件直接丢弃，不会出错
```

---

## 7. 多端同步 vs 离线恢复

| | 离线恢复 | 多端同步 |
|---|---|---|
| 触发条件 | 用户所有设备都断开后，第一台设备上线 | 一台设备在线时，另一台设备上线 |
| 数据源 | 服务端存储的 seq 事件 | 同一批 seq 事件 |
| 流程 | 三个同步命令依次拉取 | 三个同步命令依次拉取（相同） |
| 区别 | 数据量大，需要分页拉取 | 数据量小（通常只有几条事件） |
| 实时性 | 恢复完成后才进入 Connected 状态 | 直接拉到最新，立即进入 Connected |

本质上是同一段代码，只是离线恢复时数据量更大、耗时更长。

---

## 8. 关键保证

| 保证 | 机制 |
|---|---|
| **不丢消息** | 事件表持久化 + seq 连续 + 客户端空洞检测 + 分页拉取 |
| **不重复** | 客户端按 `(cid, seq)` / `user_seq` 幂等写入，重复事件直接丢弃 |
| **不乱序** | seq 由 MySQL 事务分配，严格递增；客户端按 seq 顺序应用 |
| **最终一致** | 离线期间的所有变化（发送、撤回、编辑、删除、已读、成员变化）都是事件，客户端重放后状态与服务端一致 |
| **可恢复** | 恢复过程中断后，记录游标，下次从断点继续，不重头开始 |
| **可裁剪** | 超过保留期的数据返回 truncated，客户端不当作丢失，提示用户即可 |
