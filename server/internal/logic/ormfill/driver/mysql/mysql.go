// Package mysql 为 MySQL / MariaDB 注册带审计填充与租户注入钩子的驱动。
//
// 应用按需空白导入本包 (main.go, GoFrame 约定); 换数据库时改导入对应的驱动子包并同步
// database.*.type。核心钩子与方言档在 ormfill 包内, 本包只负责把 contrib 驱动交给
// Wrap —— contrib 驱动的 init 先于本包执行, 这里的覆盖注册必然后到后赢。
package mysql

import (
	"github.com/gogf/gf/v2/database/gdb"

	gfmysql "github.com/gogf/gf/contrib/drivers/mysql/v2"

	"hinay.cn/admin/internal/logic/ormfill"
)

func init() {
	ormfill.Wrap("mysql", func() gdb.Driver { return &gfmysql.Driver{} })
}
