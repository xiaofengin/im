package migrate_test

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/xiaofeng/im/server/internal/store/migrate"
)

// 文档 §2.1 列出的全部表必须都在迁移脚本里建出来。
func TestSchemaCoversAllTables(t *testing.T) {
	want := []string{
		"users", "devices", "user_seqs", "user_events",
		"channels", "channel_members", "user_conversations",
		"channel_events", "messages", "user_hidden_messages",
		"janitor_progress",
	}
	sql := readAll(t)
	for _, table := range want {
		if !strings.Contains(sql, "CREATE TABLE "+table+" (") {
			t.Errorf("迁移脚本缺少表 %s", table)
		}
		// 回滚脚本必须删掉同一张表，否则 down 之后会残留。
		if !strings.Contains(sql, "DROP TABLE IF EXISTS "+table+";") {
			t.Errorf("回滚段缺少 DROP TABLE %s", table)
		}
	}
}

// 外键会让后续按 cid/uid 分库变得困难，设计上明确不用。
func TestNoForeignKeys(t *testing.T) {
	if strings.Contains(strings.ToUpper(readAll(t)), "FOREIGN KEY") {
		t.Error("迁移脚本不应使用外键（见 database.md §1）")
	}
}

// goose 要求每个文件都有 Up 与 Down 段，且顺序固定。
func TestGooseSections(t *testing.T) {
	sql := readAll(t)
	up := strings.Index(sql, "-- +goose Up")
	down := strings.Index(sql, "-- +goose Down")
	if up < 0 || down < 0 {
		t.Fatal("迁移文件必须同时包含 -- +goose Up 与 -- +goose Down")
	}
	if up > down {
		t.Error("-- +goose Up 必须在 -- +goose Down 之前")
	}
}

// 命名必须是 goose 能识别的 {版本}_{名称}.sql。
func TestMigrationFileNaming(t *testing.T) {
	entries, err := fs.ReadDir(migrate.Files(), ".")
	if err != nil {
		t.Fatal(err)
	}
	var count int
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		count++
		name := strings.TrimSuffix(e.Name(), ".sql")
		parts := strings.SplitN(name, "_", 2)
		if len(parts) != 2 || len(parts[0]) < 1 {
			t.Errorf("迁移文件名 %q 不符合 {版本}_{名称}.sql", e.Name())
		}
		for _, c := range parts[0] {
			if c < '0' || c > '9' {
				t.Errorf("迁移文件 %q 的版本号必须是数字", e.Name())
			}
		}
	}
	if count == 0 {
		t.Fatal("没有找到任何迁移脚本")
	}
}

// 幂等相关的唯一键必须存在，否则重复发送/重复建群会产生脏数据。
func TestCriticalIndexes(t *testing.T) {
	sql := readAll(t)
	for _, idx := range []string{
		"UNIQUE KEY uk_client (cid, sender_uid, client_msg_id)",
		"UNIQUE KEY uk_msg_id (msg_id)",
		"UNIQUE KEY uk_create_req (owner_uid, create_req_id)",
	} {
		if !strings.Contains(sql, idx) {
			t.Errorf("缺少关键唯一索引: %s", idx)
		}
	}
}

func readAll(t *testing.T) string {
	t.Helper()
	entries, err := fs.ReadDir(migrate.Files(), ".")
	if err != nil {
		t.Fatal(err)
	}
	var sb strings.Builder
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		data, err := fs.ReadFile(migrate.Files(), e.Name())
		if err != nil {
			t.Fatal(err)
		}
		sb.Write(data)
		sb.WriteString("\n")
	}
	return sb.String()
}
