// driver_test.go —— 驱动钩子层组装与启动守卫测试。
//
// 组装测试不依赖任何 contrib 驱动, 也不连库: Wrap 一个返回"假底层 DB"的驱动, 假 DB 只记录
// 钩子层转交进来的语句/参数。假 DB 嵌入的 gdb.DB 恒为 nil —— 钩子层若越界调用其他方法会
// 直接 panic, 顺带钉死"只重写五个收口方法, 其余能力全部由底层驱动提供"。
// 写路径的端到端 (真实驱动 + 真实数据库) 见 ormfill/driver/mysql 的连库测试。
// 真实方言档的行为测试在外部测试包 (tenantorm_test.go / dialect_test.go) —— 包内测试
// 不能反向导入驱动子包, 这里统一用合成方言档 (仅验证组装与守卫机制, 与具体方言无关)。
package ormfill

import (
	"context"
	"database/sql"
	"reflect"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/os/gcfg"
	"github.com/gogf/gf/v2/util/gconv"

	"hinay.cn/admin/internal/consts"
	"hinay.cn/admin/internal/model"
	"hinay.cn/admin/utility/tenantx"
)

// testDialect 组装/守卫测试用的合成方言档: 内容只求通过 Wrap 校验且 Name 与驱动类型
// 一致 (真实方言档随 ormfill/driver/<方言> 子包提供)。
var testDialect = Dialect{
	Name:             "mysql",
	QuoteLeft:        '`',
	QuoteRight:       '`',
	StringQuotes:     "'",
	MetadataKeywords: []string{"SHOW"},
	TailKeywords:     TailKeywords(),
}

// tenantCtx 构造带注入租户的测试 ctx (绕过 contextx 避免引入 casbinx 依赖链;
// 外部测试包里有同名独立副本, 两个测试包互不依赖)。
func tenantCtx(tid uint64) context.Context {
	tenantx.SetEnabledForTest(true)
	return context.WithValue(context.Background(), consts.CtxTenantKey,
		&model.TenantInfo{Id: tid, Code: "t", Name: "t", Inject: true})
}

// plainCtx 无租户上下文。
func plainCtx() context.Context {
	tenantx.SetEnabledForTest(true)
	return context.Background()
}

type (
	fakeInsert struct {
		table string
		list  gdb.List
	}
	fakeUpdate struct {
		table     string
		data      any
		condition string
		args      []any
	}
	fakeDelete struct {
		table     string
		condition string
		args      []any
	}
)

// fakeDB 假底层 DB: 实现钩子层会转交的五个收口方法, 以及 gdb 包装层/Core 在 INSERT 路径上
// 会直接触达的七个方法 (GetCore / GetConfig / GetChars / GetGroup / GetSchema /
// ConvertValueForField / TableFields —— 清单来自对 DriverWrapperDB.DoInsert/TableFields 与
// Core.ConvertDataForRecord 的逐调用核对, 不是靠运行时 panic 试出来的)。
type fakeDB struct {
	gdb.DB
	core    *gdb.Core
	node    *gdb.ConfigNode
	queries []string
	qArgs   [][]any
	execs   []string
	inserts []fakeInsert
	updates []fakeUpdate
	deletes []fakeDelete
}

func (f *fakeDB) GetCore() *gdb.Core         { return f.core }
func (f *fakeDB) GetConfig() *gdb.ConfigNode { return f.node }
func (f *fakeDB) GetGroup() string           { return "" } // gdb.New 的节点不属于任何分组
func (f *fakeDB) GetSchema() string          { return f.node.Name }
func (f *fakeDB) GetChars() (string, string) {
	return string(testDialect.QuoteLeft), string(testDialect.QuoteRight)
}

func (f *fakeDB) ConvertValueForField(_ context.Context, _ string, fieldValue any) (any, error) {
	return fieldValue, nil
}

func (f *fakeDB) TableFields(context.Context, string, ...string) (map[string]*gdb.TableField, error) {
	return map[string]*gdb.TableField{}, nil
}

func (f *fakeDB) DoQuery(_ context.Context, _ gdb.Link, sql string, args ...any) (gdb.Result, error) {
	f.queries = append(f.queries, sql)
	f.qArgs = append(f.qArgs, args)
	return nil, nil
}

