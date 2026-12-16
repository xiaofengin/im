# 数据库设计

> 版本：v0.4（与 [PLAN.md](../PLAN.md) v0.4 对应）
> 相关文档：[protocol.md](protocol.md) · [client-api.md](client-api.md) · [conversation.md](conversation.md)

包含三部分：服务端 MySQL 表（§2）、Redis（§3）、客户端 SDK 本地 SQLite 表（§4）。数据保留规则见 §5。

---

## 1. 设计原则

| 原则 | 说明 |
|---|---|
| **seq 由 MySQL 事务分配** | 会话 seq 和用户事件 seq 都在写入事件的同一个事务里分配，保证**严格连续、不回退、不跳号**。不使用 Redis INCR，Redis 只做缓存和路由，丢失后可重建 |
| 一份消息，按会话存储 | 单聊、群聊都只存一份消息（读扩散），每个用户只记录已读位置。不给每个成员复制消息 |
| 事件表是事实来源 | `channel_events`、`user_events` 记录所有变化，客户端按 seq 同步；`messages` 是消息的当前状态，用于查询历史 |
| 不使用外键 | 一致性由应用层事务保证，便于后续分库 |
| 分片键 | 会话相关表以 `cid` 开头，用户相关表以 `uid` 开头。本期单库，以后按分片键拆分不需要改业务代码 |
| 时间 | 统一 `BIGINT` 毫秒时间戳，避免时区问题 |
| 字符集 | `utf8mb4` / `utf8mb4_0900_ai_ci`；ID 类字段用 `utf8mb4_bin`（区分大小写） |
| 扩展字段 | `extra` 统一用 `VARBINARY` / `BLOB` 存业务透传内容，服务端不解析 |
| 引擎 | InnoDB，事务隔离级别 READ COMMITTED |

### 1.1 ID 规则

| ID | 格式 | 示例 |
|---|---|---|
| uid | 业务方用户 ID，≤ 64 字符，`[a-z0-9_-]`（不支持大写字母） | `u1001` |
| 单聊 cid | `s:{较小 uid}:{较大 uid}`（按字节序比较） | `s:u1001:u1002` |
| 群聊 cid | `g:{Snowflake}` | `g:1866203519774720` |
| 系统通知 cid | `n:{uid}` | `n:u1001` |
| msg_id | Snowflake（全局唯一） | |

> 说明：uid 中不允许出现冒号，所以 cid 可以无歧义地解析。

### 1.2 seq 分配方式

```sql
-- 发送消息的事务（READ COMMITTED）
BEGIN;
UPDATE channels
   SET max_seq   = LAST_INSERT_ID(max_seq + 1),
       msg_count = msg_count + 1,
       last_msg_seq = max_seq,          -- 注意：MySQL 按从左到右顺序求值，这里的 max_seq 已经是 +1 之后的值
       last_msg_at  = ?, updated_at = ?
 WHERE cid = ? AND status = 1;
SELECT LAST_INSERT_ID();                -- 新的 seq，只对当前连接可见
INSERT INTO channel_events (...) VALUES (...);
INSERT INTO messages (...) VALUES (...);
COMMIT;
```

- 同一个会话的写入在 `channels` 行锁上串行，seq 天然连续。
- 单个会话的写入上限约为每秒 1000~2000 条（取决于磁盘），对单聊和群聊足够。这也是聊天室（需要更高吞吐）不在本期范围的原因之一。
- 用户事件用同样的方式在 `user_seqs` 行上分配。
- **只有 `message.new` 才同时更新 `msg_count`、`last_msg_seq`、`last_msg_at`**；其他会话事件（编辑、撤回、删除、成员变化）只执行 `max_seq = LAST_INSERT_ID(max_seq + 1)` 和 `updated_at`，这样未读数不受消息操作影响。
- 同一事务内还要把发送者的 `user_conversations.read_seq/read_msg_index` 推进到该消息（见 §2.3）。

---

## 2. 服务端 MySQL 表

### 2.1 总览

