// Package dm 为达梦 (DM8) 注册带审计填充与租户注入钩子的驱动。
//
// 应用按需空白导入本包 (main.go, GoFrame 约定); 换数据库时改导入对应的驱动子包并同步
// database.*.type。核心钩子在 ormfill 包内, 方言档在本包 dialect.go, 本包负责把
// 方言档与 contrib 驱动一起交给 Wrap —— contrib 驱动的 init 先于本包执行, 这里的
// 覆盖注册必然后到后赢。
//
// 已知上游限制 (gf dm 驱动 DoFilter, 与本钩子无关但影响业务 DDL/列名):
// SQL 文本里的双引号会被全部删除; 含 INDEX 字样的标识符会被改写成 "INDEX" 形态
// (业务列/索引名不要含 index 字样)。q'…' 前缀串在租户语境下会被拒绝 (见本包 dialect.go)。
package dm

import (
	"github.com/gogf/gf/v2/database/gdb"

	gfdm "github.com/gogf/gf/contrib/drivers/dm/v2"

	"hinay.cn/admin/internal/logic/ormfill"
)

func init() {
	ormfill.Wrap(Dialect.Name, Dialect, func() gdb.Driver { return &gfdm.Driver{} })
}
