package cmd

import (
	"archive/zip"
	"context"
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcmd"

	// MySQL 直连驱动 (dump 走 database/sql, 绕开 gdb/ormfill 钩子 ——
	// 备份要看到全量数据, 包括多租户开启时非平台租户的行)。
	_ "github.com/go-sql-driver/mysql"

	"hinay.cn/admin/internal/packed"
)

// Dump 备份导出 (参考 Gitea dump): 数据库全量数据 + 上传资源 + 配置快照打包 zip。
// 支持 sqlite / mysql; 数据经 database/sql 直连导出 (非 gdb), 不经过 ormfill 钩子。
var Dump = gcmd.Command{
	Name:  "dump",
	Usage: "main dump [--file=xx.zip] [--skip-db] [--skip-resource] [--skip-config]",
	Brief: "备份导出: 数据库 + 上传资源文件 + 配置快照打包为 zip",
	Description: `把数据库全量数据 (schema + 各表 INSERT)、resource/upload 上传文件、
manifest/config/config.yaml 打包导出, 用于迁移与离线备份。
⚠️ 产物含数据库密码与签名密钥等敏感信息, 请妥善保管。
恢复: 准备空库 -> 先执行包内 db/schema.sql -> 再执行 db/data.sql -> 还原 resource/upload。`,
	Arguments: []gcmd.Argument{
		{Name: "file", Short: "f", Default: "", Brief: "输出 zip 路径 (缺省 hinay-dump-<时间戳>.zip)"},
		{Name: "skip-db", Orphan: true, Brief: "不导出数据库"},
		{Name: "skip-resource", Orphan: true, Brief: "不导出 resource/upload"},
		{Name: "skip-config", Orphan: true, Brief: "不导出 config.yaml"},
	},
	Func: runDump,
}

func init() {
	if err := Main.AddCommand(&Dump); err != nil {
		panic(err)
	}
}

// insertBatchRows 每条 INSERT 携带的最大行数。
const insertBatchRows = 200

func runDump(ctx context.Context, parser *gcmd.Parser) error {
	out := parser.GetOpt("file").String()
	if out == "" {
		out = fmt.Sprintf("hinay-dump-%s.zip", time.Now().Format("20060102-150405"))
	}
	f, err := os.Create(out)
	if err != nil {
		return err
	}
	defer f.Close()
	zw := zip.NewWriter(f)
	defer zw.Close()

	// 元信息
	dbType := strings.ToLower(g.Cfg().MustGet(ctx, "database.default.type", "").String())
	writeZipText(zw, "meta.txt", fmt.Sprintf(
		"hinay-admin dump\ncreated_at: %s\ndb.type: %s\n恢复: 空库先执行 db/schema.sql, 再执行 db/data.sql, 最后还原 resource/upload 与按需参考 config/config.yaml。\n",
		time.Now().Format(time.RFC3339), dbType))

	// 配置快照 (含密钥, 默认导出并显式告警)
	if !optPassed(parser, "skip-config") {
		if b, rerr := os.ReadFile(configOutPath); rerr == nil {
			if werr := writeZipBytes(zw, "config/config.yaml", b); werr != nil {
				return werr
			}
			fmt.Println("⚠️  已导出 config/config.yaml —— 包含数据库密码与签名密钥, 请妥善保管备份包")
		} else {
			g.Log().Warningf(ctx, "config.yaml 不存在, 跳过配置导出: %v", rerr)
		}
	}

	// 上传资源
	if !optPassed(parser, "skip-resource") {
		n, werr := dumpResource(zw)
		if werr != nil {
			return werr
		}
		fmt.Printf("资源文件: %d 个 (resource/upload)\n", n)
	}

	// 数据库
	if !optPassed(parser, "skip-db") {
		if err = dumpDB(ctx, zw, dbType); err != nil {
			return err
		}
	}

	fmt.Printf("备份完成: %s\n", out)
	return nil
}

