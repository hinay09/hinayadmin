// Package flow 自由审批流业务逻辑 — 发起前流程预览。
package flow

import (
	"context"
	"fmt"

	v1 "hinay.cn/admin/api/flow/v1"
	"hinay.cn/admin/internal/dao"
	"hinay.cn/admin/internal/logic/post"
	"hinay.cn/admin/internal/model/entity"
	"hinay.cn/admin/utility/contextx"
	"hinay.cn/admin/utility/xerror"
)

// DefinitionPreview 流程预览: 按节点树顺序平铺审批/抄送节点 (条件分支内的节点也包含),
// 审批人规则按**当前登录用户**解析成文案 —— 部门主管解析为具体人、指定成员显示昵称、
// 发起人自选提示待选择, 让用户发起前就知道"提交后谁来审"。
// 管理员可预览任意定义; 普通用户仅可预览自己有权发起的已发布流程。
func (s *sFlow) DefinitionPreview(ctx context.Context, in *v1.FlowDefinitionPreviewReq) (res *v1.FlowDefinitionPreviewRes, err error) {
	uid := contextx.UserId(ctx)
	if uid == 0 {
		return nil, xerror.New(xerror.CodeUnauthorized)
	}
	def, err := loadDefinition(ctx, in.Id)
	if err != nil {
		return nil, err
	}
	if !contextx.IsManagerAdmin(ctx) {
		if def.Status != defStatusPublished || !canStartFlow(ctx, def.FlowConf, uid) {
			return nil, startFlowDenied()
		}
	}
	// 以当前用户为"虚拟发起人"解析规则 (部门主管/发起人本人与真实发起时一致)
	me := contextx.LoginUser(ctx)
	virtual := &entity.WfInstance{StartUserId: uid, StartUserName: pickName(me.Nickname, me.Username)}
	nodes, err := previewNodes(ctx, def.FlowConf, virtual)
	if err != nil {
		return nil, err
	}
	return &v1.FlowDefinitionPreviewRes{Nodes: nodes}, nil
}

// previewNodes 按节点树顺序平铺审批/抄送节点 (条件分支内的节点也包含), 规则按 virtual
// "虚拟发起人"解析成文案: 部门主管/发起人本人相对于该发起人, 自选节点带上其已选的人 (virtual.SelfSelects)。
// 发起前预览与实例详情 (流程图"之后谁来审") 共用。
func previewNodes(ctx context.Context, flowConf string, virtual *entity.WfInstance) ([]*v1.FlowPreviewNode, error) {
	root, err := parseFlowConf(flowConf)
	if err != nil || root == nil {
		return nil, xerror.New(xerror.CodeBusinessError, "流程配置解析失败")
	}
	out := make([]*v1.FlowPreviewNode, 0, 8)
	var walk func(n *Node)
	walk = func(n *Node) {
		for cur := n; cur != nil; cur = cur.Child {
			switch cur.Type {
			case nodeTypeApprover, nodeTypeCC:
				out = append(out, &v1.FlowPreviewNode{
					NodeId: cur.Id, NodeName: cur.Name, NodeType: cur.Type,
					Text: previewNodeText(ctx, cur, virtual),
				})
			case nodeTypeCondition:
				for _, br := range cur.Branches {
					if br.Child != nil {
						walk(br.Child)
					}
				}
			}
		}
	}
	walk(root)
	return out, nil
}