func (f *fakeDB) DoExec(_ context.Context, _ gdb.Link, sql string, _ ...any) (sql.Result, error) {
	f.execs = append(f.execs, sql)
	return nil, nil
}

func (f *fakeDB) DoInsert(_ context.Context, _ gdb.Link, table string, list gdb.List, _ gdb.DoInsertOption) (sql.Result, error) {
	f.inserts = append(f.inserts, fakeInsert{table: table, list: list})
	return nil, nil
}

func (f *fakeDB) DoUpdate(_ context.Context, _ gdb.Link, table string, data any, condition string, args ...any) (sql.Result, error) {
	f.updates = append(f.updates, fakeUpdate{table: table, data: data, condition: condition, args: args})
	return nil, nil
}

func (f *fakeDB) DoDelete(_ context.Context, _ gdb.Link, table string, condition string, args ...any) (sql.Result, error) {
	f.deletes = append(f.deletes, fakeDelete{table: table, condition: condition, args: args})
	return nil, nil
}

type fakeDriver struct{ db *fakeDB }

// New 与真实驱动同构: 记住共享的 Core 与配置节点, 并返回同一个底层实例。
func (d fakeDriver) New(core *gdb.Core, node *gdb.ConfigNode) (gdb.DB, error) {
	d.db.core, d.db.node = core, node
	return d.db, nil
}

