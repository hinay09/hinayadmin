// Package system 系统管理-菜单业务逻辑。
package system

import (
	"context"
	"strings"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"

	v1 "hinay.cn/admin/api/system/v1"
	"hinay.cn/admin/internal/consts"
	"hinay.cn/admin/internal/dao"
	"hinay.cn/admin/internal/model"
	"hinay.cn/admin/internal/service"
	"hinay.cn/admin/utility/contextx"
	"hinay.cn/admin/utility/tenantx"
	"hinay.cn/admin/utility/xerror"
)

type sMenu struct{}

func NewMenu() *sMenu {
	return &sMenu{}
}

func init() {
	service.RegisterMenu(NewMenu())
}

// List 扁平列表。
func (s *sMenu) List(ctx context.Context, req *v1.MenuListReq) (res *v1.MenuListRes, err error) {
	q := dao.SysMenu.Ctx(ctx).Where("deleted_at IS NULL")
	if req.Keyword != "" {
		q = q.WhereLike("name", "%"+strings.TrimSpace(req.Keyword)+"%")
	}
	if req.Status != nil {
		q = q.Where("status", *req.Status)
	}
	var list []*model.SysMenu
	if err = q.Order("sort ASC, id ASC").Ctx(ctx).Scan(&list); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	return &v1.MenuListRes{List: list}, nil
}

// Tree 树形菜单 (角色授权/租户授权树复用; 后台维护入口仅平台超管)。
// 多租户 (§7.1 可绑列表过滤): 非平台租户用户仅返回本租户授权集闭包内的菜单
// (平台专属目录天然不可见, 前端只展示可绑项; 后端写入侧校验兜底)。
func (s *sMenu) Tree(ctx context.Context, _ *v1.MenuTreeReq) (res *v1.MenuTreeRes, err error) {
	var list []*model.SysMenu
	if err = dao.SysMenu.Ctx(ctx).
		Where("deleted_at IS NULL").
		Order("sort ASC, id ASC").Ctx(ctx).Scan(&list); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	if tenantx.Enabled(ctx) {
		if closure, cerr := service.Tenant().EffectiveMenuClosure(ctx, contextx.TenantId(ctx)); cerr == nil && closure != nil {
			filtered := make([]*model.SysMenu, 0, len(list))
			for _, m := range list {
				if _, ok := closure[m.Id]; ok {
					filtered = append(filtered, m)
				}
			}
			list = filtered
		}
	}
	return &v1.MenuTreeRes{Tree: buildMenuTree(list, 0)}, nil
}

// guardPlatformCatalog 平台目录维护守卫 (菜单/API/字典目录, docs/multi-tenant.md §2.2:
// "碰不到平台层功能 —— 菜单API字典目录维护/配置平台行, 永远仅平台超管可进")。
// 多租户关闭时不拦截 (单租户超管语义不变)。
func guardPlatformCatalog(ctx context.Context) error {
	if !tenantx.Enabled(ctx) {
		return nil
	}
	if !contextx.IsPlatformAdmin(ctx) {
		return xerror.New(xerror.CodeForbidden, "菜单/API/字典目录为平台统一发布, 仅平台超管可维护")
	}
	return nil
}

// buildMenuTree 递归构建后台维护用菜单树: 含全部类型 (目录/菜单/按钮), 不按权限过滤。
func buildMenuTree(list []*model.SysMenu, parentId uint64) []*model.MenuTree {
	out := make([]*model.MenuTree, 0)
	for _, m := range list {
		if m.ParentId == parentId {
			n := &model.MenuTree{SysMenu: *m}
			n.Children = buildMenuTree(list, m.Id)
			out = append(out, n)
		}
	}
	return out
}

// Detail 详情。
func (s *sMenu) Detail(ctx context.Context, req *v1.MenuDetailReq) (res *v1.MenuDetailRes, err error) {
	var m *model.SysMenu
	if err = dao.SysMenu.Ctx(ctx).Where("id", req.Id).Where("deleted_at IS NULL").Scan(&m); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	if m == nil {
		return nil, xerror.New(xerror.CodeNotFound)
	}
	return &v1.MenuDetailRes{SysMenu: m}, nil
}

