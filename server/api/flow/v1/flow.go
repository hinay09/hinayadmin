// Package v1 自由审批流接口契约。
//
// flow_conf 节点树 JSON 约定 (钉钉式纵向树):
//
//	{
//	  "id": "start", "type": "start", "name": "发起人", "child": { ... }
//	}
//	节点类型: start=发起 / approver=审批 / cc=抄送 / condition=条件分支
//	approver/cc 节点: approverType(user|role|selfSelect|superior|initiator)
//	                 + approverIds([]uint64) + signType(any=或签,all=会签)
//	condition 节点: branches[]{name,isDefault,conditions,child};
//	                 conditions 外层 OR、内层 AND, 条件 {field,op,value},
//	                 op: eq/ne/gt/lt/ge/le/in
//	start 节点: startScope(all=全员|user=指定成员|role=指定角色) + startIds([]uint64)
//	            为发起权限范围 (仅约束人工发起入口; 业务模块 StartForBiz 由业务权限自行控制)
//	approver 节点可选 autoPass=initiator: 审批人为发起人本人时自动通过 (免自审)
//
// form_conf 表单字段 JSON 约定: [{key,label,type,input|number|textarea|select|date,options[],required}]
package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	"hinay.cn/admin/utility/response"
)

// ============================================================
// 流程定义
// ============================================================

// FlowDefinitionItem 流程定义条目。
type FlowDefinitionItem struct {
	Id         uint64      `json:"id"        dc:"定义版本行ID"`
	FlowKey    string      `json:"flowKey"   dc:"流程标识"`
	Name       string      `json:"name"`
	FormConf   string      `json:"formConf"  dc:"表单字段定义 JSON 字符串"`
	FlowConf   string      `json:"flowConf"  dc:"节点树定义 JSON 字符串"`
	Version    int         `json:"version"    dc:"版本:0=草稿,>=1=已发布版本号"`
	Status     int         `json:"status"     dc:"状态:0=草稿,1=已发布,2=已停用"`
	Remark     string      `json:"remark"     dc:"备注 (同时作为发起入口的流程说明展示)"`
	Category   string      `json:"category"   dc:"流程分类 (自由文本分组, 如 人事/财务/行政; 空=未分类)"`
	Icon       string      `json:"icon"       dc:"发起入口图标 (Element Plus 图标组件名, 空=默认)"`
	StartScope string      `json:"startScope" dc:"发起权限范围:all=全员,user=指定成员,role=指定角色 (取自节点树 start 节点)"`
	CreatedAt  *gtime.Time `json:"createdAt"`
	UpdatedAt  *gtime.Time `json:"updatedAt"`
}

// FlowDefinitionListReq 流程定义分页列表。
type FlowDefinitionListReq struct {
	g.Meta   `path:"/flow/definitions" tags:"Flow" method:"get" summary:"流程定义列表"`
	Keyword  string `json:"keyword"  in:"query" dc:"名称/标识模糊搜索"`
	Status   *int   `json:"status"   in:"query" dc:"状态:0=草稿,1=已发布,2=已停用"`
	Version  *int   `json:"version"  in:"query" dc:"版本号精确筛选:0=草稿,N=vN"`
	Category string `json:"category" in:"query" dc:"分类精确筛选"`
	Page     int    `json:"page"     in:"query" d:"1"`
	PageSize int    `json:"pageSize" in:"query" d:"10"`
}

// FlowDefinitionListRes 列表响应。
type FlowDefinitionListRes response.PageResult

// FlowDefinitionUsableReq 可发起的流程 (每个 flow_key 取最新已发布且未停用版本)。
type FlowDefinitionUsableReq struct {
	g.Meta `path:"/flow/definitions/usable" tags:"Flow" method:"get" summary:"可发起的流程列表"`
}

// FlowDefinitionUsableRes 可发起列表响应 (含表单/节点树配置, 供发起弹窗渲染)。
type FlowDefinitionUsableRes struct {
	List []*FlowDefinitionItem `json:"list"`
}

// FlowDefinitionDetailReq 定义详情。
type FlowDefinitionDetailReq struct {
	g.Meta `path:"/flow/definitions/{id}" tags:"Flow" method:"get" summary:"流程定义详情"`
	Id     uint64 `json:"id" in:"path" v:"required"`
}

// FlowDefinitionDetailRes 详情响应。
type FlowDefinitionDetailRes struct {
	*FlowDefinitionItem
}

