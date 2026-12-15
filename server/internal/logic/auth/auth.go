// Package auth 登录/登出/当前用户与菜单。
package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gtime"
	"hinay.cn/admin/internal/dao"

	v1 "hinay.cn/admin/api/auth/v1"
	"hinay.cn/admin/internal/consts"
	"hinay.cn/admin/internal/logic/casbinx"
	"hinay.cn/admin/internal/model"
	"hinay.cn/admin/internal/pwdpolicy"
	"hinay.cn/admin/internal/service"
	"hinay.cn/admin/internal/storage"
	"hinay.cn/admin/utility/contextx"
	"hinay.cn/admin/utility/demox"
	"hinay.cn/admin/utility/jwtx"
	"hinay.cn/admin/utility/mimeutil"
	"hinay.cn/admin/utility/password"
	"hinay.cn/admin/utility/rsax"
	"hinay.cn/admin/utility/tenantx"
	"hinay.cn/admin/utility/xerror"
)

type sAuth struct{}

func init() {
	service.RegisterAuth(NewAuth())
}

func NewAuth() *sAuth {
	return &sAuth{}
}

// dedupUint64 对 uint64 切片去重并保持顺序。
func dedupUint64(in []uint64) []uint64 {
	seen := make(map[uint64]struct{}, len(in))
	out := make([]uint64, 0, len(in))
	for _, v := range in {
		if _, ok := seen[v]; !ok {
			seen[v] = struct{}{}
			out = append(out, v)
		}
	}
	return out
}

// decryptPassword 用一次性私钥解密登录密码密文。
// GETDEL 为 Redis 原子命令(6.2+): 取值即删除, 同一 keyId 无法被并发/重复使用。
func decryptPassword(ctx context.Context, keyId, cipher string) (string, error) {
	priv, err := g.Redis().GroupString().GetDel(ctx, consts.RSAKeyPrefix+keyId)
	if err != nil {
		return "", xerror.Wrap(xerror.CodeBusinessError, err, "读取加密密钥失败")
	}
	if priv == nil || priv.IsNil() || priv.IsEmpty() {
		return "", xerror.New(xerror.CodeRsaKeyInvalid)
	}
	plain, derr := rsax.Decrypt(priv.String(), cipher)
	if derr != nil {
		return "", xerror.New(xerror.CodeRsaKeyInvalid)
	}
	return plain, nil
}

// PublicKey 生成一次性登录加密公钥。
// 每次调用生成全新 RSA 密钥对, 私钥存 Redis 并设置 TTL, 用后即毁;
// 按 IP 限流防止匿名端点被刷导致密钥生成 DoS。
func (s *sAuth) PublicKey(ctx context.Context, req *v1.PublicKeyReq) (res *v1.PublicKeyRes, err error) {
	// 单 IP 每分钟限流
	limitKey := consts.PubKeyLimitPrefix + clientIp(ctx)
	if n, lerr := g.Redis().GroupString().Incr(ctx, limitKey); lerr == nil {
		if n == 1 {
			_, _ = g.Redis().GroupGeneric().Expire(ctx, limitKey, 60)
		} else if n > consts.PubKeyMaxPerMin {
			return nil, xerror.New(xerror.CodeBusinessError, "请求过于频繁, 请稍后再试")
		}
	}

	kp, err := rsax.Generate()
	if err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err, "生成加密密钥失败")
	}
	if err = g.Redis().GroupString().SetEX(ctx, consts.RSAKeyPrefix+kp.KeyId, kp.PrivatePem, consts.RSAKeyTTLSec); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err, "保存加密密钥失败")
	}
	return &v1.PublicKeyRes{KeyId: kp.KeyId, PublicKey: kp.PublicPem}, nil
}

// mobilePattern 大陆手机号格式, 作为登录账号按手机号匹配的前置判断:
// 仅当输入完整匹配手机号格式才走 phone 列查询, 避免任意字符串都扫手机号。
var mobilePattern = regexp.MustCompile(`^1[3-9]\d{9}$`)

// findLoginUser 按登录账号装载用户: 用户名优先 (uk_tenant_username 租户内唯一,
// 查询经注入器按登录租户收口 —— 关闭态恒限定平台租户, 跨租户同名不会错取),
// 未命中且输入为大陆手机号格式时再按手机号匹配。
// phone 列无唯一约束 (用户管理不强制手机号唯一), 同一手机号对应多个
// 账号时无法确定登录对象, 返回业务错误引导改用用户名登录。
// 未匹配到任何用户时返回 (nil, nil), 由调用方走防用户名枚举的等时分支。
func findLoginUser(ctx context.Context, account string) (*model.SysUser, error) {
	var u *model.SysUser
	if err := dao.SysUser.Ctx(ctx).
		Where("username", account).
		Where("deleted_at IS NULL").
		Ctx(ctx).Scan(&u); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err, "查询用户失败")
	}
	if u != nil {
		return u, nil
	}
	if !mobilePattern.MatchString(account) {
		return nil, nil
	}
	var rows []*model.SysUser
	if err := dao.SysUser.Ctx(ctx).
		Where("phone", account).
		Where("deleted_at IS NULL").
		Order("id ASC").
		Ctx(ctx).Scan(&rows); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err, "查询用户失败")
	}
	switch len(rows) {
	case 0:
		return nil, nil
	case 1:
		return rows[0], nil
	default:
		return nil, xerror.New(xerror.CodeBusinessError, "该手机号对应多个账号, 请使用用户名登录")
	}
}

