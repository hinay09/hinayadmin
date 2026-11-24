// Package packed 资源打包入口与运行时初始化。
//
// 按 GoFrame 约定, 本包只承载 gres 资源打包产物 (gf pack / gf build -ps 的输出); 当前未打包
// 任何资源, 是个空壳。数据库驱动不在这里导入 —— 驱动在 main.go 空白导入
// (ormfill/driver/<方言>, 见 main.go 注释)。
package packed