// FlowPreviewNode 流程预览节点: 审批/抄送节点按**当前用户**视角解析出的规则文案
// (如部门主管解析为具体人、指定成员显示昵称、发起人自选提示待选择), 供发起前预览。
type FlowPreviewNode struct {
	NodeId   string `json:"nodeId"`
	NodeName string `json:"nodeName"`
	NodeType string `json:"nodeType" dc:"approver=审批,cc=抄送"`
	Text     string `json:"text" dc:"解析后的规则文案 (含签核方式/办理期限摘要)"`
}

// FlowDefinitionPreviewReq 流程预览 (发起前查看"谁会审批"): 按当前登录用户解析节点审批人规则。
type FlowDefinitionPreviewReq struct {
	g.Meta `path:"/flow/definitions/{id}/preview" tags:"Flow" method:"get" summary:"流程预览(按当前用户解析审批人)"`
	Id     uint64 `json:"id" in:"path" v:"required"`
}

// FlowDefinitionPreviewRes 预览响应 (按节点树顺序平铺, 条件分支内的节点也包含在内)。
type FlowDefinitionPreviewRes struct {
	Nodes []*FlowPreviewNode `json:"nodes"`
}

// FlowDefinitionCreateReq 新增流程定义 (草稿)。
type FlowDefinitionCreateReq struct {
	g.Meta   `path:"/flow/definitions" tags:"Flow" method:"post" summary:"新增流程定义"`
	FlowKey  string `json:"flowKey"  v:"length:0,64#流程标识长度 0-64"`
	Name     string `json:"name"     v:"required|length:1,128#请输入流程名称|名称长度 1-128"`
	FormConf string `json:"formConf" dc:"表单字段定义 JSON 字符串"`
	FlowConf string `json:"flowConf" dc:"节点树定义 JSON 字符串"`
	Remark   string `json:"remark"`
	Category string `json:"category" v:"length:0,32#分类长度 0-32"`
	Icon     string `json:"icon"     v:"length:0,64#图标名长度 0-64"`
}

// FlowDefinitionCreateRes 新增响应。
type FlowDefinitionCreateRes struct {
	Id uint64 `json:"id"`
}

// FlowDefinitionUpdateReq 修改流程定义 (仅草稿可改)。
type FlowDefinitionUpdateReq struct {
	g.Meta   `path:"/flow/definitions/{id}" tags:"Flow" method:"put" summary:"修改流程定义"`
	Id       uint64 `json:"id" in:"path" v:"required"`
	Name     string `json:"name"     v:"required|length:1,128#请输入流程名称|名称长度 1-128"`
	FlowKey  string `json:"flowKey"  v:"length:0,64#流程标识长度 0-64"`
	FormConf string `json:"formConf"`
	FlowConf string `json:"flowConf"`
	Remark   string `json:"remark"`
	Category string `json:"category" v:"length:0,32#分类长度 0-32"`
	Icon     string `json:"icon"     v:"length:0,64#图标名长度 0-64"`
}

// FlowDefinitionUpdateRes 修改响应。
type FlowDefinitionUpdateRes struct{}

// FlowDefinitionDeleteReq 删除流程定义 (仅草稿可删)。
type FlowDefinitionDeleteReq struct {
	g.Meta `path:"/flow/definitions/{id}" tags:"Flow" method:"delete" summary:"删除流程定义(仅草稿)"`
	Id     uint64 `json:"id" in:"path" v:"required"`
}

// FlowDefinitionDeleteRes 删除响应。
type FlowDefinitionDeleteRes struct{}

// FlowDefinitionPublishReq 发布定义: 以草稿当前内容生成新版本行 (已发布版本不可变)。
type FlowDefinitionPublishReq struct {
	g.Meta `path:"/flow/definitions/{id}/publish" tags:"Flow" method:"post" summary:"发布流程定义"`
	Id     uint64 `json:"id" in:"path" v:"required"`
}

// FlowDefinitionPublishRes 发布响应。
type FlowDefinitionPublishRes struct {
	Id      uint64 `json:"id"      dc:"新版本行ID"`
	Version int    `json:"version" dc:"新版本号"`
}

// FlowDefinitionDisableReq 停用一个已发布版本 (停用后不可再发起, 在途实例不受影响)。
type FlowDefinitionDisableReq struct {
	g.Meta `path:"/flow/definitions/{id}/disable" tags:"Flow" method:"post" summary:"停用流程定义版本"`
	Id     uint64 `json:"id" in:"path" v:"required"`
}

// FlowDefinitionDisableRes 停用响应。
type FlowDefinitionDisableRes struct{}

// ============================================================
// 设计器选项
// ============================================================

