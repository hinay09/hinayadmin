// Package consts 全局常量定义。
package consts

// ctxKey 是未导出的自定义类型, 避免跨包起 context key 碰撞 (遵循 Go 标准 context 包最佳实践)。
type ctxKey int

// Context Key (类型安全, 只能通过 consts.* 常量读写)
const (
	// CtxUserKey 上下文中存储登录用户信息的 key。
	CtxUserKey ctxKey = iota + 1
	// CtxRequestIdKey 请求 ID。
	CtxRequestIdKey
	// CtxJwtTokenKey 请求 JWT 原始 token。
	CtxJwtTokenKey
	// CtxTenantKey 上下文中存储租户信息的 key (*model.TenantInfo, 独立于 LoginUser,
	// job/异步回调可独立构造 —— 见 docs 多租户设计 §2.1)。
	CtxTenantKey
)

// CtxUserKeyName 供兼容层使用的字符串 key名 (仅用于 ghttp.Request.SetCtxVar/GetCtxVar 这种需要可迭代 string 的场景)。
const (
	CtxUserKeyName     = "ctxLoginUser"
	CtxRequestIdName   = "RequestId"
	CtxJwtTokenKeyName = "jwtToken"
	// CtxTenantName 租户上下文的字符串 key 名 (glog ctxKeys 按此名输出租户ID到日志)。
	CtxTenantName = "ctxTenant"
	// CtxAuditUploadName 上传类请求在 ctx 中暂存的文件摘要,
	// OperationLog defer 阶段读取后作为审计 detail (multipart 不读请求体)。
	CtxAuditUploadName = "ctxAuditUpload"
)

// 鉴权相关
const (
	// AuthHeader 鉴权请求头。
	AuthHeader = "Authorization"
	// AuthScheme Bearer 前缀。
	AuthScheme = "Bearer "
	// JWTBlacklistPrefix Redis 中 JWT 黑名单 Key 前缀。
	JWTBlacklistPrefix = "hinay:jwt:black:"
	// LoginFailPrefix Redis 中登录失败计数 Key 前缀。
	LoginFailPrefix = "hinay:login:fail:"
	// LoginFailUserPrefix 账号级登录失败计数 Key 前缀, +租户ID+":"+用户ID
	// (与 IP+账号 维度并行, 防分布式换 IP 与用户名/手机号双入口绕过)。
	LoginFailUserPrefix = "hinay:login:fail:user:"
	// RSAKeyPrefix Redis 中一次性 RSA 私钥 Key 前缀。
	RSAKeyPrefix = "hinay:rsa:priv:"
	// PubKeyLimitPrefix 公钥接口限流计数 Key 前缀。
	PubKeyLimitPrefix = "hinay:rsa:limit:"
)

// 在线会话 (Redis)
const (
	// OnlineSessionKey 在线会话 HASH Key, field=会话ID(token摘要), value=会话详情 JSON。
	OnlineSessionKey = "hinay:online:sessions"
	// OnlineTouchPrefix 心跳节流 Key 前缀, 命中 NX 才真正刷新会话活跃时间。
	OnlineTouchPrefix = "hinay:online:touch:"
	// OnlineTouchIntervalSec 会话活跃时间刷新节流间隔(秒)。
	OnlineTouchIntervalSec = 60
)

// 登录防暴力破解配置。
const (
	// LoginFailMax 统计窗口内允许的最大失败次数, 超过后锁定。
	LoginFailMax = 5
	// LoginFailWindowSec 失败计数统计窗口(秒)。
	LoginFailWindowSec = 900
)

// 登录密码 RSA 加密配置。
const (
	// RSAKeyTTLSec 一次性私钥存活时间(秒), 覆盖取公钥到提交登录的时间窗。
	RSAKeyTTLSec = 120
	// PubKeyMaxPerMin 公钥接口单 IP 每分钟最大请求次数(防密钥生成 DoS)。
	PubKeyMaxPerMin = 20
)

