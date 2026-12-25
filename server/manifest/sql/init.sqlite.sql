-- ============================================================
-- Hinay Admin sqlite 基线 (由 tools/sqlconv 从 init.sql 自动转换, 请勿手改)
-- 用途: bindata 单二进制零依赖演示 —— 首次启动自动建库 (internal/dbinit)。
-- 本产物经临时 sqlite 库全量回放验证 (语法+幂等)。
-- 重新生成: make gen-sql DIALECT=sqlite
-- ============================================================

-- 软删时事务内原子改写 code 为 {code}#del{unix} 防同码重建撞 uk。
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `sys_tenant`;

CREATE TABLE IF NOT EXISTS `sys_tenant` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `name` VARCHAR(128) NOT NULL,
  `code` VARCHAR(64) NOT NULL,
  `contact` VARCHAR(128) NOT NULL DEFAULT '',
  `plan` VARCHAR(32) NOT NULL DEFAULT 'standard',
  `package_id` INTEGER NOT NULL DEFAULT 0,
  `quota_users` INT NOT NULL DEFAULT 0,
  `quota_storage` BIGINT NOT NULL DEFAULT 0,
  `expire_at` DATETIME DEFAULT NULL,
  `status` INTEGER NOT NULL DEFAULT 1,
  `remark` VARCHAR(255) NOT NULL DEFAULT '',
  `create_id` INTEGER NOT NULL DEFAULT 0,
  `update_id` INTEGER NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `deleted_at` DATETIME DEFAULT NULL,
  CONSTRAINT `uk_code` UNIQUE (`code`)
);
CREATE INDEX IF NOT EXISTS `sys_tenant__idx_package` ON `sys_tenant` (`package_id`);

-- 平台表无 tenant_id, 管理入口仅平台超管; menu_ids 为目录/页面级 ID 的
-- JSON 数组快照, 保存时经与 sys_tenant_menu 相同的合法性校验
-- (仅目录/页面级 + 非平台专属), 同步时物化到目标租户授权集)
-- ------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `sys_tenant_package` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `name` VARCHAR(64) NOT NULL,
  `menu_ids` TEXT NOT NULL,
  `status` INTEGER NOT NULL DEFAULT 1,
  `remark` VARCHAR(255) NOT NULL DEFAULT '',
  `create_id` INTEGER NOT NULL DEFAULT 0,
  `update_id` INTEGER NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `deleted_at` DATETIME DEFAULT NULL,
  CONSTRAINT `uk_name` UNIQUE (`name`)
);

-- ------------------------------------------------------------
-- 租户应用授权关系表 (§7.1: 平台管理的租户可用菜单目录/页面级授权集,
-- 按钮随父页面闭包; 纯关系表全量重写式维护, 不进 ormfill 审计白名单)
-- ------------------------------------------------------------
CREATE TABLE IF NOT EXISTS `sys_tenant_menu` (
  `tenant_id` INTEGER NOT NULL,
  `menu_id` INTEGER NOT NULL,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  PRIMARY KEY (`tenant_id`, `menu_id`)
);

-- 平台租户 (id=1): 单租户部署下所有数据挂它; 运行时授权集整体豁免 (全集)
INSERT OR IGNORE INTO `sys_tenant` (`id`,`name`,`code`,`contact`,`status`,`remark`) VALUES
(1, '平台租户', 'platform', '', 1, '内置平台租户(id=1), 不可禁用/删除');

-- 默认套餐种子: 基础协作包 (= 创建租户缺省授权模板, 与下方 sys_tenant_menu 平台行快照一致)
INSERT OR IGNORE INTO `sys_tenant_package` (`id`,`name`,`menu_ids`,`status`,`remark`) VALUES
(1, '基础协作包', '[30,40,50,51,52,15,10,11,60,9040,9350]', 1, '默认套餐: 仪表盘/个人中心/消息/文件/用户/角色/组织/岗位/租户设置');

-- ------------------------------------------------------------
-- 用户表
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `sys_user`;

CREATE TABLE IF NOT EXISTS `sys_user` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `tenant_id` INTEGER NOT NULL DEFAULT 1,
  `username` VARCHAR(64) NOT NULL,
  `password` VARCHAR(128) NOT NULL,
  `nickname` VARCHAR(64) NOT NULL DEFAULT '',
  `avatar` VARCHAR(255) NOT NULL DEFAULT '',
  `email` VARCHAR(128) NOT NULL DEFAULT '',
  `phone` VARCHAR(32) NOT NULL DEFAULT '',
  `province` VARCHAR(64) NOT NULL DEFAULT '',
  `city` VARCHAR(64) NOT NULL DEFAULT '',
  `district` VARCHAR(64) NOT NULL DEFAULT '',
  `org_id` INTEGER NOT NULL DEFAULT 0,
  `status` INTEGER NOT NULL DEFAULT 1,
  `remark` VARCHAR(255) NOT NULL DEFAULT '',
  `last_login_at` DATETIME DEFAULT NULL,
  `last_login_ip` VARCHAR(64) NOT NULL DEFAULT '',
  `pwd_updated_at` DATETIME DEFAULT NULL,
  `must_change_pwd` INTEGER NOT NULL DEFAULT 0,
  `create_id` INTEGER NOT NULL DEFAULT 0,
  `update_id` INTEGER NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `deleted_at` DATETIME DEFAULT NULL,
  CONSTRAINT `uk_tenant_username` UNIQUE (`tenant_id`, `username`)
);
CREATE INDEX IF NOT EXISTS `sys_user__idx_tenant` ON `sys_user` (`tenant_id`);

-- ------------------------------------------------------------
-- 组织机构表(无限级树形, 树根 per 租户)
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `sys_org`;

CREATE TABLE IF NOT EXISTS `sys_org` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `tenant_id` INTEGER NOT NULL DEFAULT 1,
  `parent_id` INTEGER NOT NULL DEFAULT 0,
  `name` VARCHAR(64) NOT NULL,
  `leader` VARCHAR(64) NOT NULL DEFAULT '',
  `phone` VARCHAR(32) NOT NULL DEFAULT '',
  `email` VARCHAR(128) NOT NULL DEFAULT '',
  `sort` INT NOT NULL DEFAULT 0,
  `status` INTEGER NOT NULL DEFAULT 1,
  `remark` VARCHAR(255) NOT NULL DEFAULT '',
  `create_id` INTEGER NOT NULL DEFAULT 0,
  `update_id` INTEGER NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `deleted_at` DATETIME DEFAULT NULL
);
CREATE INDEX IF NOT EXISTS `sys_org__idx_parent` ON `sys_org` (`parent_id`);
CREATE INDEX IF NOT EXISTS `sys_org__idx_tenant` ON `sys_org` (`tenant_id`);

-- ------------------------------------------------------------
-- 角色表 (code 租户内唯一; id=3 为租户管理员模板角色, 创建租户时按域克隆)
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `sys_role`;

CREATE TABLE IF NOT EXISTS `sys_role` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `tenant_id` INTEGER NOT NULL DEFAULT 1,
  `name` VARCHAR(64) NOT NULL,
  `code` VARCHAR(64) NOT NULL,
  `sort` INT NOT NULL DEFAULT 0,
  `status` INTEGER NOT NULL DEFAULT 1,
  `remark` VARCHAR(255) NOT NULL DEFAULT '',
  `data_scope` INTEGER NOT NULL DEFAULT 1,
  `create_id` INTEGER NOT NULL DEFAULT 0,
  `update_id` INTEGER NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `deleted_at` DATETIME DEFAULT NULL,
  CONSTRAINT `uk_tenant_code` UNIQUE (`tenant_id`, `code`)
);
CREATE INDEX IF NOT EXISTS `sys_role__idx_tenant` ON `sys_role` (`tenant_id`);

-- ------------------------------------------------------------
-- 角色自定义数据范围 <-> 组织 绑定表
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `sys_role_org`;

CREATE TABLE IF NOT EXISTS `sys_role_org` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `tenant_id` INTEGER NOT NULL DEFAULT 1,
  `role_id` INTEGER NOT NULL,
  `org_id` INTEGER NOT NULL,
  `create_id` INTEGER NOT NULL DEFAULT 0,
  `update_id` INTEGER NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  CONSTRAINT `uk_role_org` UNIQUE (`role_id`, `org_id`)
);
CREATE INDEX IF NOT EXISTS `sys_role_org__idx_tenant` ON `sys_role_org` (`tenant_id`);

-- ------------------------------------------------------------
-- 菜单表(目录/菜单/按钮)
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `sys_menu`;

CREATE TABLE IF NOT EXISTS `sys_menu` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `parent_id` INTEGER NOT NULL DEFAULT 0,
  `name` VARCHAR(64) NOT NULL,
  `type` INTEGER NOT NULL DEFAULT 2,
  `path` VARCHAR(128) NOT NULL DEFAULT '',
  `component` VARCHAR(128) NOT NULL DEFAULT '',
  `icon` VARCHAR(64) NOT NULL DEFAULT '',
  `permission` VARCHAR(128) NOT NULL DEFAULT '',
  `sort` INT NOT NULL DEFAULT 0,
  `visible` INTEGER NOT NULL DEFAULT 1,
  `status` INTEGER NOT NULL DEFAULT 1,
  `create_id` INTEGER NOT NULL DEFAULT 0,
  `update_id` INTEGER NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `deleted_at` DATETIME DEFAULT NULL
);
CREATE INDEX IF NOT EXISTS `sys_menu__idx_parent` ON `sys_menu` (`parent_id`);

-- ------------------------------------------------------------
-- API接口资源表 (B类平台共享; menu_id 为"API归属菜单"映射, 租户角色可绑
-- API 的 menu_id 须 ∈ 租户授权集闭包; 0=平台/公共接口, 租户不可绑 —— fail-close)
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `sys_api`;

CREATE TABLE IF NOT EXISTS `sys_api` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `path` VARCHAR(255) NOT NULL,
  `method` VARCHAR(10) NOT NULL,
  `group_name` VARCHAR(64) NOT NULL DEFAULT '',
  `description` VARCHAR(255) NOT NULL DEFAULT '',
  `menu_id` INTEGER NOT NULL DEFAULT 0,
  `create_id` INTEGER NOT NULL DEFAULT 0,
  `update_id` INTEGER NOT NULL DEFAULT 0,
  `created_at` DATETIME DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME DEFAULT CURRENT_TIMESTAMP,
  `deleted_at` DATETIME DEFAULT NULL,
  CONSTRAINT `uk_path_method` UNIQUE (`path`, `method`)
);

-- ------------------------------------------------------------
-- Casbin 策略表 (兼容标准 casbin gorm-adapter 字段布局, 域化多租户模型)
-- 字段语义 (关联键均为ID, 与用户名/角色code解耦, 改名不影响权限):
--   ptype = p  (策略)        : v0=sub(角色ID), v1=obj(path 或 menu:<菜单ID>), v2=act(method), v3=domain(租户ID)
--   ptype = g  (角色继承/分组): v0=用户ID, v1=角色ID, v2=domain(租户ID)
-- 域 = 租户ID 十进制字符串 ('1'=平台域); roleId 为 DB 自增跨租户唯一, 域化防撞号放串。
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `casbin_rule`;

CREATE TABLE IF NOT EXISTS `casbin_rule` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `ptype` VARCHAR(100) NOT NULL DEFAULT '',
  `v0` VARCHAR(100) NOT NULL DEFAULT '',
  `v1` VARCHAR(100) NOT NULL DEFAULT '',
  `v2` VARCHAR(100) NOT NULL DEFAULT '',
  `v3` VARCHAR(100) NOT NULL DEFAULT '',
  `v4` VARCHAR(100) NOT NULL DEFAULT '',
  `v5` VARCHAR(100) NOT NULL DEFAULT '',
  CONSTRAINT `uk_casbin_rule` UNIQUE (`ptype`,`v0`,`v1`,`v2`,`v3`,`v4`,`v5`)
);
CREATE INDEX IF NOT EXISTS `casbin_rule__idx_ptype` ON `casbin_rule` (`ptype`);

-- ------------------------------------------------------------
-- 消息通知: 主表 (系统通知 + 私信共用)
--   type=1 系统通知 (target_scope: 1=全员 / 2=指定角色 / 3=指定用户)
--   type=2 私信通知 (receiver_id 为接收人, target_scope=0)
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `biz_message`;

