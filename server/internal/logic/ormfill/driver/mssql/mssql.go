// Package mssql 为 SQL Server 注册带审计填充与租户注入钩子的驱动。
//
// 应用按需空白导入本包 (main.go, GoFrame 约定); 换数据库时改导入对应的驱动子包并同步
// database.*.type。核心钩子在 ormfill 包内, 方言档在本包 dialect.go, 本包负责把
// 方言档与 contrib 驱动一起交给 Wrap —— contrib 驱动的 init 先于本包执行, 这里的
// 覆盖注册必然后到后赢。连接驱动 go-mssqldb 由 contrib 自带 (纯 Go, 免 CGO)。
package mssql

import (
	"github.com/gogf/gf/v2/database/gdb"

	gfmssql "github.com/gogf/gf/contrib/drivers/mssql/v2"

	"hinay.cn/admin/internal/logic/ormfill"
)

func init() {
	ormfill.Wrap(Dialect.Name, Dialect, func() gdb.Driver { return &gfmssql.Driver{} })
}
