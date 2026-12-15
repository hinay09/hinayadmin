// Package flow 自由审批流业务逻辑 — 流程实例。
package flow

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"github.com/gogf/gf/v2/util/gconv"

	v1 "hinay.cn/admin/api/flow/v1"
	"hinay.cn/admin/internal/dao"
	"hinay.cn/admin/internal/model/entity"
	"hinay.cn/admin/utility/contextx"
	"hinay.cn/admin/utility/response"
	"hinay.cn/admin/utility/xerror"
)

// InstanceStart 发起流程: 校验定义/表单 → 建实例(携带表单/节点树快照) → 从发起节点推进。
func (s *sFlow) InstanceStart(ctx context.Context, in *v1.FlowInstanceStartReq) (res *v1.FlowInstanceStartRes, err error) {
	uid := contextx.UserId(ctx)
	if uid == 0 {
		return nil, xerror.New(xerror.CodeUnauthorized)
	}
	user := contextx.LoginUser(ctx)
	userName := pickName(user.Nickname, user.Username)

	def, err := loadDefinition(ctx, in.DefinitionId)
	if err != nil {
		return nil, err
	}
	if def.Status != defStatusPublished || def.Version < 1 {
		return nil, xerror.New(xerror.CodeParamInvalid, "仅已发布流程可发起")
	}
	// 发起权限范围 (仅约束人工发起入口; 业务模块 StartForBiz 由业务权限自行控制)
	if !canStartFlow(ctx, def.FlowConf, uid) {
		return nil, startFlowDenied()
	}
	// 由草稿发起: 先确认是本人的未提交草稿且流程一致 (转正在事务内以条件更新复核)
	if in.DraftId > 0 {
		var draft *entity.WfInstance
		if draft, err = ensureOwnDraft(ctx, in.DraftId, uid); err != nil {
			return nil, err
		}
		if draft.DefinitionId != def.Id {
			return nil, xerror.New(xerror.CodeParamInvalid, "草稿与所选流程不匹配, 请从草稿箱重新打开")
		}
	}

	inst, notify, err := startInstanceTx(ctx, def, in.Title, in.FormData, in.SelfSelects, uid, userName, 0, in.DraftId)
	if err != nil {
		return nil, err // startInstanceTx 内已按 xerror 语义包装
	}
	notify.flush(ctx)
	fireEvent(ctx, def.FlowKey, inst.Status, inst.Id, inst.BizId)
	return &v1.FlowInstanceStartRes{Id: inst.Id}, nil
}

// startInstanceTx 发起实例公共实现 (API 发起与业务模块 StartForBiz 共用):
// 表单必填校验 → 写实例(含 form_conf/flow_conf 快照) → 提交记录 → 从根节点推进。
// draftId>0 时为"草稿转正": 复用草稿实例行 (ID 不变) 而非新建, 仅本人草稿 (status=0) 可转正。
func startInstanceTx(ctx context.Context, def *entity.WfDefinition, title string,
	formData map[string]any, selfSelects map[string][]uint64,
	uid uint64, userName string, bizId uint64, draftId uint64) (*entity.WfInstance, *notifySink, error) {

	fields, err := parseFormConf(def.FormConf)
	if err != nil {
		return nil, nil, xerror.New(xerror.CodeParamInvalid, err.Error())
	}
	if formData == nil {
		formData = map[string]any{}
	}
	for _, f := range fields {
		if !f.Required {
			continue
		}
		v, ok := formData[f.Key]
		if !ok || isEmptyValue(v) {
			return nil, nil, xerror.New(xerror.CodeParamInvalid, "请填写「"+f.Label+"」")
		}
	}
	root, err := parseFlowConf(def.FlowConf)
	if err != nil {
		return nil, nil, xerror.New(xerror.CodeParamInvalid, err.Error())
	}
	// 自选节点完整性前置校验: 深层自选节点若发起时未选人, 推进到它时才解析失败,
	// 前一节点的同意动作会永远报错回滚, 流程卡死中途 (前端提交弹窗有同样校验, 这里兜底 API 直调)。
	if err = validateSelfSelects(root, selfSelects); err != nil {
		return nil, nil, xerror.New(xerror.CodeParamInvalid, err.Error())
	}
	formJSON, err := json.Marshal(formData)
	if err != nil {
		return nil, nil, xerror.Wrap(xerror.CodeParamInvalid, err)
	}
	// 自选审批人整份快照落实例: 发起时引擎只走到第一个审批节点,
	// 深层自选节点要等后续推进才解析, 届时从这里读取。
	selfJSON, err := marshalSelfSelects(selfSelects)
	if err != nil {
		return nil, nil, xerror.Wrap(xerror.CodeParamInvalid, err)
	}

	notify := &notifySink{sender: uid}
	inst := &entity.WfInstance{
		FlowKey:       def.FlowKey,
		BizId:         bizId,
		FlowName:      def.Name,
		Title:         title,
		FormData:      string(formJSON),
		Status:        instStatusRunning,
		StartUserId:   uid,
		StartUserName: userName,
	}
	err = dao.WfInstance.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		data := g.Map{
			"definition_id":    def.Id,
			"flow_key":         def.FlowKey,
			"biz_id":           bizId,
			"flow_name":        def.Name,
			"title":            title,
			"form_data":        string(formJSON),
			"form_conf":        def.FormConf, // 快照: 在途实例不随定义后续修改变化
			"flow_conf":        def.FlowConf,
			"current_node_ids": "",
			"status":           instStatusRunning,
			"start_user_id":    uid,
			"start_user_name":  userName,
		}
		if selfJSON != "" {
			data["self_selects"] = selfJSON
		} else if draftId > 0 {
			data["self_selects"] = nil // JSON 列不能写空串; 本次未选人则清掉草稿里的旧选择
		}
		if draftId > 0 {
			// 草稿转正: 整份覆盖快照并置运行中。条件更新复核"仍是本人未提交草稿"——
			// 加载与事务之间草稿可能已被并发提交/删除, 0 行即报错回滚
			res, uerr := tx.Model(dao.WfInstance.Table()).Ctx(ctx).
				Where("id", draftId).
				Where("start_user_id", uid).
				Where("status", instStatusDraft).
				Data(data).Update()
			if uerr != nil {
				return uerr
			}
			if n, _ := res.RowsAffected(); n == 0 {
				return xerror.New(xerror.CodeParamInvalid, "草稿已被提交或删除, 请刷新后重试")
			}
			inst.Id = draftId
		} else {
			id, ierr := tx.Model(dao.WfInstance.Table()).Ctx(ctx).Data(data).InsertAndGetId()
			if ierr != nil {
				return ierr
			}
			inst.Id = uint64(id)
		}
		notify.instanceId = inst.Id // 后续待办/抄送通知携带实例引用 (消息直达详情)
		if werr := writeRecord(ctx, tx, inst.Id, 0, "start", "发起人", "submit", uid, userName, "提交申请"); werr != nil {
			return werr
		}
		return advanceFlow(ctx, tx, def, inst, root, selfSelects, notify)
	})
	if err != nil {
		return nil, nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	return inst, notify, nil
}

