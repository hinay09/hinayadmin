// oracle_test.go —— 真实 contrib oracle 驱动上的钩子接线验证 (离线, 不产生数据库连接)。
//
// ToSQL 截获的是"钩子 → contrib 驱动 DoFilter"之后的最终 SQL: oracle 驱动在 DoFilter 里
// 把 ? 转成 :vN、LIMIT a,b 转成 ROWNUM 分页包装 (v2.10.6 起不再删除双引号, 且对语句
// 前缀的注释不敏感), 期望值按"租户注入 + 驱动转换"
// 的合成结果书写。库地址指向不可达端口, 一旦有连接被发起会以拨号失败让用例失败
// (go-ora 经本包空白导入, 无需 OCI 客户端即可通过编译)。
package oracle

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
	db, err := gdb.New(gdb.ConfigNode{Type: "oracle", Host: "127.0.0.1", Port: "1", User: "u", Pass: "p", Name: "n"})
	if err != nil {
		t.Fatalf("gdb.New: %v", err)
	}
	// gf oracle 驱动 v2.10.6 起未覆写 GetChars (Core 默认空引号, ORM 渲染标识符不带引号);
	// 注入用引号由方言档提供 (双引号), 与 GetChars 无关。
	if l, r := db.GetChars(); l != "" || r != "" {
		t.Fatalf("GetChars() = %q %q, want empty (gf oracle v2.10.6 未覆写 GetChars)", l, r)
	}
	tctx, pctx := contexts()

	cases := []struct {
		name    string
		ctx     context.Context
		run     func(ctx context.Context) error
		want    string // 截获的最终 SQL (参数已内联, ? 已转 :vN)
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
			// v2.10.6 起分页转换对注释前缀不敏感: 租户注入与 LIMIT→ROWNUM 分页可组合。
			name: "分页注入与驱动 ROWNUM 分页可组合",
			ctx:  tctx,
			run: func(ctx context.Context) error {
				_, e := db.DoQuery(ctx, nil, `SELECT id FROM "sys_user" ORDER BY id DESC LIMIT 10,20`)
				return e
			},
			want: `/*tenant:3*/ SELECT * FROM ( SELECT GFORM.*, ROWNUM ROW_NUMBER__ FROM (SELECT id FROM "sys_user" WHERE "tenant_id"=3 ORDER BY id DESC) GFORM WHERE ROWNUM <= 30 ) WHERE ROW_NUMBER__ > 10`,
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
				_, e := db.DoQuery(ctx, nil, `SELECT c.COLUMN_NAME AS field FROM USER_TAB_COLUMNS c WHERE c.TABLE_NAME = 'sys_user' AND c.COLUMN_ID > 0`)
				return e
			},
			want: `SELECT c.COLUMN_NAME AS field FROM USER_TAB_COLUMNS c WHERE c.TABLE_NAME = 'sys_user' AND c.COLUMN_ID > 0`,
		},
		{
			// q'…' Q 引号串定界符可自定义, 词法层无法安全配对 → 拒绝。
			name: "q 引号串拒绝",
			ctx:  tctx,
			run: func(ctx context.Context) error {
				_, e := db.DoQuery(ctx, nil, `SELECT "id" FROM "sys_user" WHERE "name"=q'[x]' AND "status"=1`)
				return e
			},
			wantErr: "前缀",
		},
		{
			// N'' 国别串按普通串配对 (内容遮蔽后注入); 反斜杠在 Oracle 字面量里是普通
			// 字符 (无转义含义), 不拒绝 —— 'a\b' 正常配对注入 (PG/达梦下同类语句被拒)。
			name: "N 串与反斜杠字面量注入",
			ctx:  tctx,
			run: func(ctx context.Context) error {
				_, e := db.DoQuery(ctx, nil, `SELECT "id" FROM "sys_user" WHERE "name"=N'a\b' AND "note"='x'`)
				return e
			},
			want: `/*tenant:3*/ SELECT "id" FROM "sys_user" WHERE ( "name"=N'a\b' AND "note"='x') AND "tenant_id"=3`,
		},
		{
			// $ 是 Oracle 标识符合法字符 (V$SESSION): 字面量外出现 $ 不拒绝 (与 PG 相反)。
			name: "含 $ 标识符注入",
			ctx:  tctx,
			run: func(ctx context.Context) error {
				_, e := db.DoQuery(ctx, nil, `SELECT "V$X" FROM "sys_user" WHERE "id"=1`)
				return e
			},
			want: `/*tenant:3*/ SELECT "V$X" FROM "sys_user" WHERE ( "id"=1) AND "tenant_id"=3`,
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
