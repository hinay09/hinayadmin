// dialect_test.go —— 方言档与方言可插拔性测试 (外部测试包)。
//
// 真实方言 (MySQL/PostgreSQL/SQLite/DM) 与两份"仅测试用"的引号方言 (双引号、方括号)
// 一起进金丝雀矩阵: 同一批 SQL 形态在各方言下各跑一遍, 期望输出由 MySQL 基线逐字符
// 换算引号得到, 结构必须完全一致 —— 用意是钉死"词法层不再内建任何具体数据库的引号
// 假设": 改写路径里只要残留一处写死的反引号, 这组用例立刻失败。
//
// 真实方言档随驱动子包提供 (ormfill/driver/<方言>/dialect.go), 外部测试包可以直接
// 导入它们 —— 包内测试文件做不到 (import-cycle-in-test 限制), 这是本文件挂在
// ormfill_test 而非 ormfill 的原因; 未导出词法层经 export_test.go 桥接访问。
// 两份测试方言不注册为驱动, 只用于验证引号可插拔本身; 各真实方言额外的转义/前缀/
// 元数据差异由 TestDialectAdversarial 单独覆盖。
package ormfill_test

import (
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"hinay.cn/admin/internal/logic/ormfill"

	ormclickhouse "hinay.cn/admin/internal/logic/ormfill/driver/clickhouse"
	ormdm "hinay.cn/admin/internal/logic/ormfill/driver/dm"
	ormmssql "hinay.cn/admin/internal/logic/ormfill/driver/mssql"
	ormmysql "hinay.cn/admin/internal/logic/ormfill/driver/mysql"
	ormoracle "hinay.cn/admin/internal/logic/ormfill/driver/oracle"
	ormpgsql "hinay.cn/admin/internal/logic/ormfill/driver/pgsql"
	ormsqlite "hinay.cn/admin/internal/logic/ormfill/driver/sqlite"
)

// 真实方言档 (随驱动子包提供) 的测试别名。
var (
	MySQL      = ormmysql.Dialect
	PostgreSQL = ormpgsql.Dialect
	SQLite     = ormsqlite.Dialect
	DM         = ormdm.Dialect
	MSSQL      = ormmssql.Dialect
	Oracle     = ormoracle.Dialect
	ClickHouse = ormclickhouse.Dialect
)

var (
	testDoubleQuote = ormfill.Dialect{
		Name: "test-double-quote", QuoteLeft: '"', QuoteRight: '"',
		StringQuotes: "'", BackslashEscape: false,
		MetadataKeywords: []string{"SHOW", "SET"},
		TailKeywords:     MySQL.TailKeywords,
	}
	testBracket = ormfill.Dialect{
		Name: "test-bracket", QuoteLeft: '[', QuoteRight: ']',
		StringQuotes: "'", BackslashEscape: false,
		MetadataKeywords: []string{"SHOW", "SET"},
		TailKeywords:     MySQL.TailKeywords,
	}
	testDialects = []ormfill.Dialect{
		MySQL, PostgreSQL, SQLite, DM, MSSQL, Oracle, ClickHouse,
		testDoubleQuote, testBracket,
	}
)

// translateQuotes 把 MySQL 形态 SQL 里的反引号成对换算为目标方言的标识符引号。
func translateQuotes(sql string, d ormfill.Dialect) string {
	var b strings.Builder
	b.Grow(len(sql))
	open := true
	for i := 0; i < len(sql); i++ {
		if sql[i] == '`' {
			if open {
				b.WriteByte(d.QuoteLeft)
			} else {
				b.WriteByte(d.QuoteRight)
			}
			open = !open
			continue
		}
		b.WriteByte(sql[i])
	}
	return b.String()
}

func TestNormalizeTableAcrossDialects(t *testing.T) {
	for _, d := range testDialects {
		forms := map[string]string{
			"裸表名":      "sys_user",
			"带引号":      d.QuoteWordForTest("sys_user"),
			"库名前缀":     d.QuoteWordForTest("db") + "." + d.QuoteWordForTest("sys_user"),
			"库名前缀+裸别名": d.QuoteWordForTest("db") + "." + d.QuoteWordForTest("sys_user") + " u",
			"带AS别名":    d.QuoteWordForTest("sys_user") + " AS u",
			"带裸别名":     d.QuoteWordForTest("sys_user") + " u",
		}
		for name, in := range forms {
			if got := d.NormalizeTableForTest(in); got != "sys_user" {
				t.Fatalf("[%s] %s: normalizeTable(%q) = %q, want sys_user", d.Name, name, in, got)
			}
		}
		// 还原出的裸表名必须能命中两个白名单 (驱动层收到的是带引号形态)。
		// 裸别名形态曾是本包缺口 (Model("tbl alias") 的 UPDATE/DELETE 拿不到租户条件), 已修复。
		for _, in := range []string{
			d.QuoteWordForTest("db") + "." + d.QuoteWordForTest("sys_user"),
			d.QuoteWordForTest("sys_user") + " AS u",
			d.QuoteWordForTest("sys_user") + " u",
		} {
			if _, ok := ormfill.FillTablesForTest[d.NormalizeTableForTest(in)]; !ok {
				t.Fatalf("[%s] 表名 %q 未命中 fillTables", d.Name, in)
			}
			if _, ok := ormfill.TenantTablesForTest[d.NormalizeTableForTest(in)]; !ok {
				t.Fatalf("[%s] 表名 %q 未命中 tenantTables", d.Name, in)
			}
		}
	}
}