// InstanceList 实例列表 (todo/done/mine/ccme/draft 个人视角 + all 管理员全局视角)。
func (s *sFlow) InstanceList(ctx context.Context, in *v1.FlowInstanceListReq) (res *v1.FlowInstanceListRes, err error) {
	q, myTaskRow, err := s.instanceQuery(ctx, in)
	if err != nil {
		if errors.Is(err, errEmptyResult) {
			return emptyInstancePage(in), nil
		}
		return nil, err
	}
	total, err := q.Count()
	if err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	var rows []*entity.WfInstance
	if err = q.Order("id DESC").Page(in.Page, in.PageSize).Scan(&rows); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	list, err := s.instanceItems(ctx, rows, myTaskRow, in.Scope)
	if err != nil {
		return nil, err
	}
	page := response.Page(list, int64(total), in.Page, in.PageSize)
	return (*v1.FlowInstanceListRes)(&page), nil
}

// instanceQuery 按视角构造实例查询 (列表与导出共用), 同时取回当前用户在各实例上的相关任务
// (instanceId → 任务; 待办/抄送/已办视角有值, 供回填任务状态、到达时间、我的意见等)。
func (s *sFlow) instanceQuery(ctx context.Context, in *v1.FlowInstanceListReq) (*gdb.Model, map[uint64]*entity.WfTask, error) {
	uid := contextx.UserId(ctx)
	q := dao.WfInstance.Ctx(ctx).Where("deleted_at IS NULL")
	myTaskRow := map[uint64]*entity.WfTask{} // instanceId -> 当前用户的相关任务 (列表项回填任务状态/到达时间)

	switch in.Scope {
	case "todo":
		tasks, te := myTasks(ctx, uid, taskNodeTypeApprove, []int{taskStatusPending})
		if te != nil {
			return nil, nil, te
		}
		if len(tasks) == 0 {
			return nil, nil, errEmptyResult
		}
		for _, t := range tasks {
			myTaskRow[t.InstanceId] = t
		}
		q = q.WhereIn("id", instanceIds(tasks)).Where("status", instStatusRunning)
	case "done":
		// 已失效(被退回)的审批也算"处理过", 保留在已办列表
		statuses := []int{taskStatusApproved, taskStatusRejected, taskStatusInvalid}
		// 我的处理结果筛选: 2=我同意的, 3=我驳回的, 6=已失效
		if in.TaskStatus != nil {
			switch *in.TaskStatus {
			case taskStatusApproved, taskStatusRejected, taskStatusInvalid:
				statuses = []int{*in.TaskStatus}
			}
		}
		tasks, te := myTasks(ctx, uid, taskNodeTypeApprove, statuses)
		if te != nil {
			return nil, nil, te
		}
		if len(tasks) == 0 {
			return nil, nil, errEmptyResult
		}
		// 同一实例可能多节点处理过: 任务按 id 倒序, 首次出现即本人最新一次动作
		for _, t := range tasks {
			if _, ok := myTaskRow[t.InstanceId]; !ok {
				myTaskRow[t.InstanceId] = t
			}
		}
		q = q.WhereIn("id", instanceIds(tasks))
	case "ccme":
		// 抄送状态复用任务状态: 1=未读, 2=已阅; 支持前端"只看未读"筛选
		ccStatuses := []int{taskStatusPending, taskStatusApproved}
		if in.TaskStatus != nil && (*in.TaskStatus == taskStatusPending || *in.TaskStatus == taskStatusApproved) {
			ccStatuses = []int{*in.TaskStatus}
		}
		tasks, te := myTasks(ctx, uid, taskNodeTypeCC, ccStatuses)
		if te != nil {
			return nil, nil, te
		}
		if len(tasks) == 0 {
			return nil, nil, errEmptyResult
		}
		for _, t := range tasks {
			myTaskRow[t.InstanceId] = t
		}
		q = q.WhereIn("id", instanceIds(tasks))
	case "draft":
		// 草稿箱: 仅本人的未提交草稿
		q = q.Where("start_user_id", uid).Where("status", instStatusDraft)
	case "mine":
		// 我发起的: 草稿有独立视角, 这里排除
		q = q.Where("start_user_id", uid).Where("status != ?", instStatusDraft)
		q = applyStatusFilter(q, in.Statuses, in.Status)
	case "all":
		// 管理员全局视角 (流程实例管理页): 跨用户列出全部实例 (草稿为私人未提交数据, 不列出)
		if !contextx.IsManagerAdmin(ctx) {
			return nil, nil, xerror.New(xerror.CodeForbidden, "仅管理员可查看全部流程实例")
		}
		q = q.Where("status != ?", instStatusDraft)
		q = applyStatusFilter(q, in.Statuses, in.Status)
		if in.StartUserId != nil && *in.StartUserId > 0 {
			q = q.Where("start_user_id", *in.StartUserId)
		}
	default:
		return nil, nil, xerror.New(xerror.CodeParamInvalid, "不支持的列表视角: "+in.Scope)
	}

	if flowKey := strings.TrimSpace(in.FlowKey); flowKey != "" {
		q = q.Where("flow_key", flowKey)
	}
	if startAt := strings.TrimSpace(in.StartAt); startAt != "" {
		q = q.Where("created_at >= ?", startAt)
	}
	if endAt := strings.TrimSpace(in.EndAt); endAt != "" {
		q = q.Where("created_at <= ?", endAt)
	}
	if in.Keyword != "" {
		trimmed := strings.TrimSpace(in.Keyword)
		kw := "%" + trimmed + "%"
		// 关键字是纯数字时顺带按单号精确匹配 (标题里不一定含数字, 按单号查单是常见操作)
		if id, cerr := strconv.ParseUint(trimmed, 10, 64); cerr == nil {
			q = q.Where("(title LIKE ? OR flow_name LIKE ? OR id = ?)", kw, kw, id)
		} else {
			q = q.Where("(title LIKE ? OR flow_name LIKE ?)", kw, kw)
		}
	}
	return q, myTaskRow, nil
}

// applyStatusFilter 实例状态过滤: 多选 statuses (逗号分隔) 优先, 其次单选 status; 都为空不过滤。
// 状态多选用逗号串而不是数组参数: 不依赖客户端对数组参数的序列化方式。
func applyStatusFilter(q *gdb.Model, statuses string, status *int) *gdb.Model {
	ids := make([]int, 0, 4)
	for _, part := range strings.Split(statuses, ",") {
		if v, err := strconv.Atoi(strings.TrimSpace(part)); err == nil {
			ids = append(ids, v)
		}
	}
	if len(ids) > 0 {
		return q.WhereIn("status", ids)
	}
	if status != nil {
		return q.Where("status", *status)
	}
	return q
}

