// Package jwtx JWT 签发与解析。
package jwtx

import (
	"context"
	"strings"
	"time"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/golang-jwt/jwt/v5"

	"hinay.cn/admin/internal/consts"
)

// Claims 自定义 JWT 载荷。
type Claims struct {
	UserId   uint64 `json:"uid"`
	Username string `json:"usn"`
	// TenantId 所属租户 (多租户, json `tid`); 老 token 无该 claim 解析为 0,
	// 中间件回填平台租户 1 (平滑兼容, 存量登录不踢 —— docs/multi-tenant.md §4.1)。
	TenantId uint64 `json:"tid"`
	jwt.RegisteredClaims
}
type config struct {
	Secret    string
	ExpireSec int64
	Issuer    string
}

// minSecretLen HS256 对称签名密钥的最小长度(256bit)。
const minSecretLen = 32

// knownWeakSecrets 公开仓库中可见的历史默认密钥, 使用它们等于允许任何人伪造 token。
var knownWeakSecrets = map[string]struct{}{
	"hinay-admin-secret":            {},
	"hinay-admin-please-change-me":  {},
	"CHANGE-ME-openssl-rand-hex-32": {},
	// install 模板占位符未替换 (手工复制 config.yaml.default 未改密钥)
	"${INSTALL_JWT_SECRET}": {},
}

// loadConfig 加载并校验 JWT 配置。
// 安全约束: secret 缺失/过短/为公开默认值时直接报错(fail-close), 不允许带弱密钥运行。
func loadConfig(ctx context.Context) (*config, error) {
	cfg := g.Cfg()
	v, err := cfg.Get(ctx, "jwt.secret")
	if err != nil {
		return nil, gerror.Wrap(err, "读取 jwt.secret 配置失败")
	}
	secret := strings.TrimSpace(v.String())
	if secret == "" {
		return nil, gerror.New(`jwt.secret 未配置: 请在配置文件中设置随机密钥(可用 "openssl rand -hex 32" 生成)`)
	}
	if len(secret) < minSecretLen {
		return nil, gerror.Newf("jwt.secret 长度不足: 当前 %d 字符, 至少需要 %d 位随机字符", len(secret), minSecretLen)
	}
	if _, weak := knownWeakSecrets[secret]; weak {
		return nil, gerror.New(`jwt.secret 仍为公开默认值, 任何人可伪造管理员 token: 请更换为随机密钥(可用 "openssl rand -hex 32" 生成)`)
	}
	expire, _ := cfg.Get(ctx, "jwt.expireSec", 86400)
	issuer, _ := cfg.Get(ctx, "jwt.issuer", "hinay-admin")
	return &config{
		Secret:    secret,
		ExpireSec: expire.Int64(),
		Issuer:    issuer.String(),
	}, nil
}

// Generate 签发 token, 返回 token 字符串与到期时间戳(秒)。
// tenantId 为用户所属租户 (写入 tid claim; 0 视为平台租户 1)。
func Generate(ctx context.Context, userId uint64, username string, tenantId uint64) (string, int64, error) {
	c, err := loadConfig(ctx)
	if err != nil {
		return "", 0, err
	}
	if tenantId == 0 {
		tenantId = 1
	}
	now := time.Now()
	exp := now.Add(time.Duration(c.ExpireSec) * time.Second)
	claims := &Claims{
		UserId:   userId,
		Username: username,
		TenantId: tenantId,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    c.Issuer,
			Subject:   username,
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	str, err := t.SignedString([]byte(c.Secret))
	if err != nil {
		return "", 0, err
	}
	return str, exp.Unix(), nil
}

// Parse 解析 token, 返回 Claims。
func Parse(ctx context.Context, tokenStr string) (*Claims, error) {
	c, err := loadConfig(ctx)
	if err != nil {
		return nil, err
	}
	claims := &Claims{}
	tk, err := jwt.ParseWithClaims(tokenStr, claims, func(t *jwt.Token) (any, error) {
		if t.Method != jwt.SigningMethodHS256 {
			return nil, gerror.New("unexpected signing method")
		}
		return []byte(c.Secret), nil
	},
		jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}),
		jwt.WithIssuer(c.Issuer),
	)
	if err != nil {
		return nil, err
	}
	if !tk.Valid {
		return nil, gerror.New("invalid token")
	}
	return claims, nil
}

// ExpireSec 读取 token 有效期配置(秒), 缺省 24h。
func ExpireSec(ctx context.Context) int64 {
	if v, err := g.Cfg().Get(ctx, "jwt.expireSec"); err == nil && v.Int64() > 0 {
		return v.Int64()
	}
	return 86400
}

// Blacklist 将 token 原子写入黑名单, TTL 覆盖 token 剩余生命周期。
// 登出与强制下线共用, 保证被踢/登出的 token 立即失效。
// TTL 取 token 自身 exp 的剩余时间, 而非当前配置的 expireSec —— 运维中途
// 缩短有效期配置时, 旧 token 的黑名单键不会先于 token 本身过期而复燃。
func Blacklist(ctx context.Context, token string) error {
	ttl := ExpireSec(ctx)
	if claims, err := Parse(ctx, token); err == nil && claims.ExpiresAt != nil {
		if remain := time.Until(claims.ExpiresAt.Time).Seconds(); remain > 0 {
			ttl = int64(remain) + 1
		}
	}
	return g.Redis().GroupString().SetEX(ctx, consts.JWTBlacklistPrefix+token, 1, ttl)
}