// FlowUserOption 用户选项。
type FlowUserOption struct {
	Id       uint64 `json:"id"`
	Nickname string `json:"nickname"`
	Username string `json:"username"`
	OrgName  string `json:"orgName" dc:"所属组织名称 (选人时区分同名用户, 空=未归属组织)"`
}

// FlowRoleOption 角色选项。
type FlowRoleOption struct {
	Id   uint64 `json:"id"`
	Name string `json:"name"`
	Code string `json:"code"`
}

// FlowPostOption 岗位选项。
type FlowPostOption struct {
	Id   uint64 `json:"id"`
	Code string `json:"code"`
	Name string `json:"name"`
	Kind int    `json:"kind" dc:"1=普通岗,2=主管岗"`
}

// FlowDesignerOptionsReq 设计器/发起弹窗的选项数据。
type FlowDesignerOptionsReq struct {
	g.Meta `path:"/flow/designer/options" tags:"Flow" method:"get" summary:"设计器选项(用户/角色)"`
}

// FlowDesignerOptionsRes 选项响应。
type FlowDesignerOptionsRes struct {
	Users []*FlowUserOption `json:"users"`
	Roles []*FlowRoleOption `json:"roles"`
	Posts []*FlowPostOption `json:"posts"`
}

// ============================================================
// 流程实例
// ============================================================

// FlowInstanceItem 实例条目。
type FlowInstanceItem struct {
	Id              uint64      `json:"id"`
	DefinitionId    uint64      `json:"definitionId"`
	FlowKey         string      `json:"flowKey"`
	BizId           uint64      `json:"bizId"    dc:"业务关联ID, 0=审批中心直接发起"`
	FlowName        string      `json:"flowName"`
	Title           string      `json:"title"`
	Status          int         `json:"status" dc:"1=运行中,2=已通过,4=已撤销,5=已终止,6=已退回待重提,7=已撤回待重提"`
	StartUserId     uint64      `json:"startUserId"`
	StartUserName   string      `json:"startUserName"`
	CurrentNodes    string      `json:"currentNodes" dc:"当前节点名(顿号分隔, 运行中才有)"`
	CurrentUsers    string      `json:"currentUsers" dc:"当前待办处理人(顿号分隔, 运行中才有; 会签为多人)"`
	TaskId          uint64      `json:"taskId" dc:"当前用户的相关任务ID(待办/待阅), 0=无"`
	TaskStatus      int         `json:"taskStatus" dc:"当前用户相关任务状态: 1=待办/待阅, 2=已同意(抄送=已阅), 3=已驳回, 6=已失效, 0=无"`
	TaskReceiveTime *gtime.Time `json:"taskReceiveTime" dc:"任务到达时间(待办停留时长/待阅未读时长的计算起点)"`
	DueTime         *gtime.Time `json:"dueTime" dc:"我的待办办理期限 (待办视角; 节点未配超时则为空)"`
	MyComment       string      `json:"myComment" dc:"我在该实例上的处理意见 (已办视角, 取最近一次动作)"`
	MyActedAt       *gtime.Time `json:"myActedAt" dc:"我的处理时间 (已办视角)"`
	LastUrgeAt      *gtime.Time `json:"lastUrgeAt" dc:"最近一次催办时间 (运行中实例; 用于催办冷却倒计时)"`
	CreatedAt       *gtime.Time `json:"createdAt"`
	UpdatedAt       *gtime.Time `json:"updatedAt" dc:"最近更新时间 (草稿=最近保存时间)"`
	FinishedAt      *gtime.Time `json:"finishedAt"`
}

// FlowInstanceStartReq 发起流程。
type FlowInstanceStartReq struct {
	g.Meta       `path:"/flow/instances" tags:"Flow" method:"post" summary:"发起流程"`
	DefinitionId uint64              `json:"definitionId" v:"required#请选择流程定义"`
	Title        string              `json:"title"        v:"required|length:1,128#请输入申请标题|标题长度 1-128"`
	FormData     map[string]any      `json:"formData"     dc:"表单数据"`
	SelfSelects  map[string][]uint64 `json:"selfSelects" dc:"发起人自选审批人 {nodeId: [userId]}"`
	DraftId      uint64              `json:"draftId"      dc:"由草稿发起: 草稿实例ID (>0 时该草稿转正, 实例ID 不变)"`
}

// FlowInstanceStartRes 发起响应。
type FlowInstanceStartRes struct {
	Id uint64 `json:"id"`
}