// Login 账号密码登录 (账号支持用户名或手机号)。
// 密码为前端用一次性公钥加密的 RSA 密文, 服务端解密后再走 bcrypt 校验。
// 带 IP+账号 双维度失败计数防暴力破解: 窗口内失败超过 consts.LoginFailMax 次后临时锁定。
func (s *sAuth) Login(ctx context.Context, req *v1.LoginReq) (res *v1.LoginRes, err error) {
	failKey := consts.LoginFailPrefix + clientIp(ctx) + ":" + accountDim(req.Username)
	ip, ua := clientIp(ctx), requestUserAgent(ctx)
	// 锁定检查: 窗口内失败次数已达上限
	if n, rerr := g.Redis().GroupString().Get(ctx, failKey); rerr == nil && n != nil && !n.IsNil() && n.Int64() >= consts.LoginFailMax {
		service.LoginLog().Record(ctx, model.LoginLogEntry{
			TenantId: consts.TenantPlatformId,
			Username: req.Username, Status: consts.LoginLogStatusFail,
			Message: "失败次数过多, 临时锁定", Ip: ip, UserAgent: ua,
		})
		return nil, xerror.New(xerror.CodeBusinessError, "失败次数过多, 请 15 分钟后再试")
	}

	// 解密密码(一次性私钥), 解密失败不计入密码错误次数 (协议层错误, 非登录尝试, 不记录)
	// 图形验证码校验 (sys.captcha_enable 开启时): 置于解密/bcrypt 等昂贵操作之前,
	// 机器人请求在此即被拦下; 验证码错误不计入登录失败计数 —— 该计数面向"真人多次试错",
	// 被脚本刷错验证码不应把真实用户锁在门外 (审计仍由 OperationLog 中间件记录)。
	if captchaEnabled(ctx) && !verifyCaptcha(req.CaptchaId, req.CaptchaCode) {
		return nil, xerror.New(xerror.CodeCaptchaInvalid)
	}

	// 租户识别 (docs/multi-tenant.md §4.3): 请求体 > X-Tenant-Code 头 > 默认平台租户;
	// 三态错误 (码无效/禁用/到期) 在登录入口即拦截, 不静默失败;
	// 无效租户码的失败日志归属平台租户 1, detail 记尝试的 code 供爆破排查聚合。
	tenant, terr := ResolveTenantForLogin(ctx, req.TenantCode)
	if terr != nil {
		service.LoginLog().Record(ctx, model.LoginLogEntry{
			TenantId: consts.TenantPlatformId, Username: req.Username, Status: consts.LoginLogStatusFail,
			Message: "登录入口拦截: " + terr.Error() + " (code: " + strings.TrimSpace(req.TenantCode) + ")",
			Ip:      ip, UserAgent: ua,
		})
		return nil, terr
	}
	ctx = ScopedTenantCtx(ctx, tenant)

	plainPassword, derr := decryptPassword(ctx, req.KeyId, req.Password)
	if derr != nil {
		return nil, derr
	}
	if len(plainPassword) < 6 || len(plainPassword) > 32 {
		return nil, xerror.New(xerror.CodeParamInvalid, "密码长度 6-32")
	}

	// 账号匹配: 用户名优先, 其次手机号 (匹配规则与一号多户的处理见 findLoginUser)
	u, uerr := findLoginUser(ctx, req.Username)
	if uerr != nil {
		// 一号多户等账号歧义: 密码尚未校验, 不计入失败锁定, 仅记登录日志
		service.LoginLog().Record(ctx, model.LoginLogEntry{
			TenantId: tenant.Id,
			Username: req.Username, Status: consts.LoginLogStatusFail,
			Message: "账号无法唯一匹配", Ip: ip, UserAgent: ua,
		})
		return nil, uerr
	}
	if u == nil {
		// 与"密码错误"走相同 bcrypt 计算与错误码, 抹平时间差与提示差异, 防用户名枚举
		password.Verify(dummyBcryptHash, plainPassword)
		recordLoginFailure(ctx, failKey)
		service.LoginLog().Record(ctx, model.LoginLogEntry{
			TenantId: tenant.Id,
			Username: req.Username, Status: consts.LoginLogStatusFail,
			Message: "用户不存在", Ip: ip, UserAgent: ua,
		})
		return nil, xerror.New(xerror.CodePasswordWrong)
	}
	// 账号级锁定检查 (解析出账号后): 命中即拒绝, 与 IP+账号 维度并行生效
	if n, rerr := g.Redis().GroupString().Get(ctx, loginUserFailKey(tenant.Id, u.Id)); rerr == nil && n != nil && !n.IsNil() && n.Int64() >= consts.LoginFailMax {
		service.LoginLog().Record(ctx, model.LoginLogEntry{
			TenantId: tenant.Id,
			UserId:   u.Id, Username: u.Username, Status: consts.LoginLogStatusFail,
			Message: "账号级失败次数过多, 临时锁定", Ip: ip, UserAgent: ua,
		})
		return nil, xerror.New(xerror.CodeBusinessError, "失败次数过多, 请 15 分钟后再试")
	}

	pwdOK := password.Verify(u.Password, plainPassword)
	if !pwdOK {
		// 密码错误 (含禁用账号): 统一错误码与 bcrypt 耗时, 防账号枚举
		recordLoginFailure(ctx, failKey)
		// 账号级失败计数 (与 IP+账号 维度并行): 防分布式换 IP / 用户名与手机号
		// 双入口绕过单键锁定, 同一账号全局共享失败额度
		recordLoginFailure(ctx, loginUserFailKey(tenant.Id, u.Id))
		service.LoginLog().Record(ctx, model.LoginLogEntry{
			TenantId: tenant.Id,
			UserId:   u.Id, Username: u.Username, Status: consts.LoginLogStatusFail,
			Message: "密码错误", Ip: ip, UserAgent: ua,
		})
		return nil, xerror.New(xerror.CodePasswordWrong)
	}
	if u.Status != consts.StatusEnabled {
		// 密码正确但账号已禁用: 通过 bcrypt 校验后才返回区分错误码
		service.LoginLog().Record(ctx, model.LoginLogEntry{
			TenantId: tenant.Id,
			UserId:   u.Id, Username: u.Username, Status: consts.LoginLogStatusFail,
			Message: "账号已禁用", Ip: ip, UserAgent: ua,
		})
		return nil, xerror.New(xerror.CodeUserDisabled)
	}

	// 登录成功, 清除失败计数
	_, _ = g.Redis().GroupGeneric().Del(ctx, failKey, loginUserFailKey(tenant.Id, u.Id))

	// 两步验证: 密码通过后不直接签发 token, 而是签发一次性票据,
	// 前端转入动态码输入步骤, 由 TotpLogin 完成第二步。
	if service.TwoFactor().Enabled(ctx, u.Id) {
		ticket, terr := newTotpTicket()
		if terr != nil {
			return nil, xerror.Wrap(xerror.CodeBusinessError, terr, "签发两步验证票据失败")
		}
		if serr := g.Redis().GroupString().SetEX(ctx, consts.TotpTicketPrefix+ticket, u.Id, consts.TotpTicketTTLSec); serr != nil {
			return nil, xerror.Wrap(xerror.CodeBusinessError, serr, "保存两步验证票据失败")
		}
		service.LoginLog().Record(ctx, model.LoginLogEntry{
			TenantId: tenant.Id,
			UserId:   u.Id, Username: u.Username, Status: consts.LoginLogStatusSuccess,
			Message: "密码通过, 等待两步验证", Ip: ip, UserAgent: ua,
		})
		return &v1.LoginRes{Need2fa: true, Ticket: ticket}, nil
	}

	return s.completeLogin(ctx, u, ip, ua, false)
}

