-- ============================================================
-- Hinay Admin dm 基线 (由 tools/sqlconv 从 init.sql 自动转换, 请勿手改)
-- ⚠️ 未经真实 dm 实例回放验证 (按公开语法文档实现), 使用前请在目标库验证。
-- 重新生成: make gen-sql DIALECT=dm
-- ============================================================

-- 软删时事务内原子改写 code 为 {code}#del{unix} 防同码重建撞 uk。
-- ------------------------------------------------------------
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "sys_tenant"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "sys_tenant" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "name" VARCHAR(128) NOT NULL,
  "code" VARCHAR(64) NOT NULL,
  "contact" VARCHAR(128) NOT NULL DEFAULT '''',
  "plan" VARCHAR(32) NOT NULL DEFAULT ''standard'',
  "package_id" BIGINT NOT NULL DEFAULT 0,
  "quota_users" INT NOT NULL DEFAULT 0,
  "quota_storage" BIGINT NOT NULL DEFAULT 0,
  "expire_at" DATETIME DEFAULT NULL,
  "status" TINYINT NOT NULL DEFAULT 1,
  "remark" VARCHAR(255) NOT NULL DEFAULT '''',
  "create_id" BIGINT NOT NULL DEFAULT 0,
  "update_id" BIGINT NOT NULL DEFAULT 0,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "deleted_at" DATETIME DEFAULT NULL,
  CONSTRAINT "uk_code" UNIQUE ("code")
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_tenant__idx_package" ON "sys_tenant" ("package_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "sys_tenant" IS '租户';
COMMENT ON COLUMN "sys_tenant"."name" IS '租户名称';
COMMENT ON COLUMN "sys_tenant"."code" IS '租户标识(子域名/登录码, 全局唯一, 创建后不可变)';
COMMENT ON COLUMN "sys_tenant"."contact" IS '联系人';
COMMENT ON COLUMN "sys_tenant"."plan" IS '套餐(展示标签)';
COMMENT ON COLUMN "sys_tenant"."package_id" IS '套餐ID(sys_tenant_package, 0=自定义/未绑定)';
COMMENT ON COLUMN "sys_tenant"."quota_users" IS '用户数配额(0=不限, 预留)';
COMMENT ON COLUMN "sys_tenant"."quota_storage" IS '存储配额字节(0=不限, 预留)';
COMMENT ON COLUMN "sys_tenant"."expire_at" IS '到期时间(NULL=永久)';
COMMENT ON COLUMN "sys_tenant"."status" IS '1=启用 0=禁用';
COMMENT ON COLUMN "sys_tenant"."remark" IS '备注';

-- 平台表无 tenant_id, 管理入口仅平台超管; menu_ids 为目录/页面级 ID 的
-- JSON 数组快照, 保存时经与 sys_tenant_menu 相同的合法性校验
-- (仅目录/页面级 + 非平台专属), 同步时物化到目标租户授权集)
-- ------------------------------------------------------------
BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "sys_tenant_package" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "name" VARCHAR(64) NOT NULL,
  "menu_ids" TEXT NOT NULL,
  "status" TINYINT NOT NULL DEFAULT 1,
  "remark" VARCHAR(255) NOT NULL DEFAULT '''',
  "create_id" BIGINT NOT NULL DEFAULT 0,
  "update_id" BIGINT NOT NULL DEFAULT 0,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "deleted_at" DATETIME DEFAULT NULL,
  CONSTRAINT "uk_name" UNIQUE ("name")
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "sys_tenant_package" IS '租户套餐(应用授权集模板)';
COMMENT ON COLUMN "sys_tenant_package"."name" IS '套餐名称(全局唯一, 软删时改写防撞uk)';
COMMENT ON COLUMN "sys_tenant_package"."menu_ids" IS '应用授权集模板(目录/页面级ID的JSON数组)';
COMMENT ON COLUMN "sys_tenant_package"."status" IS '1=启用 0=停用';
COMMENT ON COLUMN "sys_tenant_package"."remark" IS '备注';

-- ------------------------------------------------------------
-- 租户应用授权关系表 (§7.1: 平台管理的租户可用菜单目录/页面级授权集,
-- 按钮随父页面闭包; 纯关系表全量重写式维护, 不进 ormfill 审计白名单)
-- ------------------------------------------------------------
BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "sys_tenant_menu" (
  "tenant_id" BIGINT NOT NULL,
  "menu_id" BIGINT NOT NULL,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY ("tenant_id", "menu_id")
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "sys_tenant_menu" IS '租户应用授权(目录/页面级, 按钮随父页面闭包)';

-- 平台租户 (id=1): 单租户部署下所有数据挂它; 运行时授权集整体豁免 (全集)
SET IDENTITY_INSERT "sys_tenant" ON;
INSERT INTO "sys_tenant" ("id","name","code","contact","status","remark") SELECT 1,'平台租户','platform','',1,'内置平台租户(id=1), 不可禁用/删除' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_tenant" WHERE "id" = 1);
SET IDENTITY_INSERT "sys_tenant" OFF;

-- 默认套餐种子: 基础协作包 (= 创建租户缺省授权模板, 与下方 sys_tenant_menu 平台行快照一致)
SET IDENTITY_INSERT "sys_tenant_package" ON;
INSERT INTO "sys_tenant_package" ("id","name","menu_ids","status","remark") SELECT 1,'基础协作包','[30,40,50,51,52,15,10,11,60,9040,9350]',1,'默认套餐: 仪表盘/个人中心/消息/文件/用户/角色/组织/岗位/租户设置' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_tenant_package" WHERE "id" = 1);
SET IDENTITY_INSERT "sys_tenant_package" OFF;

-- ------------------------------------------------------------
-- 用户表
-- ------------------------------------------------------------
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "sys_user"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "sys_user" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "tenant_id" BIGINT NOT NULL DEFAULT 1,
  "username" VARCHAR(64) NOT NULL,
  "password" VARCHAR(128) NOT NULL,
  "nickname" VARCHAR(64) NOT NULL DEFAULT '''',
  "avatar" VARCHAR(255) NOT NULL DEFAULT '''',
  "email" VARCHAR(128) NOT NULL DEFAULT '''',
  "phone" VARCHAR(32) NOT NULL DEFAULT '''',
  "province" VARCHAR(64) NOT NULL DEFAULT '''',
  "city" VARCHAR(64) NOT NULL DEFAULT '''',
  "district" VARCHAR(64) NOT NULL DEFAULT '''',
  "org_id" BIGINT NOT NULL DEFAULT 0,
  "status" TINYINT NOT NULL DEFAULT 1,
  "remark" VARCHAR(255) NOT NULL DEFAULT '''',
  "last_login_at" DATETIME DEFAULT NULL,
  "last_login_ip" VARCHAR(64) NOT NULL DEFAULT '''',
  "pwd_updated_at" DATETIME DEFAULT NULL,
  "must_change_pwd" TINYINT NOT NULL DEFAULT 0,
  "create_id" BIGINT NOT NULL DEFAULT 0,
  "update_id" BIGINT NOT NULL DEFAULT 0,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "deleted_at" DATETIME DEFAULT NULL,
  CONSTRAINT "uk_tenant_username" UNIQUE ("tenant_id", "username")
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_user__idx_tenant" ON "sys_user" ("tenant_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "sys_user" IS '系统用户';
COMMENT ON COLUMN "sys_user"."tenant_id" IS '租户ID(ORM按上下文注入)';
COMMENT ON COLUMN "sys_user"."username" IS '登录账号(租户内唯一)';
COMMENT ON COLUMN "sys_user"."password" IS 'bcrypt 加密密码';
COMMENT ON COLUMN "sys_user"."nickname" IS '昵称';
COMMENT ON COLUMN "sys_user"."avatar" IS '头像URL';
COMMENT ON COLUMN "sys_user"."email" IS '邮箱';
COMMENT ON COLUMN "sys_user"."phone" IS '手机号';
COMMENT ON COLUMN "sys_user"."province" IS '省份';
COMMENT ON COLUMN "sys_user"."city" IS '城市';
COMMENT ON COLUMN "sys_user"."district" IS '区县';
COMMENT ON COLUMN "sys_user"."org_id" IS '所属组织ID';
COMMENT ON COLUMN "sys_user"."status" IS '状态:1=启用,0=禁用';
COMMENT ON COLUMN "sys_user"."remark" IS '备注';
COMMENT ON COLUMN "sys_user"."last_login_at" IS '最近登录时间';
COMMENT ON COLUMN "sys_user"."last_login_ip" IS '最近登录IP';
COMMENT ON COLUMN "sys_user"."pwd_updated_at" IS '密码最后修改时间(有效期计算)';
COMMENT ON COLUMN "sys_user"."must_change_pwd" IS '强制改密:1=下次登录须改密';
COMMENT ON COLUMN "sys_user"."create_id" IS '创建人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_user"."update_id" IS '最后修改人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_user"."created_at" IS '创建时间';
COMMENT ON COLUMN "sys_user"."updated_at" IS '更新时间';
COMMENT ON COLUMN "sys_user"."deleted_at" IS '删除时间(软删)';

-- ------------------------------------------------------------
-- 组织机构表(无限级树形, 树根 per 租户)
-- ------------------------------------------------------------
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "sys_org"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "sys_org" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "tenant_id" BIGINT NOT NULL DEFAULT 1,
  "parent_id" BIGINT NOT NULL DEFAULT 0,
  "name" VARCHAR(64) NOT NULL,
  "leader" VARCHAR(64) NOT NULL DEFAULT '''',
  "phone" VARCHAR(32) NOT NULL DEFAULT '''',
  "email" VARCHAR(128) NOT NULL DEFAULT '''',
  "sort" INT NOT NULL DEFAULT 0,
  "status" TINYINT NOT NULL DEFAULT 1,
  "remark" VARCHAR(255) NOT NULL DEFAULT '''',
  "create_id" BIGINT NOT NULL DEFAULT 0,
  "update_id" BIGINT NOT NULL DEFAULT 0,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "deleted_at" DATETIME DEFAULT NULL
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_org__idx_parent" ON "sys_org" ("parent_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_org__idx_tenant" ON "sys_org" ("tenant_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "sys_org" IS '组织机构';
COMMENT ON COLUMN "sys_org"."tenant_id" IS '租户ID(ORM按上下文注入)';
COMMENT ON COLUMN "sys_org"."parent_id" IS '父级ID, 0=顶级';
COMMENT ON COLUMN "sys_org"."name" IS '组织名称';
COMMENT ON COLUMN "sys_org"."leader" IS '负责人';
COMMENT ON COLUMN "sys_org"."phone" IS '联系电话';
COMMENT ON COLUMN "sys_org"."email" IS '邮箱';
COMMENT ON COLUMN "sys_org"."sort" IS '排序';
COMMENT ON COLUMN "sys_org"."status" IS '状态:1=启用,0=禁用';
COMMENT ON COLUMN "sys_org"."remark" IS '备注';
COMMENT ON COLUMN "sys_org"."create_id" IS '创建人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_org"."update_id" IS '最后修改人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_org"."created_at" IS '创建时间';
COMMENT ON COLUMN "sys_org"."updated_at" IS '更新时间';
COMMENT ON COLUMN "sys_org"."deleted_at" IS '删除时间(软删)';

-- ------------------------------------------------------------
-- 角色表 (code 租户内唯一; id=3 为租户管理员模板角色, 创建租户时按域克隆)
-- ------------------------------------------------------------
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "sys_role"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "sys_role" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "tenant_id" BIGINT NOT NULL DEFAULT 1,
  "name" VARCHAR(64) NOT NULL,
  "code" VARCHAR(64) NOT NULL,
  "sort" INT NOT NULL DEFAULT 0,
  "status" TINYINT NOT NULL DEFAULT 1,
  "remark" VARCHAR(255) NOT NULL DEFAULT '''',
  "data_scope" TINYINT NOT NULL DEFAULT 1,
  "create_id" BIGINT NOT NULL DEFAULT 0,
  "update_id" BIGINT NOT NULL DEFAULT 0,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "deleted_at" DATETIME DEFAULT NULL,
  CONSTRAINT "uk_tenant_code" UNIQUE ("tenant_id", "code")
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_role__idx_tenant" ON "sys_role" ("tenant_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "sys_role" IS '系统角色';
COMMENT ON COLUMN "sys_role"."tenant_id" IS '租户ID(ORM按上下文注入)';
COMMENT ON COLUMN "sys_role"."name" IS '角色名称';
COMMENT ON COLUMN "sys_role"."code" IS '角色编码(租户内唯一)';
COMMENT ON COLUMN "sys_role"."sort" IS '排序';
COMMENT ON COLUMN "sys_role"."status" IS '状态:1=启用,0=禁用';
COMMENT ON COLUMN "sys_role"."remark" IS '备注';
COMMENT ON COLUMN "sys_role"."data_scope" IS '数据范围:1=全部,2=自定义,3=本部门,4=本部门及以下,5=仅本人';
COMMENT ON COLUMN "sys_role"."create_id" IS '创建人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_role"."update_id" IS '最后修改人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_role"."created_at" IS '创建时间';
COMMENT ON COLUMN "sys_role"."updated_at" IS '更新时间';
COMMENT ON COLUMN "sys_role"."deleted_at" IS '删除时间(软删)';

-- ------------------------------------------------------------
-- 角色自定义数据范围 <-> 组织 绑定表
-- ------------------------------------------------------------
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "sys_role_org"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "sys_role_org" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "tenant_id" BIGINT NOT NULL DEFAULT 1,
  "role_id" BIGINT NOT NULL,
  "org_id" BIGINT NOT NULL,
  "create_id" BIGINT NOT NULL DEFAULT 0,
  "update_id" BIGINT NOT NULL DEFAULT 0,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  CONSTRAINT "uk_role_org" UNIQUE ("role_id", "org_id")
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_role_org__idx_tenant" ON "sys_role_org" ("tenant_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "sys_role_org" IS '角色自定义数据范围组织绑定';
COMMENT ON COLUMN "sys_role_org"."tenant_id" IS '租户ID(ORM按上下文注入)';
COMMENT ON COLUMN "sys_role_org"."role_id" IS '角色ID';
COMMENT ON COLUMN "sys_role_org"."org_id" IS '组织ID';
COMMENT ON COLUMN "sys_role_org"."create_id" IS '创建人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_role_org"."update_id" IS '最后修改人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_role_org"."created_at" IS '创建时间';

-- ------------------------------------------------------------
-- 菜单表(目录/菜单/按钮)
-- ------------------------------------------------------------
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "sys_menu"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "sys_menu" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "parent_id" BIGINT NOT NULL DEFAULT 0,
  "name" VARCHAR(64) NOT NULL,
  "type" TINYINT NOT NULL DEFAULT 2,
  "path" VARCHAR(128) NOT NULL DEFAULT '''',
  "component" VARCHAR(128) NOT NULL DEFAULT '''',
  "icon" VARCHAR(64) NOT NULL DEFAULT '''',
  "permission" VARCHAR(128) NOT NULL DEFAULT '''',
  "sort" INT NOT NULL DEFAULT 0,
  "visible" TINYINT NOT NULL DEFAULT 1,
  "status" TINYINT NOT NULL DEFAULT 1,
  "create_id" BIGINT NOT NULL DEFAULT 0,
  "update_id" BIGINT NOT NULL DEFAULT 0,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "deleted_at" DATETIME DEFAULT NULL
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_menu__idx_parent" ON "sys_menu" ("parent_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "sys_menu" IS '系统菜单';
COMMENT ON COLUMN "sys_menu"."parent_id" IS '父级ID';
COMMENT ON COLUMN "sys_menu"."name" IS '菜单名称';
COMMENT ON COLUMN "sys_menu"."type" IS '类型:1=目录,2=菜单,3=按钮';
COMMENT ON COLUMN "sys_menu"."path" IS '路由路径';
COMMENT ON COLUMN "sys_menu"."component" IS '组件路径';
COMMENT ON COLUMN "sys_menu"."icon" IS '图标';
COMMENT ON COLUMN "sys_menu"."permission" IS '权限标识';
COMMENT ON COLUMN "sys_menu"."sort" IS '排序';
COMMENT ON COLUMN "sys_menu"."visible" IS '是否显示:1=是,0=否';
COMMENT ON COLUMN "sys_menu"."status" IS '状态:1=启用,0=禁用';
COMMENT ON COLUMN "sys_menu"."create_id" IS '创建人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_menu"."update_id" IS '最后修改人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_menu"."created_at" IS '创建时间';
COMMENT ON COLUMN "sys_menu"."updated_at" IS '更新时间';
COMMENT ON COLUMN "sys_menu"."deleted_at" IS '删除时间(软删)';

-- ------------------------------------------------------------
-- API接口资源表 (B类平台共享; menu_id 为"API归属菜单"映射, 租户角色可绑
-- API 的 menu_id 须 ∈ 租户授权集闭包; 0=平台/公共接口, 租户不可绑 —— fail-close)
-- ------------------------------------------------------------
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "sys_api"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "sys_api" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "path" VARCHAR(255) NOT NULL,
  "method" VARCHAR(10) NOT NULL,
  "group_name" VARCHAR(64) NOT NULL DEFAULT '''',
  "description" VARCHAR(255) NOT NULL DEFAULT '''',
  "menu_id" BIGINT NOT NULL DEFAULT 0,
  "create_id" BIGINT NOT NULL DEFAULT 0,
  "update_id" BIGINT NOT NULL DEFAULT 0,
  "created_at" DATETIME DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME DEFAULT CURRENT_TIMESTAMP,
  "deleted_at" DATETIME DEFAULT NULL,
  CONSTRAINT "uk_path_method" UNIQUE ("path", "method")
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "sys_api" IS 'API接口资源表';
COMMENT ON COLUMN "sys_api"."path" IS 'API路径';
COMMENT ON COLUMN "sys_api"."method" IS 'HTTP方法(GET/POST/PUT/DELETE)';
COMMENT ON COLUMN "sys_api"."group_name" IS '分组名称';
COMMENT ON COLUMN "sys_api"."description" IS '接口描述';
COMMENT ON COLUMN "sys_api"."menu_id" IS '归属菜单ID(0=平台/公共, 租户不可绑)';
COMMENT ON COLUMN "sys_api"."create_id" IS '创建人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_api"."update_id" IS '最后修改人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_api"."deleted_at" IS '删除时间(软删)';

-- ------------------------------------------------------------
-- Casbin 策略表 (兼容标准 casbin gorm-adapter 字段布局, 域化多租户模型)
-- 字段语义 (关联键均为ID, 与用户名/角色code解耦, 改名不影响权限):
--   ptype = p  (策略)        : v0=sub(角色ID), v1=obj(path 或 menu:<菜单ID>), v2=act(method), v3=domain(租户ID)
--   ptype = g  (角色继承/分组): v0=用户ID, v1=角色ID, v2=domain(租户ID)
-- 域 = 租户ID 十进制字符串 ('1'=平台域); roleId 为 DB 自增跨租户唯一, 域化防撞号放串。
-- ------------------------------------------------------------
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "casbin_rule"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "casbin_rule" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "ptype" VARCHAR(100) NOT NULL DEFAULT '''',
  "v0" VARCHAR(100) NOT NULL DEFAULT '''',
  "v1" VARCHAR(100) NOT NULL DEFAULT '''',
  "v2" VARCHAR(100) NOT NULL DEFAULT '''',
  "v3" VARCHAR(100) NOT NULL DEFAULT '''',
  "v4" VARCHAR(100) NOT NULL DEFAULT '''',
  "v5" VARCHAR(100) NOT NULL DEFAULT '''',
  CONSTRAINT "uk_casbin_rule" UNIQUE ("ptype","v0","v1","v2","v3","v4","v5")
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "casbin_rule__idx_ptype" ON "casbin_rule" ("ptype")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "casbin_rule" IS 'Casbin 策略';
COMMENT ON COLUMN "casbin_rule"."ptype" IS '策略类型: p / g / g2 ...';
COMMENT ON COLUMN "casbin_rule"."v0" IS 'p:sub(角色ID) | g:用户ID';
COMMENT ON COLUMN "casbin_rule"."v1" IS 'p:obj(path/menu:菜单ID) | g:角色ID';
COMMENT ON COLUMN "casbin_rule"."v2" IS 'p:act(method) | g:domain(租户ID)';
COMMENT ON COLUMN "casbin_rule"."v3" IS 'p:domain(租户ID)';
COMMENT ON COLUMN "casbin_rule"."v4" IS '预留字段';
COMMENT ON COLUMN "casbin_rule"."v5" IS '预留字段';