| 分类 | 表 | 说明 |
|---|---|---|
| 用户 | `users` | 用户资料、状态 |
| | `devices` | 登录设备、推送 token |
| | `user_seqs` | 每个用户的事件 seq 计数器 |
| | `user_events` | 用户事件（多端同步） |
| 会话 | `channels` | 会话（单聊、群聊、系统通知）及 seq 计数器 |
| | `channel_members` | 群成员（当前在群的成员） |
| | `user_conversations` | 用户与会话的关系：已读、清空、置顶、免打扰、可见范围 |
| 消息 | `channel_events` | 会话事件（按 seq 同步） |
| | `messages` | 消息当前状态 |
| | `user_hidden_messages` | 「仅自己删除」的消息 |
| 系统 | `janitor_progress` | 清理任务的断点记录 |

配置（会话类型参数、保留期、限流、多端数量、Webhook 地址）全部放在配置文件中，不建表。

### 2.2 用户

#### users

```sql
CREATE TABLE users (
  uid                 VARCHAR(64)  NOT NULL COLLATE utf8mb4_bin,
  nickname            VARCHAR(64)  NOT NULL DEFAULT '',
  avatar              VARCHAR(512) NOT NULL DEFAULT '',
  extra               VARBINARY(4096) NULL,
  status              TINYINT      NOT NULL DEFAULT 1 COMMENT '1=正常 2=禁用',
  token_version       INT          NOT NULL DEFAULT 1 COMMENT 'JWT 中携带，+1 后旧 token 全部失效',
  created_at          BIGINT       NOT NULL,
  updated_at          BIGINT       NOT NULL,
  PRIMARY KEY (uid)
);
```

#### devices

```sql
CREATE TABLE devices (
  uid             VARCHAR(64)  NOT NULL COLLATE utf8mb4_bin,
  device_id       VARCHAR(64)  NOT NULL COLLATE utf8mb4_bin,
  platform        TINYINT      NOT NULL COMMENT '1=iOS 2=Android 3=iPadOS 4=Windows 5=macOS 6=Linux 7=Web',
  device_class    VARCHAR(16)  NOT NULL COMMENT 'mobile / pc / web，由配置映射',
  device_name     VARCHAR(64)  NOT NULL DEFAULT '',
  app_version     VARCHAR(32)  NOT NULL DEFAULT '',
  sdk_version     VARCHAR(32)  NOT NULL DEFAULT '',
  push_provider   VARCHAR(16)  NOT NULL DEFAULT '' COMMENT 'apns / fcm / huawei / honor / xiaomi / oppo / vivo / meizu',
  push_token      VARCHAR(512) NOT NULL DEFAULT '',
  logged_out      TINYINT      NOT NULL DEFAULT 0 COMMENT '1=已登出或被踢，不再推送',
  last_login_at   BIGINT       NOT NULL,
  last_active_at  BIGINT       NOT NULL,
  PRIMARY KEY (uid, device_id),
  KEY idx_push_token (push_token(64))
);
```

- 同一个推送 token 只能属于一个用户：设置 token 时，把其他行上相同的 token 清空（换账号登录的情况）。

#### user_seqs

```sql
CREATE TABLE user_seqs (
  uid        VARCHAR(64) NOT NULL COLLATE utf8mb4_bin,
  max_seq    BIGINT UNSIGNED NOT NULL DEFAULT 0,
  min_seq    BIGINT UNSIGNED NOT NULL DEFAULT 1 COMMENT '清理后最小可用 seq',
  updated_at BIGINT NOT NULL,
  PRIMARY KEY (uid)
);
```

单独建表而不是放进 `users`，避免更新资料和分配 seq 竞争同一行锁。

#### user_events

```sql
CREATE TABLE user_events (
  uid        VARCHAR(64)     NOT NULL COLLATE utf8mb4_bin,
  seq        BIGINT UNSIGNED NOT NULL,
  type       SMALLINT        NOT NULL COMMENT '事件类型码，见 protocol.md §5.2',
  payload    BLOB            NOT NULL COMMENT 'Event protobuf',
  created_at BIGINT          NOT NULL,
  PRIMARY KEY (uid, seq),
  KEY idx_created (created_at)
);
```

### 2.3 会话

#### channels

