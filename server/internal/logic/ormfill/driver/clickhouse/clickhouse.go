// Package clickhouse 为 ClickHouse 注册带审计填充与租户注入钩子的驱动。
//
// 应用按需空白导入本包 (main.go, GoFrame 约定); 换数据库时改导入对应的驱动子包并同步
// database.*.type。核心钩子在 ormfill 包内, 方言档在本包 dialect.go, 本包负责把
// 方言档与 contrib 驱动一起交给 Wrap —— contrib 驱动的 init 先于本包执行, 这里的
// 覆盖注册必然后到后赢。
//
// 连接驱动: contrib clickhouse 不自带 database/sql 驱动, gf 固定 sql.Open("clickhouse");
// 本包导入 clickhouse-go/v2 (注册名 "clickhouse", 纯 Go)。
package clickhouse

import (
	_ "github.com/ClickHouse/clickhouse-go/v2" // gf clickhouse 固定按 "clickhouse" 名建连

	"github.com/gogf/gf/v2/database/gdb"

	gfclickhouse "github.com/gogf/gf/contrib/drivers/clickhouse/v2"

	"hinay.cn/admin/internal/logic/ormfill"
)

func init() {
	ormfill.Wrap(Dialect.Name, Dialect, func() gdb.Driver { return &gfclickhouse.Driver{} })
}
