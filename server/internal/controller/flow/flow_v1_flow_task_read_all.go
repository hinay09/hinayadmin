package flow

import (
	"context"

	"hinay.cn/admin/api/flow/v1"
	"hinay.cn/admin/internal/service"
)

func (c *ControllerV1) FlowTaskReadAll(ctx context.Context, req *v1.FlowTaskReadAllReq) (res *v1.FlowTaskReadAllRes, err error) {
	return service.Flow().TaskReadAll(ctx, req)
}