// errEmptyResult 视角下当前用户没有任何相关任务: 列表必为空, 调用方直接返回空页
// (省去后续 IN () 空集查询)。
var errEmptyResult = errors.New("empty")

// instanceItems 实例行转列表条目: 批量补当前节点/处理人与最近催办时间 (各一次查询, 避免 N+1)。
func (s *sFlow) instanceItems(ctx context.Context, rows []*entity.WfInstance,
	myTaskRow map[uint64]*entity.WfTask, scope string) ([]*v1.FlowInstanceItem, error) {

	nodes := currentNodeSummaries(ctx, rows)
	var urgeAt map[uint64]*gtime.Time
	// 催办入口只出现在"我发起的"与"全部"视角, 其余视角不查催办记录
	if (scope == "mine" || scope == "all") && len(rows) > 0 {
		var err error
		if urgeAt, err = lastUrgeAtBatch(ctx, rows); err != nil {
			return nil, xerror.Wrap(xerror.CodeBusinessError, err)
		}
	}
	list := make([]*v1.FlowInstanceItem, 0, len(rows))
	for _, r := range rows {
		item := instItem(r, myTaskRow[r.Id])
		if n := nodes[r.Id]; n != nil {
			item.CurrentNodes = joinNames(n.names)
			item.CurrentUsers = joinNames(n.users)
		}
		item.LastUrgeAt = urgeAt[r.Id]
		list = append(list, item)
	}
	return list, nil
}

// InstanceDetail 实例详情: 表单/节点树取实例快照 (存量旧数据兜底定义行) + 任务 + 时间线。
func (s *sFlow) InstanceDetail(ctx context.Context, in *v1.FlowInstanceDetailReq) (res *v1.FlowInstanceDetailRes, err error) {
	uid := contextx.UserId(ctx)
	inst, err := loadInstance(ctx, in.Id)
	if err != nil {
		return nil, err
	}
	// 草稿是发起人的私人未提交数据: 仅本人与管理员可见
	if inst.Status == instStatusDraft && inst.StartUserId != uid && !contextx.IsManagerAdmin(ctx) {
		return nil, xerror.New(xerror.CodeNotFound, "流程实例不存在")
	}
	// 非草稿实例的可见性与评论资格一致 (发起人/审批或抄送参与人/管理员),
	// 防止同租户任意用户遍历 ID 读取他人审批单表单数据 (IDOR)。
	if inst.Status != instStatusDraft {
		visible, verr := canCommentOn(ctx, inst, uid)
		if verr != nil {
			return nil, verr
		}
		if !visible {
			return nil, xerror.New(xerror.CodeNotFound, "流程实例不存在")
		}
	}
	formConf, flowConf := inst.FormConf, inst.FlowConf
	if formConf == "" || flowConf == "" {
		def, derr := loadDefinition(ctx, inst.DefinitionId)
		if derr != nil {
			return nil, derr
		}
		if formConf == "" {
			formConf = def.FormConf
		}
		if flowConf == "" {
			flowConf = def.FlowConf
		}
	}

	var tasks []*entity.WfTask
	if err = dao.WfTask.Ctx(ctx).Where("instance_id", inst.Id).Order("id ASC").Scan(&tasks); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	var records []*entity.WfRecord
	if err = dao.WfRecord.Ctx(ctx).Where("instance_id", inst.Id).Order("id ASC").Scan(&records); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}

	taskItems := make([]*v1.FlowTaskItem, 0, len(tasks))
	var myPending, myCc uint64
	// 待办审批任务数 (管理员"改派"入口: 运行中且存在待办审批任务)
	pendingApprove := 0
	for _, t := range tasks {
		taskItems = append(taskItems, taskItem(t))
		if t.NodeType == taskNodeTypeApprove && t.Status == taskStatusPending {
			pendingApprove++
		}
		if t.AssigneeId == uid && t.Status == taskStatusPending {
			if t.NodeType == taskNodeTypeApprove {
				myPending = t.Id
			} else {
				myCc = t.Id
			}
		}
	}
	// 可驳回目标: 按节点聚合取最新一条任务, 最新状态为已同意/已失效的节点可被驳回
	// (已失效=退回后原同意不再计入, rejectToNode 后端同样接受该状态, 前后端口径一致);
	// 按节点首次到达顺序展示, 供驳回弹窗选择。
	latestTask := map[string]*entity.WfTask{}
	nodeOrder := make([]string, 0)
	for _, t := range tasks {
		if t.NodeType != taskNodeTypeApprove {
			continue
		}
		if _, ok := latestTask[t.NodeId]; !ok {
			nodeOrder = append(nodeOrder, t.NodeId)
		}
		if prev, ok := latestTask[t.NodeId]; !ok || t.Id > prev.Id {
			latestTask[t.NodeId] = t
		}
	}
	rejectTargets := make([]*v1.FlowRejectTarget, 0, len(nodeOrder))
	for _, nodeId := range nodeOrder {
		t := latestTask[nodeId]
		if t.Status == taskStatusApproved || t.Status == taskStatusInvalid {
			rejectTargets = append(rejectTargets, &v1.FlowRejectTarget{NodeId: t.NodeId, NodeName: t.NodeName})
		}
	}
	// 撤回标记: 发起人 + 运行中 + 本轮尚无任何审批人同意 (与 InstanceWithdraw 同口径)
	canWithdraw := inst.Status == instStatusRunning && inst.StartUserId == uid
	if canWithdraw {
		for _, t := range tasks {
			if t.NodeType == taskNodeTypeApprove && t.Status == taskStatusApproved {
				canWithdraw = false
				break
			}
		}
	}
	isAdmin := contextx.IsManagerAdmin(ctx)
	isStarter := inst.StartUserId == uid
	// 可评论: 发起人 / 在该实例上有过审批或抄送任务的人 / 管理员 (草稿不开放评论)
	canComment, ccErr := canCommentOn(ctx, inst, uid)
	if ccErr != nil {
		return nil, ccErr
	}
	var urgeAt *gtime.Time
	if inst.Status == instStatusRunning {
		if urgeAt, err = lastUrgeAt(ctx, inst.Id); err != nil {
			return nil, xerror.Wrap(xerror.CodeBusinessError, err)
		}
	}
	// 详情与列表同口径回填当前节点/处理人 (页头信息条与"流程运行中"提示依赖它); 任务已在上面加载, 不再查询
	detailItem := instItem(inst, nil)
	if n := summarizeCurrent(inst.Status, tasks); n != nil {
		detailItem.CurrentNodes = joinNames(n.names)
		detailItem.CurrentUsers = joinNames(n.users)
	}
	return &v1.FlowInstanceDetailRes{
		Instance:        detailItem,
		FormConf:        formConf,
		FormData:        inst.FormData,
		FlowConf:        flowConf,
		Tasks:           taskItems,
		Records:         recordItems(records),
		MyPendingTaskId: myPending,
		MyCcTaskId:      myCc,
		RejectTargets:   rejectTargets,
		CanCancel: (inst.Status == instStatusRunning || inst.Status == instStatusReturned ||
			inst.Status == instStatusWithdrawn) && isStarter,
		CanWithdraw: canWithdraw,
		CanResubmit: (inst.Status == instStatusReturned || inst.Status == instStatusCanceled ||
			inst.Status == instStatusWithdrawn) && isStarter,
		// 催办: 运行中 + 发起人或管理员 (冷却由前端按 lastUrgeAt 倒计时, 后端强校验)
		CanUrge:         inst.Status == instStatusRunning && (isStarter || isAdmin),
		LastUrgeAt:      urgeAt,
		CanComment:      canComment,
		CanTransfer:     isAdmin && inst.Status == instStatusRunning && pendingApprove > 0,
		PrevSelfSelects: draftOrPrevSelfSelects(inst, flowConf, tasks),
		// 节点规则文案: 以发起人视角解析实例快照 (流程图上未到达的节点显示"之后谁来审")
		NodeTexts: instanceNodeTexts(ctx, flowConf, inst),
	}, nil
}

