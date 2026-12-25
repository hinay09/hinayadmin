//go:build bindata

package main

// bindata 交付二进制挂载全部数据库方言驱动 (mysql 在 main.go): 数据库选型是
// 纯配置行为 —— database.default.type 改 pgsql/mssql/oracle/dm/clickhouse 即可
// 切换 (前提: 目标库已建好, 见 manifest/sql/init.<dialect>.sql 转换基线;
// redis 同理, redis.embed=true/false 决定内嵌或外部), 无需重新编译。
// 各底层驱动 (lib/pq / go-ora / dm / go-mssqldb / clickhouse-go / modernc sqlite)
// 均为纯 Go 无 CGO, 支撑 make release 全平台交叉编译。
import (
	_ "hinay.cn/admin/internal/ormfill/driver/clickhouse"
	_ "hinay.cn/admin/internal/ormfill/driver/dm"
	_ "hinay.cn/admin/internal/ormfill/driver/mssql"
	_ "hinay.cn/admin/internal/ormfill/driver/oracle"
	_ "hinay.cn/admin/internal/ormfill/driver/pgsql"
	_ "hinay.cn/admin/internal/ormfill/driver/sqlite"
)
