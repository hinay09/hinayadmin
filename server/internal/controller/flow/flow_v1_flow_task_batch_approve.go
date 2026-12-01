package flow

import (
	"context"

	"github.com/gogf/gf/v2/errors/gcode"
	"github.com/gogf/gf/v2/errors/gerror"

	"hinay.cn/admin/api/flow/v1"
)

func (c *ControllerV1) FlowTaskBatchApprove(ctx context.Context, req *v1.FlowTaskBatchApproveReq) (res *v1.FlowTaskBatchApproveRes, err error) {
	return nil, gerror.NewCode(gcode.CodeNotImplemented)
}
