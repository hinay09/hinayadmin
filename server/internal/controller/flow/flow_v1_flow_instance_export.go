package flow

import (
	"context"

	"hinay.cn/admin/api/flow/v1"
	"hinay.cn/admin/internal/service"
)

func (c *ControllerV1) FlowInstanceExport(ctx context.Context, req *v1.FlowInstanceExportReq) (res *v1.FlowInstanceExportRes, err error) {
	return service.Flow().InstanceExport(ctx, req)
}