// dumpResource 打包 resource/upload 下的全部文件, 返回文件数。
func dumpResource(zw *zip.Writer) (int, error) {
	root := uploadRoot
	if _, err := os.Stat(root); err != nil {
		return 0, nil // 无上传目录, 正常跳过
	}
	n := 0
	err := filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() {
			return err
		}
		rel, rerr := filepath.Rel(".", p)
		if rerr != nil {
			return rerr
		}
		w, cerr := zw.Create(filepath.ToSlash(rel))
		if cerr != nil {
			return cerr
		}
		b, rerr := os.ReadFile(p)
		if rerr != nil {
			return rerr
		}
		if _, werr := w.Write(b); werr != nil {
			return werr
		}
		n++
		return nil
	})
	return n, err
}

// dumpDB 导出当前库: schema.sql (对应方言基线) + data.sql (全表 INSERT)。
func dumpDB(ctx context.Context, zw *zip.Writer, dbType string) error {
	db, err := openRawDB(ctx, dbType)
	if err != nil {
		return err
	}
	defer db.Close()

	schema, err := loadSchemaSQL(dbType)
	if err != nil {
		return err
	}
	if err = writeZipText(zw, "db/schema.sql", schema); err != nil {
		return err
	}

	tables, err := listTables(ctx, db, dbType)
	if err != nil {
		return err
	}
	w, err := zw.Create("db/data.sql")
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "-- hinay-admin 数据导出 (db.type=%s, %s)\n", dbType, time.Now().Format(time.RFC3339))
	fmt.Fprintf(w, "-- 恢复: 在已执行 schema.sql 的空库上执行本文件。\n\n")
	total := 0
	for _, t := range tables {
		n, derr := dumpTable(ctx, db, w, t)
		if derr != nil {
			return gerror.Wrapf(derr, "导出表 %s 失败", t)
		}
		total += n
	}
	fmt.Printf("数据库: %d 张表, %d 行数据\n", len(tables), total)
	return nil
}

// openRawDB 按配置直连数据库 (绕开 gdb/ormfill 钩子 —— 备份需要全量数据)。
func openRawDB(ctx context.Context, dbType string) (*sql.DB, error) {
	cfg := g.Cfg()
	switch dbType {
	case "sqlite":
		name := cfg.MustGet(ctx, "database.default.name", "data/hinay.db").String()
		return sql.Open("sqlite", name)
	case "mysql":
		var (
			host = cfg.MustGet(ctx, "database.default.host", "127.0.0.1").String()
			port = cfg.MustGet(ctx, "database.default.port", "3306").String()
			user = cfg.MustGet(ctx, "database.default.user", "root").String()
			pass = cfg.MustGet(ctx, "database.default.pass", "").String()
			name = cfg.MustGet(ctx, "database.default.name", "hinay_admin").String()
		)
		dsn := fmt.Sprintf("%s:%s@tcp(%s:%s)/%s?charset=utf8mb4&timeout=10s", user, pass, host, port, name)
		return sql.Open("mysql", dsn)
	default:
		return nil, gerror.Newf("dump 暂不支持数据库类型 %q (当前支持 sqlite/mysql)", dbType)
	}
}

// loadSchemaSQL 读取对应方言的建库基线 (bindata 内嵌优先, 否则磁盘文件)。
func loadSchemaSQL(dbType string) (string, error) {
	switch dbType {
	case "sqlite":
		if len(packed.InitSQLiteSQL) > 0 {
			return string(packed.InitSQLiteSQL), nil
		}
		b, err := os.ReadFile("manifest/sql/init.sqlite.sql")
		if err != nil {
			return "", gerror.Newf("读取 sqlite 基线失败: %v", err)
		}
		return string(b), nil
	case "mysql":
		var b []byte
		if len(packed.InitMySQLSQL) > 0 {
			b = packed.InitMySQLSQL
		} else {
			var err error
			if b, err = os.ReadFile("manifest/sql/init.sql"); err != nil {
				return "", gerror.Newf("读取 mysql 基线 manifest/sql/init.sql 失败: %v", err)
			}
		}
		// 剥离 CREATE DATABASE / USE: 恢复目标库由用户自行创建选定,
		// 否则会把 schema 建到基线写死的库名里 (错库恢复事故)。
		return stripDatabaseDirectives(string(b)), nil
	default:
		return "", gerror.Newf("dump 暂不支持数据库类型 %q", dbType)
	}
}

