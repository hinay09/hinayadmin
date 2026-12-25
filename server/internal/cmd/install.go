package cmd

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcmd"
	"github.com/gogf/gf/v2/os/gfile"

	"hinay.cn/admin/internal/packed"
)

// installPlaceholderRe 模板中待替换的 install 占位符。
var installPlaceholderRe = regexp.MustCompile(`\$\{INSTALL_[A-Z_]+\}`)

// Install 安装向导: 按命令行参数从模板生成 manifest/config/config.yaml。
// 默认 (或 --db-type=sqlite) 生成零依赖演示配置 (SQLite + 内嵌 Redis);
// --db-type=mysql 或显式给出任一 --db-* 连接参数时生成 MySQL 配置。
// 模板来源: bindata 构建用内嵌拷贝 (单二进制部署机无源码树),
// 否则回退读取磁盘上的 manifest/config/*.yaml(.default)。
var Install = gcmd.Command{
	Name:  "install",
	Usage: "main install [option...]",
	Brief: "安装向导: 按参数生成配置文件 manifest/config/config.yaml",
	Description: `按参数生成配置文件 (覆盖需 --force)。密钥类参数不传则自动生成随机值。
不带任何参数 = 零依赖演示 (SQLite + 内嵌 Redis, 首启动自动建库, 无需安装 MySQL/Redis)。
示例:
  main install                                        # 演示模式 (默认)
  main install --db-type=mysql --db-pass=secret       # MySQL 生产配置
  main install --db-host=10.0.0.8 --db-user=hinay --db-pass=secret --force`,
	Arguments: []gcmd.Argument{
		{Name: "db-type", Default: "", Brief: "sqlite|mysql; 缺省: 传了 --db-* 连接参数则 mysql, 否则 sqlite"},
		{Name: "db-file", Default: "data/hinay.db", Brief: "SQLite 库文件路径 (db-type=sqlite 时生效)"},
		{Name: "db-host", Default: "127.0.0.1", Brief: "数据库主机 (mysql)"},
		{Name: "db-port", Default: "3306", Brief: "数据库端口 (mysql)"},
		{Name: "db-user", Default: "root", Brief: "数据库用户 (mysql)"},
		{Name: "db-pass", Default: "", Brief: "数据库密码 (mysql)"},
		{Name: "db-name", Default: "hinay_admin", Brief: "数据库名 (mysql)"},
		{Name: "redis-addr", Default: "127.0.0.1:6379", Brief: "Redis 地址 (redis.embed=false 时生效)"},
		{Name: "redis-embed", Default: "", Brief: "内嵌 Redis 开关 true|false; 缺省: sqlite= true, mysql= false"},
		{Name: "jwt-secret", Default: "", Brief: "JWT 签名密钥 (>=32 位); 不传则随机生成"},
		{Name: "totp-key", Default: "", Brief: "TOTP 主密钥 (base64 32 字节); 不传则随机生成"},
		{Name: "force", Orphan: true, Brief: "覆盖已存在的 config.yaml"},
	},
	Func: runInstall,
}

func init() {
	if err := Main.AddCommand(&Install); err != nil {
		panic(err)
	}
}

// configTemplatePath 磁盘配置模板路径 (非 bindata 构建的回退来源, 相对工作目录)。
const (
	configTemplatePath     = "manifest/config/config.yaml.default"
	configDemoTemplatePath = "manifest/config/config.demo.yaml"
)

// configOutPath install 生成的配置文件路径 (相对工作目录)。
// gcfg 默认在 工作目录与可执行文件目录 的 manifest/config 下查找 config.yaml。
const configOutPath = "manifest/config/config.yaml"

