// driver.go —— 驱动钩子层: 把审计填充与租户注入挂到具体数据库驱动上。
//
// 组装方式 (gdb "接口回调" 机制, goframe.org/docs/core/gdb-interface-callback):
//   - 具体驱动由 ormfill/driver/<方言> 子包通过 Wrap(typ, 方言档, 构造器) 提供, 应用按需
//     空白导入; gdb.Register 为覆盖式注册 —— 本包 import 了 contrib 驱动, 其 init 先于
//     子包执行, 因此子包里的注册必然后到后赢, 且 logic 包的 init 在任何数据库实例创建
//     之前运行。方言档随驱动子包自带 (driver/<方言>/dialect.go), 新增数据库时主包零改动。
//   - Driver.New 以同一个 *gdb.Core 构造底层驱动: Core 的所有方法都经 c.db 分发,
//     而新 DB 正是被分发的目标, 所以五个收口方法 (DoInsert/DoUpdate/DoDelete/DoQuery/
//     DoExec) 对 Model/裸查询/事务全链路生效。
//   - 结构化写在底层驱动内组装完 SQL 后同样汇入 DoExec (gdb 内部漏斗), 靠
//     withStructuredExec 标记与外部裸调用 (tx.Exec / DB().Exec) 区分。
package ormfill

import (
	"context"
	"database/sql"
	"maps"
	"slices"
	"strings"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/errors/gerror"
	"github.com/gogf/gf/v2/frame/g"
)

// wrapped 已装钩子的驱动类型 (Wrap 登记), Guard 据此校验配置。
// 仅在 init 阶段写入 (驱动子包注册), 之后只读。
var wrapped = map[string]struct{}{}

// Wrap 用钩子驱动覆盖注册名为 typ 的数据库驱动: 之后按该类型创建的 DB 实例都会经过
// 审计填充与租户注入。base 返回底层驱动的零值实例 (由 ormfill/driver 子包提供)。
// d 是随子包自带的方言档 (driver/<方言>/dialect.go), 档位无效或 Name 与 typ 不一致
// 均 panic —— 导入了配置错误的驱动子包属编码错误, 应在启动时暴露。
func Wrap(typ string, d Dialect, base func() gdb.Driver) {
	if err := d.validate(); err != nil {
		panic(gerror.Newf("ormfill: 驱动类型 %q 的方言档校验失败: %v", typ, err))
	}
	if d.Name != typ {
		panic(gerror.Newf("ormfill: 方言档 Name %q 与驱动类型 %q 不一致, 请检查 driver/%s/dialect.go", d.Name, typ, typ))
	}
	if err := gdb.Register(typ, &Driver{dialect: d, base: base}); err != nil {
		panic(err)
	}
	wrapped[typ] = struct{}{}
}

// Driver 钩子驱动壳: 不内嵌任何具体数据库驱动, 只持有底层驱动构造器与方言档。
type Driver struct {
	dialect Dialect
	base    func() gdb.Driver
}

// New 组装驱动实例 (接口回调约定的驱动构造入口): 底层驱动与钩子共享同一个 Core。
func (d *Driver) New(core *gdb.Core, node *gdb.ConfigNode) (gdb.DB, error) {
	base, err := d.base().New(core, node)
	if err != nil {
		return nil, err
	}
	return &hookDB{DB: base, dialect: d.dialect}, nil
}

// hookDB 钩子层 DB: 嵌入底层驱动返回的 gdb.DB, 仅重写五个收口方法, 其余能力
// (建连/方言引号/元数据/占位符转换) 全部由底层驱动提供。
type hookDB struct {
	gdb.DB
	dialect Dialect
}

// DoInsert INSERT 回调: 为白名单表补 create_id / update_id, 并叠加租户注入
// (tenant_id 无条件取 ctx, 与审计填充同点)。
func (h *hookDB) DoInsert(ctx context.Context, link gdb.Link, table string, list gdb.List, option gdb.DoInsertOption) (result sql.Result, err error) {
	if _, ok := fillTables[h.dialect.normalizeTable(table)]; ok {
		if uid := loginUserId(ctx); uid > 0 {
			for _, record := range list {
				record[columnCreateId] = uid
				record[columnUpdateId] = uid
			}
		}
	}
	h.dialect.fillInsert(ctx, table, list)
	return h.DB.DoInsert(withStructuredExec(ctx), link, table, list, option)
}

