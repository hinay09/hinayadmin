// ================================================================================
// Code generated and maintained by GoFrame CLI tool. DO NOT EDIT.
// You can delete these comments if you wish manually maintain this interface file.
// ================================================================================

package service

import (
	"context"

	v1 "hinay.cn/admin/api/auth/v1"
)

type (
	IAuth interface {
		// PublicKey 生成一次性登录加密公钥。
		// 每次调用生成全新 RSA 密钥对, 私钥存 Redis 并设置 TTL, 用后即毁;
		// 按 IP 限流防止匿名端点被刷导致密钥生成 DoS。
		PublicKey(ctx context.Context, req *v1.PublicKeyReq) (res *v1.PublicKeyRes, err error)
		// Login 账号密码登录 (账号支持用户名或手机号)。
		// 密码为前端用一次性公钥加密的 RSA 密文, 服务端解密后再走 bcrypt 校验。
		// 带 IP+账号 双维度失败计数防暴力破解: 窗口内失败超过 consts.LoginFailMax 次后临时锁定。
		Login(ctx context.Context, req *v1.LoginReq) (res *v1.LoginRes, err error)
		// TotpLogin 两步验证登录第二步: 携带第一步签发的票据与 TOTP 动态码换取 token。
		// 票据 TTL 见 consts.TotpTicketTTLSec; 单票据动态码失败超过 consts.TotpTicketFailMax 次
		// 即作废票据 (需重新走密码登录), 防止对 6 位码空间在线爆破。
		TotpLogin(ctx context.Context, req *v1.TotpLoginReq) (res *v1.TotpLoginRes, err error)
		// Refresh 使用当前有效 token 续签新 token, 旧 token 加入黑名单。
		Refresh(ctx context.Context, req *v1.RefreshReq) (res *v1.RefreshRes, err error)
		// Logout 写入 Redis 黑名单。
		Logout(ctx context.Context, req *v1.LogoutReq) (res *v1.LogoutRes, err error)
		// UserInfo 当前登录用户信息。
		UserInfo(ctx context.Context, req *v1.UserInfoReq) (res *v1.UserInfoRes, err error)
		// Profile 个人中心-获取详情。
		Profile(ctx context.Context, req *v1.ProfileReq) (res *v1.ProfileRes, err error)
		// UpdateProfile 修改当前用户基础信息 (昵称/头像/邮箱/手机/省市区)。
		UpdateProfile(ctx context.Context, req *v1.UpdateProfileReq) (res *v1.UpdateProfileRes, err error)
		// ChangePassword 修改当前用户密码 (原密码校验 + bcrypt 重新生成)。
		// 演示环境 (demo.enable=true) 下全局禁止。
		ChangePassword(ctx context.Context, req *v1.ChangePasswordReq) (res *v1.ChangePasswordRes, err error)
		// UploadAvatar 上传并更新当前用户头像。
		// 经 storage 抽象写入: 本地存储仍落 resource/upload/avatar (URL 格式与存量数据
		// 一致); S3 存储写对象存储 avatar/ 前缀, 库中存持久引用 (s3://bucket/key),
		// 出参与 userinfo/login 出口统一改写为可渲染的预签名地址。
		//
		// [已知挂起问题] S3 私有桶模式下预签名 URL 受 file.storage.presign_expire 限制
		// (默认 60 分钟): SPA 缓存的 userinfo 头像地址过期后裂图; 同根因, FormRender
		// (审批表单) 把上传返回的 url 持久化进业务 JSON, 历史单据的图片/附件链接会
		// 整体失效且刷新不可恢复。本地存储 (当前默认) 不受影响, 切换 S3 前须先解决。
		// 候选解法二选一:
		//
		//	a) 新增 /view/avatar 与 /view/file 稳定代理路由 (Storage 接口补 Open 流式
		//	   读, key 格式白名单 + 非图片强制下载, 安全水位与 /upload 公开一致);
		//	b) 对象存储 avatar/ 等前缀设公开读 + 新增 file.storage.public_base 配置,
		//	   ViewURL 改拼稳定公共 URL (注意: 只把桶设公开而不加 public_base, 出口
		//	   仍走预签名, 过期问题不会消失)。
		UploadAvatar(ctx context.Context, req *v1.UploadAvatarReq) (res *v1.UploadAvatarRes, err error)
		// MenuTree 当前用户可见菜单树 (排除按钮类型)。
		MenuTree(ctx context.Context, req *v1.MenuTreeReq) (res *v1.MenuTreeRes, err error)
		// Captcha 生成图形验证码 (公开接口)。
		// 按 IP 限流防止匿名端点被刷导致图片渲染 DoS (与公钥接口同模式)。
		Captcha(ctx context.Context, _ *v1.CaptchaReq) (res *v1.CaptchaRes, err error)
		// ForgotSendCode 发送找回密码短信验证码。
		// 防护分层: 单 IP 限流 (兜底, 防换账号轰炸) → 图形验证码 (与登录/注册同款, 挡脚本)
		// → 租户解析 → 单账号频控; 响应恒回空 maskedPhone, 不区分账号状态 (防枚举)。
		ForgotSendCode(ctx context.Context, req *v1.ForgotSendCodeReq) (res *v1.ForgotSendCodeRes, err error)
		// ForgotReset 校验验证码并重置密码。
		ForgotReset(ctx context.Context, req *v1.ForgotResetReq) (res *v1.ForgotResetRes, err error)
		// RegisterStatus 查询注册开关 (公开接口, 登录页据此决定是否展示注册入口;
		// multiTenant 字段随此公开口下发, 登录/注册页据此渲染租户码输入框 —— §9 前端感知)。
		RegisterStatus(ctx context.Context, _ *v1.RegisterStatusReq) (res *v1.RegisterStatusRes, err error)
		// Register 自助注册: 开关校验 -> RSA 解密 -> 密码策略 -> 建用户 -> 绑定内置普通角色。
		// 注册的密码由用户本人设定, 不置强制改密标志 (区别于管理员代建账号)。
		Register(ctx context.Context, req *v1.RegisterReq) (res *v1.RegisterRes, err error)
		// TenantInfo 公开租户信息 (仅显示名; 按 IP 限流防租户码枚举)。
		TenantInfo(ctx context.Context, req *v1.TenantInfoReq) (res *v1.TenantInfoRes, err error)
	}
)

var (
	localAuth IAuth
)

func Auth() IAuth {
	if localAuth == nil {
		panic("implement not found for interface IAuth, forgot register?")
	}
	return localAuth
}

func RegisterAuth(i IAuth) {
	localAuth = i
}