-- ------------------------------------------------------------
-- 消息通知: 主表 (系统通知 + 私信共用)
--   type=1 系统通知 (target_scope: 1=全员 / 2=指定角色 / 3=指定用户)
--   type=2 私信通知 (receiver_id 为接收人, target_scope=0)
-- ------------------------------------------------------------
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "biz_message"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "biz_message" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "tenant_id" BIGINT NOT NULL DEFAULT 1,
  "type" TINYINT NOT NULL,
  "title" VARCHAR(128) NOT NULL,
  "content" TEXT NOT NULL,
  "level" TINYINT NOT NULL DEFAULT 1,
  "sender_id" BIGINT NOT NULL DEFAULT 0,
  "target_scope" TINYINT NOT NULL DEFAULT 0,
  "receiver_id" BIGINT NOT NULL DEFAULT 0,
  "ref_type" VARCHAR(32) NOT NULL DEFAULT '''',
  "ref_id" BIGINT NOT NULL DEFAULT 0,
  "status" TINYINT NOT NULL DEFAULT 1,
  "create_id" BIGINT NOT NULL DEFAULT 0,
  "update_id" BIGINT NOT NULL DEFAULT 0,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "deleted_at" DATETIME DEFAULT NULL
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "biz_message__idx_tenant" ON "biz_message" ("tenant_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "biz_message__idx_type_receiver" ON "biz_message" ("type","receiver_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "biz_message__idx_sender" ON "biz_message" ("sender_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "biz_message__idx_ref" ON "biz_message" ("ref_type","ref_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "biz_message" IS '消息通知';
COMMENT ON COLUMN "biz_message"."tenant_id" IS '租户ID(ORM按上下文注入)';
COMMENT ON COLUMN "biz_message"."type" IS '消息类型:1=系统通知,2=私信';
COMMENT ON COLUMN "biz_message"."title" IS '标题';
COMMENT ON COLUMN "biz_message"."content" IS '内容';
COMMENT ON COLUMN "biz_message"."level" IS '级别:1=普通,2=重要,3=紧急';
COMMENT ON COLUMN "biz_message"."sender_id" IS '发送人ID';
COMMENT ON COLUMN "biz_message"."target_scope" IS '系统通知范围:1=all,2=role,3=user;私信=0';
COMMENT ON COLUMN "biz_message"."receiver_id" IS '私信接收者ID';
COMMENT ON COLUMN "biz_message"."ref_type" IS '跳转引用类型:flow=审批流程; 空=无引用';
COMMENT ON COLUMN "biz_message"."ref_id" IS '跳转引用ID(如流程实例ID)';
COMMENT ON COLUMN "biz_message"."status" IS '状态:1=已发布,0=草稿';
COMMENT ON COLUMN "biz_message"."create_id" IS '创建人ID(ORM自动填充)';
COMMENT ON COLUMN "biz_message"."update_id" IS '最后修改人ID(ORM自动填充)';
COMMENT ON COLUMN "biz_message"."created_at" IS '创建时间';
COMMENT ON COLUMN "biz_message"."updated_at" IS '更新时间';
COMMENT ON COLUMN "biz_message"."deleted_at" IS '删除时间(软删)';

-- ------------------------------------------------------------
-- 消息通知: 系统通知定向目标 (target_scope=2/3 时使用)
-- ------------------------------------------------------------
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "biz_message_target"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "biz_message_target" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "message_id" BIGINT NOT NULL,
  "target_type" TINYINT NOT NULL,
  "target_id" BIGINT NOT NULL
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "biz_message_target__idx_msg" ON "biz_message_target" ("message_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "biz_message_target__idx_tgt" ON "biz_message_target" ("target_type","target_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "biz_message_target" IS '消息通知定向目标';
COMMENT ON COLUMN "biz_message_target"."message_id" IS '消息ID';
COMMENT ON COLUMN "biz_message_target"."target_type" IS '目标类型:2=role,3=user';
COMMENT ON COLUMN "biz_message_target"."target_id" IS '角色ID或用户ID';

-- ------------------------------------------------------------
-- 消息通知: 已读关系 (按用户独立记录)
--   兼具 "个人删除" 场景: hidden=1 表示从该用户的收件箱视角隐藏
-- ------------------------------------------------------------
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "biz_message_read"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "biz_message_read" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "message_id" BIGINT NOT NULL,
  "user_id" BIGINT NOT NULL,
  "read_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "hidden" TINYINT NOT NULL DEFAULT 0,
  CONSTRAINT "uk_msg_user" UNIQUE ("message_id","user_id")
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "biz_message_read__idx_user" ON "biz_message_read" ("user_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "biz_message_read" IS '消息已读关系';
COMMENT ON COLUMN "biz_message_read"."message_id" IS '消息ID';
COMMENT ON COLUMN "biz_message_read"."user_id" IS '用户ID';
COMMENT ON COLUMN "biz_message_read"."read_at" IS '阅读时间';
COMMENT ON COLUMN "biz_message_read"."hidden" IS '是否在收件箱视角隐藏(个人删除):1=是';

-- ------------------------------------------------------------
-- (公告模块已移除, 由「消息通知」中的「系统通知(全员)」覆盖其使用场景)
-- ------------------------------------------------------------
-- ============================================================
-- 种子数据
-- 默认账号: admin / 123456
-- bcrypt hash for "123456" (cost=10)
-- ============================================================
SET IDENTITY_INSERT "sys_user" ON;
INSERT INTO "sys_user" ("id","username","password","nickname","status","must_change_pwd") SELECT 1,'admin','$2a$10$tUEhjYhhbY4OgzKvJRZZWexJRuKuaWFoKFb3U0PRnVjXpSBgvyEDK','超级管理员',1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_user" WHERE "id" = 1);
SET IDENTITY_INSERT "sys_user" OFF;

SET IDENTITY_INSERT "sys_role" ON;
INSERT INTO "sys_role" ("id","name","code","sort","status","remark","data_scope") SELECT 1,'超级管理员','admin',1,1,'内置最高权限角色(平台超管, 仅平台租户可授予)',1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_role" WHERE "id" = 1);
INSERT INTO "sys_role" ("id","name","code","sort","status","remark","data_scope") SELECT 2,'普通用户','common',2,1,'示例普通角色',5 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_role" WHERE "id" = 2);
INSERT INTO "sys_role" ("id","name","code","sort","status","remark","data_scope") SELECT 3,'租户管理员','tenant_admin',3,1,'租户管理员模板角色(创建租户时按域克隆, 域1快照即默认授权集)',1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_role" WHERE "id" = 3);
SET IDENTITY_INSERT "sys_role" OFF;

-- 菜单(目录 + 仪表盘 + 个人中心 + 系统管理 + 公告)
-- 个人中心: visible=0 不在侧边栏展示 (仅从顶部头像下拉进入), 但仍在菜单管理表中可见可维护
-- 按钮权限(visible=0, type=3)
-- 消息中心 (目录 + 子菜单 + 按钮权限)
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 30,0,'仪表盘',2,'/dashboard','dashboard','Odometer','dashboard:view',1,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 30);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 40,0,'个人中心',2,'/profile','profile','User','profile:view',2,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 40);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 1,0,'系统管理',1,'/system','Layout','Setting','system',10,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 1);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 2,0,'系统监控',1,'/monitor','Layout','Monitor','monitor',20,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 2);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 3,0,'系统工具',1,'/tool','Layout','Tools','tool',25,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 3);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 10,1,'用户管理',2,'/system/users','system/users/index','User','system:user:list',11,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 10);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 11,1,'角色管理',2,'/system/roles','system/roles/index','UserFilled','system:role:list',12,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 11);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 12,1,'菜单管理',2,'/system/menus','system/menus/index','Menu','system:menu:list',13,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 12);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 13,1,'API管理',2,'/system/apis','system/apis/index','Connection','system:api:list',14,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 13);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 101,10,'用户新增',3,'','','','system:user:create',1,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 101);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 102,10,'用户修改',3,'','','','system:user:update',2,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 102);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 103,10,'用户删除',3,'','','','system:user:delete',3,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 103);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 111,11,'角色新增',3,'','','','system:role:create',1,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 111);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 112,11,'角色修改',3,'','','','system:role:update',2,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 112);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 113,11,'角色删除',3,'','','','system:role:delete',3,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 113);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 114,11,'角色授权',3,'','','','system:role:assign',4,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 114);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 121,12,'菜单新增',3,'','','','system:menu:create',1,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 121);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 122,12,'菜单修改',3,'','','','system:menu:update',2,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 122);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 123,12,'菜单删除',3,'','','','system:menu:delete',3,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 123);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 131,13,'API新增',3,'','','','system:api:create',1,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 131);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 132,13,'API修改',3,'','','','system:api:update',2,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 132);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 133,13,'API删除',3,'','','','system:api:delete',3,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 133);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 50,0,'消息中心',1,'/message','Layout','ChatDotRound','message',30,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 50);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 51,50,'系统通知',2,'/message/system','message/system/index','Bell','message:system:list',31,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 51);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 52,50,'私信通知',2,'/message/private','message/private/index','Message','message:private:list',32,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 52);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 511,51,'系统通知发布',3,'','','','message:system:send',1,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 511);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 512,51,'系统通知删除',3,'','','','message:system:delete',2,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 512);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 521,52,'私信发送',3,'','','','message:private:send',1,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 521);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 522,52,'私信删除',3,'','','','message:delete',2,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 522);
SET IDENTITY_INSERT "sys_menu" OFF;

-- API接口资源初始数据
-- 认证分组
-- 用户管理
-- 角色管理
-- 菜单管理
-- API管理
-- 消息通知
-- 历史缺漏补种 (tools/genapi -check 扫描发现: TOTP/SSE/头像/全量下拉/重置密码)
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/login','POST','认证','用户登录' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/login' AND "method" = 'POST' AND "group_name" = '认证' AND "description" = '用户登录');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/refresh','POST','认证','刷新Token' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/refresh' AND "method" = 'POST' AND "group_name" = '认证' AND "description" = '刷新Token');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/logout','POST','认证','用户登出' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/logout' AND "method" = 'POST' AND "group_name" = '认证' AND "description" = '用户登出');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/userInfo','GET','认证','获取当前用户信息' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/userInfo' AND "method" = 'GET' AND "group_name" = '认证' AND "description" = '获取当前用户信息');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/menus','GET','认证','获取当前用户菜单' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/menus' AND "method" = 'GET' AND "group_name" = '认证' AND "description" = '获取当前用户菜单');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/profile','GET','认证','个人中心详情' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/profile' AND "method" = 'GET' AND "group_name" = '认证' AND "description" = '个人中心详情');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/profile','PUT','认证','修改个人资料' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/profile' AND "method" = 'PUT' AND "group_name" = '认证' AND "description" = '修改个人资料');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/password','PUT','认证','修改密码' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/password' AND "method" = 'PUT' AND "group_name" = '认证' AND "description" = '修改密码');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/captcha','GET','认证','获取图形验证码(公开)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/captcha' AND "method" = 'GET' AND "group_name" = '认证' AND "description" = '获取图形验证码(公开)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/register','POST','认证','用户注册(公开, 受 sys.allow_register 开关控制)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/register' AND "method" = 'POST' AND "group_name" = '认证' AND "description" = '用户注册(公开, 受 sys.allow_register 开关控制)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/register/status','GET','认证','查询注册开关(公开)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/register/status' AND "method" = 'GET' AND "group_name" = '认证' AND "description" = '查询注册开关(公开)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/users','GET','用户管理','获取用户列表' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/users' AND "method" = 'GET' AND "group_name" = '用户管理' AND "description" = '获取用户列表');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/users','POST','用户管理','创建用户' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/users' AND "method" = 'POST' AND "group_name" = '用户管理' AND "description" = '创建用户');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/users/:id','GET','用户管理','获取用户详情' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/users/:id' AND "method" = 'GET' AND "group_name" = '用户管理' AND "description" = '获取用户详情');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/users/:id','PUT','用户管理','更新用户' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/users/:id' AND "method" = 'PUT' AND "group_name" = '用户管理' AND "description" = '更新用户');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/users/:id','DELETE','用户管理','删除用户' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/users/:id' AND "method" = 'DELETE' AND "group_name" = '用户管理' AND "description" = '删除用户');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/users/:id/roles','PUT','用户管理','设置用户角色' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/users/:id/roles' AND "method" = 'PUT' AND "group_name" = '用户管理' AND "description" = '设置用户角色');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/roles','GET','角色管理','获取角色列表' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/roles' AND "method" = 'GET' AND "group_name" = '角色管理' AND "description" = '获取角色列表');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/roles','POST','角色管理','创建角色' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/roles' AND "method" = 'POST' AND "group_name" = '角色管理' AND "description" = '创建角色');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/roles/:id','GET','角色管理','获取角色详情' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/roles/:id' AND "method" = 'GET' AND "group_name" = '角色管理' AND "description" = '获取角色详情');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/roles/:id','PUT','角色管理','更新角色' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/roles/:id' AND "method" = 'PUT' AND "group_name" = '角色管理' AND "description" = '更新角色');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/roles/:id','DELETE','角色管理','删除角色' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/roles/:id' AND "method" = 'DELETE' AND "group_name" = '角色管理' AND "description" = '删除角色');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/roles/:id/menus','PUT','角色管理','设置角色菜单' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/roles/:id/menus' AND "method" = 'PUT' AND "group_name" = '角色管理' AND "description" = '设置角色菜单');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/roles/:id/menus','GET','角色管理','获取角色菜单' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/roles/:id/menus' AND "method" = 'GET' AND "group_name" = '角色管理' AND "description" = '获取角色菜单');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/roles/:id/apis','PUT','角色管理','设置角色API权限' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/roles/:id/apis' AND "method" = 'PUT' AND "group_name" = '角色管理' AND "description" = '设置角色API权限');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/roles/:id/apis','GET','角色管理','获取角色API权限' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/roles/:id/apis' AND "method" = 'GET' AND "group_name" = '角色管理' AND "description" = '获取角色API权限');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/menus','GET','菜单管理','获取菜单列表' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/menus' AND "method" = 'GET' AND "group_name" = '菜单管理' AND "description" = '获取菜单列表');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/menus','POST','菜单管理','创建菜单' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/menus' AND "method" = 'POST' AND "group_name" = '菜单管理' AND "description" = '创建菜单');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/menus/:id','GET','菜单管理','获取菜单详情' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/menus/:id' AND "method" = 'GET' AND "group_name" = '菜单管理' AND "description" = '获取菜单详情');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/menus/:id','PUT','菜单管理','更新菜单' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/menus/:id' AND "method" = 'PUT' AND "group_name" = '菜单管理' AND "description" = '更新菜单');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/menus/:id','DELETE','菜单管理','删除菜单' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/menus/:id' AND "method" = 'DELETE' AND "group_name" = '菜单管理' AND "description" = '删除菜单');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/menus/tree','GET','菜单管理','获取菜单树' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/menus/tree' AND "method" = 'GET' AND "group_name" = '菜单管理' AND "description" = '获取菜单树');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/apis','GET','API管理','获取API列表' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/apis' AND "method" = 'GET' AND "group_name" = 'API管理' AND "description" = '获取API列表');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/apis','POST','API管理','创建API' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/apis' AND "method" = 'POST' AND "group_name" = 'API管理' AND "description" = '创建API');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/apis/:id','GET','API管理','获取API详情' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/apis/:id' AND "method" = 'GET' AND "group_name" = 'API管理' AND "description" = '获取API详情');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/apis/:id','PUT','API管理','更新API' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/apis/:id' AND "method" = 'PUT' AND "group_name" = 'API管理' AND "description" = '更新API');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/apis/:id','DELETE','API管理','删除API' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/apis/:id' AND "method" = 'DELETE' AND "group_name" = 'API管理' AND "description" = '删除API');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/message','GET','消息通知','管理-消息列表' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/message' AND "method" = 'GET' AND "group_name" = '消息通知' AND "description" = '管理-消息列表');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/message/system','POST','消息通知','发布系统通知' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/message/system' AND "method" = 'POST' AND "group_name" = '消息通知' AND "description" = '发布系统通知');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/message/private','POST','消息通知','发送私信' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/message/private' AND "method" = 'POST' AND "group_name" = '消息通知' AND "description" = '发送私信');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/message/inbox','GET','消息通知','我的收件箱' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/message/inbox' AND "method" = 'GET' AND "group_name" = '消息通知' AND "description" = '我的收件箱');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/message/inbox/:id','GET','消息通知','阅读详情(自动已读)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/message/inbox/:id' AND "method" = 'GET' AND "group_name" = '消息通知' AND "description" = '阅读详情(自动已读)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/message/inbox/:id','DELETE','消息通知','从我的收件箱中删除' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/message/inbox/:id' AND "method" = 'DELETE' AND "group_name" = '消息通知' AND "description" = '从我的收件箱中删除');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/message/unread-count','GET','消息通知','未读数量' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/message/unread-count' AND "method" = 'GET' AND "group_name" = '消息通知' AND "description" = '未读数量');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/message/read-all','PUT','消息通知','全部标记为已读' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/message/read-all' AND "method" = 'PUT' AND "group_name" = '消息通知' AND "description" = '全部标记为已读');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/message/:id','GET','消息通知','消息详情' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/message/:id' AND "method" = 'GET' AND "group_name" = '消息通知' AND "description" = '消息详情');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/message/:id','DELETE','消息通知','管理员删除消息' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/message/:id' AND "method" = 'DELETE' AND "group_name" = '消息通知' AND "description" = '管理员删除消息');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/message/:id/read','PUT','消息通知','标记为已读' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/message/:id/read' AND "method" = 'PUT' AND "group_name" = '消息通知' AND "description" = '标记为已读');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/avatar','POST','认证','上传头像' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/avatar' AND "method" = 'POST' AND "group_name" = '认证' AND "description" = '上传头像');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/login/totp','POST','认证','两步验证登录' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/login/totp' AND "method" = 'POST' AND "group_name" = '认证' AND "description" = '两步验证登录');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/public-key','GET','认证','获取登录加密公钥' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/public-key' AND "method" = 'GET' AND "group_name" = '认证' AND "description" = '获取登录加密公钥');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/totp/disable','PUT','认证','解绑两步验证' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/totp/disable' AND "method" = 'PUT' AND "group_name" = '认证' AND "description" = '解绑两步验证');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/totp/enable','PUT','认证','绑定两步验证' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/totp/enable' AND "method" = 'PUT' AND "group_name" = '认证' AND "description" = '绑定两步验证');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/totp/setup','GET','认证','生成两步验证密钥' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/totp/setup' AND "method" = 'GET' AND "group_name" = '认证' AND "description" = '生成两步验证密钥');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/message/events','GET','消息通知','消息事件流(SSE)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/message/events' AND "method" = 'GET' AND "group_name" = '消息通知' AND "description" = '消息事件流(SSE)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/apis/all','GET','API管理','全量API' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/apis/all' AND "method" = 'GET' AND "group_name" = 'API管理' AND "description" = '全量API');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/roles/all','GET','角色管理','全量角色' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/roles/all' AND "method" = 'GET' AND "group_name" = '角色管理' AND "description" = '全量角色');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/users/{id}/password','PUT','用户管理','重置密码' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/users/{id}/password' AND "method" = 'PUT' AND "group_name" = '用户管理' AND "description" = '重置密码');

-- Casbin: 角色继承(g) + 策略(p) —— 域化模型 (域 v3/v2 = 租户ID, '1'=平台域)
-- g: 用户ID-角色ID 映射 (v2=域); p: 角色ID-资源-操作 策略 (v3=域)
-- 内置超管角色(id=1) 不种 p 策略, 仅保留 g 映射用于平台超管判定:
-- API 侧 Casbin 中间件对平台超管全放行, 菜单侧 /auth/menus 对平台超管返回全量启用菜单。
-- 租户管理员模板角色(id=3, 域1): 默认授权集 = 基础协作包闭包, 创建租户时按域克隆换新 roleId。
-- g 策略: 用户1(admin) 属于角色1(admin, 平台超管), 域1
-- p 策略: common 角色菜单权限(仪表盘 + 个人中心 + 消息中心), 域1
-- p 策略: common 角色API权限, 域1
-- p 策略: common 消息通知 (收件箱 + 标记已读 + 发送私信 + 个人删除), 域1
-- p 策略: tenant_admin 模板角色(id=3)菜单权限 —— 基础协作包闭包 (域1快照):
-- 30仪表盘/40个人中心/50消息中心(51,52+按钮)/15文件管理/10用户/11角色/60组织/9040岗位
-- p 策略: tenant_admin 模板角色 API 权限 (menu_id ∈ 授权集闭包的接口), 域1
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'g','1','1','1','','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'g' AND "v0" = '1' AND "v1" = '1' AND "v2" = '1' AND "v3" = '' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','2','menu:30','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '2' AND "v1" = 'menu:30' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','2','menu:40','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '2' AND "v1" = 'menu:40' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','2','menu:50','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '2' AND "v1" = 'menu:50' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','2','menu:52','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '2' AND "v1" = 'menu:52' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','2','menu:521','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '2' AND "v1" = 'menu:521' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','2','menu:522','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '2' AND "v1" = 'menu:522' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','2','/api/v1/auth/*','*','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '2' AND "v1" = '/api/v1/auth/*' AND "v2" = '*' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','2','/api/v1/message/inbox','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '2' AND "v1" = '/api/v1/message/inbox' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','2','/api/v1/message/inbox/*','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '2' AND "v1" = '/api/v1/message/inbox/*' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','2','/api/v1/message/inbox/*','DELETE','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '2' AND "v1" = '/api/v1/message/inbox/*' AND "v2" = 'DELETE' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','2','/api/v1/message/unread-count','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '2' AND "v1" = '/api/v1/message/unread-count' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','2','/api/v1/message/read-all','PUT','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '2' AND "v1" = '/api/v1/message/read-all' AND "v2" = 'PUT' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','2','/api/v1/message/*/read','PUT','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '2' AND "v1" = '/api/v1/message/*/read' AND "v2" = 'PUT' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','2','/api/v1/system/users','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '2' AND "v1" = '/api/v1/system/users' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','2','/api/v1/message/private','POST','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '2' AND "v1" = '/api/v1/message/private' AND "v2" = 'POST' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:30','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:30' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:40','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:40' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:50','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:50' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:51','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:51' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:52','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:52' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:511','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:511' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:512','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:512' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:521','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:521' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:522','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:522' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:15','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:15' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:151','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:151' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:152','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:152' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:10','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:10' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:101','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:101' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:102','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:102' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:103','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:103' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:11','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:11' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:111','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:111' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:112','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:112' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:113','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:113' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:114','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:114' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:60','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:60' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:601','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:601' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:602','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:602' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:603','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:603' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:9040','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:9040' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:9350','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:9350' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:9351','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:9351' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:9041','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:9041' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:9042','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:9042' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','menu:9043','access','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = 'menu:9043' AND "v2" = 'access' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/users','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/users' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/users','POST','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/users' AND "v2" = 'POST' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/users/:id','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/users/:id' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/users/:id','PUT','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/users/:id' AND "v2" = 'PUT' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/users/:id','DELETE','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/users/:id' AND "v2" = 'DELETE' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/users/:id/roles','PUT','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/users/:id/roles' AND "v2" = 'PUT' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/users/{id}/password','PUT','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/users/{id}/password' AND "v2" = 'PUT' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/users/export','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/users/export' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/users/import','POST','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/users/import' AND "v2" = 'POST' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/users/import-template','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/users/import-template' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/roles','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/roles' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/roles','POST','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/roles' AND "v2" = 'POST' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/roles/all','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/roles/all' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/roles/:id','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/roles/:id' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/roles/:id','PUT','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/roles/:id' AND "v2" = 'PUT' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/roles/:id','DELETE','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/roles/:id' AND "v2" = 'DELETE' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/roles/:id/menus','PUT','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/roles/:id/menus' AND "v2" = 'PUT' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/roles/:id/menus','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/roles/:id/menus' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/roles/:id/apis','PUT','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/roles/:id/apis' AND "v2" = 'PUT' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/roles/:id/apis','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/roles/:id/apis' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/menus/tree','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/menus/tree' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/apis/all','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/apis/all' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/configs','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/configs' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/configs','POST','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/configs' AND "v2" = 'POST' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/configs/:id','PUT','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/configs/:id' AND "v2" = 'PUT' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/orgs','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/orgs' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/orgs','POST','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/orgs' AND "v2" = 'POST' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/orgs/:id','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/orgs/:id' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/orgs/:id','PUT','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/orgs/:id' AND "v2" = 'PUT' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/orgs/:id','DELETE','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/orgs/:id' AND "v2" = 'DELETE' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/orgs/tree','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/orgs/tree' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/posts','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/posts' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/posts/all','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/posts/all' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/posts','POST','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/posts' AND "v2" = 'POST' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/posts/{id}','PUT','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/posts/{id}' AND "v2" = 'PUT' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/posts/{id}','DELETE','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/posts/{id}' AND "v2" = 'DELETE' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/posts/{id}/members','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/posts/{id}/members' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/posts/{id}/members','POST','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/posts/{id}/members' AND "v2" = 'POST' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/posts/members/{relId}','DELETE','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/posts/members/{relId}' AND "v2" = 'DELETE' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/files','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/files' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/files/upload','POST','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/files/upload' AND "v2" = 'POST' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/files/presign','POST','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/files/presign' AND "v2" = 'POST' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/files/presign/confirm','POST','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/files/presign/confirm' AND "v2" = 'POST' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/system/files/:id','DELETE','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/system/files/:id' AND "v2" = 'DELETE' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/message','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/message' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/message/system','POST','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/message/system' AND "v2" = 'POST' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/message/:id','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/message/:id' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/message/:id','DELETE','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/message/:id' AND "v2" = 'DELETE' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/message/inbox','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/message/inbox' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/message/inbox/:id','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/message/inbox/:id' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/message/inbox/:id','DELETE','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/message/inbox/:id' AND "v2" = 'DELETE' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/message/unread-count','GET','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/message/unread-count' AND "v2" = 'GET' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/message/read-all','PUT','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/message/read-all' AND "v2" = 'PUT' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/message/*/read','PUT','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/message/*/read' AND "v2" = 'PUT' AND "v3" = '1' AND "v4" = '' AND "v5" = '');
INSERT INTO "casbin_rule" ("ptype","v0","v1","v2","v3","v4","v5") SELECT 'p','3','/api/v1/message/private','POST','1','','' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "casbin_rule" WHERE "ptype" = 'p' AND "v0" = '3' AND "v1" = '/api/v1/message/private' AND "v2" = 'POST' AND "v3" = '1' AND "v4" = '' AND "v5" = '');

-- 租户应用授权集种子 (§7.1): 平台租户(id=1)整体豁免, 此处种子为默认模板快照
-- (基础协作包目录/页面级, 按钮随父闭包), 供创建向导预览与扩缩联动参照。
INSERT INTO "sys_tenant_menu" ("tenant_id","menu_id") SELECT 1,30 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_tenant_menu" WHERE "tenant_id" = 1 AND "menu_id" = 30);
INSERT INTO "sys_tenant_menu" ("tenant_id","menu_id") SELECT 1,40 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_tenant_menu" WHERE "tenant_id" = 1 AND "menu_id" = 40);
INSERT INTO "sys_tenant_menu" ("tenant_id","menu_id") SELECT 1,50 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_tenant_menu" WHERE "tenant_id" = 1 AND "menu_id" = 50);
INSERT INTO "sys_tenant_menu" ("tenant_id","menu_id") SELECT 1,51 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_tenant_menu" WHERE "tenant_id" = 1 AND "menu_id" = 51);
INSERT INTO "sys_tenant_menu" ("tenant_id","menu_id") SELECT 1,52 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_tenant_menu" WHERE "tenant_id" = 1 AND "menu_id" = 52);
INSERT INTO "sys_tenant_menu" ("tenant_id","menu_id") SELECT 1,15 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_tenant_menu" WHERE "tenant_id" = 1 AND "menu_id" = 15);
INSERT INTO "sys_tenant_menu" ("tenant_id","menu_id") SELECT 1,10 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_tenant_menu" WHERE "tenant_id" = 1 AND "menu_id" = 10);
INSERT INTO "sys_tenant_menu" ("tenant_id","menu_id") SELECT 1,11 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_tenant_menu" WHERE "tenant_id" = 1 AND "menu_id" = 11);
INSERT INTO "sys_tenant_menu" ("tenant_id","menu_id") SELECT 1,60 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_tenant_menu" WHERE "tenant_id" = 1 AND "menu_id" = 60);
INSERT INTO "sys_tenant_menu" ("tenant_id","menu_id") SELECT 1,9040 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_tenant_menu" WHERE "tenant_id" = 1 AND "menu_id" = 9040);
INSERT INTO "sys_tenant_menu" ("tenant_id","menu_id") SELECT 1,9350 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_tenant_menu" WHERE "tenant_id" = 1 AND "menu_id" = 9350);

-- ------------------------------------------------------------
-- 操作日志: 由中间件自动写入, 记录 POST/PUT/DELETE 操作(含成功/失败/未授权)
-- ------------------------------------------------------------
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "sys_audit_log"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "sys_audit_log" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "tenant_id" BIGINT NOT NULL DEFAULT 1,
  "user_id" BIGINT NOT NULL DEFAULT 0,
  "username" VARCHAR(64) NOT NULL DEFAULT '''',
  "action" VARCHAR(64) NOT NULL DEFAULT '''',
  "resource" VARCHAR(64) NOT NULL DEFAULT '''',
  "resource_id" VARCHAR(64) NOT NULL DEFAULT '''',
  "method" VARCHAR(10) NOT NULL DEFAULT '''',
  "path" VARCHAR(255) NOT NULL DEFAULT '''',
  "status_code" INT NOT NULL DEFAULT 0,
  "code" INT NOT NULL DEFAULT 0,
  "message" VARCHAR(512) NOT NULL DEFAULT '''',
  "duration_ms" INT NOT NULL DEFAULT 0,
  "request_id" VARCHAR(64) NOT NULL DEFAULT '''',
  "detail" TEXT NOT NULL,
  "ip" VARCHAR(64) NOT NULL DEFAULT '''',
  "user_agent" VARCHAR(512) NOT NULL DEFAULT '''',
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_audit_log__idx_tenant" ON "sys_audit_log" ("tenant_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_audit_log__idx_user" ON "sys_audit_log" ("user_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_audit_log__idx_action" ON "sys_audit_log" ("action")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_audit_log__idx_resource" ON "sys_audit_log" ("resource")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_audit_log__idx_created" ON "sys_audit_log" ("created_at")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_audit_log__idx_code" ON "sys_audit_log" ("code")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "sys_audit_log" IS '操作日志';
COMMENT ON COLUMN "sys_audit_log"."tenant_id" IS '租户ID(记录归属, 平台可查全量)';
COMMENT ON COLUMN "sys_audit_log"."user_id" IS '用户ID';
COMMENT ON COLUMN "sys_audit_log"."username" IS '用户名';
COMMENT ON COLUMN "sys_audit_log"."action" IS '操作类型(create/update/delete/upload/login/...)';
COMMENT ON COLUMN "sys_audit_log"."resource" IS '操作资源(如user/role/menu/dict/file)';
COMMENT ON COLUMN "sys_audit_log"."resource_id" IS '资源标识';
COMMENT ON COLUMN "sys_audit_log"."method" IS 'HTTP方法';
COMMENT ON COLUMN "sys_audit_log"."path" IS '请求路径';
COMMENT ON COLUMN "sys_audit_log"."status_code" IS 'HTTP状态码';
COMMENT ON COLUMN "sys_audit_log"."code" IS '业务码(0=成功)';
COMMENT ON COLUMN "sys_audit_log"."message" IS '业务消息/失败原因';
COMMENT ON COLUMN "sys_audit_log"."duration_ms" IS '耗时(毫秒)';
COMMENT ON COLUMN "sys_audit_log"."request_id" IS '请求ID(链路追踪)';
COMMENT ON COLUMN "sys_audit_log"."detail" IS '详情(脱敏后的请求体)';
COMMENT ON COLUMN "sys_audit_log"."ip" IS 'IP地址';
COMMENT ON COLUMN "sys_audit_log"."user_agent" IS 'User-Agent';
COMMENT ON COLUMN "sys_audit_log"."created_at" IS '创建时间';

-- ------------------------------------------------------------
-- 接口日志: 由中间件自动写入, 全方法访问流水 (GET 查询亦留痕),
-- 超过耗时阈值 (accessLog.slowMs) 打慢接口标记; 与操作日志互补 ——
-- 操作日志只记写操作并带脱敏请求体, 本表记"谁在什么时候调了什么接口、多快"。
-- ------------------------------------------------------------
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "sys_access_log"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "sys_access_log" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "tenant_id" BIGINT NOT NULL DEFAULT 1,
  "user_id" BIGINT NOT NULL DEFAULT 0,
  "username" VARCHAR(64) NOT NULL DEFAULT '''',
  "method" VARCHAR(10) NOT NULL DEFAULT '''',
  "path" VARCHAR(255) NOT NULL DEFAULT '''',
  "query" VARCHAR(512) NOT NULL DEFAULT '''',
  "status_code" INT NOT NULL DEFAULT 0,
  "code" INT NOT NULL DEFAULT 0,
  "duration_ms" INT NOT NULL DEFAULT 0,
  "slow" TINYINT NOT NULL DEFAULT 0,
  "request_id" VARCHAR(64) NOT NULL DEFAULT '''',
  "ip" VARCHAR(64) NOT NULL DEFAULT '''',
  "user_agent" VARCHAR(512) NOT NULL DEFAULT '''',
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_access_log__idx_tenant" ON "sys_access_log" ("tenant_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_access_log__idx_user" ON "sys_access_log" ("user_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_access_log__idx_path" ON "sys_access_log" ("path")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_access_log__idx_slow" ON "sys_access_log" ("slow")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_access_log__idx_created" ON "sys_access_log" ("created_at")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "sys_access_log" IS '接口日志';
COMMENT ON COLUMN "sys_access_log"."tenant_id" IS '租户ID(记录归属, 平台可查全量)';
COMMENT ON COLUMN "sys_access_log"."user_id" IS '用户ID(匿名请求为0)';
COMMENT ON COLUMN "sys_access_log"."username" IS '用户名(匿名请求为空)';
COMMENT ON COLUMN "sys_access_log"."method" IS 'HTTP方法';
COMMENT ON COLUMN "sys_access_log"."path" IS '请求路径';
COMMENT ON COLUMN "sys_access_log"."query" IS 'URL查询串(GET筛选条件)';
COMMENT ON COLUMN "sys_access_log"."status_code" IS 'HTTP状态码';
COMMENT ON COLUMN "sys_access_log"."code" IS '业务码(0=成功; 二进制/超大响应不解析记0)';
COMMENT ON COLUMN "sys_access_log"."duration_ms" IS '耗时(毫秒)';
COMMENT ON COLUMN "sys_access_log"."slow" IS '慢接口标记:1=耗时超过阈值(accessLog.slowMs)';
COMMENT ON COLUMN "sys_access_log"."request_id" IS '请求ID(链路追踪)';
COMMENT ON COLUMN "sys_access_log"."ip" IS 'IP地址';
COMMENT ON COLUMN "sys_access_log"."user_agent" IS 'User-Agent';
COMMENT ON COLUMN "sys_access_log"."created_at" IS '创建时间';