CREATE TABLE IF NOT EXISTS `biz_message` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `tenant_id` INTEGER NOT NULL DEFAULT 1,
  `type` INTEGER NOT NULL,
  `title` VARCHAR(128) NOT NULL,
  `content` TEXT NOT NULL,
  `level` INTEGER NOT NULL DEFAULT 1,
  `sender_id` INTEGER NOT NULL DEFAULT 0,
  `target_scope` INTEGER NOT NULL DEFAULT 0,
  `receiver_id` INTEGER NOT NULL DEFAULT 0,
  `ref_type` VARCHAR(32) NOT NULL DEFAULT '',
  `ref_id` INTEGER NOT NULL DEFAULT 0,
  `status` INTEGER NOT NULL DEFAULT 1,
  `create_id` INTEGER NOT NULL DEFAULT 0,
  `update_id` INTEGER NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `deleted_at` DATETIME DEFAULT NULL
);
CREATE INDEX IF NOT EXISTS `biz_message__idx_tenant` ON `biz_message` (`tenant_id`);
CREATE INDEX IF NOT EXISTS `biz_message__idx_type_receiver` ON `biz_message` (`type`,`receiver_id`);
CREATE INDEX IF NOT EXISTS `biz_message__idx_sender` ON `biz_message` (`sender_id`);
CREATE INDEX IF NOT EXISTS `biz_message__idx_ref` ON `biz_message` (`ref_type`,`ref_id`);

-- ------------------------------------------------------------
-- 消息通知: 系统通知定向目标 (target_scope=2/3 时使用)
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `biz_message_target`;

CREATE TABLE IF NOT EXISTS `biz_message_target` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `message_id` INTEGER NOT NULL,
  `target_type` INTEGER NOT NULL,
  `target_id` INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS `biz_message_target__idx_msg` ON `biz_message_target` (`message_id`);
CREATE INDEX IF NOT EXISTS `biz_message_target__idx_tgt` ON `biz_message_target` (`target_type`,`target_id`);

-- ------------------------------------------------------------
-- 消息通知: 已读关系 (按用户独立记录)
--   兼具 "个人删除" 场景: hidden=1 表示从该用户的收件箱视角隐藏
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `biz_message_read`;

