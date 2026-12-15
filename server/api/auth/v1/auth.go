// Package v1 鉴权相关接口定义。
package v1

import (
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"

	"hinay.cn/admin/internal/model"
)

// PublicKeyReq 获取一次性登录加密公钥。
type PublicKeyReq struct {
	g.Meta `path:"/auth/public-key" tags:"Auth" method:"get" summary:"获取登录加密公钥"`
}

// PublicKeyRes 公钥响应。
type PublicKeyRes struct {
	KeyId     string `json:"keyId"     dc:"密钥标识, 登录时随密文一并提交"`
	PublicKey string `json:"publicKey" dc:"RSA 公钥(PEM), 用于加密登录密码"`
}

// CaptchaReq 获取图形验证码 (公开接口)。
type CaptchaReq struct {
	g.Meta `path:"/auth/captcha" tags:"Auth" method:"get" summary:"获取图形验证码"`
}

// CaptchaRes 图形验证码响应。
// 全局配置 sys.captcha_enable 关闭时仅返回 captchaEnabled=false, 不渲染图片;
// 登录页/注册页据此决定是否展示验证码输入框 (一次调用同时完成开关探测与取图)。
type CaptchaRes struct {
	CaptchaEnabled bool   `json:"captchaEnabled" dc:"验证码开关(sys.captcha_enable)"`
	CaptchaId      string `json:"captchaId"      dc:"验证码标识, 提交登录/注册时随答案一并提交"`
	Image          string `json:"image"          dc:"验证码图片(data:image/png;base64)"`
}

// LoginReq 登录请求。
// 账号支持用户名或手机号: 用户名(唯一键)优先匹配, 未命中且为大陆手机号
// 格式时按手机号匹配 (手机号对应多个账号时拒绝, 详见 logic/auth)。
// 密码须先用 PublicKey 接口返回的公钥加密(RSA PKCS#1 v1.5, base64),
// 每个密钥对仅可使用一次, 过期或已使用需重新获取。
// 验证码: sys.captcha_enable 开启时 captchaId/captchaCode 必填且须正确
// (验证码答案一次性消费, 校验失败须重新取图)。
type LoginReq struct {
	g.Meta      `path:"/auth/login" tags:"Auth" method:"post" summary:"登录"`
	Username    string `v:"required#请输入账号" json:"username" dc:"账号(用户名或手机号)"`
	Password    string `v:"required#请输入密码" json:"password" dc:"RSA 加密后的密码密文(base64)"`
	KeyId       string `v:"required#缺少加密密钥标识" json:"keyId" dc:"公钥标识"`
	CaptchaId   string `json:"captchaId"   dc:"验证码标识(开启 sys.captcha_enable 时必填)"`
	CaptchaCode string `json:"captchaCode" dc:"验证码答案(开启 sys.captcha_enable 时必填)"`
	// TenantCode 租户标识 (多租户开启时的登录入口识别, docs/multi-tenant.md §4.3):
	// 解析优先级 请求体 > X-Tenant-Code 头 > 默认平台租户; 关闭态忽略。
	TenantCode string `json:"tenantCode" dc:"租户标识(可选, 多租户开启时生效)"`
}

// LoginRes 登录响应。
// 两步验证为用户可选项: 未开启的用户直接返回 token, 行为与无此功能时完全一致,
// need2fa/ticket 为附加字段 (恒为 false/""), 对旧客户端向后兼容。
// 用户已开启两步验证时, 第一步仅返回 need2fa=true 与一次性 ticket,
// token/userInfo 为空, 前端应转入动态码输入步骤并调用 /auth/login/totp。
type LoginRes struct {
	Need2fa  bool             `json:"need2fa"  dc:"是否需要两步验证"`
	Ticket   string           `json:"ticket"   dc:"两步验证登录票据(need2fa=true 时返回)"`
	Token    string           `json:"token"    dc:"JWT token"`
	ExpireAt int64            `json:"expireAt" dc:"过期时间戳(秒)"`
	UserInfo *model.LoginUser `json:"userInfo" dc:"用户信息"`
}

