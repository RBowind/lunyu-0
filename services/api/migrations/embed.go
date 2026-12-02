// Package migrations 嵌入可执行的迁移脚本，down 脚本只在人工回滚时使用。
package migrations

import "embed"

// Files 持有全部 up 迁移，按文件名排序执行。
//
//go:embed *.up.sql
var Files embed.FS