// newTotpTicket 生成不可预测的两步验证票据 (256bit 随机数的 hex)。
func newTotpTicket() (string, error) {
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// TotpLogin 两步验证登录第二步: 携带第一步签发的票据与 TOTP 动态码换取 token。
// 票据 TTL 见 consts.TotpTicketTTLSec; 单票据动态码失败超过 consts.TotpTicketFailMax 次
// 即作废票据 (需重新走密码登录), 且按用户全局累计失败 (consts.TotpUserFailMax),
// 防反复重签票据在线爆破 6 位码空间。票据用 GETDEL 原子消费, 失败未达上限时
// 重新写回 (TTL 重新起算), 并发请求无法复用同一票据换取多个 token。
func (s *sAuth) TotpLogin(ctx context.Context, req *v1.TotpLoginReq) (res *v1.TotpLoginRes, err error) {
	ip, ua := clientIp(ctx), requestUserAgent(ctx)
	ticketKey := consts.TotpTicketPrefix + req.Ticket
	failKey := consts.TotpTicketFailPrefix + req.Ticket

	uidVar, gerr := g.Redis().GroupString().GetDel(ctx, ticketKey)
	if gerr != nil || uidVar == nil || uidVar.IsNil() || uidVar.Int64() <= 0 {
		return nil, xerror.New(xerror.CodeTotpTicketInvalid)
	}
	userId := uidVar.Uint64()
	// 取票后未主动放行的路径都要把票据写回, 否则一次动态码错误就锁死登录
	restoreTicket := func() {
		_ = g.Redis().GroupString().SetEX(ctx, ticketKey, userId, consts.TotpTicketTTLSec)
	}

	// 失败计数 (与票据同生命周期): 动态码错误达到上限即作废票据, 防在线爆破 6 位码空间
	if n, _ := g.Redis().GroupString().Get(ctx, failKey); n != nil && !n.IsNil() && n.Int64() >= consts.TotpTicketFailMax {
		_, _ = g.Redis().GroupGeneric().Del(ctx, failKey)
		service.LoginLog().Record(ctx, model.LoginLogEntry{
			TenantId: consts.TenantPlatformId,
			UserId:   userId, Status: consts.LoginLogStatusFail,
			Message: "两步验证失败次数过多", Ip: ip, UserAgent: ua,
		})
		return nil, xerror.New(xerror.CodeTotpTicketInvalid, "动态码错误次数过多, 请重新登录")
	}

	// 账号级失败计数: 票据可反复重签, 仅按票据计数可被无限换票绕过
	userFailKey := consts.TotpUserFailPrefix + fmt.Sprint(userId)
	if n, _ := g.Redis().GroupString().Get(ctx, userFailKey); n != nil && !n.IsNil() && n.Int64() >= consts.TotpUserFailMax {
		_, _ = g.Redis().GroupGeneric().Del(ctx, failKey)
		service.LoginLog().Record(ctx, model.LoginLogEntry{
			TenantId: consts.TenantPlatformId,
			UserId:   userId, Status: consts.LoginLogStatusFail,
			Message: "两步验证账号级失败次数过多, 临时锁定", Ip: ip, UserAgent: ua,
		})
		return nil, xerror.New(xerror.CodeTotpTicketInvalid, "失败次数过多, 请 15 分钟后再试")
	}

	// 动态码校验 (含防重放, 见 logic/twofactor)
	if verr := service.TwoFactor().VerifyLogin(ctx, userId, req.Code); verr != nil {
		// 仅失败计入 (成功不占额度)
		if n, ferr := g.Redis().GroupString().Incr(ctx, failKey); ferr == nil && n == 1 {
			_, _ = g.Redis().GroupGeneric().Expire(ctx, failKey, consts.TotpTicketTTLSec)
		}
		if n, ferr := g.Redis().GroupString().Incr(ctx, userFailKey); ferr == nil && n == 1 {
			_, _ = g.Redis().GroupGeneric().Expire(ctx, userFailKey, consts.LoginFailWindowSec)
		}
		restoreTicket()
		service.LoginLog().Record(ctx, model.LoginLogEntry{
			TenantId: consts.TenantPlatformId,
			UserId:   userId, Status: consts.LoginLogStatusFail,
			Message: "两步验证码错误", Ip: ip, UserAgent: ua,
		})
		return nil, verr
	}

	// 二次确认用户仍有效: 票据签发到使用之间账号可能被禁用/删除。
	// 公开接口无中间件租户组装 —— 先以平台视角按主键装载, 再按用户归属租户
	// 构造注入 ctx (多租户开启时无租户上下文查询隔离表会被 fail-close 拒绝)。
	var u *model.SysUser
	if err = dao.SysUser.Ctx(contextx.WithoutTenant(ctx)).
		Where("id", userId).
		Where("status", consts.StatusEnabled).
		Where("deleted_at IS NULL").
		Scan(&u); err != nil || u == nil {
		_, _ = g.Redis().GroupGeneric().Del(ctx, ticketKey, failKey)
		return nil, xerror.New(xerror.CodeUserDisabled)
	}
	// 租户禁用/到期/行缺失与密码登录同口径: 拒绝换取 token
	// (此前忽略错误继续签发, 与"已登录会话全部拦截"的租户拦截语义不一致)。
	tsc, tscErr := tenantScopeForUser(ctx, u)
	if tscErr != nil {
		_, _ = g.Redis().GroupGeneric().Del(ctx, ticketKey, failKey)
		service.LoginLog().Record(ctx, model.LoginLogEntry{
			TenantId: consts.TenantPlatformId,
			UserId:   userId, Status: consts.LoginLogStatusFail,
			Message: "两步验证入口拦截: " + tscErr.Error(), Ip: ip, UserAgent: ua,
		})
		return nil, tscErr
	}
	ctx = tsc

	// 票据一次性: 换取 token 成功即销毁 (GETDEL 已在入口消费, 此处清理计数器)
	_, _ = g.Redis().GroupGeneric().Del(ctx, ticketKey, failKey, consts.TotpUserFailPrefix+fmt.Sprint(userId))

	login, lerr := s.completeLogin(ctx, u, ip, ua, true)
	if lerr != nil {
		return nil, lerr
	}
	return &v1.TotpLoginRes{Token: login.Token, ExpireAt: login.ExpireAt, UserInfo: login.UserInfo}, nil
}

// completeLogin 登录收尾: 签发 token / 记录登录信息与日志 / 注册在线会话。
// 密码登录与两步验证登录共用; twoFaOn 标记本次登录是否经过两步验证。
func (s *sAuth) completeLogin(ctx context.Context, u *model.SysUser, ip, ua string, twoFaOn bool) (*v1.LoginRes, error) {
	token, exp, err := jwtx.Generate(ctx, u.Id, u.Username, u.TenantId)
	if err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err, "签发token失败")
	}
	roleIds, _ := casbinx.GetUserRoles(ctx, u.Id)
	roleCodes, roleNames, isPlatform, isTenantAdmin := resolveRoleInfo(ctx, roleIds)
	tenant := contextx.Tenant(ctx)

	// 最近登录信息落库 (u 内存中仍是本次之前的值, 响应里展示的是"上次登录")
	_, _ = dao.SysUser.Ctx(ctx).Where("id", u.Id).Data(g.Map{
		"last_login_at": gtime.Now(),
		"last_login_ip": ip,
	}).Update()
	msg := ""
	if twoFaOn {
		msg = "登录成功(两步验证)"
	}
	service.LoginLog().Record(ctx, model.LoginLogEntry{
		TenantId: u.TenantId,
		UserId:   u.Id, Username: u.Username, Status: consts.LoginLogStatusSuccess, Message: msg, Ip: ip, UserAgent: ua,
	})
	// 注册在线会话 (尽力而为; 携带租户归属, 租户管理员可踢本租户会话)
	tCode, tName := "", ""
	if tenant != nil {
		tCode, tName = tenant.Code, tenant.Name
	}
	service.Online().Register(ctx, token, model.OnlineSession{
		TenantId:   u.TenantId,
		TenantCode: tCode,
		TenantName: tName,
		UserId:     u.Id,
		Username:   u.Username,
		Nickname:   u.Nickname,
		Ip:         ip,
		UserAgent:  ua,
	})

	// 强制改密判定 (演示环境恒不强制)
	mustChange := mustChangePwdFlag(ctx, u)

	return &v1.LoginRes{
		Token:    token,
		ExpireAt: exp,
		UserInfo: &model.LoginUser{
			UserId:          u.Id,
			Username:        u.Username,
			Nickname:        u.Nickname,
			Avatar:          storage.ViewURL(ctx, u.Avatar),
			Roles:           roleCodes,
			RoleNames:       roleNames,
			IsAdmin:         isPlatform,
			TenantId:        u.TenantId,
			TenantCode:      tCode,
			TenantName:      tName,
			IsPlatformAdmin: isPlatform,
			IsTenantAdmin:   isTenantAdmin,
			LastLoginAt:     u.LastLoginAt,
			LastLoginIp:     u.LastLoginIp,
			MustChangePwd:   mustChange,
			TwoFaEnabled:    twoFaOn,
		},
	}, nil
}