// InstanceCancel 发起人撤销流程 (运行中、退回待重提或已撤回待重提均可撤销)。
func (s *sFlow) InstanceCancel(ctx context.Context, in *v1.FlowInstanceCancelReq) (res *v1.FlowInstanceCancelRes, err error) {
	uid := contextx.UserId(ctx)
	if uid == 0 {
		return nil, xerror.New(xerror.CodeUnauthorized)
	}
	user := contextx.LoginUser(ctx)
	userName := pickName(user.Nickname, user.Username)

	inst, err := loadInstance(ctx, in.Id)
	if err != nil {
		return nil, err
	}
	if inst.Status != instStatusRunning && inst.Status != instStatusReturned && inst.Status != instStatusWithdrawn {
		return nil, xerror.New(xerror.CodeParamInvalid, "流程已结束, 无法撤销")
	}
	if inst.StartUserId != uid {
		return nil, xerror.New(xerror.CodeForbidden, "仅发起人可撤销")
	}

	err = dao.WfInstance.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if te := lockInstanceRow(ctx, tx, inst.Id); te != nil {
			return te
		}
		// 锁后复核状态: 加载与加锁之间可能已被并发撤销/驳回/撤回
		if te := ensureInstanceStatus(ctx, tx, inst.Id, instStatusRunning, instStatusReturned, instStatusWithdrawn); te != nil {
			return te
		}
		if te := voidPendingTasks(ctx, tx, inst.Id, "", 0); te != nil {
			return te
		}
		// 原已同意的审批同步置已失效 (流程图/列表不再显示绿色已通过)
		if te := invalidateApprovedTasks(ctx, tx, inst.Id); te != nil {
			return te
		}
		if te := finishInstance(ctx, tx, inst, instStatusCanceled); te != nil {
			return te
		}
		return writeRecord(ctx, tx, inst.Id, 0, "", "", "cancel", uid, userName, "发起人撤销申请")
	})
	if err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	fireEvent(ctx, inst.FlowKey, inst.Status, inst.Id, inst.BizId)
	return &v1.FlowInstanceCancelRes{}, nil
}

// InstanceWithdraw 发起人撤回: 尚无任何审批人同意时收回流程, 实例转入已撤回态(7)。
// 与撤销的区别: 撤销是终态(4)并触发 OnCanceled; 撤回是"收回待改"——实例未结束,
// 修改表单后重新提交 (复用 InstanceResubmit), 业务回调 OnWithdrawn (未注册回退 OnReturned)。
// 时机约束: 本轮已有审批人同意 (存在状态2任务) 则不可撤回, 提示改走撤销;
// 驳回退回重提的旧轮同意已被置为失效(6), 不构成阻断。
func (s *sFlow) InstanceWithdraw(ctx context.Context, in *v1.FlowInstanceWithdrawReq) (res *v1.FlowInstanceWithdrawRes, err error) {
	uid := contextx.UserId(ctx)
	if uid == 0 {
		return nil, xerror.New(xerror.CodeUnauthorized)
	}
	user := contextx.LoginUser(ctx)
	userName := pickName(user.Nickname, user.Username)

	inst, err := loadInstance(ctx, in.Id)
	if err != nil {
		return nil, err
	}
	if inst.Status != instStatusRunning {
		return nil, xerror.New(xerror.CodeParamInvalid, "流程不在运行中, 无法撤回")
	}
	if inst.StartUserId != uid {
		return nil, xerror.New(xerror.CodeForbidden, "仅发起人可撤回")
	}
	// 时机校验 (事务内锁后复核, 防与并发同意赛跑)
	if err = ensureNoApprovalYet(ctx, g.DB(), inst.Id); err != nil {
		return nil, err
	}
	// 被作废待办的当前处理人 (含被委派人): 撤回后收到待办作废通知
	var pend []*entity.WfTask
	if err = dao.WfTask.Ctx(ctx).
		Where("instance_id", inst.Id).
		Where("status", taskStatusPending).
		Scan(&pend); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}

	notify := &notifySink{sender: uid, instanceId: inst.Id}
	err = dao.WfInstance.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if te := lockInstanceRow(ctx, tx, inst.Id); te != nil {
			return te
		}
		if te := ensureInstanceStatus(ctx, tx, inst.Id, instStatusRunning); te != nil {
			return te
		}
		// 锁后复核时机: 加载与加锁之间可能已有审批人同意
		if te := ensureNoApprovalYet(ctx, tx, inst.Id); te != nil {
			return te
		}
		// 当前全部待办/委派挂起作废 (时机约束下不存在需失效的已同意, 不再调用 invalidate)
		if te := voidPendingTasks(ctx, tx, inst.Id, "", 0); te != nil {
			return te
		}
		// 转入已撤回态: 不置 finished_at (流程未结束, 待修改重提)
		if _, te := tx.Model(dao.WfInstance.Table()).Ctx(ctx).Where("id", inst.Id).Data(g.Map{
			"status":           instStatusWithdrawn,
			"current_node_ids": "",
		}).Update(); te != nil {
			return te
		}
		inst.Status = instStatusWithdrawn
		return writeRecord(ctx, tx, inst.Id, 0, "", "", "withdraw", uid, userName, "发起人撤回, 修改后可重新提交")
	})
	if err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}

	// 待办作废通知 (尽力而为)
	seen := map[uint64]bool{}
	for _, t := range pend {
		if seen[t.AssigneeId] {
			continue
		}
		seen[t.AssigneeId] = true
		notify.add(t.AssigneeId,
			fmt.Sprintf("审批已撤回: %s", inst.Title),
			fmt.Sprintf("发起人 %s 撤回了「%s」, 你的待办已作废, 无需再处理。", inst.StartUserName, inst.Title))
	}
	notify.flush(ctx)
	fireEvent(ctx, inst.FlowKey, instStatusWithdrawn, inst.Id, inst.BizId)
	return &v1.FlowInstanceWithdrawRes{}, nil
}