-- ------------------------------------------------------------
-- 字典类型主表
-- ------------------------------------------------------------
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "sys_dict_type"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "sys_dict_type" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "type_code" VARCHAR(64) NOT NULL,
  "type_name" VARCHAR(128) NOT NULL,
  "status" TINYINT NOT NULL DEFAULT 1,
  "remark" VARCHAR(255) NOT NULL DEFAULT '''',
  "create_id" BIGINT NOT NULL DEFAULT 0,
  "update_id" BIGINT NOT NULL DEFAULT 0,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "deleted_at" DATETIME DEFAULT NULL,
  CONSTRAINT "uk_type_code" UNIQUE ("type_code")
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "sys_dict_type" IS '字典类型';
COMMENT ON COLUMN "sys_dict_type"."type_code" IS '字典类型编码(唯一)';
COMMENT ON COLUMN "sys_dict_type"."type_name" IS '字典类型名称';
COMMENT ON COLUMN "sys_dict_type"."status" IS '状态:1=启用,0=禁用';
COMMENT ON COLUMN "sys_dict_type"."remark" IS '备注';
COMMENT ON COLUMN "sys_dict_type"."create_id" IS '创建人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_dict_type"."update_id" IS '最后修改人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_dict_type"."created_at" IS '创建时间';
COMMENT ON COLUMN "sys_dict_type"."updated_at" IS '更新时间';
COMMENT ON COLUMN "sys_dict_type"."deleted_at" IS '删除时间(软删)';

-- ------------------------------------------------------------
-- 字典数据子表
-- ------------------------------------------------------------
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "sys_dict_data"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "sys_dict_data" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "type_id" BIGINT NOT NULL,
  "dict_label" VARCHAR(128) NOT NULL,
  "dict_value" VARCHAR(255) NOT NULL DEFAULT '''',
  "sort" INT NOT NULL DEFAULT 0,
  "status" TINYINT NOT NULL DEFAULT 1,
  "remark" VARCHAR(255) NOT NULL DEFAULT '''',
  "create_id" BIGINT NOT NULL DEFAULT 0,
  "update_id" BIGINT NOT NULL DEFAULT 0,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "deleted_at" DATETIME DEFAULT NULL
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_dict_data__idx_type" ON "sys_dict_data" ("type_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_dict_data__idx_sort" ON "sys_dict_data" ("sort")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "sys_dict_data" IS '字典数据';
COMMENT ON COLUMN "sys_dict_data"."type_id" IS '字典类型ID(关联sys_dict_type)';
COMMENT ON COLUMN "sys_dict_data"."dict_label" IS '字典标签(展示名)';
COMMENT ON COLUMN "sys_dict_data"."dict_value" IS '字典键值';
COMMENT ON COLUMN "sys_dict_data"."sort" IS '排序';
COMMENT ON COLUMN "sys_dict_data"."status" IS '状态:1=启用,0=禁用';
COMMENT ON COLUMN "sys_dict_data"."remark" IS '备注';
COMMENT ON COLUMN "sys_dict_data"."create_id" IS '创建人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_dict_data"."update_id" IS '最后修改人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_dict_data"."created_at" IS '创建时间';
COMMENT ON COLUMN "sys_dict_data"."updated_at" IS '更新时间';
COMMENT ON COLUMN "sys_dict_data"."deleted_at" IS '删除时间(软删)';

-- ------------------------------------------------------------
-- 文件管理
-- ------------------------------------------------------------
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "sys_file"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "sys_file" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "tenant_id" BIGINT NOT NULL DEFAULT 1,
  "name" VARCHAR(255) NOT NULL DEFAULT '''',
  "original_name" VARCHAR(255) NOT NULL DEFAULT '''',
  "path" VARCHAR(512) NOT NULL DEFAULT '''',
  "url" VARCHAR(512) NOT NULL DEFAULT '''',
  "size" BIGINT NOT NULL DEFAULT 0,
  "mime_type" VARCHAR(128) NOT NULL DEFAULT '''',
  "extension" VARCHAR(32) NOT NULL DEFAULT '''',
  "user_id" BIGINT NOT NULL DEFAULT 0,
  "create_id" BIGINT NOT NULL DEFAULT 0,
  "update_id" BIGINT NOT NULL DEFAULT 0,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "deleted_at" DATETIME DEFAULT NULL
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_file__idx_tenant_user" ON "sys_file" ("tenant_id", "user_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_file__idx_ext" ON "sys_file" ("extension")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "sys_file" IS '文件管理';
COMMENT ON COLUMN "sys_file"."tenant_id" IS '租户ID(ORM按上下文注入)';
COMMENT ON COLUMN "sys_file"."name" IS '存储文件名';
COMMENT ON COLUMN "sys_file"."original_name" IS '原始文件名';
COMMENT ON COLUMN "sys_file"."path" IS '存储路径';
COMMENT ON COLUMN "sys_file"."url" IS '访问URL';
COMMENT ON COLUMN "sys_file"."size" IS '文件大小(字节)';
COMMENT ON COLUMN "sys_file"."mime_type" IS 'MIME类型';
COMMENT ON COLUMN "sys_file"."extension" IS '文件扩展名';
COMMENT ON COLUMN "sys_file"."user_id" IS '上传用户ID';
COMMENT ON COLUMN "sys_file"."create_id" IS '创建人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_file"."update_id" IS '最后修改人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_file"."created_at" IS '创建时间';
COMMENT ON COLUMN "sys_file"."deleted_at" IS '删除时间(软删)';

-- ------------------------------------------------------------
-- 新模块种子数据: 字典管理 / 文件管理 / 操作日志
-- ------------------------------------------------------------
-- 操作日志挂在系统监控目录下 (id=2)
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 14,1,'字典管理',2,'/system/dicts','system/dicts/index','List','system:dict:list',15,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 14);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 15,1,'文件管理',2,'/system/files','system/files/index','FolderOpened','system:file:list',16,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 15);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 16,2,'操作日志',2,'/system/audit-logs','system/audit-logs/index','Timer','system:audit-log:list',4,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 16);
SET IDENTITY_INSERT "sys_menu" OFF;

-- 接口日志 (全量访问流水 + 慢接口标记) 挂在系统监控目录下 (id=2)
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 24,2,'接口日志',2,'/system/access-logs','system/access-logs/index','Histogram','system:access-log:list',6,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 24);
SET IDENTITY_INSERT "sys_menu" OFF;

-- 按钮权限
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 141,14,'字典新增',3,'','','','system:dict:create',1,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 141);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 142,14,'字典修改',3,'','','','system:dict:update',2,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 142);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 143,14,'字典删除',3,'','','','system:dict:delete',3,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 143);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 151,15,'文件上传',3,'','','','system:file:upload',1,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 151);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 152,15,'文件删除',3,'','','','system:file:delete',2,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 152);
SET IDENTITY_INSERT "sys_menu" OFF;

-- 新 API 资源
-- 字典类型管理
-- 字典数据项管理
-- 兼容: 全量字典数据
-- 文件管理
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/audit-logs','GET','操作日志','操作日志列表' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/audit-logs' AND "method" = 'GET' AND "group_name" = '操作日志' AND "description" = '操作日志列表');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/access-logs','GET','接口日志','接口日志列表(全方法访问流水+慢接口标记)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/access-logs' AND "method" = 'GET' AND "group_name" = '接口日志' AND "description" = '接口日志列表(全方法访问流水+慢接口标记)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/dict-types','GET','字典管理','字典类型列表' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/dict-types' AND "method" = 'GET' AND "group_name" = '字典管理' AND "description" = '字典类型列表');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/dict-types','POST','字典管理','新增字典类型' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/dict-types' AND "method" = 'POST' AND "group_name" = '字典管理' AND "description" = '新增字典类型');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/dict-types/all','GET','字典管理','字典类型全量' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/dict-types/all' AND "method" = 'GET' AND "group_name" = '字典管理' AND "description" = '字典类型全量');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/dict-types/:id','PUT','字典管理','修改字典类型' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/dict-types/:id' AND "method" = 'PUT' AND "group_name" = '字典管理' AND "description" = '修改字典类型');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/dict-types/:id','DELETE','字典管理','删除字典类型' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/dict-types/:id' AND "method" = 'DELETE' AND "group_name" = '字典管理' AND "description" = '删除字典类型');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/dict-types/:typeId/items','GET','字典管理','字典数据项列表' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/dict-types/:typeId/items' AND "method" = 'GET' AND "group_name" = '字典管理' AND "description" = '字典数据项列表');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/dict-types/:typeId/items','POST','字典管理','新增字典数据项' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/dict-types/:typeId/items' AND "method" = 'POST' AND "group_name" = '字典管理' AND "description" = '新增字典数据项');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/dict-types/:typeId/items/:id','PUT','字典管理','修改字典数据项' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/dict-types/:typeId/items/:id' AND "method" = 'PUT' AND "group_name" = '字典管理' AND "description" = '修改字典数据项');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/dict-types/:typeId/items/:id','DELETE','字典管理','删除字典数据项' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/dict-types/:typeId/items/:id' AND "method" = 'DELETE' AND "group_name" = '字典管理' AND "description" = '删除字典数据项');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/dict-types/:typeId/items/sort','PUT','字典管理','批量排序字典数据项' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/dict-types/:typeId/items/sort' AND "method" = 'PUT' AND "group_name" = '字典管理' AND "description" = '批量排序字典数据项');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/dicts/all','GET','字典管理','字典全量(按类型分组)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/dicts/all' AND "method" = 'GET' AND "group_name" = '字典管理' AND "description" = '字典全量(按类型分组)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/files','GET','文件管理','文件列表' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/files' AND "method" = 'GET' AND "group_name" = '文件管理' AND "description" = '文件列表');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/files/upload','POST','文件管理','上传文件(服务端中转)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/files/upload' AND "method" = 'POST' AND "group_name" = '文件管理' AND "description" = '上传文件(服务端中转)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/files/presign','POST','文件管理','获取预签名上传地址(S3存储)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/files/presign' AND "method" = 'POST' AND "group_name" = '文件管理' AND "description" = '获取预签名上传地址(S3存储)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/files/presign/confirm','POST','文件管理','预签名上传确认' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/files/presign/confirm' AND "method" = 'POST' AND "group_name" = '文件管理' AND "description" = '预签名上传确认');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/files/:id','DELETE','文件管理','删除文件' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/files/:id' AND "method" = 'DELETE' AND "group_name" = '文件管理' AND "description" = '删除文件');

-- ============================================================
-- 全局配置
-- ============================================================
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "sys_config"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "sys_config" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "tenant_id" BIGINT NOT NULL DEFAULT 1,
  "config_key" VARCHAR(128) NOT NULL,
  "config_value" TEXT NOT NULL,
  "config_type" TINYINT NOT NULL DEFAULT 0,
  "name" VARCHAR(128) NOT NULL DEFAULT '''',
  "remark" VARCHAR(255) NOT NULL DEFAULT '''',
  "status" TINYINT NOT NULL DEFAULT 1,
  "sort" INT NOT NULL DEFAULT 0,
  "create_id" BIGINT NOT NULL DEFAULT 0,
  "update_id" BIGINT NOT NULL DEFAULT 0,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "deleted_at" DATETIME DEFAULT NULL,
  CONSTRAINT "uk_tenant_key" UNIQUE ("tenant_id", "config_key")
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_config__idx_status" ON "sys_config" ("status")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "sys_config" IS '全局配置';
COMMENT ON COLUMN "sys_config"."tenant_id" IS '租户ID(平台行=1; 白名单键支持租户覆盖, 读序: 租户>平台)';
COMMENT ON COLUMN "sys_config"."config_key" IS '配置键(租户内唯一)';
COMMENT ON COLUMN "sys_config"."config_value" IS '配置值';
COMMENT ON COLUMN "sys_config"."config_type" IS '配置类型:0=文本,1=数字,2=布尔,3=JSON';
COMMENT ON COLUMN "sys_config"."name" IS '配置名称(中文说明)';
COMMENT ON COLUMN "sys_config"."remark" IS '备注';
COMMENT ON COLUMN "sys_config"."status" IS '状态:1=启用,0=禁用';
COMMENT ON COLUMN "sys_config"."sort" IS '排序';
COMMENT ON COLUMN "sys_config"."create_id" IS '创建人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_config"."update_id" IS '最后修改人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_config"."created_at" IS '创建时间';
COMMENT ON COLUMN "sys_config"."updated_at" IS '更新时间';
COMMENT ON COLUMN "sys_config"."deleted_at" IS '删除时间(软删)';

-- 初始种子数据
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'sys.name','Hinay Admin',0,'系统名称','显示在登录页和浏览器标题',1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'sys.name' AND "config_value" = 'Hinay Admin' AND "config_type" = 0 AND "name" = '系统名称' AND "remark" = '显示在登录页和浏览器标题' AND "sort" = 1);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'sys.logo','',0,'系统Logo','Logo图片URL',2 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'sys.logo' AND "config_value" = '' AND "config_type" = 0 AND "name" = '系统Logo' AND "remark" = 'Logo图片URL' AND "sort" = 2);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'sys.copyright','© 2026 Hinay',0,'版权信息','页脚版权文字',3 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'sys.copyright' AND "config_value" = '© 2026 Hinay' AND "config_type" = 0 AND "name" = '版权信息' AND "remark" = '页脚版权文字' AND "sort" = 3);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'sys.allow_register','false',2,'开放注册','是否允许新用户自行注册',4 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'sys.allow_register' AND "config_value" = 'false' AND "config_type" = 2 AND "name" = '开放注册' AND "remark" = '是否允许新用户自行注册' AND "sort" = 4);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'sys.captcha_enable','true',2,'登录验证码','登录/注册页图形验证码开关',5 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'sys.captcha_enable' AND "config_value" = 'true' AND "config_type" = 2 AND "name" = '登录验证码' AND "remark" = '登录/注册页图形验证码开关' AND "sort" = 5);

-- 文件存储配置 (internal/storage): local=本地磁盘(默认, /upload 静态服务),
-- s3=S3兼容对象存储(MinIO/AWS S3/阿里云OSS/腾讯云COS, AWS SDK 统一接入)。
-- s3 模式下上传/下载默认走预签名接口: 文件直传对象存储不经应用服务器,
-- 下载地址为带有效期的预签名 GET URL; 切换存储类型后需重启应用生效。
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'file.storage.type','local',0,'文件存储类型','local=本地磁盘, s3=S3兼容对象存储(MinIO/S3/OSS/COS)',10 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'file.storage.type' AND "config_value" = 'local' AND "config_type" = 0 AND "name" = '文件存储类型' AND "remark" = 'local=本地磁盘, s3=S3兼容对象存储(MinIO/S3/OSS/COS)' AND "sort" = 10);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'file.storage.bucket','',0,'对象存储Bucket','S3模式的桶名',11 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'file.storage.bucket' AND "config_value" = '' AND "config_type" = 0 AND "name" = '对象存储Bucket' AND "remark" = 'S3模式的桶名' AND "sort" = 11);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'file.storage.endpoint','',0,'对象存储Endpoint','如 http://minio:9000 或 https://s3.apsoutheast-1.amazonaws.com, 留空用SDK默认',12 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'file.storage.endpoint' AND "config_value" = '' AND "config_type" = 0 AND "name" = '对象存储Endpoint' AND "remark" = '如 http://minio:9000 或 https://s3.apsoutheast-1.amazonaws.com, 留空用SDK默认' AND "sort" = 12);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'file.storage.region','us-east-1',0,'对象存储Region','MinIO 默认 us-east-1',13 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'file.storage.region' AND "config_value" = 'us-east-1' AND "config_type" = 0 AND "name" = '对象存储Region' AND "remark" = 'MinIO 默认 us-east-1' AND "sort" = 13);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'file.storage.access_key','',0,'对象存储AccessKey','访问密钥ID(出参自动脱敏)',14 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'file.storage.access_key' AND "config_value" = '' AND "config_type" = 0 AND "name" = '对象存储AccessKey' AND "remark" = '访问密钥ID(出参自动脱敏)' AND "sort" = 14);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'file.storage.secret_key','',0,'对象存储SecretKey','访问密钥Secret(出参自动脱敏)',15 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'file.storage.secret_key' AND "config_value" = '' AND "config_type" = 0 AND "name" = '对象存储SecretKey' AND "remark" = '访问密钥Secret(出参自动脱敏)' AND "sort" = 15);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'file.storage.path_style','true',2,'路径风格寻址','MinIO/OSS/COS 需开启; AWS S3 官方Endpoint可关闭',16 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'file.storage.path_style' AND "config_value" = 'true' AND "config_type" = 2 AND "name" = '路径风格寻址' AND "remark" = 'MinIO/OSS/COS 需开启; AWS S3 官方Endpoint可关闭' AND "sort" = 16);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'file.storage.presign_expire','60',1,'预签名有效期(分)','S3模式下载/预览链接的有效期(分钟)',17 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'file.storage.presign_expire' AND "config_value" = '60' AND "config_type" = 1 AND "name" = '预签名有效期(分)' AND "remark" = 'S3模式下载/预览链接的有效期(分钟)' AND "sort" = 17);

-- webhook 为广播渠道 (每条系统通知投递一次到配置的群)。
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'notify.email.enable','false',2,'邮件通知开关','开启后系统通知异步投递到目标用户邮箱',20 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'notify.email.enable' AND "config_value" = 'false' AND "config_type" = 2 AND "name" = '邮件通知开关' AND "remark" = '开启后系统通知异步投递到目标用户邮箱' AND "sort" = 20);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'notify.email.host','',0,'SMTP服务器','如 smtp.exmail.qq.com',21 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'notify.email.host' AND "config_value" = '' AND "config_type" = 0 AND "name" = 'SMTP服务器' AND "remark" = '如 smtp.exmail.qq.com' AND "sort" = 21);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'notify.email.port','465',1,'SMTP端口','465=隐式TLS, 587/25=自动尝试STARTTLS',22 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'notify.email.port' AND "config_value" = '465' AND "config_type" = 1 AND "name" = 'SMTP端口' AND "remark" = '465=隐式TLS, 587/25=自动尝试STARTTLS' AND "sort" = 22);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'notify.email.username','',0,'SMTP账号','认证用户名, 内网中继可留空',23 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'notify.email.username' AND "config_value" = '' AND "config_type" = 0 AND "name" = 'SMTP账号' AND "remark" = '认证用户名, 内网中继可留空' AND "sort" = 23);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'notify.email.password','',0,'SMTP密码','认证密码或授权码(出参自动脱敏)',24 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'notify.email.password' AND "config_value" = '' AND "config_type" = 0 AND "name" = 'SMTP密码' AND "remark" = '认证密码或授权码(出参自动脱敏)' AND "sort" = 24);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'notify.email.from','',0,'发件人地址','如 no-reply@example.com',25 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'notify.email.from' AND "config_value" = '' AND "config_type" = 0 AND "name" = '发件人地址' AND "remark" = '如 no-reply@example.com' AND "sort" = 25);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'notify.webhook.dingtalk.enable','false',2,'钉钉机器人开关','开启后系统通知投递到钉钉群机器人',26 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'notify.webhook.dingtalk.enable' AND "config_value" = 'false' AND "config_type" = 2 AND "name" = '钉钉机器人开关' AND "remark" = '开启后系统通知投递到钉钉群机器人' AND "sort" = 26);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'notify.webhook.dingtalk.url','',0,'钉钉Webhook地址','https://oapi.dingtalk.com/robot/send?access_token=…',27 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'notify.webhook.dingtalk.url' AND "config_value" = '' AND "config_type" = 0 AND "name" = '钉钉Webhook地址' AND "remark" = 'https://oapi.dingtalk.com/robot/send?access_token=…' AND "sort" = 27);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'notify.webhook.dingtalk.secret','',0,'钉钉加签密钥','机器人安全设置选"加签"时的 SEC 开头密钥, 可空(出参自动脱敏)',28 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'notify.webhook.dingtalk.secret' AND "config_value" = '' AND "config_type" = 0 AND "name" = '钉钉加签密钥' AND "remark" = '机器人安全设置选"加签"时的 SEC 开头密钥, 可空(出参自动脱敏)' AND "sort" = 28);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'notify.webhook.wecom.enable','false',2,'企微机器人开关','开启后系统通知投递到企业微信群机器人',29 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'notify.webhook.wecom.enable' AND "config_value" = 'false' AND "config_type" = 2 AND "name" = '企微机器人开关' AND "remark" = '开启后系统通知投递到企业微信群机器人' AND "sort" = 29);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'notify.webhook.wecom.url','',0,'企微Webhook地址','https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=…',30 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'notify.webhook.wecom.url' AND "config_value" = '' AND "config_type" = 0 AND "name" = '企微Webhook地址' AND "remark" = 'https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=…' AND "sort" = 30);

-- 短信服务配置 (internal/sms, 找回密码验证码): provider 空或未识别=短信未启用。
-- 模板须为验证码模板 (单变量 code); 阿里云模板参数 {"code":"123456"}, 腾讯云按序 ["123456"]。
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'sms.provider','',0,'短信服务商','aliyun / tencent, 留空=未启用',35 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'sms.provider' AND "config_value" = '' AND "config_type" = 0 AND "name" = '短信服务商' AND "remark" = 'aliyun / tencent, 留空=未启用' AND "sort" = 35);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'sms.sign_name','',0,'短信签名','控制台报备的签名',36 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'sms.sign_name' AND "config_value" = '' AND "config_type" = 0 AND "name" = '短信签名' AND "remark" = '控制台报备的签名' AND "sort" = 36);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'sms.template_id','',0,'短信模板ID','阿里云 TemplateCode / 腾讯云 TemplateId',37 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'sms.template_id' AND "config_value" = '' AND "config_type" = 0 AND "name" = '短信模板ID' AND "remark" = '阿里云 TemplateCode / 腾讯云 TemplateId' AND "sort" = 37);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'sms.aliyun.access_key_id','',0,'阿里云AccessKeyID','RAM 用户密钥(出参自动脱敏)',38 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'sms.aliyun.access_key_id' AND "config_value" = '' AND "config_type" = 0 AND "name" = '阿里云AccessKeyID' AND "remark" = 'RAM 用户密钥(出参自动脱敏)' AND "sort" = 38);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'sms.aliyun.access_key_secret','',0,'阿里云AccessKeySecret','RAM 用户密钥 Secret(出参自动脱敏)',39 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'sms.aliyun.access_key_secret' AND "config_value" = '' AND "config_type" = 0 AND "name" = '阿里云AccessKeySecret' AND "remark" = 'RAM 用户密钥 Secret(出参自动脱敏)' AND "sort" = 39);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'sms.tencent.secret_id','',0,'腾讯云SecretId','TC3 密钥 ID(出参自动脱敏)',40 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'sms.tencent.secret_id' AND "config_value" = '' AND "config_type" = 0 AND "name" = '腾讯云SecretId' AND "remark" = 'TC3 密钥 ID(出参自动脱敏)' AND "sort" = 40);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'sms.tencent.secret_key','',0,'腾讯云SecretKey','TC3 密钥 Key(出参自动脱敏)',41 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'sms.tencent.secret_key' AND "config_value" = '' AND "config_type" = 0 AND "name" = '腾讯云SecretKey' AND "remark" = 'TC3 密钥 Key(出参自动脱敏)' AND "sort" = 41);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'sms.tencent.sdk_app_id','',0,'腾讯云SdkAppId','短信应用 ID',42 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'sms.tencent.sdk_app_id' AND "config_value" = '' AND "config_type" = 0 AND "name" = '腾讯云SdkAppId' AND "remark" = '短信应用 ID' AND "sort" = 42);

-- 菜单: 全局配置 (挂在系统管理目录下, id=1)
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 17,1,'全局配置',2,'/system/configs','system/configs/index','Tools','system:config:list',17,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 17);
SET IDENTITY_INSERT "sys_menu" OFF;

-- 按钮权限
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 171,17,'配置新增',3,'','','','system:config:create',1,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 171);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 172,17,'配置修改',3,'','','','system:config:update',2,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 172);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 173,17,'配置删除',3,'','','','system:config:delete',3,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 173);
SET IDENTITY_INSERT "sys_menu" OFF;

-- API 资源
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/configs','GET','全局配置','配置列表' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/configs' AND "method" = 'GET' AND "group_name" = '全局配置' AND "description" = '配置列表');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/configs','POST','全局配置','新增配置' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/configs' AND "method" = 'POST' AND "group_name" = '全局配置' AND "description" = '新增配置');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/configs/all','GET','全局配置','全部启用配置(前端使用)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/configs/all' AND "method" = 'GET' AND "group_name" = '全局配置' AND "description" = '全部启用配置(前端使用)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/configs/:id','PUT','全局配置','修改配置' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/configs/:id' AND "method" = 'PUT' AND "group_name" = '全局配置' AND "description" = '修改配置');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/configs/:id','DELETE','全局配置','删除配置' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/configs/:id' AND "method" = 'DELETE' AND "group_name" = '全局配置' AND "description" = '删除配置');

-- ============================================================
-- 组织机构管理
-- ============================================================
-- 菜单: 组织机构 (挂在系统管理目录下, id=1)
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 60,1,'组织机构',2,'/system/orgs','system/orgs/index','OfficeBuilding','system:org:list',10,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 60);
SET IDENTITY_INSERT "sys_menu" OFF;

-- 按钮权限
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 601,60,'组织新增',3,'','','','system:org:create',1,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 601);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 602,60,'组织修改',3,'','','','system:org:update',2,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 602);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 603,60,'组织删除',3,'','','','system:org:delete',3,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 603);
SET IDENTITY_INSERT "sys_menu" OFF;

-- API 资源
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/orgs','GET','组织机构','组织列表/树' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/orgs' AND "method" = 'GET' AND "group_name" = '组织机构' AND "description" = '组织列表/树');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/orgs','POST','组织机构','创建组织' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/orgs' AND "method" = 'POST' AND "group_name" = '组织机构' AND "description" = '创建组织');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/orgs/:id','GET','组织机构','组织详情' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/orgs/:id' AND "method" = 'GET' AND "group_name" = '组织机构' AND "description" = '组织详情');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/orgs/:id','PUT','组织机构','更新组织' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/orgs/:id' AND "method" = 'PUT' AND "group_name" = '组织机构' AND "description" = '更新组织');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/orgs/:id','DELETE','组织机构','删除组织' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/orgs/:id' AND "method" = 'DELETE' AND "group_name" = '组织机构' AND "description" = '删除组织');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/orgs/tree','GET','组织机构','组织树' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/orgs/tree' AND "method" = 'GET' AND "group_name" = '组织机构' AND "description" = '组织树');

-- ============================================================
-- 登录日志
-- ============================================================
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "sys_login_log"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "sys_login_log" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "tenant_id" BIGINT NOT NULL DEFAULT 1,
  "user_id" BIGINT NOT NULL DEFAULT 0,
  "username" VARCHAR(64) NOT NULL DEFAULT '''',
  "status" TINYINT NOT NULL DEFAULT 0,
  "message" VARCHAR(255) NOT NULL DEFAULT '''',
  "ip" VARCHAR(64) NOT NULL DEFAULT '''',
  "user_agent" VARCHAR(512) NOT NULL DEFAULT '''',
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_login_log__idx_tenant" ON "sys_login_log" ("tenant_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_login_log__idx_user" ON "sys_login_log" ("user_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_login_log__idx_username" ON "sys_login_log" ("username")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_login_log__idx_status" ON "sys_login_log" ("status")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_login_log__idx_created" ON "sys_login_log" ("created_at")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "sys_login_log" IS '登录日志';
COMMENT ON COLUMN "sys_login_log"."tenant_id" IS '租户ID(记录归属, 平台可查全量)';
COMMENT ON COLUMN "sys_login_log"."user_id" IS '用户ID(登录用户不存在时为0)';
COMMENT ON COLUMN "sys_login_log"."username" IS '登录账号';
COMMENT ON COLUMN "sys_login_log"."status" IS '结果:1=成功,0=失败';
COMMENT ON COLUMN "sys_login_log"."message" IS '失败原因(成功时为空)';
COMMENT ON COLUMN "sys_login_log"."ip" IS '登录IP';
COMMENT ON COLUMN "sys_login_log"."user_agent" IS 'User-Agent';
COMMENT ON COLUMN "sys_login_log"."created_at" IS '创建时间';

-- 菜单: 登录日志 (挂在系统监控目录下, id=2)
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 18,2,'登录日志',2,'/system/login-logs','system/login-logs/index','Key','system:login-log:list',3,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 18);
SET IDENTITY_INSERT "sys_menu" OFF;

-- 按钮权限
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 181,18,'登录日志删除',3,'','','','system:login-log:delete',1,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 181);
SET IDENTITY_INSERT "sys_menu" OFF;

-- API 资源
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/login-logs','GET','登录日志','登录日志列表' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/login-logs' AND "method" = 'GET' AND "group_name" = '登录日志' AND "description" = '登录日志列表');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/login-logs/:id','DELETE','登录日志','删除登录日志' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/login-logs/:id' AND "method" = 'DELETE' AND "group_name" = '登录日志' AND "description" = '删除登录日志');

-- ============================================================
-- 在线用户
-- ============================================================
-- 会话数据存 Redis (hinay:online:sessions), 无需建表。
-- 菜单: 在线用户 (挂在系统监控目录下, id=2; 图标改 View 避免与目录图标重复)
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 19,2,'在线用户',2,'/system/online','system/online/index','View','system:online:list',1,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 19);
SET IDENTITY_INSERT "sys_menu" OFF;

-- 按钮权限
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 191,19,'强制下线',3,'','','','system:online:kick',1,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 191);
SET IDENTITY_INSERT "sys_menu" OFF;

-- API 资源
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/online','GET','在线用户','在线用户列表' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/online' AND "method" = 'GET' AND "group_name" = '在线用户' AND "description" = '在线用户列表');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/online/:id','DELETE','在线用户','强制下线' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/online/:id' AND "method" = 'DELETE' AND "group_name" = '在线用户' AND "description" = '强制下线');

-- ============================================================
-- 定时任务
-- ============================================================
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "sys_job"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "sys_job" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "tenant_id" BIGINT NOT NULL DEFAULT 1,
  "name" VARCHAR(64) NOT NULL,
  "handler" VARCHAR(128) NOT NULL,
  "cron_expr" VARCHAR(64) NOT NULL,
  "params" VARCHAR(512) NOT NULL DEFAULT '''',
  "concurrent_policy" VARCHAR(16) NOT NULL DEFAULT ''allow'',
  "status" TINYINT NOT NULL DEFAULT 0,
  "remark" VARCHAR(255) NOT NULL DEFAULT '''',
  "create_id" BIGINT NOT NULL DEFAULT 0,
  "update_id" BIGINT NOT NULL DEFAULT 0,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "deleted_at" DATETIME DEFAULT NULL
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_job__idx_tenant" ON "sys_job" ("tenant_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_job__idx_status" ON "sys_job" ("status")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "sys_job" IS '定时任务';
COMMENT ON COLUMN "sys_job"."tenant_id" IS '租户ID(平台级任务=1; 执行时按该列构造租户上下文)';
COMMENT ON COLUMN "sys_job"."name" IS '任务名称';
COMMENT ON COLUMN "sys_job"."handler" IS '处理器名称(需已注册)';
COMMENT ON COLUMN "sys_job"."cron_expr" IS 'cron表达式(6位: 秒 分 时 日 月 周)';
COMMENT ON COLUMN "sys_job"."params" IS '任务参数(JSON, 可空)';
COMMENT ON COLUMN "sys_job"."concurrent_policy" IS '并发策略:allow=各实例并行,skip=跨实例互斥(Redis锁,多副本部署推荐)';
COMMENT ON COLUMN "sys_job"."status" IS '状态:1=启动,0=暂停';
COMMENT ON COLUMN "sys_job"."remark" IS '备注';
COMMENT ON COLUMN "sys_job"."create_id" IS '创建人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_job"."update_id" IS '最后修改人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_job"."created_at" IS '创建时间';
COMMENT ON COLUMN "sys_job"."updated_at" IS '更新时间';
COMMENT ON COLUMN "sys_job"."deleted_at" IS '删除时间(软删)';

BEGIN EXECUTE IMMEDIATE 'DROP TABLE "sys_job_log"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "sys_job_log" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "tenant_id" BIGINT NOT NULL DEFAULT 1,
  "job_id" BIGINT NOT NULL DEFAULT 0,
  "job_name" VARCHAR(64) NOT NULL DEFAULT '''',
  "handler" VARCHAR(128) NOT NULL DEFAULT '''',
  "params" VARCHAR(512) NOT NULL DEFAULT '''',
  "status" TINYINT NOT NULL DEFAULT 0,
  "output" VARCHAR(1024) NOT NULL DEFAULT '''',
  "duration_ms" INT NOT NULL DEFAULT 0,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_job_log__idx_tenant" ON "sys_job_log" ("tenant_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_job_log__idx_job" ON "sys_job_log" ("job_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_job_log__idx_created" ON "sys_job_log" ("created_at")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "sys_job_log" IS '定时任务执行日志';
COMMENT ON COLUMN "sys_job_log"."tenant_id" IS '租户ID(记录归属)';
COMMENT ON COLUMN "sys_job_log"."job_id" IS '任务ID';
COMMENT ON COLUMN "sys_job_log"."job_name" IS '任务名称(冗余, 删除任务后日志仍可读)';
COMMENT ON COLUMN "sys_job_log"."handler" IS '处理器名称';
COMMENT ON COLUMN "sys_job_log"."params" IS '任务参数(JSON)';
COMMENT ON COLUMN "sys_job_log"."status" IS '结果:1=成功,0=失败';
COMMENT ON COLUMN "sys_job_log"."output" IS '执行输出/失败原因';
COMMENT ON COLUMN "sys_job_log"."duration_ms" IS '耗时(毫秒)';
COMMENT ON COLUMN "sys_job_log"."created_at" IS '创建时间';

-- 菜单: 定时任务 (挂在系统监控目录下, id=2)
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 20,2,'定时任务',2,'/system/jobs','system/jobs/index','AlarmClock','system:job:list',2,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 20);
SET IDENTITY_INSERT "sys_menu" OFF;

-- 按钮权限
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 201,20,'任务新增',3,'','','','system:job:create',1,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 201);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 202,20,'任务修改',3,'','','','system:job:update',2,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 202);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 203,20,'任务删除',3,'','','','system:job:delete',3,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 203);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 204,20,'任务启停',3,'','','','system:job:status',4,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 204);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 205,20,'立即执行',3,'','','','system:job:run',5,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 205);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 206,20,'执行日志',3,'','','','system:job:log',6,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 206);
SET IDENTITY_INSERT "sys_menu" OFF;

-- API 资源
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/jobs','GET','定时任务','任务列表' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/jobs' AND "method" = 'GET' AND "group_name" = '定时任务' AND "description" = '任务列表');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/jobs','POST','定时任务','新增任务' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/jobs' AND "method" = 'POST' AND "group_name" = '定时任务' AND "description" = '新增任务');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/jobs/:id','PUT','定时任务','修改任务' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/jobs/:id' AND "method" = 'PUT' AND "group_name" = '定时任务' AND "description" = '修改任务');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/jobs/:id','DELETE','定时任务','删除任务' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/jobs/:id' AND "method" = 'DELETE' AND "group_name" = '定时任务' AND "description" = '删除任务');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/jobs/:id/status','PUT','定时任务','启动/暂停任务' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/jobs/:id/status' AND "method" = 'PUT' AND "group_name" = '定时任务' AND "description" = '启动/暂停任务');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/jobs/:id/run','POST','定时任务','立即执行一次' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/jobs/:id/run' AND "method" = 'POST' AND "group_name" = '定时任务' AND "description" = '立即执行一次');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/jobs/logs','GET','定时任务','执行日志列表' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/jobs/logs' AND "method" = 'GET' AND "group_name" = '定时任务' AND "description" = '执行日志列表');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/jobs/handlers','GET','定时任务','已注册处理器列表' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/jobs/handlers' AND "method" = 'GET' AND "group_name" = '定时任务' AND "description" = '已注册处理器列表');

-- 不种 Casbin 菜单策略: 超管走 IsAdmin 全量菜单路径可见,
-- API 侧另有 contextx.IsAdmin 硬校验, 非超管即使被分配菜单也调不通接口)
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 22,2,'服务器监控',2,'/system/monitor','system/monitor/index','Cpu','monitor:server:list',5,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 22);
SET IDENTITY_INSERT "sys_menu" OFF;

-- API 资源 (纯查看页, 无按钮权限)
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/monitor/server','GET','服务器监控','服务器指标(CPU/内存/磁盘/Go运行时, 仅超管)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/monitor/server' AND "method" = 'GET' AND "group_name" = '服务器监控' AND "description" = '服务器指标(CPU/内存/磁盘/Go运行时, 仅超管)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/monitor/mysql','GET','服务器监控','MySQL运行状态(仅超管)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/monitor/mysql' AND "method" = 'GET' AND "group_name" = '服务器监控' AND "description" = 'MySQL运行状态(仅超管)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/monitor/redis','GET','服务器监控','Redis运行状态(仅超管)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/monitor/redis' AND "method" = 'GET' AND "group_name" = '服务器监控' AND "description" = 'Redis运行状态(仅超管)');

-- 前端 dev 由 nitro.devProxy 转发, 生产部署需在 nginx 将 /swagger 与
-- /api.json 反代到后端 (与 /api 同理), 或在 config.yaml 关闭 swaggerPath。
-- ============================================================
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 23,3,'接口文档',2,'/system/swagger','system/swagger/index','Document','system:swagger:list',2,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 23);
SET IDENTITY_INSERT "sys_menu" OFF;

-- ============================================================
-- Excel 导入导出 (用户模块示例)
-- ============================================================
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/users/export','GET','用户管理','用户列表导出' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/users/export' AND "method" = 'GET' AND "group_name" = '用户管理' AND "description" = '用户列表导出');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/users/import','POST','用户管理','用户导入' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/users/import' AND "method" = 'POST' AND "group_name" = '用户管理' AND "description" = '用户导入');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/users/import-template','GET','用户管理','用户导入模板下载' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/users/import-template' AND "method" = 'GET' AND "group_name" = '用户管理' AND "description" = '用户导入模板下载');

-- ============================================================
-- 密码策略 (配置驱动: 全局配置页可直接修改, 无需重启)
-- ============================================================
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'sys.password.min_length','6',1,'密码最小长度','设置新密码时的最小长度',10 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'sys.password.min_length' AND "config_value" = '6' AND "config_type" = 1 AND "name" = '密码最小长度' AND "remark" = '设置新密码时的最小长度' AND "sort" = 10);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'sys.password.max_length','32',1,'密码最大长度','设置新密码时的最大长度',11 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'sys.password.max_length' AND "config_value" = '32' AND "config_type" = 1 AND "name" = '密码最大长度' AND "remark" = '设置新密码时的最大长度' AND "sort" = 11);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'sys.password.require_upper','false',2,'密码需含大写字母','设置新密码时校验',12 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'sys.password.require_upper' AND "config_value" = 'false' AND "config_type" = 2 AND "name" = '密码需含大写字母' AND "remark" = '设置新密码时校验' AND "sort" = 12);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'sys.password.require_lower','false',2,'密码需含小写字母','设置新密码时校验',13 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'sys.password.require_lower' AND "config_value" = 'false' AND "config_type" = 2 AND "name" = '密码需含小写字母' AND "remark" = '设置新密码时校验' AND "sort" = 13);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'sys.password.require_digit','false',2,'密码需含数字','设置新密码时校验',14 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'sys.password.require_digit' AND "config_value" = 'false' AND "config_type" = 2 AND "name" = '密码需含数字' AND "remark" = '设置新密码时校验' AND "sort" = 14);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'sys.password.require_special','false',2,'密码需含特殊字符','设置新密码时校验',15 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'sys.password.require_special' AND "config_value" = 'false' AND "config_type" = 2 AND "name" = '密码需含特殊字符' AND "remark" = '设置新密码时校验' AND "sort" = 15);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'sys.password.expire_days','0',1,'密码有效期(天)','0=永不过期; 过期后登录强制改密',16 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'sys.password.expire_days' AND "config_value" = '0' AND "config_type" = 1 AND "name" = '密码有效期(天)' AND "remark" = '0=永不过期; 过期后登录强制改密' AND "sort" = 16);

-- ============================================================
-- 网页版代码生成 (gencode)
-- ============================================================
-- 菜单: 代码生成 (挂在系统工具目录下, id=3)
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 21,3,'代码生成',2,'/system/gencode','system/gencode/index','MagicStick','system:gencode:list',1,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 21);
SET IDENTITY_INSERT "sys_menu" OFF;

-- 按钮权限
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 211,21,'生成预览',3,'','','','system:gencode:preview',1,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 211);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 212,21,'打包下载',3,'','','','system:gencode:download',2,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 212);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 213,21,'写入源码',3,'','','','system:gencode:write',3,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 213);
SET IDENTITY_INSERT "sys_menu" OFF;

-- API 资源
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/gencode/tables','GET','代码生成','可生成表清单' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/gencode/tables' AND "method" = 'GET' AND "group_name" = '代码生成' AND "description" = '可生成表清单');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/gencode/columns','GET','代码生成','表列信息' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/gencode/columns' AND "method" = 'GET' AND "group_name" = '代码生成' AND "description" = '表列信息');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/gencode/preview','POST','代码生成','预览生成代码' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/gencode/preview' AND "method" = 'POST' AND "group_name" = '代码生成' AND "description" = '预览生成代码');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/gencode/download','GET','代码生成','下载生成代码(zip)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/gencode/download' AND "method" = 'GET' AND "group_name" = '代码生成' AND "description" = '下载生成代码(zip)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/gencode/write','POST','代码生成','生成并写入源码树' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/gencode/write' AND "method" = 'POST' AND "group_name" = '代码生成' AND "description" = '生成并写入源码树');

-- ============================================================
-- TOTP 两步验证 (2FA)
-- ============================================================
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "sys_user_totp"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "sys_user_totp" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "user_id" BIGINT NOT NULL,
  "secret" VARCHAR(128) NOT NULL,
  "enabled" TINYINT NOT NULL DEFAULT 0,
  "last_step" BIGINT NOT NULL DEFAULT 0,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "deleted_at" DATETIME DEFAULT NULL,
  CONSTRAINT "uk_user_id" UNIQUE ("user_id")
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "sys_user_totp" IS '用户TOTP两步验证';
COMMENT ON COLUMN "sys_user_totp"."user_id" IS '用户ID(唯一)';
COMMENT ON COLUMN "sys_user_totp"."secret" IS 'TOTP 密钥(v1: 前缀=AES-GCM 密文(security.totpMasterKey), 无前缀=历史明文, 校验通过后自动迁移为密文)';
COMMENT ON COLUMN "sys_user_totp"."enabled" IS '状态:0=待验证(已生成未绑定),1=已启用';
COMMENT ON COLUMN "sys_user_totp"."last_step" IS '最近已消费的时间步(Unix/30, 防验证码重放)';
COMMENT ON COLUMN "sys_user_totp"."created_at" IS '创建时间';
COMMENT ON COLUMN "sys_user_totp"."updated_at" IS '更新时间';
COMMENT ON COLUMN "sys_user_totp"."deleted_at" IS '删除时间(软删)';

--       wf_definition / wf_instance / sys_post 已在 ormfill 登记; sys_user_post 纯关联表豁免。
-- 菜单使用 9000 号段。
-- ############################################################
-- ------------------------------------------------------------
-- 流程定义 (版本行: version=0 草稿, >=1 已发布版本; 同 flow_key 多版本)
-- ------------------------------------------------------------
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "wf_definition"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "wf_definition" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "tenant_id" BIGINT NOT NULL DEFAULT 1,
  "flow_key" VARCHAR(64) NOT NULL DEFAULT '''',
  "name" VARCHAR(128) NOT NULL,
  "form_conf" TEXT NULL,
  "flow_conf" TEXT NULL,
  "version" INT NOT NULL DEFAULT 0,
  "status" TINYINT NOT NULL DEFAULT 0,
  "remark" VARCHAR(255) NOT NULL DEFAULT '''',
  "category" VARCHAR(32) NOT NULL DEFAULT '''',
  "icon" VARCHAR(64) NOT NULL DEFAULT '''',
  "create_id" BIGINT NOT NULL DEFAULT 0,
  "update_id" BIGINT NOT NULL DEFAULT 0,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "deleted_at" DATETIME DEFAULT NULL
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "wf_definition__idx_tenant" ON "wf_definition" ("tenant_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "wf_definition__idx_flow_key" ON "wf_definition" ("flow_key")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "wf_definition" IS '审批流程定义';
COMMENT ON COLUMN "wf_definition"."tenant_id" IS '租户ID(ORM按上下文注入)';
COMMENT ON COLUMN "wf_definition"."flow_key" IS '流程标识(同标识共用一组版本, 如 leave)';
COMMENT ON COLUMN "wf_definition"."name" IS '流程名称';
COMMENT ON COLUMN "wf_definition"."form_conf" IS '表单字段定义 JSON [{key,label,type,options,required}]';
COMMENT ON COLUMN "wf_definition"."flow_conf" IS '节点树定义 JSON {id,type,name,child,...}';
COMMENT ON COLUMN "wf_definition"."version" IS '版本号=发布次数,0=未发布过';
COMMENT ON COLUMN "wf_definition"."status" IS '状态:0=草稿,1=已发布,2=已停用';
COMMENT ON COLUMN "wf_definition"."remark" IS '备注(同时作为发起入口的流程说明展示)';
COMMENT ON COLUMN "wf_definition"."category" IS '流程分类(自由文本分组, 如 人事/财务/行政; 空=未分类)';
COMMENT ON COLUMN "wf_definition"."icon" IS '发起入口图标(Element Plus 图标组件名, 空=默认)';
COMMENT ON COLUMN "wf_definition"."create_id" IS '创建人ID(ORM自动填充)';
COMMENT ON COLUMN "wf_definition"."update_id" IS '最后修改人ID(ORM自动填充)';
COMMENT ON COLUMN "wf_definition"."created_at" IS '创建时间';
COMMENT ON COLUMN "wf_definition"."updated_at" IS '更新时间';
COMMENT ON COLUMN "wf_definition"."deleted_at" IS '删除时间(软删)';

-- ------------------------------------------------------------
-- 流程实例 (引用具体定义版本行, 定义后续发布新版本不影响在途实例)
-- ------------------------------------------------------------
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "wf_instance"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "wf_instance" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "tenant_id" BIGINT NOT NULL DEFAULT 1,
  "definition_id" BIGINT NOT NULL,
  "flow_key" VARCHAR(64) NOT NULL DEFAULT '''',
  "flow_name" VARCHAR(128) NOT NULL DEFAULT '''',
  "biz_id" BIGINT NOT NULL DEFAULT 0,
  "title" VARCHAR(128) NOT NULL,
  "form_data" TEXT NULL,
  "form_conf" TEXT NULL,
  "flow_conf" TEXT NULL,
  "self_selects" TEXT NULL,
  "current_node_ids" VARCHAR(255) NOT NULL DEFAULT '''',
  "status" TINYINT NOT NULL DEFAULT 1,
  "start_user_id" BIGINT NOT NULL DEFAULT 0,
  "start_user_name" VARCHAR(64) NOT NULL DEFAULT '''',
  "finished_at" DATETIME NULL,
  "create_id" BIGINT NOT NULL DEFAULT 0,
  "update_id" BIGINT NOT NULL DEFAULT 0,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "deleted_at" DATETIME DEFAULT NULL
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "wf_instance__idx_tenant" ON "wf_instance" ("tenant_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "wf_instance__idx_definition" ON "wf_instance" ("definition_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "wf_instance__idx_start_user" ON "wf_instance" ("start_user_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "wf_instance__idx_biz" ON "wf_instance" ("flow_key", "biz_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "wf_instance" IS '审批流程实例';
COMMENT ON COLUMN "wf_instance"."tenant_id" IS '租户ID(ORM按上下文注入)';
COMMENT ON COLUMN "wf_instance"."definition_id" IS '定义版本行ID';
COMMENT ON COLUMN "wf_instance"."flow_key" IS '流程标识(冗余)';
COMMENT ON COLUMN "wf_instance"."flow_name" IS '流程名称(冗余)';
COMMENT ON COLUMN "wf_instance"."biz_id" IS '业务关联ID(0=审批中心直接发起)';
COMMENT ON COLUMN "wf_instance"."title" IS '申请标题';
COMMENT ON COLUMN "wf_instance"."form_data" IS '提交的表单数据 JSON';
COMMENT ON COLUMN "wf_instance"."form_conf" IS '表单定义快照(发起时从定义复制)';
COMMENT ON COLUMN "wf_instance"."flow_conf" IS '节点树快照(发起时从定义复制, 驳回重提沿用)';
COMMENT ON COLUMN "wf_instance"."self_selects" IS '发起人自选审批人快照 {nodeId: [userId]} (发起/重提时写入, 推进时读取)';
COMMENT ON COLUMN "wf_instance"."current_node_ids" IS '当前活跃节点ID(逗号分隔)';
COMMENT ON COLUMN "wf_instance"."status" IS '状态:0=草稿(发起前暂存,不落任务),1=运行中,2=已通过,4=已撤销,5=已终止,6=已退回(待重提),7=已撤回(发起人收回,待重提)';
COMMENT ON COLUMN "wf_instance"."start_user_id" IS '发起人ID';
COMMENT ON COLUMN "wf_instance"."start_user_name" IS '发起人昵称(冗余)';
COMMENT ON COLUMN "wf_instance"."finished_at" IS '结束时间';
COMMENT ON COLUMN "wf_instance"."create_id" IS '创建人ID(ORM自动填充)';
COMMENT ON COLUMN "wf_instance"."update_id" IS '最后修改人ID(ORM自动填充)';
COMMENT ON COLUMN "wf_instance"."created_at" IS '创建时间';
COMMENT ON COLUMN "wf_instance"."updated_at" IS '更新时间';
COMMENT ON COLUMN "wf_instance"."deleted_at" IS '删除时间(软删)';

-- ------------------------------------------------------------
-- 审批任务 (会签/或签按"节点×审批人"一人一行; 抄送为待阅行)
-- ------------------------------------------------------------
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "wf_task"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "wf_task" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "tenant_id" BIGINT NOT NULL DEFAULT 1,
  "instance_id" BIGINT NOT NULL,
  "node_id" VARCHAR(32) NOT NULL,
  "node_name" VARCHAR(64) NOT NULL DEFAULT '''',
  "node_type" TINYINT NOT NULL DEFAULT 1,
  "sign_type" TINYINT NOT NULL DEFAULT 1,
  "assignee_id" BIGINT NOT NULL DEFAULT 0,
  "assignee_name" VARCHAR(64) NOT NULL DEFAULT '''',
  "delegate_from_id" BIGINT NOT NULL DEFAULT 0,
  "status" TINYINT NOT NULL DEFAULT 1,
  "comment" VARCHAR(500) NOT NULL DEFAULT '''',
  "receive_time" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "due_time" DATETIME NULL,
  "acted_at" DATETIME NULL,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "wf_task__idx_tenant" ON "wf_task" ("tenant_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "wf_task__idx_instance" ON "wf_task" ("instance_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "wf_task__idx_assignee" ON "wf_task" ("assignee_id", "status")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "wf_task__idx_status_due" ON "wf_task" ("status", "due_time")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "wf_task" IS '审批任务';
COMMENT ON COLUMN "wf_task"."tenant_id" IS '租户ID(ORM按上下文注入)';
COMMENT ON COLUMN "wf_task"."instance_id" IS '实例ID';
COMMENT ON COLUMN "wf_task"."node_id" IS '节点ID(树内唯一)';
COMMENT ON COLUMN "wf_task"."node_name" IS '节点名称(冗余)';
COMMENT ON COLUMN "wf_task"."node_type" IS '节点类型:1=审批,2=抄送';
COMMENT ON COLUMN "wf_task"."sign_type" IS '签核方式:1=或签,2=会签';
COMMENT ON COLUMN "wf_task"."assignee_id" IS '处理人ID';
COMMENT ON COLUMN "wf_task"."assignee_name" IS '处理人昵称(冗余)';
COMMENT ON COLUMN "wf_task"."delegate_from_id" IS '委派来源任务ID(0=非被委派任务,>0=被委派的代办任务)';
COMMENT ON COLUMN "wf_task"."status" IS '状态:1=待办,2=已同意,3=已驳回,4=已转出,5=已作废,6=已失效(退回/撤销后原同意失效),7=已委派,8=委办完成';
COMMENT ON COLUMN "wf_task"."comment" IS '审批意见';
COMMENT ON COLUMN "wf_task"."receive_time" IS '到达时间';
COMMENT ON COLUMN "wf_task"."due_time" IS '办理期限(节点超时配置物化,NULL=不限)';
COMMENT ON COLUMN "wf_task"."acted_at" IS '处理时间';
COMMENT ON COLUMN "wf_task"."created_at" IS '创建时间';
COMMENT ON COLUMN "wf_task"."updated_at" IS '更新时间';

-- ------------------------------------------------------------
-- 流转记录 (只追加时间线, 含系统动作; operator=0 表示系统)
-- ------------------------------------------------------------
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "wf_record"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "wf_record" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "tenant_id" BIGINT NOT NULL DEFAULT 1,
  "instance_id" BIGINT NOT NULL,
  "task_id" BIGINT NOT NULL DEFAULT 0,
  "node_id" VARCHAR(32) NOT NULL DEFAULT '''',
  "node_name" VARCHAR(64) NOT NULL DEFAULT '''',
  "action" VARCHAR(16) NOT NULL,
  "operator_id" BIGINT NOT NULL DEFAULT 0,
  "operator_name" VARCHAR(64) NOT NULL DEFAULT '''',
  "comment" VARCHAR(500) NOT NULL DEFAULT '''',
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "wf_record__idx_tenant" ON "wf_record" ("tenant_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "wf_record__idx_instance" ON "wf_record" ("instance_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "wf_record" IS '审批流转记录';
COMMENT ON COLUMN "wf_record"."tenant_id" IS '租户ID(ORM按上下文注入)';
COMMENT ON COLUMN "wf_record"."instance_id" IS '实例ID';
COMMENT ON COLUMN "wf_record"."task_id" IS '关联任务ID(无则为0)';
COMMENT ON COLUMN "wf_record"."node_id" IS '节点ID';
COMMENT ON COLUMN "wf_record"."node_name" IS '节点名称';
COMMENT ON COLUMN "wf_record"."action" IS '动作:submit/resubmit/approve/autoApprove/reject/back/cancel/withdraw/cc/comment/finish/transfer/delegate/delegateResolve/terminate/urge/append/reduce/timeoutRemind/timeoutTransfer/timeoutApprove';
COMMENT ON COLUMN "wf_record"."operator_id" IS '操作人ID(0=系统)';
COMMENT ON COLUMN "wf_record"."operator_name" IS '操作人昵称(0=系统)';
COMMENT ON COLUMN "wf_record"."comment" IS '备注/意见';
COMMENT ON COLUMN "wf_record"."created_at" IS '创建时间';
COMMENT ON COLUMN "wf_record"."updated_at" IS '更新时间';

-- ------------------------------------------------------------
-- 岗位管理: 审批人解析依据 (指定岗位 / 部门主管岗)
-- ------------------------------------------------------------
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "sys_post"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "sys_post" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "tenant_id" BIGINT NOT NULL DEFAULT 1,
  "post_code" VARCHAR(32) NOT NULL,
  "post_name" VARCHAR(64) NOT NULL,
  "post_kind" TINYINT NOT NULL DEFAULT 1,
  "sort" INT NOT NULL DEFAULT 0,
  "status" TINYINT NOT NULL DEFAULT 1,
  "remark" VARCHAR(255) NOT NULL DEFAULT '''',
  "create_id" BIGINT NOT NULL DEFAULT 0,
  "update_id" BIGINT NOT NULL DEFAULT 0,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "deleted_at" DATETIME DEFAULT NULL,
  CONSTRAINT "uk_tenant_post_code" UNIQUE ("tenant_id", "post_code")
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "sys_post" IS '岗位管理';
COMMENT ON COLUMN "sys_post"."tenant_id" IS '租户ID(ORM按上下文注入)';
COMMENT ON COLUMN "sys_post"."post_code" IS '岗位编码(租户内唯一, 如 hr, dept_leader)';
COMMENT ON COLUMN "sys_post"."post_name" IS '岗位名称';
COMMENT ON COLUMN "sys_post"."post_kind" IS '岗位类型:1=普通岗,2=主管岗(部门主管解析依据)';
COMMENT ON COLUMN "sys_post"."sort" IS '排序';
COMMENT ON COLUMN "sys_post"."status" IS '状态:1=启用,0=禁用';
COMMENT ON COLUMN "sys_post"."remark" IS '备注';
COMMENT ON COLUMN "sys_post"."create_id" IS '创建人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_post"."update_id" IS '最后修改人ID(ORM自动填充)';
COMMENT ON COLUMN "sys_post"."created_at" IS '创建时间';
COMMENT ON COLUMN "sys_post"."updated_at" IS '更新时间';
COMMENT ON COLUMN "sys_post"."deleted_at" IS '删除时间(软删)';

-- 用户挂岗 (谁在哪个组织担任什么岗位; 纯关联表, 物理删除, 无审计列)
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "sys_user_post"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "sys_user_post" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "tenant_id" BIGINT NOT NULL DEFAULT 1,
  "user_id" BIGINT NOT NULL,
  "post_id" BIGINT NOT NULL,
  "org_id" BIGINT NOT NULL DEFAULT 0,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  CONSTRAINT "uk_user_post_org" UNIQUE ("user_id", "post_id", "org_id")
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_user_post__idx_tenant" ON "sys_user_post" ("tenant_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_user_post__idx_post" ON "sys_user_post" ("post_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "sys_user_post__idx_org" ON "sys_user_post" ("org_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "sys_user_post" IS '用户岗位关联';
COMMENT ON COLUMN "sys_user_post"."tenant_id" IS '租户ID(ORM按上下文注入)';
COMMENT ON COLUMN "sys_user_post"."user_id" IS '用户ID';
COMMENT ON COLUMN "sys_user_post"."post_id" IS '岗位ID';
COMMENT ON COLUMN "sys_user_post"."org_id" IS '组织ID(0=不限定组织)';
COMMENT ON COLUMN "sys_user_post"."created_at" IS '创建时间';
COMMENT ON COLUMN "sys_user_post"."updated_at" IS '更新时间';

-- 内置两个常用岗位 (原 p002 种子)
INSERT INTO "sys_post" ("post_code","post_name","post_kind","sort","status","remark") SELECT 'dept_leader','部门主管',2,1,1,'主管岗: 部门主管解析时优先取挂此岗的用户(可自定义多个主管岗)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_post" WHERE "post_code" = 'dept_leader' AND "post_name" = '部门主管' AND "post_kind" = 2 AND "sort" = 1 AND "status" = 1 AND "remark" = '主管岗: 部门主管解析时优先取挂此岗的用户(可自定义多个主管岗)');
INSERT INTO "sys_post" ("post_code","post_name","post_kind","sort","status","remark") SELECT 'general_manager','总经理',2,2,1,'示例主管岗' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_post" WHERE "post_code" = 'general_manager' AND "post_name" = '总经理' AND "post_kind" = 2 AND "sort" = 2 AND "status" = 1 AND "remark" = '示例主管岗');

-- ------------------------------------------------------------
-- 菜单 (9000 号段: 审批中心 + 岗位管理; 岗位管理挂社区版"系统管理"目录 id=1 下)
-- ------------------------------------------------------------
-- 流程详情页: 侧边栏不可见 (从列表/待办跳转进入)
-- 实例管理 (管理员全局视角, 默认仅超管可见): 全部审批记录 + 动态加签/减签/中止
-- 按钮权限
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9000,0,'审批中心',1,'/flow','Layout','Stamp','flow',30,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9000);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9010,9000,'流程定义',2,'/flow/definitions','flow/definitions/index','Tickets','flow:definition:list',31,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9010);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9020,9000,'我的审批',2,'/flow/center','flow/center/index','Check','flow:instance:list',32,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9020);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9030,9000,'流程详情',2,'/flow/detail','flow/detail/index','','flow:instance:list',33,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9030);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9050,9000,'实例管理',2,'/flow/instances','flow/instances/index','Files','flow:instance:manage',34,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9050);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9011,9010,'定义新增',3,'','','','flow:definition:create',1,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9011);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9012,9010,'定义修改',3,'','','','flow:definition:update',2,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9012);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9013,9010,'定义删除',3,'','','','flow:definition:delete',3,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9013);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9014,9010,'定义发布',3,'','','','flow:definition:publish',4,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9014);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9021,9020,'发起流程',3,'','','','flow:instance:start',1,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9021);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9022,9020,'撤销流程',3,'','','','flow:instance:cancel',2,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9022);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9023,9020,'审批操作',3,'','','','flow:task:handle',3,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9023);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9040,1,'岗位管理',2,'/system/posts','system/posts/index','Suitcase','system:post:list',15,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9040);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9041,9040,'岗位新增',3,'','','','system:post:create',1,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9041);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9042,9040,'岗位修改',3,'','','','system:post:update',2,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9042);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9043,9040,'岗位删除',3,'','','','system:post:delete',3,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9043);
SET IDENTITY_INSERT "sys_menu" OFF;

-- ------------------------------------------------------------
-- API 资源 (依赖 sys_api uk_path_method 唯一键幂等)
-- ------------------------------------------------------------
-- 流程中心体验增强: 预览/草稿箱/导出/评论/全部已读/概览统计
-- 社区版模块历史缺漏补种 (原 p013, tools/genapi -check 扫描发现)
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/definitions','GET','审批中心','流程定义列表' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/definitions' AND "method" = 'GET' AND "group_name" = '审批中心' AND "description" = '流程定义列表');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/definitions/usable','GET','审批中心','可发起的流程列表(最新发布版, 按发起权限范围过滤)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/definitions/usable' AND "method" = 'GET' AND "group_name" = '审批中心' AND "description" = '可发起的流程列表(最新发布版, 按发起权限范围过滤)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/definitions','POST','审批中心','新增流程定义(草稿)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/definitions' AND "method" = 'POST' AND "group_name" = '审批中心' AND "description" = '新增流程定义(草稿)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/definitions/{id}','GET','审批中心','流程定义详情' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/definitions/{id}' AND "method" = 'GET' AND "group_name" = '审批中心' AND "description" = '流程定义详情');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/definitions/{id}','PUT','审批中心','修改流程定义(仅草稿)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/definitions/{id}' AND "method" = 'PUT' AND "group_name" = '审批中心' AND "description" = '修改流程定义(仅草稿)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/definitions/{id}','DELETE','审批中心','删除流程定义(仅草稿)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/definitions/{id}' AND "method" = 'DELETE' AND "group_name" = '审批中心' AND "description" = '删除流程定义(仅草稿)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/definitions/{id}/publish','POST','审批中心','发布流程定义(生成新版本)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/definitions/{id}/publish' AND "method" = 'POST' AND "group_name" = '审批中心' AND "description" = '发布流程定义(生成新版本)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/definitions/{id}/disable','POST','审批中心','停用流程定义版本' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/definitions/{id}/disable' AND "method" = 'POST' AND "group_name" = '审批中心' AND "description" = '停用流程定义版本');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/designer/options','GET','审批中心','设计器选项(用户/角色)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/designer/options' AND "method" = 'GET' AND "group_name" = '审批中心' AND "description" = '设计器选项(用户/角色)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/instances','GET','审批中心','流程实例列表(待办/已办/我发起/抄送/草稿/全部-管理员)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/instances' AND "method" = 'GET' AND "group_name" = '审批中心' AND "description" = '流程实例列表(待办/已办/我发起/抄送/草稿/全部-管理员)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/instances','POST','审批中心','发起流程' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/instances' AND "method" = 'POST' AND "group_name" = '审批中心' AND "description" = '发起流程');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/instances/{id}','GET','审批中心','流程实例详情' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/instances/{id}' AND "method" = 'GET' AND "group_name" = '审批中心' AND "description" = '流程实例详情');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/instances/{id}/cancel','POST','审批中心','撤销流程(发起人)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/instances/{id}/cancel' AND "method" = 'POST' AND "group_name" = '审批中心' AND "description" = '撤销流程(发起人)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/instances/{id}/withdraw','POST','审批中心','撤回流程(发起人,尚无审批时收回待改)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/instances/{id}/withdraw' AND "method" = 'POST' AND "group_name" = '审批中心' AND "description" = '撤回流程(发起人,尚无审批时收回待改)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/instances/{id}/resubmit','POST','审批中心','重新提交(退回后)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/instances/{id}/resubmit' AND "method" = 'POST' AND "group_name" = '审批中心' AND "description" = '重新提交(退回后)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/instances/{id}/terminate','POST','审批中心','终止流程(管理员)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/instances/{id}/terminate' AND "method" = 'POST' AND "group_name" = '审批中心' AND "description" = '终止流程(管理员)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/instances/{id}/urge','POST','审批中心','催办(发起人/管理员, 10分钟限一次)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/instances/{id}/urge' AND "method" = 'POST' AND "group_name" = '审批中心' AND "description" = '催办(发起人/管理员, 10分钟限一次)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/tasks/{id}/transfer','POST','审批中心','转办(处理人) / 改派(管理员)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/tasks/{id}/transfer' AND "method" = 'POST' AND "group_name" = '审批中心' AND "description" = '转办(处理人) / 改派(管理员)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/tasks/{id}/delegate','POST','审批中心','委派(代办后回到原审批人终审)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/tasks/{id}/delegate' AND "method" = 'POST' AND "group_name" = '审批中心' AND "description" = '委派(代办后回到原审批人终审)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/tasks/{id}/delegateResolve','POST','审批中心','委派处理(被委托人提交意见)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/tasks/{id}/delegateResolve' AND "method" = 'POST' AND "group_name" = '审批中心' AND "description" = '委派处理(被委托人提交意见)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/tasks/{id}/append','POST','审批中心','加签(当前节点追加必要审批人)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/tasks/{id}/append' AND "method" = 'POST' AND "group_name" = '审批中心' AND "description" = '加签(当前节点追加必要审批人)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/tasks/{id}/reduce','POST','审批中心','减签(移除节点待办审批人)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/tasks/{id}/reduce' AND "method" = 'POST' AND "group_name" = '审批中心' AND "description" = '减签(移除节点待办审批人)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/tasks/{id}/approve','POST','审批中心','同意' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/tasks/{id}/approve' AND "method" = 'POST' AND "group_name" = '审批中心' AND "description" = '同意');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/tasks/batch-approve','POST','审批中心','批量同意(逐条独立事务, 单条失败不影响其余)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/tasks/batch-approve' AND "method" = 'POST' AND "group_name" = '审批中心' AND "description" = '批量同意(逐条独立事务, 单条失败不影响其余)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/tasks/{id}/reject','POST','审批中心','驳回' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/tasks/{id}/reject' AND "method" = 'POST' AND "group_name" = '审批中心' AND "description" = '驳回');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/tasks/{id}/read','PUT','审批中心','抄送已读' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/tasks/{id}/read' AND "method" = 'PUT' AND "group_name" = '审批中心' AND "description" = '抄送已读');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/tasks/count','GET','审批中心','待办/待阅数量' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/tasks/count' AND "method" = 'GET' AND "group_name" = '审批中心' AND "description" = '待办/待阅数量');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/definitions/{id}/preview','GET','审批中心','流程预览(按当前用户解析审批人)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/definitions/{id}/preview' AND "method" = 'GET' AND "group_name" = '审批中心' AND "description" = '流程预览(按当前用户解析审批人)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/instances/draft','POST','审批中心','保存草稿' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/instances/draft' AND "method" = 'POST' AND "group_name" = '审批中心' AND "description" = '保存草稿');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/instances/drafts/{id}','DELETE','审批中心','删除草稿' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/instances/drafts/{id}' AND "method" = 'DELETE' AND "group_name" = '审批中心' AND "description" = '删除草稿');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/instances/export','GET','审批中心','流程实例导出(xlsx)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/instances/export' AND "method" = 'GET' AND "group_name" = '审批中心' AND "description" = '流程实例导出(xlsx)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/instances/{id}/comment','POST','审批中心','评论(参与人/管理员)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/instances/{id}/comment' AND "method" = 'POST' AND "group_name" = '审批中心' AND "description" = '评论(参与人/管理员)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/tasks/read-all','PUT','审批中心','抄送全部已读' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/tasks/read-all' AND "method" = 'PUT' AND "group_name" = '审批中心' AND "description" = '抄送全部已读');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/flow/stats/overview','GET','审批中心','流程概览统计(我的/全局)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/flow/stats/overview' AND "method" = 'GET' AND "group_name" = '审批中心' AND "description" = '流程概览统计(我的/全局)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/posts','GET','岗位管理','岗位分页列表' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/posts' AND "method" = 'GET' AND "group_name" = '岗位管理' AND "description" = '岗位分页列表');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/posts/all','GET','岗位管理','启用岗位全量' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/posts/all' AND "method" = 'GET' AND "group_name" = '岗位管理' AND "description" = '启用岗位全量');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/posts','POST','岗位管理','新增岗位' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/posts' AND "method" = 'POST' AND "group_name" = '岗位管理' AND "description" = '新增岗位');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/posts/{id}','PUT','岗位管理','修改岗位' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/posts/{id}' AND "method" = 'PUT' AND "group_name" = '岗位管理' AND "description" = '修改岗位');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/posts/{id}','DELETE','岗位管理','删除岗位' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/posts/{id}' AND "method" = 'DELETE' AND "group_name" = '岗位管理' AND "description" = '删除岗位');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/posts/{id}/members','GET','岗位管理','岗位成员列表' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/posts/{id}/members' AND "method" = 'GET' AND "group_name" = '岗位管理' AND "description" = '岗位成员列表');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/posts/{id}/members','POST','岗位管理','添加岗位成员' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/posts/{id}/members' AND "method" = 'POST' AND "group_name" = '岗位管理' AND "description" = '添加岗位成员');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/posts/members/{relId}','DELETE','岗位管理','移除岗位成员' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/posts/members/{relId}' AND "method" = 'DELETE' AND "group_name" = '岗位管理' AND "description" = '移除岗位成员');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/avatar','POST','认证','上传头像' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/avatar' AND "method" = 'POST' AND "group_name" = '认证' AND "description" = '上传头像');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/login/totp','POST','认证','两步验证登录' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/login/totp' AND "method" = 'POST' AND "group_name" = '认证' AND "description" = '两步验证登录');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/public-key','GET','认证','获取登录加密公钥' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/public-key' AND "method" = 'GET' AND "group_name" = '认证' AND "description" = '获取登录加密公钥');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/totp/disable','PUT','认证','解绑两步验证' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/totp/disable' AND "method" = 'PUT' AND "group_name" = '认证' AND "description" = '解绑两步验证');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/totp/enable','PUT','认证','绑定两步验证' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/totp/enable' AND "method" = 'PUT' AND "group_name" = '认证' AND "description" = '绑定两步验证');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/totp/setup','GET','认证','生成两步验证密钥' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/totp/setup' AND "method" = 'GET' AND "group_name" = '认证' AND "description" = '生成两步验证密钥');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/message/events','GET','消息通知','消息事件流(SSE)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/message/events' AND "method" = 'GET' AND "group_name" = '消息通知' AND "description" = '消息事件流(SSE)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/apis/all','GET','API管理','全量API' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/apis/all' AND "method" = 'GET' AND "group_name" = 'API管理' AND "description" = '全量API');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/roles/all','GET','角色管理','全量角色' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/roles/all' AND "method" = 'GET' AND "group_name" = '角色管理' AND "description" = '全量角色');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/users/{id}/password','PUT','用户管理','重置密码' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/users/{id}/password' AND "method" = 'PUT' AND "group_name" = '用户管理' AND "description" = '重置密码');

-- 会话与消息 MySQL 持久化, 上下文取最近 20 条, 历史查看全量。
-- ############################################################
-- 会话与消息表 (原 p007)
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "ai_conversation"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "ai_conversation" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "tenant_id" BIGINT NOT NULL DEFAULT 1,
  "session_id" VARCHAR(64) NOT NULL,
  "user_id" BIGINT NOT NULL,
  "title" VARCHAR(128) NOT NULL DEFAULT '''',
  "message_count" INT NOT NULL DEFAULT 0,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "deleted_at" DATETIME DEFAULT NULL,
  CONSTRAINT "uk_session_id" UNIQUE ("session_id")
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "ai_conversation__idx_tenant" ON "ai_conversation" ("tenant_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "ai_conversation__idx_user_updated" ON "ai_conversation" ("user_id","updated_at")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "ai_conversation" IS 'AI会话';
COMMENT ON COLUMN "ai_conversation"."tenant_id" IS '租户ID(ORM按上下文注入)';
COMMENT ON COLUMN "ai_conversation"."session_id" IS '会话ID(前端生成并保管, 全局唯一)';
COMMENT ON COLUMN "ai_conversation"."user_id" IS '所属用户ID';
COMMENT ON COLUMN "ai_conversation"."title" IS '会话标题(首条用户消息裁剪)';
COMMENT ON COLUMN "ai_conversation"."message_count" IS '累计消息条数(user+assistant)';
COMMENT ON COLUMN "ai_conversation"."created_at" IS '创建时间';
COMMENT ON COLUMN "ai_conversation"."updated_at" IS '最近一轮对话时间';
COMMENT ON COLUMN "ai_conversation"."deleted_at" IS '未使用(保留列对齐代码生成器约定)';

BEGIN EXECUTE IMMEDIATE 'DROP TABLE "ai_chat_message"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "ai_chat_message" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "tenant_id" BIGINT NOT NULL DEFAULT 1,
  "conversation_id" BIGINT NOT NULL,
  "role" VARCHAR(16) NOT NULL,
  "content" TEXT NOT NULL,
  "prompt_tokens" INT DEFAULT NULL,
  "completion_tokens" INT DEFAULT NULL,
  "total_tokens" INT DEFAULT NULL,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "deleted_at" DATETIME DEFAULT NULL
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "ai_chat_message__idx_tenant" ON "ai_chat_message" ("tenant_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "ai_chat_message__idx_conversation" ON "ai_chat_message" ("conversation_id","id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "ai_chat_message" IS 'AI会话消息';
COMMENT ON COLUMN "ai_chat_message"."tenant_id" IS '租户ID(跟随会话, ORM注入)';
COMMENT ON COLUMN "ai_chat_message"."conversation_id" IS '会话ID(ai_conversation.id)';
COMMENT ON COLUMN "ai_chat_message"."role" IS '角色:user/assistant/tool(tool=工具调用步骤,内容为步骤JSON)';
COMMENT ON COLUMN "ai_chat_message"."content" IS '消息正文(思考过程不落库)';
COMMENT ON COLUMN "ai_chat_message"."prompt_tokens" IS '输入token用量(仅assistant行,本轮累计)';
COMMENT ON COLUMN "ai_chat_message"."completion_tokens" IS '输出token用量(仅assistant行,本轮累计)';
COMMENT ON COLUMN "ai_chat_message"."total_tokens" IS '总token用量(仅assistant行;网关未回报为0)';
COMMENT ON COLUMN "ai_chat_message"."created_at" IS '创建时间';
COMMENT ON COLUMN "ai_chat_message"."updated_at" IS '更新时间';
COMMENT ON COLUMN "ai_chat_message"."deleted_at" IS '未使用(保留列对齐代码生成器约定)';

-- 菜单 (9100 号段: AI 聊天助手)
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9100,0,'AI聊天助手',1,'/ai','Layout','MagicStick','ai',40,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9100);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9110,9100,'智能对话',2,'/ai/chat','ai/chat/index','ChatDotRound','ai:chat:list',41,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9110);
SET IDENTITY_INSERT "sys_menu" OFF;

-- API 资源 (原 p003/p005/p006)
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/ai/chat','POST','AI助手','AI对话(流式SSE)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/ai/chat' AND "method" = 'POST' AND "group_name" = 'AI助手' AND "description" = 'AI对话(流式SSE)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/ai/config','GET','AI助手','AI配置状态' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/ai/config' AND "method" = 'GET' AND "group_name" = 'AI助手' AND "description" = 'AI配置状态');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/ai/history','GET','AI助手','AI会话历史(恢复界面)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/ai/history' AND "method" = 'GET' AND "group_name" = 'AI助手' AND "description" = 'AI会话历史(恢复界面)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/ai/sessions','GET','AI助手','AI会话列表(历史会话栏)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/ai/sessions' AND "method" = 'GET' AND "group_name" = 'AI助手' AND "description" = 'AI会话列表(历史会话栏)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/ai/sessions','DELETE','AI助手','AI会话删除' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/ai/sessions' AND "method" = 'DELETE' AND "group_name" = 'AI助手' AND "description" = 'AI会话删除');