// mustChangePwdFlag 强制改密判定: 管理员创建/重置/导入设置的标志, 或密码已过有效期。
// 演示环境下恒为 false —— 改密入口已全局禁止, 强制引导会把用户锁死在必然失败的改密页。
func mustChangePwdFlag(ctx context.Context, u *model.SysUser) bool {
	if demox.Enabled(ctx) {
		return false
	}
	return u.MustChangePwd == 1 || pwdpolicy.Expired(ctx, u.PwdUpdatedAt)
}

// dummyBcryptHash 任意随机明文的合法 bcrypt 哈希, 仅用于用户不存在时制造等时比较。
const dummyBcryptHash = "$2a$10$7EqJtq98hPqEX7fNZaFWoOhi5B0G1S3kA9dQ5tqKqQ9wYvJmQ3kOu"

// accountDim 频控 Redis key 的账号维度: 统一小写。username 列 utf8mb4_general_ci
// 等值比较不区分大小写 (Admin/ADMIN 命中同一用户), 若按原始输入分桶, 大小写
// 变体可各自持有独立的失败额度, 使"N 次锁定"形同虚设。
func accountDim(account string) string {
	return strings.ToLower(strings.TrimSpace(account))
}

// clientIp 从请求上下文提取客户端 IP。
func clientIp(ctx context.Context) string {
	if r := g.RequestFromCtx(ctx); r != nil {
		return r.GetClientIp()
	}
	return "unknown"
}