```sql
CREATE TABLE channels (
  cid           VARCHAR(140) NOT NULL COLLATE utf8mb4_bin,
  type          TINYINT      NOT NULL COMMENT '1=单聊 2=群聊 4=系统通知（3 预留：聊天室）',
  name          VARCHAR(64)  NOT NULL DEFAULT '',
  avatar        VARCHAR(512) NOT NULL DEFAULT '',
  notice        VARCHAR(2048) NOT NULL DEFAULT '' COMMENT '群公告',
  extra         VARBINARY(4096) NULL,
  owner_uid     VARCHAR(64)  NOT NULL DEFAULT '' COLLATE utf8mb4_bin,
  member_count  INT          NOT NULL DEFAULT 0,
  max_members   INT          NOT NULL DEFAULT 0 COMMENT '0=使用配置默认值',
  mute_all      TINYINT      NOT NULL DEFAULT 0,
  invite_mode   TINYINT      NOT NULL DEFAULT 1 COMMENT '1=所有成员可邀请 2=仅群主和群管理员',
  status        TINYINT      NOT NULL DEFAULT 1 COMMENT '1=正常 2=已解散',
  max_seq       BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '当前最大事件 seq',
  min_seq       BIGINT UNSIGNED NOT NULL DEFAULT 1 COMMENT '保留期清理后最小可用 seq',
  msg_count     BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '消息累计数（只计 message.new），用于未读数和条数上限',
  last_msg_seq  BIGINT UNSIGNED NOT NULL DEFAULT 0,
  last_msg_at   BIGINT       NOT NULL DEFAULT 0,
  create_req_id VARCHAR(64)  NULL COMMENT '建群幂等键（创建者 + 客户端请求 ID）；单聊和无幂等需求时为 NULL',
  created_at    BIGINT       NOT NULL,
  updated_at    BIGINT       NOT NULL COMMENT '任何变化都会更新，会话增量同步依赖此字段',
  PRIMARY KEY (cid),
  UNIQUE KEY uk_create_req (owner_uid, create_req_id)
);
```

- 单聊会话通过 `CREATE_CONVERSATION`（cmd 501）或 REST `POST /conversations` 创建，不会在发消息时自动创建。单聊的 `create_req_id` 写 **NULL**，`member_count` 写 2。
- 单聊不写 `channel_members`，成员就是 cid 中的两个 uid。
- **为什么 create_req_id 必须可空**：唯一索引 `uk_create_req(owner_uid, create_req_id)` 对空串 `''` 也生效，如果单聊都用 `''`，创建第二个单聊时就会与第一条冲突，`ON DUPLICATE KEY UPDATE` 会错误地更新到别人的会话。MySQL 的唯一索引允许多个 NULL，因此单聊写 NULL 即可互不冲突。
- 建群时客户端提供 `create_req_id` 则写入（同一创建者重复提交只会建一个群）；不提供则写 NULL（不做幂等保护）。
- 系统通知会话 `n:{uid}` 在该用户第一次收到系统通知（cmd 803 或 REST `/notices`）时按需创建，`type=4`、`member_count=1`。

#### channel_members

```sql
CREATE TABLE channel_members (
  cid          VARCHAR(140) NOT NULL COLLATE utf8mb4_bin,
  uid          VARCHAR(64)  NOT NULL COLLATE utf8mb4_bin,
  role         TINYINT      NOT NULL DEFAULT 1 COMMENT '1=成员 2=群管理员 3=群主',
  muted_until  BIGINT       NOT NULL DEFAULT 0,
  inviter_uid  VARCHAR(64)  NOT NULL DEFAULT '' COLLATE utf8mb4_bin,
  joined_seq   BIGINT UNSIGNED NOT NULL COMMENT '入群事件的 seq，成员只能看到此后的事件',
  joined_at    BIGINT       NOT NULL,
  PRIMARY KEY (cid, uid),
  KEY idx_uid (uid)
);
```

- 只保存**当前在群**的成员。退群或被移除时删除这一行，历史由 `user_conversations.left_seq` 记录。
- 只用于群聊。
- **重新入群**时，`user_conversations` 已存在的行要做三件事：`left_seq = 0`、`joined_seq = 新的入群事件 seq`、`read_msg_index = channels.msg_count`（否则会把入群前的消息算作未读）。

#### user_conversations

