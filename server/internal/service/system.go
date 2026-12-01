// ================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// You can delete these comments if you wish manually maintain this interface file.
// ================================================================================

package service

import (
	"context"
	"mime/multipart"

	v1 "hinay.cn/admin/api/system/v1"
	"hinay.cn/admin/internal/model"
)

type (
	IAccessLog interface {
		// List 分页列表。
		List(ctx context.Context, req *v1.AccessLogListReq) (res *v1.AccessLogListRes, err error)
	}
	IApi interface {
		// List 获取 API 列表（支持分组筛选、分页）。
		List(ctx context.Context, req *v1.ApiListReq) (res *v1.ApiListRes, err error)
		// All 全量 API（不分页，用于权限分配等场景）。
		// 多租户 (§7.1 可绑列表过滤): 非平台租户用户仅返回归属菜单 ∈ 授权集闭包的
		// API (menu_id=0 的平台/公共接口不可见 —— 会话类接口本就免 Casbin 无需绑定)。
		All(ctx context.Context, _ *v1.ApiAllReq) (res *v1.ApiAllRes, err error)
		// Create 创建 API (D4: API 目录为平台统一发布, 仅平台超管)。
		Create(ctx context.Context, req *v1.ApiCreateReq) (res *v1.ApiCreateRes, err error)
		// Update 更新 API (D4: API 目录为平台统一发布, 仅平台超管)。
		Update(ctx context.Context, req *v1.ApiUpdateReq) (res *v1.ApiUpdateRes, err error)
		// Delete 删除 API (D4: API 目录为平台统一发布, 仅平台超管)。
		Delete(ctx context.Context, req *v1.ApiDeleteReq) (res *v1.ApiDeleteRes, err error)
	}
	IAuditLog interface {
		// List 分页列表。
		List(ctx context.Context, req *v1.AuditLogListReq) (res *v1.AuditLogListRes, err error)
	}
	IConfig interface {
		// List 分页列表。
		List(ctx context.Context, req *v1.ConfigListReq) (res *v1.ConfigListRes, err error)
		// All 获取所有生效配置 (docs/multi-tenant.md D5 覆盖读序的前端消费口)。
		// 多租户开启时:
		//   - 平台租户用户: 全量平台行 (含敏感项脱敏, 行为同旧版);
		//   - 租户用户: 仅白名单键 (租户覆盖值 > 平台默认值), 基础设施配置 (storage/ai/
		//     wechat 等) 不下发 —— 前端 config store 零改动自动生效 (§8.5)。
		//
		// 无论何种视角, 追加合成键 sys.multi_tenant (布尔) —— 开关状态前端感知 (§9)。
		All(ctx context.Context, _ *v1.ConfigAllReq) (res *v1.ConfigAllRes, err error)
		// Create 新增全局配置。
		Create(ctx context.Context, req *v1.ConfigCreateReq) (res *v1.ConfigCreateRes, err error)
		// Update 修改全局配置。
		Update(ctx context.Context, req *v1.ConfigUpdateReq) (res *v1.ConfigUpdateRes, err error)
		// Delete 删除全局配置（软删除）。
		Delete(ctx context.Context, req *v1.ConfigDeleteReq) (res *v1.ConfigDeleteRes, err error)
	}
	IDict interface {
		// ListByType 按类型获取字典数据项分页列表。
		ListByType(ctx context.Context, req *v1.DictDataListReq) (res *v1.DictDataListRes, err error)
		// Create 新增字典数据项。
		Create(ctx context.Context, req *v1.DictDataCreateReq) (res *v1.DictDataCreateRes, err error)
		// Update 修改字典数据项。
		Update(ctx context.Context, req *v1.DictDataUpdateReq) (res *v1.DictDataUpdateRes, err error)
		// Delete 删除字典数据项。
		Delete(ctx context.Context, req *v1.DictDataDeleteReq) (res *v1.DictDataDeleteRes, err error)
		// Sort 批量排序字典数据项。
		Sort(ctx context.Context, req *v1.DictDataSortReq) (res *v1.DictDataSortRes, err error)
		// All 获取所有启用的字典数据（按类型编码分组）。
		All(ctx context.Context, _ *v1.DictAllReq) (res *v1.DictAllRes, err error)
	}
	IDictType interface {
		// List 字典类型分页列表。
		List(ctx context.Context, req *v1.DictTypeListReq) (res *v1.DictTypeListRes, err error)
		// All 获取所有启用的字典类型。
		All(ctx context.Context, _ *v1.DictTypeAllReq) (res *v1.DictTypeAllRes, err error)
		// Create 新增字典类型。
		Create(ctx context.Context, req *v1.DictTypeCreateReq) (res *v1.DictTypeCreateRes, err error)
		// Update 修改字典类型。
		Update(ctx context.Context, req *v1.DictTypeUpdateReq) (res *v1.DictTypeUpdateRes, err error)
		// Delete 删除字典类型（有子项则拒绝删除）。
		Delete(ctx context.Context, req *v1.DictTypeDeleteReq) (res *v1.DictTypeDeleteRes, err error)
	}
	IFile interface {
		// List 分页列表。
		// S3 存储的记录 (url=s3://...) 出参改写为带有效期的预签名 GET 地址
		// (SigV4 签名是本地计算, 批量生成无网络开销); 本地记录保持 /upload 相对路径。
		List(ctx context.Context, req *v1.FileListReq) (res *v1.FileListRes, err error)
		// Upload 上传文件 (服务端中转)。
		// 校验链: 扩展名白名单 -> 大小上限 -> 文件头内容嗅探(拒绝页面/脚本类真实内容)。
		// 本地存储写磁盘 resource/upload, S3 存储经 AWS SDK 中转写入对象存储。
		Upload(ctx context.Context, file multipart.File, header *multipart.FileHeader) (res *v1.FileUploadRes, err error)
		// Presign 获取预签名直传地址 (S3 存储模式的默认上传路径)。
		// 直传不经服务端, 无法做文件头内容嗅探: 以签名约束 Content-Type (客户端必须
		// 原样携带), 声明类型命中黑名单直接拒绝; 实际大小由确认接口 HeadObject 把关。
		Presign(ctx context.Context, req *v1.FilePresignReq) (res *v1.FilePresignRes, err error)
		// PresignConfirm 预签名直传确认: HeadObject 校验对象确实存在且未超限后落库。
		PresignConfirm(ctx context.Context, req *v1.FilePresignConfirmReq) (res *v1.FilePresignConfirmRes, err error)
		// Delete 删除文件（软删记录）。
		Delete(ctx context.Context, req *v1.FileDeleteReq) (res *v1.FileDeleteRes, err error)
	}
	ILoginLog interface {
		// Record 异步写一条登录日志 (登录/登出等链路调用, 失败仅记日志不阻断主流程)。
		// 保留请求 ctx 的租户值 (WithoutCancel 去取消传播): sys_login_log 为 A 类隔离表,
		// 无租户上下文的 Background 写入会被注入器 fail-close 拒绝 (docs/multi-tenant.md §4.2)。
		Record(ctx context.Context, entry model.LoginLogEntry)
		// List 分页列表。
		List(ctx context.Context, req *v1.LoginLogListReq) (res *v1.LoginLogListRes, err error)
		// Delete 按 ID 删除登录日志。
		Delete(ctx context.Context, req *v1.LoginLogDeleteReq) (res *v1.LoginLogDeleteRes, err error)
	}
	IMenu interface {
		// List 扁平列表。
		List(ctx context.Context, req *v1.MenuListReq) (res *v1.MenuListRes, err error)
		// Tree 树形菜单 (角色授权/租户授权树复用; 后台维护入口仅平台超管)。
		// 多租户 (§7.1 可绑列表过滤): 非平台租户用户仅返回本租户授权集闭包内的菜单
		// (平台专属目录天然不可见, 前端只展示可绑项; 后端写入侧校验兜底)。
		Tree(ctx context.Context, _ *v1.MenuTreeReq) (res *v1.MenuTreeRes, err error)
		// Detail 详情。
		Detail(ctx context.Context, req *v1.MenuDetailReq) (res *v1.MenuDetailRes, err error)
		// Create 新增。
		Create(ctx context.Context, req *v1.MenuCreateReq) (res *v1.MenuCreateRes, err error)
		// Update 修改。
		Update(ctx context.Context, req *v1.MenuUpdateReq) (res *v1.MenuUpdateRes, err error)
		// Delete 软删除 (含子节点检查)。
		Delete(ctx context.Context, req *v1.MenuDeleteReq) (res *v1.MenuDeleteRes, err error)
	}
	IOrg interface {
		// Tree 树形组织机构。
		Tree(ctx context.Context, _ *v1.OrgTreeReq) (res *v1.OrgTreeRes, err error)
		// List 扁平列表。
		List(ctx context.Context, req *v1.OrgListReq) (res *v1.OrgListRes, err error)
		// Detail 详情。
		Detail(ctx context.Context, req *v1.OrgDetailReq) (res *v1.OrgDetailRes, err error)
		// Create 新增。
		Create(ctx context.Context, req *v1.OrgCreateReq) (res *v1.OrgCreateRes, err error)
		// Update 修改。
		Update(ctx context.Context, req *v1.OrgUpdateReq) (res *v1.OrgUpdateRes, err error)
		// Delete 软删除 (含子节点检查)。
		Delete(ctx context.Context, req *v1.OrgDeleteReq) (res *v1.OrgDeleteRes, err error)
	}
	IRole interface {
		// List 分页列表。
		List(ctx context.Context, req *v1.RoleListReq) (res *v1.RoleListRes, err error)
		// All 全量 (供用户编辑选角色等场景)。
		// 多租户: 收窄到"数据租户"—— 租户用户天然只见本租户; 平台超管未切换时收窄到
		// 平台租户 (管租户内数据请先切换)。否则全租户角色混进下拉, 勾中他租角色虽会被
		// 归属校验拦成死数据, 但体验混乱 (§18.3 修正6)。
		All(ctx context.Context, _ *v1.RoleAllReq) (res *v1.RoleAllRes, err error)
		// Detail 详情 + 已绑定菜单 ID 列表（从 Casbin 获取）+ 自定义数据范围组织 ID 列表。
		Detail(ctx context.Context, req *v1.RoleDetailReq) (res *v1.RoleDetailRes, err error)
		// Create 新增。
		Create(ctx context.Context, req *v1.RoleCreateReq) (res *v1.RoleCreateRes, err error)
		// Update 修改。
		Update(ctx context.Context, req *v1.RoleUpdateReq) (res *v1.RoleUpdateRes, err error)
		// Delete 删除 (软删 + 清理 Casbin 策略)。
		Delete(ctx context.Context, req *v1.RoleDeleteReq) (res *v1.RoleDeleteRes, err error)
		// AssignMenus 角色绑定菜单, 通过 Casbin 策略管理。
		AssignMenus(ctx context.Context, req *v1.RoleAssignMenusReq) (res *v1.RoleAssignMenusRes, err error)
		// GetMenus 获取角色已绑定的菜单 ID 列表（从 Casbin 获取）。
		GetMenus(ctx context.Context, req *v1.RoleGetMenusReq) (res *v1.RoleGetMenusRes, err error)
		// AssignApis 角色分配 API 权限。
		AssignApis(ctx context.Context, req *v1.RoleAssignApisReq) (res *v1.RoleAssignApisRes, err error)
		// GetApis 获取角色已分配的 API 权限。
		GetApis(ctx context.Context, req *v1.RoleGetApisReq) (res *v1.RoleGetApisRes, err error)
	}
	IUser interface {
		// List 分页列表。
		List(ctx context.Context, req *v1.UserListReq) (res *v1.UserListRes, err error)
		// Detail 详情。
		Detail(ctx context.Context, req *v1.UserDetailReq) (res *v1.UserDetailRes, err error)
		// Create 新增。
		Create(ctx context.Context, req *v1.UserCreateReq) (res *v1.UserCreateRes, err error)
		// Update 修改。
		Update(ctx context.Context, req *v1.UserUpdateReq) (res *v1.UserUpdateRes, err error)
		// Delete 软删除 + 清理 Casbin g 策略。
		Delete(ctx context.Context, req *v1.UserDeleteReq) (res *v1.UserDeleteRes, err error)
		// ResetPwd 重置密码。
		// 演示环境 (demo.enable=true) 下全局禁止。
		ResetPwd(ctx context.Context, req *v1.UserResetPwdReq) (res *v1.UserResetPwdRes, err error)
		// Export 用户列表导出 (通用导出示例)。
		// 过滤条件与列表一致且叠加数据权限, 不分页; 内容直接写入响应流下载。
		Export(ctx context.Context, req *v1.UserExportReq) (res *v1.UserExportRes, err error)
		// ImportTemplate 用户导入模板下载 (与 Import 的解析表头严格一致)。
		ImportTemplate(ctx context.Context, req *v1.UserImportTemplateReq) (res *v1.UserImportTemplateRes, err error)
		// Import 用户导入 (通用导入示例): 逐行校验, 行级错误不中断整体导入。
		Import(ctx context.Context, req *v1.UserImportReq) (res *v1.UserImportRes, err error)
	}
)

