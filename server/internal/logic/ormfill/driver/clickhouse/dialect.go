// ClickHouse 方言档 (contrib drivers/clickhouse, 驱动注册名 "clickhouse"; contrib
// 不带连接驱动, gf 固定 sql.Open("clickhouse") —— 本子包额外导入 clickhouse-go/v2
// 注册同名 database/sql 驱动, 纯 Go): gf 驱动未覆写 GetChars (Core 默认空引号,
// ORM 渲染标识符不带引号), 本档取 ClickHouse 原生反引号作为注入用引号 (ClickHouse
// 同时接受反引号与双引号标识符)。单引号字符串, 反斜杠是转义符 (\n \t \\ 等, 类
// MySQL 语义)。驱动内部表结构查询把表名放在 '…' 字面量里 (system.columns), 遮蔽后
// 自然放行。
package clickhouse

import "hinay.cn/admin/internal/logic/ormfill"

// Dialect ClickHouse 方言档。
var Dialect = ormfill.Dialect{
	Name:             "clickhouse",
	QuoteLeft:        '`',
	QuoteRight:       '`',
	StringQuotes:     "'",
	BackslashEscape:  true,
	MetadataKeywords: []string{"SHOW", "DESC", "DESCRIBE", "SET"}, // SHOW TABLES / DESCRIBE TABLE
	TailKeywords: ormfill.TailKeywords(
		"OFFSET", "WINDOW", "SETTINGS", "FORMAT", // ClickHouse 特有尾部形态
	),
}
