// ================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// You can delete these comments if you wish manually maintain this interface file.
// ================================================================================

package service

import (
	"context"

	v1 "hinay.cn/admin/api/system/v1"
)

type (
	IMonitor interface {
		// Server 服务器监控指标。
		// 指标采集全部"尽力而为": 单项失败置零值不报错, 监控页不应因某个
		// 子系统不可用 (如容器内无 /proc 权限) 整页不可用。
		Server(ctx context.Context, _ *v1.MonitorServerReq) (res *v1.MonitorServerRes, err error)
		// Mysql MySQL 运行状态: SHOW GLOBAL STATUS 全量取回后按需挑取,
		// 避免逐条 LIKE 多次往返。
		Mysql(ctx context.Context, _ *v1.MonitorMysqlReq) (res *v1.MonitorMysqlRes, err error)
		// Redis Redis 运行状态: INFO 文本解析 + DBSIZE。
		Redis(ctx context.Context, _ *v1.MonitorRedisReq) (res *v1.MonitorRedisRes, err error)
	}
)

var (
	localMonitor IMonitor
)

func Monitor() IMonitor {
	if localMonitor == nil {
		panic("implement not found for interface IMonitor, forgot register?")
	}
	return localMonitor
}

func RegisterMonitor(i IMonitor) {
	localMonitor = i
}
