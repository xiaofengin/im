// Package migrations 内嵌全部 SQL 迁移脚本。
//
// 单独成包是因为 go:embed 只能嵌入当前包目录下的文件；
// internal/store/migrate 通过 FS 读取这里的脚本。
package migrations

import "embed"

// FS 是迁移脚本文件系统，命名格式 {版本号}_{名称}.{up|down}.sql。
//
//go:embed *.sql
var FS embed.FS