// requestUserAgent 从请求上下文提取 User-Agent。
func requestUserAgent(ctx context.Context) string {
	if r := g.RequestFromCtx(ctx); r != nil {
		return r.Header.Get("User-Agent")
	}
	return ""
}

// loginUserFailKey 账号级登录失败计数键 (按 租户+用户ID, 与 IP+账号 维度并行)。
// 防分布式换 IP 爆破与用户名/手机号双入口重复计数。
func loginUserFailKey(tenantId, userId uint64) string {
	return consts.LoginFailUserPrefix + fmt.Sprint(tenantId) + ":" + fmt.Sprint(userId)
}

// recordLoginFailure 累计一次登录失败; 首次失败时设置统计窗口 TTL。
func recordLoginFailure(ctx context.Context, failKey string) {
	n, err := g.Redis().GroupString().Incr(ctx, failKey)
	if err != nil {
		return
	}
	if n == 1 {
		_, _ = g.Redis().GroupGeneric().Expire(ctx, failKey, consts.LoginFailWindowSec)
	}
}

// blacklistToken 将 token 原子写入黑名单, TTL 覆盖 token 剩余生命周期。
// 实现已上移到 jwtx.Blacklist (在线用户强制下线共用), 此处保留薄包装。
func blacklistToken(ctx context.Context, token string) error {
	return jwtx.Blacklist(ctx, token)
}

// Refresh 使用当前有效 token 续签新 token, 旧 token 加入黑名单。
func (s *sAuth) Refresh(ctx context.Context, req *v1.RefreshReq) (res *v1.RefreshRes, err error) {
	cur := contextx.LoginUser(ctx)
	if cur == nil {
		return nil, xerror.New(xerror.CodeUnauthorized)
	}
	// 二次确认用户仍有效 (未被禁用/删除)。
	// 身份面操作: 按归属租户视角读本人行 —— 平台超管代运维切换态下按数据面
	// 注入查询会"用户不存在", 续签失败会把整个会话误踢下线。
	var u *model.SysUser
	if err = dao.SysUser.Ctx(contextx.HomeTenantScope(ctx)).
		Where("id", cur.UserId).
		Where("status", consts.StatusEnabled).
		Where("deleted_at IS NULL").
		Scan(&u); err != nil || u == nil {
		return nil, xerror.New(xerror.CodeUserNotFound)
	}

	// 旧 token 加入黑名单
	oldToken := contextx.JwtToken(ctx)
	if oldToken != "" {
		if berr := blacklistToken(ctx, oldToken); berr != nil {
			return nil, xerror.Wrap(xerror.CodeBusinessError, berr, "旧token注销失败")
		}
	}

	token, exp, err := jwtx.Generate(ctx, u.Id, u.Username, u.TenantId)
	if err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err, "签发token失败")
	}
	return &v1.RefreshRes{Token: token, ExpireAt: exp}, nil
}

// Logout 写入 Redis 黑名单。
func (s *sAuth) Logout(ctx context.Context, req *v1.LogoutReq) (res *v1.LogoutRes, err error) {
	token := contextx.JwtToken(ctx)
	if token == "" {
		return &v1.LogoutRes{}, nil
	}
	if err = blacklistToken(ctx, token); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err, "登出失败")
	}
	// 从在线会话列表剔除
	service.Online().Remove(ctx, token)
	return &v1.LogoutRes{}, nil
}

// loadLoginUser 装载当前登录用户的最新信息。
func (s *sAuth) loadLoginUser(ctx context.Context) (*model.LoginUser, error) {
	cur := contextx.LoginUser(ctx)
	if cur == nil {
		return nil, xerror.New(xerror.CodeUnauthorized)
	}
	// 身份面: 按归属租户视角读本人行与归属域角色 —— 平台超管代运维切换态下
	// 数据面注入会"用户不存在", 且切换域内无其角色 (roles 应展示真实归属角色)。
	hctx := contextx.HomeTenantScope(ctx)
	var u *model.SysUser
	err := dao.SysUser.Ctx(hctx).
		Where("id", cur.UserId).
		Where("deleted_at IS NULL").
		Scan(&u)
	if err != nil || u == nil {
		return nil, xerror.New(xerror.CodeUserNotFound)
	}
	roleIds, _ := casbinx.GetUserRoles(hctx, u.Id)
	roleCodes, roleNames, isPlatform, isTenantAdmin := resolveRoleInfo(hctx, roleIds)
	// 角色判定优先取中间件组装结果 (含代运维切换语义), 回退实时计算
	if cur.IsPlatformAdmin {
		isPlatform = true
	}
	if cur.IsTenantAdmin {
		isTenantAdmin = true
	}
	// 租户展示字段: 平台超管代运维切换时展示目标租户 (徽标/确认文案), 否则展示归属租户
	tid, tcode, tname := cur.TenantId, cur.TenantCode, cur.TenantName
	if cur.SwitchTenantInfo != nil {
		tid, tcode, tname = cur.SwitchTenantInfo.Id, cur.SwitchTenantInfo.Code, cur.SwitchTenantInfo.Name
	}
	return &model.LoginUser{
		UserId:           u.Id,
		Username:         u.Username,
		Nickname:         u.Nickname,
		Avatar:           storage.ViewURL(ctx, u.Avatar),
		Email:            u.Email,
		Phone:            u.Phone,
		Province:         u.Province,
		City:             u.City,
		District:         u.District,
		Roles:            roleCodes,
		RoleNames:        roleNames,
		IsAdmin:          isPlatform,
		TenantId:         tid,
		TenantCode:       tcode,
		TenantName:       tname,
		IsPlatformAdmin:  isPlatform,
		IsTenantAdmin:    isTenantAdmin,
		SwitchTenantInfo: cur.SwitchTenantInfo,
		LastLoginAt:      u.LastLoginAt,
		LastLoginIp:      u.LastLoginIp,
		MustChangePwd:    mustChangePwdFlag(ctx, u),
		TwoFaEnabled:     service.TwoFactor().Enabled(ctx, u.Id),
	}, nil
}