-- 配置种子 (api_key 不预置, 管理员自行填写; uk_config_key 幂等)
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'ai.base_url','https://api.openai.com/v1',0,'AI接口地址','OpenAI 兼容地址, 可换 DeepSeek/通义兼容模式/Ollama 等',50 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'ai.base_url' AND "config_value" = 'https://api.openai.com/v1' AND "config_type" = 0 AND "name" = 'AI接口地址' AND "remark" = 'OpenAI 兼容地址, 可换 DeepSeek/通义兼容模式/Ollama 等' AND "sort" = 50);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'ai.model','gpt-4o-mini',0,'AI模型','如 gpt-4o-mini / deepseek-chat / qwen-plus',51 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'ai.model' AND "config_value" = 'gpt-4o-mini' AND "config_type" = 0 AND "name" = 'AI模型' AND "remark" = '如 gpt-4o-mini / deepseek-chat / qwen-plus' AND "sort" = 51);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'ai.temperature','0.7',1,'AI温度','0-2, 越低越确定, 越高越发散',52 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'ai.temperature' AND "config_value" = '0.7' AND "config_type" = 1 AND "name" = 'AI温度' AND "remark" = '0-2, 越低越确定, 越高越发散' AND "sort" = 52);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'ai.system_prompt','',0,'AI系统提示词','全局系统提示词, 可空',53 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'ai.system_prompt' AND "config_value" = '' AND "config_type" = 0 AND "name" = 'AI系统提示词' AND "remark" = '全局系统提示词, 可空' AND "sort" = 53);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'ai.api_key','',0,'AI API Key','OpenAI 兼容接口密钥, 填写后 AI 对话可用',54 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'ai.api_key' AND "config_value" = '' AND "config_type" = 0 AND "name" = 'AI API Key' AND "remark" = 'OpenAI 兼容接口密钥, 填写后 AI 对话可用' AND "sort" = 54);

