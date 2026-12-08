// Package flow 自由审批流业务逻辑 — 概览统计与导出。
package flow

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/os/gtime"

	v1 "hinay.cn/admin/api/flow/v1"
	"hinay.cn/admin/internal/dao"
	"hinay.cn/admin/internal/model/entity"
	"hinay.cn/admin/utility/contextx"
	"hinay.cn/admin/utility/excelx"
	"hinay.cn/admin/utility/xerror"
)

// exportMaxRows 单次导出行数上限 (不分页; 超出部分截断, 与导出入口的提示一致)。
const exportMaxRows = 5000

// statsWindowDays 「近 N 天」口径的窗口 (平均审批耗时 / 各流程发起量)。
const statsWindowDays = 30

// StatsOverview 流程概览: scope=mine 为当前用户视角 (待办/抄送/已办/我发起的),
// scope=all 为管理员全局视角 (在 mine 基础上叠加全局计数)。
func (s *sFlow) StatsOverview(ctx context.Context, in *v1.FlowStatsOverviewReq) (res *v1.FlowStatsOverviewRes, err error) {
	uid := contextx.UserId(ctx)
	if uid == 0 {
		return nil, xerror.New(xerror.CodeUnauthorized)
	}
	res = &v1.FlowStatsOverviewRes{}

	// 我的待办/未读抄送: 一次分组查询
	myRows, err := dao.WfTask.Ctx(ctx).
		Where("assignee_id", uid).
		Where("status", taskStatusPending).
		WhereIn("node_type", []int{taskNodeTypeApprove, taskNodeTypeCC}).
		Fields("node_type, COUNT(*) AS cnt").
		Group("node_type").All()
	if err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	for _, r := range myRows {
		switch r["node_type"].Int() {
		case taskNodeTypeApprove:
			res.MyTodo = r["cnt"].Int()
		case taskNodeTypeCC:
			res.MyCcUnread = r["cnt"].Int()
		}
	}
	// 我的已办: 按实例去重 (同一实例多节点处理过只算一件)
	res.MyDone, err = scalarCount(ctx, dao.WfTask.Ctx(ctx).
		Where("assignee_id", uid).
		Where("node_type", taskNodeTypeApprove).
		WhereIn("status", []int{taskStatusApproved, taskStatusRejected, taskStatusInvalid}),
		"COUNT(DISTINCT instance_id)")
	if err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	// 我发起的: 按实例状态分组一次取齐
	mineRows, err := dao.WfInstance.Ctx(ctx).
		Where("deleted_at IS NULL").
		Where("start_user_id", uid).
		Fields("status, COUNT(*) AS cnt").
		Group("status").All()
	if err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	for _, r := range mineRows {
		n := r["cnt"].Int()
		switch r["status"].Int() {
		case instStatusDraft:
			res.MyDraft = n
			continue
		case instStatusRunning:
			res.MyRunning = n
		case instStatusReturned, instStatusWithdrawn:
			res.MyToResubmit += n
		}
		res.MyStarted += n
	}

	// 逾期待办 / 平均审批耗时 / 发起量: mine 口径限定本人, all 口径为全量
	var assignee *uint64
	base := dao.WfInstance.Ctx(ctx).Where("deleted_at IS NULL").Where("status != ?", instStatusDraft)
	if in.Scope == "mine" {
		assignee = &uid
		base = base.Where("start_user_id", uid)
	} else {
		if !contextx.IsManagerAdmin(ctx) {
			return nil, xerror.New(xerror.CodeForbidden, "仅管理员可查看全局统计")
		}
		if res.Running, err = scalarCount(ctx, base.Where("status", instStatusRunning), "COUNT(*)"); err != nil {
			return nil, xerror.Wrap(xerror.CodeBusinessError, err)
		}
		if res.Approved, err = scalarCount(ctx, base.Where("status", instStatusApproved), "COUNT(*)"); err != nil {
			return nil, xerror.Wrap(xerror.CodeBusinessError, err)
		}
		if res.PendingApprovals, err = scalarCount(ctx, pendingApproveTasks(ctx, nil), "COUNT(*)"); err != nil {
			return nil, xerror.Wrap(xerror.CodeBusinessError, err)
		}
	}
	overdueQ := pendingApproveTasks(ctx, assignee).
		Where("due_time IS NOT NULL").Where("due_time < ?", gtime.Now())
	if res.Overdue, err = scalarCount(ctx, overdueQ, "COUNT(*)"); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	if res.AvgApproveHours, err = avgApproveHours(ctx, assignee); err != nil {
		return nil, err
	}
	now := gtime.Now()
	if res.TodayStarted, err = scalarCount(ctx, base.Where("created_at >= ?", now.StartOfDay()), "COUNT(*)"); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	monthStart := gtime.New(now.Year(), now.Month(), 1, 0, 0, 0)
	if res.MonthStarted, err = scalarCount(ctx, base.Where("created_at >= ?", monthStart), "COUNT(*)"); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	if res.Flows, err = topFlows(ctx, base, now.Add(-time.Duration(statsWindowDays)*24*time.Hour)); err != nil {
		return nil, err
	}
	// 列表筛选用流程下拉: mine=我涉及的流程; all=实例中出现过的全部流程
	if in.Scope == "mine" {
		if res.FlowOptions, err = myFlowOptions(ctx, uid); err != nil {
			return nil, err
		}
	} else if res.FlowOptions, err = flowOptionsOf(ctx, base); err != nil {
		return nil, err
	}
	return res, nil
}