// previewNodeText 单个审批/抄送节点的规则文案 (当前用户视角; 含签核方式/自动通过/办理期限摘要)。
func previewNodeText(ctx context.Context, n *Node, me *entity.WfInstance) string {
	text := ""
	switch n.ApproverType {
	case approverTypeUser:
		if users, err := lookupUsers(ctx, n.ApproverIds, "成员"); err == nil && len(users) > 0 {
			text = joinNames(approverNames(users))
		} else {
			text = fmt.Sprintf("指定成员 (%d 人, 均已禁用或不存在)", len(n.ApproverIds))
		}
	case approverTypeRole:
		names, _ := roleNames(ctx, n.ApproverIds)
		cnt := 0
		if ids, rerr := roleUserIds(ctx, n.ApproverIds); rerr == nil {
			if users, uerr := lookupUsers(ctx, ids, "成员"); uerr == nil {
				cnt = len(users)
			}
		}
		text = fmt.Sprintf("角色「%s」成员 (%d 人)", joinNames(names), cnt)
	case approverTypePost:
		text = fmt.Sprintf("岗位「%s」人员 (%d 人)", joinNames(postNames(ctx, n.ApproverIds)), postUserCount(ctx, n.ApproverIds))
	case approverTypeSelfSelect:
		// 实例快照里已选人则直接显示人选 (详情页"之后谁来审"); 未发起时提示待选择
		if sel := parseSelfSelectsMap(me.SelfSelects)[n.Id]; len(sel) > 0 {
			if users, serr := lookupUsers(ctx, sel, "自选审批人"); serr == nil && len(users) > 0 {
				text = "发起人自选: " + joinNames(approverNames(users))
			}
		}
		if text == "" {
			text = "发起人自选 (发起时指定)"
		}
	case approverTypeSuperior:
		if u, serr := post.FindSuperior(ctx, me.StartUserId); serr == nil {
			text = "发起人的部门主管: " + u.Name
		} else {
			text = "发起人的部门主管 (你当前未配置部门主管, 发起时会提示)"
		}
	case approverTypeInitiator:
		text = "发起人本人 (" + me.StartUserName + ")"
	default:
		text = "未设置规则"
	}
	if n.Type != nodeTypeApprover {
		return text
	}
	if n.AutoPass == autoPassInitiator {
		text += "; 审批人为发起人本人时自动通过"
	}
	if n.SignType == "all" {
		text += " · 会签 (须全部同意)"
	} else {
		text += " · 或签 (任一人同意即过)"
	}
	if n.TimeoutHours > 0 {
		text += fmt.Sprintf(" · 限时 %d 小时", n.TimeoutHours)
		switch n.TimeoutAction {
		case timeoutActionTransfer:
			text += " (超时自动转办)"
		case timeoutActionApprove:
			text += " (超时自动通过)"
		default:
			text += " (超时提醒)"
		}
	}
	return text
}

// roleNames 角色 ID → 名称 (保持入参顺序; 查询失败返回空)。
func roleNames(ctx context.Context, ids []uint64) ([]string, error) {
	if len(ids) == 0 {
		return nil, nil
	}
	rows, err := dao.SysRole.Ctx(ctx).Fields("id", "name").WhereIn("id", ids).Where("deleted_at IS NULL").All()
	if err != nil {
		return nil, err
	}
	name := map[uint64]string{}
	for _, r := range rows {
		name[r["id"].Uint64()] = r["name"].String()
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if n, ok := name[id]; ok && n != "" {
			out = append(out, n)
		}
	}
	return out, nil
}

// postNames 岗位 ID → 名称 (保持入参顺序; 查询失败返回空)。
func postNames(ctx context.Context, ids []uint64) []string {
	if len(ids) == 0 {
		return nil
	}
	rows, err := dao.SysPost.Ctx(ctx).Fields("id", "post_name").WhereIn("id", ids).Where("deleted_at IS NULL").All()
	if err != nil {
		return nil
	}
	name := map[uint64]string{}
	for _, r := range rows {
		name[r["id"].Uint64()] = r["post_name"].String()
	}
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if n, ok := name[id]; ok && n != "" {
			out = append(out, n)
		}
	}
	return out
}

// postUserCount 岗位下启用用户数。
func postUserCount(ctx context.Context, postIds []uint64) int {
	ids := make([]uint64, 0)
	for _, pid := range postIds {
		pu, err := post.UsersOfPost(ctx, pid)
		if err != nil {
			continue
		}
		for _, u := range pu {
			ids = append(ids, u.Id)
		}
	}
	if len(ids) == 0 {
		return 0
	}
	users, err := lookupUsers(ctx, ids, "成员")
	if err != nil {
		return 0
	}
	return len(users)
}

// parseSelfSelectsMap 解析实例行的自选人快照 (空串/解析失败返回 nil)。
func parseSelfSelectsMap(s string) map[string][]uint64 {
	out, err := parseSelfSelects(s)
	if err != nil {
		return nil
	}
	return out
}
