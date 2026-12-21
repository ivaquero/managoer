// Package migrations 内嵌 PostgreSQL 迁移脚本，由 internal/platform 的迁移器按文件名顺序执行。
package migrations

import "embed"

// FS 保存所有 *.sql 迁移文件。
//
//go:embed *.sql
var FS embed.FS
