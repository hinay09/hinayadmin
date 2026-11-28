// MySQL / MariaDB 方言档 (contrib drivers/mysql): 默认 sql_mode 语义 ——
// 反引号标识标识符, 单引号与双引号均可作字符串定界, 反斜杠转义。
// 边界: 开启 ANSI_QUOTES 后双引号变为标识符引号, 与本档"双引号 = 字符串"的假设冲突,
// 部署时不要开启 (否则带双引号标识符的语句会被当作字面量遮蔽)。
package mysql

import "hinay.cn/admin/internal/logic/ormfill"

// Dialect MySQL 方言档。
var Dialect = ormfill.Dialect{
	Name:             "mysql",
	QuoteLeft:        '`',
	QuoteRight:       '`',
	StringQuotes:     `'"`,
	BackslashEscape:  true,
	MetadataKeywords: []string{"SHOW", "DESC", "DESCRIBE", "SET"},
	TailKeywords: ormfill.TailKeywords(
		"LOCK IN SHARE MODE", "PROCEDURE", // MySQL 特有尾部形态
	),
}