// flowOptionsOf 一组实例中出现过的流程 (按 flow_key 聚合, 取最近使用顺序)。
func flowOptionsOf(ctx context.Context, base *gdb.Model) ([]*v1.FlowStatsFlow, error) {
	rows, err := base.Fields("flow_key, MAX(flow_name) AS name, MAX(id) AS last_id").
		Group("flow_key").Order("last_id DESC").Limit(300).All()
	if err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	out := make([]*v1.FlowStatsFlow, 0, len(rows))
	for _, r := range rows {
		out = append(out, &v1.FlowStatsFlow{FlowKey: r["flow_key"].String(), Name: r["name"].String()})
	}
	return out, nil
}

// myFlowOptions 当前用户涉及的流程: 我发起的 + 我有审批/抄送任务的实例 (不含草稿)。
// 分两段聚合后合并, 避免在隔离表上写 JOIN (租户注入器对 JOIN 的支持是受限白名单)。
func myFlowOptions(ctx context.Context, uid uint64) ([]*v1.FlowStatsFlow, error) {
	// 不用 DISTINCT + ORDER BY 非选择列 (ONLY_FULL_GROUP_BY 下 MySQL 报错): 取最近 2000 条任务后在应用层去重
	vals, err := dao.WfTask.Ctx(ctx).Where("assignee_id", uid).Order("id DESC").Limit(2000).Array("instance_id")
	if err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	instIds := make([]uint64, 0, len(vals))
	seenInst := map[uint64]bool{}
	for _, v := range vals {
		if id := v.Uint64(); id > 0 && !seenInst[id] {
			seenInst[id] = true
			instIds = append(instIds, id)
		}
	}
	// 按首次出现顺序合并 (我发起的在前)
	out := make([]*v1.FlowStatsFlow, 0, 16)
	seen := map[string]bool{}
	add := func(rows gdb.Result) {
		for _, r := range rows {
			k := r["flow_key"].String()
			if k == "" || seen[k] {
				continue
			}
			seen[k] = true
			out = append(out, &v1.FlowStatsFlow{FlowKey: k, Name: r["name"].String()})
		}
	}
	mineRows, err := dao.WfInstance.Ctx(ctx).Where("deleted_at IS NULL").
		Where("start_user_id", uid).Where("status != ?", instStatusDraft).
		Fields("flow_key, MAX(flow_name) AS name").Group("flow_key").Order("MAX(id) DESC").Limit(300).All()
	if err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	add(mineRows)
	if len(instIds) > 0 {
		taskRows, terr := dao.WfInstance.Ctx(ctx).Where("deleted_at IS NULL").
			WhereIn("id", instIds).
			Fields("flow_key, MAX(flow_name) AS name").Group("flow_key").Order("MAX(id) DESC").Limit(300).All()
		if terr != nil {
			return nil, xerror.Wrap(xerror.CodeBusinessError, terr)
		}
		add(taskRows)
	}
	return out, nil
}