// runInstall 生成 config.yaml 并创建运行目录。
func runInstall(ctx context.Context, parser *gcmd.Parser) error {
	out, err := filepath.Abs(configOutPath)
	if err != nil {
		return err
	}
	if gfile.Exists(out) && !optPassed(parser, "force") {
		return gerror.Newf("配置文件已存在: %s (覆盖请加 --force)", out)
	}

	jwtSecret := parser.GetOpt("jwt-secret").String()
	if jwtSecret == "" {
		if jwtSecret, err = randomHex32(); err != nil {
			return gerror.Wrap(err, "生成随机 jwt.secret 失败")
		}
	}
	if len(jwtSecret) < 32 {
		return gerror.Newf("jwt.secret 长度不足: 当前 %d 字符, 至少需要 32 位随机字符", len(jwtSecret))
	}

	totpKey := parser.GetOpt("totp-key").String()
	if totpKey == "" {
		if totpKey, err = randomBase64_32(); err != nil {
			return gerror.Wrap(err, "生成随机 TOTP 主密钥失败")
		}
	}

	dbType, err := resolveDBType(parser)
	if err != nil {
		return err
	}
	repl := map[string]string{
		"${INSTALL_JWT_SECRET}":      jwtSecret,
		"${INSTALL_TOTP_MASTER_KEY}": totpKey,
	}
	if dbType == "mysql" {
		repl["${INSTALL_DB_HOST}"] = parser.GetOpt("db-host", "127.0.0.1").String()
		repl["${INSTALL_DB_PORT}"] = parser.GetOpt("db-port", "3306").String()
		repl["${INSTALL_DB_USER}"] = parser.GetOpt("db-user", "root").String()
		repl["${INSTALL_DB_PASS}"] = parser.GetOpt("db-pass").String()
		repl["${INSTALL_DB_NAME}"] = parser.GetOpt("db-name", "hinay_admin").String()
		repl["${INSTALL_REDIS_ADDR}"] = parser.GetOpt("redis-addr", "127.0.0.1:6379").String()
		repl["${INSTALL_REDIS_EMBED}"] = resolveRedisEmbed(parser, false)
	} else {
		repl["${INSTALL_DB_FILE}"] = parser.GetOpt("db-file", "data/hinay.db").String()
		repl["${INSTALL_REDIS_EMBED}"] = resolveRedisEmbed(parser, true)
	}
	if err = generateConfig(out, dbType, repl); err != nil {
		return err
	}

	fmt.Printf("配置文件已生成: %s (数据库: %s)\n", out, dbType)
	if dbType == "sqlite" {
		fmt.Printf("零依赖模式: 首次启动将自动建库 (%s) 并初始化表结构与种子数据。\n", repl["${INSTALL_DB_FILE}"])
	} else {
		fmt.Println("下一步: 先初始化数据库表结构与种子数据 (见 manifest/sql/init.sql), 再启动服务。")
	}
	fmt.Printf("启动: ./%s\n", filepath.Base(os.Args[0]))
	return nil
}

// resolveDBType 决定生成哪种配置: 显式 --db-type 优先; 否则传了任一
// --db-* 连接参数按 mysql, 都不带按 sqlite (零依赖演示)。
func resolveDBType(parser *gcmd.Parser) (string, error) {
	t := strings.ToLower(parser.GetOpt("db-type").String())
	if t == "" {
		t = "sqlite"
		for _, k := range []string{"db-host", "db-port", "db-user", "db-pass", "db-name"} {
			if _, ok := parser.GetOptAll()[k]; ok {
				t = "mysql"
				break
			}
		}
	}
	if t != "sqlite" && t != "mysql" {
		return "", gerror.Newf("--db-type 仅支持 sqlite|mysql, 当前: %s", t)
	}
	return t, nil
}

// resolveRedisEmbed 解析 redis.embed: 显式 --redis-embed 优先, 否则按模板默认。
func resolveRedisEmbed(parser *gcmd.Parser, def bool) string {
	v := strings.ToLower(parser.GetOpt("redis-embed").String())
	if v == "" {
		if def {
			return "true"
		}
		return "false"
	}
	if v != "true" && v != "false" {
		return "false"
	}
	return v
}