--          部署时需暴露公网, nginx 反代规则同 /upload)
-- 消息处理: Echo 占位 (回复用户发送的文本)
-- ############################################################
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'wechat.app_id','',0,'微信公众号AppID','公众号开发信息中的 AppID',60 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'wechat.app_id' AND "config_value" = '' AND "config_type" = 0 AND "name" = '微信公众号AppID' AND "remark" = '公众号开发信息中的 AppID' AND "sort" = 60);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'wechat.app_secret','',0,'微信公众号AppSecret','公众号开发信息中的 AppSecret',61 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'wechat.app_secret' AND "config_value" = '' AND "config_type" = 0 AND "name" = '微信公众号AppSecret' AND "remark" = '公众号开发信息中的 AppSecret' AND "sort" = 61);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'wechat.token','',0,'微信服务器Token','公众号服务器配置的 Token (用于URL验签)',62 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'wechat.token' AND "config_value" = '' AND "config_type" = 0 AND "name" = '微信服务器Token' AND "remark" = '公众号服务器配置的 Token (用于URL验签)' AND "sort" = 62);
INSERT INTO "sys_config" ("config_key","config_value","config_type","name","remark","sort") SELECT 'wechat.encoding_aes_key','',0,'消息加解密密钥','EncodingAESKey, 明文模式可留空',63 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_config" WHERE "config_key" = 'wechat.encoding_aes_key' AND "config_value" = '' AND "config_type" = 0 AND "name" = '消息加解密密钥' AND "remark" = 'EncodingAESKey, 明文模式可留空' AND "sort" = 63);