// FlowInstanceListReq 实例列表 (按 scope 切换视角; all=管理员全局视角, 跨用户列出全部实例;
// draft=我的草稿箱)。流程标识/发起时间范围对各视角均可用。
type FlowInstanceListReq struct {
	g.Meta      `path:"/flow/instances" tags:"Flow" method:"get" summary:"流程实例列表"`
	Scope       string  `json:"scope"       in:"query" d:"todo" v:"in:todo,done,mine,ccme,draft,all#视角取值 todo/done/mine/ccme/draft/all"`
	Keyword     string  `json:"keyword"     in:"query"`
	Status      *int    `json:"status"      in:"query" dc:"实例状态筛选(mine/all 视角可用)"`
	Statuses    string  `json:"statuses"    in:"query" dc:"实例状态多选, 逗号分隔如 6,7 (mine/all 视角; 优先于 status)"`
	FlowKey     string  `json:"flowKey"     in:"query" dc:"流程标识精确筛选(各视角可用)"`
	TaskStatus  *int    `json:"taskStatus"  in:"query" dc:"我的任务状态筛选: ccme 视角 1=未读,2=已阅; done 视角 2=我同意的,3=我驳回的,6=已失效"`
	StartAt     string  `json:"startAt"     in:"query" dc:"发起时间起 YYYY-MM-DD HH:mm:ss"`
	EndAt       string  `json:"endAt"       in:"query" dc:"发起时间止 YYYY-MM-DD HH:mm:ss"`
	StartUserId *uint64 `json:"startUserId" in:"query" dc:"发起人筛选(仅 all 视角)"`
	Page        int     `json:"page"        in:"query" d:"1"`
	PageSize    int     `json:"pageSize"    in:"query" d:"10"`
}

// FlowInstanceListRes 列表响应。
type FlowInstanceListRes response.PageResult

// FlowInstanceDraftSaveReq 保存草稿 (发起前暂存, 可反复覆盖; 草稿不落任务、不推进、不通知)。
type FlowInstanceDraftSaveReq struct {
	g.Meta       `path:"/flow/instances/draft" tags:"Flow" method:"post" summary:"保存草稿"`
	Id           uint64              `json:"id"           dc:"草稿实例ID, 0=新建"`
	DefinitionId uint64              `json:"definitionId" v:"required#请选择流程"`
	Title        string              `json:"title"        v:"length:0,128#标题长度 0-128"`
	FormData     map[string]any      `json:"formData"     dc:"表单数据 (草稿不校验必填)"`
	SelfSelects  map[string][]uint64 `json:"selfSelects"  dc:"已选的自选审批人 {nodeId: [userId]}"`
}

// FlowInstanceDraftSaveRes 保存草稿响应。
type FlowInstanceDraftSaveRes struct {
	Id uint64 `json:"id"`
}

// FlowInstanceDraftDeleteReq 删除草稿 (仅本人草稿)。
type FlowInstanceDraftDeleteReq struct {
	g.Meta `path:"/flow/instances/drafts/{id}" tags:"Flow" method:"delete" summary:"删除草稿"`
	Id     uint64 `json:"id" in:"path" v:"required"`
}

// FlowInstanceDraftDeleteRes 删除草稿响应。
type FlowInstanceDraftDeleteRes struct{}

// FlowInstanceExportReq 实例导出 (xlsx 附件; 过滤条件与列表一致, 不分页, 上限 5000 行)。
type FlowInstanceExportReq struct {
	g.Meta      `path:"/flow/instances/export" tags:"Flow" method:"get" summary:"流程实例导出"`
	Scope       string  `json:"scope"       in:"query" d:"mine" v:"in:todo,done,mine,ccme,all#视角取值 todo/done/mine/ccme/all"`
	Keyword     string  `json:"keyword"     in:"query"`
	Status      *int    `json:"status"      in:"query"`
	Statuses    string  `json:"statuses"    in:"query"`
	FlowKey     string  `json:"flowKey"     in:"query"`
	TaskStatus  *int    `json:"taskStatus"  in:"query"`
	StartAt     string  `json:"startAt"     in:"query"`
	EndAt       string  `json:"endAt"       in:"query"`
	StartUserId *uint64 `json:"startUserId" in:"query" dc:"发起人筛选(仅 all 视角)"`
}

// FlowInstanceExportRes 导出响应 (内容直接写入响应流)。
type FlowInstanceExportRes struct{}

