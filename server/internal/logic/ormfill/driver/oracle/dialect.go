// oracle 方言档 (contrib drivers/oracle, 驱动注册名 "oracle"; contrib 不带连接驱动,
// gf 固定 sql.Open("oracle") —— 本子包额外导入 go-ora 注册同名 database/sql 驱动,
// 纯 Go 免 CGO/OCI 客户端; godror 注册名是 "godror" 与 gf 不匹配且需要 CGO):
// 双引号定界标识符 (gf 驱动 v2.10.6 起未覆写 GetChars, ORM 渲染标识符不带引号;
// 本档仍取双引号作为注入用引号, Oracle 接受双引号标识符), 单引号字符串、同引号
// 双写转义, 反斜杠无转义含义 (无二义, 不需拒绝)。q'…' Q 引号串的定界符可自定义
// ([ ] {} () <> 或任意单字符), 词法层无法安全配对 → 拒绝; N” 国别串按普通串配对。
// $ 是 Oracle 标识符合法字符 (V$SESSION), 字面量外出现 $ 不拒绝 (与 PG 的
// RejectMaskedDollar 相反)。
//
// DoFilter 把 ? 转成 :vN、LIMIT a,b 转成 ROWNUM 分页包装 (v2.10.6 起对语句前缀的
// 注释不敏感, 租户语境分页正常; 旧版还会删除 SQL 文本里的全部双引号并按首 token
// 嗅探分页)。驱动内部表结构查询把表名放在 '…' 字面量里 (USER_TAB_COLUMNS),
// 遮蔽后自然放行。
package oracle

import "hinay.cn/admin/internal/logic/ormfill"

// Dialect Oracle 方言档。
var Dialect = ormfill.Dialect{
	Name:             "oracle",
	QuoteLeft:        '"',
	QuoteRight:       '"',
	StringQuotes:     "'",
	RejectPrefixes:   "Qq",
	MetadataKeywords: []string{"SET"},
	TailKeywords:     ormfill.TailKeywords("OFFSET"),
}
