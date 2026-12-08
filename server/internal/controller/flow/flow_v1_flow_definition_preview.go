package flow

import (
	"context"

	"hinay.cn/admin/api/flow/v1"
	"hinay.cn/admin/internal/service"
)

func (c *ControllerV1) FlowDefinitionPreview(ctx context.Context, req *v1.FlowDefinitionPreviewReq) (res *v1.FlowDefinitionPreviewRes, err error) {
	return service.Flow().DefinitionPreview(ctx, req)
}
