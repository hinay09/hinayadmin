package flow

import (
	"context"

	"hinay.cn/admin/api/flow/v1"
	"hinay.cn/admin/internal/service"
)

func (c *ControllerV1) FlowInstanceDraftDelete(ctx context.Context, req *v1.FlowInstanceDraftDeleteReq) (res *v1.FlowInstanceDraftDeleteRes, err error) {
	return service.Flow().InstanceDraftDelete(ctx, req)
}