// TestDialectCanarySelect 同一批允许形态在各方言下的改写结果必须与 MySQL 基线同构。
// 用例与期望值取自 tenantorm_test.go 的固化基线 (此处为代表性子集)。
func TestDialectCanarySelect(t *testing.T) {
	cases := []struct {
		name     string
		sql      string
		args     []any
		tid      uint64
		want     string
		wantArgs []any
	}{
		{
			name: "单表带WHERE",
			sql:  "SELECT * FROM sys_user WHERE id=?",
			args: []any{uint64(5)}, tid: 3,
			want:     "/*tenant:3*/ SELECT * FROM sys_user WHERE ( id=?) AND `tenant_id`=?",
			wantArgs: []any{uint64(5), uint64(3)},
		},
		{
			name: "无WHERE串尾追加",
			sql:  "SELECT COUNT(*) FROM sys_file",
			tid:  2,
			want: "/*tenant:2*/ SELECT COUNT(*) FROM sys_file WHERE `tenant_id`=?",
		},
		{
			name: "分页LIMIT前插入",
			sql:  "SELECT id FROM biz_leave ORDER BY id DESC LIMIT 10,20",
			tid:  7,
			want: "/*tenant:7*/ SELECT id FROM biz_leave WHERE `tenant_id`=? ORDER BY id DESC LIMIT 10,20",
		},
		{
			name: "主表别名",
			sql:  "SELECT u.id, u.username FROM sys_user AS u WHERE u.status=?",
			args: []any{1}, tid: 4,
			want:     "/*tenant:4*/ SELECT u.id, u.username FROM sys_user AS u WHERE ( u.status=?) AND `tenant_id`=?",
			wantArgs: []any{1, uint64(4)},
		},
		{
			name: "小写关键词与带引号表名",
			sql:  "select `id` from `sys_config` where `config_key`=?",
			args: []any{"sys.name"}, tid: 6,
			want:     "/*tenant:6*/ select `id` from `sys_config` where ( `config_key`=?) AND `tenant_id`=?",
			wantArgs: []any{"sys.name", uint64(6)},
		},
		{
			name: "库名前缀",
			sql:  "SELECT id FROM `hinay_admin`.`sys_org` WHERE parent_id=?",
			args: []any{0}, tid: 5,
			want:     "/*tenant:5*/ SELECT id FROM `hinay_admin`.`sys_org` WHERE ( parent_id=?) AND `tenant_id`=?",
			wantArgs: []any{0, uint64(5)},
		},
		{
			name:     "A-join-A gdb两参别名形态(隔离表互连)",
			sql:      "SELECT `i`.`id`,`t`.`name` FROM `sys_user` AS `i` LEFT JOIN `sys_role` `t` ON (t.id=i.type_id) WHERE (`i`.`deleted_at` IS NULL) ORDER BY `i`.`id` DESC LIMIT 0,10",
			tid:      3,
			want:     "/*tenant:3*/ SELECT `i`.`id`,`t`.`name` FROM `sys_user` AS `i` LEFT JOIN `sys_role` `t` ON ((t.id=i.type_id) AND `t`.`tenant_id`=?) WHERE ( (`i`.`deleted_at` IS NULL) ) AND `i`.`tenant_id`=? ORDER BY `i`.`id` DESC LIMIT 0,10",
			wantArgs: []any{uint64(3), uint64(3)},
		},
		{
			name: "ON 内占位符参数按位插入",
			sql:  "SELECT i.id FROM `sys_user` i INNER JOIN `sys_post` sp ON (sp.item_id=i.id AND sp.is_default=?) WHERE i.status=?",
			args: []any{1, 0}, tid: 5,
			want:     "/*tenant:5*/ SELECT i.id FROM `sys_user` i INNER JOIN `sys_post` sp ON ((sp.item_id=i.id AND sp.is_default=?) AND `sp`.`tenant_id`=?) WHERE ( i.status=?) AND `i`.`tenant_id`=?",
			wantArgs: []any{1, uint64(5), 0, uint64(5)},
		},
		{
			name: "多级JOIN链带WHERE占位符",
			sql:  "SELECT k.*, i.code, l.name FROM `sys_org` AS `k` LEFT JOIN `sys_user` `i` ON (i.id=k.item_id) LEFT JOIN `sys_file` `l` ON (l.id=k.location_id) WHERE (i.code LIKE ? OR l.name LIKE ?) AND k.location_id IN (?,?,?) ORDER BY k.id DESC LIMIT 10,20",
			args: []any{"%a%", "%b%", 11, 12, 13}, tid: 8,
			want:     "/*tenant:8*/ SELECT k.*, i.code, l.name FROM `sys_org` AS `k` LEFT JOIN `sys_user` `i` ON ((i.id=k.item_id) AND `i`.`tenant_id`=?) LEFT JOIN `sys_file` `l` ON ((l.id=k.location_id) AND `l`.`tenant_id`=?) WHERE ( (i.code LIKE ? OR l.name LIKE ?) AND k.location_id IN (?,?,?) ) AND `k`.`tenant_id`=? ORDER BY k.id DESC LIMIT 10,20",
			wantArgs: []any{uint64(8), uint64(8), "%a%", "%b%", 11, 12, 13, uint64(8)},
		},
		{
			name:     "主表无别名时以表名限定注入",
			sql:      "SELECT location_id, i.code FROM `sys_org` LEFT JOIN `sys_user` `i` ON (i.id=item_id) WHERE qty>0 AND i.consumable=1",
			tid:      6,
			want:     "/*tenant:6*/ SELECT location_id, i.code FROM `sys_org` LEFT JOIN `sys_user` `i` ON ((i.id=item_id) AND `i`.`tenant_id`=?) WHERE ( qty>0 AND i.consumable=1) AND `sys_org`.`tenant_id`=?",
			wantArgs: []any{uint64(6), uint64(6)},
		},
		{
			name:     "gdb分页COUNT包装递归改写内层",
			sql:      "SELECT COUNT(1) FROM (SELECT l.code, COUNT(*) AS n FROM `sys_user` AS `r` LEFT JOIN `sys_file` `l` ON (l.id=r.location_id) WHERE r.status=1 GROUP BY l.code) count_alias",
			tid:      8,
			want:     "/*tenant:8*/ SELECT COUNT(1) FROM (/*tenant:8*/ SELECT l.code, COUNT(*) AS n FROM `sys_user` AS `r` LEFT JOIN `sys_file` `l` ON ((l.id=r.location_id) AND `l`.`tenant_id`=?) WHERE ( r.status=1 ) AND `r`.`tenant_id`=? GROUP BY l.code) count_alias",
			wantArgs: []any{uint64(8), uint64(8)},
		},
	}
	for _, d := range testDialects {
		d := d
		t.Run(d.Name, func(t *testing.T) {
			for _, c := range cases {
				got, gotArgs, changed, err := d.InjectSelectForTest(translateQuotes(c.sql, d), c.args, c.tid)
				if err != nil {
					t.Fatalf("%s: unexpected error: %v", c.name, err)
				}
				if !changed {
					t.Fatalf("%s: expected rewrite, got pass-through", c.name)
				}
				if want := translateQuotes(c.want, d); got != want {
					t.Fatalf("%s: sql mismatch:\n got:  %s\n want: %s", c.name, got, want)
				}
				if c.wantArgs != nil {
					if !reflect.DeepEqual(gotArgs, c.wantArgs) {
						t.Fatalf("%s: args mismatch: got %v want %v", c.name, gotArgs, c.wantArgs)
					}
					continue
				}
				// 原语句无参数: 租户值是唯一参数 (带参数的用例必须显式给 wantArgs ——
				// 租户值按占位符位置插入, 不一定排在首位)
				if len(c.args) != 0 {
					t.Fatalf("%s: 用例带参数但未声明 wantArgs", c.name)
				}
				if !reflect.DeepEqual(gotArgs, []any{c.tid}) {
					t.Fatalf("%s: args mismatch: got %v, want [%v]", c.name, gotArgs, c.tid)
				}
			}
		})
	}
}

