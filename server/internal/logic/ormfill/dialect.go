// dialect.go —— 方言档: 租户注入器识别 SQL 所需的最小语法集合。
//
// 注入器作用于"GoFrame 渲染完成、驱动 DoFilter 之前"的 SQL 文本 (此时占位符恒为 ?,
// 分页恒为 LIMIT), 因此各数据库的差异对词法层只体现为: 标识符用什么引号、字符串字面量
// 有哪些定界符与前缀、转义规则如何。词法函数一律经方言档取这些规则, 不内建任何具体
// 数据库的假设。
//
// 新增数据库 = 新增一份方言档 (登记进 dialects) + 对应的 ormfill/driver 子包, 改写逻辑不动。
// 但方言档不只是"换个引号": 字面量规则若与目标库实际语义不一致, maskLiterals 会把真实
// 代码当字面量抹掉, 白名单表随之"消失", 整条语句被原样放行 (fail-open 而非 fail-close)。
// 每个方言档都必须配套自己的全形态用例 (允许/放行/fail-close) 才能登记。
//
// 词法层之外、方言档管不到的数据库差异 (部署前提):
//   - 建表基线 manifest/sql/init.sql 只有 MySQL 版, 其余库需自行转换;
//   - gf 达梦驱动 DoFilter 会删 SQL 文本里的全部双引号、并把含 INDEX 字样的标识符改写
//     成 "INDEX" 形态 (上游行为) —— 业务列/索引名不要含 index 字样;
//   - PG 假定 standard_conforming_strings=on (9.1+ 默认); 达梦假定默认兼容模式。
package ormfill

import (
	"slices"
	"strings"
)

// Dialect 方言档。
type Dialect struct {
	// Name 驱动类型名, 与 database.*.type 及 gdb.Register 使用的名字一致。
	Name string

	// QuoteLeft / QuoteRight 标识符引号 (单个 ASCII 字节, 词法层逐字节比较);
	// 两侧相同为对称引号 (`x` / "x"), 不同为括号式 ([x])。
	QuoteLeft  byte
	QuoteRight byte

	// StringQuotes 字符串字面量定界符集合 (如 "'" 或 `'"`)。
	// 不在集合内的引号 (如 PG 的 ") 视为标识符引号, 内容保持可见供白名单扫描。
	StringQuotes string

	// BackslashEscape 字符串字面量内反斜杠是否为转义符 (MySQL 系)。
	BackslashEscape bool

	// EscapePrefixes 紧邻字符串定界符前的独立字母前缀 (词边界), 使该字面量按反斜杠
	// 转义处理 (PG 的 E'…': 标准串不转义、E 串转义, 两态并存)。
	EscapePrefixes string

	// RejectPrefixes 无法安全识别其转义语义的引号前缀字母 (达梦的 q'…'/E'…' 未经文档
	// 证实) —— 出现即拒绝, 宁拒勿猜。
	RejectPrefixes string

	// RejectMaskedDollar 遮蔽后语句仍含 '$' 时拒绝 (PG 的 $$…$$ 美元引号与 $n 手写
	// 占位符: 前者内部的奇数个单引号会打乱配对把真实代码遮掉, fail-open 方向)。
	RejectMaskedDollar bool

	// RejectBackslashInPlain 普通字面量内出现反斜杠即拒绝 (PG/达梦: 反斜杠是否转义
	// 取决于服务器设置/兼容模式, 无法从语句文本判定 —— 二义即拒)。
	RejectBackslashInPlain bool

	// MetadataKeywords 首关键词为这些元数据语句时原样放行 (SHOW/PRAGMA 等: 不返回
	// 租户业务行)。驱动内部的表结构查询也靠这里放行 (SQLite 的 PRAGMA TABLE_INFO)。
	MetadataKeywords []string

	// TailKeywords WHERE 之后的尾部子句关键词 (注入点兜底定位: 无 WHERE 时在其前插入
	// WHERE)。注入器见到的恒是 LIMIT 形态 (LIMIT 改写发生在驱动 DoFilter, 位于本层之后)。
	TailKeywords []string
}

