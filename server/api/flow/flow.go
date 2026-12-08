// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package flow

import (
	"context"

	"hinay.cn/admin/api/flow/v1"
)

type IFlowV1 interface {
	FlowDefinitionList(ctx context.Context, req *v1.FlowDefinitionListReq) (res *v1.FlowDefinitionListRes, err error)
	FlowDefinitionUsable(ctx context.Context, req *v1.FlowDefinitionUsableReq) (res *v1.FlowDefinitionUsableRes, err error)
	FlowDefinitionDetail(ctx context.Context, req *v1.FlowDefinitionDetailReq) (res *v1.FlowDefinitionDetailRes, err error)
	FlowDefinitionPreview(ctx context.Context, req *v1.FlowDefinitionPreviewReq) (res *v1.FlowDefinitionPreviewRes, err error)
	FlowDefinitionCreate(ctx context.Context, req *v1.FlowDefinitionCreateReq) (res *v1.FlowDefinitionCreateRes, err error)
	FlowDefinitionUpdate(ctx context.Context, req *v1.FlowDefinitionUpdateReq) (res *v1.FlowDefinitionUpdateRes, err error)
	FlowDefinitionDelete(ctx context.Context, req *v1.FlowDefinitionDeleteReq) (res *v1.FlowDefinitionDeleteRes, err error)
	FlowDefinitionPublish(ctx context.Context, req *v1.FlowDefinitionPublishReq) (res *v1.FlowDefinitionPublishRes, err error)
	FlowDefinitionDisable(ctx context.Context, req *v1.FlowDefinitionDisableReq) (res *v1.FlowDefinitionDisableRes, err error)
	FlowDesignerOptions(ctx context.Context, req *v1.FlowDesignerOptionsReq) (res *v1.FlowDesignerOptionsRes, err error)
	FlowInstanceStart(ctx context.Context, req *v1.FlowInstanceStartReq) (res *v1.FlowInstanceStartRes, err error)
	FlowInstanceList(ctx context.Context, req *v1.FlowInstanceListReq) (res *v1.FlowInstanceListRes, err error)
	FlowInstanceDraftSave(ctx context.Context, req *v1.FlowInstanceDraftSaveReq) (res *v1.FlowInstanceDraftSaveRes, err error)
	FlowInstanceDraftDelete(ctx context.Context, req *v1.FlowInstanceDraftDeleteReq) (res *v1.FlowInstanceDraftDeleteRes, err error)
	FlowInstanceExport(ctx context.Context, req *v1.FlowInstanceExportReq) (res *v1.FlowInstanceExportRes, err error)
	FlowInstanceComment(ctx context.Context, req *v1.FlowInstanceCommentReq) (res *v1.FlowInstanceCommentRes, err error)
	FlowInstanceDetail(ctx context.Context, req *v1.FlowInstanceDetailReq) (res *v1.FlowInstanceDetailRes, err error)
	FlowInstanceResubmit(ctx context.Context, req *v1.FlowInstanceResubmitReq) (res *v1.FlowInstanceResubmitRes, err error)
	FlowInstanceCancel(ctx context.Context, req *v1.FlowInstanceCancelReq) (res *v1.FlowInstanceCancelRes, err error)
	FlowInstanceWithdraw(ctx context.Context, req *v1.FlowInstanceWithdrawReq) (res *v1.FlowInstanceWithdrawRes, err error)
	FlowInstanceTerminate(ctx context.Context, req *v1.FlowInstanceTerminateReq) (res *v1.FlowInstanceTerminateRes, err error)
	FlowInstanceUrge(ctx context.Context, req *v1.FlowInstanceUrgeReq) (res *v1.FlowInstanceUrgeRes, err error)
	FlowTaskApprove(ctx context.Context, req *v1.FlowTaskApproveReq) (res *v1.FlowTaskApproveRes, err error)
	FlowTaskBatchApprove(ctx context.Context, req *v1.FlowTaskBatchApproveReq) (res *v1.FlowTaskBatchApproveRes, err error)
	FlowTaskReject(ctx context.Context, req *v1.FlowTaskRejectReq) (res *v1.FlowTaskRejectRes, err error)
	FlowTaskTransfer(ctx context.Context, req *v1.FlowTaskTransferReq) (res *v1.FlowTaskTransferRes, err error)
	FlowTaskDelegate(ctx context.Context, req *v1.FlowTaskDelegateReq) (res *v1.FlowTaskDelegateRes, err error)
	FlowTaskDelegateResolve(ctx context.Context, req *v1.FlowTaskDelegateResolveReq) (res *v1.FlowTaskDelegateResolveRes, err error)
	FlowTaskAppend(ctx context.Context, req *v1.FlowTaskAppendReq) (res *v1.FlowTaskAppendRes, err error)
	FlowTaskReduce(ctx context.Context, req *v1.FlowTaskReduceReq) (res *v1.FlowTaskReduceRes, err error)
	FlowTaskRead(ctx context.Context, req *v1.FlowTaskReadReq) (res *v1.FlowTaskReadRes, err error)
	FlowTaskReadAll(ctx context.Context, req *v1.FlowTaskReadAllReq) (res *v1.FlowTaskReadAllRes, err error)
	FlowTaskCount(ctx context.Context, req *v1.FlowTaskCountReq) (res *v1.FlowTaskCountRes, err error)
	FlowStatsOverview(ctx context.Context, req *v1.FlowStatsOverviewReq) (res *v1.FlowStatsOverviewRes, err error)
}
