package flow

import (
	"context"

	"hinay.cn/admin/api/flow/v1"
	"hinay.cn/admin/internal/service"
)

func (c *ControllerV1) FlowStatsOverview(ctx context.Context, req *v1.FlowStatsOverviewReq) (res *v1.FlowStatsOverviewRes, err error) {
	return service.Flow().StatsOverview(ctx, req)
}