// DoUpdate UPDATE 回调: 为白名单表补 update_id (data 为字符串更新语句时跳过),
// 并叠加租户条件注入 (condition 末尾追加 AND tenant_id=?, 软删转 UPDATE 的路径天然覆盖)。
func (h *hookDB) DoUpdate(ctx context.Context, link gdb.Link, table string, data any, condition string, args ...any) (result sql.Result, err error) {
	if _, ok := fillTables[h.dialect.normalizeTable(table)]; ok {
		if uid := loginUserId(ctx); uid > 0 {
			if m, ok := data.(map[string]any); ok {
				m[columnUpdateId] = uid
			}
		}
	}
	if cond, newArgs, terr := h.dialect.condUpdate(ctx, table, condition, args); terr != nil {
		return nil, terr
	} else {
		condition, args = cond, newArgs
	}
	return h.DB.DoUpdate(withStructuredExec(ctx), link, table, data, condition, args...)
}

// DoQuery SELECT 全链路收口 (Model 查询/裸查询/事务)。
func (h *hookDB) DoQuery(ctx context.Context, link gdb.Link, sql string, args ...any) (gdb.Result, error) {
	if tid, ok := injectTenant(ctx); ok {
		newSQL, newArgs, _, err := h.dialect.injectSelect(sql, args, tid)
		if err != nil {
			g.Log().Errorf(ctx, "tenantorm refuse: %v | sql=%.200s", err, sql)
			return nil, err
		}
		sql, args = newSQL, newArgs
	}
	return h.DB.DoQuery(ctx, link, sql, args...)
}

// structuredExecKey 标记"本语句由 DoInsert/DoUpdate/DoDelete 结构化路径生成"。
// 背景 (2026-10-11 e2e 实测发现): gdb 的 Core.DoInsert/DoUpdate/DoDelete 在组装
// 最终 SQL 后同样汇入 DoExec 执行 —— DoExec 不能无差别 fail-close, 否则全部
// ORM 结构化写在租户语境下被误杀。打标后的内部汇聚语句放行 (租户注入已在
// DoInsert/DoUpdate/DoDelete 层完成), 未打标的外部裸调用 (tx.Exec / DB().Exec)
// 才进入 fail-close 判定。
type structuredExecKey struct{}

func withStructuredExec(ctx context.Context) context.Context {
	return context.WithValue(ctx, structuredExecKey{}, true)
}

func fromStructuredExec(ctx context.Context) bool {
	v, _ := ctx.Value(structuredExecKey{}).(bool)
	return v
}

// DoExec 手写语句收口: 租户注入语境下语句引用白名单表 → fail-close
// (INSERT…SELECT / REPLACE / ON DUPLICATE KEY / 裸 UPDATE/DELETE 无安全注入点,
// 唯一合法出路是改走 ORM 结构化方法; 平台 ctx 放行, 租户创建等事务依赖此语义)。
func (h *hookDB) DoExec(ctx context.Context, link gdb.Link, sql string, args ...any) (sql.Result, error) {
	if !fromStructuredExec(ctx) {
		if tid, ok := injectTenant(ctx); ok {
			masked, merr := h.dialect.maskLiterals(sql)
			if merr != nil {
				return nil, errTenantRefused("SQL 字面量无法安全分析: " + merr.Error())
			}
			if len(whitelistOccurrences(masked)) > 0 {
				rerr := errTenantRefused("租户上下文禁止手写 DML 引用隔离表")
				g.Log().Errorf(ctx, "tenantorm refuse exec (tenant=%d): %v | sql=%.200s", tid, rerr, sql)
				return nil, rerr
			}
		}
	}
	return h.DB.DoExec(ctx, link, sql, args...)
}