// tenantScopeForUser 按用户归属租户构造注入 ctx (TOTP 公开登录等无中间件组装的路径)。
func tenantScopeForUser(ctx context.Context, u *model.SysUser) (context.Context, error) {
	if !tenantx.Enabled(ctx) {
		return contextx.WithTenant(ctx, &model.TenantInfo{
			Id: consts.TenantPlatformId, Code: consts.TenantPlatformCode, Name: "平台租户", Inject: false,
		}), nil
	}
	t, err := service.Tenant().LoadLiteById(ctx, u.TenantId)
	if err != nil {
		// 租户行缺失/已删: 用户随租户失效
		return nil, err
	}
	if t.Status != consts.StatusEnabled {
		return nil, xerror.New(xerror.CodeTenantDisabled)
	}
	return ScopedTenantCtx(ctx, t), nil
}

// resolveRoleInfo 将 Casbin 角色ID解析为角色code/名称列表与平台超管/租户管理员标记。
// 平台超管按内置角色ID判定 (与角色code解耦); 租户管理员按 code=tenant_admin 判定
// (docs/multi-tenant.md §2.2)。角色已删除的条目跳过, 查询失败时退化为仅平台超管标记。
func resolveRoleInfo(ctx context.Context, roleIds []uint64) (codes, names []string, isPlatform, isTenantAdmin bool) {
	isPlatform = slices.Contains(roleIds, consts.RoleAdminId)
	codes = make([]string, 0, len(roleIds))
	names = make([]string, 0, len(roleIds))
	if len(roleIds) == 0 {
		return codes, names, isPlatform, isTenantAdmin
	}
	var rows []*model.SysRole
	if err := dao.SysRole.Ctx(ctx).
		WhereIn("id", roleIds).
		Where("deleted_at IS NULL").
		Fields("id, code, name").
		Scan(&rows); err != nil {
		return codes, names, isPlatform, isTenantAdmin
	}
	byId := make(map[uint64]*model.SysRole, len(rows))
	for _, r := range rows {
		byId[r.Id] = r
	}
	for _, id := range roleIds {
		if r := byId[id]; r != nil {
			codes = append(codes, r.Code)
			names = append(names, r.Name)
			if r.Code == consts.RoleTenantAdminCode {
				isTenantAdmin = true
			}
		}
	}
	return codes, names, isPlatform, isTenantAdmin
}

// UserInfo 当前登录用户信息。
func (s *sAuth) UserInfo(ctx context.Context, req *v1.UserInfoReq) (res *v1.UserInfoRes, err error) {
	u, err := s.loadLoginUser(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.UserInfoRes{LoginUser: u}, nil
}

// Profile 个人中心-获取详情。
func (s *sAuth) Profile(ctx context.Context, req *v1.ProfileReq) (res *v1.ProfileRes, err error) {
	u, err := s.loadLoginUser(ctx)
	if err != nil {
		return nil, err
	}
	return &v1.ProfileRes{LoginUser: u}, nil
}

// UpdateProfile 修改当前用户基础信息 (昵称/头像/邮箱/手机/省市区)。
// 手机号是找回密码的身份凭证, 变更须二次验证当前密码 (会话被盗时不能无密码改号)。
func (s *sAuth) UpdateProfile(ctx context.Context, req *v1.UpdateProfileReq) (res *v1.UpdateProfileRes, err error) {
	cur := contextx.LoginUser(ctx)
	if cur == nil {
		return nil, xerror.New(xerror.CodeUnauthorized)
	}
	// 手机号变更: 须提交当前密码二次确认 (失败计入敏感操作限流, 与改密同口径)
	var curRow *model.SysUser
	if err = dao.SysUser.Ctx(contextx.HomeTenantScope(ctx)).
		Where("id", cur.UserId).
		Where("deleted_at IS NULL").
		Scan(&curRow); err != nil || curRow == nil {
		return nil, xerror.New(xerror.CodeUserNotFound)
	}
	if req.Phone != curRow.Phone {
		failKey := consts.SecOpFailPrefix + "phone:" + fmt.Sprint(cur.UserId)
		if n, rerr := g.Redis().GroupString().Get(ctx, failKey); rerr == nil && n != nil && !n.IsNil() && n.Int64() >= consts.SecOpFailMax {
			return nil, xerror.New(xerror.CodeBusinessError, "失败次数过多, 请 15 分钟后再试")
		}
		if req.Password == "" || !password.Verify(curRow.Password, req.Password) {
			if n, ferr := g.Redis().GroupString().Incr(ctx, failKey); ferr == nil && n == 1 {
				_, _ = g.Redis().GroupGeneric().Expire(ctx, failKey, consts.LoginFailWindowSec)
			}
			return nil, xerror.New(xerror.CodeBusinessError, "修改手机号须验证当前密码")
		}
		_, _ = g.Redis().GroupGeneric().Del(ctx, failKey)
	}
	if _, err = dao.SysUser.Ctx(ctx).
		Where("id", cur.UserId).
		Where("deleted_at IS NULL").
		Ctx(ctx).Data(g.Map{
		"nickname": req.Nickname,
		"avatar":   req.Avatar,
		"email":    req.Email,
		"phone":    req.Phone,
		"province": req.Province,
		"city":     req.City,
		"district": req.District,
	}).Update(); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err, "修改个人资料失败")
	}
	return &v1.UpdateProfileRes{}, nil
}