// modelRunner 同时容纳 g.DB() 与事务 (两者都提供 Model 入口), 供复核类小查询复用。
type modelRunner interface {
	Model(tableNameQueryVariant ...any) *gdb.Model
}

// ensureNoApprovalYet 复核实例本轮尚无任何审批人同意 (撤回时机约束)。
// 事务外传 g.DB(), 事务内传 tx; 锁后复核防与并发同意赛跑。
func ensureNoApprovalYet(ctx context.Context, db modelRunner, instanceId uint64) error {
	cnt, err := db.Model(dao.WfTask.Table()).Ctx(ctx).
		Where("instance_id", instanceId).
		Where("node_type", taskNodeTypeApprove).
		Where("status", taskStatusApproved).
		Count()
	if err != nil {
		return err
	}
	if cnt > 0 {
		return xerror.New(xerror.CodeParamInvalid, "已有审批人同意, 无法撤回; 如需结束请撤销流程")
	}
	return nil
}

// InstanceResubmit 重新提交: 仅退回态(6)/已撤销(4)/已撤回(7)且发起人可操作 —— 撤销后仍可改表单再次发起。
// 沿用实例快照的流程定义 (可顺带修改表单数据); 重新提交流程从头重走, 历史轮次保留。
func (s *sFlow) InstanceResubmit(ctx context.Context, in *v1.FlowInstanceResubmitReq) (res *v1.FlowInstanceResubmitRes, err error) {
	uid := contextx.UserId(ctx)
	if uid == 0 {
		return nil, xerror.New(xerror.CodeUnauthorized)
	}
	inst, err := loadInstance(ctx, in.Id)
	if err != nil {
		return nil, err
	}
	if inst.Status != instStatusReturned && inst.Status != instStatusCanceled && inst.Status != instStatusWithdrawn {
		return nil, xerror.New(xerror.CodeParamInvalid, "当前状态不可重新提交 (仅被驳回、已撤回或已撤销)")
	}
	if inst.StartUserId != uid {
		return nil, xerror.New(xerror.CodeForbidden, "仅发起人可重新提交")
	}

	// 流程树/表单定义取实例快照 (兜底定义行, 兼容迁移前数据)
	formConf, flowConf := inst.FormConf, inst.FlowConf
	if formConf == "" || flowConf == "" {
		def, derr := loadDefinition(ctx, inst.DefinitionId)
		if derr != nil {
			return nil, derr
		}
		if formConf == "" {
			formConf = def.FormConf
		}
		if flowConf == "" {
			flowConf = def.FlowConf
		}
	}
	root, err := parseFlowConf(flowConf)
	if err != nil {
		return nil, xerror.New(xerror.CodeParamInvalid, err.Error())
	}

	// 表单更新 (传了 FormData 则整份替换并校验必填)
	formData := inst.FormData
	if in.FormData != nil {
		fields, fe := parseFormConf(formConf)
		if fe != nil {
			return nil, xerror.New(xerror.CodeParamInvalid, fe.Error())
		}
		for _, f := range fields {
			if !f.Required {
				continue
			}
			v, ok := in.FormData[f.Key]
			if !ok || isEmptyValue(v) {
				return nil, xerror.New(xerror.CodeParamInvalid, "请填写「"+f.Label+"」")
			}
		}
		b, me := json.Marshal(in.FormData)
		if me != nil {
			return nil, xerror.Wrap(xerror.CodeParamInvalid, me)
		}
		formData = string(b)
	}

	// 自选审批人: 传了则整份替换并落快照; 未传则沿用实例已存快照 (发起时写入)
	selfSelects := in.SelfSelects
	selfJSON := ""
	if selfSelects != nil {
		if selfJSON, err = marshalSelfSelects(selfSelects); err != nil {
			return nil, xerror.Wrap(xerror.CodeParamInvalid, err)
		}
	} else {
		selfSelects, err = daoSelfSelects(ctx, inst.Id)
		if err != nil {
			return nil, xerror.Wrap(xerror.CodeBusinessError, err)
		}
	}
	// 与发起同口径: 自选节点全部选齐才放行重提 (沿用快照时兜底校验存量数据)
	if err = validateSelfSelects(root, selfSelects); err != nil {
		return nil, xerror.New(xerror.CodeParamInvalid, err.Error())
	}

	notify := &notifySink{sender: uid, instanceId: inst.Id}
	rerun := &entity.WfInstance{
		Id: inst.Id, FlowKey: inst.FlowKey, BizId: inst.BizId, FlowName: inst.FlowName,
		Title: inst.Title, FormData: formData, Status: instStatusRunning,
		StartUserId: uid, StartUserName: inst.StartUserName,
	}
	defSnap := &entity.WfDefinition{Id: inst.DefinitionId, FlowKey: inst.FlowKey, Name: inst.FlowName, FlowConf: flowConf}
	err = dao.WfInstance.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if e := lockInstanceRow(ctx, tx, inst.Id); e != nil {
			return e
		}
		if e := ensureInstanceStatus(ctx, tx, inst.Id, instStatusReturned, instStatusCanceled, instStatusWithdrawn); e != nil {
			return e
		}
		data := g.Map{"status": instStatusRunning, "current_node_ids": ""}
		if in.FormData != nil {
			data["form_data"] = formData
		}
		if selfJSON != "" {
			data["self_selects"] = selfJSON
		}
		if _, e := tx.Model(dao.WfInstance.Table()).Ctx(ctx).Where("id", inst.Id).Data(data).Update(); e != nil {
			return e
		}
		// 兜底: 清理残留的已同意审批 (旧数据/边界场景), 新一轮从头重审
		if e := invalidateApprovedTasks(ctx, tx, inst.Id); e != nil {
			return e
		}
		if e := writeRecord(ctx, tx, inst.Id, 0, "start", "发起人", "resubmit", uid, inst.StartUserName, "修改后重新提交"); e != nil {
			return e
		}
		return advanceFlow(ctx, tx, defSnap, rerun, root, selfSelects, notify)
	})
	if err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}

	notify.flush(ctx)
	if rerun.Status != instStatusRunning {
		fireEvent(ctx, inst.FlowKey, rerun.Status, inst.Id, inst.BizId)
	}
	return &v1.FlowInstanceResubmitRes{}, nil
}