// TestHookComposition 钩子层经 gdb 注册表组装: 覆盖注册 → 按类型建库 → 五个收口方法
// 全部先过钩子再转交底层驱动。
func TestHookComposition(t *testing.T) {
	fake := &fakeDB{}
	Wrap("mysql", testDialect, func() gdb.Driver { return fakeDriver{db: fake} })

	db, err := gdb.New(gdb.ConfigNode{Type: "mysql"})
	if err != nil {
		t.Fatalf("gdb.New: %v", err)
	}
	tctx := context.WithValue(tenantCtx(3), consts.CtxUserKey, &model.LoginUser{UserId: 7}) // 租户 3 + 登录用户 7
	tctxNoUser := tenantCtx(3)                                                              // 租户 3, 无登录上下文
	pctx := context.WithValue(plainCtx(), consts.CtxUserKey, &model.LoginUser{UserId: 7})   // 平台超管未切换

	// SELECT: 注入; 平台语境不注入
	if _, err = db.DoQuery(tctx, nil, "SELECT * FROM `sys_user` WHERE id=?", 5); err != nil {
		t.Fatalf("DoQuery: %v", err)
	}
	if _, err = db.DoQuery(pctx, nil, "SELECT * FROM `sys_user` WHERE id=?", 5); err != nil {
		t.Fatalf("DoQuery: %v", err)
	}
	if want := []string{
		"/*tenant:3*/ SELECT * FROM `sys_user` WHERE ( id=?) AND `tenant_id`=?",
		"SELECT * FROM `sys_user` WHERE id=?",
	}; !reflect.DeepEqual(fake.queries, want) {
		t.Fatalf("queries = %q, want %q", fake.queries, want)
	}
	if want := [][]any{{5, uint64(3)}, {5}}; !reflect.DeepEqual(fake.qArgs, want) {
		t.Fatalf("query args = %v, want %v", fake.qArgs, want)
	}

	// INSERT: 审计字段 + tenant_id, 载荷里的值被无条件覆盖
	list := gdb.List{{"name": "a", "create_id": 99, "update_id": 99, "tenant_id": uint64(1)}}
	if _, err = db.DoInsert(tctx, nil, "`db`.`sys_user`", list, gdb.DoInsertOption{}); err != nil {
		t.Fatalf("DoInsert: %v", err)
	}
	// INSERT 到"有 tenant_id 但无审计列"的隔离表: 只注入 tenant_id
	list2 := gdb.List{{"user_id": 1, "post_id": 2}}
	if _, err = db.DoInsert(tctx, nil, "`sys_user_post`", list2, gdb.DoInsertOption{}); err != nil {
		t.Fatalf("DoInsert: %v", err)
	}
	// INSERT 到非隔离的审计表, 平台语境: 只填审计字段
	list3 := gdb.List{{"name": "m"}}
	if _, err = db.DoInsert(pctx, nil, "`sys_menu`", list3, gdb.DoInsertOption{}); err != nil {
		t.Fatalf("DoInsert: %v", err)
	}
	// INSERT 无登录上下文: 不填审计字段
	list4 := gdb.List{{"name": "n"}}
	if _, err = db.DoInsert(tctxNoUser, nil, "`sys_user`", list4, gdb.DoInsertOption{}); err != nil {
		t.Fatalf("DoInsert: %v", err)
	}
	if len(fake.inserts) != 4 {
		t.Fatalf("inserts = %d, want 4", len(fake.inserts))
	}
	if got := gconv.Map(fake.inserts[0].list[0]); gconv.Uint64(got["create_id"]) != 7 || gconv.Uint64(got["update_id"]) != 7 || gconv.Uint64(got["tenant_id"]) != 3 {
		t.Fatalf("insert into audit+tenant table: %+v", fake.inserts[0].list[0])
	}
	if got := gconv.Map(fake.inserts[1].list[0]); gconv.Uint64(got["tenant_id"]) != 3 || len(got) != 3 {
		t.Fatalf("insert into tenant-only table: %+v", fake.inserts[1].list[0])
	}
	if got := gconv.Map(fake.inserts[2].list[0]); gconv.Uint64(got["create_id"]) != 7 || gconv.Uint64(got["update_id"]) != 7 || len(got) != 3 {
		t.Fatalf("insert into shared audit table: %+v", fake.inserts[2].list[0])
	}
	if got := gconv.Map(fake.inserts[3].list[0]); gconv.Uint64(got["tenant_id"]) != 3 || len(got) != 2 {
		t.Fatalf("insert without login ctx: %+v", fake.inserts[3].list[0])
	}

	// UPDATE: 补 update_id + 条件追加; 非隔离表只补审计; 平台语境不动;
	// 裸别名表名 (Model("tbl alias") 到驱动层的形态) 同样命中白名单拿到租户条件。
	data := map[string]any{"name": "b", "update_id": 99}
	data2 := map[string]any{"name": "c"}
	data3 := map[string]any{"name": "d"}
	data4 := map[string]any{"name": "e"}
	for _, c := range []struct {
		ctx  context.Context
		tbl  string
		data map[string]any
	}{
		{tctx, "`sys_user`", data},
		{tctx, "`sys_menu`", data2},
		{pctx, "`sys_user`", data3},
		{tctx, "`sys_user` u", data4},
	} {
		if _, err = db.DoUpdate(c.ctx, nil, c.tbl, c.data, " WHERE (`id`=?)", 5); err != nil {
			t.Fatalf("DoUpdate: %v", err)
		}
	}
	if gconv.Uint64(data["update_id"]) != 7 {
		t.Fatalf("update_id should be filled from ctx: %+v", data)
	}
	if gconv.Uint64(data4["update_id"]) != 7 {
		t.Fatalf("bare-alias update_id should be filled from ctx: %+v", data4)
	}
	wantUpdates := []fakeUpdate{
		{"`sys_user`", data, " WHERE ( (`id`=?)) AND `tenant_id` = ?", []any{5, uint64(3)}},
		{"`sys_menu`", data2, " WHERE (`id`=?)", []any{5}},
		{"`sys_user`", data3, " WHERE (`id`=?)", []any{5}},
		{"`sys_user` u", data4, " WHERE ( (`id`=?)) AND `tenant_id` = ?", []any{5, uint64(3)}},
	}
	if !reflect.DeepEqual(fake.updates, wantUpdates) {
		t.Fatalf("updates = %+v, want %+v", fake.updates, wantUpdates)
	}

	// DELETE: 条件追加 (空条件自带 WHERE); 平台语境不动; 裸别名表名同样注入
	for _, c := range []struct {
		ctx  context.Context
		tbl  string
		cond string
		args []any
	}{
		{tctx, "`sys_user`", " WHERE (`id`=?)", []any{5}},
		{tctx, "`sys_org`", "", nil},
		{tctx, "`sys_menu`", " WHERE (`id`=?)", []any{5}},
		{pctx, "`sys_user`", " WHERE (`id`=?)", []any{5}},
		{tctx, "`sys_post` u", " WHERE (`u`.`id`=?)", []any{5}},
	} {
		if _, err = db.DoDelete(c.ctx, nil, c.tbl, c.cond, c.args...); err != nil {
			t.Fatalf("DoDelete: %v", err)
		}
	}
	wantDeletes := []fakeDelete{
		{"`sys_user`", " WHERE ( (`id`=?)) AND `tenant_id` = ?", []any{5, uint64(3)}},
		{"`sys_org`", " WHERE `tenant_id` = ?", []any{uint64(3)}},
		{"`sys_menu`", " WHERE (`id`=?)", []any{5}},
		{"`sys_user`", " WHERE (`id`=?)", []any{5}},
		{"`sys_post` u", " WHERE ( (`u`.`id`=?)) AND `tenant_id` = ?", []any{5, uint64(3)}},
	}
	if !reflect.DeepEqual(fake.deletes, wantDeletes) {
		t.Fatalf("deletes = %+v, want %+v", fake.deletes, wantDeletes)
	}

	// 裸 Exec: 租户语境下引用隔离表 → fail-close (底层驱动收不到); 共享表放行; 平台语境放行
	if _, err = db.DoExec(tctx, nil, "UPDATE `sys_user` SET name='x' WHERE id=1"); err == nil || !strings.Contains(err.Error(), "禁止手写 DML") {
		t.Fatalf("expected fail-close on raw DML over isolated table, got %v", err)
	}
	if _, err = db.DoExec(tctx, nil, "UPDATE `sys_user` SET name='abc"); err == nil || !strings.Contains(err.Error(), "未闭合") {
		t.Fatalf("expected fail-close on unterminated literal, got %v", err)
	}
	if _, err = db.DoExec(tctx, nil, "UPDATE `sys_menu` SET name='x' WHERE id=1"); err != nil {
		t.Fatalf("DoExec over shared table: %v", err)
	}
	if _, err = db.DoExec(pctx, nil, "UPDATE `sys_user` SET name='x' WHERE id=1"); err != nil {
		t.Fatalf("DoExec under platform ctx: %v", err)
	}
	if want := []string{"UPDATE `sys_menu` SET name='x' WHERE id=1", "UPDATE `sys_user` SET name='x' WHERE id=1"}; !reflect.DeepEqual(fake.execs, want) {
		t.Fatalf("execs = %q, want %q", fake.execs, want)
	}

	// 业务手写 tenant_id 条件 → fail-close
	if _, err = db.DoUpdate(tctx, nil, "`sys_user`", map[string]any{"name": "e"}, " WHERE tenant_id=1", nil); err == nil || !strings.Contains(err.Error(), "禁止手写 tenant_id") {
		t.Fatalf("expected fail-close on hand-written tenant_id condition, got %v", err)
	}
	if len(fake.updates) != len(wantUpdates) {
		t.Fatalf("refused update must not reach the base driver: %+v", fake.updates)
	}
}