// TestDialectCanaryFailClose fail-close 形态不因方言而放松: 换引号后仍必须拒绝。
func TestDialectCanaryFailClose(t *testing.T) {
	cases := []string{
		"WITH x AS (SELECT 1) SELECT * FROM sys_user",
		"SELECT id FROM `sys_user` UNION SELECT id FROM `sys_role`",
		"SELECT * FROM `sys_user` WHERE id=1; ",
		"SELECT * FROM sys_user WHERE org_id IN (SELECT id FROM sys_org WHERE status=1)",
		"SELECT t.* FROM (SELECT * FROM `sys_job` WHERE status=1) t",
		"SELECT * FROM sys_user u, sys_org o WHERE u.org_id=o.id",
		"SELECT (SELECT COUNT(*) FROM `sys_user`) AS c FROM sys_org",
		"SELECT * FROM `sys_user` WHERE name='abc",
		"SELECT u.id FROM `sys_user` u LEFT JOIN `sys_role` r ON r.id=u.org_id",
		"SELECT k.* FROM `sys_org` k RIGHT JOIN `sys_user` i ON (i.id=k.item_id)",
		"SELECT k.* FROM `sys_org` k LEFT JOIN `sys_role` t USING (id)",
		"SELECT k.* FROM `sys_org` k LEFT JOIN `sys_role` ON (sys_role.id=k.item_id)",
		"SELECT u.id FROM `sys_user` u LEFT JOIN (SELECT id FROM sys_org) o ON o.id=u.org_id",
		"SELECT k.* FROM `sys_org` k LEFT JOIN `sys_role` t ON (t.id=sys_user.type_id)",
		"SELECT `id` FROM `sys_config` WHERE id=? AND status=?", // 占位符与参数数量不一致
	}
	for _, d := range testDialects {
		for _, sql := range cases {
			if _, _, _, err := d.InjectSelectForTest(translateQuotes(sql, d), nil, 3); err == nil {
				t.Fatalf("[%s] expected fail-close, got pass: %s", d.Name, sql)
			}
		}
	}
}

