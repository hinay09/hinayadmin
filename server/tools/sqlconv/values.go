// Package values 提供 INSERT ... VALUES 行值解析, 供 NOT EXISTS 幂等改写
// (mssql/oracle/dm 无 INSERT IGNORE/ON CONFLICT, 需要逐值定位主键)。
package main

import (
	"fmt"
	"strings"
)

// parseColumnList 解析 INSERT 语句的列清单 `("c1","c2",...)` 或 (`c1`,`c2`)。
func parseColumnList(s string) ([]string, error) {
	s = strings.TrimSpace(s)
	if !strings.HasPrefix(s, "(") {
		return nil, fmt.Errorf("列清单缺少左括号: %.60s", s)
	}
	depth, end := 0, -1
	for i, ch := range s {
		switch ch {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				end = i
			}
		}
		if end >= 0 {
			break
		}
	}
	if end < 0 {
		return nil, fmt.Errorf("列清单括号不闭合: %.60s", s)
	}
	parts := strings.Split(s[1:end], ",")
	cols := make([]string, 0, len(parts))
	for _, p := range parts {
		c := strings.TrimSpace(p)
		c = strings.Trim(c, "`\"")
		if c == "" {
			return nil, fmt.Errorf("列清单存在空列名: %.60s", s)
		}
		cols = append(cols, c)
	}
	return cols, nil
}

// parseValuesRows 解析 VALUES 后的行组文本 "(v1,v2),(v3,v4)" 为逐值二维切片。
// 字符串仅识别两个单引号的双写转义 (本仓库基线无反斜杠转义, sqlconv 已校验);
// 值内不允许未加引号的嵌套括号 (基线数据为纯字面量)。
// 行间允许整行 -- 注释 (init.sql 在 VALUES 行组间穿插注释)。
func parseValuesRows(s string) ([][]string, error) {
	var kept []string
	for _, line := range strings.Split(s, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "--") {
			continue
		}
		kept = append(kept, line)
	}
	s = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(strings.Join(kept, "\n")), ";"))
	var rows [][]string
	var cur []string
	var val strings.Builder
	inStr := false
	depth := 0
	flush := func() {
		cur = append(cur, strings.TrimSpace(val.String()))
		val.Reset()
	}
	runes := []rune(s)
	for i := 0; i < len(runes); i++ {
		ch := runes[i]
		if inStr {
			val.WriteRune(ch)
			if ch == '\'' {
				if i+1 < len(runes) && runes[i+1] == '\'' {
					val.WriteRune(runes[i+1])
					i++
				} else {
					inStr = false
				}
			}
			continue
		}
		switch ch {
		case '\'':
			inStr = true
			val.WriteRune(ch)
		case '(':
			depth++
			if depth > 1 {
				return nil, fmt.Errorf("VALUES 值含未加引号的嵌套括号, 拒绝解析: %.80s", s)
			}
			cur = nil
			val.Reset()
		case ')':
			depth--
			if depth == 0 {
				flush()
				rows = append(rows, cur)
			}
		case ',':
			if depth == 1 {
				flush()
			}
			// depth==0: 行间分隔逗号, 忽略
		default:
			val.WriteRune(ch)
		}
	}
	if inStr || depth != 0 {
		return nil, fmt.Errorf("VALUES 括号/引号不闭合: %.80s", s)
	}
	if len(rows) == 0 {
		return nil, fmt.Errorf("VALUES 为空: %.80s", s)
	}
	return rows, nil
}
