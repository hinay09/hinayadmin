package flow

import (
	"context"

	"hinay.cn/admin/api/flow/v1"
	"hinay.cn/admin/internal/service"
)

func (c *ControllerV1) FlowInstanceDraftSave(ctx context.Context, req *v1.FlowInstanceDraftSaveReq) (res *v1.FlowInstanceDraftSaveRes, err error) {
	return service.Flow().InstanceDraftSave(ctx, req)
}