// TestWrapUnregisteredDialectPanics Wrap 对档位无效或 Name 与驱动类型不一致的方言档
// 必须 panic, 而不是装一个"引号规则不对"的钩子 (那会把 fail-close 变成 fail-open)。
func TestWrapUnregisteredDialectPanics(t *testing.T) {
	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("expected panic for mismatched dialect name")
		}
	}()
	Wrap("not-a-dialect", testDialect, func() gdb.Driver { return fakeDriver{db: &fakeDB{}} })
}

func TestConfigNodeTypes(t *testing.T) {
	cases := []struct {
		name   string
		in     any
		want   []string
		wantOK bool
	}{
		{"单节点", map[string]any{"default": map[string]any{"type": "mysql"}}, []string{"mysql"}, true},
		{"主从节点数组", map[string]any{"default": []any{map[string]any{"type": "mysql"}, map[string]any{"type": "mysql"}}}, []string{"mysql", "mysql"}, true},
		{"多分组按名排序", map[string]any{"log": map[string]any{"type": "mysql"}, "default": map[string]any{"type": "mysql"}}, []string{"mysql", "mysql"}, true},
		{"link 自带类型前缀", map[string]any{"default": map[string]any{"link": "pgsql:u:p@tcp(127.0.0.1:5432)/db"}}, []string{"pgsql"}, true},
		{"link 与 type 前缀一致", map[string]any{"default": map[string]any{"type": "mysql", "link": "mysql:u:p@tcp(h)/d"}}, []string{"mysql"}, true},
		{"link 不带类型前缀时取 type (同 gdb)", map[string]any{"default": map[string]any{"type": "mysql", "link": "u:p@tcp(h)/d"}}, []string{"mysql"}, true},
		{"空分组", map[string]any{}, nil, true},
		{"类型为空", map[string]any{"default": map[string]any{"host": "127.0.0.1"}}, nil, false},
		{"空节点数组", map[string]any{"default": []any{}}, nil, false},
		{"节点非 map", map[string]any{"default": []any{"mysql"}}, nil, false},
		{"顶层非 map", "mysql", nil, false},
	}
	for _, c := range cases {
		got, ok := configNodeTypes(c.in)
		if ok != c.wantOK || !reflect.DeepEqual(got, c.want) {
			t.Fatalf("%s: got %q ok=%v, want %q ok=%v", c.name, got, ok, c.want, c.wantOK)
		}
	}
}