// pendingApproveTasks 当前待办审批任务查询 (assignee 非空时限定该处理人)。
func pendingApproveTasks(ctx context.Context, assignee *uint64) *gdb.Model {
	q := dao.WfTask.Ctx(ctx).
		Where("node_type", taskNodeTypeApprove).
		Where("status", taskStatusPending)
	if assignee != nil {
		q = q.Where("assignee_id", *assignee)
	}
	return q
}

// scalarCount 取单行聚合计数 (expr 形如 COUNT(*) / COUNT(DISTINCT col))。
func scalarCount(ctx context.Context, q *gdb.Model, expr string) (int, error) {
	r, err := q.Fields(expr + " AS cnt").One()
	if err != nil {
		return 0, err
	}
	if r.IsEmpty() {
		return 0, nil
	}
	return r["cnt"].Int(), nil
}

// avgApproveHours 近 N 天平均审批耗时 (小时): 同意/驳回的审批任务从到达至处理。
// 时间差在应用层求 (各数据库日期差函数不同, 不写方言 SQL); 样本上限 5000 条防大表拉全量。
func avgApproveHours(ctx context.Context, assignee *uint64) (float64, error) {
	since := gtime.Now().Add(-time.Duration(statsWindowDays) * 24 * time.Hour)
	q := dao.WfTask.Ctx(ctx).
		Fields("receive_time", "acted_at").
		Where("node_type", taskNodeTypeApprove).
		WhereIn("status", []int{taskStatusApproved, taskStatusRejected}).
		Where("acted_at >= ?", since)
	if assignee != nil {
		q = q.Where("assignee_id", *assignee)
	}
	var rows []*entity.WfTask
	if err := q.Order("id DESC").Limit(5000).Scan(&rows); err != nil {
		return 0, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	var total time.Duration
	n := 0
	for _, t := range rows {
		if t.ReceiveTime == nil || t.ActedAt == nil {
			continue
		}
		d := t.ActedAt.Time.Sub(t.ReceiveTime.Time)
		if d < 0 {
			continue
		}
		total += d
		n++
	}
	if n == 0 {
		return 0, nil
	}
	// 保留 1 位小数 (页面上直接展示 "x.x 小时")
	hours := float64(total) / float64(n) / float64(time.Hour)
	return float64(int(hours*10+0.5)) / 10, nil
}

// topFlows 窗口内各流程发起量 (按发起量倒序, Top 10)。
func topFlows(ctx context.Context, base *gdb.Model, since *gtime.Time) ([]*v1.FlowStatsFlow, error) {
	rows, err := base.Where("created_at >= ?", since).
		Fields("flow_key, MAX(flow_name) AS name, COUNT(*) AS cnt").
		Group("flow_key").Order("cnt DESC").Limit(10).All()
	if err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	out := make([]*v1.FlowStatsFlow, 0, len(rows))
	for _, r := range rows {
		out = append(out, &v1.FlowStatsFlow{FlowKey: r["flow_key"].String(), Name: r["name"].String(), Count: r["cnt"].Int()})
	}
	return out, nil
}

// ============================================================
// 导出
// ============================================================

// InstanceExport 实例导出 (xlsx): 过滤条件与列表一致, 不分页, 上限 exportMaxRows 行。
// todo/done/ccme 视角带"我的"列 (处理结果/意见/处理时间), mine/all 视角为通用列。
func (s *sFlow) InstanceExport(ctx context.Context, in *v1.FlowInstanceExportReq) (res *v1.FlowInstanceExportRes, err error) {
	listReq := &v1.FlowInstanceListReq{
		Scope: in.Scope, Keyword: in.Keyword, Status: in.Status, Statuses: in.Statuses, FlowKey: in.FlowKey,
		TaskStatus: in.TaskStatus, StartAt: in.StartAt, EndAt: in.EndAt, StartUserId: in.StartUserId,
	}
	q, myTaskRow, qerr := s.instanceQuery(ctx, listReq)
	var items []*v1.FlowInstanceItem
	if qerr != nil {
		if !errors.Is(qerr, errEmptyResult) {
			return nil, qerr
		}
	} else {
		var rows []*entity.WfInstance
		if err = q.Order("id DESC").Limit(exportMaxRows).Scan(&rows); err != nil {
			return nil, xerror.Wrap(xerror.CodeBusinessError, err)
		}
		if items, err = s.instanceItems(ctx, rows, myTaskRow, in.Scope); err != nil {
			return nil, err
		}
	}

	headers := []string{"ID", "流程", "标题", "状态", "发起人", "发起时间", "当前节点", "当前处理人", "结束时间"}
	withDue := in.Scope == "todo"
	withMine := in.Scope == "done"
	withCc := in.Scope == "ccme"
	if withDue {
		headers = append(headers, "到达时间", "办理期限", "是否超时")
	}
	if withMine {
		headers = append(headers, "我的处理结果", "我的意见", "我的处理时间")
	}
	if withCc {
		headers = append(headers, "抄送状态", "抄送时间")
	}
	data := make([][]any, 0, len(items))
	for _, it := range items {
		row := []any{
			it.Id, it.FlowName, it.Title, instStatusText(it.Status), it.StartUserName,
			fmtTime(it.CreatedAt), it.CurrentNodes, it.CurrentUsers, fmtTime(it.FinishedAt),
		}
		if withDue {
			row = append(row, fmtTime(it.TaskReceiveTime), fmtTime(it.DueTime),
				map[bool]string{true: "已超时", false: ""}[isOverdue(it.DueTime)])
		}
		if withMine {
			row = append(row, myTaskResultText(it.TaskStatus), it.MyComment, fmtTime(it.MyActedAt))
		}
		if withCc {
			row = append(row, ccReadText(it.TaskStatus), fmtTime(it.TaskReceiveTime))
		}
		data = append(data, row)
	}
	content, berr := excelx.Build("流程实例", headers, data)
	if berr != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, berr, "生成导出文件失败")
	}
	excelx.WriteToResponse(ctx, fmt.Sprintf("流程实例_%s.xlsx", gtime.Now().Format("YmdHis")), content)
	return &v1.FlowInstanceExportRes{}, nil
}