// ChangePassword 修改当前用户密码 (原密码校验 + bcrypt 重新生成)。
// 演示环境 (demo.enable=true) 下全局禁止。
func (s *sAuth) ChangePassword(ctx context.Context, req *v1.ChangePasswordReq) (res *v1.ChangePasswordRes, err error) {
	if gerr := demox.Guard(ctx); gerr != nil {
		return nil, gerr
	}
	cur := contextx.LoginUser(ctx)
	if cur == nil {
		return nil, xerror.New(xerror.CodeUnauthorized)
	}
	if req.OldPassword == req.NewPassword {
		return nil, xerror.New(xerror.CodeBusinessError, "新密码不能与原密码相同")
	}
	var u *model.SysUser
	if err = dao.SysUser.Ctx(contextx.HomeTenantScope(ctx)).
		Where("id", cur.UserId).
		Where("deleted_at IS NULL").
		Scan(&u); err != nil || u == nil {
		return nil, xerror.New(xerror.CodeUserNotFound)
	}
	// 原密码校验失败按用户计数限流: 持有会话 token 但不知密码的攻击者
	// 不能以此为口令爆破 oracle (窗口内 5 次失败锁定 15 分钟)
	failKey := consts.SecOpFailPrefix + "pwd:" + fmt.Sprint(cur.UserId)
	if n, rerr := g.Redis().GroupString().Get(ctx, failKey); rerr == nil && n != nil && !n.IsNil() && n.Int64() >= consts.SecOpFailMax {
		return nil, xerror.New(xerror.CodeBusinessError, "失败次数过多, 请 15 分钟后再试")
	}
	if !password.Verify(u.Password, req.OldPassword) {
		if n, ferr := g.Redis().GroupString().Incr(ctx, failKey); ferr == nil && n == 1 {
			_, _ = g.Redis().GroupGeneric().Expire(ctx, failKey, consts.LoginFailWindowSec)
		}
		return nil, xerror.New(xerror.CodeBusinessError, "原密码不正确")
	}
	_, _ = g.Redis().GroupGeneric().Del(ctx, failKey)
	// 新密码须满足当前密码策略 (复杂度/有效期配置见 全局配置 sys.password.*)
	if perr := pwdpolicy.Validate(ctx, req.NewPassword); perr != nil {
		return nil, perr
	}
	hash, herr := password.Hash(req.NewPassword)
	if herr != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, herr, "密码加密失败")
	}
	if _, err = dao.SysUser.Ctx(contextx.HomeTenantScope(ctx)).Where("id", cur.UserId).
		Data(g.Map{
			"password":        hash,
			"pwd_updated_at":  gtime.Now(),
			"must_change_pwd": 0, // 改密成功即解除强制改密
		}).Update(); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err, "修改密码失败")
	}
	return &v1.ChangePasswordRes{}, nil
}

// allowedAvatarExts 允许的头像扩展名(不含 svg: svg 可内嵌脚本, 是存储型 XSS 载体)。
var allowedAvatarExts = map[string]bool{
	".jpg": true, ".jpeg": true, ".png": true, ".gif": true, ".webp": true,
}

// allowedAvatarTypes 允许的、由服务端内容嗅探得到的 MIME 类型。
// multipart 的 Content-Type 头完全由客户端控制, 不可作为校验依据。
var allowedAvatarTypes = map[string]bool{
	"image/jpeg": true,
	"image/png":  true,
	"image/gif":  true,
	"image/webp": true,
}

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
func (s *sAuth) UploadAvatar(ctx context.Context, req *v1.UploadAvatarReq) (res *v1.UploadAvatarRes, err error) {
	cur := contextx.LoginUser(ctx)
	if cur == nil {
		return nil, xerror.New(xerror.CodeUnauthorized)
	}

	file := req.File
	// 审计: 暂存头像文件摘要, OperationLog 记录入库
	contextx.SetAuditUpload(ctx, fmt.Sprintf("%s (%d bytes, %s)",
		filepath.Base(file.Filename), file.Size, file.Header.Get("Content-Type")))
	// 扩展名白名单
	ext := strings.ToLower(filepath.Ext(file.Filename))
	if !allowedAvatarExts[ext] {
		return nil, xerror.New(xerror.CodeBusinessError, "仅支持 JPG/PNG/GIF/WEBP 格式")
	}
	// 校验文件大小 (2MB)
	if file.Size > 2*1024*1024 {
		return nil, xerror.New(xerror.CodeBusinessError, "头像大小不能超过 2MB")
	}

	src, err := file.Open()
	if err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err, "读取文件失败")
	}
	defer src.Close()

	// 内容嗅探: 按文件头识别真实类型, 拒绝伪造扩展名/伪造 Content-Type 的文件
	head := make([]byte, 512)
	n, _ := src.Read(head)
	detected := mimeutil.Detect(head[:n])
	if !allowedAvatarTypes[detected] {
		return nil, xerror.New(xerror.CodeBusinessError, "文件内容不是有效的图片")
	}
	if _, serr := src.Seek(0, io.SeekStart); serr != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, serr, "读取文件失败")
	}

	st, err := storage.Current(ctx)
	if err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err, "文件存储未就绪")
	}
	key := storage.NewKeyUnder(ctx, "avatar", ext) // 多租户下按 tenant/{tid}/ 前缀隔离命名空间
	if err = st.Put(ctx, key, src, file.Size, detected); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err, "保存头像失败")
	}
	refURL := st.RefURL(key)

	// 更新数据库 (身份面: 归属租户视角写本人行)
	if _, err = dao.SysUser.Ctx(contextx.HomeTenantScope(ctx)).
		Where("id", cur.UserId).
		Where("deleted_at IS NULL").
		Data(g.Map{"avatar": refURL}).Update(); err != nil {
		// 落库失败回收已写入对象 (尽力而为)
		go func() { _ = st.Delete(context.Background(), key) }()
		return nil, xerror.Wrap(xerror.CodeBusinessError, err, "更新头像失败")
	}

	return &v1.UploadAvatarRes{Url: storage.ViewURL(ctx, refURL)}, nil
}

