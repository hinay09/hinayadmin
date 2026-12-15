// sqlite_test.go —— 真实 contrib sqlite 驱动上的钩子验证。
//
// 两层:
//   - 离线 (始终运行): ToSQL 截获"钩子 → contrib 驱动 DoFilter"之后的最终 SQL, 全程
//     不产生数据库连接 (库地址指向不可达端口)。重点覆盖驱动自己的 PRAGMA TABLE_INFO
//     表结构查询在租户语境下放行 —— 不放行的话每张表的首次 Model 查询都会被拒。
//   - 进程内端到端 (始终运行, 纯 Go 驱动): 临时文件库上走完整读写路径 (审计填充 /
//     tenant_id 注入 / 条件追加 / 跨租户不可见 / 裸 DML 拒绝), 不依赖任何外部服务。
package sqlite

import (
	"context"
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"hinay.cn/admin/internal/consts"
	"hinay.cn/admin/internal/model"
	"hinay.cn/admin/utility/tenantx"
)

// contexts 返回 (租户 tid + 登录用户 uid, 无租户 ctx)。
func contexts(tid, uid uint64) (tenant, plain context.Context) {
	tenantx.SetEnabledForTest(true)
	tenant = context.WithValue(context.Background(), consts.CtxTenantKey,
		&model.TenantInfo{Id: tid, Code: "t", Name: "t", Inject: true})
	if uid > 0 {
		tenant = context.WithValue(tenant, consts.CtxUserKey, &model.LoginUser{UserId: uid})
	}
	return tenant, context.Background()
}

// affectedOf 读取影响行数 (gdb 的 RowsAffected 返回 (int64, error)), 失败返回 -1。
func affectedOf(res sql.Result) int64 {
	n, err := res.RowsAffected()
	if err != nil {
		return -1
	}
	return n
}

func TestHookWiredOverContribDriver(t *testing.T) {
	db, err := gdb.New(gdb.ConfigNode{Type: "sqlite", Host: "127.0.0.1", Port: "1", User: "u", Pass: "p", Name: "n"})
	if err != nil {
		t.Fatalf("gdb.New: %v", err)
	}
	if l, r := db.GetChars(); l != "`" || r != "`" {
		t.Fatalf("GetChars() = %q %q, want contrib sqlite driver's backticks", l, r)
	}
	tctx, pctx := contexts(3, 0)

	cases := []struct {
		name    string
		ctx     context.Context
		run     func(ctx context.Context) error
		want    string
		wantErr string
	}{
		{
			name: "SELECT 注入",
			ctx:  tctx,
			run: func(ctx context.Context) error {
				_, e := db.DoQuery(ctx, nil, "SELECT * FROM `sys_user` WHERE id=?", 5)
				return e
			},
			want: "/*tenant:3*/ SELECT * FROM `sys_user` WHERE ( id=5) AND `tenant_id`=3",
		},
		{
			name: "SELECT 平台语境不注入",
			ctx:  pctx,
			run: func(ctx context.Context) error {
				_, e := db.DoQuery(ctx, nil, "SELECT * FROM `sys_user` WHERE id=?", 5)
				return e
			},
			want: "SELECT * FROM `sys_user` WHERE id=5",
		},
		{
			// 驱动表结构查询: 表名可见 (反引号标识符), 全靠 PRAGMA 元数据放行 —— 回归闸门
			name: "驱动 PRAGMA 表结构查询放行",
			ctx:  tctx,
			run: func(ctx context.Context) error {
				_, e := db.DoQuery(ctx, nil, "PRAGMA TABLE_INFO(`sys_post`)")
				return e
			},
			want: "PRAGMA TABLE_INFO(`sys_post`)",
		},
		{
			name: "JOIN 双侧注入",
			ctx:  tctx,
			run: func(ctx context.Context) error {
				_, e := db.DoQuery(ctx, nil, "SELECT u.id FROM `sys_user` u LEFT JOIN `sys_role` r ON (r.id=u.role_id) WHERE u.status=?", 1)
				return e
			},
			want: "/*tenant:3*/ SELECT u.id FROM `sys_user` u LEFT JOIN `sys_role` r ON ((r.id=u.role_id) AND `r`.`tenant_id`=3) WHERE ( u.status=1) AND `u`.`tenant_id`=3",
		},
		{
			name: "SELECT UNION 拒绝",
			ctx:  tctx,
			run: func(ctx context.Context) error {
				_, e := db.DoQuery(ctx, nil, "SELECT id FROM `sys_user` UNION SELECT id FROM `sys_role`")
				return e
			},
			wantErr: "UNION",
		},
		{
			name: "DELETE 追加租户条件",
			ctx:  tctx,
			run: func(ctx context.Context) error {
				_, e := db.DoDelete(ctx, nil, "`sys_post`", " WHERE (`id`=?)", 5)
				return e
			},
			want: "DELETE FROM `sys_post` WHERE ( (`id`=5)) AND `tenant_id` = 3",
		},
		{
			name: "裸 DML 打隔离表拒绝",
			ctx:  tctx,
			run: func(ctx context.Context) error {
				_, e := db.DoExec(ctx, nil, "UPDATE `sys_post` SET post_name='z' WHERE id=1")
				return e
			},
			wantErr: "禁止手写 DML",
		},
		{
			name: "裸 DML 打共享表放行",
			ctx:  tctx,
			run: func(ctx context.Context) error {
				_, e := db.DoExec(ctx, nil, "UPDATE `sys_menu` SET name='z' WHERE id=1")
				return e
			},
			want: "UPDATE `sys_menu` SET name='z' WHERE id=1",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := gdb.ToSQL(c.ctx, c.run)
			switch {
			case c.wantErr != "":
				if err == nil || !strings.Contains(err.Error(), c.wantErr) {
					t.Fatalf("expected refusal containing %q, got err=%v sql=%q", c.wantErr, err, got)
				}
			case err != nil:
				t.Fatalf("unexpected error (也不应产生数据库连接): %v", err)
			case got != c.want:
				t.Fatalf("sql mismatch:\n got:  %s\n want: %s", got, c.want)
			}
		})
	}
}

