// export_test.go —— 仅测试编译: 把词法层内部能力以导出形态提供给外部测试包
// (package ormfill_test)。真实方言档随驱动子包提供 (driver/<方言>/dialect.go), 而
// 包内测试文件不能反向导入依赖本包的子包 (Go 的 import-cycle-in-test 限制, 同
// net/http 与 httptest 的关系), 因此真实方言的行为测试都在外部测试包, 经这里的
// 桥接访问未导出能力。
package ormfill

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
)

// InjectSelectForTest SELECT 注入 (injectSelect 的导出桥接)。
func (d Dialect) InjectSelectForTest(sql string, args []any, tid uint64) (string, []any, bool, error) {
	return d.injectSelect(sql, args, tid)
}

// CondUpdateForTest 写路径条件注入 (condUpdate 的导出桥接)。
func (d Dialect) CondUpdateForTest(ctx context.Context, table, condition string, args []any) (string, []any, error) {
	return d.condUpdate(ctx, table, condition, args)
}

// FillInsertForTest INSERT 租户覆盖 (fillInsert 的导出桥接)。
func (d Dialect) FillInsertForTest(ctx context.Context, table string, list gdb.List) {
	d.fillInsert(ctx, table, list)
}

// MaskLiteralsForTest 字面量遮蔽 (maskLiterals 的导出桥接)。
func (d Dialect) MaskLiteralsForTest(s string) (string, error) {
	return d.maskLiterals(s)
}

// NormalizeTableForTest 表名还原 (normalizeTable 的导出桥接)。
func (d Dialect) NormalizeTableForTest(table string) string {
	return d.normalizeTable(table)
}

// QuoteWordForTest 标识符引号包裹 (quoteWord 的导出桥接)。
func (d Dialect) QuoteWordForTest(word string) string {
	return d.quoteWord(word)
}

// InjectTenantForTest 租户注入开关判定 (injectTenant 的导出桥接)。
func InjectTenantForTest(ctx context.Context) (uint64, bool) {
	return injectTenant(ctx)
}

// FillTablesForTest / TenantTablesForTest 审计白名单与租户隔离表白名单视图
// (外部测试核对表名还原能否命中白名单)。
var (
	FillTablesForTest   = fillTables
	TenantTablesForTest = tenantTables
)