// TestDialectCanaryPassThrough 无需注入的语句在各方言下都必须原样放行。
func TestDialectCanaryPassThrough(t *testing.T) {
	cases := []string{
		"SELECT VERSION()",
		"SELECT id FROM sys_menu WHERE status=1",
		"SELECT v1 FROM casbin_rule WHERE ptype='p'",
		"SELECT TABLE_NAME FROM information_schema.TABLES WHERE TABLE_SCHEMA = 'hinay_admin'",
		"SHOW CREATE TABLE `sys_user`", // 元数据语句: 引用了隔离表名也放行
	}
	for _, d := range testDialects {
		for _, sql := range cases {
			// SHOW 只在登记了该元数据关键词的方言下验证 (mssql/oracle 引擎没有 SHOW 语句)。
			if sql == "SHOW CREATE TABLE `sys_user`" && !slices.Contains(d.MetadataKeywords, "SHOW") {
				continue
			}
			in := translateQuotes(sql, d)
			if got, _, changed, err := d.InjectSelectForTest(in, nil, 3); err != nil || changed || got != in {
				t.Fatalf("[%s] expected pass-through: %q → %q changed=%v err=%v", d.Name, in, got, changed, err)
			}
		}
	}
}

// TestDialectCanaryWriteHooks 写路径注入 (表名还原 + 条件追加) 在各方言下同构。
func TestDialectCanaryWriteHooks(t *testing.T) {
	ctx := tenantCtx(7)
	for _, d := range testDialects {
		// 到达驱动层的表名是带引号 (可带库名) 形态
		cond, args, err := d.CondUpdateForTest(ctx, d.QuoteWordForTest("db")+"."+d.QuoteWordForTest("sys_user"), " WHERE ("+d.QuoteWordForTest("id")+"=?)", []any{5})
		if err != nil {
			t.Fatalf("[%s] unexpected error: %v", d.Name, err)
		}
		want := " WHERE (" + d.QuoteWordForTest("id") + "=?) AND " + d.QuoteWordForTest("tenant_id") + " = ?"
		if cond != want || !reflect.DeepEqual(args, []any{5, uint64(7)}) {
			t.Fatalf("[%s] cond=%q args=%v, want %q [5 7]", d.Name, cond, args, want)
		}
		// 裸别名形态 (Model("tbl alias")) 同样命中白名单 (曾为缺口, 已修复)
		cond, args, err = d.CondUpdateForTest(ctx, d.QuoteWordForTest("sys_user")+" u", " WHERE ("+d.QuoteWordForTest("id")+"=?)", []any{5})
		if err != nil || cond != want || !reflect.DeepEqual(args, []any{5, uint64(7)}) {
			t.Fatalf("[%s] bare-alias cond=%q args=%v err=%v, want %q [5 7]", d.Name, cond, args, err, want)
		}
		list := gdb.List{{"name": "a", "tenant_id": uint64(1)}, {"name": "b"}}
		d.FillInsertForTest(ctx, d.QuoteWordForTest("db")+"."+d.QuoteWordForTest("sys_user")+" AS u", list)
		if list[0]["tenant_id"] != uint64(7) || list[1]["tenant_id"] != uint64(7) {
			t.Fatalf("[%s] tenant_id should be overwritten from ctx: %+v", d.Name, list)
		}
		list2 := gdb.List{{"name": "x"}}
		d.FillInsertForTest(ctx, d.QuoteWordForTest("sys_user")+" u", list2)
		if list2[0]["tenant_id"] != uint64(7) {
			t.Fatalf("[%s] bare-alias tenant_id should be overwritten from ctx: %+v", d.Name, list2)
		}
	}
}