// RegisterReq 用户注册请求 (受全局配置 sys.allow_register 开关控制)。
// 密码与登录一致: 须先用 PublicKey 接口返回的公钥加密(RSA PKCS#1 v1.5, base64)后提交。
// 注册成功不自动登录, 前端引导用户走正常登录流程 (含两步验证)。
// 验证码: sys.captcha_enable 开启时 captchaId/captchaCode 必填且须正确。
type RegisterReq struct {
	g.Meta      `path:"/auth/register" tags:"Auth" method:"post" summary:"用户注册"`
	Username    string `v:"required|length:2,32#请输入账号|用户名长度 2-32 个字符" json:"username" dc:"账号"`
	Password    string `v:"required#请输入密码" json:"password" dc:"RSA 加密后的密码密文(base64)"`
	KeyId       string `v:"required#缺少加密密钥标识" json:"keyId"   dc:"公钥标识"`
	Nickname    string `v:"length:0,32#昵称最长 32 个字符" json:"nickname" dc:"昵称, 空则默认取账号"`
	CaptchaId   string `json:"captchaId"   dc:"验证码标识(开启 sys.captcha_enable 时必填)"`
	CaptchaCode string `json:"captchaCode" dc:"验证码答案(开启 sys.captcha_enable 时必填)"`
	// TenantCode 注册目标租户 (受 sys.allow_register 的租户覆盖值控制, docs/multi-tenant.md §4.3)。
	TenantCode string `json:"tenantCode" dc:"租户标识(可选, 多租户开启时生效)"`
}

// RegisterRes 注册响应。
type RegisterRes struct{}

// RegisterStatusReq 查询注册开关状态 (公开接口, 登录页据此决定是否展示注册入口)。
type RegisterStatusReq struct {
	g.Meta `path:"/auth/register/status" tags:"Auth" method:"get" summary:"查询注册开关"`
}

// RegisterStatusRes 注册开关响应。
type RegisterStatusRes struct {
	AllowRegister bool `json:"allowRegister" dc:"是否开放注册"`
	// MultiTenant 多租户开关状态 (config.yaml multiTenant.enable, 经此公开口下发,
	// 登录/注册页据此决定是否渲染租户码输入框 —— docs/multi-tenant.md §9 前端感知)。
	MultiTenant bool `json:"multiTenant" dc:"多租户是否启用"`
}

// TenantInfoReq 公开租户信息 (登录页租户名提示条, docs/multi-tenant.md §4.3)。
// 仅返回租户显示名与启用状态, 不泄露联系人/套餐/规模; 按 IP 限流防租户码枚举。
type TenantInfoReq struct {
	g.Meta `path:"/auth/tenant/info" tags:"Auth" method:"get" summary:"查询租户信息(公开,仅显示名)"`
	Code   string `json:"code" in:"query" dc:"租户标识(空=仅返回开关状态)"`
}

// TenantInfoRes 租户信息响应。
type TenantInfoRes struct {
	MultiTenant bool   `json:"multiTenant" dc:"多租户是否启用"`
	Name        string `json:"name"        dc:"租户显示名(标识无效时为空)"`
	Found       bool   `json:"found"       dc:"租户标识是否存在"`
	Enabled     bool   `json:"enabled"     dc:"租户是否启用(存在且启用才可登录)"`
}

// TotpLoginReq 两步验证登录第二步: 携带第一步返回的票据与 TOTP 动态码换取 token。
type TotpLoginReq struct {
	g.Meta `path:"/auth/login/totp" tags:"Auth" method:"post" summary:"两步验证登录"`
	Ticket string `v:"required#缺少两步验证票据" json:"ticket" dc:"密码登录第一步返回的票据"`
	Code   string `v:"required#请输入动态验证码"   json:"code"   dc:"6位 TOTP 动态验证码"`
}

