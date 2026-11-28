package main

import (
	// 注册 MySQL 驱动 —— 经 ormfill 装上审计填充 + 租户注入钩子。换数据库改这里并同步
	// database.*.type (可选项: ormfill/driver/{pgsql,sqlite,dm,mssql,oracle,clickhouse});
	// 不要直接导入 contrib 驱动 (会绕过钩子, ormfill.Guard 将拒绝启动)。建表基线 init.sql
	// 目前只有 MySQL 版, 其余库需自行转换。
	_ "hinay.cn/admin/internal/logic/ormfill/driver/mysql"

	_ "hinay.cn/admin/internal/packed"

	_ "github.com/gogf/gf/contrib/nosql/redis/v2"
	_ "hinay.cn/admin/internal/logic"

	"github.com/gogf/gf/v2/os/gctx"
	"hinay.cn/admin/internal/cmd"
)

func main() {
	cmd.Main.Run(gctx.GetInitCtx())
}
