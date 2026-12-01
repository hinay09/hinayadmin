// ================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// You can delete these comments if you wish manually maintain this interface file.
// ================================================================================

package service

import (
	"context"

	v1 "hinay.cn/admin/api/leave/v1"
)

type (
	ILeave interface {
		// LeaveList 请假申请分页列表: admin 看全部 (可 Mine=1 只看自己的), 其余仅本人。
		LeaveList(ctx context.Context, in *v1.LeaveListReq) (res *v1.LeaveListRes, err error)
		// LeaveCreate 新增请假申请 (草稿, 不发起审批)。
		LeaveCreate(ctx context.Context, in *v1.LeaveCreateReq) (res *v1.LeaveCreateRes, err error)
		// LeaveUpdate 修改请假申请: 仅本人 (admin 放行), 且未进入审批流或已退回/撤销。
		LeaveUpdate(ctx context.Context, in *v1.LeaveUpdateReq) (res *v1.LeaveUpdateRes, err error)
		// LeaveDelete 删除请假申请: 审批中/退回态不可删 (先撤销), 其余软删。
		LeaveDelete(ctx context.Context, in *v1.LeaveDeleteReq) (res *v1.LeaveDeleteRes, err error)
		// LeaveSubmit 提交审批 (由公共弹窗 FlowSubmitDialog 触发, :show-form=false 模式:
		// 表单数据由 buildFormData 从业务表组装, 弹窗产出 selfSelects 透传引擎):
		//   - 草稿 (flow_instance=0): flow.StartForBiz 发起新实例;
		//   - 被退回(2)/已撤销(3): 复用原实例 InstanceResubmit, 流程从头重走、历史保留,
		//     表单快照以业务表最新字段重建。
		//
		// 双击防线: 前端按钮 loading + 回填条件更新 (引擎实例状态机天然拒绝重复重提)。
		LeaveSubmit(ctx context.Context, in *v1.LeaveSubmitReq) (res *v1.LeaveSubmitRes, err error)
		// LeaveCancel 撤销审批: 转调引擎 InstanceCancel (校验发起人/实例状态),
		// flow_status=3 由 OnCanceled 回调写回 —— 本方法不直接改审批状态。
		LeaveCancel(ctx context.Context, in *v1.LeaveCancelReq) (res *v1.LeaveCancelRes, err error)
	}
)

var (
	localLeave ILeave
)

func Leave() ILeave {
	if localLeave == nil {
		panic("implement not found for interface ILeave, forgot register?")
	}
	return localLeave
}

func RegisterLeave(i ILeave) {
	localLeave = i
}