```sql
CREATE TABLE user_conversations (
  uid             VARCHAR(64)  NOT NULL COLLATE utf8mb4_bin,
  cid             VARCHAR(140) NOT NULL COLLATE utf8mb4_bin,
  conv_type       TINYINT      NOT NULL,
  peer_uid        VARCHAR(64)  NOT NULL DEFAULT '' COLLATE utf8mb4_bin COMMENT '单聊对方',
  joined_seq      BIGINT UNSIGNED NOT NULL DEFAULT 1 COMMENT '可见起点（入群时的 seq；单聊为 1）',
  left_seq        BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '0=仍在会话；>0=离开时的 seq，可见终点',
  clear_seq       BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '清空聊天记录时的 seq',
  read_seq        BIGINT UNSIGNED NOT NULL DEFAULT 0,
  read_msg_index  BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '已读到的 msg_count 位置',
  pinned          TINYINT      NOT NULL DEFAULT 0,
  pinned_at       BIGINT       NOT NULL DEFAULT 0,
  muted           TINYINT      NOT NULL DEFAULT 0 COMMENT '免打扰',
  created_at      BIGINT       NOT NULL,
  updated_at      BIGINT       NOT NULL,
  PRIMARY KEY (uid, cid),
  KEY idx_uid_updated (uid, updated_at)
);
```

**常用计算**

| 值 | 计算方式 |
|---|---|
| 本人可见起点 `start_seq` | `max(channels.min_seq, joined_seq, clear_seq + 1)` |
| 本人可见终点 | `left_seq > 0 ? left_seq : channels.max_seq` |
| 未读数 | `channels.msg_count − read_msg_index`（离开会话后为 0；免打扰的会话照常计算，由客户端决定是否计入总未读） |
| 单聊对方已读 | 对方那一行的 `read_seq` |
| 群聊某条消息已读人数 | `SELECT COUNT(*) FROM user_conversations WHERE cid=? AND left_seq=0 AND read_seq >= ?`（成员数超过配置阈值时只返回人数，不返回名单） |

**发送者自己的已读**：发送消息的事务中，同时把发送者的 `read_seq`、`read_msg_index` 推进到这条消息，这样自己发的消息不计入自己的未读。

**新成员入群的已读初始化**：往 `user_conversations` 插入新行时必须同时写 `read_seq = joined_seq`、`read_msg_index = channels.msg_count`。否则新成员会看到入群之前的消息算作未读（他们甚至看不到那些消息，因为 `start_seq = joined_seq`）。单聊首次创建、业务预创建会话同理：`read_msg_index` 取当时的 `msg_count`（通常为 0）。

**清空历史时的已读**：`CLEAR_HISTORY` 同时把 `read_seq = max_seq`、`read_msg_index = msg_count`，否则清空后未读数仍然非零。

**会话必须先创建（参考 Stream Chat，见 [conversation.md](conversation.md)）**

会话不会随第一条消息自动创建。两个产生途径：

1. **客户端创建**：`CREATE_CONVERSATION (cmd 501)` 携带 `peer_uid`，cid 按双方 uid 排序生成
   （`s:{小uid}:{大uid}`），幂等。双方都写入 `user_conversations`，
   `read_msg_index = channels.msg_count`（新会话通常为 0）。
2. **业务服务器创建**：REST `POST /conversations`，用于加好友后建会话、
   批量迁移等场景。

`SEND_MSG` 时会话不存在直接返回 `30001`，不创建、不回调业务服务器。
好友关系、拉黑等业务约束完全由业务侧通过「控制创建权」实现，IM 不感知。

**会话创建的事务**

```sql
INSERT INTO channels (cid, type, member_count, ...)            -- type=1, member_count=2
    VALUES (...) ON DUPLICATE KEY UPDATE cid = cid;           -- 幂等
INSERT INTO user_conversations (uid, cid, peer_uid, read_seq, read_msg_index, ...)
    VALUES (A, ...), (B, ...)                                  -- 双方各一行
    ON DUPLICATE KEY UPDATE                                    -- 重新创建（此前 left_seq>0）
        left_seq = 0,
        joined_seq = 0,                                        -- 由上层传入新的入群/建会话事件 seq
        read_msg_index = VALUES(read_msg_index);
```

**单聊会话创建的事件**

创建本身也写入 `channel_events`（事件 110 `channel.created`，占用一个 seq），
这样离线的一方上线后能通过 `SYNC_CHANNEL_EVENTS` 得知会话创建，
与群聊的行为一致。

**会话增量同步（cmd 302）**