// generateConfig 按替换表渲染配置模板并落盘 (0600), 同时创建本地上传目录。
// 供 install 命令与 main 首次启动自动生成共用。
func generateConfig(out, dbType string, repl map[string]string) error {
	tpl, err := loadConfigTemplate(dbType)
	if err != nil {
		return err
	}
	content := tpl
	for k, v := range repl {
		content = strings.ReplaceAll(content, k, v)
	}
	// 模板演进后占位符清单以正则为事实源: 有残留说明模板新增了未接线的占位符。
	if left := installPlaceholderRe.FindString(content); left != "" {
		return gerror.Newf("配置模板存在未替换的占位符 %s, 请升级 install 命令参数清单", left)
	}

	// 0600: 配置文件含数据库密码与签名密钥, 不允许组/其他用户读。
	if err = os.MkdirAll(filepath.Dir(out), 0o755); err != nil {
		return err
	}
	if err = os.WriteFile(out, []byte(content), 0o600); err != nil {
		return err
	}
	// 本地文件存储的上传根目录 (bindata 单二进制部署时磁盘上唯一需要的运行目录)。
	return os.MkdirAll(filepath.Join(filepath.Dir(out), "..", "..", "resource", "upload"), 0o755)
}

// ensureConfig main 首次启动时若无配置文件, 按零依赖演示默认值 (SQLite + 内嵌 Redis,
// 密钥随机生成) 自动生成一份, 方便后续手工编辑; 已有配置绝不触碰。
func ensureConfig(ctx context.Context) error {
	if g.Cfg().Available(ctx) {
		return nil
	}
	out, err := filepath.Abs(configOutPath)
	if err != nil {
		return err
	}
	jwtSecret, err := randomHex32()
	if err != nil {
		return gerror.Wrap(err, "生成随机 jwt.secret 失败")
	}
	totpKey, err := randomBase64_32()
	if err != nil {
		return gerror.Wrap(err, "生成随机 TOTP 主密钥失败")
	}
	repl := map[string]string{
		"${INSTALL_DB_FILE}":         "data/hinay.db",
		"${INSTALL_REDIS_EMBED}":     "true",
		"${INSTALL_JWT_SECRET}":      jwtSecret,
		"${INSTALL_TOTP_MASTER_KEY}": totpKey,
	}
	if err = generateConfig(out, "sqlite", repl); err != nil {
		return err
	}
	g.Log().Warningf(ctx, "首次启动: 已生成零依赖演示配置 %s (SQLite + 内嵌 Redis, jwt.secret/TOTP 主密钥已随机); 生产部署请执行 ./%s install --db-type=mysql ... --force 重新生成", out, filepath.Base(os.Args[0]))
	return nil
}

// loadConfigTemplate 读取配置模板: bindata 构建用内嵌拷贝, 否则读磁盘默认模板。
func loadConfigTemplate(dbType string) (string, error) {
	if dbType == "sqlite" {
		if len(packed.DemoConfig) > 0 {
			return string(packed.DemoConfig), nil
		}
		if !gfile.Exists(configDemoTemplatePath) {
			return "", gerror.Newf("未找到配置模板 %s, 请在 server/ 目录下运行, 或使用 bindata 构建的二进制", configDemoTemplatePath)
		}
		return gfile.GetContents(configDemoTemplatePath), nil
	}
	if len(packed.DefaultConfig) > 0 {
		return string(packed.DefaultConfig), nil
	}
	if !gfile.Exists(configTemplatePath) {
		return "", gerror.Newf("未找到配置模板 %s, 请在 server/ 目录下运行, 或使用 bindata 构建的二进制", configTemplatePath)
	}
	return gfile.GetContents(configTemplatePath), nil
}

// optPassed 判断无值开关 (Orphan) 是否被传入 —— gcmd 对孤儿选项写空串, 存在即为开启。
func optPassed(parser *gcmd.Parser, name string) bool {
	_, ok := parser.GetOptAll()[name]
	return ok
}

// randomHex32 生成 64 位十六进制随机串 (32 字节, 满足 jwt.secret 最小长度)。
func randomHex32() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// randomBase64_32 生成 base64 编码的 32 字节随机串 (TOTP AES-256-GCM 主密钥格式)。
func randomBase64_32() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(b), nil
}
