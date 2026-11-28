// dialect_compat_test.go —— tenantorm_test.go 固化用例的入口适配。
//
// 该文件是 MySQL 行为的回归基线, 任何重构都不应改动它的用例与期望值 (见 tenantorm_test.go);
// 这里把历史上的包级同名入口接到真实方言档 (driver/mysql/dialect.go, 经 export_test.go
// 的导出桥接调用未导出词法层)。随驱动子包迁移方言档后, 本文件位于外部测试包。
package ormfill_test

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"

	ormmysql "hinay.cn/admin/internal/logic/ormfill/driver/mysql"
)

func tenantInjectSelect(sql string, args []any, tid uint64) (string, []any, bool, error) {
	return ormmysql.Dialect.InjectSelectForTest(sql, args, tid)
}

func tenantCondUpdate(ctx context.Context, table, condition string, args []any) (string, []any, error) {
	return ormmysql.Dialect.CondUpdateForTest(ctx, table, condition, args)
}

func tenantFillInsert(ctx context.Context, table string, list gdb.List) {
	ormmysql.Dialect.FillInsertForTest(ctx, table, list)
}

func maskLiterals(s string) (string, error) {
	return ormmysql.Dialect.MaskLiteralsForTest(s)
}
