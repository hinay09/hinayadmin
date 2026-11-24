// mysql_test.go —— 真实 contrib mysql 驱动上的钩子接线验证。
//
// 两层:
//   - 离线 (始终运行): gdb 的 dry-run 只拦写语句, SELECT/SHOW 照常执行, 所以离线用
//     gdb.ToSQL 在语句提交前截获最终 SQL —— 全程不应产生任何数据库连接 (库地址指向
//     不可达端口, 一旦有连接被发起, 会以拨号失败让用例失败)。写路径 (DoInsert/DoUpdate)
//     组装 SQL 前要先查表结构, 离线走不到: 钩子逻辑由 ormfill 包的假驱动组装测试覆盖,
//     端到端由下面的连库测试覆盖。
//   - 连库 (ORMFILL_IT_DB=1 时运行): 用项目配置里的数据库, 在回滚事务里走完整写路径,
//     不留任何数据。
package mysql

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gogf/gf/v2/database/gdb"
	"github.com/gogf/gf/v2/frame/g"

	"hinay.cn/admin/internal/consts"
	"hinay.cn/admin/internal/model"
	"hinay.cn/admin/utility/tenantx"
)

// contexts 返回 (租户 3 + 登录用户 7, 平台超管未切换 + 登录用户 7) 两个 ctx。
func contexts() (tenant, platform context.Context) {
	tenantx.SetEnabledForTest(true)
	tenant = context.WithValue(context.Background(), consts.CtxTenantKey,
		&model.TenantInfo{Id: 3, Code: "t", Name: "t", Inject: true})
	tenant = context.WithValue(tenant, consts.CtxUserKey, &model.LoginUser{UserId: 7})
	platform = context.WithValue(context.Background(), consts.CtxUserKey, &model.LoginUser{UserId: 7})
	return tenant, platform
}

// newOfflineDB 按 "mysql" 类型建库 (走本包 init 注册的钩子驱动), 地址指向不可达端口。
func newOfflineDB(t *testing.T) gdb.DB {
	t.Helper()
	db, err := gdb.New(gdb.ConfigNode{Type: "mysql", Host: "127.0.0.1", Port: "1", User: "u", Pass: "p", Name: "n"})
	if err != nil {
		t.Fatalf("gdb.New: %v", err)
	}
	return db
}