// DoDelete 硬删路径注入 (软删在 Model 层已转 UPDATE, 走 DoUpdate)。
func (h *hookDB) DoDelete(ctx context.Context, link gdb.Link, table string, condition string, args ...any) (sql.Result, error) {
	if cond, newArgs, err := h.dialect.condUpdate(ctx, table, condition, args); err != nil {
		return nil, err
	} else if cond != condition || len(newArgs) != len(args) {
		condition, args = cond, newArgs
	}
	return h.DB.DoDelete(withStructuredExec(ctx), link, table, condition, args...)
}

// ---------------------------------------------------------------------------
// 启动守卫
// ---------------------------------------------------------------------------

// Guard 启动守卫: 校验 database 配置里每个节点的驱动类型都已装钩子 (Wrap 登记)。
// 未装钩子的类型下审计填充、租户注入与 fail-close 整体不在调用链上且不报错 —— 这种
// 静默失效比启动失败危险得多, 故返回错误阻断启动; 须在任何数据库实例创建之前调用。
// 未配置 database 时放行 (无数据库访问面, 缺配置由 gdb 自行报错)。
func Guard(ctx context.Context) error {
	v, err := g.Cfg().Get(ctx, "database")
	if err != nil {
		return gerror.Wrap(err, "ormfill 守卫读取 database 配置失败")
	}
	if v == nil || v.IsNil() {
		return nil
	}
	types, ok := configNodeTypes(v.Val())
	if !ok {
		return gerror.New("ormfill 守卫: database 配置形态无法解析 (期望 分组 → 节点 或 节点数组), 已拒绝启动")
	}
	for _, typ := range types {
		if _, hooked := wrapped[typ]; !hooked {
			return gerror.Newf(
				"ormfill 守卫: 数据库类型 %q 未装钩子 (审计字段填充与租户行级隔离会静默失效), 已拒绝启动 —— "+
					"请导入对应的 ormfill/driver 子包; 该数据库尚无钩子时需先新增驱动子包 (方言档 + Wrap 注册) 并配套全形态用例",
				typ,
			)
		}
	}
	return nil
}

// configNodeTypes 遍历 database 配置 (Config → map[string]ConfigGroup), 收集各节点的
// 驱动类型 (顺序稳定, 便于报错与测试)。分组值为单节点 (map) 或节点数组 ([]map);
// 形态不符或类型为空时 ok=false。
func configNodeTypes(v any) (types []string, ok bool) {
	switch n := v.(type) {
	case map[string]any:
		if typ, isNode := configNodeType(n); isNode {
			return []string{typ}, typ != ""
		}
		for _, group := range slices.Sorted(maps.Keys(n)) {
			sub, sok := configNodeTypes(n[group])
			if !sok {
				return nil, false
			}
			types = append(types, sub...)
		}
		return types, true
	case []any:
		for _, item := range n {
			m, isMap := item.(map[string]any)
			if !isMap {
				return nil, false
			}
			typ, isNode := configNodeType(m)
			if !isNode || typ == "" {
				return nil, false
			}
			types = append(types, typ)
		}
		return types, len(types) > 0
	}
	return nil, false
}

// configNodeType 判断 map 是否为一个数据库节点 (含 type 或 link 键) 并解析其驱动类型,
// 与 gdb parseConfigNodeLink 同序: link 带 "<type>:" 前缀 (或未配置 type) 时取 link 前缀,
// 否则取 type。
func configNodeType(m map[string]any) (typ string, isNode bool) {
	if _, ok := m["link"]; !ok {
		if _, ok := m["type"]; !ok {
			return "", false
		}
	}
	typ = strOf(m["type"])
	if link := strOf(m["link"]); link != "" {
		if i := strings.IndexByte(link, ':'); i > 0 && (typ == "" || strings.HasPrefix(link, typ+":")) {
			typ = link[:i]
		}
	}
	return typ, true
}

// strOf 配置值的字符串形态 (缺失/nil 为空串)。
func strOf(v any) string {
	s, _ := v.(string)
	return s
}