// 找回密码 (短信验证码)。Redis 键均带租户维度 (多租户 §9 缓存键规约)。
const (
	// PwdResetCodePrefix 验证码键前缀, 完整键 +租户ID+":"+用户ID, 值=6位验证码, GETDEL 单次消费。
	PwdResetCodePrefix = "hinay:pwd:reset:"
	// PwdResetCodeTTLSec 验证码有效期(秒)。
	PwdResetCodeTTLSec = 300
	// PwdResetFailPrefix 重置失败计数键前缀, +租户ID+":"+账号 (验证码爆破防护)。
	PwdResetFailPrefix = "hinay:pwd:reset:fail:"
	// PwdResetFailMax 单账号重置失败上限, 超出临时锁定。
	PwdResetFailMax = 5
	// PwdResetGapPrefix 发码间隔锁键前缀, +租户ID+":"+账号。
	PwdResetGapPrefix = "hinay:pwd:reset:gap:"
	// PwdResetGapSec 两次发码最小间隔(秒)。
	PwdResetGapSec = 60
	// PwdResetDailyPrefix 当日发码计数键前缀, +租户ID+":"+账号。
	PwdResetDailyPrefix = "hinay:pwd:reset:daily:"
	// PwdResetDailyMax 单账号每日发码上限。
	PwdResetDailyMax = 10
	// PwdResetSendIpLimitPrefix 发码接口单 IP 限流计数键前缀 (按账号频控换账号即可绕过, IP 维度兜底)。
	PwdResetSendIpLimitPrefix = "hinay:pwd:reset:send:limit:"
	// PwdResetSendIpMaxPerMin 发码接口单 IP 每分钟最大请求次数(短信成本/轰炸防护)。
	PwdResetSendIpMaxPerMin = 5
)

// 图形验证码 (登录/注册公开入口的人机挑战, 开源库 base64Captcha) 配置。
const (
	// CaptchaPrefix Redis 中验证码答案 Key 前缀 (值为答案, GETDEL 一次性消费)。
	CaptchaPrefix = "hinay:captcha:"
	// CaptchaLimitPrefix 验证码图片接口单 IP 限流计数 Key 前缀。
	CaptchaLimitPrefix = "hinay:captcha:limit:"
	// CaptchaTTLSec 验证码存活时间(秒): 获取图片到提交登录/注册的时间窗。
	CaptchaTTLSec = 300
	// CaptchaMaxPerMin 验证码图片接口单 IP 每分钟最大请求次数(防图片渲染 DoS)。
	CaptchaMaxPerMin = 30
)

// TOTP 两步验证配置。
const (
	// TotpTicketPrefix Redis 中两步验证登录票据 Key 前缀 (值为用户ID)。
	TotpTicketPrefix = "hinay:totp:ticket:"
	// TotpTicketFailPrefix Redis 中两步验证票据失败计数 Key 前缀。
	TotpTicketFailPrefix = "hinay:totp:fail:"
	// TotpTicketTTLSec 票据存活时间(秒): 密码通过到提交动态码的时间窗。
	TotpTicketTTLSec = 300
	// TotpTicketFailMax 单票据允许的动态码最大失败次数, 超出后票据作废需重新走密码登录。
	TotpTicketFailMax = 5
	// TotpUserFailPrefix 两步验证账号级失败计数键前缀, +用户ID
	// (票据可反复重签, 仅按票据计数可被无限换票绕过, 须按用户全局累计)。
	TotpUserFailPrefix = "hinay:totp:fail:user:"
	// TotpUserFailMax 两步验证账号级失败上限 (窗口同 LoginFailWindowSec)。
	TotpUserFailMax = 10
	// SecOpFailPrefix 敏感操作 (改密/解绑两步验证等) 按用户失败计数键前缀。
	SecOpFailPrefix = "hinay:sec:opfail:"
	// SecOpFailMax 敏感操作失败上限 (窗口同 LoginFailWindowSec)。
	SecOpFailMax = 5
)