// TestDialectLiteralRules 字面量规则取自方言档: 定界符集合与反斜杠转义按方言生效。
func TestDialectLiteralRules(t *testing.T) {
	in := `a='x' b="y" c='p''q'`
	// MySQL: 双引号也是字符串定界符
	if got, err := MySQL.MaskLiteralsForTest(in); err != nil || got != `a=' ' b=" " c='    '` {
		t.Fatalf("MySQL maskLiterals(%q) = %q, %v", in, got, err)
	}
	// 双引号标识符方言: 双引号内容必须保持可见 (供白名单表名扫描)
	in2 := `SELECT "id" FROM "sys_user" WHERE "name"='x'`
	if got, err := testDoubleQuote.MaskLiteralsForTest(in2); err != nil || got != `SELECT "id" FROM "sys_user" WHERE "name"=' '` {
		t.Fatalf("double-quote maskLiterals(%q) = %q, %v", in2, got, err)
	}
	if got, err := MySQL.MaskLiteralsForTest(in2); err != nil || got != `SELECT "  " FROM "        " WHERE "    "=' '` {
		t.Fatalf("MySQL maskLiterals(%q) = %q, %v", in2, got, err)
	}
	// 反斜杠转义: MySQL 方言内 \' 不闭合字面量; 无转义方言下字面量在 ' 处闭合, 其后失衡 → 拒绝
	esc := `WHERE a='e\'f' AND id=?`
	if got, err := MySQL.MaskLiteralsForTest(esc); err != nil || got != `WHERE a='    ' AND id=?` {
		t.Fatalf("MySQL maskLiterals(%q) = %q, %v", esc, got, err)
	}
	if _, err := testDoubleQuote.MaskLiteralsForTest(esc); err == nil {
		t.Fatalf("no-backslash dialect should reject unbalanced literals: %q", esc)
	}
}

// TestDoubleQuotedIdentifiersNoLongerInvisible 双引号标识符形态 (pgsql/oracle/mssql 驱动
// 渲染 SELECT 的习惯) 不能再"看不见"。
//
// MySQL 方言下双引号是字符串, `"sys_user"` 被当字面量遮蔽、扫不到白名单表 → 原样放行,
// 这是 MySQL 的既有语义, 基线保持不变; 引号规则一旦按方言给对, 同一条语句必须被识别为
// 表引用并注入 —— 这正是"绑死 MySQL"时换库即静默失效的那个缺口。
func TestDoubleQuotedIdentifiersNoLongerInvisible(t *testing.T) {
	sql := `SELECT "id" FROM "sys_user" WHERE "name"=?`
	if got, _, changed, err := MySQL.InjectSelectForTest(sql, []any{"x"}, 3); err != nil || changed || got != sql {
		t.Fatalf("MySQL baseline changed: %q changed=%v err=%v", got, changed, err)
	}
	got, args, changed, err := testDoubleQuote.InjectSelectForTest(sql, []any{"x"}, 3)
	want := `/*tenant:3*/ SELECT "id" FROM "sys_user" WHERE ( "name"=?) AND "tenant_id"=?`
	if err != nil || !changed || got != want || !reflect.DeepEqual(args, []any{"x", uint64(3)}) {
		t.Fatalf("got %q args=%v changed=%v err=%v, want %q", got, args, changed, err, want)
	}
	// 写路径同理: 表名还原后必须命中白名单
	ctx := tenantCtx(3)
	if cond, _, _ := MySQL.CondUpdateForTest(ctx, `"sys_user"`, " WHERE id=?", []any{1}); cond != " WHERE id=?" {
		t.Fatalf("MySQL baseline changed: %q", cond)
	}
	cond, args, err := testDoubleQuote.CondUpdateForTest(ctx, `"sys_user"`, " WHERE id=?", []any{1})
	if err != nil || cond != ` WHERE id=? AND "tenant_id" = ?` || !reflect.DeepEqual(args, []any{1, uint64(3)}) {
		t.Fatalf("cond=%q args=%v err=%v", cond, args, err)
	}
}