CREATE TABLE IF NOT EXISTS `biz_message_read` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `message_id` INTEGER NOT NULL,
  `user_id` INTEGER NOT NULL,
  `read_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `hidden` INTEGER NOT NULL DEFAULT 0,
  CONSTRAINT `uk_msg_user` UNIQUE (`message_id`,`user_id`)
);
CREATE INDEX IF NOT EXISTS `biz_message_read__idx_user` ON `biz_message_read` (`user_id`);

-- ------------------------------------------------------------
-- (公告模块已移除, 由「消息通知」中的「系统通知(全员)」覆盖其使用场景)
-- ------------------------------------------------------------
-- ============================================================
-- 种子数据
-- 默认账号: admin / 123456
-- bcrypt hash for "123456" (cost=10)
-- ============================================================
INSERT OR IGNORE INTO `sys_user` (`id`,`username`,`password`,`nickname`,`status`,`must_change_pwd`) VALUES
(1, 'admin', '$2a$10$tUEhjYhhbY4OgzKvJRZZWexJRuKuaWFoKFb3U0PRnVjXpSBgvyEDK', '超级管理员', 1, 1);

INSERT OR IGNORE INTO `sys_role` (`id`,`name`,`code`,`sort`,`status`,`remark`,`data_scope`) VALUES
(1, '超级管理员', 'admin',  1, 1, '内置最高权限角色(平台超管, 仅平台租户可授予)', 1),
  (2, '普通用户',   'common', 2, 1, '示例普通角色', 5),
  (3, '租户管理员', 'tenant_admin', 3, 1, '租户管理员模板角色(创建租户时按域克隆, 域1快照即默认授权集)', 1);

-- 菜单(目录 + 仪表盘 + 个人中心 + 系统管理 + 公告)
-- 个人中心: visible=0 不在侧边栏展示 (仅从顶部头像下拉进入), 但仍在菜单管理表中可见可维护
-- 按钮权限(visible=0, type=3)
-- 消息中心 (目录 + 子菜单 + 按钮权限)
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(30, 0, '仪表盘',   2, '/dashboard',      'dashboard',               'Odometer', 'dashboard:view',   1, 1, 1),
  -- 个人中心: visible=0 不在侧边栏展示 (仅从顶部头像下拉进入), 但仍在菜单管理表中可见可维护
  (40, 0, '个人中心', 2, '/profile',        'profile',                 'User',     'profile:view',     2, 0, 1),
  (1,  0, '系统管理', 1, '/system',         'Layout',                  'Setting',  'system',          10, 1, 1),
  (2,  0, '系统监控', 1, '/monitor',        'Layout',                  'Monitor',  'monitor',         20, 1, 1),
  (3,  0, '系统工具', 1, '/tool',           'Layout',                  'Tools',    'tool',            25, 1, 1),
  (10, 1, '用户管理', 2, '/system/users',   'system/users/index',      'User',     'system:user:list', 11, 1, 1),
  (11, 1, '角色管理', 2, '/system/roles',   'system/roles/index',      'UserFilled','system:role:list', 12, 1, 1),
  (12, 1, '菜单管理', 2, '/system/menus',   'system/menus/index',      'Menu',     'system:menu:list', 13, 1, 1),
  (13, 1, 'API管理',  2, '/system/apis',    'system/apis/index',       'Connection','system:api:list', 14, 1, 1),
  -- 按钮权限(visible=0, type=3)
  (101, 10, '用户新增', 3, '', '', '', 'system:user:create', 1, 0, 1),
  (102, 10, '用户修改', 3, '', '', '', 'system:user:update', 2, 0, 1),
  (103, 10, '用户删除', 3, '', '', '', 'system:user:delete', 3, 0, 1),
  (111, 11, '角色新增', 3, '', '', '', 'system:role:create', 1, 0, 1),
  (112, 11, '角色修改', 3, '', '', '', 'system:role:update', 2, 0, 1),
  (113, 11, '角色删除', 3, '', '', '', 'system:role:delete', 3, 0, 1),
  (114, 11, '角色授权', 3, '', '', '', 'system:role:assign', 4, 0, 1),
  (121, 12, '菜单新增', 3, '', '', '', 'system:menu:create', 1, 0, 1),
  (122, 12, '菜单修改', 3, '', '', '', 'system:menu:update', 2, 0, 1),
  (123, 12, '菜单删除', 3, '', '', '', 'system:menu:delete', 3, 0, 1),
  (131, 13, 'API新增', 3, '', '', '', 'system:api:create', 1, 0, 1),
  (132, 13, 'API修改', 3, '', '', '', 'system:api:update', 2, 0, 1),
  (133, 13, 'API删除', 3, '', '', '', 'system:api:delete', 3, 0, 1),
  -- 消息中心 (目录 + 子菜单 + 按钮权限)
  (50, 0,  '消息中心',  1, '/message',         'Layout',                  'ChatDotRound', 'message',                30, 1, 1),
  (51, 50, '系统通知',  2, '/message/system',  'message/system/index',    'Bell',         'message:system:list',    31, 1, 1),
  (52, 50, '私信通知',  2, '/message/private', 'message/private/index',   'Message',      'message:private:list',   32, 1, 1),
  (511, 51, '系统通知发布', 3, '', '', '', 'message:system:send',   1, 0, 1),
  (512, 51, '系统通知删除', 3, '', '', '', 'message:system:delete', 2, 0, 1),
  (521, 52, '私信发送',     3, '', '', '', 'message:private:send',  1, 0, 1),
  (522, 52, '私信删除',     3, '', '', '', 'message:delete',        2, 0, 1);

-- API接口资源初始数据
-- 认证分组
-- 用户管理
-- 角色管理
-- 菜单管理
-- API管理
-- 消息通知
-- 历史缺漏补种 (tools/genapi -check 扫描发现: TOTP/SSE/头像/全量下拉/重置密码)
INSERT OR IGNORE INTO `sys_api` (`path`,`method`,`group_name`,`description`) VALUES
-- 认证分组
  ('/api/v1/auth/login',     'POST', '认证', '用户登录'),
  ('/api/v1/auth/refresh',   'POST', '认证', '刷新Token'),
  ('/api/v1/auth/logout',    'POST', '认证', '用户登出'),
  ('/api/v1/auth/userInfo',  'GET',  '认证', '获取当前用户信息'),
  ('/api/v1/auth/menus',     'GET',  '认证', '获取当前用户菜单'),
  ('/api/v1/auth/profile',   'GET',  '认证', '个人中心详情'),
  ('/api/v1/auth/profile',   'PUT',  '认证', '修改个人资料'),
  ('/api/v1/auth/password',  'PUT',  '认证', '修改密码'),
  ('/api/v1/auth/captcha',         'GET',  '认证', '获取图形验证码(公开)'),
  ('/api/v1/auth/register',        'POST', '认证', '用户注册(公开, 受 sys.allow_register 开关控制)'),
  ('/api/v1/auth/register/status', 'GET',  '认证', '查询注册开关(公开)'),
  -- 用户管理
  ('/api/v1/system/users',         'GET',    '用户管理', '获取用户列表'),
  ('/api/v1/system/users',         'POST',   '用户管理', '创建用户'),
  ('/api/v1/system/users/:id',     'GET',    '用户管理', '获取用户详情'),
  ('/api/v1/system/users/:id',     'PUT',    '用户管理', '更新用户'),
  ('/api/v1/system/users/:id',     'DELETE', '用户管理', '删除用户'),
  ('/api/v1/system/users/:id/roles','PUT',   '用户管理', '设置用户角色'),
  -- 角色管理
  ('/api/v1/system/roles',         'GET',    '角色管理', '获取角色列表'),
  ('/api/v1/system/roles',         'POST',   '角色管理', '创建角色'),
  ('/api/v1/system/roles/:id',     'GET',    '角色管理', '获取角色详情'),
  ('/api/v1/system/roles/:id',     'PUT',    '角色管理', '更新角色'),
  ('/api/v1/system/roles/:id',     'DELETE', '角色管理', '删除角色'),
  ('/api/v1/system/roles/:id/menus','PUT',   '角色管理', '设置角色菜单'),
  ('/api/v1/system/roles/:id/menus','GET',   '角色管理', '获取角色菜单'),
  ('/api/v1/system/roles/:id/apis','PUT',    '角色管理', '设置角色API权限'),
  ('/api/v1/system/roles/:id/apis','GET',    '角色管理', '获取角色API权限'),
  -- 菜单管理
  ('/api/v1/system/menus',         'GET',    '菜单管理', '获取菜单列表'),
  ('/api/v1/system/menus',         'POST',   '菜单管理', '创建菜单'),
  ('/api/v1/system/menus/:id',     'GET',    '菜单管理', '获取菜单详情'),
  ('/api/v1/system/menus/:id',     'PUT',    '菜单管理', '更新菜单'),
  ('/api/v1/system/menus/:id',     'DELETE', '菜单管理', '删除菜单'),
  ('/api/v1/system/menus/tree',    'GET',    '菜单管理', '获取菜单树'),
  -- API管理
  ('/api/v1/system/apis',          'GET',    'API管理', '获取API列表'),
  ('/api/v1/system/apis',          'POST',   'API管理', '创建API'),
  ('/api/v1/system/apis/:id',      'GET',    'API管理', '获取API详情'),
  ('/api/v1/system/apis/:id',      'PUT',    'API管理', '更新API'),
  ('/api/v1/system/apis/:id',      'DELETE', 'API管理', '删除API'),
  -- 消息通知
  ('/api/v1/message',                'GET',    '消息通知', '管理-消息列表'),
  ('/api/v1/message/system',         'POST',   '消息通知', '发布系统通知'),
  ('/api/v1/message/private',        'POST',   '消息通知', '发送私信'),
  ('/api/v1/message/inbox',          'GET',    '消息通知', '我的收件箱'),
  ('/api/v1/message/inbox/:id',      'GET',    '消息通知', '阅读详情(自动已读)'),
  ('/api/v1/message/inbox/:id',      'DELETE', '消息通知', '从我的收件箱中删除'),
  ('/api/v1/message/unread-count',   'GET',    '消息通知', '未读数量'),
  ('/api/v1/message/read-all',       'PUT',    '消息通知', '全部标记为已读'),
  ('/api/v1/message/:id',            'GET',    '消息通知', '消息详情'),
  ('/api/v1/message/:id',            'DELETE', '消息通知', '管理员删除消息'),
  ('/api/v1/message/:id/read',       'PUT',    '消息通知', '标记为已读'),
  -- 历史缺漏补种 (tools/genapi -check 扫描发现: TOTP/SSE/头像/全量下拉/重置密码)
  ('/api/v1/auth/avatar',                'POST', '认证',     '上传头像'),
  ('/api/v1/auth/login/totp',            'POST', '认证',     '两步验证登录'),
  ('/api/v1/auth/public-key',            'GET',  '认证',     '获取登录加密公钥'),
  ('/api/v1/auth/totp/disable',          'PUT',  '认证',     '解绑两步验证'),
  ('/api/v1/auth/totp/enable',           'PUT',  '认证',     '绑定两步验证'),
  ('/api/v1/auth/totp/setup',            'GET',  '认证',     '生成两步验证密钥'),
  ('/api/v1/message/events',             'GET',  '消息通知', '消息事件流(SSE)'),
  ('/api/v1/system/apis/all',            'GET',  'API管理',  '全量API'),
  ('/api/v1/system/roles/all',           'GET',  '角色管理', '全量角色'),
  ('/api/v1/system/users/{id}/password', 'PUT',  '用户管理', '重置密码');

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
INSERT OR IGNORE INTO `casbin_rule` (`ptype`,`v0`,`v1`,`v2`,`v3`,`v4`,`v5`) VALUES
-- g 策略: 用户1(admin) 属于角色1(admin, 平台超管), 域1
  ('g', '1', '1', '1', '', '', ''),
  -- p 策略: common 角色菜单权限(仪表盘 + 个人中心 + 消息中心), 域1
  ('p', '2', 'menu:30', 'access', '1', '', ''),
  ('p', '2', 'menu:40', 'access', '1', '', ''),
  ('p', '2', 'menu:50', 'access', '1', '', ''),
  ('p', '2', 'menu:52', 'access', '1', '', ''),
  ('p', '2', 'menu:521', 'access', '1', '', ''),
  ('p', '2', 'menu:522', 'access', '1', '', ''),
  -- p 策略: common 角色API权限, 域1
  ('p', '2', '/api/v1/auth/*', '*', '1', '', ''),
  -- p 策略: common 消息通知 (收件箱 + 标记已读 + 发送私信 + 个人删除), 域1
  ('p', '2', '/api/v1/message/inbox',         'GET',    '1', '', ''),
  ('p', '2', '/api/v1/message/inbox/*',       'GET',    '1', '', ''),
  ('p', '2', '/api/v1/message/inbox/*',       'DELETE', '1', '', ''),
  ('p', '2', '/api/v1/message/unread-count',  'GET',    '1', '', ''),
  ('p', '2', '/api/v1/message/read-all',      'PUT',    '1', '', ''),
  ('p', '2', '/api/v1/message/*/read',        'PUT',    '1', '', ''),
  ('p', '2', '/api/v1/system/users',          'GET',    '1', '', ''),
  ('p', '2', '/api/v1/message/private',       'POST',   '1', '', ''),
  -- p 策略: tenant_admin 模板角色(id=3)菜单权限 —— 基础协作包闭包 (域1快照):
  -- 30仪表盘/40个人中心/50消息中心(51,52+按钮)/15文件管理/10用户/11角色/60组织/9040岗位
  ('p', '3', 'menu:30', 'access', '1', '', ''),
  ('p', '3', 'menu:40', 'access', '1', '', ''),
  ('p', '3', 'menu:50', 'access', '1', '', ''),
  ('p', '3', 'menu:51', 'access', '1', '', ''),
  ('p', '3', 'menu:52', 'access', '1', '', ''),
  ('p', '3', 'menu:511', 'access', '1', '', ''),
  ('p', '3', 'menu:512', 'access', '1', '', ''),
  ('p', '3', 'menu:521', 'access', '1', '', ''),
  ('p', '3', 'menu:522', 'access', '1', '', ''),
  ('p', '3', 'menu:15', 'access', '1', '', ''),
  ('p', '3', 'menu:151', 'access', '1', '', ''),
  ('p', '3', 'menu:152', 'access', '1', '', ''),
  ('p', '3', 'menu:10', 'access', '1', '', ''),
  ('p', '3', 'menu:101', 'access', '1', '', ''),
  ('p', '3', 'menu:102', 'access', '1', '', ''),
  ('p', '3', 'menu:103', 'access', '1', '', ''),
  ('p', '3', 'menu:11', 'access', '1', '', ''),
  ('p', '3', 'menu:111', 'access', '1', '', ''),
  ('p', '3', 'menu:112', 'access', '1', '', ''),
  ('p', '3', 'menu:113', 'access', '1', '', ''),
  ('p', '3', 'menu:114', 'access', '1', '', ''),
  ('p', '3', 'menu:60', 'access', '1', '', ''),
  ('p', '3', 'menu:601', 'access', '1', '', ''),
  ('p', '3', 'menu:602', 'access', '1', '', ''),
  ('p', '3', 'menu:603', 'access', '1', '', ''),
  ('p', '3', 'menu:9040', 'access', '1', '', ''),
  ('p', '3', 'menu:9350', 'access', '1', '', ''),
  ('p', '3', 'menu:9351', 'access', '1', '', ''),
  ('p', '3', 'menu:9041', 'access', '1', '', ''),
  ('p', '3', 'menu:9042', 'access', '1', '', ''),
  ('p', '3', 'menu:9043', 'access', '1', '', ''),
  -- p 策略: tenant_admin 模板角色 API 权限 (menu_id ∈ 授权集闭包的接口), 域1
  ('p', '3', '/api/v1/system/users',              'GET',    '1', '', ''),
  ('p', '3', '/api/v1/system/users',              'POST',   '1', '', ''),
  ('p', '3', '/api/v1/system/users/:id',          'GET',    '1', '', ''),
  ('p', '3', '/api/v1/system/users/:id',          'PUT',    '1', '', ''),
  ('p', '3', '/api/v1/system/users/:id',          'DELETE', '1', '', ''),
  ('p', '3', '/api/v1/system/users/:id/roles',    'PUT',    '1', '', ''),
  ('p', '3', '/api/v1/system/users/{id}/password','PUT',    '1', '', ''),
  ('p', '3', '/api/v1/system/users/export',       'GET',    '1', '', ''),
  ('p', '3', '/api/v1/system/users/import',       'POST',   '1', '', ''),
  ('p', '3', '/api/v1/system/users/import-template', 'GET', '1', '', ''),
  ('p', '3', '/api/v1/system/roles',              'GET',    '1', '', ''),
  ('p', '3', '/api/v1/system/roles',              'POST',   '1', '', ''),
  ('p', '3', '/api/v1/system/roles/all',          'GET',    '1', '', ''),
  ('p', '3', '/api/v1/system/roles/:id',          'GET',    '1', '', ''),
  ('p', '3', '/api/v1/system/roles/:id',          'PUT',    '1', '', ''),
  ('p', '3', '/api/v1/system/roles/:id',          'DELETE', '1', '', ''),
  ('p', '3', '/api/v1/system/roles/:id/menus',    'PUT',    '1', '', ''),
  ('p', '3', '/api/v1/system/roles/:id/menus',    'GET',    '1', '', ''),
  ('p', '3', '/api/v1/system/roles/:id/apis',     'PUT',    '1', '', ''),
  ('p', '3', '/api/v1/system/roles/:id/apis',     'GET',    '1', '', ''),
  ('p', '3', '/api/v1/system/menus/tree',        'GET',    '1', '', ''),
  ('p', '3', '/api/v1/system/apis/all',          'GET',    '1', '', ''),
  ('p', '3', '/api/v1/system/configs',           'GET',    '1', '', ''),
  ('p', '3', '/api/v1/system/configs',           'POST',   '1', '', ''),
  ('p', '3', '/api/v1/system/configs/:id',       'PUT',    '1', '', ''),
  ('p', '3', '/api/v1/system/orgs',               'GET',    '1', '', ''),
  ('p', '3', '/api/v1/system/orgs',               'POST',   '1', '', ''),
  ('p', '3', '/api/v1/system/orgs/:id',           'GET',    '1', '', ''),
  ('p', '3', '/api/v1/system/orgs/:id',           'PUT',    '1', '', ''),
  ('p', '3', '/api/v1/system/orgs/:id',           'DELETE', '1', '', ''),
  ('p', '3', '/api/v1/system/orgs/tree',          'GET',    '1', '', ''),
  ('p', '3', '/api/v1/system/posts',              'GET',    '1', '', ''),
  ('p', '3', '/api/v1/system/posts/all',          'GET',    '1', '', ''),
  ('p', '3', '/api/v1/system/posts',              'POST',   '1', '', ''),
  ('p', '3', '/api/v1/system/posts/{id}',         'PUT',    '1', '', ''),
  ('p', '3', '/api/v1/system/posts/{id}',         'DELETE', '1', '', ''),
  ('p', '3', '/api/v1/system/posts/{id}/members', 'GET',    '1', '', ''),
  ('p', '3', '/api/v1/system/posts/{id}/members', 'POST',   '1', '', ''),
  ('p', '3', '/api/v1/system/posts/members/{relId}', 'DELETE', '1', '', ''),
  ('p', '3', '/api/v1/system/files',              'GET',    '1', '', ''),
  ('p', '3', '/api/v1/system/files/upload',       'POST',   '1', '', ''),
  ('p', '3', '/api/v1/system/files/presign',      'POST',   '1', '', ''),
  ('p', '3', '/api/v1/system/files/presign/confirm', 'POST', '1', '', ''),
  ('p', '3', '/api/v1/system/files/:id',          'DELETE', '1', '', ''),
  ('p', '3', '/api/v1/message',                   'GET',    '1', '', ''),
  ('p', '3', '/api/v1/message/system',            'POST',   '1', '', ''),
  ('p', '3', '/api/v1/message/:id',               'GET',    '1', '', ''),
  ('p', '3', '/api/v1/message/:id',               'DELETE', '1', '', ''),
  ('p', '3', '/api/v1/message/inbox',             'GET',    '1', '', ''),
  ('p', '3', '/api/v1/message/inbox/:id',         'GET',    '1', '', ''),
  ('p', '3', '/api/v1/message/inbox/:id',         'DELETE', '1', '', ''),
  ('p', '3', '/api/v1/message/unread-count',      'GET',    '1', '', ''),
  ('p', '3', '/api/v1/message/read-all',          'PUT',    '1', '', ''),
  ('p', '3', '/api/v1/message/*/read',            'PUT',    '1', '', ''),
  ('p', '3', '/api/v1/message/private',           'POST',   '1', '', '');

-- 租户应用授权集种子 (§7.1): 平台租户(id=1)整体豁免, 此处种子为默认模板快照
-- (基础协作包目录/页面级, 按钮随父闭包), 供创建向导预览与扩缩联动参照。
INSERT OR IGNORE INTO `sys_tenant_menu` (`tenant_id`,`menu_id`) VALUES
(1, 30), (1, 40), (1, 50), (1, 51), (1, 52),
  (1, 15), (1, 10), (1, 11), (1, 60), (1, 9040), (1, 9350);

-- ------------------------------------------------------------
-- 操作日志: 由中间件自动写入, 记录 POST/PUT/DELETE 操作(含成功/失败/未授权)
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `sys_audit_log`;

CREATE TABLE IF NOT EXISTS `sys_audit_log` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `tenant_id` INTEGER NOT NULL DEFAULT 1,
  `user_id` INTEGER NOT NULL DEFAULT 0,
  `username` VARCHAR(64) NOT NULL DEFAULT '',
  `action` VARCHAR(64) NOT NULL DEFAULT '',
  `resource` VARCHAR(64) NOT NULL DEFAULT '',
  `resource_id` VARCHAR(64) NOT NULL DEFAULT '',
  `method` VARCHAR(10) NOT NULL DEFAULT '',
  `path` VARCHAR(255) NOT NULL DEFAULT '',
  `status_code` INT NOT NULL DEFAULT 0,
  `code` INT NOT NULL DEFAULT 0,
  `message` VARCHAR(512) NOT NULL DEFAULT '',
  `duration_ms` INT NOT NULL DEFAULT 0,
  `request_id` VARCHAR(64) NOT NULL DEFAULT '',
  `detail` TEXT NOT NULL,
  `ip` VARCHAR(64) NOT NULL DEFAULT '',
  `user_agent` VARCHAR(512) NOT NULL DEFAULT '',
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS `sys_audit_log__idx_tenant` ON `sys_audit_log` (`tenant_id`);
CREATE INDEX IF NOT EXISTS `sys_audit_log__idx_user` ON `sys_audit_log` (`user_id`);
CREATE INDEX IF NOT EXISTS `sys_audit_log__idx_action` ON `sys_audit_log` (`action`);
CREATE INDEX IF NOT EXISTS `sys_audit_log__idx_resource` ON `sys_audit_log` (`resource`);
CREATE INDEX IF NOT EXISTS `sys_audit_log__idx_created` ON `sys_audit_log` (`created_at`);
CREATE INDEX IF NOT EXISTS `sys_audit_log__idx_code` ON `sys_audit_log` (`code`);

-- ------------------------------------------------------------
-- 接口日志: 由中间件自动写入, 全方法访问流水 (GET 查询亦留痕),
-- 超过耗时阈值 (accessLog.slowMs) 打慢接口标记; 与操作日志互补 ——
-- 操作日志只记写操作并带脱敏请求体, 本表记"谁在什么时候调了什么接口、多快"。
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `sys_access_log`;

CREATE TABLE IF NOT EXISTS `sys_access_log` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `tenant_id` INTEGER NOT NULL DEFAULT 1,
  `user_id` INTEGER NOT NULL DEFAULT 0,
  `username` VARCHAR(64) NOT NULL DEFAULT '',
  `method` VARCHAR(10) NOT NULL DEFAULT '',
  `path` VARCHAR(255) NOT NULL DEFAULT '',
  `query` VARCHAR(512) NOT NULL DEFAULT '',
  `status_code` INT NOT NULL DEFAULT 0,
  `code` INT NOT NULL DEFAULT 0,
  `duration_ms` INT NOT NULL DEFAULT 0,
  `slow` INTEGER NOT NULL DEFAULT 0,
  `request_id` VARCHAR(64) NOT NULL DEFAULT '',
  `ip` VARCHAR(64) NOT NULL DEFAULT '',
  `user_agent` VARCHAR(512) NOT NULL DEFAULT '',
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS `sys_access_log__idx_tenant` ON `sys_access_log` (`tenant_id`);
CREATE INDEX IF NOT EXISTS `sys_access_log__idx_user` ON `sys_access_log` (`user_id`);
CREATE INDEX IF NOT EXISTS `sys_access_log__idx_path` ON `sys_access_log` (`path`);
CREATE INDEX IF NOT EXISTS `sys_access_log__idx_slow` ON `sys_access_log` (`slow`);
CREATE INDEX IF NOT EXISTS `sys_access_log__idx_created` ON `sys_access_log` (`created_at`);

-- ------------------------------------------------------------
-- 字典类型主表
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `sys_dict_type`;

CREATE TABLE IF NOT EXISTS `sys_dict_type` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `type_code` VARCHAR(64) NOT NULL,
  `type_name` VARCHAR(128) NOT NULL,
  `status` INTEGER NOT NULL DEFAULT 1,
  `remark` VARCHAR(255) NOT NULL DEFAULT '',
  `create_id` INTEGER NOT NULL DEFAULT 0,
  `update_id` INTEGER NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `deleted_at` DATETIME DEFAULT NULL,
  CONSTRAINT `uk_type_code` UNIQUE (`type_code`)
);

-- ------------------------------------------------------------
-- 字典数据子表
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `sys_dict_data`;

CREATE TABLE IF NOT EXISTS `sys_dict_data` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `type_id` INTEGER NOT NULL,
  `dict_label` VARCHAR(128) NOT NULL,
  `dict_value` VARCHAR(255) NOT NULL DEFAULT '',
  `sort` INT NOT NULL DEFAULT 0,
  `status` INTEGER NOT NULL DEFAULT 1,
  `remark` VARCHAR(255) NOT NULL DEFAULT '',
  `create_id` INTEGER NOT NULL DEFAULT 0,
  `update_id` INTEGER NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `deleted_at` DATETIME DEFAULT NULL
);
CREATE INDEX IF NOT EXISTS `sys_dict_data__idx_type` ON `sys_dict_data` (`type_id`);
CREATE INDEX IF NOT EXISTS `sys_dict_data__idx_sort` ON `sys_dict_data` (`sort`);

-- ------------------------------------------------------------
-- 文件管理
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `sys_file`;

CREATE TABLE IF NOT EXISTS `sys_file` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `tenant_id` INTEGER NOT NULL DEFAULT 1,
  `name` VARCHAR(255) NOT NULL DEFAULT '',
  `original_name` VARCHAR(255) NOT NULL DEFAULT '',
  `path` VARCHAR(512) NOT NULL DEFAULT '',
  `url` VARCHAR(512) NOT NULL DEFAULT '',
  `size` INTEGER NOT NULL DEFAULT 0,
  `mime_type` VARCHAR(128) NOT NULL DEFAULT '',
  `extension` VARCHAR(32) NOT NULL DEFAULT '',
  `user_id` INTEGER NOT NULL DEFAULT 0,
  `create_id` INTEGER NOT NULL DEFAULT 0,
  `update_id` INTEGER NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `deleted_at` DATETIME DEFAULT NULL
);
CREATE INDEX IF NOT EXISTS `sys_file__idx_tenant_user` ON `sys_file` (`tenant_id`, `user_id`);
CREATE INDEX IF NOT EXISTS `sys_file__idx_ext` ON `sys_file` (`extension`);

-- ------------------------------------------------------------
-- 新模块种子数据: 字典管理 / 文件管理 / 操作日志
-- ------------------------------------------------------------
-- 操作日志挂在系统监控目录下 (id=2)
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(14, 1, '字典管理', 2, '/system/dicts', 'system/dicts/index', 'List', 'system:dict:list', 15, 1, 1),
  (15, 1, '文件管理', 2, '/system/files', 'system/files/index', 'FolderOpened', 'system:file:list', 16, 1, 1),
  -- 操作日志挂在系统监控目录下 (id=2)
  (16, 2, '操作日志', 2, '/system/audit-logs', 'system/audit-logs/index', 'Timer', 'system:audit-log:list', 4, 1, 1);

-- 接口日志 (全量访问流水 + 慢接口标记) 挂在系统监控目录下 (id=2)
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(24, 2, '接口日志', 2, '/system/access-logs', 'system/access-logs/index', 'Histogram', 'system:access-log:list', 6, 1, 1);

-- 按钮权限
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(141, 14, '字典新增', 3, '', '', '', 'system:dict:create', 1, 0, 1),
  (142, 14, '字典修改', 3, '', '', '', 'system:dict:update', 2, 0, 1),
  (143, 14, '字典删除', 3, '', '', '', 'system:dict:delete', 3, 0, 1),
  (151, 15, '文件上传', 3, '', '', '', 'system:file:upload', 1, 0, 1),
  (152, 15, '文件删除', 3, '', '', '', 'system:file:delete', 2, 0, 1);

-- 新 API 资源
-- 字典类型管理
-- 字典数据项管理
-- 兼容: 全量字典数据
-- 文件管理
INSERT OR IGNORE INTO `sys_api` (`path`,`method`,`group_name`,`description`) VALUES
('/api/v1/system/audit-logs',    'GET',    '操作日志', '操作日志列表'),
  ('/api/v1/system/access-logs',   'GET',    '接口日志', '接口日志列表(全方法访问流水+慢接口标记)'),
  -- 字典类型管理
  ('/api/v1/system/dict-types',         'GET',    '字典管理', '字典类型列表'),
  ('/api/v1/system/dict-types',         'POST',   '字典管理', '新增字典类型'),
  ('/api/v1/system/dict-types/all',     'GET',    '字典管理', '字典类型全量'),
  ('/api/v1/system/dict-types/:id',     'PUT',    '字典管理', '修改字典类型'),
  ('/api/v1/system/dict-types/:id',     'DELETE', '字典管理', '删除字典类型'),
  -- 字典数据项管理
  ('/api/v1/system/dict-types/:typeId/items',       'GET',    '字典管理', '字典数据项列表'),
  ('/api/v1/system/dict-types/:typeId/items',       'POST',   '字典管理', '新增字典数据项'),
  ('/api/v1/system/dict-types/:typeId/items/:id',   'PUT',    '字典管理', '修改字典数据项'),
  ('/api/v1/system/dict-types/:typeId/items/:id',   'DELETE', '字典管理', '删除字典数据项'),
  ('/api/v1/system/dict-types/:typeId/items/sort',  'PUT',    '字典管理', '批量排序字典数据项'),
  -- 兼容: 全量字典数据
  ('/api/v1/system/dicts/all',     'GET',    '字典管理', '字典全量(按类型分组)'),
  -- 文件管理
  ('/api/v1/system/files',               'GET',    '文件管理', '文件列表'),
  ('/api/v1/system/files/upload',        'POST',   '文件管理', '上传文件(服务端中转)'),
  ('/api/v1/system/files/presign',       'POST',   '文件管理', '获取预签名上传地址(S3存储)'),
  ('/api/v1/system/files/presign/confirm','POST',  '文件管理', '预签名上传确认'),
  ('/api/v1/system/files/:id',           'DELETE', '文件管理', '删除文件');

-- ============================================================
-- 全局配置
-- ============================================================
DROP TABLE IF EXISTS `sys_config`;

CREATE TABLE IF NOT EXISTS `sys_config` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `tenant_id` INTEGER NOT NULL DEFAULT 1,
  `config_key` VARCHAR(128) NOT NULL,
  `config_value` TEXT NOT NULL,
  `config_type` INTEGER NOT NULL DEFAULT 0,
  `name` VARCHAR(128) NOT NULL DEFAULT '',
  `remark` VARCHAR(255) NOT NULL DEFAULT '',
  `status` INTEGER NOT NULL DEFAULT 1,
  `sort` INT NOT NULL DEFAULT 0,
  `create_id` INTEGER NOT NULL DEFAULT 0,
  `update_id` INTEGER NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `deleted_at` DATETIME DEFAULT NULL,
  CONSTRAINT `uk_tenant_key` UNIQUE (`tenant_id`, `config_key`)
);
CREATE INDEX IF NOT EXISTS `sys_config__idx_status` ON `sys_config` (`status`);

-- 初始种子数据
INSERT OR IGNORE INTO `sys_config` (`config_key`,`config_value`,`config_type`,`name`,`remark`,`sort`) VALUES
('sys.name',        'Hinay Admin',        0, '系统名称',   '显示在登录页和浏览器标题', 1),
  ('sys.logo',        '',                   0, '系统Logo',   'Logo图片URL',              2),
  ('sys.copyright',   '© 2026 Hinay',       0, '版权信息',   '页脚版权文字',              3),
  ('sys.allow_register', 'false',           2, '开放注册',   '是否允许新用户自行注册',    4),
  ('sys.captcha_enable', 'true',            2, '登录验证码', '登录/注册页图形验证码开关', 5);

-- 文件存储配置 (internal/storage): local=本地磁盘(默认, /upload 静态服务),
-- s3=S3兼容对象存储(MinIO/AWS S3/阿里云OSS/腾讯云COS, AWS SDK 统一接入)。
-- s3 模式下上传/下载默认走预签名接口: 文件直传对象存储不经应用服务器,
-- 下载地址为带有效期的预签名 GET URL; 切换存储类型后需重启应用生效。
INSERT OR IGNORE INTO `sys_config` (`config_key`,`config_value`,`config_type`,`name`,`remark`,`sort`) VALUES
('file.storage.type',           'local',    0, '文件存储类型',     'local=本地磁盘, s3=S3兼容对象存储(MinIO/S3/OSS/COS)', 10),
  ('file.storage.bucket',         '',         0, '对象存储Bucket',  'S3模式的桶名',                            11),
  ('file.storage.endpoint',       '',         0, '对象存储Endpoint', '如 http://minio:9000 或 https://s3.apsoutheast-1.amazonaws.com, 留空用SDK默认', 12),
  ('file.storage.region',         'us-east-1',0, '对象存储Region',  'MinIO 默认 us-east-1',                     13),
  ('file.storage.access_key',     '',         0, '对象存储AccessKey', '访问密钥ID(出参自动脱敏)',               14),
  ('file.storage.secret_key',     '',         0, '对象存储SecretKey', '访问密钥Secret(出参自动脱敏)',           15),
  ('file.storage.path_style',     'true',     2, '路径风格寻址',     'MinIO/OSS/COS 需开启; AWS S3 官方Endpoint可关闭', 16),
  ('file.storage.presign_expire', '60',       1, '预签名有效期(分)', 'S3模式下载/预览链接的有效期(分钟)',        17);

-- webhook 为广播渠道 (每条系统通知投递一次到配置的群)。
INSERT OR IGNORE INTO `sys_config` (`config_key`,`config_value`,`config_type`,`name`,`remark`,`sort`) VALUES
('notify.email.enable',             'false', 2, '邮件通知开关',      '开启后系统通知异步投递到目标用户邮箱',                 20),
  ('notify.email.host',               '',      0, 'SMTP服务器',       '如 smtp.exmail.qq.com',                               21),
  ('notify.email.port',               '465',   1, 'SMTP端口',         '465=隐式TLS, 587/25=自动尝试STARTTLS',                22),
  ('notify.email.username',           '',      0, 'SMTP账号',         '认证用户名, 内网中继可留空',                           23),
  ('notify.email.password',           '',      0, 'SMTP密码',         '认证密码或授权码(出参自动脱敏)',                       24),
  ('notify.email.from',               '',      0, '发件人地址',       '如 no-reply@example.com',                              25),
  ('notify.webhook.dingtalk.enable',  'false', 2, '钉钉机器人开关',   '开启后系统通知投递到钉钉群机器人',                     26),
  ('notify.webhook.dingtalk.url',     '',      0, '钉钉Webhook地址',  'https://oapi.dingtalk.com/robot/send?access_token=…',  27),
  ('notify.webhook.dingtalk.secret',  '',      0, '钉钉加签密钥',     '机器人安全设置选"加签"时的 SEC 开头密钥, 可空(出参自动脱敏)', 28),
  ('notify.webhook.wecom.enable',     'false', 2, '企微机器人开关',   '开启后系统通知投递到企业微信群机器人',                 29),
  ('notify.webhook.wecom.url',        '',      0, '企微Webhook地址',  'https://qyapi.weixin.qq.com/cgi-bin/webhook/send?key=…', 30);

-- 短信服务配置 (internal/sms, 找回密码验证码): provider 空或未识别=短信未启用。
-- 模板须为验证码模板 (单变量 code); 阿里云模板参数 {"code":"123456"}, 腾讯云按序 ["123456"]。
INSERT OR IGNORE INTO `sys_config` (`config_key`,`config_value`,`config_type`,`name`,`remark`,`sort`) VALUES
('sms.provider',               '',      0, '短信服务商',       'aliyun / tencent, 留空=未启用',                     35),
  ('sms.sign_name',              '',      0, '短信签名',         '控制台报备的签名',                                   36),
  ('sms.template_id',            '',      0, '短信模板ID',       '阿里云 TemplateCode / 腾讯云 TemplateId',            37),
  ('sms.aliyun.access_key_id',   '',      0, '阿里云AccessKeyID', 'RAM 用户密钥(出参自动脱敏)',                        38),
  ('sms.aliyun.access_key_secret','',     0, '阿里云AccessKeySecret', 'RAM 用户密钥 Secret(出参自动脱敏)',              39),
  ('sms.tencent.secret_id',      '',      0, '腾讯云SecretId',   'TC3 密钥 ID(出参自动脱敏)',                          40),
  ('sms.tencent.secret_key',     '',      0, '腾讯云SecretKey',  'TC3 密钥 Key(出参自动脱敏)',                         41),
  ('sms.tencent.sdk_app_id',     '',      0, '腾讯云SdkAppId',   '短信应用 ID',                                        42);

-- 菜单: 全局配置 (挂在系统管理目录下, id=1)
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(17, 1, '全局配置', 2, '/system/configs', 'system/configs/index', 'Tools', 'system:config:list', 17, 1, 1);

-- 按钮权限
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(171, 17, '配置新增', 3, '', '', '', 'system:config:create', 1, 0, 1),
  (172, 17, '配置修改', 3, '', '', '', 'system:config:update', 2, 0, 1),
  (173, 17, '配置删除', 3, '', '', '', 'system:config:delete', 3, 0, 1);

-- API 资源
INSERT OR IGNORE INTO `sys_api` (`path`,`method`,`group_name`,`description`) VALUES
('/api/v1/system/configs',      'GET',    '全局配置', '配置列表'),
  ('/api/v1/system/configs',      'POST',   '全局配置', '新增配置'),
  ('/api/v1/system/configs/all',  'GET',    '全局配置', '全部启用配置(前端使用)'),
  ('/api/v1/system/configs/:id',  'PUT',    '全局配置', '修改配置'),
  ('/api/v1/system/configs/:id',  'DELETE', '全局配置', '删除配置');

-- ============================================================
-- 组织机构管理
-- ============================================================
-- 菜单: 组织机构 (挂在系统管理目录下, id=1)
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(60, 1, '组织机构', 2, '/system/orgs', 'system/orgs/index', 'OfficeBuilding', 'system:org:list', 10, 1, 1);

-- 按钮权限
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(601, 60, '组织新增', 3, '', '', '', 'system:org:create', 1, 0, 1),
  (602, 60, '组织修改', 3, '', '', '', 'system:org:update', 2, 0, 1),
  (603, 60, '组织删除', 3, '', '', '', 'system:org:delete', 3, 0, 1);

-- API 资源
INSERT OR IGNORE INTO `sys_api` (`path`,`method`,`group_name`,`description`) VALUES
('/api/v1/system/orgs',      'GET',    '组织机构', '组织列表/树'),
  ('/api/v1/system/orgs',      'POST',   '组织机构', '创建组织'),
  ('/api/v1/system/orgs/:id',  'GET',    '组织机构', '组织详情'),
  ('/api/v1/system/orgs/:id',  'PUT',    '组织机构', '更新组织'),
  ('/api/v1/system/orgs/:id',  'DELETE', '组织机构', '删除组织'),
  ('/api/v1/system/orgs/tree', 'GET',    '组织机构', '组织树');

-- ============================================================
-- 登录日志
-- ============================================================
DROP TABLE IF EXISTS `sys_login_log`;

CREATE TABLE IF NOT EXISTS `sys_login_log` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `tenant_id` INTEGER NOT NULL DEFAULT 1,
  `user_id` INTEGER NOT NULL DEFAULT 0,
  `username` VARCHAR(64) NOT NULL DEFAULT '',
  `status` INTEGER NOT NULL DEFAULT 0,
  `message` VARCHAR(255) NOT NULL DEFAULT '',
  `ip` VARCHAR(64) NOT NULL DEFAULT '',
  `user_agent` VARCHAR(512) NOT NULL DEFAULT '',
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS `sys_login_log__idx_tenant` ON `sys_login_log` (`tenant_id`);
CREATE INDEX IF NOT EXISTS `sys_login_log__idx_user` ON `sys_login_log` (`user_id`);
CREATE INDEX IF NOT EXISTS `sys_login_log__idx_username` ON `sys_login_log` (`username`);
CREATE INDEX IF NOT EXISTS `sys_login_log__idx_status` ON `sys_login_log` (`status`);
CREATE INDEX IF NOT EXISTS `sys_login_log__idx_created` ON `sys_login_log` (`created_at`);

-- 菜单: 登录日志 (挂在系统监控目录下, id=2)
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(18, 2, '登录日志', 2, '/system/login-logs', 'system/login-logs/index', 'Key', 'system:login-log:list', 3, 1, 1);

-- 按钮权限
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(181, 18, '登录日志删除', 3, '', '', '', 'system:login-log:delete', 1, 0, 1);

-- API 资源
INSERT OR IGNORE INTO `sys_api` (`path`,`method`,`group_name`,`description`) VALUES
('/api/v1/system/login-logs',      'GET',    '登录日志', '登录日志列表'),
  ('/api/v1/system/login-logs/:id',  'DELETE', '登录日志', '删除登录日志');

-- ============================================================
-- 在线用户
-- ============================================================
-- 会话数据存 Redis (hinay:online:sessions), 无需建表。
-- 菜单: 在线用户 (挂在系统监控目录下, id=2; 图标改 View 避免与目录图标重复)
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(19, 2, '在线用户', 2, '/system/online', 'system/online/index', 'View', 'system:online:list', 1, 1, 1);

-- 按钮权限
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(191, 19, '强制下线', 3, '', '', '', 'system:online:kick', 1, 0, 1);

-- API 资源
INSERT OR IGNORE INTO `sys_api` (`path`,`method`,`group_name`,`description`) VALUES
('/api/v1/system/online',     'GET',    '在线用户', '在线用户列表'),
  ('/api/v1/system/online/:id', 'DELETE', '在线用户', '强制下线');

-- ============================================================
-- 定时任务
-- ============================================================
DROP TABLE IF EXISTS `sys_job`;

CREATE TABLE IF NOT EXISTS `sys_job` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `tenant_id` INTEGER NOT NULL DEFAULT 1,
  `name` VARCHAR(64) NOT NULL,
  `handler` VARCHAR(128) NOT NULL,
  `cron_expr` VARCHAR(64) NOT NULL,
  `params` VARCHAR(512) NOT NULL DEFAULT '',
  `concurrent_policy` VARCHAR(16) NOT NULL DEFAULT 'allow',
  `status` INTEGER NOT NULL DEFAULT 0,
  `remark` VARCHAR(255) NOT NULL DEFAULT '',
  `create_id` INTEGER NOT NULL DEFAULT 0,
  `update_id` INTEGER NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `deleted_at` DATETIME DEFAULT NULL
);
CREATE INDEX IF NOT EXISTS `sys_job__idx_tenant` ON `sys_job` (`tenant_id`);
CREATE INDEX IF NOT EXISTS `sys_job__idx_status` ON `sys_job` (`status`);

DROP TABLE IF EXISTS `sys_job_log`;

CREATE TABLE IF NOT EXISTS `sys_job_log` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `tenant_id` INTEGER NOT NULL DEFAULT 1,
  `job_id` INTEGER NOT NULL DEFAULT 0,
  `job_name` VARCHAR(64) NOT NULL DEFAULT '',
  `handler` VARCHAR(128) NOT NULL DEFAULT '',
  `params` VARCHAR(512) NOT NULL DEFAULT '',
  `status` INTEGER NOT NULL DEFAULT 0,
  `output` VARCHAR(1024) NOT NULL DEFAULT '',
  `duration_ms` INT NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS `sys_job_log__idx_tenant` ON `sys_job_log` (`tenant_id`);
CREATE INDEX IF NOT EXISTS `sys_job_log__idx_job` ON `sys_job_log` (`job_id`);
CREATE INDEX IF NOT EXISTS `sys_job_log__idx_created` ON `sys_job_log` (`created_at`);

-- 菜单: 定时任务 (挂在系统监控目录下, id=2)
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(20, 2, '定时任务', 2, '/system/jobs', 'system/jobs/index', 'AlarmClock', 'system:job:list', 2, 1, 1);

-- 按钮权限
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(201, 20, '任务新增', 3, '', '', '', 'system:job:create', 1, 0, 1),
  (202, 20, '任务修改', 3, '', '', '', 'system:job:update', 2, 0, 1),
  (203, 20, '任务删除', 3, '', '', '', 'system:job:delete', 3, 0, 1),
  (204, 20, '任务启停', 3, '', '', '', 'system:job:status', 4, 0, 1),
  (205, 20, '立即执行', 3, '', '', '', 'system:job:run', 5, 0, 1),
  (206, 20, '执行日志', 3, '', '', '', 'system:job:log', 6, 0, 1);

-- API 资源
INSERT OR IGNORE INTO `sys_api` (`path`,`method`,`group_name`,`description`) VALUES
('/api/v1/system/jobs',              'GET',    '定时任务', '任务列表'),
  ('/api/v1/system/jobs',              'POST',   '定时任务', '新增任务'),
  ('/api/v1/system/jobs/:id',          'PUT',    '定时任务', '修改任务'),
  ('/api/v1/system/jobs/:id',          'DELETE', '定时任务', '删除任务'),
  ('/api/v1/system/jobs/:id/status',   'PUT',    '定时任务', '启动/暂停任务'),
  ('/api/v1/system/jobs/:id/run',      'POST',   '定时任务', '立即执行一次'),
  ('/api/v1/system/jobs/logs',         'GET',    '定时任务', '执行日志列表'),
  ('/api/v1/system/jobs/handlers',     'GET',    '定时任务', '已注册处理器列表');

-- 不种 Casbin 菜单策略: 超管走 IsAdmin 全量菜单路径可见,
-- API 侧另有 contextx.IsAdmin 硬校验, 非超管即使被分配菜单也调不通接口)
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(22, 2, '服务器监控', 2, '/system/monitor', 'system/monitor/index', 'Cpu', 'monitor:server:list', 5, 1, 1);

-- API 资源 (纯查看页, 无按钮权限)
INSERT OR IGNORE INTO `sys_api` (`path`,`method`,`group_name`,`description`) VALUES
('/api/v1/system/monitor/server', 'GET', '服务器监控', '服务器指标(CPU/内存/磁盘/Go运行时, 仅超管)'),
  ('/api/v1/system/monitor/mysql',  'GET', '服务器监控', 'MySQL运行状态(仅超管)'),
  ('/api/v1/system/monitor/redis',  'GET', '服务器监控', 'Redis运行状态(仅超管)');

-- 前端 dev 由 nitro.devProxy 转发, 生产部署需在 nginx 将 /swagger 与
-- /api.json 反代到后端 (与 /api 同理), 或在 config.yaml 关闭 swaggerPath。
-- ============================================================
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(23, 3, '接口文档', 2, '/system/swagger', 'system/swagger/index', 'Document', 'system:swagger:list', 2, 1, 1);

-- ============================================================
-- Excel 导入导出 (用户模块示例)
-- ============================================================
INSERT OR IGNORE INTO `sys_api` (`path`,`method`,`group_name`,`description`) VALUES
('/api/v1/system/users/export',           'GET',  '用户管理', '用户列表导出'),
  ('/api/v1/system/users/import',           'POST', '用户管理', '用户导入'),
  ('/api/v1/system/users/import-template',  'GET',  '用户管理', '用户导入模板下载');

-- ============================================================
-- 密码策略 (配置驱动: 全局配置页可直接修改, 无需重启)
-- ============================================================
INSERT OR IGNORE INTO `sys_config` (`config_key`,`config_value`,`config_type`,`name`,`remark`,`sort`) VALUES
('sys.password.min_length',      '6',  1, '密码最小长度', '设置新密码时的最小长度', 10),
  ('sys.password.max_length',      '32', 1, '密码最大长度', '设置新密码时的最大长度', 11),
  ('sys.password.require_upper',   'false', 2, '密码需含大写字母', '设置新密码时校验', 12),
  ('sys.password.require_lower',   'false', 2, '密码需含小写字母', '设置新密码时校验', 13),
  ('sys.password.require_digit',   'false', 2, '密码需含数字',     '设置新密码时校验', 14),
  ('sys.password.require_special', 'false', 2, '密码需含特殊字符', '设置新密码时校验', 15),
  ('sys.password.expire_days',     '0',  1, '密码有效期(天)', '0=永不过期; 过期后登录强制改密', 16);

-- ============================================================
-- 网页版代码生成 (gencode)
-- ============================================================
-- 菜单: 代码生成 (挂在系统工具目录下, id=3)
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(21, 3, '代码生成', 2, '/system/gencode', 'system/gencode/index', 'MagicStick', 'system:gencode:list', 1, 1, 1);

-- 按钮权限
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(211, 21, '生成预览', 3, '', '', '', 'system:gencode:preview', 1, 0, 1),
  (212, 21, '打包下载', 3, '', '', '', 'system:gencode:download', 2, 0, 1),
  (213, 21, '写入源码', 3, '', '', '', 'system:gencode:write', 3, 0, 1);

-- API 资源
INSERT OR IGNORE INTO `sys_api` (`path`,`method`,`group_name`,`description`) VALUES
('/api/v1/system/gencode/tables',    'GET',  '代码生成', '可生成表清单'),
  ('/api/v1/system/gencode/columns',   'GET',  '代码生成', '表列信息'),
  ('/api/v1/system/gencode/preview',   'POST', '代码生成', '预览生成代码'),
  ('/api/v1/system/gencode/download',  'GET',  '代码生成', '下载生成代码(zip)'),
  ('/api/v1/system/gencode/write',     'POST', '代码生成', '生成并写入源码树');

-- ============================================================
-- TOTP 两步验证 (2FA)
-- ============================================================
DROP TABLE IF EXISTS `sys_user_totp`;

CREATE TABLE IF NOT EXISTS `sys_user_totp` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `user_id` INTEGER NOT NULL,
  `secret` VARCHAR(128) NOT NULL,
  `enabled` INTEGER NOT NULL DEFAULT 0,
  `last_step` BIGINT NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `deleted_at` DATETIME DEFAULT NULL,
  CONSTRAINT `uk_user_id` UNIQUE (`user_id`)
);

--       wf_definition / wf_instance / sys_post 已在 ormfill 登记; sys_user_post 纯关联表豁免。
-- 菜单使用 9000 号段。
-- ############################################################
-- ------------------------------------------------------------
-- 流程定义 (版本行: version=0 草稿, >=1 已发布版本; 同 flow_key 多版本)
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `wf_definition`;

CREATE TABLE IF NOT EXISTS `wf_definition` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `tenant_id` INTEGER NOT NULL DEFAULT 1,
  `flow_key` VARCHAR(64) NOT NULL DEFAULT '',
  `name` VARCHAR(128) NOT NULL,
  `form_conf` TEXT NULL,
  `flow_conf` TEXT NULL,
  `version` INT NOT NULL DEFAULT 0,
  `status` INTEGER NOT NULL DEFAULT 0,
  `remark` VARCHAR(255) NOT NULL DEFAULT '',
  `category` VARCHAR(32) NOT NULL DEFAULT '',
  `icon` VARCHAR(64) NOT NULL DEFAULT '',
  `create_id` INTEGER NOT NULL DEFAULT 0,
  `update_id` INTEGER NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `deleted_at` DATETIME DEFAULT NULL
);
CREATE INDEX IF NOT EXISTS `wf_definition__idx_tenant` ON `wf_definition` (`tenant_id`);
CREATE INDEX IF NOT EXISTS `wf_definition__idx_flow_key` ON `wf_definition` (`flow_key`);

-- ------------------------------------------------------------
-- 流程实例 (引用具体定义版本行, 定义后续发布新版本不影响在途实例)
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `wf_instance`;

CREATE TABLE IF NOT EXISTS `wf_instance` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `tenant_id` INTEGER NOT NULL DEFAULT 1,
  `definition_id` INTEGER NOT NULL,
  `flow_key` VARCHAR(64) NOT NULL DEFAULT '',
  `flow_name` VARCHAR(128) NOT NULL DEFAULT '',
  `biz_id` INTEGER NOT NULL DEFAULT 0,
  `title` VARCHAR(128) NOT NULL,
  `form_data` TEXT NULL,
  `form_conf` TEXT NULL,
  `flow_conf` TEXT NULL,
  `self_selects` TEXT NULL,
  `current_node_ids` VARCHAR(255) NOT NULL DEFAULT '',
  `status` INTEGER NOT NULL DEFAULT 1,
  `start_user_id` INTEGER NOT NULL DEFAULT 0,
  `start_user_name` VARCHAR(64) NOT NULL DEFAULT '',
  `finished_at` DATETIME NULL,
  `create_id` INTEGER NOT NULL DEFAULT 0,
  `update_id` INTEGER NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `deleted_at` DATETIME DEFAULT NULL
);
CREATE INDEX IF NOT EXISTS `wf_instance__idx_tenant` ON `wf_instance` (`tenant_id`);
CREATE INDEX IF NOT EXISTS `wf_instance__idx_definition` ON `wf_instance` (`definition_id`);
CREATE INDEX IF NOT EXISTS `wf_instance__idx_start_user` ON `wf_instance` (`start_user_id`);
CREATE INDEX IF NOT EXISTS `wf_instance__idx_biz` ON `wf_instance` (`flow_key`, `biz_id`);

-- ------------------------------------------------------------
-- 审批任务 (会签/或签按"节点×审批人"一人一行; 抄送为待阅行)
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `wf_task`;

CREATE TABLE IF NOT EXISTS `wf_task` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `tenant_id` INTEGER NOT NULL DEFAULT 1,
  `instance_id` INTEGER NOT NULL,
  `node_id` VARCHAR(32) NOT NULL,
  `node_name` VARCHAR(64) NOT NULL DEFAULT '',
  `node_type` INTEGER NOT NULL DEFAULT 1,
  `sign_type` INTEGER NOT NULL DEFAULT 1,
  `assignee_id` INTEGER NOT NULL DEFAULT 0,
  `assignee_name` VARCHAR(64) NOT NULL DEFAULT '',
  `delegate_from_id` INTEGER NOT NULL DEFAULT 0,
  `status` INTEGER NOT NULL DEFAULT 1,
  `comment` VARCHAR(500) NOT NULL DEFAULT '',
  `receive_time` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `due_time` DATETIME NULL,
  `acted_at` DATETIME NULL,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS `wf_task__idx_tenant` ON `wf_task` (`tenant_id`);
CREATE INDEX IF NOT EXISTS `wf_task__idx_instance` ON `wf_task` (`instance_id`);
CREATE INDEX IF NOT EXISTS `wf_task__idx_assignee` ON `wf_task` (`assignee_id`, `status`);
CREATE INDEX IF NOT EXISTS `wf_task__idx_status_due` ON `wf_task` (`status`, `due_time`);

-- ------------------------------------------------------------
-- 流转记录 (只追加时间线, 含系统动作; operator=0 表示系统)
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `wf_record`;

CREATE TABLE IF NOT EXISTS `wf_record` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `tenant_id` INTEGER NOT NULL DEFAULT 1,
  `instance_id` INTEGER NOT NULL,
  `task_id` INTEGER NOT NULL DEFAULT 0,
  `node_id` VARCHAR(32) NOT NULL DEFAULT '',
  `node_name` VARCHAR(64) NOT NULL DEFAULT '',
  `action` VARCHAR(16) NOT NULL,
  `operator_id` INTEGER NOT NULL DEFAULT 0,
  `operator_name` VARCHAR(64) NOT NULL DEFAULT '',
  `comment` VARCHAR(500) NOT NULL DEFAULT '',
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP
);
CREATE INDEX IF NOT EXISTS `wf_record__idx_tenant` ON `wf_record` (`tenant_id`);
CREATE INDEX IF NOT EXISTS `wf_record__idx_instance` ON `wf_record` (`instance_id`);

-- ------------------------------------------------------------
-- 岗位管理: 审批人解析依据 (指定岗位 / 部门主管岗)
-- ------------------------------------------------------------
DROP TABLE IF EXISTS `sys_post`;

CREATE TABLE IF NOT EXISTS `sys_post` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `tenant_id` INTEGER NOT NULL DEFAULT 1,
  `post_code` VARCHAR(32) NOT NULL,
  `post_name` VARCHAR(64) NOT NULL,
  `post_kind` INTEGER NOT NULL DEFAULT 1,
  `sort` INT NOT NULL DEFAULT 0,
  `status` INTEGER NOT NULL DEFAULT 1,
  `remark` VARCHAR(255) NOT NULL DEFAULT '',
  `create_id` INTEGER NOT NULL DEFAULT 0,
  `update_id` INTEGER NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `deleted_at` DATETIME DEFAULT NULL,
  CONSTRAINT `uk_tenant_post_code` UNIQUE (`tenant_id`, `post_code`)
);

-- 用户挂岗 (谁在哪个组织担任什么岗位; 纯关联表, 物理删除, 无审计列)
DROP TABLE IF EXISTS `sys_user_post`;

CREATE TABLE IF NOT EXISTS `sys_user_post` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `tenant_id` INTEGER NOT NULL DEFAULT 1,
  `user_id` INTEGER NOT NULL,
  `post_id` INTEGER NOT NULL,
  `org_id` INTEGER NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  CONSTRAINT `uk_user_post_org` UNIQUE (`user_id`, `post_id`, `org_id`)
);
CREATE INDEX IF NOT EXISTS `sys_user_post__idx_tenant` ON `sys_user_post` (`tenant_id`);
CREATE INDEX IF NOT EXISTS `sys_user_post__idx_post` ON `sys_user_post` (`post_id`);
CREATE INDEX IF NOT EXISTS `sys_user_post__idx_org` ON `sys_user_post` (`org_id`);

-- 内置两个常用岗位 (原 p002 种子)
INSERT OR IGNORE INTO `sys_post` (`post_code`,`post_name`,`post_kind`,`sort`,`status`,`remark`) VALUES
('dept_leader', '部门主管', 2, 1, 1, '主管岗: 部门主管解析时优先取挂此岗的用户(可自定义多个主管岗)'),
  ('general_manager', '总经理', 2, 2, 1, '示例主管岗');

-- ------------------------------------------------------------
-- 菜单 (9000 号段: 审批中心 + 岗位管理; 岗位管理挂社区版"系统管理"目录 id=1 下)
-- ------------------------------------------------------------
-- 流程详情页: 侧边栏不可见 (从列表/待办跳转进入)
-- 实例管理 (管理员全局视角, 默认仅超管可见): 全部审批记录 + 动态加签/减签/中止
-- 按钮权限
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(9000, 0,    '审批中心', 1, '/flow',              'Layout',                 'Stamp',   'flow',                 30, 1, 1),
  (9010, 9000, '流程定义', 2, '/flow/definitions',  'flow/definitions/index', 'Tickets', 'flow:definition:list', 31, 1, 1),
  (9020, 9000, '我的审批', 2, '/flow/center',       'flow/center/index',      'Check',   'flow:instance:list',   32, 1, 1),
  -- 流程详情页: 侧边栏不可见 (从列表/待办跳转进入)
  (9030, 9000, '流程详情', 2, '/flow/detail',       'flow/detail/index',      '',        'flow:instance:list',   33, 0, 1),
  -- 实例管理 (管理员全局视角, 默认仅超管可见): 全部审批记录 + 动态加签/减签/中止
  (9050, 9000, '实例管理', 2, '/flow/instances',    'flow/instances/index',   'Files',   'flow:instance:manage', 34, 1, 1),
  -- 按钮权限
  (9011, 9010, '定义新增', 3, '', '', '', 'flow:definition:create',  1, 0, 1),
  (9012, 9010, '定义修改', 3, '', '', '', 'flow:definition:update',  2, 0, 1),
  (9013, 9010, '定义删除', 3, '', '', '', 'flow:definition:delete',  3, 0, 1),
  (9014, 9010, '定义发布', 3, '', '', '', 'flow:definition:publish', 4, 0, 1),
  (9021, 9020, '发起流程', 3, '', '', '', 'flow:instance:start',    1, 0, 1),
  (9022, 9020, '撤销流程', 3, '', '', '', 'flow:instance:cancel',   2, 0, 1),
  (9023, 9020, '审批操作', 3, '', '', '', 'flow:task:handle',       3, 0, 1),
  (9040, 1, '岗位管理', 2, '/system/posts', 'system/posts/index', 'Suitcase', 'system:post:list', 15, 1, 1),
  (9041, 9040, '岗位新增', 3, '', '', '', 'system:post:create', 1, 0, 1),
  (9042, 9040, '岗位修改', 3, '', '', '', 'system:post:update', 2, 0, 1),
  (9043, 9040, '岗位删除', 3, '', '', '', 'system:post:delete', 3, 0, 1);

-- ------------------------------------------------------------
-- API 资源 (依赖 sys_api uk_path_method 唯一键幂等)
-- ------------------------------------------------------------
-- 流程中心体验增强: 预览/草稿箱/导出/评论/全部已读/概览统计
-- 社区版模块历史缺漏补种 (原 p013, tools/genapi -check 扫描发现)
INSERT OR IGNORE INTO `sys_api` (`path`,`method`,`group_name`,`description`) VALUES
('/api/v1/flow/definitions',            'GET',    '审批中心', '流程定义列表'),
  ('/api/v1/flow/definitions/usable',     'GET',    '审批中心', '可发起的流程列表(最新发布版, 按发起权限范围过滤)'),
  ('/api/v1/flow/definitions',            'POST',   '审批中心', '新增流程定义(草稿)'),
  ('/api/v1/flow/definitions/{id}',       'GET',    '审批中心', '流程定义详情'),
  ('/api/v1/flow/definitions/{id}',       'PUT',    '审批中心', '修改流程定义(仅草稿)'),
  ('/api/v1/flow/definitions/{id}',       'DELETE', '审批中心', '删除流程定义(仅草稿)'),
  ('/api/v1/flow/definitions/{id}/publish', 'POST', '审批中心', '发布流程定义(生成新版本)'),
  ('/api/v1/flow/definitions/{id}/disable', 'POST', '审批中心', '停用流程定义版本'),
  ('/api/v1/flow/designer/options',       'GET',    '审批中心', '设计器选项(用户/角色)'),
  ('/api/v1/flow/instances',              'GET',    '审批中心', '流程实例列表(待办/已办/我发起/抄送/草稿/全部-管理员)'),
  ('/api/v1/flow/instances',              'POST',   '审批中心', '发起流程'),
  ('/api/v1/flow/instances/{id}',         'GET',    '审批中心', '流程实例详情'),
  ('/api/v1/flow/instances/{id}/cancel',  'POST',   '审批中心', '撤销流程(发起人)'),
  ('/api/v1/flow/instances/{id}/withdraw', 'POST',  '审批中心', '撤回流程(发起人,尚无审批时收回待改)'),
  ('/api/v1/flow/instances/{id}/resubmit','POST',   '审批中心', '重新提交(退回后)'),
  ('/api/v1/flow/instances/{id}/terminate','POST',  '审批中心', '终止流程(管理员)'),
  ('/api/v1/flow/instances/{id}/urge',    'POST',   '审批中心', '催办(发起人/管理员, 10分钟限一次)'),
  ('/api/v1/flow/tasks/{id}/transfer',    'POST',   '审批中心', '转办(处理人) / 改派(管理员)'),
  ('/api/v1/flow/tasks/{id}/delegate',        'POST', '审批中心', '委派(代办后回到原审批人终审)'),
  ('/api/v1/flow/tasks/{id}/delegateResolve', 'POST', '审批中心', '委派处理(被委托人提交意见)'),
  ('/api/v1/flow/tasks/{id}/append',      'POST',   '审批中心', '加签(当前节点追加必要审批人)'),
  ('/api/v1/flow/tasks/{id}/reduce',      'POST',   '审批中心', '减签(移除节点待办审批人)'),
  ('/api/v1/flow/tasks/{id}/approve',     'POST',   '审批中心', '同意'),
  ('/api/v1/flow/tasks/batch-approve',    'POST',   '审批中心', '批量同意(逐条独立事务, 单条失败不影响其余)'),
  ('/api/v1/flow/tasks/{id}/reject',      'POST',   '审批中心', '驳回'),
  ('/api/v1/flow/tasks/{id}/read',        'PUT',    '审批中心', '抄送已读'),
  ('/api/v1/flow/tasks/count',            'GET',    '审批中心', '待办/待阅数量'),
  -- 流程中心体验增强: 预览/草稿箱/导出/评论/全部已读/概览统计
  ('/api/v1/flow/definitions/{id}/preview', 'GET',    '审批中心', '流程预览(按当前用户解析审批人)'),
  ('/api/v1/flow/instances/draft',          'POST',   '审批中心', '保存草稿'),
  ('/api/v1/flow/instances/drafts/{id}',    'DELETE', '审批中心', '删除草稿'),
  ('/api/v1/flow/instances/export',         'GET',    '审批中心', '流程实例导出(xlsx)'),
  ('/api/v1/flow/instances/{id}/comment',   'POST',   '审批中心', '评论(参与人/管理员)'),
  ('/api/v1/flow/tasks/read-all',           'PUT',    '审批中心', '抄送全部已读'),
  ('/api/v1/flow/stats/overview',           'GET',    '审批中心', '流程概览统计(我的/全局)'),
  ('/api/v1/system/posts',                'GET',    '岗位管理', '岗位分页列表'),
  ('/api/v1/system/posts/all',            'GET',    '岗位管理', '启用岗位全量'),
  ('/api/v1/system/posts',                'POST',   '岗位管理', '新增岗位'),
  ('/api/v1/system/posts/{id}',           'PUT',    '岗位管理', '修改岗位'),
  ('/api/v1/system/posts/{id}',           'DELETE', '岗位管理', '删除岗位'),
  ('/api/v1/system/posts/{id}/members',   'GET',    '岗位管理', '岗位成员列表'),
  ('/api/v1/system/posts/{id}/members',   'POST',   '岗位管理', '添加岗位成员'),
  ('/api/v1/system/posts/members/{relId}','DELETE', '岗位管理', '移除岗位成员'),
  -- 社区版模块历史缺漏补种 (原 p013, tools/genapi -check 扫描发现)
  ('/api/v1/auth/avatar',                'POST', '认证',     '上传头像'),
  ('/api/v1/auth/login/totp',            'POST', '认证',     '两步验证登录'),
  ('/api/v1/auth/public-key',            'GET',  '认证',     '获取登录加密公钥'),
  ('/api/v1/auth/totp/disable',          'PUT',  '认证',     '解绑两步验证'),
  ('/api/v1/auth/totp/enable',           'PUT',  '认证',     '绑定两步验证'),
  ('/api/v1/auth/totp/setup',            'GET',  '认证',     '生成两步验证密钥'),
  ('/api/v1/message/events',             'GET',  '消息通知', '消息事件流(SSE)'),
  ('/api/v1/system/apis/all',            'GET',  'API管理',  '全量API'),
  ('/api/v1/system/roles/all',           'GET',  '角色管理', '全量角色'),
  ('/api/v1/system/users/{id}/password', 'PUT',  '用户管理', '重置密码');

-- 会话与消息 MySQL 持久化, 上下文取最近 20 条, 历史查看全量。
-- ############################################################
-- 会话与消息表 (原 p007)
DROP TABLE IF EXISTS `ai_conversation`;

CREATE TABLE IF NOT EXISTS `ai_conversation` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `tenant_id` INTEGER NOT NULL DEFAULT 1,
  `session_id` VARCHAR(64) NOT NULL,
  `user_id` INTEGER NOT NULL,
  `title` VARCHAR(128) NOT NULL DEFAULT '',
  `message_count` INTEGER NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `deleted_at` DATETIME DEFAULT NULL,
  CONSTRAINT `uk_session_id` UNIQUE (`session_id`)
);
CREATE INDEX IF NOT EXISTS `ai_conversation__idx_tenant` ON `ai_conversation` (`tenant_id`);
CREATE INDEX IF NOT EXISTS `ai_conversation__idx_user_updated` ON `ai_conversation` (`user_id`,`updated_at`);

DROP TABLE IF EXISTS `ai_chat_message`;

CREATE TABLE IF NOT EXISTS `ai_chat_message` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `tenant_id` INTEGER NOT NULL DEFAULT 1,
  `conversation_id` INTEGER NOT NULL,
  `role` VARCHAR(16) NOT NULL,
  `content` MEDIUMTEXT NOT NULL,
  `prompt_tokens` INTEGER DEFAULT NULL,
  `completion_tokens` INTEGER DEFAULT NULL,
  `total_tokens` INTEGER DEFAULT NULL,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `deleted_at` DATETIME DEFAULT NULL
);
CREATE INDEX IF NOT EXISTS `ai_chat_message__idx_tenant` ON `ai_chat_message` (`tenant_id`);
CREATE INDEX IF NOT EXISTS `ai_chat_message__idx_conversation` ON `ai_chat_message` (`conversation_id`,`id`);

-- 菜单 (9100 号段: AI 聊天助手)
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(9100, 0,    'AI聊天助手', 1, '/ai',       'Layout',            'MagicStick',   'ai',            40, 1, 1),
  (9110, 9100, '智能对话', 2, '/ai/chat', 'ai/chat/index',     'ChatDotRound', 'ai:chat:list',  41, 1, 1);

-- API 资源 (原 p003/p005/p006)
INSERT OR IGNORE INTO `sys_api` (`path`,`method`,`group_name`,`description`) VALUES
('/api/v1/ai/chat',     'POST',   'AI助手', 'AI对话(流式SSE)'),
  ('/api/v1/ai/config',   'GET',    'AI助手', 'AI配置状态'),
  ('/api/v1/ai/history',  'GET',    'AI助手', 'AI会话历史(恢复界面)'),
  ('/api/v1/ai/sessions', 'GET',    'AI助手', 'AI会话列表(历史会话栏)'),
  ('/api/v1/ai/sessions', 'DELETE', 'AI助手', 'AI会话删除');

-- 配置种子 (api_key 不预置, 管理员自行填写; uk_config_key 幂等)
INSERT OR IGNORE INTO `sys_config` (`config_key`,`config_value`,`config_type`,`name`,`remark`,`sort`) VALUES
('ai.base_url',      'https://api.openai.com/v1', 0, 'AI接口地址',  'OpenAI 兼容地址, 可换 DeepSeek/通义兼容模式/Ollama 等', 50),
  ('ai.model',         'gpt-4o-mini',               0, 'AI模型',      '如 gpt-4o-mini / deepseek-chat / qwen-plus',           51),
  ('ai.temperature',   '0.7',                       1, 'AI温度',      '0-2, 越低越确定, 越高越发散',                          52),
  ('ai.system_prompt', '',                          0, 'AI系统提示词', '全局系统提示词, 可空',                                 53),
  ('ai.api_key',       '',                          0, 'AI API Key',  'OpenAI 兼容接口密钥, 填写后 AI 对话可用',               54);

--          部署时需暴露公网, nginx 反代规则同 /upload)
-- 消息处理: Echo 占位 (回复用户发送的文本)
-- ############################################################
INSERT OR IGNORE INTO `sys_config` (`config_key`,`config_value`,`config_type`,`name`,`remark`,`sort`) VALUES
('wechat.app_id',           '', 0, '微信公众号AppID',     '公众号开发信息中的 AppID',                 60),
  ('wechat.app_secret',       '', 0, '微信公众号AppSecret', '公众号开发信息中的 AppSecret',             61),
  ('wechat.token',            '', 0, '微信服务器Token',      '公众号服务器配置的 Token (用于URL验签)',   62),
  ('wechat.encoding_aes_key', '', 0, '消息加解密密钥',       'EncodingAESKey, 明文模式可留空',           63);

-- 后端 leave 模块调 flow.StartForBiz(flowKey="biz_leave") 发起, flow_status 全部由
-- flow.RegisterBizListener 四回调 (通过/退回/撤销/终止) 写回 —— 业务侧不写审批状态机。
-- 演示流程定义 (条件分支+会签+抄送) 与测试账号授权依赖 p012, 见
-- upgrade-modules/p016_biz_leave_demo.sql (可选种子)。
-- ############################################################
DROP TABLE IF EXISTS `biz_leave`;

CREATE TABLE IF NOT EXISTS `biz_leave` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `tenant_id` INTEGER NOT NULL DEFAULT 1,
  `leave_type` INTEGER NOT NULL DEFAULT 1,
  `start_date` DATE NOT NULL,
  `end_date` DATE NOT NULL,
  `days` DECIMAL(5,1) NOT NULL DEFAULT 1.0,
  `reason` VARCHAR(500) NOT NULL DEFAULT '',
  `flow_status` INTEGER NOT NULL DEFAULT 0,
  `flow_instance` INTEGER NOT NULL DEFAULT 0,
  `create_id` INTEGER NOT NULL DEFAULT 0,
  `update_id` INTEGER NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `deleted_at` DATETIME DEFAULT NULL
);
CREATE INDEX IF NOT EXISTS `biz_leave__idx_tenant` ON `biz_leave` (`tenant_id`);
CREATE INDEX IF NOT EXISTS `biz_leave__idx_create` ON `biz_leave` (`create_id`);

-- 菜单 (9200 号段: 业务审批)
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(9200, 0,    '业务审批', 1, '/biz',       'Layout',           'Calendar', 'biz',              35, 1, 1),
  (9210, 9200, '请假申请', 2, '/biz/leave', 'biz/leave/index',  'AlarmClock', 'biz:leave:list', 36, 1, 1),
  (9211, 9210, '假单新增', 3, '', '', '', 'biz:leave:create', 1, 0, 1),
  (9212, 9210, '假单修改', 3, '', '', '', 'biz:leave:update', 2, 0, 1),
  (9213, 9210, '假单删除', 3, '', '', '', 'biz:leave:delete', 3, 0, 1),
  (9214, 9210, '提交审批', 3, '', '', '', 'biz:leave:submit', 4, 0, 1),
  (9215, 9210, '撤销审批', 3, '', '', '', 'biz:leave:cancel', 5, 0, 1);

-- API 资源
INSERT OR IGNORE INTO `sys_api` (`path`,`method`,`group_name`,`description`) VALUES
('/api/v1/leaves',              'GET',    '业务审批', '请假申请列表(本人;admin全部)'),
  ('/api/v1/leaves',              'POST',   '业务审批', '新增请假申请(草稿)'),
  ('/api/v1/leaves/{id}',         'PUT',    '业务审批', '修改请假申请(未在审批流中)'),
  ('/api/v1/leaves/{id}',         'DELETE', '业务审批', '删除请假申请(未在审批流中)'),
  ('/api/v1/leaves/{id}/submit',  'POST',   '业务审批', '提交审批(草稿发起/退回撤销后重提)'),
  ('/api/v1/leaves/{id}/cancel',  'POST',   '业务审批', '撤销审批(发起人,运行中或退回态)');

-- 本任务按节点超时策略处理逾期: 提醒/自动转办/自动通过。
-- 幂等: handler 未种子过才插入; 网页端 定时任务 页可调频率/暂停。
-- ############################################################
INSERT INTO `sys_job` (`name`,`handler`,`cron_expr`,`params`,`status`,`remark`) SELECT '流程超时扫描', 'flow.timeoutScan', '0 */10 * * * *', '', 1,
       '审批任务超时处理: 提醒/自动转办/自动通过 (按审批节点超时配置, 无配置不受影响)'

WHERE NOT EXISTS (SELECT 1 FROM `sys_job` WHERE `handler` = 'flow.timeoutScan' AND `deleted_at` IS NULL);

-- ############################################################
-- 六、多租户 (docs/multi-tenant.md; 开关 multiTenant.enable 默认关闭,
--    关闭时系统行为与单租户完全一致 —— 租户管理菜单不进任何租户授权集)
-- 表 (sys_tenant / sys_tenant_menu) 与租户列改造已并入上方基线; 本段为菜单/API 种子。
-- ############################################################
-- 菜单: 租户管理 (挂在系统管理目录 id=1 下, 平台专属 —— 不进任何租户授权集)
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(9300, 1, '租户管理', 2, '/system/tenants', 'system/tenants/index', 'OfficeBuilding', 'system:tenant:list', 18, 1, 1);

-- 按钮权限
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(9301, 9300, '租户新增', 3, '', '', '', 'system:tenant:create', 1, 0, 1),
  (9302, 9300, '租户修改', 3, '', '', '', 'system:tenant:update', 2, 0, 1),
  (9303, 9300, '租户删除', 3, '', '', '', 'system:tenant:delete', 3, 0, 1),
  (9304, 9300, '应用授权', 3, '', '', '', 'system:tenant:assign', 4, 0, 1),
  (9305, 9300, '重置租户配置', 3, '', '', '', 'system:tenant:reset', 5, 0, 1);

-- 菜单: 租户设置 (租户管理员维护白名单覆盖配置的入口; 页面复用配置 API,
-- 但 17 全局配置仍为平台专属 —— 租户侧仅见/仅可建本租户覆盖行且限白名单键)
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(9350, 1, '租户设置', 2, '/system/tenant-configs', 'system/tenant-configs/index', 'Setting', 'system:tenant-config:list', 19, 1, 1);

INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(9351, 9350, '配置维护', 3, '', '', '', 'system:tenant-config:update', 1, 0, 1);

-- 菜单: 租户套餐 (§7.2 应用授权集模板复用层; 平台专属 —— 不进任何租户授权集)
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(9360, 1, '租户套餐', 2, '/system/tenant-packages', 'system/tenant-packages/index', 'Box', 'system:tenant-package:list', 20, 1, 1);

INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(9361, 9360, '套餐新增', 3, '', '', '', 'system:tenant-package:create', 1, 0, 1),
  (9362, 9360, '套餐修改', 3, '', '', '', 'system:tenant-package:update', 2, 0, 1),
  (9363, 9360, '套餐删除', 3, '', '', '', 'system:tenant-package:delete', 3, 0, 1),
  (9364, 9360, '套餐同步', 3, '', '', '', 'system:tenant-package:sync',   4, 0, 1);

-- API 资源 (租户套餐)
INSERT OR IGNORE INTO `sys_api` (`path`,`method`,`group_name`,`description`) VALUES
('/api/v1/system/tenant-packages',           'GET',    '租户套餐', '套餐分页列表'),
  ('/api/v1/system/tenant-packages/all',       'GET',    '租户套餐', '启用套餐全量(创建向导/授权抽屉下拉)'),
  ('/api/v1/system/tenant-packages/{id}',      'GET',    '租户套餐', '套餐详情(含授权集模板)'),
  ('/api/v1/system/tenant-packages',           'POST',   '租户套餐', '新增套餐'),
  ('/api/v1/system/tenant-packages/{id}',      'PUT',    '租户套餐', '修改套餐'),
  ('/api/v1/system/tenant-packages/{id}',      'DELETE', '租户套餐', '删除套餐(使用中禁止)'),
  ('/api/v1/system/tenant-packages/{id}/sync', 'POST',   '租户套餐', '套餐同步至绑定租户(重写授权集+联动casbin)');

-- API 资源 (租户管理 + 公开租户信息)
INSERT OR IGNORE INTO `sys_api` (`path`,`method`,`group_name`,`description`) VALUES
('/api/v1/system/tenants',                      'GET',    '租户管理', '租户分页列表'),
  ('/api/v1/system/tenants',                      'POST',   '租户管理', '创建租户(向导: 六件套事务)'),
  ('/api/v1/system/tenants/all',                  'GET',    '租户管理', '启用租户全量(平台切换器)'),
  ('/api/v1/system/tenants/{id}',                 'GET',    '租户管理', '租户详情'),
  ('/api/v1/system/tenants/{id}',                 'PUT',    '租户管理', '修改租户(code不可变)'),
  ('/api/v1/system/tenants/{id}',                 'DELETE', '租户管理', '删除租户(软删+code改写)'),
  ('/api/v1/system/tenants/{id}/menus',           'GET',    '租户管理', '获取租户应用授权集'),
  ('/api/v1/system/tenants/{id}/menus',           'PUT',    '租户管理', '设置应用授权集(双向联动casbin)'),
  ('/api/v1/system/tenants/{id}/configs/reset',   'POST',   '租户管理', '重置租户覆盖配置'),
  ('/api/v1/auth/tenant/info',                    'GET',    '认证',     '公开租户信息(按code, 仅显示名, 限流)');

-- 文章正文为 wangeditor 富文本 HTML, 库内 img src 只存持久引用
-- (/upload/.. 或 s3://bucket/key), 出站组装时经 storage.ViewURL 换预签名 ——
-- 同 sys_user.avatar "库内存引用、出口重写" 哲学, 切换存储不腐蚀历史内容。
-- 默认仅超管可见, 其他角色在「角色管理-分配权限」按需勾选 (同请假/AI 先例)。
-- ############################################################
DROP TABLE IF EXISTS `cms_category`;

CREATE TABLE IF NOT EXISTS `cms_category` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `tenant_id` INTEGER NOT NULL DEFAULT 1,
  `name` VARCHAR(64) NOT NULL,
  `code` VARCHAR(64) NOT NULL,
  `sort` INT NOT NULL DEFAULT 0,
  `status` INTEGER NOT NULL DEFAULT 1,
  `remark` VARCHAR(200) NOT NULL DEFAULT '',
  `create_id` INTEGER NOT NULL DEFAULT 0,
  `update_id` INTEGER NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `deleted_at` DATETIME DEFAULT NULL,
  CONSTRAINT `uk_tenant_code` UNIQUE (`tenant_id`, `code`)
);
CREATE INDEX IF NOT EXISTS `cms_category__idx_tenant` ON `cms_category` (`tenant_id`);

DROP TABLE IF EXISTS `cms_article`;

CREATE TABLE IF NOT EXISTS `cms_article` (
  `id` INTEGER PRIMARY KEY AUTOINCREMENT,
  `tenant_id` INTEGER NOT NULL DEFAULT 1,
  `category_id` INTEGER NOT NULL DEFAULT 0,
  `title` VARCHAR(200) NOT NULL,
  `cover` VARCHAR(500) NOT NULL DEFAULT '',
  `summary` VARCHAR(500) NOT NULL DEFAULT '',
  `content` MEDIUMTEXT NULL,
  `tags` VARCHAR(200) NOT NULL DEFAULT '',
  `status` INTEGER NOT NULL DEFAULT 0,
  `top` INTEGER NOT NULL DEFAULT 0,
  `publish_at` DATETIME DEFAULT NULL,
  `create_id` INTEGER NOT NULL DEFAULT 0,
  `update_id` INTEGER NOT NULL DEFAULT 0,
  `created_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `updated_at` DATETIME NOT NULL DEFAULT CURRENT_TIMESTAMP,
  `deleted_at` DATETIME DEFAULT NULL
);
CREATE INDEX IF NOT EXISTS `cms_article__idx_tenant` ON `cms_article` (`tenant_id`);
CREATE INDEX IF NOT EXISTS `cms_article__idx_category` ON `cms_article` (`category_id`);
CREATE INDEX IF NOT EXISTS `cms_article__idx_status` ON `cms_article` (`status`);

