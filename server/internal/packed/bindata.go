//go:build bindata

package packed

import (
	"embed"
	"io/fs"
)

// webDistEmbed 前端 SPA 构建产物 (构建期由 tools/dist-assets.sh 从
// web_src/.output/public 拷贝进本目录)。
// 必须用 all: 前缀 —— 裸目录嵌入会排除 _ 开头的条目, 而 Nuxt 产物目录正是 _nuxt/。
//
//go:embed all:webdist
var webDistEmbed embed.FS

// DefaultConfig 默认配置模板 (manifest/config/config.yaml.default 的构建期拷贝),
// 供 install 命令 (--db-type=mysql) 在无源码树的部署机上生成配置。
//
//go:embed config.yaml.default
var DefaultConfig []byte

// DemoConfig 零依赖演示配置模板 (manifest/config/config.demo.yaml 的构建期拷贝),
// 供 install 默认 (--db-type=sqlite) 与首次启动自动生成使用。
//
//go:embed config.demo.yaml
var DemoConfig []byte

// InitSQLiteSQL SQLite 基线 (manifest/sql/init.sqlite.sql 的构建期拷贝),
// 供 internal/dbinit 在空库上自动建表+种子。
//
//go:embed init.sqlite.sql
var InitSQLiteSQL []byte

// InitMySQLSQL MySQL 基线 (manifest/sql/init.sql 的构建期拷贝),
// 供 dump 命令导出恢复用 schema。
//
//go:embed init.sql
var InitMySQLSQL []byte

// WebDist 前端静态资源文件系统 (已剥离 webdist/ 前缀); bindata 构建时非空。
var WebDist fs.FS

// HasWebDist 是否内嵌了前端静态资源 (编译期常量, 决定 cmd 是否注册 SPA 兜底路由)。
const HasWebDist = true

func init() {
	sub, err := fs.Sub(webDistEmbed, "webdist")
	if err != nil {
		panic(err)
	}
	WebDist = sub
}