```sql
SELECT ... FROM user_conversations uc
  JOIN channels c ON c.cid = uc.cid
 WHERE uc.uid = ?
   AND uc.left_seq = 0                            -- 已退出的会话不再返回
   AND (uc.updated_at > ? OR c.updated_at > ?)    -- since_ts - 5 分钟
   AND (游标为空 OR (uc.pinned, uc.pinned_at,
                     GREATEST(c.last_msg_at, c.created_at), uc.cid) < 游标四元组)
 ORDER BY uc.pinned DESC, uc.pinned_at DESC,
          GREATEST(c.last_msg_at, c.created_at) DESC, uc.cid DESC
 LIMIT ?;
```

列表顺序：置顶在前（`pinned DESC`），置顶内部按置顶时间倒序（`pinned_at DESC`），
其余按最后活跃时间倒序（`GREATEST(last_msg_at, channel.created_at)`，空会话
`last_msg_at=0` 时退化为按创建时间），最后用 `cid DESC` 保证唯一定序。
分页游标是排序键四元组 `(pinned, pinned_at, 活跃时间, cid)` 的
Base64URL(JSON) 编码，对客户端不透明，客户端原样回传即可。

新消息只更新 `channels` 一行，不更新每个成员的 `user_conversations`，所以群消息没有写放大。代价是每次增量同步都扫描该用户的全部会话（按 uid 索引），会话数在几千以内没有问题。

已退出的会话（`left_seq > 0`）**不**在增量同步中返回。退出这个事实只通过用户事件 `conversation.left`（204）通知客户端；客户端的 `synced_seq` 和本地历史保留不动，只是不再出现在会话列表。

**`sync_ts` 的取值**：必须在开始分页**之前**取服务端当前时间，并在整轮分页中保持不变。如果每页各取一次时间，页与页之间被更新的会话可能永远同步不到。另外跨页期间排序键排在当前游标之后的会话如果有更新（位置移动到游标之前或之后），本轮可能漏掉，由下次增量（再回看 5 分钟）补齐。

### 2.4 消息

#### channel_events

```sql
CREATE TABLE channel_events (
  cid          VARCHAR(140)    NOT NULL COLLATE utf8mb4_bin,
  seq          BIGINT UNSIGNED NOT NULL,
  type         SMALLINT        NOT NULL COMMENT '事件类型码 101~122',
  operator_uid VARCHAR(64)     NOT NULL DEFAULT '' COLLATE utf8mb4_bin,
  payload      MEDIUMBLOB      NOT NULL COMMENT 'Event protobuf（message.new 时包含完整 Message）',
  created_at   BIGINT          NOT NULL,
  PRIMARY KEY (cid, seq),
  KEY idx_created (created_at)
);
```

#### messages

```sql
CREATE TABLE messages (
  cid           VARCHAR(140)    NOT NULL COLLATE utf8mb4_bin,
  seq           BIGINT UNSIGNED NOT NULL COMMENT '对应 message.new 事件的 seq',
  msg_id        BIGINT UNSIGNED NOT NULL,
  client_msg_id VARCHAR(64)     NOT NULL COLLATE utf8mb4_bin,
  sender_uid    VARCHAR(64)     NOT NULL COLLATE utf8mb4_bin,
  type          SMALLINT        NOT NULL,
  content       MEDIUMBLOB      NULL COMMENT '撤回或删除后置空',
  status        TINYINT         NOT NULL DEFAULT 1 COMMENT '1=正常 2=已撤回 3=已删除',
  version       INT             NOT NULL DEFAULT 0 COMMENT '编辑次数',
  msg_index     BIGINT UNSIGNED NOT NULL COMMENT '发送时的 channels.msg_count',
  edited_at     BIGINT          NOT NULL DEFAULT 0,
  created_at    BIGINT          NOT NULL,
  updated_at    BIGINT          NOT NULL,
  PRIMARY KEY (cid, seq),
  UNIQUE KEY uk_msg_id (msg_id),
  UNIQUE KEY uk_client (cid, sender_uid, client_msg_id),
  KEY idx_created (created_at)
);
```

