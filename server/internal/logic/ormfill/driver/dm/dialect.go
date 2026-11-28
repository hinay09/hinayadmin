// DM 达梦方言档 (contrib drivers/dm, 驱动注册名 "dm"): 双引号定界标识符 (内部连续两个
// 双引号转义, 官方《SQL 语言使用手册》), 单引号字符串、同引号双写转义; LIMIT 偏移量,记录数
// 为原生语法 (驱动不做 LIMIT 改写)。q'…'/E'…' 等前缀串的转义语义未经文档证实 → 拒绝;
// 兼容模式 (COMPATIBLE_MODE) 对反斜杠的影响未证实 → 普通串内反斜杠亦拒绝。驱动内部的
// 表结构查询把表名放在 '…' 字面量里 (ALL_TAB_COLUMNS), 遮蔽后自然放行。
package dm

import "hinay.cn/admin/internal/logic/ormfill"

// Dialect 达梦方言档。
var Dialect = ormfill.Dialect{
	Name:                   "dm",
	QuoteLeft:              '"',
	QuoteRight:             '"',
	StringQuotes:           "'",
	RejectPrefixes:         "EeQq",
	RejectBackslashInPlain: true,
	MetadataKeywords:       []string{"SHOW", "SET"},
	TailKeywords:           ormfill.TailKeywords("OFFSET", "WINDOW"),
}