// FlowInstanceCommentReq 评论: 不改变流程走向, 仅在流转记录追加一条评论并通知发起人与当前审批人。
// 可评论人 = 发起人 / 在该实例上有过审批或抄送任务的人 / 管理员。
type FlowInstanceCommentReq struct {
	g.Meta  `path:"/flow/instances/{id}/comment" tags:"Flow" method:"post" summary:"评论"`
	Id      uint64 `json:"id"      in:"path" v:"required"`
	Content string `json:"content" v:"required|length:1,500#请填写评论内容|评论长度 1-500"`
}

// FlowInstanceCommentRes 评论响应。
type FlowInstanceCommentRes struct{}

// FlowTaskItem 任务条目。
type FlowTaskItem struct {
	Id             uint64      `json:"id"`
	InstanceId     uint64      `json:"instanceId"`
	NodeId         string      `json:"nodeId"`
	NodeName       string      `json:"nodeName"`
	NodeType       int         `json:"nodeType" dc:"1=审批,2=抄送"`
	SignType       int         `json:"signType" dc:"1=或签,2=会签"`
	AssigneeId     uint64      `json:"assigneeId"`
	AssigneeName   string      `json:"assigneeName"`
	DelegateFromId uint64      `json:"delegateFromId" dc:"委派来源任务ID: >0=本人被委派的代办任务, 处理后回到原审批人"`
	Status         int         `json:"status" dc:"1=待办,2=已同意,3=已驳回,4=已转出,5=已作废,6=已失效,7=已委派,8=委办完成"`
	Comment        string      `json:"comment"`
	ReceiveTime    *gtime.Time `json:"receiveTime"`
	DueTime        *gtime.Time `json:"dueTime" dc:"办理期限 (节点超时配置物化, NULL=不限)"`
	ActedAt        *gtime.Time `json:"actedAt"`
}

// FlowRecordItem 流转记录条目。
type FlowRecordItem struct {
	Id           uint64      `json:"id"`
	NodeId       string      `json:"nodeId" dc:"关联节点ID (发起/撤销等实例级动作为空)"`
	NodeName     string      `json:"nodeName"`
	Action       string      `json:"action" dc:"submit/resubmit/approve/autoApprove/reject/back/cancel/withdraw/cc/finish/transfer/delegate/delegateResolve/terminate/urge/append/reduce/comment/timeoutRemind/timeoutTransfer/timeoutApprove"`
	OperatorId   uint64      `json:"operatorId" dc:"0=系统"`
	OperatorName string      `json:"operatorName"`
	Comment      string      `json:"comment"`
	CreatedAt    *gtime.Time `json:"createdAt"`
}

// FlowInstanceDetailReq 实例详情 (表单 + 任务 + 时间线)。
type FlowInstanceDetailReq struct {
	g.Meta `path:"/flow/instances/{id}" tags:"Flow" method:"get" summary:"流程实例详情"`
	Id     uint64 `json:"id" in:"path" v:"required"`
}

// FlowInstanceDetailRes 详情响应。
type FlowInstanceDetailRes struct {
	Instance        *FlowInstanceItem   `json:"instance"`
	FormConf        string              `json:"formConf"`
	FormData        string              `json:"formData" dc:"提交的表单数据 JSON 字符串"`
	FlowConf        string              `json:"flowConf"`
	Tasks           []*FlowTaskItem     `json:"tasks"`
	Records         []*FlowRecordItem   `json:"records"`
	MyPendingTaskId uint64              `json:"myPendingTaskId" dc:"当前用户待办任务ID, 0=无"`
	MyCcTaskId      uint64              `json:"myCcTaskId"      dc:"当前用户待阅任务ID, 0=无"`
	RejectTargets   []*FlowRejectTarget `json:"rejectTargets"   dc:"当前待办可驳回到的目标节点 (历史已通过的审批节点)"`
	CanCancel       bool                `json:"canCancel"       dc:"当前用户是否可撤销"`
	CanWithdraw     bool                `json:"canWithdraw"     dc:"当前用户是否可撤回(发起人+运行中+尚无任何审批人同意)"`
	CanResubmit     bool                `json:"canResubmit"     dc:"当前用户是否可重新提交(退回态/已撤销/已撤回的发起人)"`
	CanUrge         bool                `json:"canUrge"         dc:"当前用户是否可催办(运行中 + 发起人或管理员)"`
	LastUrgeAt      *gtime.Time         `json:"lastUrgeAt"      dc:"最近一次催办时间 (催办冷却倒计时用)"`
	CanComment      bool                `json:"canComment"      dc:"当前用户是否可评论(发起人/参与过审批或抄送/管理员, 且非草稿)"`
	CanTransfer     bool                `json:"canTransfer"     dc:"当前用户是否可改派待办(管理员 + 运行中 + 存在待办审批任务)"`
	PrevSelfSelects map[string][]uint64 `json:"prevSelfSelects" dc:"上一轮自选节点已选审批人 {nodeId: [userId]}, 重提弹窗默认值"`
	// 节点规则文案 (以发起人视角解析实例快照): 流程图上未到达的节点显示"之后谁来审"
	NodeTexts []*FlowPreviewNode `json:"nodeTexts"`
}

