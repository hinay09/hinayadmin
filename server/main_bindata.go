//go:build bindata

package main

// bindata 交付二进制挂载全部数据库方言驱动 (含 mysql): 数据库选型是
// 纯配置行为 —— database.default.type 改 mysql/pgsql/mssql/oracle/dm/clickhouse
// 即可切换 (前提: 目标库已建好, 见 manifest/sql/init.<dialect>.sql 转换基线;
// redis 同理, redis.embed=true/false 决定内嵌或外部), 无需重新编译。
//
// 与 main.go 的关系: Go 包导入去重, 同一驱动包即使被两边 blank-import,
// init() 也只执行一次, 不会重复注册; 此处把 mysql 一并挂载是为了让 bindata
// 驱动集合**自给自足** —— 开发期即使把 main.go 的驱动导入替换成其他方言
// (AGENTS 换库惯例), bindata 构建也不会因此丢掉 mysql 驱动。
// 各底层驱动 (lib/pq / go-ora / dm / go-mssqldb / clickhouse-go / modernc sqlite)
// 均为纯 Go 无 CGO, 支撑 make release 全平台交叉编译。
import (
	_ "hinay.cn/admin/internal/ormfill/driver/clickhouse"
	_ "hinay.cn/admin/internal/ormfill/driver/dm"
	_ "hinay.cn/admin/internal/ormfill/driver/mssql"
	_ "hinay.cn/admin/internal/ormfill/driver/mysql"
	_ "hinay.cn/admin/internal/ormfill/driver/oracle"
	_ "hinay.cn/admin/internal/ormfill/driver/pgsql"
	_ "hinay.cn/admin/internal/ormfill/driver/sqlite"
)