// TestGuard 守卫读 database 配置逐节点校验类型 (配置用内存内容适配器注入)。
func TestGuard(t *testing.T) {
	old := g.Cfg().GetAdapter()
	t.Cleanup(func() { g.Cfg().SetAdapter(old) })

	// 守卫只认 Wrap 登记过的类型; 这里只登记 mysql, 其余类型一律视为未装钩子
	clearWrappedForTest()
	Wrap("mysql", testDialect, func() gdb.Driver { return fakeDriver{db: &fakeDB{}} })

	cases := []struct {
		name    string
		yaml    string
		wantErr string // 空 = 期望放行
	}{
		{"已装钩子的类型放行", "database:\n  default:\n    type: mysql\n", ""},
		{"未装钩子的类型拒绝", "database:\n  default:\n    type: pgsql\n", `"pgsql"`},
		{"主从数组全为已装钩子类型放行", "database:\n  default:\n    - type: mysql\n      role: master\n    - type: mysql\n      role: slave\n", ""},
		{"主从数组含未装钩子节点拒绝", "database:\n  default:\n    - type: mysql\n      role: master\n    - type: oracle\n      role: slave\n", `"oracle"`},
		{"link 形态按前缀取类型", "database:\n  default:\n    link: \"pgsql:u:p@tcp(127.0.0.1:5432)/db\"\n", `"pgsql"`},
		{"多分组任一未装钩子拒绝", "database:\n  default:\n    type: mysql\n  log:\n    type: mssql\n", `"mssql"`},
		{"未配置 database 放行", "server:\n  address: \":8000\"\n", ""},
		{"类型为空拒绝", "database:\n  default:\n    host: 127.0.0.1\n", "形态无法解析"},
		{"形态无法解析拒绝", "database:\n  default: oops\n", "形态无法解析"},
	}
	ctx := context.Background()
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			adapter, err := gcfg.NewAdapterContent(c.yaml)
			if err != nil {
				t.Fatalf("NewAdapterContent: %v", err)
			}
			g.Cfg().SetAdapter(adapter)
			err = Guard(ctx)
			switch {
			case c.wantErr == "" && err != nil:
				t.Fatalf("expected pass, got %v", err)
			case c.wantErr != "" && (err == nil || !strings.Contains(err.Error(), c.wantErr)):
				t.Fatalf("expected error containing %s, got %v", c.wantErr, err)
			}
		})
	}
	// 错误里要指明出路
	adapter, _ := gcfg.NewAdapterContent("database:\n  default:\n    type: pgsql\n")
	g.Cfg().SetAdapter(adapter)
	if err := Guard(ctx); err == nil || !strings.Contains(err.Error(), "ormfill/driver") {
		t.Fatalf("guard error should point to the fix, got %v", err)
	}
	if _, hooked := wrapped["mysql"]; !hooked {
		t.Fatalf("Wrap should register the type for Guard")
	}
}

// clearWrappedForTest 清空 Wrap 登记表 (仅测试使用, 让守卫用例不依赖其他用例的登记状态)。
func clearWrappedForTest() {
	clear(wrapped)
}