- **幂等**：`uk_client` 保证同一个发送者在同一个会话里的 `client_msg_id` 只会写入一次。重复请求命中唯一键冲突时，查出已有记录直接返回原来的 seq 和 msg_id。
- **撤回和删除**：只修改 `messages.status` 并清空 `messages.content`。是否保留原文用于审计，由配置 `message.keep_deleted_content` 决定（默认 false）。
- **注意**：`channel_events` 里那条 `message.new` 的 payload 仍含原始内容（历史不可变）。已删除消息的原文会随该事件一起被保留期清理（§5）；如果要求「删除即彻底抹除」，需要在删除时同步改写 `channel_events` 对应行的 payload，这会牺牲事件表的不可变性，默认不做。
- 编辑、撤回、删除操作还会在 `channel_events` 里各写一条新事件（seq 新分配），离线用户同步时就能拿到。

#### user_hidden_messages

```sql
CREATE TABLE user_hidden_messages (
  uid        VARCHAR(64)     NOT NULL COLLATE utf8mb4_bin,
  cid        VARCHAR(140)    NOT NULL COLLATE utf8mb4_bin,
  seq        BIGINT UNSIGNED NOT NULL,
  created_at BIGINT          NOT NULL,
  PRIMARY KEY (uid, cid, seq)
);
```

服务端只在 `GET_MESSAGES`（304）中过滤这些消息，**不能在 `SYNC_CHANNEL_EVENTS`（301）中过滤**：301 是按 seq 连续返回事件流的，少返回一个 seq 会让客户端误判为空洞并反复重拉。隐藏状态由用户事件 205（`message.hidden`）同步给本人的所有设备，客户端在本地把对应消息标记为隐藏即可。

### 2.5 系统

#### janitor_progress

```sql
CREATE TABLE janitor_progress (
  task       VARCHAR(64)  NOT NULL COMMENT '任务名，如 retention.messages',
  cursor_val VARCHAR(255) NOT NULL DEFAULT '' COMMENT '断点（最后处理到的主键）',
  run_id     VARCHAR(64)  NOT NULL DEFAULT '',
  updated_at BIGINT       NOT NULL,
  PRIMARY KEY (task)
);
```

---

## 3. Redis

Redis 只做缓存、路由和限流。**全部数据丢失后系统仍然正确**：路由在客户端重连后重建，缓存从 MySQL 重新加载。

| Key | 类型 | 内容 | TTL | 用途 |
|---|---|---|---|---|
| `route:{uid}` | Hash | `device_id → {gw, conn_id, class, platform, login_at}`（JSON） | 180s，心跳续期 | 在线路由、多端数量判断 |
| `gw:alive:{gateway_id}` | String | 网关地址 | 30s，网关续期 | 判断路由是否失效（etcd 之外的快速检查） |
| `cache:user:{uid}` | Hash | 用户资料、status、token_version | 10min | 鉴权和资料查询 |
| `cache:ch:{cid}` | Hash | 会话基本信息、status、mute_all、member_count | 10min | 发消息校验 |
| `cache:members:{cid}` | Hash | `uid → role|muted_until` | 10min | 群成员校验和扇出；成员变化时删除缓存 |
| `read:pending:{uid}` | Hash | `cid → read_seq` | 无 | 已读合并写：1 秒内多次上报只写一次数据库 |
| `rl:{scope}:{key}:{window}` | String | 计数 | 窗口长度 | 限流 |
| `lock:{name}` | String | 持有者 | 锁时长 | janitor 等任务的分布式锁（单机部署也走这里，不依赖 etcd） |
| `notify:{cid}` | String | 1 | 200ms | 大群 `channel.notify` 的合并窗口 |

**缓存一致性**：写数据库成功后删除缓存（不直接更新缓存）；缓存设置 TTL 兜底。

---

## 4. 客户端 SDK 本地 SQLite

- 每个登录用户一个数据库文件：`{dataDir}/{uid_hash}/im.db`，切换账号互不影响
- WAL 模式；所有写入批量进行，每批一个事务
- 时间字段为毫秒时间戳；`content` 等存 protobuf bytes
- 通过 `meta.schema_version` 做本地迁移

### 4.1 meta（键值配置）

```sql
CREATE TABLE meta (
  key   TEXT PRIMARY KEY,
  value TEXT NOT NULL
);
-- schema_version、user_seq（已连续应用到的用户事件 seq）、conv_sync_ts、
-- conv_cursor（会话增量分页游标）、device_id 等
```

### 4.2 conversations