var (
	localAccessLog IAccessLog
	localApi       IApi
	localAuditLog  IAuditLog
	localConfig    IConfig
	localDict      IDict
	localDictType  IDictType
	localFile      IFile
	localLoginLog  ILoginLog
	localMenu      IMenu
	localOrg       IOrg
	localRole      IRole
	localUser      IUser
)

func AccessLog() IAccessLog {
	if localAccessLog == nil {
		panic("implement not found for interface IAccessLog, forgot register?")
	}
	return localAccessLog
}

func RegisterAccessLog(i IAccessLog) {
	localAccessLog = i
}

func Api() IApi {
	if localApi == nil {
		panic("implement not found for interface IApi, forgot register?")
	}
	return localApi
}

func RegisterApi(i IApi) {
	localApi = i
}

func AuditLog() IAuditLog {
	if localAuditLog == nil {
		panic("implement not found for interface IAuditLog, forgot register?")
	}
	return localAuditLog
}

func RegisterAuditLog(i IAuditLog) {
	localAuditLog = i
}

func Config() IConfig {
	if localConfig == nil {
		panic("implement not found for interface IConfig, forgot register?")
	}
	return localConfig
}

func RegisterConfig(i IConfig) {
	localConfig = i
}

func Dict() IDict {
	if localDict == nil {
		panic("implement not found for interface IDict, forgot register?")
	}
	return localDict
}

