-- 0002_webhook_dlq：Webhook 投递失败重试耗尽后的死信记录（P12-3）。

-- +goose Up

CREATE TABLE webhook_dead_letters (
  id         BIGINT UNSIGNED NOT NULL AUTO_INCREMENT,
  webhook_id VARCHAR(64)     NOT NULL COMMENT 'Webhook 订阅 ID',
  event_type SMALLINT        NOT NULL COMMENT '事件类型码，见 protocol.md §5',
  cid        VARCHAR(140)    NOT NULL DEFAULT '',
  seq        BIGINT UNSIGNED NOT NULL DEFAULT 0 COMMENT 'channel_seq 或 user_seq',
  payload    MEDIUMBLOB      NOT NULL COMMENT 'Event protobuf 原始字节',
  last_error VARCHAR(1024)   NOT NULL DEFAULT '',
  attempts   INT             NOT NULL DEFAULT 0,
  created_at BIGINT          NOT NULL,
  PRIMARY KEY (id),
  KEY idx_webhook_created (webhook_id, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_0900_ai_ci COMMENT='Webhook 死信记录';

-- +goose Down

DROP TABLE IF EXISTS webhook_dead_letters;