// tailKeywordsBase 各方言共有的尾部子句关键词 (LIMIT 转换前的形态)。
var tailKeywordsBase = []string{
	"ORDER BY", "GROUP BY", "HAVING", "LIMIT",
	"FOR UPDATE", "FOR SHARE",
}

// MySQL MySQL / MariaDB 方言档 (contrib drivers/mysql): 默认 sql_mode 语义 ——
// 反引号标识标识符, 单引号与双引号均可作字符串定界, 反斜杠转义。
// 边界: 开启 ANSI_QUOTES 后双引号变为标识符引号, 与本档"双引号 = 字符串"的假设冲突,
// 部署时不要开启 (否则带双引号标识符的语句会被当作字面量遮蔽)。
var MySQL = Dialect{
	Name:             "mysql",
	QuoteLeft:        '`',
	QuoteRight:       '`',
	StringQuotes:     `'"`,
	BackslashEscape:  true,
	MetadataKeywords: []string{"SHOW", "DESC", "DESCRIBE", "SET"},
	TailKeywords: append(slices.Clone(tailKeywordsBase),
		"LOCK IN SHARE MODE", "PROCEDURE", // MySQL 特有尾部形态
	),
}

// PostgreSQL PG 方言档 (contrib drivers/pgsql, 驱动注册名 "pgsql"): 双引号标识标识符,
// 单引号字符串, 标准串不转义 (standard_conforming_strings=on, 9.1+ 默认) —— E'…' 串
// 内反斜杠转义, 由 EscapePrefixes 单独处理。美元引号 ($$…$$/$tag$…) 与 $n 手写占位符
// 无法安全配对 → 拒绝; 普通串内反斜杠语义随服务器设置二义 → 拒绝。驱动把表名放在
// '…'::regclass 等字面量里 (TableFields), 遮蔽后自然放行。
var PostgreSQL = Dialect{
	Name:                   "pgsql",
	QuoteLeft:              '"',
	QuoteRight:             '"',
	StringQuotes:           "'",
	EscapePrefixes:         "Ee",
	RejectMaskedDollar:     true,
	RejectBackslashInPlain: true,
	MetadataKeywords:       []string{"SHOW", "SET"},
	TailKeywords:           append(slices.Clone(tailKeywordsBase), "OFFSET", "WINDOW"),
}

// SQLite 方言档 (contrib drivers/sqlite): gf 驱动用反引号引用标识符; 单引号字符串,
// 转义只有同引号双写, 反斜杠无转义含义 (无二义, 不需拒绝)。双引号在 SQLite 是标识符
// 引号 (不遮蔽) —— 服务端把无法解析为标识符的 "…" 降级为字符串是上下文相关的容错,
// 按标识符处理使内容可见, 差异只会走向"多拒" (fail-close)。PRAGMA 进元数据放行,
// 否则驱动自己的 PRAGMA TABLE_INFO(`表`) 在租户语境下会被拒 (表名可见)。
var SQLite = Dialect{
	Name:             "sqlite",
	QuoteLeft:        '`',
	QuoteRight:       '`',
	StringQuotes:     "'",
	MetadataKeywords: []string{"PRAGMA", "SHOW", "SET"},
	TailKeywords:     append(slices.Clone(tailKeywordsBase), "OFFSET", "WINDOW"),
}

// DM 达梦方言档 (contrib drivers/dm, 驱动注册名 "dm"): 双引号定界标识符 (内部连续两个
// 双引号转义, 官方《SQL 语言使用手册》), 单引号字符串、同引号双写转义; LIMIT 偏移量,记录数
// 为原生语法 (驱动不做 LIMIT 改写)。q'…'/E'…' 等前缀串的转义语义未经文档证实 → 拒绝;
// 兼容模式 (COMPATIBLE_MODE) 对反斜杠的影响未证实 → 普通串内反斜杠亦拒绝。驱动内部的
// 表结构查询把表名放在 '…' 字面量里 (ALL_TAB_COLUMNS), 遮蔽后自然放行。
var DM = Dialect{
	Name:                   "dm",
	QuoteLeft:              '"',
	QuoteRight:             '"',
	StringQuotes:           "'",
	RejectPrefixes:         "EeQq",
	RejectBackslashInPlain: true,
	MetadataKeywords:       []string{"SHOW", "SET"},
	TailKeywords:           append(slices.Clone(tailKeywordsBase), "OFFSET", "WINDOW"),
}

