package main

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	reCreateTable = regexp.MustCompile("^CREATE TABLE IF NOT EXISTS `([a-z0-9_]+)`")
	reDropTable   = regexp.MustCompile("^DROP TABLE IF EXISTS `([a-z0-9_]+)`;?$")
	reAutoIncCol  = regexp.MustCompile("^`id`\\s+BIGINT UNSIGNED (NOT NULL )?AUTO_INCREMENT( PRIMARY KEY)?")
	rePKId        = regexp.MustCompile("^PRIMARY KEY \\(`id`\\),?$")
	rePKComposite = regexp.MustCompile("^PRIMARY KEY (\\(.+\\)),?$")
	reUniqueKey   = regexp.MustCompile("^UNIQUE KEY `([a-z0-9_]+)`\\s*(\\(.*\\)),?$")
	reIndexKey    = regexp.MustCompile("^KEY `([a-z0-9_]+)`\\s*(\\(.*\\)),?$")
	reTableTail   = regexp.MustCompile("^\\)\\s*ENGINE=.*$")
	reTailComment = regexp.MustCompile("COMMENT='([^']*)'\\s*;?$")
	reColComment  = regexp.MustCompile("\\s+COMMENT\\s+'([^']*)'")
	reOnUpdate    = regexp.MustCompile("\\s+ON UPDATE CURRENT_TIMESTAMP")
	reColName     = regexp.MustCompile("^`([a-z0-9_]+)`\\s+")
	reInsertHead  = regexp.MustCompile(`(?is)INSERT IGNORE INTO ` + "`" + `([a-z0-9_]+)` + "`" + `\s*(\([^)]*\))\s*(VALUES|SELECT)(.*)$`)
	reForbidden   = regexp.MustCompile(`(?i)AUTO_INCREMENT|ENGINE\s*=|ON UPDATE|INSERT IGNORE|CHARSET|COLLATE|COMMENT\s+'`)
)

// tableMeta 建表语句提取的元信息 (幂等改写所需)。
type tableMeta struct {
	pkCols       []string
	colComments  [][2]string
	tableComment string
	indexes      [][2]string // (name, cols)
}

// converter 单方言两趟转换器: 第一趟收集建表元信息, 第二趟产出。
type converter struct {
	spec   *dialectSpec
	tables map[string]*tableMeta
}

func newConverter(spec *dialectSpec) *converter {
	return &converter{spec: spec, tables: map[string]*tableMeta{}}
}

// convertFile 整文件转换: stmts 为 splitStatements 结果。
func (c *converter) convertFile(stmts []string) (string, error) {
	// 第一趟: 收集建表元信息。
	for _, st := range stmts {
		_, sqlLines := splitComments(st)
		if len(sqlLines) > 0 && reCreateTable.MatchString(strings.TrimSpace(sqlLines[0])) {
			if _, err := c.parseCreateTable(sqlLines); err != nil {
				return "", err
			}
		}
	}
	// 第二趟: 产出。
	var b strings.Builder
	for _, st := range stmts {
		out, keep, err := c.convertStatement(st)
		if err != nil {
			return "", err
		}
		if !keep {
			continue
		}
		// 残留检查只扫 SQL 行: init.sql 的中文注释常出现 "INSERT IGNORE 幂等" 等
		// 字样 (如 sys_api 种子段), 注释原样保留是正常行为, 不属于方言残留。
		var sqlOnly strings.Builder
		for _, line := range strings.Split(out, "\n") {
			if strings.HasPrefix(strings.TrimSpace(line), "--") {
				continue
			}
			sqlOnly.WriteString(line)
			sqlOnly.WriteString("\n")
		}
		if bad := reForbidden.FindString(sqlOnly.String()); bad != "" {
			return "", fmt.Errorf("转换结果残留 MySQL 方言标记 %q:\n%.300s", bad, out)
		}
		b.WriteString(out)
		b.WriteString("\n\n")
	}
	return b.String(), nil
}

// splitComments 分离前置注释行与 SQL 行。
func splitComments(st string) (comments []string, sqlLines []string) {
	for _, line := range strings.Split(st, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "--") {
			comments = append(comments, t)
			continue
		}
		if t != "" {
			sqlLines = append(sqlLines, line)
		}
	}
	return
}