// FlowInstanceResubmitReq 发起人修改后重新提交 (退回态/已撤销均可), 流程从头重走。
type FlowInstanceResubmitReq struct {
	g.Meta      `path:"/flow/instances/{id}/resubmit" tags:"Flow" method:"post" summary:"重新提交(退回/撤销后)"`
	Id          uint64              `json:"id" in:"path" v:"required"`
	FormData    map[string]any      `json:"formData" dc:"修改后的表单数据 (不传则沿用原数据)"`
	SelfSelects map[string][]uint64 `json:"selfSelects" dc:"自选审批人 {nodeId: [userId]}"`
}

// FlowInstanceResubmitRes 重提响应。
type FlowInstanceResubmitRes struct{}

// FlowInstanceCancelReq 发起人撤销流程。
type FlowInstanceCancelReq struct {
	g.Meta `path:"/flow/instances/{id}/cancel" tags:"Flow" method:"post" summary:"撤销流程(发起人)"`
	Id     uint64 `json:"id" in:"path" v:"required"`
}

// FlowInstanceCancelRes 撤销响应。
type FlowInstanceCancelRes struct{}

// FlowInstanceWithdrawReq 发起人撤回流程: 尚无任何审批人同意时收回, 实例转入已撤回态(7)。
// 与撤销的区别: 撤销是终态(业务回调 OnCanceled); 撤回是"收回待改"——实例未结束,
// 修改表单后可重新提交 (复用 InstanceResubmit, 业务回调 OnWithdrawn, 未注册时回退 OnReturned)。
type FlowInstanceWithdrawReq struct {
	g.Meta `path:"/flow/instances/{id}/withdraw" tags:"Flow" method:"post" summary:"撤回流程(发起人,尚无审批时)"`
	Id     uint64 `json:"id" in:"path" v:"required"`
}

// FlowInstanceWithdrawRes 撤回响应。
type FlowInstanceWithdrawRes struct{}

// FlowInstanceTerminateReq 终止流程 (管理员): 运行中实例立即结束, 待办作废。
type FlowInstanceTerminateReq struct {
	g.Meta  `path:"/flow/instances/{id}/terminate" tags:"Flow" method:"post" summary:"终止流程(管理员)"`
	Id      uint64 `json:"id"      in:"path" v:"required"`
	Comment string `json:"comment" dc:"终止原因"`
}

// FlowInstanceTerminateRes 终止响应。
type FlowInstanceTerminateRes struct{}

// FlowInstanceUrgeReq 发起人催办: 通知当前所有待办审批人 (同实例 10 分钟限一次)。
type FlowInstanceUrgeReq struct {
	g.Meta  `path:"/flow/instances/{id}/urge" tags:"Flow" method:"post" summary:"催办(发起人)"`
	Id      uint64 `json:"id"      in:"path" v:"required"`
	Comment string `json:"comment" dc:"催办说明 (选填)"`
}

// FlowInstanceUrgeRes 催办响应。
type FlowInstanceUrgeRes struct{}

// ============================================================
// 审批任务
// ============================================================

// FlowTaskApproveReq 同意。
type FlowTaskApproveReq struct {
	g.Meta  `path:"/flow/tasks/{id}/approve" tags:"Flow" method:"post" summary:"同意"`
	Id      uint64 `json:"id" in:"path" v:"required"`
	Comment string `json:"comment"`
}

// FlowTaskApproveRes 同意响应。
type FlowTaskApproveRes struct{}

// FlowTaskBatchApproveItem 批量同意的单条失败明细 (成功条目不返回, 只计数)。
type FlowTaskBatchApproveItem struct {
	TaskId uint64 `json:"taskId"`
	Error  string `json:"error" dc:"失败原因"`
}

// FlowTaskBatchApproveReq 批量同意: 待办列表一次处理多个任务。
// 逐条独立事务, 单条失败 (并发已处理/流程已结束等) 不影响其余, 按条返回成败。
type FlowTaskBatchApproveReq struct {
	g.Meta  `path:"/flow/tasks/batch-approve" tags:"Flow" method:"post" summary:"批量同意"`
	Ids     []uint64 `json:"ids"     v:"required|max-length:100#请选择任务|单次最多批量同意 100 条"` // 切片长度用 max-length (max 是数值比较, 对切片恒失败)
	Comment string   `json:"comment" dc:"审批意见 (选填, 应用于每条)"`
}