// 定时任务并发策略 (sys_job.concurrent_policy)。
const (
	// JobConcurrentAllow 各实例并行执行 (单实例默认语义, 进程内仍由 gcron AddSingleton 防重叠)。
	JobConcurrentAllow = "allow"
	// JobConcurrentSkip 跨实例互斥: Redis 锁内执行, 未抢到锁的实例跳过本次触发 (多副本部署推荐)。
	JobConcurrentSkip = "skip"
)

// 定时任务分布式锁 (Redis)。
const (
	// JobLockPrefix 分布式锁 Key 前缀, 完整键为 前缀+租户ID+":"+任务ID
	// (多租户 §9 缓存键规约: Redis 键须带租户维度)。
	JobLockPrefix = "hinay:job:lock:"
	// JobLockTTLSec 锁基线 TTL (秒), 执行期间由看门狗按 1/3 周期续期, 结束即释放。
	JobLockTTLSec = 60
)

// 站内消息 Redis 广播 (SSE 跨实例触达)。
const (
	// NotifyBusPattern 广播频道模式, 实际频道为 前缀+租户ID (多租户 §9: 频道带租户维度)。
	NotifyBusPattern = "hinay:notify:bus:*"
	// NotifyBusPrefix 广播频道前缀 (拼租户ID)。
	NotifyBusPrefix = "hinay:notify:bus:"
)

// 通用状态
const (
	StatusEnabled  = 1 // 启用
	StatusDisabled = 0 // 禁用
)

// 登录日志结果
const (
	LoginLogStatusSuccess = 1 // 登录成功
	LoginLogStatusFail    = 0 // 登录失败
)

// 任务执行日志结果
const (
	JobLogStatusSuccess = 1 // 执行成功
	JobLogStatusFail    = 0 // 执行失败
)

// 数据范围 (sys_role.data_scope, 组织架构数据权限)
const (
	DataScopeAll     = 1 // 全部数据
	DataScopeCustom  = 2 // 自定义组织 (sys_role_org)
	DataScopeDept    = 3 // 本部门
	DataScopeDeptSub = 4 // 本部门及以下
	DataScopeSelf    = 5 // 仅本人
)

// 菜单类型
const (
	MenuTypeDir    = 1 // 目录
	MenuTypeMenu   = 2 // 菜单
	MenuTypeButton = 3 // 按钮
)

// 多租户相关内置菜单 ID (代码常量恒授/平台专属判定, 不依赖种子):
// 基础菜单 30 仪表盘 / 40 个人中心 对任何租户恒授; 9300 租户管理 / 9360 租户套餐为平台专属。
const (
	MenuDashboard     uint64 = 30
	MenuProfile       uint64 = 40
	MenuTenantManage  uint64 = 9300
	MenuTenantPackage uint64 = 9360
)

// 内置角色ID: 超级管理员角色固定为 1 (种子数据/删除保护/权限配置豁免均按此ID判定,
// 角色code仅为展示标识, 不参与权限匹配); 普通用户角色固定为 2, 自助注册默认绑定;
// 租户管理员模板角色固定为 3 (各租户创建时按域克隆, code=tenant_admin)。
const (
	RoleAdminId       uint64 = 1
	RoleCommonId      uint64 = 2
	RoleTenantAdminId uint64 = 3
)

// 多租户 (docs/multi-tenant.md):
// 平台租户固定 id=1; 租户管理员角色 code; 基础菜单 (30 仪表盘/40 个人中心) 恒授不依赖授权集。
const (
	TenantPlatformId    uint64 = 1
	TenantPlatformCode         = "platform"
	RoleTenantAdminCode        = "tenant_admin"
)

// 租户相关请求头: 平台超管代运维切换 (仅 platform:admin 可携带, 非平台超管携带被忽略并告警审计)
// 与登录页租户标识 (子域名方案由前端从 hostname 提取后塞头)。
const (
	HeaderTenantId   = "X-Tenant-Id"
	HeaderTenantCode = "X-Tenant-Code"
)

// 公开租户信息接口 (/auth/tenant/info) 单 IP 每分钟限流 (防租户码枚举, 复用 Redis 计数模式)。
const (
	TenantInfoLimitPrefix = "hinay:tenant:info:limit:"
	TenantInfoMaxPerMin   = 10
)
