-- 0001_init：初始化全部服务端表（docs/design/database.md §2）。
--
-- 约定：
--   * 不使用外键，一致性由应用层事务保证，便于后续按 cid / uid 分库。
--   * 时间统一 BIGINT 毫秒时间戳，不用 DATETIME，避免时区问题。
--   * ID 类字段用 utf8mb4_bin（区分大小写），其余用 utf8mb4_0900_ai_ci。
--   * seq 由 MySQL 事务分配（UPDATE ... LAST_INSERT_ID），保证严格连续、不跳号。
--
-- +goose Up

-- ============ 用户 ============

CREATE TABLE users (
  uid           VARCHAR(64)  NOT NULL COLLATE utf8mb4_bin COMMENT '业务方用户 ID，≤64 字符，[a-z0-9_-]',
  nickname      VARCHAR(64)  NOT NULL DEFAULT '',
  avatar        VARCHAR(512) NOT NULL DEFAULT '',
  extra         VARBINARY(4096) NULL COMMENT '业务透传，服务端不解析',
  status        TINYINT      NOT NULL DEFAULT 1 COMMENT '1=正常 2=禁用',
  token_version INT          NOT NULL DEFAULT 1 COMMENT 'JWT 中携带，+1 后旧 token 全部失效',
  created_at    BIGINT       NOT NULL,
  updated_at    BIGINT       NOT NULL,
  PRIMARY KEY (uid)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='用户资料';

CREATE TABLE devices (
  uid            VARCHAR(64)  NOT NULL COLLATE utf8mb4_bin,
  device_id      VARCHAR(64)  NOT NULL COLLATE utf8mb4_bin COMMENT 'SDK 首次安装生成，持久保存',
  platform       TINYINT      NOT NULL COMMENT '1=iOS 2=Android 3=iPadOS 4=Windows 5=macOS 6=Linux 7=Web',
  device_class   VARCHAR(16)  NOT NULL COMMENT 'mobile / pc / web，由配置映射',
  device_name    VARCHAR(64)  NOT NULL DEFAULT '',
  app_version    VARCHAR(32)  NOT NULL DEFAULT '',
  sdk_version    VARCHAR(32)  NOT NULL DEFAULT '',
  push_provider  VARCHAR(16)  NOT NULL DEFAULT '' COMMENT 'apns / fcm / huawei / honor / xiaomi / oppo / vivo / meizu',
  push_token     VARCHAR(512) NOT NULL DEFAULT '',
  logged_out     TINYINT      NOT NULL DEFAULT 0 COMMENT '1=已登出或被踢，不再推送',
  last_login_at  BIGINT       NOT NULL,
  last_active_at BIGINT       NOT NULL,
  PRIMARY KEY (uid, device_id),
  KEY idx_push_token (push_token(64))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='登录设备';

-- 单独建表而不是放进 users，避免更新资料与分配 seq 竞争同一行锁。
CREATE TABLE user_seqs (
  uid        VARCHAR(64)     NOT NULL COLLATE utf8mb4_bin,
  max_seq    BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '已分配的最大用户事件 seq',
  min_seq    BIGINT UNSIGNED NOT NULL DEFAULT 1 COMMENT '保留期清理后最小可用 seq',
  updated_at BIGINT          NOT NULL,
  PRIMARY KEY (uid)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='用户事件 seq 计数器';

CREATE TABLE user_events (
  uid        VARCHAR(64)     NOT NULL COLLATE utf8mb4_bin,
  seq        BIGINT UNSIGNED NOT NULL,
  type       SMALLINT        NOT NULL COMMENT '事件类型码，见 protocol.md §5',
  payload    BLOB            NOT NULL COMMENT 'Event protobuf',
  created_at BIGINT          NOT NULL,
  PRIMARY KEY (uid, seq),
  KEY idx_created (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='用户事件（多端同步）';

-- ============ 会话 ============

CREATE TABLE channels (
  cid           VARCHAR(140)    NOT NULL COLLATE utf8mb4_bin COMMENT 's:{小uid}:{大uid} / g:{snowflake} / n:{uid}',
  type          TINYINT         NOT NULL COMMENT '1=单聊 2=群聊 4=系统通知（3 预留给聊天室）',
  name          VARCHAR(64)     NOT NULL DEFAULT '',
  avatar        VARCHAR(512)    NOT NULL DEFAULT '',
  notice        VARCHAR(2048)   NOT NULL DEFAULT '' COMMENT '群公告',
  extra         VARBINARY(4096) NULL,
  owner_uid     VARCHAR(64)     NOT NULL DEFAULT '' COLLATE utf8mb4_bin,
  member_count  INT             NOT NULL DEFAULT 0,
  max_members   INT             NOT NULL DEFAULT 0 COMMENT '0=使用配置默认值',
  mute_all      TINYINT         NOT NULL DEFAULT 0,
  invite_mode   TINYINT         NOT NULL DEFAULT 1 COMMENT '1=所有成员可邀请 2=仅群主和管理员',
  status        TINYINT         NOT NULL DEFAULT 1 COMMENT '1=正常 2=已解散',
  max_seq       BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '当前最大事件 seq',
  min_seq       BIGINT UNSIGNED NOT NULL DEFAULT 1 COMMENT '保留期清理后最小可用 seq',
  msg_count     BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '消息累计数（只计 message.new），用于未读数与条数上限',
  last_msg_seq  BIGINT UNSIGNED NOT NULL DEFAULT 0,
  last_msg_at   BIGINT          NOT NULL DEFAULT 0,
  create_req_id VARCHAR(64)     NULL COMMENT '建群幂等键（创建者 + 客户端请求 ID）；单聊和无幂等需求时为 NULL',
  created_at    BIGINT          NOT NULL,
  updated_at    BIGINT          NOT NULL COMMENT '任何变化都会更新，会话增量同步依赖此字段',
  PRIMARY KEY (cid),
  -- 唯一索引允许多个 NULL，因此单聊都写 NULL 时互不冲突。
  UNIQUE KEY uk_create_req (owner_uid, create_req_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='会话与 seq 计数器';

-- 只保存当前在群的成员；退群/被移除时删除该行，历史由 user_conversations.left_seq 记录。
CREATE TABLE channel_members (
  cid         VARCHAR(140)    NOT NULL COLLATE utf8mb4_bin,
  uid         VARCHAR(64)     NOT NULL COLLATE utf8mb4_bin,
  role        TINYINT         NOT NULL DEFAULT 1 COMMENT '1=成员 2=群管理员 3=群主',
  muted_until BIGINT          NOT NULL DEFAULT 0,
  inviter_uid VARCHAR(64)     NOT NULL DEFAULT '' COLLATE utf8mb4_bin,
  joined_seq  BIGINT UNSIGNED NOT NULL COMMENT '入群事件的 seq，成员只能看到此后的事件',
  joined_at   BIGINT          NOT NULL,
  PRIMARY KEY (cid, uid),
  KEY idx_uid (uid)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='群成员（仅群聊）';

CREATE TABLE user_conversations (
  uid            VARCHAR(64)     NOT NULL COLLATE utf8mb4_bin,
  cid            VARCHAR(140)    NOT NULL COLLATE utf8mb4_bin,
  conv_type      TINYINT         NOT NULL,
  peer_uid       VARCHAR(64)     NOT NULL DEFAULT '' COLLATE utf8mb4_bin COMMENT '单聊对方',
  joined_seq     BIGINT UNSIGNED NOT NULL DEFAULT 1 COMMENT '可见起点（入群时的 seq；单聊为 1）',
  left_seq       BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '0=仍在会话；>0=离开时的 seq，可见终点',
  clear_seq      BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '清空聊天记录时的 seq',
  read_seq       BIGINT UNSIGNED NOT NULL DEFAULT 0,
  read_msg_index BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT '已读到的 msg_count 位置',
  pinned         TINYINT         NOT NULL DEFAULT 0,
  pinned_at      BIGINT          NOT NULL DEFAULT 0,
  muted          TINYINT         NOT NULL DEFAULT 0 COMMENT '免打扰',
  created_at     BIGINT          NOT NULL,
  updated_at     BIGINT          NOT NULL,
  PRIMARY KEY (uid, cid),
  KEY idx_uid_updated (uid, updated_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='用户与会话的关系';

-- ============ 消息 ============

CREATE TABLE channel_events (
  cid          VARCHAR(140)    NOT NULL COLLATE utf8mb4_bin,
  seq          BIGINT UNSIGNED NOT NULL,
  type         SMALLINT        NOT NULL COMMENT '事件类型码 101~122',
  operator_uid VARCHAR(64)     NOT NULL DEFAULT '' COLLATE utf8mb4_bin,
  payload      MEDIUMBLOB      NOT NULL COMMENT 'Event protobuf（message.new 时包含完整 Message）',
  created_at   BIGINT          NOT NULL,
  PRIMARY KEY (cid, seq),
  KEY idx_created (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='会话事件（事实来源）';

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
  -- 幂等：同一发送者在同一会话的 client_msg_id 只会写入一次。
  UNIQUE KEY uk_client (cid, sender_uid, client_msg_id),
  KEY idx_created (created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='消息当前状态';

CREATE TABLE user_hidden_messages (
  uid        VARCHAR(64)     NOT NULL COLLATE utf8mb4_bin,
  cid        VARCHAR(140)    NOT NULL COLLATE utf8mb4_bin,
  seq        BIGINT UNSIGNED NOT NULL,
  created_at BIGINT          NOT NULL,
  PRIMARY KEY (uid, cid, seq)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='"仅自己删除"的消息';

-- ============ 系统 ============

CREATE TABLE janitor_progress (
  task       VARCHAR(64)  NOT NULL COMMENT '任务名，如 retention.messages',
  cursor_val VARCHAR(255) NOT NULL DEFAULT '' COMMENT '断点（最后处理到的主键）',
  run_id     VARCHAR(64)  NOT NULL DEFAULT '',
  updated_at BIGINT       NOT NULL,
  PRIMARY KEY (task)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='清理任务断点';

-- +goose Down

DROP TABLE IF EXISTS janitor_progress;
DROP TABLE IF EXISTS user_hidden_messages;
DROP TABLE IF EXISTS messages;
DROP TABLE IF EXISTS channel_events;
DROP TABLE IF EXISTS user_conversations;
DROP TABLE IF EXISTS channel_members;
DROP TABLE IF EXISTS channels;
DROP TABLE IF EXISTS user_events;
DROP TABLE IF EXISTS user_seqs;
DROP TABLE IF EXISTS devices;
DROP TABLE IF EXISTS users;