// TotpLoginRes 两步验证登录响应, 结构与普通登录一致。
type TotpLoginRes struct {
	Token    string           `json:"token"    dc:"JWT token"`
	ExpireAt int64            `json:"expireAt" dc:"过期时间戳(秒)"`
	UserInfo *model.LoginUser `json:"userInfo" dc:"用户信息"`
}

// TotpSetupReq 生成/重置当前用户的 TOTP 绑定密钥 (未验证状态, 需再调 enable 完成绑定)。
type TotpSetupReq struct {
	g.Meta `path:"/auth/totp/setup" tags:"Auth" method:"get" summary:"生成两步验证密钥"`
}

// TotpSetupRes 绑定密钥响应。
type TotpSetupRes struct {
	Secret  string `json:"secret"  dc:"Base32 密钥(手动输入绑定用)"`
	Otpauth string `json:"otpauth" dc:"otpauth:// URI, 前端渲染二维码供验证器 App 扫码"`
}

// TotpEnableReq 确认绑定: 校验动态码, 通过后两步验证正式生效。
type TotpEnableReq struct {
	g.Meta `path:"/auth/totp/enable" tags:"Auth" method:"put" summary:"绑定两步验证"`
	Code   string `v:"required#请输入动态验证码" json:"code" dc:"6位 TOTP 动态验证码"`
}

// TotpEnableRes 绑定响应。
type TotpEnableRes struct{}

// TotpDisableReq 解绑两步验证, 须提供当前有效的动态码防止误操作/恶意解绑。
type TotpDisableReq struct {
	g.Meta `path:"/auth/totp/disable" tags:"Auth" method:"put" summary:"解绑两步验证"`
	Code   string `v:"required#请输入动态验证码" json:"code" dc:"6位 TOTP 动态验证码"`
}

// TotpDisableRes 解绑响应。
type TotpDisableRes struct{}

// RefreshReq 刷新 Token 请求 (要求当前 token 有效)。
type RefreshReq struct {
	g.Meta `path:"/auth/refresh" tags:"Auth" method:"post" summary:"刷新Token"`
}

// RefreshRes 刷新 Token 响应。
type RefreshRes struct {
	Token    string `json:"token"    dc:"新的 JWT token"`
	ExpireAt int64  `json:"expireAt" dc:"过期时间戳(秒)"`
}

// LogoutReq 登出。
type LogoutReq struct {
	g.Meta `path:"/auth/logout" tags:"Auth" method:"post" summary:"登出"`
}

// LogoutRes 登出响应。
type LogoutRes struct{}

// UserInfoReq 获取当前登录用户信息。
type UserInfoReq struct {
	g.Meta `path:"/auth/userInfo" tags:"Auth" method:"get" summary:"当前用户信息"`
}

// UserInfoRes 当前登录用户信息。
type UserInfoRes struct {
	*model.LoginUser
}

// MenuTreeReq 当前用户菜单树。
type MenuTreeReq struct {
	g.Meta `path:"/auth/menus" tags:"Auth" method:"get" summary:"当前用户菜单"`
}

// MenuTreeRes 菜单树响应。
type MenuTreeRes struct {
	Menus       []*model.MenuTree `json:"menus"       dc:"菜单树"`
	Permissions []string          `json:"permissions" dc:"权限标识列表"`
}

// ProfileReq 个人中心-获取详情。
type ProfileReq struct {
	g.Meta `path:"/auth/profile" tags:"Auth" method:"get" summary:"个人中心详情"`
}

// ProfileRes 个人中心详情。
type ProfileRes struct {
	*model.LoginUser
}

