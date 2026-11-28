// SQLite 方言档 (contrib drivers/sqlite): gf 驱动用反引号引用标识符; 单引号字符串,
// 转义只有同引号双写, 反斜杠无转义含义 (无二义, 不需拒绝)。双引号在 SQLite 是标识符
// 引号 (不遮蔽) —— 服务端把无法解析为标识符的 "…" 降级为字符串是上下文相关的容错,
// 按标识符处理使内容可见, 差异只会走向"多拒" (fail-close)。PRAGMA 进元数据放行,
// 否则驱动自己的 PRAGMA TABLE_INFO(`表`) 在租户语境下会被拒 (表名可见)。
package sqlite

import "hinay.cn/admin/internal/logic/ormfill"

// Dialect SQLite 方言档。
var Dialect = ormfill.Dialect{
	Name:             "sqlite",
	QuoteLeft:        '`',
	QuoteRight:       '`',
	StringQuotes:     "'",
	MetadataKeywords: []string{"PRAGMA", "SHOW", "SET"},
	TailKeywords:     ormfill.TailKeywords("OFFSET", "WINDOW"),
}
