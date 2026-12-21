package twofactor

import (
	"crypto/rand"
	"encoding/base64"
	"strings"
	"testing"
)

// testMasterKey 生成随机 32 字节主密钥 (模拟 openssl rand -base64 32 解出值)。
func testMasterKey(t *testing.T) []byte {
	t.Helper()
	key := make([]byte, masterKeyLen)
	if _, err := rand.Read(key); err != nil {
		t.Fatalf("rand key: %v", err)
	}
	return key
}

// TestSealOpenRoundtrip 加密落库 -> 解密还原闭环, 密文带 v1: 前缀且不超列宽。
func TestSealOpenRoundtrip(t *testing.T) {
	setMasterKeyForTest(t, testMasterKey(t), nil)

	const plain = "JBSWY3DPEHPK3PXPMFRW4Z3FEBSWY3DP" // 32 字符 Base32 密钥
	sealed, err := sealSecret(t.Context(), plain)
	if err != nil {
		t.Fatalf("sealSecret: %v", err)
	}
	if !strings.HasPrefix(sealed, encPrefixV1) {
		t.Fatalf("密文缺少 %q 前缀: %q", encPrefixV1, sealed)
	}
	if len(sealed) > 128 {
		t.Fatalf("密文长度 %d 超出 secret 列宽 128", len(sealed))
	}
	if strings.Contains(sealed, plain) {
		t.Fatalf("密文包含明文密钥")
	}

	got, encrypted, err := openSecret(t.Context(), sealed)
	if err != nil || !encrypted || got != plain {
		t.Fatalf("openSecret = %q, %v, %v; want %q, true, nil", got, encrypted, err, plain)
	}
}

// TestOpenWrongKey 主密钥错误时解密必须失败 (fail-close), 不得静默返回明文。
func TestOpenWrongKey(t *testing.T) {
	key1 := testMasterKey(t)
	setMasterKeyForTest(t, key1, nil)
	sealed, err := sealSecret(t.Context(), "JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatalf("sealSecret: %v", err)
	}

	setMasterKeyForTest(t, testMasterKey(t), nil)
	if _, _, err = openSecret(t.Context(), sealed); err == nil {
		t.Fatalf("错误主密钥解密应失败")
	}
}

// TestOpenPlaintextPassthrough 历史明文行原样返回并标记未加密 (触发惰性迁移)。
func TestOpenPlaintextPassthrough(t *testing.T) {
	setMasterKeyForTest(t, testMasterKey(t), nil)

	const plain = "JBSWY3DPEHPK3PXP"
	got, encrypted, err := openSecret(t.Context(), plain)
	if err != nil || encrypted || got != plain {
		t.Fatalf("openSecret(明文) = %q, %v, %v; want %q, false, nil", got, encrypted, err, plain)
	}
}

// TestSealWithoutMasterKey 未配置主密钥: 拒绝生成新密钥 (fail-close)。
func TestSealWithoutMasterKey(t *testing.T) {
	setMasterKeyForTest(t, nil, nil)
	if _, err := sealSecret(t.Context(), "JBSWY3DPEHPK3PXP"); err == nil {
		t.Fatalf("未配置主密钥时 sealSecret 应报错")
	}
}

// TestOpenEncryptedWithoutMasterKey 未配置主密钥时加密行校验失败 (fail-close),
// 明文行不受影响 (存量部署升级期间登录不中断)。
func TestOpenEncryptedWithoutMasterKey(t *testing.T) {
	key := testMasterKey(t)
	setMasterKeyForTest(t, key, nil)
	sealed, err := sealSecret(t.Context(), "JBSWY3DPEHPK3PXP")
	if err != nil {
		t.Fatalf("sealSecret: %v", err)
	}

	setMasterKeyForTest(t, nil, nil)
	if _, _, err = openSecret(t.Context(), sealed); err == nil {
		t.Fatalf("主密钥缺失时打开加密行应报错")
	}
	if got, encrypted, oerr := openSecret(t.Context(), "JBSWY3DPEHPK3PXP"); oerr != nil || encrypted || got != "JBSWY3DPEHPK3PXP" {
		t.Fatalf("主密钥缺失时明文行应不受影响, got %q, %v, %v", got, encrypted, oerr)
	}
}

// TestOpenCorruptCiphertext 损坏密文 (非法 base64 / 截断) 必须报错而非崩溃。
func TestOpenCorruptCiphertext(t *testing.T) {
	setMasterKeyForTest(t, testMasterKey(t), nil)

	for _, bad := range []string{
		"v1:!!!not-base64!!!",
		"v1:" + base64.StdEncoding.EncodeToString([]byte("short")),
		"v1:",
	} {
		if _, _, err := openSecret(t.Context(), bad); err == nil {
			t.Fatalf("损坏密文 %q 应报错", bad)
		}
	}
}

// TestMasterKeyInvalidConfig 配置了非法主密钥 (非 base64/非 32 字节): 读写均报错。
func TestMasterKeyInvalidConfig(t *testing.T) {
	setMasterKeyForTest(t, nil, errMasterKeyMissing) // 模拟 masterKey 解析失败后的缓存态
	if _, err := sealSecret(t.Context(), "JBSWY3DPEHPK3PXP"); err == nil {
		t.Fatalf("非法主密钥配置时 sealSecret 应报错")
	}
}