// InstanceTerminate 管理员终止流程: 运行中实例立即结束, 待办作废、原同意置已失效。
func (s *sFlow) InstanceTerminate(ctx context.Context, in *v1.FlowInstanceTerminateReq) (res *v1.FlowInstanceTerminateRes, err error) {
	uid := contextx.UserId(ctx)
	if uid == 0 {
		return nil, xerror.New(xerror.CodeUnauthorized)
	}
	if !contextx.IsManagerAdmin(ctx) {
		return nil, xerror.New(xerror.CodeForbidden, "仅管理员可终止流程")
	}
	user := contextx.LoginUser(ctx)
	userName := pickName(user.Nickname, user.Username)

	inst, err := loadInstance(ctx, in.Id)
	if err != nil {
		return nil, err
	}
	if inst.Status != instStatusRunning {
		return nil, xerror.New(xerror.CodeParamInvalid, "仅运行中的流程可终止")
	}

	comment := strings.TrimSpace(in.Comment)
	if comment == "" {
		comment = "管理员终止流程"
	}
	notify := &notifySink{sender: uid, instanceId: inst.Id}
	err = dao.WfInstance.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		if e := lockInstanceRow(ctx, tx, inst.Id); e != nil {
			return e
		}
		if e := ensureInstanceStatus(ctx, tx, inst.Id, instStatusRunning); e != nil {
			return e
		}
		if e := voidPendingTasks(ctx, tx, inst.Id, "", 0); e != nil {
			return e
		}
		if e := invalidateApprovedTasks(ctx, tx, inst.Id); e != nil {
			return e
		}
		if e := finishInstance(ctx, tx, inst, instStatusTerminated); e != nil {
			return e
		}
		return writeRecord(ctx, tx, inst.Id, 0, "", "", "terminate", uid, userName, comment)
	})
	if err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	// 通知发起人流程被终止 (含原因; 终止是外部干预, 发起人不应事后才从列表发现)
	notify.add(inst.StartUserId,
		fmt.Sprintf("流程被终止: %s", inst.Title),
		fmt.Sprintf("您发起的「%s」被管理员 %s 终止: %s。如有疑问请联系管理员。",
			inst.Title, userName, comment))
	notify.flush(ctx)
	fireEvent(ctx, inst.FlowKey, inst.Status, inst.Id, inst.BizId)
	return &v1.FlowInstanceTerminateRes{}, nil
}

// urgeCooldown 同一实例两次催办的最小间隔。
const urgeCooldown = 10 * time.Minute

// lastUrgeAt 实例最近一次催办时间 (无催办记录返回 nil)。
func lastUrgeAt(ctx context.Context, instanceId uint64) (*gtime.Time, error) {
	var rec *entity.WfRecord
	if err := dao.WfRecord.Ctx(ctx).
		Where("instance_id", instanceId).
		Where("action", "urge").
		Order("id DESC").Limit(1).Scan(&rec); err != nil {
		return nil, err
	}
	if rec == nil {
		return nil, nil
	}
	return rec.CreatedAt, nil
}

// lastUrgeAtBatch 批量取一组运行中实例的最近催办时间 (列表页一次查询, 避免 N+1);
// 非运行中实例不在结果中。
func lastUrgeAtBatch(ctx context.Context, rows []*entity.WfInstance) (map[uint64]*gtime.Time, error) {
	out := make(map[uint64]*gtime.Time, len(rows))
	ids := make([]uint64, 0, len(rows))
	for _, r := range rows {
		if r.Status == instStatusRunning {
			ids = append(ids, r.Id)
		}
	}
	if len(ids) == 0 {
		return out, nil
	}
	var recs []*entity.WfRecord
	if err := dao.WfRecord.Ctx(ctx).
		Fields("instance_id", "created_at").
		WhereIn("instance_id", ids).
		Where("action", "urge").
		Order("id DESC").Scan(&recs); err != nil {
		return nil, err
	}
	// 按 id 倒序扫描, 首次出现即该实例最近一次催办
	for _, r := range recs {
		if _, ok := out[r.InstanceId]; !ok {
			out[r.InstanceId] = r.CreatedAt
		}
	}
	return out, nil
}

// InstanceUrge 催办: 通知实例当前全部待办审批人 (同实例 10 分钟内限一次)。
// 发起人可催办自己的流程; 管理员可对任意运行中流程催办 (流程推进受阻时的干预手段)。
func (s *sFlow) InstanceUrge(ctx context.Context, in *v1.FlowInstanceUrgeReq) (res *v1.FlowInstanceUrgeRes, err error) {
	uid := contextx.UserId(ctx)
	if uid == 0 {
		return nil, xerror.New(xerror.CodeUnauthorized)
	}
	inst, err := loadInstance(ctx, in.Id)
	if err != nil {
		return nil, err
	}
	byAdmin := inst.StartUserId != uid
	if byAdmin && !contextx.IsManagerAdmin(ctx) {
		return nil, xerror.New(xerror.CodeForbidden, "仅发起人或管理员可催办")
	}
	if inst.Status != instStatusRunning {
		return nil, xerror.New(xerror.CodeParamInvalid, "流程不在运行中, 无需催办")
	}

	// 限流: 最近一条催办记录仍在冷却期内则拒绝
	var lastUrge *entity.WfRecord
	if err = dao.WfRecord.Ctx(ctx).
		Where("instance_id", inst.Id).
		Where("action", "urge").
		Order("id DESC").Limit(1).Scan(&lastUrge); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	if lastUrge != nil && lastUrge.CreatedAt != nil && time.Since(lastUrge.CreatedAt.Time) < urgeCooldown {
		return nil, xerror.New(xerror.CodeTooManyReq, "催办过于频繁, 请稍后再试 (10 分钟一次)")
	}

	// 当前待办审批人 (按人去重)
	var pend []*entity.WfTask
	if err = dao.WfTask.Ctx(ctx).
		Where("instance_id", inst.Id).
		Where("node_type", taskNodeTypeApprove).
		Where("status", taskStatusPending).
		Scan(&pend); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	if len(pend) == 0 {
		return nil, xerror.New(xerror.CodeParamInvalid, "当前没有待处理的审批节点")
	}

	user := contextx.LoginUser(ctx)
	operatorName := pickName(user.Nickname, user.Username)
	comment := strings.TrimSpace(in.Comment)
	if comment == "" {
		comment = "催办, 请尽快处理"
	}
	// wf_record.comment VARCHAR(500), 按列长截断防 INSERT 失败
	comment = truncateRunes(comment, 500)
	if _, err = dao.WfRecord.Ctx(ctx).Data(g.Map{
		"instance_id":   inst.Id,
		"task_id":       0,
		"node_id":       "",
		"node_name":     "",
		"action":        "urge",
		"operator_id":   uid,
		"operator_name": operatorName,
		"comment":       comment,
	}).Insert(); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}

	// 通知文案区分发起人与管理员: 接收方需知道催办来自谁
	from := "发起人 " + inst.StartUserName
	if byAdmin {
		from = "管理员 " + operatorName
	}
	notify := &notifySink{sender: uid, instanceId: inst.Id}
	seen := map[uint64]bool{}
	for _, t := range pend {
		if seen[t.AssigneeId] {
			continue
		}
		seen[t.AssigneeId] = true
		notify.add(t.AssigneeId,
			fmt.Sprintf("催办提醒: %s", inst.Title),
			fmt.Sprintf("%s 催办: 「%s」的节点「%s」等待您审批。%s",
				from, inst.Title, t.NodeName, urgeNote(comment)))
	}
	notify.flush(ctx)
	return &v1.FlowInstanceUrgeRes{}, nil
}