// FlowTaskBatchApproveRes 批量同意响应。
type FlowTaskBatchApproveRes struct {
	Total    int                         `json:"total"    dc:"提交条数 (去重后)"`
	Success  int                         `json:"success"  dc:"成功条数"`
	Failures []*FlowTaskBatchApproveItem `json:"failures" dc:"失败明细"`
}

// FlowRejectTarget 可驳回到的目标节点 (本实例历史已通过的审批节点)。
type FlowRejectTarget struct {
	NodeId   string `json:"nodeId"`
	NodeName string `json:"nodeName"`
}

// FlowTaskRejectReq 驳回: 节点级动作 (或签/会签一致, 同节点其余待办一并作废)。
// 默认退回发起人; targetNodeId 指定已审批节点则退回该节点重新处理 (实例保持运行)。
type FlowTaskRejectReq struct {
	g.Meta       `path:"/flow/tasks/{id}/reject" tags:"Flow" method:"post" summary:"驳回"`
	Id           uint64 `json:"id"           in:"path" v:"required"`
	Comment      string `json:"comment"      dc:"驳回意见 (必填)"`
	TargetNodeId string `json:"targetNodeId" dc:"驳回到的已审批节点ID, 空=退回发起人修改后重提"`
}

// FlowTaskRejectRes 驳回响应。
type FlowTaskRejectRes struct{}

// FlowTaskTransferReq 转办: 将我的待办审批任务转给他人处理 (原任务置已转出, 新任务落目标人)。
type FlowTaskTransferReq struct {
	g.Meta       `path:"/flow/tasks/{id}/transfer" tags:"Flow" method:"post" summary:"转办"`
	Id           uint64 `json:"id"           in:"path" v:"required"`
	TargetUserId uint64 `json:"targetUserId" v:"required#请选择转办对象"`
	Comment      string `json:"comment"      dc:"转办说明 (选填)"`
}

// FlowTaskTransferRes 转办响应。
type FlowTaskTransferRes struct{}

// FlowTaskDelegateReq 委派: 将我的待办交给被委托人先行处理。
// 与转办的区别: 转办后原审批人出局; 委派后被委托人仅提交处理意见 (委派处理),
// 任务回到原审批人做最终同意/驳回 —— 被委派的代办任务不能再委派/转办。
type FlowTaskDelegateReq struct {
	g.Meta       `path:"/flow/tasks/{id}/delegate" tags:"Flow" method:"post" summary:"委派(代办后回到原审批人)"`
	Id           uint64 `json:"id"           in:"path" v:"required"`
	TargetUserId uint64 `json:"targetUserId" v:"required#请选择被委托人"`
	Comment      string `json:"comment"      dc:"委派说明 (选填)"`
}

// FlowTaskDelegateRes 委派响应。
type FlowTaskDelegateRes struct{}

// FlowTaskDelegateResolveReq 委派处理: 被委托人提交处理意见, 任务回到原审批人终审。
type FlowTaskDelegateResolveReq struct {
	g.Meta  `path:"/flow/tasks/{id}/delegateResolve" tags:"Flow" method:"post" summary:"委派处理(被委托人提交意见)"`
	Id      uint64 `json:"id"      in:"path" v:"required"`
	Comment string `json:"comment" dc:"处理意见 (选填)"`
}

// FlowTaskDelegateResolveRes 委派处理响应。
type FlowTaskDelegateResolveRes struct{}

// FlowTaskAppendReq 加签: 以我的待办所在节点为锚追加必要审批人。
// 语义 (钉钉式"同时加签"): 节点全部待办转为会签 —— 原处理人与新加人均须同意, 节点才通过。
type FlowTaskAppendReq struct {
	g.Meta  `path:"/flow/tasks/{id}/append" tags:"Flow" method:"post" summary:"加签"`
	Id      uint64   `json:"id"      in:"path" v:"required"`
	UserIds []uint64 `json:"userIds" v:"required#请选择加签人"`
	Comment string   `json:"comment" dc:"加签说明 (选填)"`
}

// FlowTaskAppendRes 加签响应。
type FlowTaskAppendRes struct{}

