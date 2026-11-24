// dialect_compat_test.go —— MySQL 方言默认入口 (仅测试使用)。
//
// 方言相关函数已改为 Dialect 的方法 (dialect.go); 这里提供 MySQL 方言的包级同名入口,
// 使 tenantorm_test.go 固化的全形态用例保持原样 —— 该文件是 MySQL 行为的回归基线,
// 任何重构都不应改动它的用例与期望值。
package ormfill

import (
	"context"

	"github.com/gogf/gf/v2/database/gdb"
)

func tenantInjectSelect(sql string, args []any, tid uint64) (string, []any, bool, error) {
	return MySQL.injectSelect(sql, args, tid)
}

func tenantCondUpdate(ctx context.Context, table, condition string, args []any) (string, []any, error) {
	return MySQL.condUpdate(ctx, table, condition, args)
}

func tenantFillInsert(ctx context.Context, table string, list gdb.List) {
	MySQL.fillInsert(ctx, table, list)
}

func maskLiterals(s string) (string, error) {
	return MySQL.maskLiterals(s)
}
