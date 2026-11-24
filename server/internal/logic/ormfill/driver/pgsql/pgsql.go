// Package pgsql 为 PostgreSQL 注册带审计填充与租户注入钩子的驱动。
//
// 应用按需空白导入本包 (main.go, GoFrame 约定); 换数据库时改导入对应的驱动子包并同步
// database.*.type。核心钩子与方言档在 ormfill 包内, 本包只负责把 contrib 驱动交给
// Wrap —— contrib 驱动的 init 先于本包执行, 这里的覆盖注册必然后到后赢。
//
// 部署前提: standard_conforming_strings=on (9.1+ 默认); 美元引号与 $n 手写占位符
// 在租户语境下会被拒绝 (见 dialect.go PostgreSQL 档)。
package pgsql

import (
	"github.com/gogf/gf/v2/database/gdb"

	gfpgsql "github.com/gogf/gf/contrib/drivers/pgsql/v2"

	"hinay.cn/admin/internal/logic/ormfill"
)

func init() {
	ormfill.Wrap("pgsql", func() gdb.Driver { return &gfpgsql.Driver{} })
}
