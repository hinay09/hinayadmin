// =================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// =================================================================================

package entity

import (
	"github.com/gogf/gf/v2/os/gtime"
)

// SysJob is the golang structure for table sys_job.
type SysJob struct {
	Id               uint64      `json:"id"               orm:"id"                description:"任务ID"`                                        // 任务ID
	TenantId         uint64      `json:"tenantId"         orm:"tenant_id"         description:"租户ID(平台级任务=1; 执行时按该列构造租户上下文)"`                // 租户ID(平台级任务=1; 执行时按该列构造租户上下文)
	Name             string      `json:"name"             orm:"name"              description:"任务名称"`                                        // 任务名称
	Handler          string      `json:"handler"          orm:"handler"           description:"处理器名称(需已注册)"`                                 // 处理器名称(需已注册)
	CronExpr         string      `json:"cronExpr"         orm:"cron_expr"         description:"cron表达式(6位: 秒 分 时 日 月 周)"`                    // cron表达式(6位: 秒 分 时 日 月 周)
	Params           string      `json:"params"           orm:"params"            description:"任务参数(JSON, 可空)"`                              // 任务参数(JSON, 可空)
	ConcurrentPolicy string      `json:"concurrentPolicy" orm:"concurrent_policy" description:"并发策略:allow=各实例并行,skip=跨实例互斥(Redis锁,多副本部署推荐)"` // 并发策略:allow=各实例并行,skip=跨实例互斥(Redis锁,多副本部署推荐)
	Status           int         `json:"status"           orm:"status"            description:"状态:1=启动,0=暂停"`                                // 状态:1=启动,0=暂停
	Remark           string      `json:"remark"           orm:"remark"            description:"备注"`                                          // 备注
	CreateId         uint64      `json:"createId"         orm:"create_id"         description:"创建人ID(ORM自动填充)"`                              // 创建人ID(ORM自动填充)
	UpdateId         uint64      `json:"updateId"         orm:"update_id"         description:"最后修改人ID(ORM自动填充)"`                            // 最后修改人ID(ORM自动填充)
	CreatedAt        *gtime.Time `json:"createdAt"        orm:"created_at"        description:"创建时间"`                                        // 创建时间
	UpdatedAt        *gtime.Time `json:"updatedAt"        orm:"updated_at"        description:"更新时间"`                                        // 更新时间
	DeletedAt        *gtime.Time `json:"deletedAt"        orm:"deleted_at"        description:"删除时间(软删)"`                                    // 删除时间(软删)
}
