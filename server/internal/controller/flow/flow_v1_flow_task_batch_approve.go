package flow

import (
	"context"

	"hinay.cn/admin/api/flow/v1"
	"hinay.cn/admin/internal/service"
)

func (c *ControllerV1) FlowTaskBatchApprove(ctx context.Context, req *v1.FlowTaskBatchApproveReq) (res *v1.FlowTaskBatchApproveRes, err error) {
	return service.Flow().TaskBatchApprove(ctx, req)
}
