// PG 方言档 (contrib drivers/pgsql, 驱动注册名 "pgsql"): 双引号标识标识符,
// 单引号字符串, 标准串不转义 (standard_conforming_strings=on, 9.1+ 默认) —— E'…' 串
// 内反斜杠转义, 由 EscapePrefixes 单独处理。美元引号 ($$…$$/$tag$…) 与 $n 手写占位符
// 无法安全配对 → 拒绝; 普通串内反斜杠语义随服务器设置二义 → 拒绝。驱动把表名放在
// '…'::regclass 等字面量里 (TableFields), 遮蔽后自然放行。
package pgsql

import "hinay.cn/admin/internal/logic/ormfill"

// Dialect PostgreSQL 方言档。
var Dialect = ormfill.Dialect{
	Name:                   "pgsql",
	QuoteLeft:              '"',
	QuoteRight:             '"',
	StringQuotes:           "'",
	EscapePrefixes:         "Ee",
	RejectMaskedDollar:     true,
	RejectBackslashInPlain: true,
	MetadataKeywords:       []string{"SHOW", "SET"},
	TailKeywords:           ormfill.TailKeywords("OFFSET", "WINDOW"),
}