// FlowTaskReduceReq 减签: 从当前节点移除指定待办审批人 (任务置已作废, 至少保留一人)。
type FlowTaskReduceReq struct {
	g.Meta  `path:"/flow/tasks/{id}/reduce" tags:"Flow" method:"post" summary:"减签"`
	Id      uint64   `json:"id"      in:"path" v:"required"`
	UserIds []uint64 `json:"userIds" v:"required#请选择要移除的审批人"`
	Comment string   `json:"comment" dc:"减签说明 (选填)"`
}

// FlowTaskReduceRes 减签响应。
type FlowTaskReduceRes struct{}

// FlowTaskReadReq 抄送已读。
type FlowTaskReadReq struct {
	g.Meta `path:"/flow/tasks/{id}/read" tags:"Flow" method:"put" summary:"抄送已读"`
	Id     uint64 `json:"id" in:"path" v:"required"`
}

// FlowTaskReadRes 已读响应。
type FlowTaskReadRes struct{}

// FlowTaskReadAllReq 抄送全部已读: 当前用户名下全部未读抄送一次标记 (角标/列表同步清零)。
type FlowTaskReadAllReq struct {
	g.Meta `path:"/flow/tasks/read-all" tags:"Flow" method:"put" summary:"抄送全部已读"`
}

// FlowTaskReadAllRes 全部已读响应。
type FlowTaskReadAllRes struct {
	Affected int `json:"affected" dc:"本次标记已读的条数"`
}

// FlowTaskCountReq 我的待办/待阅数量。
type FlowTaskCountReq struct {
	g.Meta `path:"/flow/tasks/count" tags:"Flow" method:"get" summary:"待办/待阅数量"`
}

// FlowTaskCountRes 数量响应。
type FlowTaskCountRes struct {
	Todo int `json:"todo"`
	Cc   int `json:"cc"`
}

// ============================================================
// 统计
// ============================================================

// FlowStatsFlow 单个流程的发起量 (近 30 天, 按发起量倒序)。
type FlowStatsFlow struct {
	FlowKey string `json:"flowKey"`
	Name    string `json:"name"`
	Count   int    `json:"count"`
}

// FlowStatsOverviewReq 流程概览统计: mine=我的视角; all=管理员全局 (在"我的"之上叠加全局计数)。
type FlowStatsOverviewReq struct {
	g.Meta `path:"/flow/stats/overview" tags:"Flow" method:"get" summary:"流程概览统计"`
	Scope  string `json:"scope" in:"query" d:"mine" v:"in:mine,all#统计视角 mine/all"`
}

// FlowStatsOverviewRes 概览响应。My* 恒为当前用户视角; 其余字段 scope=mine 时为本人口径
// (逾期待办/平均审批耗时/发起量均只统计本人), scope=all 且管理员时为全量口径。
type FlowStatsOverviewRes struct {
	// ---- 我的 ----
	MyTodo       int `json:"myTodo"       dc:"待我审批"`
	MyCcUnread   int `json:"myCcUnread"   dc:"抄送我的未读"`
	MyDone       int `json:"myDone"       dc:"我已处理 (同意/驳回/失效, 按实例去重)"`
	MyStarted    int `json:"myStarted"    dc:"我发起的 (不含草稿)"`
	MyRunning    int `json:"myRunning"    dc:"我发起且运行中"`
	MyToResubmit int `json:"myToResubmit" dc:"我被驳回/撤回待重提"`
	MyDraft      int `json:"myDraft"      dc:"我的草稿"`
	// ---- 全局 (管理员) ----
	Running          int              `json:"running"          dc:"运行中实例"`
	Approved         int              `json:"approved"         dc:"已通过实例"`
	Overdue          int              `json:"overdue"          dc:"逾期待办任务数 (已过办理期限仍未处理; mine=我的逾期待办)"`
	AvgApproveHours  float64          `json:"avgApproveHours"  dc:"近 30 天平均审批耗时 (小时, 同意/驳回的任务从到达至处理; mine=我处理的)"`
	TodayStarted     int              `json:"todayStarted"     dc:"今日发起 (mine=我发起的)"`
	MonthStarted     int              `json:"monthStarted"     dc:"本月发起 (mine=我发起的)"`
	PendingApprovals int              `json:"pendingApprovals" dc:"当前待办审批任务总数"`
	Flows            []*FlowStatsFlow `json:"flows"            dc:"近 30 天发起量 Top 10 (mine=我发起的)"`
	FlowOptions      []*FlowStatsFlow `json:"flowOptions"      dc:"列表筛选下拉: mine=我涉及的流程(我发起的+我处理过/待处理的), all=实例中出现过的全部流程"`
}