// dialects 已实现的方言档 (键 = 驱动类型名)。Wrap 只接受这里登记过的类型。
var dialects = map[string]Dialect{
	MySQL.Name:      MySQL,
	PostgreSQL.Name: PostgreSQL,
	SQLite.Name:     SQLite,
	DM.Name:         DM,
}

// quoteWord 用标识符引号包裹一个词。
func (d Dialect) quoteWord(word string) string {
	return string(d.QuoteLeft) + word + string(d.QuoteRight)
}

// quoteColumn 引用列; alias 非空时带别名限定 (alias.column)。
func (d Dialect) quoteColumn(alias, column string) string {
	if alias == "" {
		return d.quoteWord(column)
	}
	return d.quoteWord(alias) + "." + d.quoteWord(column)
}

// isStringQuote c 是否为字符串字面量定界符。
func (d Dialect) isStringQuote(c byte) bool {
	return strings.IndexByte(d.StringQuotes, c) >= 0
}

// stringPrefixKind 判断 b[quoteAt] 处的字符串定界符是否带字母前缀 (如 E'…' 的 E),
// 前缀必须是独立词 (前一字符非标识符字符)。返回该前缀字母的归类。
const (
	prefixNone   = 0 // 无前缀或前缀不在登记集合
	prefixEscape = 1 // EscapePrefixes: 该字面量按反斜杠转义处理
	prefixReject = 2 // RejectPrefixes: 无法识别, 拒绝
)

func (d Dialect) stringPrefixKind(b []byte, quoteAt int) int {
	if quoteAt == 0 {
		return prefixNone
	}
	c := b[quoteAt-1]
	if !isIdentLetter(c) {
		return prefixNone
	}
	if quoteAt >= 2 && isIdentChar(b[quoteAt-2]) {
		return prefixNone // 前缀是更长标识符的一部分 (如 name'…' 不可能, col_N'…' 防御)
	}
	if strings.IndexByte(d.EscapePrefixes, c) >= 0 {
		return prefixEscape
	}
	if strings.IndexByte(d.RejectPrefixes, c) >= 0 {
		return prefixReject
	}
	return prefixNone
}

// isIdentLetter 字母 (标识符字符中除数字/下划线/$ 的部分, 用于前缀判定)。
func isIdentLetter(c byte) bool {
	return (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z')
}

// isMetadataKeyword 首关键词是否为方言登记的元数据语句关键词。
func (d Dialect) isMetadataKeyword(head string) bool {
	return slices.Contains(d.MetadataKeywords, head)
}

// normalizeTable 还原驱动层收到的表名为裸表名 (白名单登记的是裸表名)。
// Model 创建时表名已经过 QuotePrefixTableName 处理 (gdb_model.go:130), 到达驱动层时
// 形如 "`sys_config`"、"`schema`.`sys_config`"、"`sys_config` AS u" 或 "`sys_config` u"
// (Model("tbl alias") 裸别名形态, gdb 只给表名加引号)。引号字符取自方言档;
// 切序为 AS 别名 → 库名前缀末段 → 裸别名首 token —— 先切库名再切空白,
// "库名.表名 别名" 与库名含空格的形态都不会误伤。不做这步还原会永久 miss。
func (d Dialect) normalizeTable(table string) string {
	t := strings.ReplaceAll(table, string(d.QuoteLeft), "")
	if d.QuoteRight != d.QuoteLeft {
		t = strings.ReplaceAll(t, string(d.QuoteRight), "")
	}
	if i := strings.Index(strings.ToUpper(t), " AS "); i >= 0 {
		t = t[:i]
	}
	if i := strings.LastIndex(t, "."); i >= 0 {
		t = t[i+1:]
	}
	if i := strings.IndexAny(t, " \t\r\n"); i >= 0 {
		t = t[:i]
	}
	return t
}
