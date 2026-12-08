package flow

import (
	"context"

	"hinay.cn/admin/api/flow/v1"
	"hinay.cn/admin/internal/service"
)

func (c *ControllerV1) FlowInstanceComment(ctx context.Context, req *v1.FlowInstanceCommentReq) (res *v1.FlowInstanceCommentRes, err error) {
	return service.Flow().InstanceComment(ctx, req)
}