// instStatusText 实例状态中文 (导出用)。
func instStatusText(status int) string {
	switch status {
	case instStatusDraft:
		return "草稿"
	case instStatusRunning:
		return "运行中"
	case instStatusApproved:
		return "已通过"
	case instStatusRejected:
		return "已废弃"
	case instStatusCanceled:
		return "已撤销"
	case instStatusTerminated:
		return "已终止"
	case instStatusReturned:
		return "已退回"
	case instStatusWithdrawn:
		return "已撤回"
	}
	return "未知"
}

// myTaskResultText 已办视角"我的处理结果" (审批任务状态)。
func myTaskResultText(status int) string {
	switch status {
	case taskStatusApproved:
		return "同意"
	case taskStatusRejected:
		return "驳回"
	case taskStatusInvalid:
		return "已失效"
	case taskStatusTransferred:
		return "已转出"
	case taskStatusVoid:
		return "已作废"
	}
	return ""
}

// ccReadText 抄送视角的阅读状态 (抄送行复用任务状态: 1=未读, 2=已阅)。
func ccReadText(status int) string {
	if status == taskStatusApproved {
		return "已阅"
	}
	return "未读"
}

// isOverdue 办理期限是否已过 (无期限视为未超时)。
func isOverdue(due *gtime.Time) bool {
	return due != nil && time.Now().After(due.Time)
}

// fmtTime 时间导出格式 (nil 为空串)。
func fmtTime(t *gtime.Time) string {
	if t == nil {
		return ""
	}
	return t.Format("Y-m-d H:i:s")
}