// TestInProcessEndToEnd 纯 Go 驱动 + 临时文件库上的完整读写路径。无租户 ctx 建表,
// 租户 ctx 走业务流: 审计填充 / tenant_id 覆盖 / 跨租户不可见 / 共享表 / 裸 DML 拒绝。
// Model 首次访问触发的 PRAGMA TABLE_INFO 也在租户 ctx 下发生, 端到端验证元数据放行。
func TestInProcessEndToEnd(t *testing.T) {
	db, err := gdb.New(gdb.ConfigNode{Type: "sqlite", Name: filepath.Join(t.TempDir(), "e2e.db")})
	if err != nil {
		t.Fatalf("gdb.New: %v", err)
	}
	_, plain := contexts(0, 0)
	for _, ddl := range []string{
		"CREATE TABLE sys_post (id INTEGER PRIMARY KEY AUTOINCREMENT, tenant_id INTEGER NOT NULL DEFAULT 1, post_code TEXT NOT NULL, post_name TEXT NOT NULL, create_id INTEGER NOT NULL DEFAULT 0, update_id INTEGER NOT NULL DEFAULT 0)",
		"CREATE TABLE sys_menu (id INTEGER PRIMARY KEY AUTOINCREMENT, name TEXT NOT NULL, create_id INTEGER NOT NULL DEFAULT 0, update_id INTEGER NOT NULL DEFAULT 0)",
	} {
		if _, err = db.Exec(plain, ddl); err != nil {
			t.Fatalf("ddl: %v", err)
		}
	}

	tctx, _ := contexts(3, 7) // 租户 3 + 用户 7
	other, _ := contexts(4, 9)

	// INSERT: 审计字段与 tenant_id 均取自 ctx (载荷伪造的 tenant_id 被覆盖)
	res, err := db.Ctx(tctx).Model("sys_post").Data(g.Map{"post_code": "e2e", "post_name": "x", "tenant_id": 9}).Insert()
	if err != nil {
		t.Fatalf("insert: %v", err)
	}
	id, _ := res.LastInsertId()
	rec, err := db.Ctx(tctx).Model("sys_post").Where("id", id).One()
	if err != nil || rec.IsEmpty() {
		t.Fatalf("select after insert: rec=%v err=%v", rec, err)
	}
	if rec["tenant_id"].Uint64() != 3 || rec["create_id"].Uint64() != 7 || rec["update_id"].Uint64() != 7 {
		t.Fatalf("insert fill: tenant_id=%v create_id=%v update_id=%v, want 3/7/7",
			rec["tenant_id"], rec["create_id"], rec["update_id"])
	}

	// 跨租户不可见 / 不可写
	if rec, err = db.Ctx(other).Model("sys_post").Where("id", id).One(); err != nil || !rec.IsEmpty() {
		t.Fatalf("cross-tenant select must see nothing: rec=%v err=%v", rec, err)
	}
	if n, err := db.Ctx(other).Model("sys_post").Data(g.Map{"post_name": "hacked"}).Where("id", id).Update(); err != nil || affectedOf(n) != 0 {
		t.Fatalf("cross-tenant update must affect 0 rows: affected=%d err=%v", affectedOf(n), err)
	}
	if n, err := db.Ctx(other).Model("sys_post").Where("id", id).Delete(); err != nil || affectedOf(n) != 0 {
		t.Fatalf("cross-tenant delete must affect 0 rows: affected=%d err=%v", affectedOf(n), err)
	}

	// 本租户 UPDATE: update_id 取当前操作人
	upd, _ := contexts(3, 8)
	if n, err := db.Ctx(upd).Model("sys_post").Data(g.Map{"post_name": "y"}).Where("id", id).Update(); err != nil || affectedOf(n) != 1 {
		t.Fatalf("own-tenant update: affected=%d err=%v", affectedOf(n), err)
	}
	if rec, err = db.Ctx(upd).Model("sys_post").Where("id", id).One(); err != nil || rec["post_name"].String() != "y" || rec["update_id"].Uint64() != 8 || rec["create_id"].Uint64() != 7 {
		t.Fatalf("after update: name=%v create_id=%v update_id=%v err=%v", rec["post_name"], rec["create_id"], rec["update_id"], err)
	}
	// 注: 裸别名形态 (Model("tbl alias")) 的写路径端到端不在 SQLite 上测 —— SQLite 语法
	// 本身不接受 UPDATE/DELETE 目标带裸别名 (near "alias": syntax error), 该形态只有
	// MySQL 系数据库可执行, 端到端在 MySQL 连库测试的软删路径覆盖。

	// 共享表: 只填审计字段, 正常可写
	if _, err = db.Ctx(tctx).Model("sys_menu").Data(g.Map{"name": "m"}).Insert(); err != nil {
		t.Fatalf("shared-table insert: %v", err)
	}
	if rec, err = db.Ctx(other).Model("sys_menu").Where("name", "m").One(); err != nil || rec.IsEmpty() || rec["create_id"].Uint64() != 7 {
		t.Fatalf("shared table visible across tenants with audit fill: rec=%v err=%v", rec, err)
	}

	// 裸 DML 打隔离表 → 拒绝 (语句不得到达驱动)
	if _, err = db.Exec(tctx, "UPDATE sys_post SET post_name='z' WHERE id=?", id); err == nil || !strings.Contains(err.Error(), "禁止手写 DML") {
		t.Fatalf("raw DML over isolated table must be refused, got %v", err)
	}

	// 本租户硬删恰好 1 行
	if n, err := db.Ctx(tctx).Model("sys_post").Where("id", id).Delete(); err != nil || affectedOf(n) != 1 {
		t.Fatalf("own-tenant delete: affected=%d err=%v", affectedOf(n), err)
	}
	if n, err := db.Ctx(tctx).Model("sys_post").Count(); err != nil || n != 0 {
		t.Fatalf("table should be empty after delete: count=%d err=%v", n, err)
	}
}
