// Package ormfill ORM 钩子层: 审计字段自动填充 (create_id / update_id, 本文件)
// + 租户行级隔离注入 (tenantorm.go), 数据库无关。
//
// 实现方式: 参照 GoFrame "接口回调" 机制 (goframe.org/docs/core/gdb-interface-callback),
// 用钩子驱动覆盖注册目标数据库驱动, 并重写 DoInsert / DoUpdate / DoDelete / DoQuery /
// DoExec (driver.go)。本包不 import 任何 contrib 驱动: 具体驱动与方言档 (Dialect) 都由
// ormfill/driver/<方言> 子包自带 (driver/<方言>/dialect.go), 注册时经 Wrap(typ, 方言档,
// 构造器) 交给本包, 应用在 main.go 按需空白导入 (GoFrame 约定)。新增数据库 = 新增一个
// 驱动子包 (方言档 + Wrap 注册) + 配套全形态用例, 本包零改动。
// 换数据库 = 改驱动子包导入 + 同步 database.*.type; 未装钩子的类型会被 Guard 拒绝启动
// (静默失效比启动失败危险得多)。由于不触碰 internal/dao 下的任何文件,
// `gf gen dao` 重新生成后无需恢复。
//
// 填充规则 (仅对 fillTables 白名单内的业务表生效):
//   - INSERT: create_id = 当前登录用户, update_id = 当前登录用户;
//   - UPDATE: update_id = 当前登录用户;
//   - 无登录上下文 (定时任务/异步日志等后台写入) 时不填充, 字段保持默认值 0。
//
// 业务代码不得手动写入这两个字段; 新业务表需在 fillTables 登记表名
// (白名单必须与实际建了这两列的表严格一致, 多填会报未知列)。
package ormfill

import (
	"context"

	"hinay.cn/admin/internal/consts"
	"hinay.cn/admin/internal/model"
)

// 审计字段列名。
const (
	columnCreateId = "create_id"
	columnUpdateId = "update_id"
)

// fillTables 需要 create_id/update_id 审计字段自动填充的业务表白名单。
// 注意: 必须与实际建了这两列的表严格一致 (白名单外不填充, 多填会报未知列)。
// 说明: biz_message_read / biz_message_target 为无 created_at 的纯关联表
// (已读关系的 user_id 即行为人), 不纳入审计字段。
var fillTables = map[string]struct{}{
	"sys_user":      {},
	"sys_role":      {},
	"sys_role_org":  {},
	"sys_org":       {},
	"sys_menu":      {},
	"sys_api":       {},
	"sys_dict_type": {},
	"sys_dict_data": {},
	"sys_config":    {},
	"sys_file":      {},
	"sys_job":       {},
	"biz_message":   {},
	// 审批流 (wf_task/wf_record 为行为表, 行为人即 assignee/operator, 不纳入;
	// sys_user_post 为纯关联表, 不纳入)
	"wf_definition": {},
	"wf_instance":   {},
	"sys_post":      {},
	// 业务审批 Demo: 请假申请 (flow_status/flow_instance 由引擎回调维护)
	"biz_leave": {},
	// 内容管理 CMS (栏目/文章)
	"cms_category": {},
	"cms_article":  {},
	// 租户 (平台表; sys_tenant_menu 为纯关系表, 不纳入 —— 同 sys_user_totp 先例)
	"sys_tenant":         {},
	"sys_tenant_package": {},
}

// loginUserId 从请求上下文提取当前登录用户 ID (与 Auth 中间件的
// context.WithValue(ctx, consts.CtxUserKey, user) 双写键一致),
// 无登录上下文 (后台任务/异步写入) 返回 0。
func loginUserId(ctx context.Context) uint64 {
	if v := ctx.Value(consts.CtxUserKey); v != nil {
		if u, ok := v.(*model.LoginUser); ok && u != nil {
			return u.UserId
		}
	}
	return 0
}
