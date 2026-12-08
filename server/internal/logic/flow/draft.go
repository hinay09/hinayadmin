// Package flow 自由审批流业务逻辑 — 发起草稿箱。
//
// 草稿 = status=0 的 wf_instance 行: 只存表单数据/自选人/定义快照, 不落任务、不推进、不通知。
// 提交时原行"转正"(ID 不变, 见 startInstanceTx), 因此草稿与实例共用同一张表与同一套详情接口。
package flow

import (
	"context"
	"encoding/json"

	"github.com/gogf/gf/v2/frame/g"

	v1 "hinay.cn/admin/api/flow/v1"
	"hinay.cn/admin/internal/dao"
	"hinay.cn/admin/internal/model/entity"
	"hinay.cn/admin/utility/contextx"
	"hinay.cn/admin/utility/xerror"
)

// InstanceDraftSave 保存草稿: 不校验表单必填、不落任务。in.Id=0 新建, >0 覆盖本人未提交草稿
// (同一弹窗内反复保存复用同一行, 不堆积)。
func (s *sFlow) InstanceDraftSave(ctx context.Context, in *v1.FlowInstanceDraftSaveReq) (res *v1.FlowInstanceDraftSaveRes, err error) {
	uid := contextx.UserId(ctx)
	if uid == 0 {
		return nil, xerror.New(xerror.CodeUnauthorized)
	}
	def, err := loadDefinition(ctx, in.DefinitionId)
	if err != nil {
		return nil, err
	}
	// 与发起同口径的发起权限校验: 无权发起的流程不允许囤草稿
	if !canStartFlow(ctx, def.FlowConf, uid) {
		return nil, startFlowDenied()
	}

	formData := in.FormData
	if formData == nil {
		formData = map[string]any{}
	}
	formJSON, err := json.Marshal(formData)
	if err != nil {
		return nil, xerror.Wrap(xerror.CodeParamInvalid, err)
	}
	selfJSON, err := marshalSelfSelects(in.SelfSelects)
	if err != nil {
		return nil, xerror.Wrap(xerror.CodeParamInvalid, err)
	}
	user := contextx.LoginUser(ctx)
	// form_data/self_selects 为 JSON 列: 空串不是合法 JSON, 未选人时不写 (覆盖保存时置 NULL 清掉旧值)
	data := g.Map{
		"definition_id":    def.Id,
		"flow_key":         def.FlowKey,
		"biz_id":           0,
		"flow_name":        def.Name,
		"title":            in.Title,
		"form_data":        string(formJSON),
		"form_conf":        def.FormConf, // 定义快照: 提交时以当时最新的定义覆盖
		"flow_conf":        def.FlowConf,
		"current_node_ids": "",
		"status":           instStatusDraft,
		"start_user_id":    uid,
		"start_user_name":  pickName(user.Nickname, user.Username),
	}
	if selfJSON != "" {
		data["self_selects"] = selfJSON
	}

	if in.Id > 0 {
		// 覆盖保存: 先确认是本人未提交草稿且流程一致 (草稿不能改挂到另一个流程上)。
		// 不依赖 RowsAffected 判定命中: 原值未变时 MySQL 返回 0 行受影响, 会把"内容没改"误判成草稿丢失。
		d, derr := ensureOwnDraft(ctx, in.Id, uid)
		if derr != nil {
			return nil, derr
		}
		if d.DefinitionId != def.Id {
			return nil, xerror.New(xerror.CodeParamInvalid, "草稿与所选流程不匹配, 请从草稿箱重新打开")
		}
		if selfJSON == "" {
			data["self_selects"] = nil
		}
		if _, uerr := dao.WfInstance.Ctx(ctx).Where("id", in.Id).Data(data).Update(); uerr != nil {
			return nil, xerror.Wrap(xerror.CodeBusinessError, uerr)
		}
		return &v1.FlowInstanceDraftSaveRes{Id: in.Id}, nil
	}
	id, err := dao.WfInstance.Ctx(ctx).Data(data).InsertAndGetId()
	if err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	return &v1.FlowInstanceDraftSaveRes{Id: uint64(id)}, nil
}

// InstanceDraftDelete 删除草稿: 仅本人草稿 (管理员可清理任意草稿); 已提交的实例不走此入口。
func (s *sFlow) InstanceDraftDelete(ctx context.Context, in *v1.FlowInstanceDraftDeleteReq) (res *v1.FlowInstanceDraftDeleteRes, err error) {
	uid := contextx.UserId(ctx)
	if uid == 0 {
		return nil, xerror.New(xerror.CodeUnauthorized)
	}
	q := dao.WfInstance.Ctx(ctx).Where("id", in.Id).Where("status", instStatusDraft)
	if !contextx.IsManagerAdmin(ctx) {
		q = q.Where("start_user_id", uid)
	}
	del, err := q.Delete()
	if err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	if n, _ := del.RowsAffected(); n == 0 {
		return nil, xerror.New(xerror.CodeNotFound, "草稿不存在或已提交")
	}
	return &v1.FlowInstanceDraftDeleteRes{}, nil
}

// ensureOwnDraft 加载本人的未提交草稿 (不存在/非本人/已提交统一报不存在, 不暴露他人草稿)。
func ensureOwnDraft(ctx context.Context, id, uid uint64) (*entity.WfInstance, error) {
	var m *entity.WfInstance
	if err := dao.WfInstance.Ctx(ctx).Where("id", id).Scan(&m); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	if m == nil || m.Status != instStatusDraft || m.StartUserId != uid {
		return nil, xerror.New(xerror.CodeNotFound, "草稿不存在或已提交")
	}
	return m, nil
}
