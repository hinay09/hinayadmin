// MSSQL (SQL Server) 方言档 (contrib drivers/mssql, 驱动注册名 "mssql"; 连接驱动
// go-mssqldb 由 contrib 自带, sql.Open("sqlserver")): 双引号定界标识符 (gf 驱动
// GetChars 返回双引号, 对应 QUOTED_IDENTIFIER ON 语义), 单引号字符串、同引号双写
// 转义, 反斜杠无转义含义 (无二义, 不需拒绝)。双引号是标识符引号 (不遮蔽), 内容
// 保持可见; 边界: 不要把 QUOTED_IDENTIFIER 关成 OFF (那时双引号变字符串, 与本档
// 假设冲突)。方括号 [x] 也是 T-SQL 合法标识符引号, 但本档只认双引号 —— 手写方括号
// 形态的表名无法被还原: SELECT 走"FROM/JOIN 后无表名"拒绝 (fail-close), 写路径
// 请勿手写方括号 (ORM 生成的恒为双引号, 不受影响)。
//
// DoFilter 把 ? 转成 @pN、LIMIT a,b 转成 OFFSET a ROWS FETCH NEXT b ROWS ONLY
// (v2.10.6 起对语句前缀的注释不敏感, 租户语境分页正常; 旧版按首 token 嗅探会被
// 注释打断)。驱动内部表结构查询把表名放在 '…' 字面量里 (TableFields), 遮蔽后自然放行。
package mssql

import "hinay.cn/admin/internal/logic/ormfill"

// Dialect MSSQL 方言档。
var Dialect = ormfill.Dialect{
	Name:             "mssql",
	QuoteLeft:        '"',
	QuoteRight:       '"',
	StringQuotes:     "'",
	MetadataKeywords: []string{"SET"},
	TailKeywords:     ormfill.TailKeywords("OFFSET", "WINDOW"),
}
