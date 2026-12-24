//go:build integration

// 迁移脚本的正向 / 反向执行验证。需要一个可用的 MySQL：
//
//	make dev-up
//	make test-integration
//
// 测试会**清空**目标库中的全部表（先 Down 再 Up），只能指向开发库。
package integration_test

import (
	"database/sql"
	"os"
	"testing"

	_ "github.com/go-sql-driver/mysql"

	"github.com/xiaofeng/im/server/internal/store/migrate"
)

const defaultDSN = "im:im123456@tcp(127.0.0.1:3306)/im?charset=utf8mb4&parseTime=true&loc=Local"

func dsn() string {
	if v := os.Getenv("IM_TEST_MYSQL_DSN"); v != "" {
		return v
	}
	return defaultDSN
}

func tables(t *testing.T, db *sql.DB) map[string]bool {
	t.Helper()
	rows, err := db.Query("SHOW TABLES")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()

	got := make(map[string]bool)
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			t.Fatal(err)
		}
		got[name] = true
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return got
}

func TestMigrateUpDownUp(t *testing.T) {
	m, err := migrate.New(dsn())
	if err != nil {
		t.Fatalf("连接数据库: %v（先执行 make dev-up）", err)
	}
	defer m.Close()

	// 从干净状态开始。
	if err := m.Down(); err != nil {
		t.Fatalf("Down: %v", err)
	}

	if v, err := m.Version(); err != nil || v != 0 {
		t.Fatalf("回滚后版本 = %d, err = %v, want 0", v, err)
	}

	// 正向执行。
	if err := m.Up(); err != nil {
		t.Fatalf("Up: %v", err)
	}
	v, err := m.Version()
	if err != nil {
		t.Fatal(err)
	}
	if v != 2 {
		t.Errorf("版本 = %d, want 2", v)
	}

	db, err := sql.Open("mysql", dsn())
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()

	got := tables(t, db)
	want := []string{
		"users", "devices", "user_seqs", "user_events",
		"channels", "channel_members", "user_conversations",
		"channel_events", "messages", "user_hidden_messages",
		"janitor_progress", "webhook_dead_letters",
	}
	for _, name := range want {
		if !got[name] {
			t.Errorf("Up 之后缺少表 %s", name)
		}
	}

	// 重复 Up 必须幂等（部署脚本会无条件执行）。
	if err := m.Up(); err != nil {
		t.Fatalf("重复 Up 应无操作: %v", err)
	}

	// 反向执行，表必须全部删掉。
	if err := m.Down(); err != nil {
		t.Fatalf("Down: %v", err)
	}
	got = tables(t, db)
	for _, name := range want {
		if got[name] {
			t.Errorf("Down 之后仍存在表 %s", name)
		}
	}
}
