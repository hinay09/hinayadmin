// mssql_test.go —— 真实 contrib mssql 驱动上的钩子接线验证 (离线, 不产生数据库连接)。
//
// ToSQL 截获的是"钩子 → contrib 驱动 DoFilter"之后的最终 SQL: mssql 驱动 (v2.10.6) 在
// DoFilter 里把 ? 转成 @pN、LIMIT a,b 转成 OFFSET a ROWS FETCH NEXT b ROWS ONLY
// (对注释前缀不敏感, 租户语境分页正常), 期望值按"租户注入 + 驱动转换"的合成结果书写。
// 库地址指向不可达端口, 一旦有连接被发起会以拨号失败让用例失败。
package mssql

import (
	"context"
	"strings"
	"testing"

	"github.com/gogf/gf/v2/database/gdb"

	"hinay.cn/admin/internal/consts"
	"hinay.cn/admin/internal/model"
	"hinay.cn/admin/utility/tenantx"
)

// contexts 返回 (租户 3, 平台超管未切换) 两个 ctx。
func contexts() (tenant, platform context.Context) {
	tenantx.SetEnabledForTest(true)
	tenant = context.WithValue(context.Background(), consts.CtxTenantKey,
		&model.TenantInfo{Id: 3, Code: "t", Name: "t", Inject: true})
	platform = context.Background()
	return tenant, platform
}

func TestHookWiredOverContribDriver(t *testing.T) {
	db, err := gdb.New(gdb.ConfigNode{Type: "mssql", Host: "127.0.0.1", Port: "1", User: "u", Pass: "p", Name: "n"})
	if err != nil {
		t.Fatalf("gdb.New: %v", err)
	}
	if l, r := db.GetChars(); l != `"` || r != `"` {
		t.Fatalf("GetChars() = %q %q, want contrib mssql driver's double quotes", l, r)
	}
	tctx, pctx := contexts()

	cases := []struct {
		name    string
		ctx     context.Context
		run     func(ctx context.Context) error
		want    string // 截获的最终 SQL (参数已内联, ? 已转 @pN)
		wantErr string
	}{
		{
			name: "SELECT 注入",
			ctx:  tctx,
			run: func(ctx context.Context) error {
				_, e := db.DoQuery(ctx, nil, `SELECT * FROM "sys_user" WHERE id=?`, 5)
				return e
			},
			want: `/*tenant:3*/ SELECT * FROM "sys_user" WHERE ( id=5) AND "tenant_id"=3`,
		},
		{
			name: "SELECT 平台语境不注入",
			ctx:  pctx,
			run: func(ctx context.Context) error {
				_, e := db.DoQuery(ctx, nil, `SELECT * FROM "sys_user" WHERE id=?`, 5)
				return e
			},
			want: `SELECT * FROM "sys_user" WHERE id=5`,
		},
		{
			name: "平台语境 LIMIT 1 转 TOP (无注释前缀, 驱动嗅探正常)",
			ctx:  pctx,
			run: func(ctx context.Context) error {
				_, e := db.DoQuery(ctx, nil, `SELECT id FROM "sys_user" LIMIT 1`)
				return e
			},
			want: `SELECT TOP 1 id FROM "sys_user"`,
		},
		{
			// v2.10.6 起分页转换对注释前缀不敏感: 租户注入与 LIMIT→OFFSET/FETCH 可组合。
			name: "分页注入与驱动 LIMIT 转换可组合",
			ctx:  tctx,
			run: func(ctx context.Context) error {
				_, e := db.DoQuery(ctx, nil, `SELECT id FROM "sys_user" ORDER BY id DESC LIMIT 10,20`)
				return e
			},
			want: `/*tenant:3*/ SELECT id FROM "sys_user" WHERE "tenant_id"=3 ORDER BY id DESC OFFSET 10 ROWS FETCH NEXT 20 ROWS ONLY`,
		},
		{
			name: "JOIN 双侧注入",
			ctx:  tctx,
			run: func(ctx context.Context) error {
				_, e := db.DoQuery(ctx, nil, `SELECT u.id FROM "sys_user" u LEFT JOIN "sys_role" r ON (r.id=u.role_id) WHERE u.status=?`, 1)
				return e
			},
			want: `/*tenant:3*/ SELECT u.id FROM "sys_user" u LEFT JOIN "sys_role" r ON ((r.id=u.role_id) AND "r"."tenant_id"=3) WHERE ( u.status=1) AND "u"."tenant_id"=3`,
		},
		{
			name: "驱动内部元数据查询放行 (表名在字面量里)",
			ctx:  tctx,
			run: func(ctx context.Context) error {
				_, e := db.DoQuery(ctx, nil, `SELECT c.name AS field FROM sys.columns c INNER JOIN sys.objects o ON (c.object_id = o.object_id) WHERE o.name = 'sys_user' AND c.column_id > 0`)
				return e
			},
			want: `SELECT c.name AS field FROM sys.columns c INNER JOIN sys.objects o ON (c.object_id = o.object_id) WHERE o.name = 'sys_user' AND c.column_id > 0`,
		},
		{
			// 方括号是 T-SQL 合法标识符引号, 但方言档只认双引号: 表名无法还原 → fail-close。
			name: "方括号手写形态拒绝",
			ctx:  tctx,
			run: func(ctx context.Context) error {
				_, e := db.DoQuery(ctx, nil, `SELECT [id] FROM [sys_user] WHERE [id]=1`)
				return e
			},
			wantErr: "无表名",
		},
		{
			name: "SELECT UNION 拒绝",
			ctx:  tctx,
			run: func(ctx context.Context) error {
				_, e := db.DoQuery(ctx, nil, `SELECT id FROM "sys_user" UNION SELECT id FROM "sys_role"`)
				return e
			},
			wantErr: "UNION",
		},
		{
			name: "DELETE 追加租户条件",
			ctx:  tctx,
			run: func(ctx context.Context) error {
				_, e := db.DoDelete(ctx, nil, `"sys_post"`, ` WHERE ("id"=?)`, 5)
				return e
			},
			want: `DELETE FROM "sys_post" WHERE ( ("id"=5)) AND "tenant_id" = 3`,
		},
		{
			name: "裸 DML 打隔离表拒绝",
			ctx:  tctx,
			run: func(ctx context.Context) error {
				_, e := db.DoExec(ctx, nil, `UPDATE "sys_post" SET post_name='z' WHERE id=1`)
				return e
			},
			wantErr: "禁止手写 DML",
		},
		{
			name: "裸 DML 打共享表放行",
			ctx:  pctx,
			run: func(ctx context.Context) error {
				_, e := db.DoExec(ctx, nil, `UPDATE "sys_menu" SET name='z' WHERE id=1`)
				return e
			},
			want: `UPDATE "sys_menu" SET name='z' WHERE id=1`,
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