-- 菜单 (9400 号段: 内容管理)
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(9400, 0,    '内容管理', 1, '/cms',           'Layout',             'Reading',  'cms',              36, 1, 1),
  (9410, 9400, '栏目管理', 2, '/cms/category',  'cms/category/index', 'Files',    'cms:category:list', 37, 1, 1),
  (9420, 9400, '文章管理', 2, '/cms/article',   'cms/article/index',  'Document', 'cms:article:list',  38, 1, 1);

-- 按钮权限
INSERT OR IGNORE INTO `sys_menu` (`id`,`parent_id`,`name`,`type`,`path`,`component`,`icon`,`permission`,`sort`,`visible`,`status`) VALUES
(9411, 9410, '栏目新增', 3, '', '', '', 'cms:category:create',  1, 0, 1),
  (9412, 9410, '栏目修改', 3, '', '', '', 'cms:category:update',  2, 0, 1),
  (9413, 9410, '栏目删除', 3, '', '', '', 'cms:category:delete',  3, 0, 1),
  (9421, 9420, '文章新增', 3, '', '', '', 'cms:article:create',   1, 0, 1),
  (9422, 9420, '文章修改', 3, '', '', '', 'cms:article:update',   2, 0, 1),
  (9423, 9420, '文章删除', 3, '', '', '', 'cms:article:delete',   3, 0, 1),
  (9424, 9420, '文章发布', 3, '', '', '', 'cms:article:publish',  4, 0, 1),
  (9425, 9420, '文章下架', 3, '', '', '', 'cms:article:offline',  5, 0, 1);

