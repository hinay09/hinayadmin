// Package packed 资源打包入口与运行时初始化。
//
// 参考 Gitea 的 bindata 模式: go build -tags bindata 时, bindata.go 将
// 前端 SPA 静态产物 (webdist/, 由 make dist 从 web_src/.output/public 拷贝)
// 与默认配置模板 (config.yaml.default) 嵌入二进制, 实现单文件部署;
// 不带该标签时 (nobindata.go) 两者均为空, 前端经 Nuxt/nginx 独立托管,
// install 命令回退读取磁盘上的 manifest/config/config.yaml.default。
//
// webdist/ 与 config.yaml.default 是构建期生成的拷贝, 不入库 (.gitignore)。
// 数据库驱动不在这里导入 —— 驱动在 main.go 空白导入
// (ormfill/driver/<方言>, 见 main.go 注释)。
package packed
