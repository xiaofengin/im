// Package migrate 管理 MySQL 表结构迁移。
//
// 使用 pressly/goose 的注释格式，Up / Down 写在同一个文件里：
//
//	-- +goose Up
//	CREATE TABLE ...
//	-- +goose Down
//	DROP TABLE ...
//
// 选择 goose 而不是 golang-migrate 的原因是：sqlc 能直接解析 goose 格式的
// Up 段作为 schema 来源，不需要另外维护一份 schema.sql（两份 schema 迟早会不同步）。
//
// 迁移脚本内嵌在二进制里（server/migrations/*.sql），部署时不需要额外分发 SQL，
// 也不会出现「二进制版本与磁盘 SQL 目录不一致」。
//
// 单机部署用 `imserver --migrate=up`；K8s 部署放 initContainer 或 Job，
// 不要放在每个副本的启动流程里——多个副本并发迁移会互相锁表。
package migrate

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"

	mysqlDriver "github.com/go-sql-driver/mysql"
	"github.com/pressly/goose/v3"

	"github.com/xiaofeng/im/server/migrations"
)

// Migrator 是对 goose 的薄封装。
type Migrator struct {
	db *sql.DB
}

// New 打开 DSN 对应的数据库。
//
// DSN 与配置文件里的 mysql.dsn 相同；应用自己的连接**不**需要开 multiStatements，
// 这里也不用——goose 逐条执行语句，不像 golang-migrate 那样整段提交。
func New(dsn string) (*Migrator, error) {
	if dsn == "" {
		return nil, errors.New("migrate: DSN 不能为空")
	}
	if _, err := mysqlDriver.ParseDSN(dsn); err != nil {
		return nil, fmt.Errorf("migrate: 解析 DSN: %w", err)
	}
	db, err := sql.Open("mysql", dsn)
	if err != nil {
		return nil, fmt.Errorf("migrate: 连接数据库: %w", err)
	}
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: 数据库不可达: %w", err)
	}

	goose.SetBaseFS(migrations.FS)
	if err := goose.SetDialect("mysql"); err != nil {
		db.Close()
		return nil, fmt.Errorf("migrate: 设置方言: %w", err)
	}
	return &Migrator{db: db}, nil
}

// Up 执行全部待执行迁移。已是最新时返回 nil。
func (m *Migrator) Up() error {
	if err := goose.Up(m.db, "."); err != nil {
		return fmt.Errorf("migrate: 执行迁移: %w", err)
	}
	return nil
}

// Down 回滚全部迁移（开发与测试用，生产慎用）。
func (m *Migrator) Down() error {
	if err := goose.DownTo(m.db, ".", 0); err != nil {
		return fmt.Errorf("migrate: 回滚迁移: %w", err)
	}
	return nil
}

// Steps 执行 n 步迁移，n<0 表示回滚。
func (m *Migrator) Steps(n int) error {
	step := func() error {
		if n > 0 {
			return goose.UpByOne(m.db, ".")
		}
		return goose.Down(m.db, ".")
	}
	count := n
	if count < 0 {
		count = -count
	}
	for range count {
		if err := step(); err != nil {
			return fmt.Errorf("migrate: 执行 %d 步迁移: %w", n, err)
		}
	}
	return nil
}

// UpTo 迁移到指定版本。
func (m *Migrator) UpTo(version int64) error {
	if err := goose.UpTo(m.db, ".", version); err != nil {
		return fmt.Errorf("migrate: 迁移到版本 %d: %w", version, err)
	}
	return nil
}

// Version 返回当前版本；未执行过任何迁移时返回 0。
//
// goose 在「没有版本记录」时返回 -1，这里统一归一化成 0。
func (m *Migrator) Version() (version int64, err error) {
	v, err := goose.GetDBVersionContext(context.Background(), m.db)
	if err != nil {
		return 0, fmt.Errorf("migrate: 读取版本: %w", err)
	}
	if v < 0 {
		return 0, nil
	}
	return v, nil
}

// Status 把迁移状态写到 w（CLI 排查用）。
func (m *Migrator) Status(w io.Writer) error {
	goose.SetLogger(writerLogger{w: w})
	defer goose.SetLogger(goose.NopLogger())
	if err := goose.StatusContext(context.Background(), m.db, ".", goose.WithNoColor(true)); err != nil {
		return fmt.Errorf("migrate: 查询状态: %w", err)
	}
	return nil
}

// writerLogger 把 goose 的输出写到指定 writer，避免 CLI 输出被吞掉。
type writerLogger struct{ w io.Writer }

func (l writerLogger) Printf(format string, v ...any) { fmt.Fprintf(l.w, format+"\n", v...) }
func (l writerLogger) Fatalf(format string, v ...any) { fmt.Fprintf(l.w, format+"\n", v...) }

// Close 关闭数据库连接。
func (m *Migrator) Close() error {
	return m.db.Close()
}

// Files 返回内嵌的迁移脚本，供测试检查文件结构。
func Files() fs.FS { return migrations.FS }