// UpdateProfileReq 修改个人基础信息。
// 手机号变更需同时提交当前密码 (Password) 二次确认 —— 找回密码流程完全信任
// sys_user.phone, 无验证改号会让"持有会话 token"升级为"重置口令接管账号"。
type UpdateProfileReq struct {
	g.Meta   `path:"/auth/profile" tags:"Auth" method:"put" summary:"修改个人资料"`
	Nickname string `json:"nickname" v:"required#请输入昵称"`
	Avatar   string `json:"avatar"`
	Email    string `json:"email"    v:"email#邮箱格式不正确"`
	Phone    string `json:"phone"    v:"phone#手机号格式不正确"`
	Password string `json:"password" dc:"当前密码 (仅变更手机号时必填)"`
	Province string `json:"province" v:"max-length:64#省份长度不能超过64个字符"`
	City     string `json:"city"     v:"max-length:64#城市长度不能超过64个字符"`
	District string `json:"district" v:"max-length:64#区县长度不能超过64个字符"`
}

// UpdateProfileRes 修改个人资料响应。
type UpdateProfileRes struct{}

// ChangePasswordReq 修改密码。
type ChangePasswordReq struct {
	g.Meta      `path:"/auth/password" tags:"Auth" method:"put" summary:"修改密码"`
	OldPassword string `json:"oldPassword" v:"required#请输入原密码"`
	NewPassword string `json:"newPassword" v:"required|length:6,32#请输入新密码|密码长度 6-32"`
}

// ChangePasswordRes 修改密码响应。
type ChangePasswordRes struct{}

// UploadAvatarReq 上传头像请求。
type UploadAvatarReq struct {
	g.Meta `path:"/auth/avatar" tags:"Auth" method:"post" summary:"上传头像"`
	File   *ghttp.UploadFile `json:"file" v:"required#请选择头像文件"`
}

// UploadAvatarRes 上传头像响应。
type UploadAvatarRes struct {
	Url string `json:"url" dc:"头像访问路径"`
}

// ForgotSendCodeReq 找回密码第一步: 发送短信验证码 (公开接口)。
// 验证码: sys.captcha_enable 开启时 captchaId/captchaCode 必填且须正确 (与登录/注册同款,
// 置于租户解析之前, 防止脚本化短信轰炸与租户码探测; 答案一次性消费, 失败须重新取图)。
type ForgotSendCodeReq struct {
	g.Meta `path:"/auth/password/forgot/send-code" tags:"Auth" method:"post" summary:"找回密码-发送短信验证码"`
	// Account 登录账号 (用户名或手机号, 与登录同口径: 用户名优先, 手机号一号多户会被拒)。
	Account     string `json:"account" v:"required#请输入账号" dc:"用户名或手机号"`
	CaptchaId   string `json:"captchaId"   dc:"验证码标识(开启 sys.captcha_enable 时必填)"`
	CaptchaCode string `json:"captchaCode" dc:"验证码答案(开启 sys.captcha_enable 时必填)"`
	TenantCode  string `json:"tenantCode" dc:"租户标识(可选, 多租户开启时生效)"`
}

// ForgotSendCodeRes 发码响应。
// 防枚举: MaskedPhone 恒为空串 —— 不区分"账号不存在/未绑定手机/正常发送",
// 前端统一提示"若账号存在且已绑定手机号, 验证码已发送"。
type ForgotSendCodeRes struct {
	MaskedPhone string `json:"maskedPhone" dc:"恒为空串(防枚举, 不回显手机号信息)"`
}

// ForgotResetReq 找回密码第二步: 验证码 + 新密码重置 (公开接口)。
// Password 为前端用 /auth/public-key 一次性公钥加密的 RSA 密文 (与登录同款)。
type ForgotResetReq struct {
	g.Meta     `path:"/auth/password/forgot/reset" tags:"Auth" method:"post" summary:"找回密码-重置密码"`
	Account    string `json:"account" v:"required#请输入账号" dc:"用户名或手机号"`
	Code       string `json:"code"    v:"required#请输入验证码" dc:"短信验证码"`
	KeyId      string `json:"keyId"   v:"required#缺少加密密钥标识" dc:"一次性公钥 keyId"`
	Password   string `json:"password" v:"required#请输入新密码" dc:"新密码(RSA 密文)"`
	TenantCode string `json:"tenantCode" dc:"租户标识(可选, 多租户开启时生效)"`
}

// ForgotResetRes 重置响应。
type ForgotResetRes struct{}
