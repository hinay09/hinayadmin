// dialect.go —— 方言档: 租户注入器识别 SQL 所需的最小语法集合。
//
// 注入器作用于"GoFrame 渲染完成、驱动 DoFilter 之前"的 SQL 文本 (此时占位符恒为 ?,
// 分页恒为 LIMIT), 因此各数据库的差异对词法层只体现为: 标识符用什么引号、字符串字面量
// 有哪些定界符与前缀、转义规则如何。词法函数一律经方言档取这些规则, 不内建任何具体
// 数据库的假设。
//
// 本文件只定义方言档的类型与共有词法方法; 各数据库的具体档位随自己的驱动子包提供
// (ormfill/driver/<方言>/dialect.go, 注册时经 Wrap 交给本包)。新增数据库 = 新增一个
// 驱动子包 (方言档 + Wrap 接线) + 配套全形态用例 (允许/放行/fail-close), 改写逻辑不动。
// 方言档不只是"换个引号": 字面量规则若与目标库实际语义不一致, maskLiterals 会把真实
// 代码当字面量抹掉, 白名单表随之"消失", 整条语句被原样放行 (fail-open 而非 fail-close),
// 因此每份档位都必须配套自己的全形态用例才能登记。
//
// 词法层之外、方言档管不到的数据库差异 (部署前提):
//   - 建表基线 manifest/sql/init.sql 只有 MySQL 版, 其余库需自行转换;
//   - gf 达梦驱动 DoFilter 会把含 GROUP_CONCAT/INDEX 字样的未加引号标识符改写为保留字
//     形态 (上游行为) —— 业务列/索引名不要含 index 字样 (旧版驱动还会删除全部双引号,
//     v2.10.6 起不再删);
//   - PG 假定 standard_conforming_strings=on (9.1+ 默认); 达梦假定默认兼容模式。
package ormfill

import (
	"slices"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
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

// TailKeywords 构造方言档的尾部子句关键词表: 各方言共有的基线 + extra 追加项。
func TailKeywords(extra ...string) []string {
	return append(slices.Clone(tailKeywordsBase), extra...)
}

// validate 方言档完整性校验 (注册时调用): 引号与定界符缺失会让词法层把带引号的真实
// 语句放行 (fail-open), 关键词缺失会让无 WHERE 的语句找不到注入点 —— 都必须在注册时
// 暴露而不是静默生效。
func (d Dialect) validate() error {
	switch {
	case d.Name == "":
		return gerror.New("方言档无效: Name 为空")
	case d.QuoteLeft == 0 || d.QuoteRight == 0:
		return gerror.New("方言档无效: 标识符引号为空")
	case d.StringQuotes == "":
		return gerror.New("方言档无效: 字符串定界符为空")
	case len(d.TailKeywords) == 0:
		return gerror.New("方言档无效: 尾部子句关键词为空")
	case len(d.MetadataKeywords) == 0:
		return gerror.New("方言档无效: 元数据语句关键词为空")
	}
	return nil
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