func RegisterDict(i IDict) {
	localDict = i
}

func DictType() IDictType {
	if localDictType == nil {
		panic("implement not found for interface IDictType, forgot register?")
	}
	return localDictType
}

func RegisterDictType(i IDictType) {
	localDictType = i
}

func File() IFile {
	if localFile == nil {
		panic("implement not found for interface IFile, forgot register?")
	}
	return localFile
}

func RegisterFile(i IFile) {
	localFile = i
}

func LoginLog() ILoginLog {
	if localLoginLog == nil {
		panic("implement not found for interface ILoginLog, forgot register?")
	}
	return localLoginLog
}

func RegisterLoginLog(i ILoginLog) {
	localLoginLog = i
}

func Menu() IMenu {
	if localMenu == nil {
		panic("implement not found for interface IMenu, forgot register?")
	}
	return localMenu
}

func RegisterMenu(i IMenu) {
	localMenu = i
}

func Org() IOrg {
	if localOrg == nil {
		panic("implement not found for interface IOrg, forgot register?")
	}
	return localOrg
}

func RegisterOrg(i IOrg) {
	localOrg = i
}

func Role() IRole {
	if localRole == nil {
		panic("implement not found for interface IRole, forgot register?")
	}
	return localRole
}

func RegisterRole(i IRole) {
	localRole = i
}

func User() IUser {
	if localUser == nil {
		panic("implement not found for interface IUser, forgot register?")
	}
	return localUser
}

func RegisterUser(i IUser) {
	localUser = i
}