// Create 新增。
func (s *sMenu) Create(ctx context.Context, req *v1.MenuCreateReq) (res *v1.MenuCreateRes, err error) {
	if verr := guardPlatformCatalog(ctx); verr != nil {
		return nil, verr
	}
	if req.Status == 0 {
		req.Status = consts.StatusEnabled
	}
	id, err := dao.SysMenu.Ctx(ctx).Data(g.Map{
		"parent_id": req.ParentId, "name": req.Name, "type": req.Type,
		"path": req.Path, "component": req.Component, "icon": req.Icon,
		"permission": req.Permission, "api_path": req.ApiPath, "api_method": req.ApiMethod,
		"sort": req.Sort, "visible": req.Visible, "status": req.Status,
	}).InsertAndGetId()
	if err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	return &v1.MenuCreateRes{Id: uint64(id)}, nil
}

// Update 修改。
func (s *sMenu) Update(ctx context.Context, req *v1.MenuUpdateReq) (res *v1.MenuUpdateRes, err error) {
	if verr := guardPlatformCatalog(ctx); verr != nil {
		return nil, verr
	}
	// 父链成环校验: parent_id 为自身或后代即拒绝 —— 成环菜单会让授权集闭包/
	// 平台专属判定等父链回溯死循环 (goroutine 挂死 CPU 100%)。
	if req.ParentId != 0 {
		if req.ParentId == req.Id {
			return nil, xerror.New(xerror.CodeParamInvalid, "父菜单不能是自身")
		}
		if cyc, cerr := s.parentChainHitsSelf(ctx, req.Id, req.ParentId); cerr != nil {
			return nil, xerror.Wrap(xerror.CodeBusinessError, cerr)
		} else if cyc {
			return nil, xerror.New(xerror.CodeParamInvalid, "父菜单不能选择自身的后代")
		}
	}
	if _, err = dao.SysMenu.Ctx(ctx).Where("id", req.Id).Data(g.Map{
		"parent_id": req.ParentId, "name": req.Name, "type": req.Type,
		"path": req.Path, "component": req.Component, "icon": req.Icon,
		"permission": req.Permission, "api_path": req.ApiPath, "api_method": req.ApiMethod,
		"sort": req.Sort, "visible": req.Visible, "status": req.Status,
	}).Update(); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	return &v1.MenuUpdateRes{}, nil
}

// parentChainHitsSelf 沿 newParentId 的父链上溯, 命中 id 即成环 (newParentId 是 id 的后代)。
// 回溯带 visited: 存量脏数据成环时查询自身也不能死循环。
func (s *sMenu) parentChainHitsSelf(ctx context.Context, id, newParentId uint64) (bool, error) {
	var rows []*model.SysMenu
	if err := dao.SysMenu.Ctx(ctx).Fields("id, parent_id").Where("deleted_at IS NULL").Scan(&rows); err != nil {
		return false, err
	}
	byId := make(map[uint64]uint64, len(rows))
	for _, m := range rows {
		byId[m.Id] = m.ParentId
	}
	seen := map[uint64]struct{}{}
	for cur := newParentId; cur != 0; {
		if cur == id {
			return true, nil
		}
		if _, dup := seen[cur]; dup {
			return false, nil
		}
		seen[cur] = struct{}{}
		next, ok := byId[cur]
		if !ok {
			return false, nil
		}
		cur = next
	}
	return false, nil
}

// Delete 软删除 (含子节点检查)。
func (s *sMenu) Delete(ctx context.Context, req *v1.MenuDeleteReq) (res *v1.MenuDeleteRes, err error) {
	if verr := guardPlatformCatalog(ctx); verr != nil {
		return nil, verr
	}

	cnt, _ := dao.SysMenu.Ctx(ctx).Where("parent_id", req.Id).Where("deleted_at IS NULL").Count()
	if cnt > 0 {
		return nil, xerror.New(xerror.CodeBusinessError, "存在子菜单, 请先删除子菜单")
	}
	if _, err = dao.SysMenu.Ctx(ctx).Data(g.Map{"deleted_at": gtime.Now()}).Where("id", req.Id).Update(); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err)
	}
	return &v1.MenuDeleteRes{}, nil
}