// urgeNote 催办通知中的说明片段。
func urgeNote(comment string) string {
	if comment == "" {
		return ""
	}
	return "催办说明: " + comment
}

// ============================================================
// 内部工具
// ============================================================

// isEmptyValue 表单必填校验的空值判定: 空串/空数组/空 map 均视为未填写
// (附件字段值为 JSON 数组, gconv.String([]) 会得到 "[]" 非空串, 不能直接按字符串判)。
func isEmptyValue(v any) bool {
	if v == nil {
		return true
	}
	if s, ok := v.(string); ok {
		return strings.TrimSpace(s) == ""
	}
	if a, ok := v.([]any); ok {
		return len(a) == 0
	}
	if m, ok := v.(map[string]any); ok {
		return len(m) == 0
	}
	return false
}

// marshalSelfSelects 自选审批人序列化 (空集返回空串, 落库时不写该列)。
func marshalSelfSelects(m map[string][]uint64) (string, error) {
	if len(m) == 0 {
		return "", nil
	}
	b, err := json.Marshal(m)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

// parseSelfSelects 反序列化实例上的自选审批人快照。
func parseSelfSelects(s string) (map[string][]uint64, error) {
	if s == "" {
		return nil, nil
	}
	out := map[string][]uint64{}
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		return nil, err
	}
	return out, nil
}

// daoSelfSelects 读实例持久化的自选审批人快照 (事务外)。
func daoSelfSelects(ctx context.Context, instanceId uint64) (map[string][]uint64, error) {
	v, err := dao.WfInstance.Ctx(ctx).Where("id", instanceId).Value("self_selects")
	if err != nil {
		return nil, err
	}
	return parseSelfSelects(gconv.String(v))
}

// loadInstance 按 ID 取未删除实例。
func loadInstance(ctx context.Context, id uint64) (*entity.WfInstance, error) {
	var m *entity.WfInstance
	if err := dao.WfInstance.Ctx(ctx).Where("id", id).Where("deleted_at IS NULL").Scan(&m); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	if m == nil {
		return nil, xerror.New(xerror.CodeNotFound, "流程实例不存在")
	}
	return m, nil
}

// myTasks 取当前用户指定类型/状态的任务。
func myTasks(ctx context.Context, uid uint64, nodeType int, statuses []int) ([]*entity.WfTask, error) {
	var rows []*entity.WfTask
	if err := dao.WfTask.Ctx(ctx).
		Where("assignee_id", uid).
		Where("node_type", nodeType).
		WhereIn("status", statuses).
		Order("id DESC").
		Limit(500). // 防御性上限: 超大待办场景分页语义由实例侧兜底
		Scan(&rows); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	return rows, nil
}

// instanceIds 任务列表转实例 ID 去重集合。
func instanceIds(tasks []*entity.WfTask) []uint64 {
	seen := map[uint64]bool{}
	out := make([]uint64, 0, len(tasks))
	for _, t := range tasks {
		if !seen[t.InstanceId] {
			seen[t.InstanceId] = true
			out = append(out, t.InstanceId)
		}
	}
	return out
}

// nodeSummary 实例当前待审批节点摘要 (列表"当前节点/当前处理人"列)。
type nodeSummary struct {
	names []string // 节点名 (按首次到达顺序去重)
	users []string // 当前待办处理人昵称 (按首次出现顺序去重; 会签为多人)
}

// currentNodeSummaries 批量取一组运行中实例的当前待审批节点名与处理人 (列表页一次查询, 避免 N+1)。
// 非运行中实例不在结果中。
func currentNodeSummaries(ctx context.Context, rows []*entity.WfInstance) map[uint64]*nodeSummary {
	out := make(map[uint64]*nodeSummary, len(rows))
	running := make([]uint64, 0, len(rows))
	for _, r := range rows {
		if r.Status == instStatusRunning {
			running = append(running, r.Id)
		}
	}
	if len(running) == 0 {
		return out
	}
	var tasks []*entity.WfTask
	if err := dao.WfTask.Ctx(ctx).
		WhereIn("instance_id", running).
		Where("node_type", taskNodeTypeApprove).
		Where("status", taskStatusPending).
		Order("id ASC").Scan(&tasks); err != nil {
		return out
	}
	grouped := make(map[uint64][]*entity.WfTask, len(running))
	for _, t := range tasks {
		grouped[t.InstanceId] = append(grouped[t.InstanceId], t)
	}
	for _, id := range running {
		if s := summarizeCurrent(instStatusRunning, grouped[id]); s != nil {
			out[id] = s
		}
	}
	return out
}

// summarizeCurrent 按待办审批任务汇总一个实例的当前节点名与处理人 (非运行中返回 nil)。
// 列表与详情共用, 保证两处"当前节点/当前处理人"口径一致: 委派中的原任务不算待办,
// 处理人显示代办人; 改派后原处理人不再出现。
func summarizeCurrent(status int, tasks []*entity.WfTask) *nodeSummary {
	if status != instStatusRunning {
		return nil
	}
	s := &nodeSummary{}
	seenNode := map[string]bool{}
	seenUser := map[uint64]bool{}
	for _, t := range tasks {
		if t.NodeType != taskNodeTypeApprove || t.Status != taskStatusPending {
			continue
		}
		if !seenNode[t.NodeName] {
			seenNode[t.NodeName] = true
			s.names = append(s.names, t.NodeName)
		}
		if t.AssigneeId > 0 && !seenUser[t.AssigneeId] {
			seenUser[t.AssigneeId] = true
			s.users = append(s.users, t.AssigneeName)
		}
	}
	return s
}