// TestDialectAdversarial 各真实方言的转义/前缀/元数据对抗用例 —— 钉死"词法层分不清
// 配对就会 fail-open"的那一类形态: 每条都必须命中正确的判定 (注入/放行/拒绝), 且字面量
// 内容绝不能把真实的表引用遮掉。
func TestDialectAdversarial(t *testing.T) {
	tid := uint64(3)
	// ---- PG: E'' 前缀串按反斜杠转义配对, 内容遮蔽 ----
	sql := `SELECT "id" FROM "sys_user" WHERE "name"=E'a\'b' AND "status"=?`
	got, args, changed, err := PostgreSQL.InjectSelectForTest(sql, []any{1}, tid)
	want := `/*tenant:3*/ SELECT "id" FROM "sys_user" WHERE ( "name"=E'a\'b' AND "status"=?) AND "tenant_id"=?`
	if err != nil || !changed || got != want || !reflect.DeepEqual(args, []any{1, tid}) {
		t.Fatalf("pg E-string: got %q args=%v changed=%v err=%v\nwant %q", got, args, changed, err, want)
	}
	// E 串里的转义引号不得被当作闭合 (否则其后的真实代码会被遮掉 → fail-open):
	// 正确配对下 E'a\'b' 在 b 后的引号处闭合, 其后的普通串与列引用保持可见。
	sql = `SELECT "id" FROM "sys_config" WHERE "name"=E'a\'b' AND "note"='c' AND "status"=?`
	got, args, changed, err = PostgreSQL.InjectSelectForTest(sql, []any{1}, tid)
	want = `/*tenant:3*/ SELECT "id" FROM "sys_config" WHERE ( "name"=E'a\'b' AND "note"='c' AND "status"=?) AND "tenant_id"=?`
	if err != nil || !changed || got != want || !reflect.DeepEqual(args, []any{1, tid}) {
		t.Fatalf("pg E-string pairing: got %q args=%v changed=%v err=%v\nwant %q", got, args, changed, err, want)
	}
	// 对照: 转义引号确实"吞掉"其后内容直到下一个未转义引号 —— E'a\' AND …='b'
	// 在 PG 真实语义下末尾引号无配对 (非法语句), 遮蔽器按未闭合拒绝, 与其一致。
	if _, _, _, err := PostgreSQL.InjectSelectForTest(`SELECT "id" FROM "sys_config" WHERE "name"=E'a\' AND "note"='b'`, nil, tid); err == nil || !strings.Contains(err.Error(), "未闭合") {
		t.Fatalf("pg invalid E-string must be refused as unterminated, got %v", err)
	}
	// ---- PG: 普通串内反斜杠 (服务器设置二义) → 拒绝 ----
	if _, _, _, err := PostgreSQL.InjectSelectForTest(`SELECT "id" FROM "sys_user" WHERE "name"='a\b'`, nil, tid); err == nil || !strings.Contains(err.Error(), "反斜杠") {
		t.Fatalf("pg plain backslash must be refused, got %v", err)
	}
	// ---- PG: 美元引号 / 字符串外 $ → 拒绝; 字面量内的 $ 不受影响 ----
	if _, _, _, err := PostgreSQL.InjectSelectForTest(`SELECT "id" FROM "sys_user" WHERE "note"=$$a'x'y$$`, nil, tid); err == nil || !strings.Contains(err.Error(), "$") {
		t.Fatalf("pg dollar-quote must be refused, got %v", err)
	}
	if _, _, _, err := PostgreSQL.InjectSelectForTest(`SELECT "id" FROM "sys_user" WHERE "note"='cost $5' AND "status"=?`, []any{1}, tid); err != nil {
		t.Fatalf("pg dollar inside literal must pass: %v", err)
	}
	// ---- PG: 驱动内部表结构查询 (pg_attribute/::regclass, 表名在字面量里) 放行 ----
	pgMeta := `SELECT a.attname AS field FROM pg_attribute a LEFT JOIN pg_class c ON a.attrelid = c.oid WHERE c.oid = 'sys_user'::regclass AND a.attnum > 0 ORDER BY a.attnum`
	if got, _, changed, err := PostgreSQL.InjectSelectForTest(pgMeta, nil, tid); err != nil || changed || got != pgMeta {
		t.Fatalf("pg internal metadata must pass through: changed=%v err=%v", changed, err)
	}
	// ---- DM: 未证实的前缀串 → 拒绝; N'' 按普通串配对 ----
	for _, p := range []string{"q'[x]'", "Q'{y}'", "E'z'"} {
		sql := `SELECT "id" FROM "sys_user" WHERE "name"=` + p + ` AND "status"=?`
		if _, _, _, err := DM.InjectSelectForTest(sql, []any{1}, tid); err == nil || !strings.Contains(err.Error(), "前缀") {
			t.Fatalf("dm prefix %s must be refused, got %v", p, err)
		}
	}
	got, _, changed, err = DM.InjectSelectForTest(`SELECT "id" FROM "sys_user" WHERE "name"=N'it''s'`, nil, tid)
	want = `/*tenant:3*/ SELECT "id" FROM "sys_user" WHERE ( "name"=N'it''s') AND "tenant_id"=?`
	if err != nil || !changed || got != want {
		t.Fatalf("dm N-string: got %q changed=%v err=%v\nwant %q", got, changed, err, want)
	}
	// ---- DM: 普通串内反斜杠 (兼容模式语义未证实) → 拒绝 ----
	if _, _, _, err := DM.InjectSelectForTest(`SELECT "id" FROM "sys_user" WHERE "name"='a\b'`, nil, tid); err == nil || !strings.Contains(err.Error(), "反斜杠") {
		t.Fatalf("dm plain backslash must be refused, got %v", err)
	}
	// ---- DM: 驱动内部表结构查询 (ALL_TAB_COLUMNS, 表名在字面量里) 放行 ----
	dmMeta := `SELECT c.COLUMN_NAME, c.DATA_TYPE FROM ALL_TAB_COLUMNS c LEFT JOIN ALL_COL_COMMENTS cc ON c.COLUMN_NAME = cc.COLUMN_NAME WHERE c.TABLE_NAME = 'SYS_POST' AND c.OWNER = 'SYSDBA'`
	if got, _, changed, err := DM.InjectSelectForTest(dmMeta, nil, tid); err != nil || changed || got != dmMeta {
		t.Fatalf("dm internal metadata must pass through: changed=%v err=%v", changed, err)
	}
	// ---- SQLite: 驱动表结构查询 PRAGMA TABLE_INFO(表名可见) 必须放行 ----
	// (不放行的话, 租户语境下每张表的首次 Model 查询都会被拒 —— 本用例就是那个回归闸门)
	prag := "PRAGMA TABLE_INFO(`sys_user`)"
	if got, _, changed, err := SQLite.InjectSelectForTest(prag, nil, tid); err != nil || changed || got != prag {
		t.Fatalf("sqlite PRAGMA must pass through: changed=%v err=%v", changed, err)
	}
	// ---- SQLite: 双引号按标识符处理 (内容可见) → "…" 里出现隔离表名走向拒绝, 不遮蔽 ----
	dq := "SELECT * FROM `sys_config` WHERE `note`=\"sys_user\""
	if _, _, _, err := SQLite.InjectSelectForTest(dq, nil, tid); err == nil || !strings.Contains(err.Error(), "子查询/字段区/ON 条件") {
		t.Fatalf("sqlite double-quoted content must stay visible (refuse), got %v", err)
	}
	// MySQL 对照: 双引号是字符串 → 遮蔽后正常注入 (基线语义)
	if _, _, changed, err := MySQL.InjectSelectForTest("SELECT * FROM `sys_config` WHERE `note`=\"sys_user\"", nil, tid); err != nil || !changed {
		t.Fatalf("mysql double-quote is a string literal (inject), changed=%v err=%v", changed, err)
	}
	// ---- MySQL 对照: E/q 前缀在 MySQL 语义里就是普通字符串 (转义全局开启), 不拒绝 ----
	if _, _, changed, err := MySQL.InjectSelectForTest("SELECT * FROM `sys_config` WHERE `note`=E'ab' AND `k`=?", []any{1}, tid); err != nil || !changed {
		t.Fatalf("mysql E-prefix is a plain string, changed=%v err=%v", changed, err)
	}
	// ---- MSSQL: 反斜杠是普通字符 (无转义含义), 正常配对注入 (PG/达梦同类语句被拒) ----
	sql = `SELECT "id" FROM "sys_user" WHERE "name"='a\b' AND "status"=?`
	got, args, changed, err = MSSQL.InjectSelectForTest(sql, []any{1}, tid)
	want = `/*tenant:3*/ SELECT "id" FROM "sys_user" WHERE ( "name"='a\b' AND "status"=?) AND "tenant_id"=?`
	if err != nil || !changed || got != want || !reflect.DeepEqual(args, []any{1, tid}) {
		t.Fatalf("mssql backslash literal: got %q args=%v changed=%v err=%v\nwant %q", got, args, changed, err, want)
	}
	// ---- Oracle: q'' Q 引号串拒绝 (定界符可自定义, 无法安全配对) ----
	for _, p := range []string{"q'[x]'", "Q'{y}'"} {
		sql := `SELECT "id" FROM "sys_user" WHERE "name"=` + p + ` AND "status"=?`
		if _, _, _, err := Oracle.InjectSelectForTest(sql, []any{1}, tid); err == nil || !strings.Contains(err.Error(), "前缀") {
			t.Fatalf("oracle prefix %s must be refused, got %v", p, err)
		}
	}
	// ---- Oracle: N'' 国别串按普通串配对 ----
	got, _, changed, err = Oracle.InjectSelectForTest(`SELECT "id" FROM "sys_user" WHERE "name"=N'it''s'`, nil, tid)
	want = `/*tenant:3*/ SELECT "id" FROM "sys_user" WHERE ( "name"=N'it''s') AND "tenant_id"=?`
	if err != nil || !changed || got != want {
		t.Fatalf("oracle N-string: got %q changed=%v err=%v\nwant %q", got, changed, err, want)
	}
	// ---- Oracle: 反斜杠是普通字符 (无转义含义), 正常配对注入 ----
	if _, _, _, err := Oracle.InjectSelectForTest(`SELECT "id" FROM "sys_user" WHERE "name"='a\b'`, nil, tid); err != nil {
		t.Fatalf("oracle backslash literal must pass, got %v", err)
	}
	// ---- Oracle: $ 是标识符合法字符 (V$SESSION), 字面量外 $ 不拒绝 (与 PG 的 RejectMaskedDollar 相反) ----
	got, args, changed, err = Oracle.InjectSelectForTest(`SELECT "V$X" FROM "sys_user" WHERE "id"=?`, []any{1}, tid)
	want = `/*tenant:3*/ SELECT "V$X" FROM "sys_user" WHERE ( "id"=?) AND "tenant_id"=?`
	if err != nil || !changed || got != want || !reflect.DeepEqual(args, []any{1, tid}) {
		t.Fatalf("oracle dollar identifier: got %q args=%v changed=%v err=%v\nwant %q", got, args, changed, err, want)
	}
	// ---- Oracle: 驱动内部表结构查询 (USER_TAB_COLUMNS, 表名在字面量里) 放行 ----
	oraMeta := `SELECT c.COLUMN_NAME, c.DATA_TYPE FROM USER_TAB_COLUMNS c WHERE c.TABLE_NAME = 'SYS_POST'`
	if got, _, changed, err := Oracle.InjectSelectForTest(oraMeta, nil, tid); err != nil || changed || got != oraMeta {
		t.Fatalf("oracle internal metadata must pass through: changed=%v err=%v", changed, err)
	}
	// ---- ClickHouse: 反斜杠是转义符 (类 MySQL 语义), \' 不闭合字面量 ----
	chSql := "SELECT `id` FROM `sys_user` WHERE `name`='a\\'b' AND `status`=?"
	chGot, chArgs, chChanged, chErr := ClickHouse.InjectSelectForTest(chSql, []any{1}, tid)
	chWant := "/*tenant:3*/ SELECT `id` FROM `sys_user` WHERE ( `name`='a\\'b' AND `status`=?) AND `tenant_id`=?"
	if chErr != nil || !chChanged || chGot != chWant || !reflect.DeepEqual(chArgs, []any{1, tid}) {
		t.Fatalf("clickhouse backslash escape: got %q args=%v changed=%v err=%v\nwant %q", chGot, chArgs, chChanged, chErr, chWant)
	}
	// ---- ClickHouse: SETTINGS 尾部子句前插入 (无 WHERE 语句的注入点兜底) ----
	chGot, chArgs, chChanged, chErr = ClickHouse.InjectSelectForTest("SELECT `id` FROM `sys_user` SETTINGS max_threads=1", nil, tid)
	chWant = "/*tenant:3*/ SELECT `id` FROM `sys_user` WHERE `tenant_id`=? SETTINGS max_threads=1"
	if chErr != nil || !chChanged || chGot != chWant || !reflect.DeepEqual(chArgs, []any{tid}) {
		t.Fatalf("clickhouse SETTINGS tail: got %q args=%v changed=%v err=%v\nwant %q", chGot, chArgs, chChanged, chErr, chWant)
	}
	// ---- ClickHouse: 驱动内部表结构查询 (system.columns, 表名在字面量里) 放行 ----
	ckMeta := "select name from `system`.columns c where `table` = 'sys_user'"
	if got, _, changed, err := ClickHouse.InjectSelectForTest(ckMeta, nil, tid); err != nil || changed || got != ckMeta {
		t.Fatalf("clickhouse internal metadata must pass through: changed=%v err=%v", changed, err)
	}
}