```sql
CREATE TABLE conversations (
  cid             TEXT PRIMARY KEY,
  type            INTEGER NOT NULL,
  name            TEXT NOT NULL DEFAULT '',
  avatar          TEXT NOT NULL DEFAULT '',
  peer_uid        TEXT NOT NULL DEFAULT '',
  status          INTEGER NOT NULL DEFAULT 1,
  owner_uid       TEXT NOT NULL DEFAULT '',
  member_count    INTEGER NOT NULL DEFAULT 0,
  mute_all        INTEGER NOT NULL DEFAULT 0,
  invite_mode     INTEGER NOT NULL DEFAULT 1,
  notice          TEXT NOT NULL DEFAULT '',
  extra           BLOB,
  my_role         INTEGER NOT NULL DEFAULT 0,
  my_muted_until  INTEGER NOT NULL DEFAULT 0,
  left            INTEGER NOT NULL DEFAULT 0 COMMENT '已退群或被移除',
  max_seq         INTEGER NOT NULL DEFAULT 0 COMMENT '服务端告知的最大 seq',
  synced_seq      INTEGER NOT NULL DEFAULT 0 COMMENT '本地已连续应用到的 seq',
  start_seq       INTEGER NOT NULL DEFAULT 1,
  msg_count       INTEGER NOT NULL DEFAULT 0,
  read_seq        INTEGER NOT NULL DEFAULT 0,
  read_msg_index  INTEGER NOT NULL DEFAULT 0,
  peer_read_seq   INTEGER NOT NULL DEFAULT 0,
  clear_seq       INTEGER NOT NULL DEFAULT 0,
  pinned          INTEGER NOT NULL DEFAULT 0,
  pinned_at       INTEGER NOT NULL DEFAULT 0,
  muted           INTEGER NOT NULL DEFAULT 0,
  last_msg_seq    INTEGER NOT NULL DEFAULT 0,
  last_msg_at     INTEGER NOT NULL DEFAULT 0,
  updated_at      INTEGER NOT NULL
);
CREATE INDEX idx_conv_order ON conversations (pinned DESC, pinned_at DESC, last_msg_at DESC);
```

### 4.3 messages

```sql
CREATE TABLE messages (
  cid            TEXT    NOT NULL,
  seq            INTEGER NOT NULL COMMENT '未发送成功的消息为 0',
  local_id       INTEGER PRIMARY KEY AUTOINCREMENT,
  msg_id         INTEGER NOT NULL DEFAULT 0,
  client_msg_id  TEXT    NOT NULL,
  sender_uid     TEXT    NOT NULL,
  type           INTEGER NOT NULL,
  content        BLOB,
  status         INTEGER NOT NULL COMMENT '1=正常 2=已撤回 3=已删除',
  send_status    INTEGER NOT NULL COMMENT '0=已送达服务端 1=发送中 2=发送失败',
  version        INTEGER NOT NULL DEFAULT 0,
  msg_index      INTEGER NOT NULL DEFAULT 0,
  hidden         INTEGER NOT NULL DEFAULT 0 COMMENT '仅自己删除',
  local_extra    BLOB    COMMENT '只存在本地的数据，例如语音是否已播放、附件本地路径',
  edited_at      INTEGER NOT NULL DEFAULT 0,
  created_at     INTEGER NOT NULL COMMENT '发送中的消息为本地时间，送达后改为服务端时间',
  UNIQUE (client_msg_id, sender_uid, cid)
);
CREATE UNIQUE INDEX idx_msg_seq ON messages (cid, seq) WHERE seq > 0;
CREATE INDEX idx_msg_order ON messages (cid, seq, local_id);
```

**列表排序**：已送达的消息按 seq 排序；发送中和发送失败的消息（seq=0）排在最后，按 local_id 排序。

### 4.4 messages_fts（本地全文搜索）

```sql
CREATE VIRTUAL TABLE messages_fts USING fts5(
  text,
  cid UNINDEXED,
  local_id UNINDEXED,
  tokenize = 'trigram'
);
```

- 只索引文本消息和文件名。消息撤回、删除、隐藏或清空时同步删除索引。
- trigram 分词支持中文任意子串搜索，但搜索词至少 3 个字符；1~2 个字符时 SDK 改用 `LIKE` 查询（只查最近 N 条消息）。

### 4.5 history_gaps（历史空洞）