// validateSelfSelects 发起/重提前校验: 节点树中每个"发起人自选"节点 (审批与抄送) 都已选人。
// 缺失时若不拦截, 深层自选节点会在流程推进到它时解析失败, 前一节点的同意永远报错, 实例卡死中途。
func validateSelfSelects(root *Node, selfSelects map[string][]uint64) error {
	for cur := root; cur != nil; cur = cur.Child {
		if isSelfSelectNode(cur) && len(selfSelects[cur.Id]) == 0 {
			what := "审批人"
			if cur.Type == nodeTypeCC {
				what = "抄送人"
			}
			return fmt.Errorf("节点「%s」为发起人自选, 请在发起时选择%s", cur.Name, what)
		}
		if cur.Type == nodeTypeCondition {
			for _, br := range cur.Branches {
				if br.Child == nil {
					continue
				}
				if err := validateSelfSelects(br.Child, selfSelects); err != nil {
					return err
				}
			}
		}
	}
	return nil
}

// isSelfSelectNode 是否为"发起人自选"节点 (审批/抄送均可自选)。
func isSelfSelectNode(n *Node) bool {
	return (n.Type == nodeTypeApprover || n.Type == nodeTypeCC) && n.ApproverType == approverTypeSelfSelect
}

// collectSelfSelectIds 收集节点树中所有"发起人自选"节点 (审批/抄送) 的 ID。
func collectSelfSelectIds(root *Node) map[string]bool {
	out := map[string]bool{}
	var walk func(n *Node)
	walk = func(n *Node) {
		for cur := n; cur != nil; cur = cur.Child {
			if isSelfSelectNode(cur) {
				out[cur.Id] = true
			}
			if cur.Type == nodeTypeCondition {
				for _, br := range cur.Branches {
					if br.Child != nil {
						walk(br.Child)
					}
				}
			}
		}
	}
	walk(root)
	return out
}

// prevSelfSelects 取上一轮自选节点的实际处理人, 作为重新提交弹窗的默认选择。
func prevSelfSelects(flowConf string, tasks []*entity.WfTask) map[string][]uint64 {
	root, err := parseFlowConf(flowConf)
	if err != nil || root == nil {
		return nil
	}
	selfIds := collectSelfSelectIds(root)
	if len(selfIds) == 0 {
		return nil
	}
	out := map[string][]uint64{}
	seen := map[string]map[uint64]bool{}
	for _, t := range tasks {
		if !selfIds[t.NodeId] || t.Status == taskStatusVoid || t.AssigneeId == 0 {
			continue
		}
		if seen[t.NodeId] == nil {
			seen[t.NodeId] = map[uint64]bool{}
		}
		if seen[t.NodeId][t.AssigneeId] {
			continue
		}
		seen[t.NodeId][t.AssigneeId] = true
		out[t.NodeId] = append(out[t.NodeId], t.AssigneeId)
	}
	return out
}

// instanceNodeTexts 实例详情的节点规则文案 (解析失败不阻断详情, 返回空)。
func instanceNodeTexts(ctx context.Context, flowConf string, inst *entity.WfInstance) []*v1.FlowPreviewNode {
	nodes, err := previewNodes(ctx, flowConf, inst)
	if err != nil {
		return nil
	}
	return nodes
}

// draftOrPrevSelfSelects 重提/草稿续填弹窗的默认自选人: 草稿取暂存快照, 其余取上一轮实际处理人。
func draftOrPrevSelfSelects(inst *entity.WfInstance, flowConf string, tasks []*entity.WfTask) map[string][]uint64 {
	if inst.Status == instStatusDraft {
		ss, err := parseSelfSelects(inst.SelfSelects)
		if err != nil {
			return nil
		}
		return ss
	}
	return prevSelfSelects(flowConf, tasks)
}

// instItem 实例转 API 条目; task 为当前用户在该实例上的相关任务 (可为 nil):
// 回填任务 ID/状态/到达时间/办理期限 (待办视角) 与我的处理意见/处理时间 (已办视角)。
func instItem(r *entity.WfInstance, task *entity.WfTask) *v1.FlowInstanceItem {
	item := &v1.FlowInstanceItem{
		Id:            r.Id,
		DefinitionId:  r.DefinitionId,
		FlowKey:       r.FlowKey,
		BizId:         r.BizId,
		FlowName:      r.FlowName,
		Title:         r.Title,
		Status:        r.Status,
		StartUserId:   r.StartUserId,
		StartUserName: r.StartUserName,
		CreatedAt:     r.CreatedAt,
		UpdatedAt:     r.UpdatedAt,
		FinishedAt:    r.FinishedAt,
	}
	if task != nil {
		item.TaskId = task.Id
		item.TaskStatus = task.Status
		item.TaskReceiveTime = task.ReceiveTime
		item.DueTime = task.DueTime
		// 仅"已处理"的审批任务才有意见/处理时间 (待办行取值为空)
		if task.Status != taskStatusPending {
			item.MyComment = task.Comment
			item.MyActedAt = task.ActedAt
		}
	}
	return item
}

// taskItem 任务转 API 条目。
func taskItem(t *entity.WfTask) *v1.FlowTaskItem {
	return &v1.FlowTaskItem{
		Id:             t.Id,
		InstanceId:     t.InstanceId,
		NodeId:         t.NodeId,
		NodeName:       t.NodeName,
		NodeType:       t.NodeType,
		SignType:       t.SignType,
		AssigneeId:     t.AssigneeId,
		AssigneeName:   t.AssigneeName,
		DelegateFromId: t.DelegateFromId,
		Status:         t.Status,
		Comment:        t.Comment,
		ReceiveTime:    t.ReceiveTime,
		DueTime:        t.DueTime,
		ActedAt:        t.ActedAt,
	}
}

// recordItem 记录转 API 条目。
func recordItem(r *entity.WfRecord) *v1.FlowRecordItem {
	return &v1.FlowRecordItem{
		Id:           r.Id,
		NodeId:       r.NodeId,
		NodeName:     r.NodeName,
		Action:       r.Action,
		OperatorId:   r.OperatorId,
		OperatorName: r.OperatorName,
		Comment:      r.Comment,
		CreatedAt:    r.CreatedAt,
	}
}

// recordItems 记录批量转 API 条目。
func recordItems(rows []*entity.WfRecord) []*v1.FlowRecordItem {
	out := make([]*v1.FlowRecordItem, 0, len(rows))
	for _, r := range rows {
		out = append(out, recordItem(r))
	}
	return out
}

// emptyInstancePage 空结果页。
func emptyInstancePage(in *v1.FlowInstanceListReq) *v1.FlowInstanceListRes {
	page := response.Page([]any{}, 0, in.Page, in.PageSize)
	return (*v1.FlowInstanceListRes)(&page)
}
