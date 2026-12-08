// ================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// You can delete these comments if you wish manually maintain this interface file.
// ================================================================================

package service

import (
	"context"

	v1 "hinay.cn/admin/api/flow/v1"
)

type (
	IFlow interface {
		// InstanceComment 评论: 不改变流程走向, 仅在流转记录追加一条评论 (时间线可见),
		// 并通知发起人与当前待办审批人。可评论人见 canCommentOn。
		InstanceComment(ctx context.Context, in *v1.FlowInstanceCommentReq) (res *v1.FlowInstanceCommentRes, err error)
		// DefinitionList 流程定义分页列表。
		DefinitionList(ctx context.Context, in *v1.FlowDefinitionListReq) (res *v1.FlowDefinitionListRes, err error)
		// DefinitionUsable 可发起的流程: 每个 flow_key 取最新已发布且未停用版本,
		// 且当前用户在其发起权限范围内 (管理员不受范围限制) —— 发起弹窗只列出"我能发起"的流程。
		DefinitionUsable(ctx context.Context, in *v1.FlowDefinitionUsableReq) (res *v1.FlowDefinitionUsableRes, err error)
		// DefinitionDetail 定义详情。
		DefinitionDetail(ctx context.Context, in *v1.FlowDefinitionDetailReq) (res *v1.FlowDefinitionDetailRes, err error)
		// DefinitionCreate 新增流程定义 (草稿)。
		DefinitionCreate(ctx context.Context, in *v1.FlowDefinitionCreateReq) (res *v1.FlowDefinitionCreateRes, err error)
		// DefinitionUpdate 修改流程定义 (仅草稿)。
		DefinitionUpdate(ctx context.Context, in *v1.FlowDefinitionUpdateReq) (res *v1.FlowDefinitionUpdateRes, err error)
		// DefinitionDelete 删除流程定义 (仅未发布过的草稿; 发布过的版本被实例引用, 不允许删除)。
		DefinitionDelete(ctx context.Context, in *v1.FlowDefinitionDeleteReq) (res *v1.FlowDefinitionDeleteRes, err error)
		// DefinitionPublish 发布: 原地生效 —— 同一行 version+1 且 status=1。
		// 单行模型说明: 发布后可继续编辑 (保存对新发起即时生效); 在途实例走自身快照, 不受影响。
		DefinitionPublish(ctx context.Context, in *v1.FlowDefinitionPublishReq) (res *v1.FlowDefinitionPublishRes, err error)
		// DefinitionDisable 停用一个已发布版本 (不可再发起; 在途实例不受影响)。
		DefinitionDisable(ctx context.Context, in *v1.FlowDefinitionDisableReq) (res *v1.FlowDefinitionDisableRes, err error)
		// DesignerOptions 设计器选项: 启用用户 + 启用角色。
		DesignerOptions(ctx context.Context, in *v1.FlowDesignerOptionsReq) (res *v1.FlowDesignerOptionsRes, err error)
		// InstanceDraftSave 保存草稿: 不校验表单必填、不落任务。in.Id=0 新建, >0 覆盖本人未提交草稿
		// (同一弹窗内反复保存复用同一行, 不堆积)。
		InstanceDraftSave(ctx context.Context, in *v1.FlowInstanceDraftSaveReq) (res *v1.FlowInstanceDraftSaveRes, err error)
		// InstanceDraftDelete 删除草稿: 仅本人草稿 (管理员可清理任意草稿); 已提交的实例不走此入口。
		InstanceDraftDelete(ctx context.Context, in *v1.FlowInstanceDraftDeleteReq) (res *v1.FlowInstanceDraftDeleteRes, err error)
		// InstanceStart 发起流程: 校验定义/表单 → 建实例(携带表单/节点树快照) → 从发起节点推进。
		InstanceStart(ctx context.Context, in *v1.FlowInstanceStartReq) (res *v1.FlowInstanceStartRes, err error)
		// InstanceList 实例列表 (todo/done/mine/ccme/draft 个人视角 + all 管理员全局视角)。
		InstanceList(ctx context.Context, in *v1.FlowInstanceListReq) (res *v1.FlowInstanceListRes, err error)
		// InstanceDetail 实例详情: 表单/节点树取实例快照 (存量旧数据兜底定义行) + 任务 + 时间线。
		InstanceDetail(ctx context.Context, in *v1.FlowInstanceDetailReq) (res *v1.FlowInstanceDetailRes, err error)
		// InstanceCancel 发起人撤销流程 (运行中、退回待重提或已撤回待重提均可撤销)。
		InstanceCancel(ctx context.Context, in *v1.FlowInstanceCancelReq) (res *v1.FlowInstanceCancelRes, err error)
		// InstanceWithdraw 发起人撤回: 尚无任何审批人同意时收回流程, 实例转入已撤回态(7)。
		// 与撤销的区别: 撤销是终态(4)并触发 OnCanceled; 撤回是"收回待改"——实例未结束,
		// 修改表单后重新提交 (复用 InstanceResubmit), 业务回调 OnWithdrawn (未注册回退 OnReturned)。
		// 时机约束: 本轮已有审批人同意 (存在状态2任务) 则不可撤回, 提示改走撤销;
		// 驳回退回重提的旧轮同意已被置为失效(6), 不构成阻断。
		InstanceWithdraw(ctx context.Context, in *v1.FlowInstanceWithdrawReq) (res *v1.FlowInstanceWithdrawRes, err error)
		// InstanceResubmit 重新提交: 仅退回态(6)/已撤销(4)/已撤回(7)且发起人可操作 —— 撤销后仍可改表单再次发起。
		// 沿用实例快照的流程定义 (可顺带修改表单数据); 重新提交流程从头重走, 历史轮次保留。
		InstanceResubmit(ctx context.Context, in *v1.FlowInstanceResubmitReq) (res *v1.FlowInstanceResubmitRes, err error)
		// InstanceTerminate 管理员终止流程: 运行中实例立即结束, 待办作废、原同意置已失效。
		InstanceTerminate(ctx context.Context, in *v1.FlowInstanceTerminateReq) (res *v1.FlowInstanceTerminateRes, err error)
		// InstanceUrge 催办: 通知实例当前全部待办审批人 (同实例 10 分钟内限一次)。
		// 发起人可催办自己的流程; 管理员可对任意运行中流程催办 (流程推进受阻时的干预手段)。
		InstanceUrge(ctx context.Context, in *v1.FlowInstanceUrgeReq) (res *v1.FlowInstanceUrgeRes, err error)
		// DefinitionPreview 流程预览: 按节点树顺序平铺审批/抄送节点 (条件分支内的节点也包含),
		// 审批人规则按**当前登录用户**解析成文案 —— 部门主管解析为具体人、指定成员显示昵称、
		// 发起人自选提示待选择, 让用户发起前就知道"提交后谁来审"。
		// 管理员可预览任意定义; 普通用户仅可预览自己有权发起的已发布流程。
		DefinitionPreview(ctx context.Context, in *v1.FlowDefinitionPreviewReq) (res *v1.FlowDefinitionPreviewRes, err error)
		// StatsOverview 流程概览: scope=mine 为当前用户视角 (待办/抄送/已办/我发起的),
		// scope=all 为管理员全局视角 (在 mine 基础上叠加全局计数)。
		StatsOverview(ctx context.Context, in *v1.FlowStatsOverviewReq) (res *v1.FlowStatsOverviewRes, err error)
		// InstanceExport 实例导出 (xlsx): 过滤条件与列表一致, 不分页, 上限 exportMaxRows 行。
		// todo/done/ccme 视角带"我的"列 (处理结果/意见/处理时间), mine/all 视角为通用列。
		InstanceExport(ctx context.Context, in *v1.FlowInstanceExportReq) (res *v1.FlowInstanceExportRes, err error)
		// TaskApprove 同意: 或签首签即过节点, 会签须全部同意后过节点并推进。
		// 事务内核 approveInTx 与超时自动通过 (timeoutScan) 共用; 单条路径抽成 approveOne 供批量复用。
		TaskApprove(ctx context.Context, in *v1.FlowTaskApproveReq) (res *v1.FlowTaskApproveRes, err error)
		// TaskBatchApprove 批量同意: 待办列表一次处理多任务。
		// 逐条走单条同意的完整路径 (独立事务/独立通知/独立业务回调), 单条失败不影响其余;
		// 失败原因 (任务已被并发处理、流程被他人推进结束等) 按条记入 failures 交前端逐条提示。
		TaskBatchApprove(ctx context.Context, in *v1.FlowTaskBatchApproveReq) (res *v1.FlowTaskBatchApproveRes, err error)
		// TaskReject 驳回: 节点级动作 —— 驳回者的待办置已驳回, 同节点其余待办作废。
		// 回退目标二选一: 默认退回发起人 (发起人可修改后重新提交或撤销);
		// targetNodeId 非空时退回到该**已审批节点**重新处理 (实例保持运行, 从该节点起依次重审)。
		// 或签/会签语义一致: 会签任一成员驳回即该节点驳回, 走同一条驳回路径。
		TaskReject(ctx context.Context, in *v1.FlowTaskRejectReq) (res *v1.FlowTaskRejectRes, err error)
		// TaskTransfer 转办 / 管理员改派: 把一个待办审批任务转给指定人处理。
		//   - 处理人本人操作 = 转办: 原任务置已转出 (状态4), 目标人生成同节点新待办; 会签同伴不受影响。
		//   - 管理员操作他人任务 = 改派 (审批人请假/离职等场景的干预手段): 语义同转办,
		//     另行通知原处理人"你的待办已被改派, 无需再处理", 流转记录标注"管理员改派"。
		//
		// 两种情况办理期限均不重置 (换人办事, 节点期限不变)。
		TaskTransfer(ctx context.Context, in *v1.FlowTaskTransferReq) (res *v1.FlowTaskTransferRes, err error)
		// TaskDelegate 委派: 将我的待办交给被委托人先行处理 (代办后回到我终审)。
		// 与转办的区别: 转办后原审批人出局; 委派后原任务置已委派(状态7)挂起,
		// 被委托人生成 delegate_from_id 指向原任务的代办待办, 其通过「委派处理」
		// 提交意见后任务回到原审批人做最终同意/驳回。
		// 或签/会签计数时该对任务整体仍算一票: 原任务(7)不计待办, 代办行(1)计一票。
		TaskDelegate(ctx context.Context, in *v1.FlowTaskDelegateReq) (res *v1.FlowTaskDelegateRes, err error)
		// TaskDelegateResolve 委派处理: 被委托人提交处理意见, 任务回到原审批人终审。
		// 被委托人行置委办完成(状态8, 终态, 不计入会签/或签统计); 原任务从已委派(7)
		// 恢复为待办(1)。若节点/实例已被并发动作推进 (原任务已作废), 仅收尾被委托人行。
		TaskDelegateResolve(ctx context.Context, in *v1.FlowTaskDelegateResolveReq) (res *v1.FlowTaskDelegateResolveRes, err error)
		// TaskAppend 加签: 以我的待办所在节点为锚, 追加必要审批人。
		// 语义 (钉钉式"同时加签"): 节点全部待办转为会签 —— 原处理人与新加人均须同意,
		// 节点才通过 (任一驳回=该节点驳回, 按所选目标回退); 新任务沿用本轮 receive_time, 流程图聚合同一轮次。
		// 已是该节点待办/本轮已同意过的人不再加入 (会签下重复加签会要求其二次同意)。
		TaskAppend(ctx context.Context, in *v1.FlowTaskAppendReq) (res *v1.FlowTaskAppendRes, err error)
		// TaskReduce 减签: 从当前节点移除指定待办审批人 (任务置已作废, 至少保留一人)。
		// 仅移除待办任务; 已同意的不回退 (会签已投的票有效); 被移除人收到待办作废通知。
		TaskReduce(ctx context.Context, in *v1.FlowTaskReduceReq) (res *v1.FlowTaskReduceRes, err error)
		// TaskRead 抄送已读。
		TaskRead(ctx context.Context, in *v1.FlowTaskReadReq) (res *v1.FlowTaskReadRes, err error)
		// TaskReadAll 抄送全部已读: 当前用户名下全部未读抄送一次标记 (角标/列表同步清零), 返回本次标记条数。
		TaskReadAll(ctx context.Context, in *v1.FlowTaskReadAllReq) (res *v1.FlowTaskReadAllRes, err error)
		// TaskCount 我的待办/待阅数量。
		TaskCount(ctx context.Context, in *v1.FlowTaskCountReq) (res *v1.FlowTaskCountRes, err error)
	}
)

var (
	localFlow IFlow
)

func Flow() IFlow {
	if localFlow == nil {
		panic("implement not found for interface IFlow, forgot register?")
	}
	return localFlow
}

func RegisterFlow(i IFlow) {
	localFlow = i
}
