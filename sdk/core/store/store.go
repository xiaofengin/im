// Package store 提供按用户隔离的 SQLite 本地存储、迁移与批量事务。
package store

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"time"

	_ "modernc.org/sqlite"
)

const schemaVersion = 1

// Store 是一个 UID 独立数据库。写事务串行执行，读取由 database/sql 管理。
type Store struct {
	db        *sql.DB
	path      string
	writeMu   sync.Mutex
	closeOnce sync.Once
	closeErr  error
}

// Open 打开 {dataDir}/{sha256(uid)}/im.db，并执行前向迁移。
func Open(ctx context.Context, dataDir, uid string) (*Store, error) {
	if dataDir == "" || uid == "" {
		return nil, errors.New("store: dataDir 与 uid 不能为空")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	hash := fmt.Sprintf("%x", sha256.Sum256([]byte(uid)))
	dir := filepath.Join(dataDir, hash)
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("store: 创建用户数据目录: %w", err)
	}
	path := filepath.Join(dir, "im.db")
	dsn := (&url.URL{
		Scheme: "file", Path: path,
		RawQuery: "_pragma=journal_mode%3dWAL&_pragma=busy_timeout%3d5000&_pragma=foreign_keys%3dON&_pragma=synchronous%3dNORMAL",
	}).String()
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("store: 打开 SQLite: %w", err)
	}
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)
	s := &Store{db: db, path: path}
	if err := s.WithTx(ctx, func(tx *sql.Tx) error { return migrate(ctx, tx) }); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Path 返回当前数据库文件路径。
func (s *Store) Path() string {
	if s == nil {
		return ""
	}
	return s.path
}

// WithTx 在一个写事务中执行 fn。任何错误或 context 取消都会回滚。
func (s *Store) WithTx(ctx context.Context, fn func(*sql.Tx) error) error {
	if s == nil || s.db == nil || fn == nil {
		return errors.New("store: 数据库或事务函数未初始化")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	s.writeMu.Lock()
	defer s.writeMu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: 开启事务: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: 提交事务: %w", err)
	}
	return nil
}

func migrate(ctx context.Context, tx *sql.Tx) error {
	if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS meta (key TEXT PRIMARY KEY, value TEXT NOT NULL)`); err != nil {
		return fmt.Errorf("store: 创建 meta: %w", err)
	}
	var raw string
	err := tx.QueryRowContext(ctx, `SELECT value FROM meta WHERE key='schema_version'`).Scan(&raw)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("store: 读取 schema_version: %w", err)
	}
	version := 0
	if raw != "" {
		version, err = strconv.Atoi(raw)
		if err != nil {
			return fmt.Errorf("store: 非法 schema_version %q: %w", raw, err)
		}
	}
	if version > schemaVersion {
		return fmt.Errorf("store: 数据库版本 %d 高于当前版本 %d", version, schemaVersion)
	}
	if version == schemaVersion {
		return nil
	}
	if version != 0 {
		return fmt.Errorf("store: 不支持的数据库版本 %d", version)
	}
	if _, err := tx.ExecContext(ctx, baseSchema); err != nil {
		return fmt.Errorf("store: 执行 schema v1 迁移: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO meta(key,value) VALUES('schema_version','1')
		ON CONFLICT(key) DO UPDATE SET value=excluded.value`); err != nil {
		return fmt.Errorf("store: 写入 schema_version: %w", err)
	}
	return nil
}

// Close 关闭数据库，可重复调用。
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	s.closeOnce.Do(func() { s.closeErr = s.db.Close() })
	return s.closeErr
}

