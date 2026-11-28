// Package oracle 为 Oracle 注册带审计填充与租户注入钩子的驱动。
//
// 应用按需空白导入本包 (main.go, GoFrame 约定); 换数据库时改导入对应的驱动子包并同步
// database.*.type。核心钩子在 ormfill 包内, 方言档在本包 dialect.go, 本包负责把
// 方言档与 contrib 驱动一起交给 Wrap —— contrib 驱动的 init 先于本包执行, 这里的
// 覆盖注册必然后到后赢。
//
// 连接驱动: contrib oracle 不自带 database/sql 驱动, gf 固定 sql.Open("oracle");
// 本包导入 go-ora (注册名 "oracle", 纯 Go)。如需 godror (需 CGO + Oracle Instant
// Client), 请在本包外自行空白导入并接受其注册名不匹配的限制。
package oracle

import (
	_ "github.com/sijms/go-ora/v2" // gf oracle 固定按 "oracle" 名建连, go-ora 注册同名 (纯 Go)

	"github.com/gogf/gf/v2/database/gdb"

	gforacle "github.com/gogf/gf/contrib/drivers/oracle/v2"

	"hinay.cn/admin/internal/logic/ormfill"
)

func init() {
	ormfill.Wrap(Dialect.Name, Dialect, func() gdb.Driver { return &gforacle.Driver{} })
}