// convertStatement 转换单条语句; keep=false 整条丢弃。
func (c *converter) convertStatement(st string) (string, bool, error) {
	comments, sqlLines := splitComments(st)
	if len(sqlLines) == 0 {
		return "", false, nil
	}
	head := strings.ToUpper(strings.TrimSpace(sqlLines[0]))
	switch {
	case strings.HasPrefix(head, "SET NAMES"),
		strings.HasPrefix(head, "CREATE DATABASE"),
		strings.HasPrefix(head, "USE "):
		return "", false, nil
	case reDropTable.MatchString(strings.TrimSpace(strings.Join(sqlLines, " "))):
		m := reDropTable.FindStringSubmatch(strings.TrimSpace(strings.Join(sqlLines, " ")))
		return emit(comments, c.spec.dropTableStmt(m[1])), true, nil
	case reCreateTable.MatchString(strings.TrimSpace(sqlLines[0])):
		out, err := c.emitCreateTable(comments, sqlLines)
		return out, err == nil, err
	case strings.HasPrefix(head, "INSERT IGNORE"):
		out, err := c.convertInsert(st)
		return out, err == nil, err
	default:
		return st, true, nil
	}
}

// emit 注释 + 语句组装。
func emit(comments []string, stmts ...string) string {
	var parts []string
	parts = append(parts, comments...)
	for _, s := range stmts {
		if s != "" {
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "\n")
}

// parseCreateTable 第一趟解析: 提取元信息并登记。
func (c *converter) parseCreateTable(sqlLines []string) (*tableMeta, error) {
	m := reCreateTable.FindStringSubmatch(strings.TrimSpace(sqlLines[0]))
	if m == nil {
		return nil, fmt.Errorf("无法解析建表语句首行: %s", sqlLines[0])
	}
	table := m[1]
	meta := &tableMeta{}
	autoPKSeen := false
	for _, raw := range sqlLines[1:] {
		line := strings.TrimSpace(raw)
		switch {
		case reTableTail.MatchString(line):
			if cm := reTailComment.FindStringSubmatch(line); cm != nil {
				meta.tableComment = cm[1]
			}
			return meta, c.registerTable(table, meta)
		case reAutoIncCol.MatchString(line):
			autoPKSeen = true
			meta.pkCols = []string{"id"}
		case rePKId.MatchString(line):
			if !autoPKSeen {
				return nil, fmt.Errorf("表 %s: PRIMARY KEY (`id`) 未匹配到自增 id 列", table)
			}
		case rePKComposite.MatchString(line):
			sub := rePKComposite.FindStringSubmatch(line)
			meta.pkCols = trimQuoteList(sub[1])
		case reUniqueKey.MatchString(line):
			// 唯一约束留在表内, 不计元信息
		case reIndexKey.MatchString(line):
			sub := reIndexKey.FindStringSubmatch(line)
			meta.indexes = append(meta.indexes, [2]string{sub[1], sub[2]})
		default:
			if cm := reColName.FindStringSubmatch(line); cm != nil {
				if cc := reColComment.FindStringSubmatch(line); cc != nil {
					meta.colComments = append(meta.colComments, [2]string{cm[1], cc[1]})
				}
			}
		}
	}
	return nil, fmt.Errorf("表 %s: 建表语句缺少 ENGINE 表尾行", table)
}

func (c *converter) registerTable(table string, meta *tableMeta) error {
	if len(meta.pkCols) == 0 {
		return fmt.Errorf("表 %s: 未识别到主键", table)
	}
	c.tables[table] = meta
	return nil
}

// emitCreateTable 第二趟产出建表语句 (含索引与注释)。
func (c *converter) emitCreateTable(comments, sqlLines []string) (string, error) {
	m := reCreateTable.FindStringSubmatch(strings.TrimSpace(sqlLines[0]))
	table := m[1]
	meta := c.tables[table]

	var body []string
	if c.spec.name == "sqlite" || c.spec.name == "pgsql" {
		body = append(body, fmt.Sprintf("CREATE TABLE IF NOT EXISTS %s (", c.spec.q(table)))
	} else {
		body = append(body, fmt.Sprintf("CREATE TABLE %s (", c.spec.q(table)))
	}
	autoPKEmitted := false
	for _, raw := range sqlLines[1:] {
		line := strings.TrimSpace(raw)
		switch {
		case reTableTail.MatchString(line):
			goto tail
		case reAutoIncCol.MatchString(line):
			body = append(body, "  "+c.spec.idAutoPK+",")
			autoPKEmitted = true
		case rePKId.MatchString(line):
			if !autoPKEmitted {
				return "", fmt.Errorf("表 %s: PRIMARY KEY (`id`) 未匹配到自增 id 列", table)
			}
		case rePKComposite.MatchString(line):
			sub := rePKComposite.FindStringSubmatch(line)
			body = append(body, "  PRIMARY KEY "+c.spec.qCols(sub[1])+",")
		case reUniqueKey.MatchString(line):
			sub := reUniqueKey.FindStringSubmatch(line)
			body = append(body, fmt.Sprintf("  CONSTRAINT %s UNIQUE %s,", c.spec.q(sub[1]), c.spec.qCols(sub[2])))
		case reIndexKey.MatchString(line):
			// 移出为后置 CREATE INDEX
		default:
			line = reColComment.ReplaceAllString(line, "")
			line = reOnUpdate.ReplaceAllString(line, "")
			line = c.spec.mapTypeLine(line)
			line = c.spec.requote(line)
			line = strings.Join(strings.Fields(line), " ")
			body = append(body, "  "+line)
		}
	}
tail:
	if last := len(body) - 1; strings.HasSuffix(body[last], ",") {
		body[last] = strings.TrimSuffix(body[last], ",")
	}
	body = append(body, ");")

	createSQL := strings.Join(body, "\n")
	createSQL = c.spec.wrapCreateTable(table, createSQL)

	var tailStmts []string
	for _, idx := range meta.indexes {
		tailStmts = append(tailStmts, c.spec.createIndexStmt(table, idx[0], c.spec.qCols(idx[1])))
	}
	if s := c.spec.commentTableStmt(table, meta.tableComment); s != "" {
		tailStmts = append(tailStmts, s)
	}
	for _, cc := range meta.colComments {
		if s := c.spec.commentColumnStmt(table, cc[0], cc[1]); s != "" {
			tailStmts = append(tailStmts, s)
		}
	}
	return emit(comments, append([]string{createSQL}, tailStmts...)...), nil
}

// convertInsert 转换 INSERT IGNORE 语句 (VALUES 与 SELECT 两种形态)。
func (c *converter) convertInsert(st string) (string, error) {
	m := reInsertHead.FindStringSubmatch(st)
	if m == nil {
		return "", fmt.Errorf("无法解析 INSERT 语句: %.120s", st)
	}
	table, colListRaw, form, body := m[1], m[2], strings.ToUpper(m[3]), m[4]
	cols, err := parseColumnList(colListRaw)
	if err != nil {
		return "", err
	}
	comments, _ := splitComments(st)
	qCols := c.spec.qColNames(cols)
	target := fmt.Sprintf("INSERT INTO %s (%s)", c.spec.q(table), qCols)

	if form == "SELECT" {
		// SELECT 形态自带 WHERE NOT EXISTS 幂等守卫, 只需去掉 IGNORE 与按需剥 DUAL。
		sel := strings.TrimSuffix(strings.TrimSpace(body), ";")
		if c.spec.name == "sqlite" || c.spec.name == "pgsql" || c.spec.name == "mssql" {
			// FROM DUAL 可能出现在行中 (UNION ALL 多行 SELECT 每行末尾), 不限行首。
			sel = regexp.MustCompile(`(?i)[ \t]*FROM[ \t]+DUAL\b`).ReplaceAllString(sel, "")
		}
		sel = c.spec.requote(sel)
		return emit(comments, strings.TrimSpace(target+" SELECT "+strings.TrimSpace(sel))+";"), nil
	}

	rows, err := parseValuesRows(body)
	if err != nil {
		return "", fmt.Errorf("表 %s: %w", table, err)
	}
	valsBody := strings.TrimSuffix(strings.TrimSpace(body), ";")
	switch c.spec.name {
	case "sqlite":
		return emit(comments, fmt.Sprintf("INSERT OR IGNORE INTO %s (%s) VALUES\n%s;", c.spec.q(table), qCols, valsBody)), nil
	case "pgsql":
		return emit(comments, fmt.Sprintf("%s VALUES\n%s\nON CONFLICT DO NOTHING;", target, valsBody)), nil
	default:
		return c.convertInsertGuarded(comments, table, cols, rows)
	}
}

// convertInsertGuarded mssql/oracle/dm: 逐行 WHERE NOT EXISTS 幂等守卫改写。
func (c *converter) convertInsertGuarded(comments []string, table string, cols []string, rows [][]string) (string, error) {
	meta := c.tables[table]
	if meta == nil {
		return "", fmt.Errorf("表 %s: INSERT 找不到建表元信息", table)
	}
	// 谓词列: 主键列全部出现在插入列中则按主键去重, 否则按全部插入列去重。
	predIdx := pkPredicate(cols, meta.pkCols)
	identityOn := c.spec.identityInsert && contains(cols, "id")

	var out []string
	out = append(out, comments...)
	if identityOn {
		out = append(out, fmt.Sprintf("SET IDENTITY_INSERT %s ON;", c.spec.q(table)))
	}
	for _, row := range rows {
		if len(row) != len(cols) {
			return "", fmt.Errorf("表 %s: VALUES 行列数 (%d) 与列清单 (%d) 不一致: %v", table, len(row), len(cols), row)
		}
		pred := buildPredicate(c.spec, table, cols, row, predIdx)
		rowVals := strings.Join(row, ",")
		if c.spec.name == "mssql" {
			out = append(out, fmt.Sprintf("IF NOT EXISTS (SELECT 1 FROM %s WHERE %s) INSERT INTO %s (%s) VALUES (%s);",
				c.spec.q(table), pred, c.spec.q(table), c.spec.qColNames(cols), rowVals))
		} else { // oracle, dm
			out = append(out, fmt.Sprintf("INSERT INTO %s (%s) SELECT %s FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM %s WHERE %s);",
				c.spec.q(table), c.spec.qColNames(cols), rowVals, c.spec.q(table), pred))
		}
	}
	if identityOn {
		out = append(out, fmt.Sprintf("SET IDENTITY_INSERT %s OFF;", c.spec.q(table)))
	}
	return strings.Join(out, "\n"), nil
}

// pkPredicate 返回谓词用的列下标: 主键列齐则主键下标, 否则全部列下标。
func pkPredicate(cols, pk []string) []int {
	idx := make([]int, 0, len(pk))
	for _, p := range pk {
		found := -1
		for i, c := range cols {
			if c == p {
				found = i
				break
			}
		}
		if found < 0 {
			idx = nil
			break
		}
		idx = append(idx, found)
	}
	if len(idx) == 0 {
		for i := range cols {
			idx = append(idx, i)
		}
	}
	return idx
}

// buildPredicate 构造等值合取谓词 (NULL 值用 IS NULL)。
func buildPredicate(spec *dialectSpec, table string, cols, row []string, predIdx []int) string {
	parts := make([]string, 0, len(predIdx))
	for _, i := range predIdx {
		v := strings.TrimSpace(row[i])
		if strings.EqualFold(v, "NULL") {
			parts = append(parts, fmt.Sprintf("%s IS NULL", spec.q(cols[i])))
		} else {
			parts = append(parts, fmt.Sprintf("%s = %s", spec.q(cols[i]), v))
		}
	}
	return strings.Join(parts, " AND ")
}

// trimQuoteList 解析 "( `a`,`b` )" 为列名切片。
func trimQuoteList(s string) []string {
	s = strings.Trim(s, "() \t,")
	var out []string
	for _, p := range strings.Split(s, ",") {
		out = append(out, strings.Trim(strings.TrimSpace(p), "`\""))
	}
	return out
}

func contains(list []string, v string) bool {
	for _, s := range list {
		if s == v {
			return true
		}
	}
	return false
}