-- 后端 leave 模块调 flow.StartForBiz(flowKey="biz_leave") 发起, flow_status 全部由
-- flow.RegisterBizListener 四回调 (通过/退回/撤销/终止) 写回 —— 业务侧不写审批状态机。
-- 演示流程定义 (条件分支+会签+抄送) 与测试账号授权依赖 p012, 见
-- upgrade-modules/p016_biz_leave_demo.sql (可选种子)。
-- ############################################################
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "biz_leave"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "biz_leave" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "tenant_id" BIGINT NOT NULL DEFAULT 1,
  "leave_type" TINYINT NOT NULL DEFAULT 1,
  "start_date" DATE NOT NULL,
  "end_date" DATE NOT NULL,
  "days" DECIMAL(5,1) NOT NULL DEFAULT 1.0,
  "reason" VARCHAR(500) NOT NULL DEFAULT '''',
  "flow_status" TINYINT NOT NULL DEFAULT 0,
  "flow_instance" BIGINT NOT NULL DEFAULT 0,
  "create_id" BIGINT NOT NULL DEFAULT 0,
  "update_id" BIGINT NOT NULL DEFAULT 0,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "deleted_at" DATETIME DEFAULT NULL
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "biz_leave__idx_tenant" ON "biz_leave" ("tenant_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "biz_leave__idx_create" ON "biz_leave" ("create_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "biz_leave" IS '请假申请(业务审批Demo)';
COMMENT ON COLUMN "biz_leave"."tenant_id" IS '租户ID(ORM按上下文注入)';
COMMENT ON COLUMN "biz_leave"."leave_type" IS '请假类型:1=事假,2=病假,3=年假,4=调休,5=其他';
COMMENT ON COLUMN "biz_leave"."start_date" IS '开始日期';
COMMENT ON COLUMN "biz_leave"."end_date" IS '结束日期';
COMMENT ON COLUMN "biz_leave"."days" IS '请假天数(0.5天粒度,申请人填报)';
COMMENT ON COLUMN "biz_leave"."reason" IS '请假事由';
COMMENT ON COLUMN "biz_leave"."flow_status" IS '审批状态:0=审批中,1=已通过,2=被退回,3=已撤销,4=已终止(引擎回调写入;未发起时无意义)';
COMMENT ON COLUMN "biz_leave"."flow_instance" IS '流程实例ID(0=未发起/草稿)';
COMMENT ON COLUMN "biz_leave"."create_id" IS '创建人ID(ORM自动填充)';
COMMENT ON COLUMN "biz_leave"."update_id" IS '最后修改人ID(ORM自动填充)';
COMMENT ON COLUMN "biz_leave"."created_at" IS '创建时间';
COMMENT ON COLUMN "biz_leave"."updated_at" IS '更新时间';
COMMENT ON COLUMN "biz_leave"."deleted_at" IS '删除时间(软删)';

-- 菜单 (9200 号段: 业务审批)
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9200,0,'业务审批',1,'/biz','Layout','Calendar','biz',35,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9200);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9210,9200,'请假申请',2,'/biz/leave','biz/leave/index','AlarmClock','biz:leave:list',36,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9210);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9211,9210,'假单新增',3,'','','','biz:leave:create',1,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9211);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9212,9210,'假单修改',3,'','','','biz:leave:update',2,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9212);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9213,9210,'假单删除',3,'','','','biz:leave:delete',3,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9213);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9214,9210,'提交审批',3,'','','','biz:leave:submit',4,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9214);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9215,9210,'撤销审批',3,'','','','biz:leave:cancel',5,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9215);
SET IDENTITY_INSERT "sys_menu" OFF;

-- API 资源
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/leaves','GET','业务审批','请假申请列表(本人;admin全部)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/leaves' AND "method" = 'GET' AND "group_name" = '业务审批' AND "description" = '请假申请列表(本人;admin全部)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/leaves','POST','业务审批','新增请假申请(草稿)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/leaves' AND "method" = 'POST' AND "group_name" = '业务审批' AND "description" = '新增请假申请(草稿)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/leaves/{id}','PUT','业务审批','修改请假申请(未在审批流中)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/leaves/{id}' AND "method" = 'PUT' AND "group_name" = '业务审批' AND "description" = '修改请假申请(未在审批流中)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/leaves/{id}','DELETE','业务审批','删除请假申请(未在审批流中)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/leaves/{id}' AND "method" = 'DELETE' AND "group_name" = '业务审批' AND "description" = '删除请假申请(未在审批流中)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/leaves/{id}/submit','POST','业务审批','提交审批(草稿发起/退回撤销后重提)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/leaves/{id}/submit' AND "method" = 'POST' AND "group_name" = '业务审批' AND "description" = '提交审批(草稿发起/退回撤销后重提)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/leaves/{id}/cancel','POST','业务审批','撤销审批(发起人,运行中或退回态)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/leaves/{id}/cancel' AND "method" = 'POST' AND "group_name" = '业务审批' AND "description" = '撤销审批(发起人,运行中或退回态)');

-- 本任务按节点超时策略处理逾期: 提醒/自动转办/自动通过。
-- 幂等: handler 未种子过才插入; 网页端 定时任务 页可调频率/暂停。
-- ############################################################
INSERT INTO "sys_job" ("name","handler","cron_expr","params","status","remark") SELECT '流程超时扫描', 'flow.timeoutScan', '0 */10 * * * *', '', 1,
       '审批任务超时处理: 提醒/自动转办/自动通过 (按审批节点超时配置, 无配置不受影响)'
FROM DUAL
WHERE NOT EXISTS (SELECT 1 FROM "sys_job" WHERE "handler" = 'flow.timeoutScan' AND "deleted_at" IS NULL);

-- ############################################################
-- 六、多租户 (docs/multi-tenant.md; 开关 multiTenant.enable 默认关闭,
--    关闭时系统行为与单租户完全一致 —— 租户管理菜单不进任何租户授权集)
-- 表 (sys_tenant / sys_tenant_menu) 与租户列改造已并入上方基线; 本段为菜单/API 种子。
-- ############################################################
-- 菜单: 租户管理 (挂在系统管理目录 id=1 下, 平台专属 —— 不进任何租户授权集)
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9300,1,'租户管理',2,'/system/tenants','system/tenants/index','OfficeBuilding','system:tenant:list',18,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9300);
SET IDENTITY_INSERT "sys_menu" OFF;

-- 按钮权限
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9301,9300,'租户新增',3,'','','','system:tenant:create',1,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9301);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9302,9300,'租户修改',3,'','','','system:tenant:update',2,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9302);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9303,9300,'租户删除',3,'','','','system:tenant:delete',3,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9303);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9304,9300,'应用授权',3,'','','','system:tenant:assign',4,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9304);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9305,9300,'重置租户配置',3,'','','','system:tenant:reset',5,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9305);
SET IDENTITY_INSERT "sys_menu" OFF;

-- 菜单: 租户设置 (租户管理员维护白名单覆盖配置的入口; 页面复用配置 API,
-- 但 17 全局配置仍为平台专属 —— 租户侧仅见/仅可建本租户覆盖行且限白名单键)
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9350,1,'租户设置',2,'/system/tenant-configs','system/tenant-configs/index','Setting','system:tenant-config:list',19,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9350);
SET IDENTITY_INSERT "sys_menu" OFF;

SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9351,9350,'配置维护',3,'','','','system:tenant-config:update',1,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9351);
SET IDENTITY_INSERT "sys_menu" OFF;

-- 菜单: 租户套餐 (§7.2 应用授权集模板复用层; 平台专属 —— 不进任何租户授权集)
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9360,1,'租户套餐',2,'/system/tenant-packages','system/tenant-packages/index','Box','system:tenant-package:list',20,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9360);
SET IDENTITY_INSERT "sys_menu" OFF;

SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9361,9360,'套餐新增',3,'','','','system:tenant-package:create',1,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9361);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9362,9360,'套餐修改',3,'','','','system:tenant-package:update',2,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9362);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9363,9360,'套餐删除',3,'','','','system:tenant-package:delete',3,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9363);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9364,9360,'套餐同步',3,'','','','system:tenant-package:sync',4,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9364);
SET IDENTITY_INSERT "sys_menu" OFF;

-- API 资源 (租户套餐)
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/tenant-packages','GET','租户套餐','套餐分页列表' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/tenant-packages' AND "method" = 'GET' AND "group_name" = '租户套餐' AND "description" = '套餐分页列表');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/tenant-packages/all','GET','租户套餐','启用套餐全量(创建向导/授权抽屉下拉)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/tenant-packages/all' AND "method" = 'GET' AND "group_name" = '租户套餐' AND "description" = '启用套餐全量(创建向导/授权抽屉下拉)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/tenant-packages/{id}','GET','租户套餐','套餐详情(含授权集模板)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/tenant-packages/{id}' AND "method" = 'GET' AND "group_name" = '租户套餐' AND "description" = '套餐详情(含授权集模板)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/tenant-packages','POST','租户套餐','新增套餐' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/tenant-packages' AND "method" = 'POST' AND "group_name" = '租户套餐' AND "description" = '新增套餐');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/tenant-packages/{id}','PUT','租户套餐','修改套餐' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/tenant-packages/{id}' AND "method" = 'PUT' AND "group_name" = '租户套餐' AND "description" = '修改套餐');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/tenant-packages/{id}','DELETE','租户套餐','删除套餐(使用中禁止)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/tenant-packages/{id}' AND "method" = 'DELETE' AND "group_name" = '租户套餐' AND "description" = '删除套餐(使用中禁止)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/tenant-packages/{id}/sync','POST','租户套餐','套餐同步至绑定租户(重写授权集+联动casbin)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/tenant-packages/{id}/sync' AND "method" = 'POST' AND "group_name" = '租户套餐' AND "description" = '套餐同步至绑定租户(重写授权集+联动casbin)');

-- API 资源 (租户管理 + 公开租户信息)
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/tenants','GET','租户管理','租户分页列表' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/tenants' AND "method" = 'GET' AND "group_name" = '租户管理' AND "description" = '租户分页列表');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/tenants','POST','租户管理','创建租户(向导: 六件套事务)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/tenants' AND "method" = 'POST' AND "group_name" = '租户管理' AND "description" = '创建租户(向导: 六件套事务)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/tenants/all','GET','租户管理','启用租户全量(平台切换器)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/tenants/all' AND "method" = 'GET' AND "group_name" = '租户管理' AND "description" = '启用租户全量(平台切换器)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/tenants/{id}','GET','租户管理','租户详情' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/tenants/{id}' AND "method" = 'GET' AND "group_name" = '租户管理' AND "description" = '租户详情');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/tenants/{id}','PUT','租户管理','修改租户(code不可变)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/tenants/{id}' AND "method" = 'PUT' AND "group_name" = '租户管理' AND "description" = '修改租户(code不可变)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/tenants/{id}','DELETE','租户管理','删除租户(软删+code改写)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/tenants/{id}' AND "method" = 'DELETE' AND "group_name" = '租户管理' AND "description" = '删除租户(软删+code改写)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/tenants/{id}/menus','GET','租户管理','获取租户应用授权集' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/tenants/{id}/menus' AND "method" = 'GET' AND "group_name" = '租户管理' AND "description" = '获取租户应用授权集');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/tenants/{id}/menus','PUT','租户管理','设置应用授权集(双向联动casbin)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/tenants/{id}/menus' AND "method" = 'PUT' AND "group_name" = '租户管理' AND "description" = '设置应用授权集(双向联动casbin)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/system/tenants/{id}/configs/reset','POST','租户管理','重置租户覆盖配置' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/system/tenants/{id}/configs/reset' AND "method" = 'POST' AND "group_name" = '租户管理' AND "description" = '重置租户覆盖配置');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/auth/tenant/info','GET','认证','公开租户信息(按code, 仅显示名, 限流)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/auth/tenant/info' AND "method" = 'GET' AND "group_name" = '认证' AND "description" = '公开租户信息(按code, 仅显示名, 限流)');

-- 文章正文为 wangeditor 富文本 HTML, 库内 img src 只存持久引用
-- (/upload/.. 或 s3://bucket/key), 出站组装时经 storage.ViewURL 换预签名 ——
-- 同 sys_user.avatar "库内存引用、出口重写" 哲学, 切换存储不腐蚀历史内容。
-- 默认仅超管可见, 其他角色在「角色管理-分配权限」按需勾选 (同请假/AI 先例)。
-- ############################################################
BEGIN EXECUTE IMMEDIATE 'DROP TABLE "cms_category"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "cms_category" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "tenant_id" BIGINT NOT NULL DEFAULT 1,
  "name" VARCHAR(64) NOT NULL,
  "code" VARCHAR(64) NOT NULL,
  "sort" INT NOT NULL DEFAULT 0,
  "status" TINYINT NOT NULL DEFAULT 1,
  "remark" VARCHAR(200) NOT NULL DEFAULT '''',
  "create_id" BIGINT NOT NULL DEFAULT 0,
  "update_id" BIGINT NOT NULL DEFAULT 0,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "deleted_at" DATETIME DEFAULT NULL,
  CONSTRAINT "uk_tenant_code" UNIQUE ("tenant_id", "code")
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "cms_category__idx_tenant" ON "cms_category" ("tenant_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "cms_category" IS 'CMS栏目';
COMMENT ON COLUMN "cms_category"."tenant_id" IS '租户ID(ORM按上下文注入)';
COMMENT ON COLUMN "cms_category"."name" IS '栏目名称';
COMMENT ON COLUMN "cms_category"."code" IS '栏目编码(租户内唯一)';
COMMENT ON COLUMN "cms_category"."sort" IS '排序(小在前)';
COMMENT ON COLUMN "cms_category"."status" IS '状态:1=启用,0=禁用';
COMMENT ON COLUMN "cms_category"."remark" IS '备注';
COMMENT ON COLUMN "cms_category"."create_id" IS '创建人ID(ORM自动填充)';
COMMENT ON COLUMN "cms_category"."update_id" IS '最后修改人ID(ORM自动填充)';
COMMENT ON COLUMN "cms_category"."created_at" IS '创建时间';
COMMENT ON COLUMN "cms_category"."updated_at" IS '更新时间';
COMMENT ON COLUMN "cms_category"."deleted_at" IS '删除时间(软删)';

BEGIN EXECUTE IMMEDIATE 'DROP TABLE "cms_article"'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -942 THEN RAISE; END IF; END;
/

BEGIN EXECUTE IMMEDIATE 'CREATE TABLE "cms_article" (
  "id" BIGINT IDENTITY(1,1) PRIMARY KEY,
  "tenant_id" BIGINT NOT NULL DEFAULT 1,
  "category_id" BIGINT NOT NULL DEFAULT 0,
  "title" VARCHAR(200) NOT NULL,
  "cover" VARCHAR(500) NOT NULL DEFAULT '''',
  "summary" VARCHAR(500) NOT NULL DEFAULT '''',
  "content" TEXT NULL,
  "tags" VARCHAR(200) NOT NULL DEFAULT '''',
  "status" TINYINT NOT NULL DEFAULT 0,
  "top" TINYINT NOT NULL DEFAULT 0,
  "publish_at" DATETIME DEFAULT NULL,
  "create_id" BIGINT NOT NULL DEFAULT 0,
  "update_id" BIGINT NOT NULL DEFAULT 0,
  "created_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "updated_at" DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  "deleted_at" DATETIME DEFAULT NULL
);'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "cms_article__idx_tenant" ON "cms_article" ("tenant_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "cms_article__idx_category" ON "cms_article" ("category_id")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
BEGIN EXECUTE IMMEDIATE 'CREATE INDEX "cms_article__idx_status" ON "cms_article" ("status")'; EXCEPTION WHEN OTHERS THEN IF SQLCODE != -955 THEN RAISE; END IF; END;
/
COMMENT ON TABLE "cms_article" IS 'CMS文章';
COMMENT ON COLUMN "cms_article"."tenant_id" IS '租户ID(ORM按上下文注入)';
COMMENT ON COLUMN "cms_article"."category_id" IS '栏目ID(0=未分类)';
COMMENT ON COLUMN "cms_article"."title" IS '文章标题';
COMMENT ON COLUMN "cms_article"."cover" IS '封面图持久引用(出口经storage.ViewURL重写)';
COMMENT ON COLUMN "cms_article"."summary" IS '摘要(列表展示)';
COMMENT ON COLUMN "cms_article"."content" IS '正文HTML(wangeditor; img src存持久引用)';
COMMENT ON COLUMN "cms_article"."tags" IS '标签(逗号分隔, 仅展示用)';
COMMENT ON COLUMN "cms_article"."status" IS '状态:0=草稿,1=已发布,2=已下架';
COMMENT ON COLUMN "cms_article"."top" IS '置顶:1=是,0=否';
COMMENT ON COLUMN "cms_article"."publish_at" IS '发布时间(首次发布写入)';
COMMENT ON COLUMN "cms_article"."create_id" IS '创建人ID(ORM自动填充)';
COMMENT ON COLUMN "cms_article"."update_id" IS '最后修改人ID(ORM自动填充)';
COMMENT ON COLUMN "cms_article"."created_at" IS '创建时间';
COMMENT ON COLUMN "cms_article"."updated_at" IS '更新时间';
COMMENT ON COLUMN "cms_article"."deleted_at" IS '删除时间(软删)';

-- 菜单 (9400 号段: 内容管理)
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9400,0,'内容管理',1,'/cms','Layout','Reading','cms',36,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9400);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9410,9400,'栏目管理',2,'/cms/category','cms/category/index','Files','cms:category:list',37,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9410);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9420,9400,'文章管理',2,'/cms/article','cms/article/index','Document','cms:article:list',38,1,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9420);
SET IDENTITY_INSERT "sys_menu" OFF;

-- 按钮权限
SET IDENTITY_INSERT "sys_menu" ON;
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9411,9410,'栏目新增',3,'','','','cms:category:create',1,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9411);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9412,9410,'栏目修改',3,'','','','cms:category:update',2,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9412);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9413,9410,'栏目删除',3,'','','','cms:category:delete',3,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9413);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9421,9420,'文章新增',3,'','','','cms:article:create',1,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9421);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9422,9420,'文章修改',3,'','','','cms:article:update',2,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9422);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9423,9420,'文章删除',3,'','','','cms:article:delete',3,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9423);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9424,9420,'文章发布',3,'','','','cms:article:publish',4,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9424);
INSERT INTO "sys_menu" ("id","parent_id","name","type","path","component","icon","permission","sort","visible","status") SELECT 9425,9420,'文章下架',3,'','','','cms:article:offline',5,0,1 FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_menu" WHERE "id" = 9425);
SET IDENTITY_INSERT "sys_menu" OFF;

-- API 资源 (内容管理: 栏目归组 9410, 文章归组 9420 —— 租户授权集按菜单闭包放行)
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/cms/categories','GET','内容管理','栏目分页列表' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/cms/categories' AND "method" = 'GET' AND "group_name" = '内容管理' AND "description" = '栏目分页列表');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/cms/categories/all','GET','内容管理','启用栏目全量(文章表单下拉)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/cms/categories/all' AND "method" = 'GET' AND "group_name" = '内容管理' AND "description" = '启用栏目全量(文章表单下拉)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/cms/categories','POST','内容管理','新增栏目' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/cms/categories' AND "method" = 'POST' AND "group_name" = '内容管理' AND "description" = '新增栏目');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/cms/categories/{id}','PUT','内容管理','修改栏目' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/cms/categories/{id}' AND "method" = 'PUT' AND "group_name" = '内容管理' AND "description" = '修改栏目');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/cms/categories/{id}','DELETE','内容管理','删除栏目(栏目下有文章时拒绝)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/cms/categories/{id}' AND "method" = 'DELETE' AND "group_name" = '内容管理' AND "description" = '删除栏目(栏目下有文章时拒绝)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/cms/articles','GET','内容管理','文章分页列表(不含正文)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/cms/articles' AND "method" = 'GET' AND "group_name" = '内容管理' AND "description" = '文章分页列表(不含正文)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/cms/articles/{id}','GET','内容管理','文章详情(含正文, 图片引用出站重写)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/cms/articles/{id}' AND "method" = 'GET' AND "group_name" = '内容管理' AND "description" = '文章详情(含正文, 图片引用出站重写)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/cms/articles','POST','内容管理','新增文章(默认草稿)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/cms/articles' AND "method" = 'POST' AND "group_name" = '内容管理' AND "description" = '新增文章(默认草稿)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/cms/articles/{id}','PUT','内容管理','修改文章' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/cms/articles/{id}' AND "method" = 'PUT' AND "group_name" = '内容管理' AND "description" = '修改文章');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/cms/articles/{id}','DELETE','内容管理','删除文章(软删)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/cms/articles/{id}' AND "method" = 'DELETE' AND "group_name" = '内容管理' AND "description" = '删除文章(软删)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/cms/articles/{id}/publish','POST','内容管理','发布文章(草稿/下架→已发布; 已发布幂等成功)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/cms/articles/{id}/publish' AND "method" = 'POST' AND "group_name" = '内容管理' AND "description" = '发布文章(草稿/下架→已发布; 已发布幂等成功)');
INSERT INTO "sys_api" ("path","method","group_name","description") SELECT '/api/v1/cms/articles/{id}/offline','POST','内容管理','下架文章(已发布→已下架)' FROM DUAL WHERE NOT EXISTS (SELECT 1 FROM "sys_api" WHERE "path" = '/api/v1/cms/articles/{id}/offline' AND "method" = 'POST' AND "group_name" = '内容管理' AND "description" = '下架文章(已发布→已下架)');

UPDATE `sys_api` SET `menu_id`=9410 WHERE `group_name`='内容管理' AND `menu_id`=0
  AND `path` LIKE '/api/v1/cms/categories%';

UPDATE `sys_api` SET `menu_id`=9420 WHERE `group_name`='内容管理' AND `menu_id`=0
  AND `path` LIKE '/api/v1/cms/articles%';

-- 0=平台/公共接口 租户不可绑 —— fail-close 安全方向。幂等: 仅回填 menu_id=0 的行)
-- ============================================================
UPDATE `sys_api` SET `menu_id`=10  WHERE `group_name`='用户管理'  AND `menu_id`=0;

UPDATE `sys_api` SET `menu_id`=11  WHERE `group_name`='角色管理'  AND `menu_id`=0;

UPDATE `sys_api` SET `menu_id`=12  WHERE `group_name`='菜单管理'  AND `menu_id`=0;

UPDATE `sys_api` SET `menu_id`=13  WHERE `group_name`='API管理'   AND `menu_id`=0;

UPDATE `sys_api` SET `menu_id`=14  WHERE `group_name`='字典管理'  AND `menu_id`=0;

UPDATE `sys_api` SET `menu_id`=15  WHERE `group_name`='文件管理'  AND `menu_id`=0;

UPDATE `sys_api` SET `menu_id`=16  WHERE `group_name`='操作日志'  AND `menu_id`=0;

UPDATE `sys_api` SET `menu_id`=17  WHERE `group_name`='全局配置'  AND `menu_id`=0;

-- 删除留 17 (租户覆盖行的回收 = 平台"重置配置"干预口)
UPDATE `sys_api` SET `menu_id`=9350 WHERE `path` IN ('/api/v1/system/configs','/api/v1/system/configs/:id') AND `method` IN ('GET','POST','PUT') AND `menu_id` IN (0,17);

UPDATE `sys_api` SET `menu_id`=18  WHERE `group_name`='登录日志'  AND `menu_id`=0;

UPDATE `sys_api` SET `menu_id`=19  WHERE `group_name`='在线用户'  AND `menu_id`=0;

UPDATE `sys_api` SET `menu_id`=20  WHERE `group_name`='定时任务'  AND `menu_id`=0;

UPDATE `sys_api` SET `menu_id`=21  WHERE `group_name`='代码生成'  AND `menu_id`=0;

UPDATE `sys_api` SET `menu_id`=22  WHERE `group_name`='服务器监控' AND `menu_id`=0;

UPDATE `sys_api` SET `menu_id`=60  WHERE `group_name`='组织机构'  AND `menu_id`=0;

-- 角色授权 UI 支撑接口归属角色管理(11): /system/menus/tree 与 /system/apis/all
-- 同时服务平台目录维护与租户角色授权弹窗, 挂 11 保证授权了角色管理的租户可绑
-- (原挂 12/13 平台专属菜单会致租户管理员授权弹窗 403 —— 同 dicts/all 支撑 API 思路)
UPDATE `sys_api` SET `menu_id`=11 WHERE `path` IN ('/api/v1/system/menus/tree','/api/v1/system/apis/all') AND `menu_id` IN (0,12,13);

-- 消息通知: 管理面(系统通知发布/消息管理删除) → 51; 收件箱/私信/已读/事件流 → 52
UPDATE `sys_api` SET `menu_id`=51 WHERE `group_name`='消息通知' AND `menu_id`=0
  AND `path` IN ('/api/v1/message','/api/v1/message/system','/api/v1/message/:id');

UPDATE `sys_api` SET `menu_id`=52 WHERE `group_name`='消息通知' AND `menu_id`=0;

UPDATE `sys_api` SET `menu_id`=9000 WHERE `group_name`='审批中心' AND `menu_id`=0;

UPDATE `sys_api` SET `menu_id`=9040 WHERE `group_name`='岗位管理' AND `menu_id`=0;

UPDATE `sys_api` SET `menu_id`=9100 WHERE `group_name`='AI助手'   AND `menu_id`=0;

UPDATE `sys_api` SET `menu_id`=9200 WHERE `group_name`='业务审批' AND `menu_id`=0;

UPDATE `sys_api` SET `menu_id`=9300 WHERE `group_name`='租户管理' AND `menu_id`=0;

UPDATE `sys_api` SET `menu_id`=9360 WHERE `group_name`='租户套餐' AND `menu_id`=0;