// MenuTree 当前用户可见菜单树 (排除按钮类型)。
func (s *sAuth) MenuTree(ctx context.Context, req *v1.MenuTreeReq) (res *v1.MenuTreeRes, err error) {
	cur := contextx.LoginUser(ctx)
	if cur == nil {
		return nil, xerror.New(xerror.CodeUnauthorized)
	}

	var menuIds []uint64

	if contextx.IsPlatformAdmin(ctx) && cur.SwitchTenantInfo == nil {
		// 平台超管 (未代运维切换): 返回所有启用的可见菜单
		values, _ := dao.SysMenu.Ctx(ctx).
			Where("status", consts.StatusEnabled).
			Where("deleted_at IS NULL").
			Fields("id").Ctx(ctx).Array()
		for _, v := range values {
			menuIds = append(menuIds, v.Uint64())
		}
	} else {
		// 非超管: 通过 Casbin 获取角色 -> 获取菜单ID (g/p 均按角色ID关联)
		roleIds, rerr := casbinx.GetUserRoles(ctx, cur.UserId)
		if rerr != nil {
			return nil, xerror.Wrap(xerror.CodeBusinessError, rerr, "获取用户角色失败")
		}
		if cur.SwitchTenantInfo != nil {
			// 平台超管代运维切换: 展示目标租户的应用授权集全景 (平台管理入口自动隐藏)
			if closure, cerr := service.Tenant().EffectiveMenuClosure(ctx, cur.SwitchTenantInfo.Id); cerr == nil && closure != nil {
				for id := range closure {
					menuIds = append(menuIds, id)
				}
			}
		} else {
			seen := make(map[int64]struct{})
			for _, roleId := range roleIds {
				ids, _ := casbinx.GetRoleMenus(ctx, roleId)
				for _, id := range ids {
					if _, ok := seen[id]; !ok {
						seen[id] = struct{}{}
						menuIds = append(menuIds, uint64(id))
					}
				}
			}
		}

		// 应用授权集交集过滤 (§7.1 收口点: 租户用户菜单 = 角色菜单策略 ∩ 授权集闭包 ∪ 基础菜单;
		// 平台租户整体豁免 —— EffectiveMenuClosure 返回 nil)
		if tenantx.Enabled(ctx) {
			if closure, cerr := service.Tenant().EffectiveMenuClosure(ctx, contextx.TenantId(ctx)); cerr == nil && closure != nil {
				filtered := make([]uint64, 0, len(menuIds))
				for _, id := range menuIds {
					if _, ok := closure[id]; ok {
						filtered = append(filtered, id)
					}
				}
				// 基础菜单恒授 (30 仪表盘 / 40 个人中心, 代码常量)
				filtered = append(filtered, consts.MenuDashboard, consts.MenuProfile)
				menuIds = filtered
			}
		}
	}

	if len(menuIds) == 0 {
		return &v1.MenuTreeRes{Menus: []*model.MenuTree{}, Permissions: []string{}}, nil
	}

	menuIds = dedupUint64(menuIds)

	// 菜单树: 仅可见且非按钮类型。
	var menus []*model.SysMenu
	if err = dao.SysMenu.Ctx(ctx).
		Where("status", consts.StatusEnabled).
		Where("visible", 1).
		Where("deleted_at IS NULL").
		WhereIn("id", menuIds).
		Order("sort ASC, id ASC").Ctx(ctx).Scan(&menus); err != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, err, "加载菜单失败")
	}

	// 权限码收集: 包含按钮型菜单的 permission, 不受 visible 过滤。
	var permRows []*model.SysMenu
	if perr := dao.SysMenu.Ctx(ctx).
		Where("status", consts.StatusEnabled).
		Where("deleted_at IS NULL").
		Where("permission != ?", "").
		WhereIn("id", menuIds).
		Fields("permission").Ctx(ctx).Scan(&permRows); perr != nil {
		return nil, xerror.Wrap(xerror.CodeBusinessError, perr, "加载权限标识失败")
	}
	seenPerm := make(map[string]struct{}, len(permRows))
	perms := make([]string, 0, len(permRows))
	for _, m := range permRows {
		if m.Permission == "" {
			continue
		}
		if _, ok := seenPerm[m.Permission]; ok {
			continue
		}
		seenPerm[m.Permission] = struct{}{}
		perms = append(perms, m.Permission)
	}

	tree := buildTree(menus, 0)
	return &v1.MenuTreeRes{Menus: tree, Permissions: perms}, nil
}

// buildTree 递归构建用户可见菜单树: 按 parentId 逐层挂接, 排除按钮型节点
// (按钮不进导航树, 其权限以 permissions 平铺列表下发)。
func buildTree(list []*model.SysMenu, parentId uint64) []*model.MenuTree {
	out := make([]*model.MenuTree, 0)
	for _, m := range list {
		if m.ParentId == parentId && m.Type != consts.MenuTypeButton {
			node := &model.MenuTree{SysMenu: *m}
			node.Children = buildTree(list, m.Id)
			out = append(out, node)
		}
	}
	return out
}