// TestHookWiredOverContribDriver 钩子经 init 覆盖注册到 contrib mysql 驱动上: 不连库走
// "钩子 → contrib 驱动 (DoFilter/引号/格式化) → 最终 SQL" 全链路。
func TestHookWiredOverContribDriver(t *testing.T) {
	db := newOfflineDB(t)
	tctx, pctx := contexts()

	// 未被重写的方法必须透传给底层 contrib 驱动 (这里是它的标识符引号)
	if l, r := db.GetChars(); l != "`" || r != "`" {
		t.Fatalf("GetChars() = %q %q, want contrib mysql driver's backticks", l, r)
	}

	cases := []struct {
		name    string
		ctx     context.Context
		run     func(ctx context.Context) error
		want    string // 期望截获的最终 SQL (参数已内联)
		wantErr string // 非空 = 期望被钩子拒绝, 错误信息包含的关键字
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
			name: "SELECT 共享表不注入",
			ctx:  tctx,
			run: func(ctx context.Context) error {
				_, e := db.DoQuery(ctx, nil, "SELECT * FROM `sys_menu` WHERE id=?", 5)
				return e
			},
			want: "SELECT * FROM `sys_menu` WHERE id=5",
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
			want: "DELETE FROM `sys_post` WHERE (`id`=5) AND `tenant_id` = 3",
		},
		{
			name: "DELETE 平台语境不注入",
			ctx:  pctx,
			run: func(ctx context.Context) error {
				_, e := db.DoDelete(ctx, nil, "`sys_post`", " WHERE (`id`=?)", 5)
				return e
			},
			want: "DELETE FROM `sys_post` WHERE (`id`=5)",
		},
		{
			// 裸别名形态 (Model("tbl alias"), gdb 只给表名加引号): 曾为本包缺口
			// (该形态的 UPDATE/DELETE 拿不到租户条件), 已修复 —— 现在与常规形态同样注入。
			name: "DELETE 裸别名表名同样追加租户条件",
			ctx:  tctx,
			run: func(ctx context.Context) error {
				_, e := db.DoDelete(ctx, nil, "`sys_post` u", " WHERE (`u`.`id`=?)", 5)
				return e
			},
			want: "DELETE FROM `sys_post` u WHERE (`u`.`id`=5) AND `tenant_id` = 3",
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

var errRollback = errors.New("ormfill live test: rollback")

// affectedOf 读取 sql.Result 的影响行数 (gdb 的 RowsAffected 返回 (int64, error)), 失败返回 -1。
func affectedOf(res sql.Result) int64 {
	n, err := res.RowsAffected()
	if err != nil {
		return -1
	}
	return n
}

// TestLiveDatabaseWritePath 连库: 真实驱动 + 真实数据库上的完整写路径 (审计填充 / tenant_id
// 注入 / 条件追加 / 跨租户不可见 / 裸 DML 拒绝), 全部在回滚事务内完成, 结束后不留任何数据。
//
// 默认跳过。运行方式 (从 server 目录):
//
//	ORMFILL_IT_DB=1 GF_GCFG_PATH=$(pwd)/manifest/config \
//	  go test ./internal/logic/ormfill/driver/mysql/ -run Live -v
func TestLiveDatabaseWritePath(t *testing.T) {
	if os.Getenv("ORMFILL_IT_DB") == "" {
		t.Skip("连库测试默认跳过, 设置 ORMFILL_IT_DB=1 与 GF_GCFG_PATH 后运行")
	}
	tenantx.SetEnabledForTest(true)
	ctx := context.Background()
	db := g.DB()
	if _, err := db.GetValue(ctx, "SELECT 1"); err != nil {
		t.Fatalf("数据库不可达 (检查 GF_GCFG_PATH 与 database 配置): %v", err)
	}
	// tenantCtx 返回 "租户 tid + 登录用户 uid" 的 ctx。
	tenantCtx := func(tid, uid uint64) context.Context {
		c := context.WithValue(context.Background(), consts.CtxTenantKey,
			&model.TenantInfo{Id: tid, Code: "t", Name: "t", Inject: true})
		return context.WithValue(c, consts.CtxUserKey, &model.LoginUser{UserId: uid})
	}
	// sys_post: 同时带审计列 (create_id/update_id) 与 tenant_id 的隔离表, 岗位编码租户内唯一。
	code := fmt.Sprintf("ormfill_it_%d", time.Now().UnixNano())
	var rowID int64

	err := db.Transaction(ctx, func(ctx context.Context, tx gdb.TX) error {
		// INSERT: 审计字段与 tenant_id 均取自 ctx
		res, err := tx.Ctx(tenantCtx(3, 7)).Model("sys_post").Data(g.Map{"post_code": code, "post_name": "x"}).Insert()
		if err != nil {
			return err
		}
		rowID, _ = res.LastInsertId()
		rec, err := tx.Ctx(tenantCtx(3, 7)).Model("sys_post").Where("id", rowID).One()
		if err != nil || rec.IsEmpty() {
			return fmt.Errorf("inserted row not visible in its own tenant: rec=%v err=%v", rec, err)
		}
		if rec["create_id"].Uint64() != 7 || rec["update_id"].Uint64() != 7 || rec["tenant_id"].Uint64() != 3 {
			return fmt.Errorf("insert fill: create_id=%v update_id=%v tenant_id=%v, want 7/7/3",
				rec["create_id"], rec["update_id"], rec["tenant_id"])
		}

		// 跨租户不可见: SELECT 查不到
		if rec, err = tx.Ctx(tenantCtx(4, 9)).Model("sys_post").Where("id", rowID).One(); err != nil || !rec.IsEmpty() {
			return fmt.Errorf("cross-tenant select must see nothing: rec=%v err=%v", rec, err)
		}
		// 跨租户 UPDATE / 硬删影响 0 行
		if n, err := tx.Ctx(tenantCtx(4, 9)).Model("sys_post").Data(g.Map{"post_name": "hacked"}).Where("id", rowID).Update(); err != nil || affectedOf(n) != 0 {
			return fmt.Errorf("cross-tenant update must affect 0 rows: affected=%d err=%v", affectedOf(n), err)
		}
		if n, err := tx.Ctx(tenantCtx(4, 9)).Model("sys_post").Where("id", rowID).Unscoped().Delete(); err != nil || affectedOf(n) != 0 {
			return fmt.Errorf("cross-tenant delete must affect 0 rows: affected=%d err=%v", affectedOf(n), err)
		}

		// 本租户 UPDATE: update_id 取当前操作人, 影响恰好 1 行
		if n, err := tx.Ctx(tenantCtx(3, 8)).Model("sys_post").Data(g.Map{"post_name": "y"}).Where("id", rowID).Update(); err != nil || affectedOf(n) != 1 {
			return fmt.Errorf("own-tenant update: affected=%d err=%v", affectedOf(n), err)
		}
		if rec, err = tx.Ctx(tenantCtx(3, 8)).Model("sys_post").Where("id", rowID).One(); err != nil || rec["post_name"].String() != "y" || rec["update_id"].Uint64() != 8 || rec["create_id"].Uint64() != 7 {
			return fmt.Errorf("after update: name=%v create_id=%v update_id=%v err=%v, want y/7/8",
				rec["post_name"], rec["create_id"], rec["update_id"], err)
		}

		// 手写 DML 打隔离表 → 拒绝
		if _, err := tx.Ctx(tenantCtx(3, 7)).Exec("UPDATE sys_post SET post_name='z' WHERE id=?", rowID); err == nil || !strings.Contains(err.Error(), "禁止手写 DML") {
			return fmt.Errorf("raw DML over isolated table must be refused, got %v", err)
		}

		// 裸别名形态 (Model("tbl alias"), 曾为缺口已修复) 的软删: MySQL 系接受
		// UPDATE/DELETE 目标带裸别名 —— 跨租户 0 行 / 本租户恰好 1 行。
		// (gf v2.10.3 的 UPDATE 带别名会被通用 TableFields 包装层拒绝, 删路径才是暴露面;
		// SQLite 语法不接受该形态, 此处即唯一可执行的真实库端到端。)
		if n, err := tx.Ctx(tenantCtx(4, 9)).Model("sys_post p").Where("p.id", rowID).Delete(); err != nil || affectedOf(n) != 0 {
			return fmt.Errorf("bare-alias cross-tenant soft-delete must affect 0 rows: affected=%d err=%v", affectedOf(n), err)
		}
		if n, err := tx.Ctx(tenantCtx(3, 7)).Model("sys_post p").Where("p.id", rowID).Delete(); err != nil || affectedOf(n) != 1 {
			return fmt.Errorf("bare-alias own-tenant soft-delete: affected=%d err=%v", affectedOf(n), err)
		}

		// 本租户硬删恰好 1 行
		if n, err := tx.Ctx(tenantCtx(3, 7)).Model("sys_post").Where("id", rowID).Unscoped().Delete(); err != nil || affectedOf(n) != 1 {
			return fmt.Errorf("own-tenant delete: affected=%d err=%v", affectedOf(n), err)
		}
		return errRollback
	})
	if !errors.Is(err, errRollback) {
		t.Fatalf("transaction did not finish as expected: %v", err)
	}
	// 回滚后不留数据 (平台语境不带租户条件, 看得到全部)
	if n, err := db.Ctx(context.Background()).Model("sys_post").Where("post_code", code).Count(); err != nil || n != 0 {
		t.Fatalf("rollback must leave no row behind: count=%d err=%v", n, err)
	}
}
