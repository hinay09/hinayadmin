// Command sqlconv 把 manifest/sql/init.sql (MySQL 基线) 转换为目标方言基线。
//
// 用法:
//
//	sqlconv -dialect sqlite   # manifest/sql/init.sqlite.sql (唯一经临时库回放实测的方言)
//	sqlconv -dialect pgsql    # manifest/sql/init.pgsql.sql
//	sqlconv -dialect mssql|oracle|dm
//
// 产物头部有醒目声明: sqlite 经回放验证; 其余方言按公开语法文档实现, 未经真实实例
// 回放, 使用前请在目标库验证。转换规则见 dialect.go / convert.go, 解析失败会
// 非零退出并指出语句位置 (构建期暴露, 不会静默产出半成品)。
package main

import (
	"bufio"
	"context"
	"database/sql"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	// glebarez 驱动名 "sqlite" (与 contrib 驱动底层一致, 纯 Go 无 CGO)。
	_ "github.com/glebarez/go-sqlite"

	"hinay.cn/admin/internal/dbinit"
)

func main() {
	dialect := flag.String("dialect", "sqlite", "目标方言: sqlite|pgsql|mssql|oracle|dm")
	in := flag.String("in", "manifest/sql/init.sql", "MySQL 基线输入")
	out := flag.String("out", "", "输出路径 (缺省 manifest/sql/init.<dialect>.sql)")
	flag.Parse()

	spec := dialects[*dialect]
	if spec == nil {
		names := make([]string, 0, len(dialects))
		for n := range dialects {
			names = append(names, n)
		}
		sort.Strings(names)
		fatal("不支持的目标方言 %q (可选: %s)", *dialect, strings.Join(names, "|"))
	}
	if *out == "" {
		*out = fmt.Sprintf("manifest/sql/init.%s.sql", *dialect)
	}

	text, err := os.ReadFile(*in)
	if err != nil {
		fatal("读取输入失败: %v", err)
	}
	conv := newConverter(spec)
	body, err := conv.convertFile(splitStatements(string(text)))
	if err != nil {
		fatal("转换失败: %v", err)
	}

	var b strings.Builder
	b.WriteString("-- ============================================================\n")
	b.WriteString("-- Hinay Admin " + spec.name + " 基线 (由 tools/sqlconv 从 init.sql 自动转换, 请勿手改)\n")
	if spec.name == "sqlite" {
		b.WriteString("-- 用途: bindata 单二进制零依赖演示 —— 首次启动自动建库 (internal/dbinit)。\n")
		b.WriteString("-- 本产物经临时 sqlite 库全量回放验证 (语法+幂等)。\n")
	} else {
		b.WriteString("-- ⚠️ 未经真实 " + spec.name + " 实例回放验证 (按公开语法文档实现), 使用前请在目标库验证。\n")
	}
	b.WriteString("-- 重新生成: make gen-sql DIALECT=" + spec.name + "\n")
	b.WriteString("-- ============================================================\n\n")
	b.WriteString(body)

	if err = os.WriteFile(*out, []byte(b.String()), 0o644); err != nil {
		fatal("写出失败: %v", err)
	}
	fmt.Printf(">> 转换完成: %s\n", *out)

	// 回放验证仅 sqlite (无外部实例依赖); 其余方言依赖目标库, 本地不做。
	if spec.name == "sqlite" {
		if err = verifySQLite(*out); err != nil {
			fatal("回放验证失败: %v", err)
		}
		fmt.Println(">> 回放验证通过 (临时 sqlite 库全量执行成功)")
	}
}

func fatal(format string, args ...any) {
	fmt.Fprintf(os.Stderr, "sqlconv: "+format+"\n", args...)
	os.Exit(1)
}

// splitStatements 按行切分: 语句以行尾 ; 结束; 注释行随语句保留。
// 行尾 ; 判定须感知引号 —— 种子数据的字符串字面量可跨行且行内可含 ;
// (如 ai_agent system_prompt), 字符串未闭合时的行尾 ; 不是语句结束。
// 字符串仅识别两个单引号的双写转义 (本仓库基线无反斜杠转义, values.go 已校验)。
func splitStatements(text string) []string {
	var stmts []string
	var cur strings.Builder
	inStr := false
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(make([]byte, 1024*1024), 1024*1024)
	for sc.Scan() {
		line := sc.Text()
		cur.WriteString(line)
		cur.WriteString("\n")
		runes := []rune(line)
		for i := 0; i < len(runes); i++ {
			if runes[i] != '\'' {
				continue
			}
			if inStr && i+1 < len(runes) && runes[i+1] == '\'' {
				i++ // 双写转义, 不切状态
				continue
			}
			inStr = !inStr
		}
		if !inStr && strings.HasSuffix(strings.TrimRight(line, " \t"), ";") {
			stmts = append(stmts, strings.TrimSpace(cur.String()))
			cur.Reset()
		}
	}
	if rest := strings.TrimSpace(cur.String()); rest != "" {
		stmts = append(stmts, rest)
	}
	return stmts
}

// verifySQLite 把转换产物在临时 sqlite 库全量回放两次 (验证语法与幂等)。
func verifySQLite(path string) error {
	text, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "sqlconv-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	db, err := sql.Open("sqlite", filepath.Join(dir, "check.db"))
	if err != nil {
		return err
	}
	defer db.Close()
	for round := 0; round < 2; round++ {
		if err = dbinit.ExecStatements(context.Background(), db, string(text)); err != nil {
			return fmt.Errorf("第 %d 轮回放: %w", round+1, err)
		}
	}
	var n int
	if err = db.QueryRow("SELECT COUNT(*) FROM sqlite_master WHERE type='table'").Scan(&n); err != nil {
		return err
	}
	if n < 30 {
		return fmt.Errorf("建表数量异常: %d", n)
	}
	return nil
}