```sql
CREATE TABLE history_gaps (
  cid       TEXT    NOT NULL,
  from_seq  INTEGER NOT NULL,
  to_seq    INTEGER NOT NULL,
  PRIMARY KEY (cid, from_seq)
);
```

大空洞（protocol.md §9 第 4 条）不立即补齐，记录在这里。用户翻到这一段时，用 GET_MESSAGES 拉取并删除记录。

### 4.6 users（用户资料缓存）

```sql
CREATE TABLE users (
  uid        TEXT PRIMARY KEY,
  nickname   TEXT NOT NULL DEFAULT '',
  avatar     TEXT NOT NULL DEFAULT '',
  extra      BLOB,
  updated_at INTEGER NOT NULL,
  fetched_at INTEGER NOT NULL COMMENT '本地拉取时间，超过配置时间后在使用时后台刷新'
);
```

### 4.7 group_members

```sql
CREATE TABLE group_members (
  cid          TEXT    NOT NULL,
  uid          TEXT    NOT NULL,
  role         INTEGER NOT NULL,
  muted_until  INTEGER NOT NULL DEFAULT 0,
  inviter_uid  TEXT    NOT NULL DEFAULT '',
  joined_at    INTEGER NOT NULL,
  PRIMARY KEY (cid, uid)
);
```

第一次打开群成员列表时全量拉取（521），之后靠成员事件（120~122）增量更新。

---

## 5. 数据保留（离线消息保存期限与条数上限）

「离线消息」在本系统中就是服务端存储的消息：用户离线期间的消息在上线后通过同步获取，所以保留规则直接作用在服务端消息上。

### 5.1 配置

```yaml
retention:
  # 每种会话类型分别配置；days=0 表示不按时间清理，max_messages=0 表示不限制条数
  single: { days: 365, max_messages: 10000 }
  group:  { days: 365, max_messages: 50000 }
  system: { days: 90,  max_messages: 1000 }
  user_events_days: 30            # 用户事件保留天数（超过后客户端需要全量重拉会话）
  run_at: "04:00"                 # 每天的清理时间（服务器本地时区）
  batch_size: 2000                # 每批删除行数
  batch_pause_ms: 50              # 批次之间的暂停
```

### 5.2 规则

| 项 | 规则 |
|---|---|
| 按时间 | 删除 `created_at` 早于「当前时间 − days」的消息和会话事件 |
| 按条数 | 每个会话只保留最近 `max_messages` 条消息：`msg_index ≤ msg_count − max_messages` 的消息被删除，同时删除这些消息之前的会话事件 |
| 两者同时配置 | 取更严格的那个（删除得更多的一方） |
| 生效范围 | `messages`、`channel_events`、`user_hidden_messages`；`user_events` 按 `user_events_days` 单独清理 |
| 不清理 | 会话本身、成员关系、已读位置、用户 |
| 一致性 | 删除完成后更新 `channels.min_seq` 和 `user_seqs.min_seq`。客户端同步时如果起点早于 min_seq，会收到 `truncated=true`，不会把已清理的区间当作丢失 |
| 查询时生效 | 清理任务每天只运行一次，但接口返回的 `start_seq` 实时按配置计算，所以条数上限和时间限制对客户端是立即可见的，物理删除稍后进行 |
| 执行方式 | janitor 任务持有分布式锁，按主键分批删除，断点记录在 `janitor_progress`，中断后可以继续 |
| 附件 | 对象存储按相同天数设置生命周期规则（按条数清理的附件不会被删除，由对象存储的天数规则兜底） |
| 客户端本地 | 已经下载到本机的消息不随服务端清理而删除；本地保留策略由 App 自行配置（SDK 提供按天数和条数清理本地数据的接口） |

### 5.3 按条数清理的计算

```sql
-- 1. 找到需要保留的第一条消息
SELECT seq FROM messages
 WHERE cid = ? AND msg_index > (? - ?)      -- msg_count - max_messages
 ORDER BY seq LIMIT 1;                       -- 得到 keep_from_seq
-- 2. 分批删除 seq < keep_from_seq 的 messages、channel_events
-- 3. UPDATE channels SET min_seq = GREATEST(min_seq, keep_from_seq) WHERE cid = ?
```

只处理 `msg_count − 上次清理时的 msg_count` 超过 1000 的会话（记录在 `janitor_progress`），避免每天扫描所有会话。