-- API 资源 (内容管理: 栏目归组 9410, 文章归组 9420 —— 租户授权集按菜单闭包放行)
INSERT OR IGNORE INTO `sys_api` (`path`,`method`,`group_name`,`description`) VALUES
('/api/v1/cms/categories',        'GET',    '内容管理', '栏目分页列表'),
  ('/api/v1/cms/categories/all',    'GET',    '内容管理', '启用栏目全量(文章表单下拉)'),
  ('/api/v1/cms/categories',        'POST',   '内容管理', '新增栏目'),
  ('/api/v1/cms/categories/{id}',   'PUT',    '内容管理', '修改栏目'),
  ('/api/v1/cms/categories/{id}',   'DELETE', '内容管理', '删除栏目(栏目下有文章时拒绝)'),
  ('/api/v1/cms/articles',          'GET',    '内容管理', '文章分页列表(不含正文)'),
  ('/api/v1/cms/articles/{id}',     'GET',    '内容管理', '文章详情(含正文, 图片引用出站重写)'),
  ('/api/v1/cms/articles',          'POST',   '内容管理', '新增文章(默认草稿)'),
  ('/api/v1/cms/articles/{id}',     'PUT',    '内容管理', '修改文章'),
  ('/api/v1/cms/articles/{id}',     'DELETE', '内容管理', '删除文章(软删)'),
  ('/api/v1/cms/articles/{id}/publish', 'POST', '内容管理', '发布文章(草稿/下架→已发布; 已发布幂等成功)'),
  ('/api/v1/cms/articles/{id}/offline', 'POST', '内容管理', '下架文章(已发布→已下架)');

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

