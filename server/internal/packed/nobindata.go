//go:build !bindata

package packed

import "io/fs"

// WebDist 非 bindata 构建为空 —— 前端经 Nuxt/nginx 独立托管,
// 后端不注册 SPA 兜底路由 (行为与历史一致)。
var WebDist fs.FS

// DefaultConfig 非 bindata 构建为空 —— install 命令回退读取磁盘模板
// manifest/config/config.yaml.default (开发模式从 server/ 目录运行)。
var DefaultConfig []byte

// DemoConfig 非 bindata 构建为空 —— 回退读取磁盘 manifest/config/config.demo.yaml。
var DemoConfig []byte

// InitSQLiteSQL 非 bindata 构建为空 —— dbinit 回退读取磁盘 manifest/sql/init.sqlite.sql。
var InitSQLiteSQL []byte

// InitMySQLSQL 非 bindata 构建为空 —— dump 回退读取磁盘 manifest/sql/init.sql。
var InitMySQLSQL []byte

// HasWebDist 是否内嵌了前端静态资源 (编译期常量, 决定 cmd 是否注册 SPA 兜底路由)。
const HasWebDist = false
