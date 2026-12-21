// TOTP 密钥落库加密 (AES-256-GCM)。
//
// 背景: secret 明文落库时, 数据库泄露 (备份外流/只读注入) 即可推算动态码,
// 两步验证形同虚设。配置 security.totpMasterKey 后以 "v1:<base64(nonce+密文)>"
// 形式加密存储; 无前缀的历史明文行仍可校验, 校验通过后由调用方回写为密文
// (惰性迁移, 无需停服刷数据)。
//
// 配置缺失误判为安全事件而非可选项: 未配置密钥时拒绝生成新密钥 (Setup fail-close),
// 已加密的行在密钥缺失/无效时校验直接失败 (VerifyLogin fail-close) —— 宁可拒绝
// 服务也不静默回退明文。密钥丢失 = 所有已绑定用户的两步验证永久失效, 运维须与
// jwt.secret 同级保管。
package twofactor

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"encoding/base64"
	"strings"
	"sync"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	"hinay.cn/admin/internal/dao"
	"hinay.cn/admin/utility/xerror"
)

// encPrefixV1 密文格式版本前缀: "v1:<base64(nonce|密文|tag)>"。
const encPrefixV1 = "v1:"

// masterKeyLen AES-256 密钥长度 (32 字节, base64 编码后 44 字符)。
const masterKeyLen = 32

// errMasterKeyMissing 未配置主密钥: Setup 拒绝、加密行校验失败共用此错误语义。
var errMasterKeyMissing = gerror.New("未配置 security.totpMasterKey: 请设置 base64 编码的 32 字节主密钥 (openssl rand -base64 32)")

// mkState 主密钥缓存 (once 只读配置一次, 与 jwt.secret 同级: 变更需重启)。
type mkState struct {
	once sync.Once
	key  []byte // nil = 未配置
	err  error  // 配置存在但非法 (非 base64 / 非 32 字节)
}

var mk = &mkState{}

// masterKey 读取并缓存主密钥。
// 返回值: key=nil 且 err=nil 表示未配置; err!=nil 表示配置了但非法。
func masterKey(ctx context.Context) ([]byte, error) {
	mk.once.Do(func() {
		v, err := g.Cfg().Get(ctx, "security.totpMasterKey", "")
		if err != nil {
			mk.err = gerror.Wrap(err, "读取 security.totpMasterKey 配置失败")
			return
		}
		s := strings.TrimSpace(v.String())
		if s == "" {
			return
		}
		raw, derr := base64.StdEncoding.DecodeString(s)
		if derr != nil || len(raw) != masterKeyLen {
			mk.err = gerror.Newf("security.totpMasterKey 配置无效: 需为 base64 编码的 %d 字节密钥 (openssl rand -base64 32)", masterKeyLen)
			return
		}
		mk.key = raw
	})
	return mk.key, mk.err
}

// setMasterKeyForTest 覆盖主密钥缓存并注册还原 (仅测试使用)。
func setMasterKeyForTest(t interface {
	Helper()
	Cleanup(func())
}, key []byte, err error) {
	t.Helper()
	old := mk
	mk = &mkState{key: key, err: err}
	mk.once.Do(func() {}) // 标记已触发, 阻止 masterKey 再读配置
	t.Cleanup(func() { mk = old })
}

// sealSecret 加密明文密钥用于落库。未配置主密钥时报错 (fail-close):
// 宁可拒绝生成新绑定, 也不让新密钥继续明文落库。
func sealSecret(ctx context.Context, plain string) (string, error) {
	key, err := masterKey(ctx)
	if err != nil {
		return "", xerror.Wrap(xerror.CodeBusinessError, err, "两步验证加密配置异常")
	}
	if key == nil {
		return "", xerror.Wrap(xerror.CodeBusinessError, errMasterKeyMissing, "两步验证未启用密钥加密")
	}
	aesgcm, cerr := newGCM(key)
	if cerr != nil {
		return "", xerror.Wrap(xerror.CodeBusinessError, cerr, "两步验证加密配置异常")
	}
	nonce := make([]byte, aesgcm.NonceSize())
	if _, rerr := rand.Read(nonce); rerr != nil {
		return "", xerror.Wrap(xerror.CodeBusinessError, rerr, "生成加密随机数失败")
	}
	buf := aesgcm.Seal(nonce, nonce, []byte(plain), nil)
	return encPrefixV1 + base64.StdEncoding.EncodeToString(buf), nil
}

// openSecret 还原落库密钥: 带 v1: 前缀的解密, 无前缀的按历史明文原样返回。
// encrypted 告知调用方该行是否已是密文 (false 且主密钥可用时应惰性迁移回写)。
// 加密行在主密钥缺失/无效/密文损坏时报错 (fail-close), 不静默回退。
func openSecret(ctx context.Context, stored string) (plain string, encrypted bool, err error) {
	if !strings.HasPrefix(stored, encPrefixV1) {
		return stored, false, nil
	}
	key, kerr := masterKey(ctx)
	if kerr != nil {
		return "", true, xerror.Wrap(xerror.CodeBusinessError, kerr, "两步验证加密配置异常")
	}
	if key == nil {
		return "", true, xerror.Wrap(xerror.CodeBusinessError, errMasterKeyMissing, "两步验证加密密钥未配置")
	}
	raw, derr := base64.StdEncoding.DecodeString(strings.TrimPrefix(stored, encPrefixV1))
	if derr != nil {
		return "", true, xerror.Wrap(xerror.CodeBusinessError, derr, "两步验证密钥数据损坏")
	}
	aesgcm, cerr := newGCM(key)
	if cerr != nil {
		return "", true, xerror.Wrap(xerror.CodeBusinessError, cerr, "两步验证加密配置异常")
	}
	if len(raw) < aesgcm.NonceSize() {
		return "", true, xerror.New(xerror.CodeBusinessError, "两步验证密钥数据损坏")
	}
	plainBytes, oerr := aesgcm.Open(nil, raw[:aesgcm.NonceSize()], raw[aesgcm.NonceSize():], nil)
	if oerr != nil {
		return "", true, xerror.Wrap(xerror.CodeBusinessError, oerr, "两步验证密钥解密失败")
	}
	return string(plainBytes), true, nil
}

// migrateIfPlain 惰性迁移: 明文行在动态码校验通过后回写为密文 (尽力而为,
// 失败仅告警不影响主流程 —— 下次校验仍会命中并重试迁移)。
func migrateIfPlain(ctx context.Context, userId uint64, encrypted bool, plain string) {
	if encrypted {
		return
	}
	sealed, err := sealSecret(ctx, plain)
	if err != nil {
		return // 未配置主密钥: 保持明文, 不告警 (fail-close 语义在 Setup 已拦截新绑定)
	}
	if _, uerr := dao.SysUserTotp.Ctx(ctx).
		Where("user_id", userId).
		Data(g.Map{"secret": sealed}).
		Update(); uerr != nil {
		g.Log().Warningf(ctx, "TOTP 密钥惰性迁移失败 (user_id=%d): %v", userId, uerr)
	}
}

func newGCM(key []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}
