// ================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// You can delete these comments if you wish manually maintain this interface file.
// ================================================================================

package service

import (
	"context"

	v1 "hinay.cn/admin/api/system/v1"
	"hinay.cn/admin/internal/model"
)

type (
	IJob interface {
		// RegisterHandler 注册任务处理器 (业务模块在 init() 中调用)。
		// 处理器返回的字符串将作为执行输出写入 sys_job_log.output。
		RegisterHandler(name string, fn model.JobHandler)
		// Handlers 已注册处理器名称 (排序后返回)。
		Handlers() []string
		// Start 应用启动时加载启用任务加入调度 (cmd 调用, 幂等)。
		// sys_job 为 A 类隔离表: 以平台视角 (不注入) 加载**全租户**任务 —— 租户管理员
		// 创建的任务同样需要调度, 执行时再按行内 tenant_id 构造租户上下文 (§6-job)。
		Start(ctx context.Context) error
		// List 任务分页列表。
		List(ctx context.Context, req *v1.JobListReq) (res *v1.JobListRes, err error)
		// Create 新增任务 (默认暂停, 由用户在页面一键启动)。
		Create(ctx context.Context, req *v1.JobCreateReq) (res *v1.JobCreateRes, err error)
		// Update 修改任务配置, 启用中的任务以最新配置重新调度。
		Update(ctx context.Context, req *v1.JobUpdateReq) (res *v1.JobUpdateRes, err error)
		// Delete 删除任务 (软删) 并移出调度器。
		Delete(ctx context.Context, req *v1.JobDeleteReq) (res *v1.JobDeleteRes, err error)
		// ChangeStatus 一键启动/暂停。
		ChangeStatus(ctx context.Context, req *v1.JobChangeStatusReq) (res *v1.JobChangeStatusRes, err error)
		// Run 立即执行一次 (异步, 结果见执行日志)。
		Run(ctx context.Context, req *v1.JobRunReq) (res *v1.JobRunRes, err error)
		// LogList 执行日志分页列表。
		LogList(ctx context.Context, req *v1.JobLogListReq) (res *v1.JobLogListRes, err error)
	}
)

var (
	localJob IJob
)

func Job() IJob {
	if localJob == nil {
		panic("implement not found for interface IJob, forgot register?")
	}
	return localJob
}

func RegisterJob(i IJob) {
	localJob = i
}