// stripDatabaseDirectives 移除 CREATE DATABASE 与 USE 语句 (含多行 CREATE 块)。
func stripDatabaseDirectives(text string) string {
	var out []string
	skipping := false
	for _, line := range strings.Split(text, "\n") {
		t := strings.TrimSpace(line)
		upper := strings.ToUpper(t)
		switch {
		case skipping:
			if strings.HasSuffix(t, ";") {
				skipping = false
			}
		case strings.HasPrefix(upper, "CREATE DATABASE"):
			if !strings.HasSuffix(t, ";") {
				skipping = true
			}
		case strings.HasPrefix(upper, "USE "):
			// 丢弃
		default:
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

// listTables 列出全部业务表。
func listTables(ctx context.Context, db *sql.DB, dbType string) ([]string, error) {
	var query string
	switch dbType {
	case "sqlite":
		query = "SELECT name FROM sqlite_master WHERE type='table' AND name NOT LIKE 'sqlite_%' ORDER BY name"
	default: // mysql
		query = "SELECT table_name FROM information_schema.tables WHERE table_schema = DATABASE() AND table_type='BASE TABLE' ORDER BY table_name"
	}
	rows, err := db.QueryContext(ctx, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var t string
		if err = rows.Scan(&t); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// dumpTable 导出单表数据为批量 INSERT, 返回行数。
func dumpTable(ctx context.Context, db *sql.DB, w interface{ Write([]byte) (int, error) }, table string) (int, error) {
	rows, err := db.QueryContext(ctx, "SELECT * FROM `"+table+"`")
	if err != nil {
		return 0, err
	}
	defer rows.Close()
	colTypes, err := rows.ColumnTypes()
	if err != nil {
		return 0, err
	}
	cols, err := rows.Columns()
	if err != nil {
		return 0, err
	}

	fmt.Fprintf(w, "-- TABLE: %s\n", table)
	n := 0
	var batch []string
	flush := func() error {
		if len(batch) == 0 {
			return nil
		}
		// REPLACE INTO: schema.sql 自带种子数据, 恢复时以导出行为准覆盖
		// (种子行的运行时修改不丢失), mysql/sqlite 语义一致。
		_, werr := fmt.Fprintf(w, "REPLACE INTO `%s` (`%s`) VALUES\n%s;\n\n",
			table, strings.Join(cols, "`,`"), strings.Join(batch, ",\n"))
		batch = batch[:0]
		return werr
	}

	for rows.Next() {
		raw := make([]sql.RawBytes, len(cols))
		ptrs := make([]any, len(cols))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err = rows.Scan(ptrs...); err != nil {
			return 0, err
		}
		vals := make([]string, len(cols))
		for i, b := range raw {
			vals[i] = sqlLiteral(b, colTypes[i].DatabaseTypeName())
		}
		batch = append(batch, "("+strings.Join(vals, ",")+")")
		n++
		if len(batch) >= insertBatchRows {
			if err = flush(); err != nil {
				return 0, err
			}
		}
	}
	if err = rows.Err(); err != nil {
		return 0, err
	}
	return n, flush()
}

// sqlLiteral 把扫描值格式化为 SQL 字面量: NULL / 数字原样 / 其余按字符串 ” 双写转义,
// 非 UTF-8 (二进制) 用十六进制字面量 (mysql/sqlite 均支持 X'..')。
func sqlLiteral(b sql.RawBytes, dbTypeName string) string {
	if b == nil {
		return "NULL"
	}
	t := strings.ToUpper(dbTypeName)
	if strings.Contains(t, "INT") || strings.Contains(t, "DECIMAL") ||
		strings.Contains(t, "NUMERIC") || strings.Contains(t, "FLOAT") ||
		strings.Contains(t, "DOUBLE") || strings.Contains(t, "REAL") {
		return string(b)
	}
	if strings.Contains(t, "BLOB") || strings.Contains(t, "BINARY") || !utf8.Valid(b) {
		return fmt.Sprintf("X'%x'", b)
	}
	return "'" + strings.ReplaceAll(string(b), "'", "''") + "'"
}

// writeZipText / writeZipBytes 写入文本条目。
func writeZipText(zw *zip.Writer, name, text string) error {
	return writeZipBytes(zw, name, []byte(text))
}

func writeZipBytes(zw *zip.Writer, name string, b []byte) error {
	w, err := zw.Create(name)
	if err != nil {
		return err
	}
	_, err = w.Write(b)
	return err
}