// Destroy 关闭并删除当前用户的数据库及 WAL 文件，用于主动登出清理本地数据。
func (s *Store) Destroy() error {
	if s == nil {
		return nil
	}
	path := s.path
	if err := s.Close(); err != nil {
		return err
	}
	var errs []error
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if err := os.Remove(path + suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	return errors.Join(errs...)
}

// Meta 读取键值配置。
func (s *Store) Meta(ctx context.Context, key string) (string, error) {
	if s == nil || s.db == nil {
		return "", errors.New("store: 数据库未初始化")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	var value string
	if err := s.db.QueryRowContext(ctx, `SELECT value FROM meta WHERE key=?`, key).Scan(&value); err != nil {
		return "", fmt.Errorf("store: 读取 meta %s: %w", key, err)
	}
	return value, nil
}

// SetMeta 在单事务中写入键值配置。
func (s *Store) SetMeta(ctx context.Context, key, value string) error {
	return s.SetMetaBatch(ctx, map[string]string{key: value})
}

// SetMetaBatch 在同一事务中写入全部键值。
func (s *Store) SetMetaBatch(ctx context.Context, values map[string]string) error {
	return s.WithTx(ctx, func(tx *sql.Tx) error {
		keys := make([]string, 0, len(values))
		for key := range values {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			if _, err := tx.ExecContext(ctx, `INSERT INTO meta(key,value) VALUES(?,?)
				ON CONFLICT(key) DO UPDATE SET value=excluded.value`, key, values[key]); err != nil {
				return fmt.Errorf("store: 写入 meta %s: %w", key, err)
			}
		}
		return nil
	})
}

// Ping 检查数据库可用性。
func (s *Store) Ping(ctx context.Context) error {
	if s == nil || s.db == nil {
		return errors.New("store: 数据库未初始化")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	return s.db.PingContext(ctx)
}

func nonNilContext(ctx context.Context) context.Context {
	if ctx == nil {
		return context.Background()
	}
	return ctx
}

// nowMillis 供后续事件写入统一生成毫秒时间戳。
func nowMillis() int64 { return time.Now().UnixMilli() }

const baseSchema = `
CREATE TABLE conversations (
  cid TEXT PRIMARY KEY,
  type INTEGER NOT NULL,
  name TEXT NOT NULL DEFAULT '',
  avatar TEXT NOT NULL DEFAULT '',
  peer_uid TEXT NOT NULL DEFAULT '',
  status INTEGER NOT NULL DEFAULT 1,
  owner_uid TEXT NOT NULL DEFAULT '',
  member_count INTEGER NOT NULL DEFAULT 0,
  mute_all INTEGER NOT NULL DEFAULT 0,
  invite_mode INTEGER NOT NULL DEFAULT 1,
  notice TEXT NOT NULL DEFAULT '',
  extra BLOB,
  my_role INTEGER NOT NULL DEFAULT 0,
  my_muted_until INTEGER NOT NULL DEFAULT 0,
  "left" INTEGER NOT NULL DEFAULT 0,
  max_seq INTEGER NOT NULL DEFAULT 0,
  synced_seq INTEGER NOT NULL DEFAULT 0,
  start_seq INTEGER NOT NULL DEFAULT 1,
  msg_count INTEGER NOT NULL DEFAULT 0,
  read_seq INTEGER NOT NULL DEFAULT 0,
  read_msg_index INTEGER NOT NULL DEFAULT 0,
  peer_read_seq INTEGER NOT NULL DEFAULT 0,
  clear_seq INTEGER NOT NULL DEFAULT 0,
  pinned INTEGER NOT NULL DEFAULT 0,
  pinned_at INTEGER NOT NULL DEFAULT 0,
  muted INTEGER NOT NULL DEFAULT 0,
  last_msg_seq INTEGER NOT NULL DEFAULT 0,
  last_msg_at INTEGER NOT NULL DEFAULT 0,
  updated_at INTEGER NOT NULL
);
CREATE INDEX idx_conv_order ON conversations (pinned DESC, pinned_at DESC, last_msg_at DESC);

CREATE TABLE messages (
  cid TEXT NOT NULL,
  seq INTEGER NOT NULL,
  local_id INTEGER PRIMARY KEY AUTOINCREMENT,
  msg_id INTEGER NOT NULL DEFAULT 0,
  client_msg_id TEXT NOT NULL,
  sender_uid TEXT NOT NULL,
  type INTEGER NOT NULL,
  content BLOB,
  status INTEGER NOT NULL,
  send_status INTEGER NOT NULL,
  version INTEGER NOT NULL DEFAULT 0,
  msg_index INTEGER NOT NULL DEFAULT 0,
  hidden INTEGER NOT NULL DEFAULT 0,
  local_extra BLOB,
  edited_at INTEGER NOT NULL DEFAULT 0,
  created_at INTEGER NOT NULL,
  UNIQUE (client_msg_id, sender_uid, cid)
);
CREATE UNIQUE INDEX idx_msg_seq ON messages (cid, seq) WHERE seq > 0;
CREATE INDEX idx_msg_order ON messages (cid, seq, local_id);

CREATE VIRTUAL TABLE messages_fts USING fts5(
  text,
  cid UNINDEXED,
  local_id UNINDEXED,
  tokenize = 'trigram'
);

CREATE TABLE history_gaps (
  cid TEXT NOT NULL,
  from_seq INTEGER NOT NULL,
  to_seq INTEGER NOT NULL,
  PRIMARY KEY (cid, from_seq)
);

CREATE TABLE users (
  uid TEXT PRIMARY KEY,
  nickname TEXT NOT NULL DEFAULT '',
  avatar TEXT NOT NULL DEFAULT '',
  extra BLOB,
  updated_at INTEGER NOT NULL,
  fetched_at INTEGER NOT NULL
);

CREATE TABLE group_members (
  cid TEXT NOT NULL,
  uid TEXT NOT NULL,
  role INTEGER NOT NULL,
  muted_until INTEGER NOT NULL DEFAULT 0,
  inviter_uid TEXT NOT NULL DEFAULT '',
  joined_at INTEGER NOT NULL,
  PRIMARY KEY (cid, uid)
);
`
