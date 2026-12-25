// Package dbinit SQLite 首启动自动建库: 单二进制零依赖演示场景下,
// database.default.type=sqlite 且库内无业务表时, 执行 SQLite 基线
// (manifest/sql/init.sqlite.sql, tools/sqlconv 从 MySQL 基线自动转换;
// bindata 构建用内嵌拷贝)。基线幂等 (IF NOT EXISTS / INSERT OR IGNORE),
// MySQL 等其他库不做任何事 (新装走 make initdb)。
package dbinit

import (
	"context"
	"database/sql"
	"os"
	"path/filepath"
	"strings"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"

	// glebarez (contrib sqlite 驱动底层, 纯 Go 无 CGO) —— 初始化走 database/sql
	// 直连, 有意绕开 gdb: ormfill 驱动钩子对隔离表的裸 DDL/DML fail-close。
	_ "github.com/glebarez/go-sqlite"

	"hinay.cn/admin/internal/packed"
)

// StmtMarker SQL 文件内的语句分隔标记行 (sqlconv 生成, 避免脆弱的分号解析)。
const StmtMarker = "-- @@stmt@@"

// sqliteBaselinePath 磁盘基线路径 (非 bindata 构建的回退来源, 相对工作目录)。
const sqliteBaselinePath = "manifest/sql/init.sqlite.sql"

// Ensure 按需初始化 SQLite 库: 仅在 type=sqlite 且 sys_user 表不存在时执行基线。
func Ensure(ctx context.Context) error {
	cfg := g.Cfg()
	dbType := strings.ToLower(cfg.MustGet(ctx, "database.default.type").String())
	if dbType != "sqlite" {
		return nil
	}
	dbName := cfg.MustGet(ctx, "database.default.name", "data/hinay.db").String()
	// sqlite 不会自动创建库文件的父目录 (:memory: 与纯文件名单独放行)。
	if dir := parentDir(dbName); dir != "" {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return gerror.Wrapf(err, "创建 sqlite 库目录 %s 失败", dir)
		}
	}
	raw, err := sql.Open("sqlite", dbName)
	if err != nil {
		return gerror.Wrapf(err, "打开 sqlite 库 %s 失败", dbName)
	}
	defer raw.Close()

	// sqlite_master 是系统编目, 也必须用直连查 —— ormfill 对未知表名 fail-close。
	var n int
	if err = raw.QueryRowContext(ctx,
		"SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='sys_user'").Scan(&n); err != nil {
		return gerror.Wrap(err, "检查 sqlite 库初始化状态失败")
	}
	if n > 0 {
		return nil
	}

	text, err := loadBaseline()
	if err != nil {
		return err
	}
	g.Log().Info(ctx, "sqlite 库为空, 执行基线初始化 (表结构+种子数据)...")
	if err = ExecStatements(ctx, raw, text); err != nil {
		return gerror.Wrap(err, "sqlite 基线初始化失败")
	}
	g.Log().Info(ctx, "sqlite 基线初始化完成")
	return nil
}

// ExecStatements 按 StmtMarker 标记切分并逐条执行 SQL 文本。
// 供 dbinit 与 tools/sqlconv 的回放验证共用 (database/sql 级别, 绕过 ORM 钩子)。
func ExecStatements(ctx context.Context, db *sql.DB, text string) error {
	for _, stmt := range strings.Split(text, "\n"+StmtMarker) {
		stmt = strings.TrimSpace(stmt)
		if stmt == "" {
			continue
		}
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			preview := strings.ReplaceAll(stmt, "\n", " ")
			if len(preview) > 160 {
				preview = preview[:160]
			}
			return gerror.Newf("执行失败: %v\n语句: %s", err, preview)
		}
	}
	return nil
}

// loadBaseline 读取 SQLite 基线: bindata 构建用内嵌拷贝, 否则读磁盘文件。
func loadBaseline() (string, error) {
	if len(packed.InitSQLiteSQL) > 0 {
		return string(packed.InitSQLiteSQL), nil
	}
	b, err := os.ReadFile(sqliteBaselinePath)
	if err != nil {
		return "", gerror.Newf("未找到 SQLite 基线 %s, 请执行 make gen-sqlite-sql 生成 (或使用 bindata 构建)", sqliteBaselinePath)
	}
	return string(b), nil
}

// parentDir 提取 sqlite 库文件路径的父目录; :memory: / file: DSN / 纯文件名返回空。
func parentDir(name string) string {
	if name == "" || name == ":memory:" || strings.HasPrefix(name, "file:") {
		return ""
	}
	dir := filepath.Dir(name)
	if dir == "." {
		return ""
	}
	return dir
}
