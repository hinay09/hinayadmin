// Package flow 自由审批流业务逻辑 — 流程评论。
package flow

import (
	"context"
	"fmt"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"

	v1 "hinay.cn/admin/api/flow/v1"
	"hinay.cn/admin/internal/dao"
	"hinay.cn/admin/internal/model/entity"
	"hinay.cn/admin/utility/contextx"
	"hinay.cn/admin/utility/xerror"
)

// InstanceComment 评论: 不改变流程走向, 仅在流转记录追加一条评论 (时间线可见),
// 并通知发起人与当前待办审批人。可评论人见 canCommentOn。
func (s *sFlow) InstanceComment(ctx context.Context, in *v1.FlowInstanceCommentReq) (res *v1.FlowInstanceCommentRes, err error) {
	uid := contextx.UserId(ctx)
	if uid == 0 {
		return nil, xerror.New(xerror.CodeUnauthorized)
	}
	inst, err := loadInstance(ctx, in.Id)
	if err != nil {
		return nil, err
	}
	ok, err := canCommentOn(ctx, inst, uid)
	if err != nil {
		return nil, err
	}
	if !ok {
		return nil, xerror.New(xerror.CodeForbidden, "仅流程参与人或管理员可评论")
	}
	user := contextx.LoginUser(ctx)
	operatorName := pickName(user.Nickname, user.Username)
	content := strings.TrimSpace(in.Content)

	err = dao.WfRecord.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		return writeRecord(ctx, tx, inst.Id, 0, "", "", "comment", uid, operatorName, content)
	})
	if err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}

	// 通知: 发起人 + 当前全部待办审批人 (去重、排除评论人自己)
	notify := &notifySink{sender: uid, instanceId: inst.Id}
	text := fmt.Sprintf("%s 在「%s」评论: %s", operatorName, inst.Title, truncateRunes(content, 100))
	if inst.StartUserId != uid {
		notify.add(inst.StartUserId, "流程评论: "+inst.Title, text)
	}
	var pend []*entity.WfTask
	if err = dao.WfTask.Ctx(ctx).
		Where("instance_id", inst.Id).
		Where("node_type", taskNodeTypeApprove).
		Where("status", taskStatusPending).
		Scan(&pend); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	seen := map[uint64]bool{}
	for _, t := range pend {
		if t.AssigneeId == uid || seen[t.AssigneeId] {
			continue
		}
		seen[t.AssigneeId] = true
		notify.add(t.AssigneeId, "流程评论: "+inst.Title, text)
	}
	notify.flush(ctx)
	return &v1.FlowInstanceCommentRes{}, nil
}

// canCommentOn 评论资格: 发起人 / 在该实例上有过审批或抄送任务的人 / 管理员; 草稿不开放评论。
func canCommentOn(ctx context.Context, inst *entity.WfInstance, uid uint64) (bool, error) {
	if inst.Status == instStatusDraft {
		return false, nil
	}
	if inst.StartUserId == uid || contextx.IsManagerAdmin(ctx) {
		return true, nil
	}
	cnt, err := dao.WfTask.Ctx(ctx).Where("instance_id", inst.Id).Where("assignee_id", uid).Count()
	if err != nil {
		return false, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	return cnt > 0, nil
}
