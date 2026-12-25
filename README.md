# Hinay Admin

通用后台管理系统脚手架, 前后端分离架构。

- 后端: Go 1.27.5 + GoFrame v2.10 + MySQL (默认; 可切换 PostgreSQL/SQLite/达梦 DM8/SQL Server/Oracle/ClickHouse) + Redis + JWT + Casbin v2
- 前端: Nuxt 4 + Vue 3 + Element Plus + Pinia + ECharts (TypeScript)

> [!WARNING]
> ⛔ **合规使用**：使用本软件必须遵守国家法律法规，**不允许用于任何非法项目或用途，由此产生的一切后果由使用者自行承担**❗

## 版本说明

- **`v1.0`（分支）为稳定版**：多租户改造前的单租户稳定基线，生产使用建议停在该分支；**该分支仅做功能 bug 修复，不会额外新增功能**。
- **`v1.1`（分支）为稳定版**：在 v1.0 之上引入多租户（开关默认关闭，关闭时行为与单租户一致）与内容管理 CMS 的完整功能基线，生产使用建议停在该分支；**该分支仅做功能 bug 修复，不会额外新增功能**。
- **`master` 为最新功能版本**（当前已含多租户与内容管理 CMS）：跟进最新能力请使用本分支，**可能会存在 bug 与使用问题**，生产采用请自行充分验证；多租户开关 `multiTenant.enable` 默认关闭，关闭时行为与单租户完全一致。

## 功能特性

- 完整的 RBAC 权限模型 (用户 / 角色 / 菜单 / API 资源 四套件)
- 账号密码登录: 账号支持用户名或大陆手机号 (用户名优先匹配, 一号多户时引导用用户名登录), IP+账号双维度失败锁定 (额度经 `attemptx` 原子预占, 并发无法超额试错)
- JWT 登录鉴权 + Token 自动续签 (401 静默刷新) + Redis 黑名单退出
- 登录图形验证码: 登录/注册公开入口人机挑战 (base64Captcha 数学算式, 答案存 Redis 一次性消费, 单 IP 限流; `sys.captcha_enable` 全局配置开关)
- Casbin **双维度** 权限校验 (菜单维度 `menu:<id>` + API 维度 `path/method`)
- 全局限流: 按客户端 IP 的内存令牌桶 (`ratelimit.*` 配置, 默认 100 req/s + 200 突发), 超限 429; 单实例内存态, 多副本部署时每副本独立配额 (见下文"水平扩展"); 客户端 IP 经可信代理判定 (`utility/ipx`, `security.trustedProxies`), 伪造 XFF 无法绕过
- 认证前请求守卫 (`securityGuard.*`): 拦截危险方法、路径穿越、非法/多层编码、超长 URL/请求体及查询串高置信度 SQL 注入/XSS 载荷; 正文不做 SQL/XSS 正则匹配, 避免误伤富文本与代码
- 动态侧边栏菜单 + 前端 `v-permission` 按钮级权限
- 菜单搜索: 顶栏放大镜 / Ctrl+K 唤起, 按名称/路径/所属目录模糊过滤当前用户可见菜单 (多词空格分隔 AND 匹配, 命中高亮, ↑↓+Enter 键盘跳转), 空关键词展示最近访问快捷入口; 纯客户端过滤不新增接口
- 多标签页管理: 已访问页面标签化 (KeepAlive 按标签缓存, 状态保留) + 右键菜单 (刷新/关闭当前/关闭其他/关闭全部), 仪表盘固定标签
- 主题与布局设置 (仿 RuoYi): 顶栏齿轮"系统布局配置"抽屉, 暗黑模式 (Element Plus dark 变量 + 刷新防闪白内联脚本) / 主题色 (预设色板 + 取色器, 运行时重写 --el-color-primary 系列变量) / 固定头部 / 侧边栏 Logo / 多标签页开关, localStorage 持久化, 一键恢复默认
- 全屏防泄密水印: canvas 平铺文字 (默认文案 昵称(用户名) + 日期, 支持自定义), 暗黑模式自动换色, MutationObserver 防篡改 (删节点/改样式自动还原), 悬浮于弹窗之上但 pointer-events:none 不影响交互
- 图标可视化选择器 (Element Plus 全图标库, 支持搜索)
- 消息中心: 系统通知 (全员/角色/用户) + 私信 + 收件箱 + 已读/未读统计 + SSE 实时推送 (断线退避重连 + 轮询兜底; 连接配额: 每用户 3 条/全局 1000 条/单连接 1h 到期收流重连, 超限 429)
- 在线用户管理: Redis 会话跟踪 + 心跳活跃时间 + 强制下线 (黑名单即时失效)
- 服务器监控 (仅超管): CPU/内存/磁盘/主机信息/Go 运行时指标 (gopsutil, CPU 增量采样) + MySQL/Redis 连接状态 (应用侧连接池/缓存命中率), 5s 轮询自动刷新, 双层权限 (Casbin + IsAdmin 硬校验)
- 接口文档 (仅超管, 系统工具菜单): 内嵌 GoFrame 自动生成的 OpenAPI 3 文档 (Redoc), dev 由 nitro.devProxy 转发 `/swagger` 与 `/api.json`, 生产需 nginx 反代同路径; 注意后端该路由本身无鉴权, 公网部署不对外时可置空 `swaggerPath`
- 定时任务管理: gcron 调度 + 网页端配置/一键启停/立即执行 + 执行日志 + 内置日志清理处理器
- 组织数据权限: 角色 `data_scope` (全部/自定义组织/本部门/本部门及以下/仅本人), 多角色并集, `DataScope().Apply()` 一行接入业务查询
- Excel 通用导入导出 (`utility/excelx`): 表头加粗/列宽自适应/中文附件名下载; 用户列表导出 + 用户导入(含模板下载/行级错误报告) 示例
- 审计字段自动填充: 业务表统一带 `create_id`/`update_id` (`internal/ormfill` 按 gdb 接口回调钩住驱动 DoInsert/DoUpdate/DoDelete/DoQuery/DoExec, 方言可插拔: MySQL/PG/SQLite/达梦/MSSQL/Oracle/ClickHouse), INSERT/UPDATE 自动记录操作人, 业务层零感知, `gf gen dao` 免维护
- 密码策略 (配置驱动 `sys.password.*`): 复杂度校验(长度/大小写/数字/特殊字符) + 有效期 + 管理员创建/重置/导入后首登强制改密, 前端锁定改密页 + 后端中间件拦截业务 API 直至完成 (账号禁用/删除亦实时失效)
- 个人中心: 资料修改 + 密码修改 + 头像上传 + 上次登录时间/IP + 安全设置
- 找回密码 (短信验证码): 登录页"忘记密码"两步弹窗 (账号 → 验证码+新密码), 账号支持用户名/手机号 (与登录同口径), 新密码走一次性 RSA 加密 + 密码策略校验; 验证码 6 位/5 分钟/单次消费, 防爆破(单账号 5 次锁定)与防刷量(60s 间隔/日 10 条), demo 模式拦截 (`logic/auth/forgot.go`); 短信服务阿里云/腾讯云双实现 (`internal/sms`, 全局配置 `sms.*`, 未配置时报"短信服务未配置")
- 登录两步验证 (TOTP 2FA): 个人中心扫码/手输密钥绑定, 解绑须校验动态码; 登录密码通过后签发一次性票据换取动态码二次验证 (票据 5 分钟有效 + 单票据 5 次失败上限 + 时间步防重放), 演示模式下禁止绑定/解绑 (`logic/twofactor`); 密钥 AES-256-GCM 加密落库 (主密钥走 `security.totpMasterKey`, 历史明文行校验通过后自动迁移, 未配置主密钥时拒绝新绑定)
- 字典管理 (类型 + 数据项, 支持批量排序)
- 文件管理 (上传 / 列表 / MIME 过滤)
- 文件存储抽象 (`internal/storage`): 本地磁盘 (默认) / S3 兼容对象存储 (MinIO / AWS S3 / 阿里云 OSS / 腾讯云 COS, AWS SDK 统一接入), 存储类型与连接参数走 `sys_config` (`file.storage.*`), 修改后自动生效; S3 模式下上传默认预签名 PUT 直传 (文件不经应用服务器), 下载为带有效期的预签名 GET URL (非图片强制附件下载), `/upload` 静态服务仅本地存储注册 (切换存储类型需重启); 用户头像同走该抽象, S3 模式下 login/userinfo/用户管理等出口经 `storage.ViewURL` 自动改写为可渲染地址
- 前端公共 `FileUploader` 组件 (`app/components/FileUploader.vue`): 包装 el-upload 仅作选择器, 内置 `useFileApi().upload` (预签名直传优先, 失败回落中转), `uploadFn` 可替换上传通道 (如头像), 文件管理 / 个人中心 / 审批表单图片附件统一使用
- 全局配置 (键值对, 多类型支持: 文本 / 数字 / 布尔 / JSON)
- 配置驱动界面: 站点名称 / Logo / 页脚版权取自 `sys_config`, 作用于侧边栏品牌区 / 登录页 / 浏览器标题 / 仪表盘, 配置管理页修改后即时生效
- 操作日志 (自动记录 POST/PUT/DELETE)
- 接口日志 (全量 API 访问流水, GET 查询亦留痕: RequestId/用户/路径/耗时/状态码异步落库, 超阈值打慢接口标记, 支持慢接口筛选)
- 登录日志 (登录成功/失败异步落库, 记录 IP/UA/失败原因, 按条删除)
- 统一软删除规范: 所有核心表带 `deleted_at`
- 统一响应协议 `{ code, message, data }`
- 中间件链: CORS / RequestId / 全局限流 / 安全响应头 / 请求守卫 / 操作日志 / 访问日志 / JWT 鉴权 / Casbin 权限
- 代码生成器 (CLI + 网页版): 见下方「CRUD 代码生成」
- GoFrame 工程化分层: `api -> controller -> service -> logic -> dao` (gen ctrl / gen dao / gen service)
- 自由审批流: 表单/流程可视化设计器, 发起/撤回/撤销/审批/驳回/转办/委派/加签/减签/中止/催办, 会签与或签, 审批人支持指定岗位与部门主管解析, 审批中心 (我的审批 / 实例管理); 业务审批标准模板见 `docs/flow-template.md` (内置请假申请 Demo)。审批**表单设计器与代码生成共用同一拖拽壳** (`FormDesignerShell`): 左组件库拖入画布/拖动排序/属性面板, 控件含 单行/多行/数字/开关(1|0)/静态单选/日期/图片/附件 + **字典下拉** (字典编码, 选项走字典管理) 与 **关联下拉** (关联模块, 选项走目标模块 /all), 字典/关联选项在发起与审批时动态加载, 条件分支可直接引用其值; 已有定义的 form_conf 向后兼容
- 审批流高级动作: 撤回 `POST /flow/instances/{id}/withdraw` (尚无审批人同意时收回修改后重提, 区别于撤销终态)、委派 `POST /flow/tasks/{id}/delegate` 与委派处理 `POST /flow/tasks/{id}/delegateResolve` (被委托人提交意见后回到原审批人终审, 区别于转办换人)、节点超时处理 (审批节点配置办理期限与策略: 逾期提醒 / 自动转办 / 自动通过, 由定时任务 `flow.timeoutScan` 扫描执行)
- 审批中心用户体验: 发起弹窗按分类分组带**流程说明**与版本号, 右侧「审批流程」按当前用户预览"谁来审" (纵向步骤清单, 部门主管直接解析成人名); **草稿箱** (未提交先存, 续填原行转正, 关闭时询问保存); 实例**评论**与审批意见常用语; 行内同意 + **批量同意** (上限 100 条, 逐条独立事务); 抄送全部已读; **流程概览统计** (待办/逾期/平均耗时/发起量, 我的审批与实例管理共用卡片条) 与 **Excel 导出**; 节点级配置含**发起范围** (全员/指定成员/指定角色, 只约束人工发起) 与**免自审** (审批人是发起人本人时自动通过); 列表页查询联动刷新概览, 时长/平均耗时人读展示 (不足 1 分钟、不足 1 小时按分钟), 暗黑模式全适配
- 岗位管理 (`sys_post`): 用户挂多岗位, 作为审批流「指定岗位」审批人的解析依据
- AI 智能对话: OpenAI 兼容接口 (eino react agent), 会话 MySQL 持久化, 推理思考过程 / 工具调用 / token 用量展示
- 内容管理 CMS: 栏目 + 文章, 文章正文为 wangeditor 富文本 (前端 `RichEditor` 组件, 仅客户端动态加载); 图片/视频统一走文件管理上传 (预签名直传优先), 正文内媒体存持久引用 (`data-ref`, 入库归一 / 出站经 `storage.ViewURL` 重写 —— S3 预签名过期或切换存储不腐蚀历史内容); 正文入库前经 bluemonday XSS 白名单过滤 (utility/sanitizer, 标题/摘要等纯文本字段剥标签), script/事件属性/危险 scheme/危险 style 声明全部剥离; 文章状态机 草稿/已发布/已下架 + 置顶, 栏目编码租户内唯一
- 微信公众号回调 (验签 + Echo 回复, 占位可扩展)
- **多租户** (可选, `multiTenant.enable` 开关): 共享库 `tenant_id` 行级隔离 + Casbin 租户域 + 平台/租户管理员双层治理 + 应用授权集 (租户可用模块由平台圈定) + 租户套餐 (授权集模板复用: 创建向导选中预填 / 修改后一键同步绑定租户) + 配置租户覆盖 + 平台超管代运维租户切换; 关闭时行为与单租户完全一致 (开发指南见 [docs/multi-tenant.md](docs/multi-tenant.md))


## 界面截图

| 登录 | 仪表盘 |
| --- | --- |
| ![登录](docs/images/login.png) | ![仪表盘](docs/images/dashboard.png) |

| 菜单管理 | API管理 |
| --- | --- |
| ![菜单管理](docs/images/menus.png) | ![API管理](docs/images/sys_apis.png) |

| 个人中心 | 流程定义 |
| --- | --- |
| ![个人中心](docs/images/profile.png) | ![流程定义](docs/images/flow_definitions.png) |

| 实例管理 | 智能对话 |
| --- | --- |
| ![实例管理](docs/images/flow_instances.png) | ![智能对话](docs/images/ai_chat.png) |

## 目录结构

```
hinay-admin/
├── server/                              # Go 后端 (GoFrame v2)
│   ├── api/                             # API 接口契约 (Req/Res + g.Meta 路由)
│   │   ├── auth/v1                      #   登录/登出/当前用户/菜单/个人中心/TOTP
│   │   ├── system/v1                    #   用户/角色/菜单/API/组织/岗位/字典/文件/配置/日志/在线/定时任务/代码生成/租户
│   │   ├── flow/v1                      #   自由审批流 (定义/实例/任务)
│   │   ├── message/v1                   #   消息中心 (系统通知 + 私信 + 收件箱)
│   │   ├── leave/v1                     #   请假申请 (业务型流程审批 Demo)
│   │   ├── post/v1                      #   岗位管理
│   │   ├── ai/v1                        #   AI 智能对话 (SSE 流式)
│   │   └── cms/v1                       #   内容管理 (栏目 + 文章)
│   ├── internal/
│   │   ├── cmd                          # 启动入口 + 路由分组
│   │   ├── controller/                  # 控制器层 (单方法薄透传)
│   │   │   └── auth/system/message/flow/leave/post/ai/cms
│   │   ├── service/                     # 业务接口层 (IXxx + RegisterXxx 手动 DI)
│   │   ├── logic/                       # 业务实现层 (sXxx + init 注册到 service)
│   │   │   ├── auth                     #   登录/菜单树/个人资料/改密/头像 + 图形验证码
│   │   │   ├── system                   #   用户/角色/菜单/API/组织/字典/文件/配置/审计日志/接口日志/登录日志
│   │   │   ├── message                  #   消息通知 (含收件箱权限路由)
│   │   │   ├── flow                     #   自由审批流引擎 (定义/发起/办理/回调/超时扫描)
│   │   │   ├── leave                    #   请假申请 (flow.RegisterBizListener 状态回写示范)
│   │   │   ├── ai                       #   AI 对话 (eino react agent + 工具注册)
│   │   │   ├── cms                      #   内容管理 (栏目/文章 + 富文本媒体持久引用归一/重写)
│   │   │   ├── tenant                   #   租户生命周期与应用授权集 (多租户)
│   │   │   ├── casbinx                  #   Casbin enforcer + 策略读写 (租户域模型)
│   │   │   ├── configx                  #   配置读取收口 (租户覆盖白名单键)
│   │   │   ├── job                      #   定时任务调度 (gcron + 执行日志 + 处理器注册表)
│   │   │   ├── online                   #   在线会话 (Redis 注册/心跳/强制下线)
│   │   │   ├── monitor                  #   服务器监控
│   │   │   ├── datascope                #   组织数据权限 (范围并集计算 + 查询注入)
│   │   │   ├── pwdpolicy                #   密码策略 (配置驱动复杂度/有效期)
│   │   │   ├── twofactor                #   TOTP 两步验证 (绑定/解绑/登录校验/防重放)
│   │   │   ├── notify                   #   SSE 推送枢纽 (按用户订阅/发布)
│   │   │   ├── gencode                  #   网页版代码生成 (表/列/预览/zip/直写)
│   │   │   ├── ormfill                  #   审计字段填充 + 租户行级隔离注入 (驱动钩子, 方言: mysql/pgsql/sqlite/dm/mssql/oracle/clickhouse)
│   │   │   └── wechat                   #   微信公众号回调 (验签/Echo)
│   │   ├── dao/                         # 数据访问对象 (gf gen dao 产物结构, 禁止手改)
│   │   ├── model/                       # 实体 + DO + 业务 DTO
│   │   ├── middleware                   # CORS / RequestId / 限流 / 安全头 / 操作日志 / 访问日志 / Auth / Casbin
│   │   ├── storage                      # 文件存储抽象 (本地 / S3 兼容, 预签名直传)
│   │   ├── consts                       # 常量与上下文 Key
│   │   └── packed                       # 资源打包入口 (gres; 数据库驱动在 main.go 导入)
│   ├── utility/
│   │   ├── jwtx                         # JWT 签发/校验/黑名单
│   │   ├── crudgen                      # CRUD 代码生成核心 (DDL 解析/模板, CLI 与网页共用)
│   │   ├── excelx                       # Excel 通用导入导出
│   │   ├── password                     # bcrypt
│   │   ├── rsax                         # 登录密码一次性 RSA 加解密
│   │   ├── mimeutil                     # 上传文件头内容嗅探
│   │   ├── response                     # 统一响应 / 分页结构
│   │   ├── contextx                     # ctx 取登录用户/Token/租户 工具
│   │   ├── tenantx                      # 多租户开关/请求租户解析
│   │   ├── demox                        # 演示模式 (全局禁改密)
│   │   └── xerror                       # 错误码与包装
│   ├── tools/                           # crudgen / genapi CLI 入口 (make gen-crud / gen-api-sql)
│   ├── manifest/
│   │   ├── config/config.yaml           # 运行时配置 (server/db/redis/jwt/casbin/ratelimit/multiTenant)
│   │   └── sql/
│   │       ├── init.sql                 # 全新安装唯一入口: 基础库 + 全部模块 DDL/种子 (含多租户/CMS)
│   │       ├── upgrade-multi-tenant.sql # 存量单租户库 → 多租户升级脚本
│   │       ├── gen/                     # 代码生成器产出的种子 SQL
│   │       └── demo/                    # 可选演示种子 (流程测试账号/请假Demo演示定义)
│   └── Makefile                         # run / initdb / vet / fmt / tidy / gen-crud / tenant-lint
└── web_src/                             # Nuxt 4 前端
    ├── app/
    │   ├── app.vue                      # 根组件
    │   ├── layouts/                     # default(主骨架) / blank(登录)
    │   ├── pages/                       # 页面路由
    │   │   ├── login.vue / register.vue #   登录 / 注册 (blank 布局)
    │   │   ├── dashboard.vue            #   仪表盘
    │   │   ├── profile.vue              #   个人中心 (资料+头像+密码+上次登录)
    │   │   ├── system/                  #   系统管理: users/roles/orgs/menus/apis/dicts/files/configs/
    │   │   │                            #     posts/tenants/tenant-configs/audit-logs/login-logs/
    │   │   │                            #     online/jobs/monitor/gencode/swagger
    │   │   ├── flow/                    #   审批中心 (definitions/center/instances/detail)
    │   │   ├── message/                 #   消息中心 (system 系统通知 / private 私信)
    │   │   ├── ai/chat/                 #   AI 智能对话
    │   │   ├── biz/leave/               #   请假申请 (业务审批 Demo)
    │   │   └── cms/                     #   内容管理 (category 栏目 / article 文章 + 整页编辑)
    │   ├── stores/                      # user(会话/菜单/权限/代运维租户) / tags / config / settings
    │   ├── components/                  # FileUploader / RichEditor(wangeditor) / TenantSwitcher /
    │   │                                #   MessageBell / TagsBar / SettingDrawer / CronBuilder /
    │   │                                #   AppWatermark / flow(流程设计器组件)
    │   ├── composables/
    │   │   ├── useRequest.ts            # 统一请求封装 (token 注入 / 401 静默续期 / X-Tenant-Id)
    │   │   └── useApi/                  # 按模块拆分的 API hook (auth/user/.../tenant/cms)
    │   ├── middleware/auth.global.ts    # 路由守卫 (未登录跳转 / 强制改密锁定改密页)
    │   └── plugins/                     # element-icons / permission(v-permission) / echarts / settings
    └── nuxt.config.ts                   # modules + nitro.devProxy
```

## 快速开始

> 本节是开发环境指引。生产部署另有两种方式: [Docker Compose 部署](#docker-compose-部署) 与
> [单二进制部署 (bindata)](#单二进制部署-bindata) (`make dist` / `make release` 打包,
> 支持零依赖 SQLite 演示形态与 `install`/`dump` 命令)。

### 1. 准备环境

- Go >= 1.26 (见 `server/go.mod`)
- Node.js >= 18 (推荐 20)
- MySQL >= 8.0 (兼容 5.7+)
- 其他数据库 (可选): PostgreSQL / SQLite / 达梦 DM8 / SQL Server / Oracle / ClickHouse —— 方言基线用 `make gen-sql DIALECT=<方言>` 从 `init.sql` 转换 (仅 sqlite 经回放实测, 详见「单二进制部署」§5)
- Redis >= 5.0

### 2. 初始化数据库

修改 `server/manifest/config/config.yaml` 中的 `database.default` 与 `redis.default` 连接参数, 然后执行:

```bash
cd server
make initdb DB_USER=root DB_PASS=yourpass DB_NAME=hinay_admin
# 或手动 (init.sql 为全量基线, 幂等可重跑):
mysql -uroot -p hinay_admin < manifest/sql/init.sql
```

> [!NOTE]
> **多数据库支持范围**: 后端经 ormfill 驱动钩子 (审计字段填充 + 租户行级隔离注入) 支持
> **MySQL / PostgreSQL / SQLite / 达梦 DM8 / SQL Server / Oracle / ClickHouse**。
> 方言建库基线用 `make gen-sql DIALECT=<方言>` 从 `init.sql` 自动转换
> (仅 sqlite 经临时库回放实测, 其余方言未实测, 详见「单二进制部署」§5)。
> 驱动挂载方式: 常规构建在 `server/main.go` 空白导入对应 `ormfill/driver/<方言>` 子包
> 并同步 `database.default.type`; bindata 单二进制已挂载全部方言, 改配置即可切换。
> 达梦注意: 业务列/索引名避免含 `index` 字样
> (gf 达梦驱动会改写该类标识符), 部署前提与各方言限制详见
> `server/internal/ormfill/dialect.go` 头注释。

`init.sql` 会创建以下表并写入种子数据:

| 表 | 说明 |
| --- | --- |
| `sys_tenant` / `sys_tenant_menu` / `sys_tenant_package` | 多租户: 租户主表 + 租户应用授权集 + 租户套餐授权集模板 (平台专属, 不走租户注入) |
| `sys_user` | 系统用户 (含 `deleted_at` 软删) |
| `sys_role` | 系统角色 |
| `sys_org` | 组织机构 |
| `sys_role_org` | 角色-自定义组织绑定 (数据权限) |
| `sys_menu` | 菜单/按钮 (`type` 1=目录 2=菜单 3=按钮) |
| `sys_api` | API 资源 (用于角色 API 维度授权) |
| `casbin_rule` | Casbin 策略 (p=权限, g=用户-角色) |
| `biz_message` | 消息主表 (系统通知 + 私信) |
| `biz_message_target` | 系统通知定向目标 (角色/用户) |
| `biz_message_read` | 消息已读关系 (含个人删除 `hidden`) |
| `sys_config` | 全局配置 (文本/数字/布尔/JSON 多类型) |
| `sys_dict_type` | 字典类型 |
| `sys_dict_data` | 字典数据项 (支持排序) |
| `sys_file` | 文件管理 |
| `sys_audit_log` | 操作审计日志 |
| `sys_access_log` | 接口日志 (全量访问流水 + 慢接口标记) |
| `sys_login_log` | 登录日志 |
| `sys_job` / `sys_job_log` | 定时任务与执行日志 |
| `sys_user_totp` | TOTP 两步验证密钥 |
| `wf_definition`/`wf_instance`/`wf_task`/`wf_record` | 自由审批流 (定义/实例/任务/流转记录) |
| `sys_post`/`sys_user_post` | 岗位管理 (审批人解析依据) |
| `ai_conversation`/`ai_chat_message` | AI 会话与消息 |
| `biz_leave` | 请假 Demo (业务型流程审批)
| `cms_category` | CMS 栏目 (编码租户内唯一) |
| `cms_article` | CMS 文章 (wangeditor 富文本正文) |

> 历史的 `upgrade/` (社区版存量增量) 与 `upgrade-modules/` (模块增量 pNNN) 已全部并入
> `init.sql` —— 项目默认面向新装应用, 单文件完成初始化; 可选演示种子在 `demo/` 目录。

### 3. 启动后端

```bash
cd server
go mod tidy
make run                  # 或 go run main.go
# 默认监听 :8000, API 前缀 /api/v1, Swagger: /swagger, OpenAPI: /api.json
```

### 4. 启动前端

```bash
cd web_src
yarn install              # 或 npm install / pnpm install
yarn dev
# http://localhost:3000  (/api 已通过 nitro.devProxy 反代到 :8000)
```

> **本地预览生产构建时需要指定后端地址**: `nitro.devProxy` 仅在 `yarn dev` 模式生效,
> `yarn preview` / `node .output/server/index.mjs` 没有 `/api` 代理, 需通过环境变量指向后端:
>
> ```bash
> NUXT_PUBLIC_API_BASE=http://127.0.0.1:8000/api/v1 node .output/server/index.mjs
> ```
>
> Docker 部署无需此变量, 由 nginx 统一反代 `/api` 到后端。

### 5. 默认账号

```
账号: admin
密码: 123456
```

> 内置 `admin` 用户默认绑定 `admin` 角色, 不可禁用、不可解绑超管角色、不可删除。

## Docker Compose 部署

支持两种模式, 由 `.env` 中的 `COMPOSE_PROFILES` 切换:

- **外部服务模式 (默认)**: 仅启动 Go 后端 + Nuxt 前端两个容器, MySQL/Redis 使用外部实例 (自建/云托管均可);
- **内置模式**: 在 `.env` 设置 `COMPOSE_PROFILES=bundled`, 额外启动 MariaDB + Redis 容器, 一键全套。

> 从旧版本升级的注意: 内置 MySQL/Redis 的存量部署, 升级后需在 `.env` 中加上 `COMPOSE_PROFILES=bundled`,
> 否则 compose 不再启动 mysql/redis 服务。

### 1. 准备环境变量

```bash
cp .env.example .env
```

按需修改 `.env` 中的密码和密钥:

```bash
JWT_SECRET=<openssl rand -hex 32 生成>        # JWT 密钥, 必填且至少 32 位随机字符
MYSQL_ROOT_PASSWORD=<强密码>                  # 数据库密码: 内置模式=root 密码; 外部模式=MYSQL_USER 账号密码
MYSQL_DATABASE=hinay_admin                    # 数据库名 (默认 hinay_admin)

# 内置模式启用 (默认注释 = 外部服务模式)
# COMPOSE_PROFILES=bundled

# 外部模式: 连接信息覆盖 (默认指向内置服务 mysql:3306 / redis:6379)
# MYSQL_HOST=host.docker.internal             # 宿主机上的库 (server 容器已配 host-gateway 映射); 远程库填实际地址
# MYSQL_USER=root
# MYSQL_PORT=3306
# REDIS_HOST=host.docker.internal
# REDIS_PORT=6379
# REDIS_PASSWORD=                           # Redis 密码: 内置模式填写后 Redis 以该密码启动; 外部模式填外部 Redis 密码; 留空 = 无密码
```

> 外部 MySQL/Redis **以容器方式运行**时, 能否直接用容器名作 `MYSQL_HOST` 取决于网络:
> Docker 的容器名 DNS 只在同一 user-defined 网络内生效, 跨网络相互隔离。分两种情况:
> - 已把端口发布到宿主机 (`-p 3306:3306`): 无需额外配置, `MYSQL_HOST=host.docker.internal` + 端口即可;
> - 未发布端口: 需让 server 加入外部容器所在网络 —— 参考 `docker-compose.external-net.yml` 头部说明,
>   `.env` 中设置 `EXTERNAL_NETWORK=<网络名>` 与 `COMPOSE_FILE=docker-compose.yml:docker-compose.external-net.yml`,
>   之后 `MYSQL_HOST`/`REDIS_HOST` 直接填容器名/网络别名。

> 外部模式的数据库需先执行基线初始化 (建表+种子):
> `cd server && make initdb DB_HOST=<库地址> DB_USER=<账号> DB_PASS=<密码> DB_NAME=hinay_admin`

### 2. 构建并启动

```bash
docker compose up -d --build                          # 外部服务模式 (server + web)
COMPOSE_PROFILES=bundled docker compose up -d --build # 内置模式 (含 MariaDB + Redis)
```

首次启动会自动:
- 拉取 MariaDB 11、Redis 8、Node.js、Go 等基础镜像 (内置模式)
- 编译 Go 后端二进制
- 构建 Nuxt 前端产物
- 初始化数据库 (执行全量基线 `init.sql`, 创建表和种子数据; 仅内置模式, 外部模式见上方 make initdb)

### 3. 访问

| 服务 | 地址 | 说明 |
| --- | --- | --- |
| 前端 | http://localhost | Nginx 反向代理入口 |
| 后端 API | http://127.0.0.1:8000/api/v1 | Go API 服务 (仅绑定回环, 供本机调试) |
| MySQL / Redis | localhost:3306 / localhost:6379 | 仅内置模式; 外部模式使用你自己的实例 |

默认账号: `admin` / `123456` — 首次登录会被强制要求修改密码 (密码策略内置保护, 见「密码策略」)

> 公开演示部署可在 `.env` 中设置 `DEMO_MODE=true` 开启演示模式: 全局禁止修改/重置密码
> (个人中心改密与用户管理重置密码均返回 403), 同时屏蔽登录后的强制改密引导,
> 内置 `admin` 账号可一直以默认密码登录演示。

### 公网部署: 真机前置 nginx (可选)

生产建议在真机上前置一层 nginx 作为公网入口 (TLS 终止 / 多站点统一管理), 容器内 nginx 保持不动,
两层分工见 `web_src/nginx.host.conf.example` 头部注释 (模板拷贝到 `/etc/nginx/conf.d/` 改域名后 reload 即用):

- **真机层** (信任链第一环): `X-Forwarded-For` 必须**覆盖式**写 `$remote_addr`, 丢弃客户端伪造的 XFF;
- **容器层** (`web_src/nginx.conf`): realip 模块从 XFF 还原真实客户端 IP + 覆盖式 XFF 兜底。

追加式 (`$proxy_add_x_forwarded_for`) 会把客户端伪造的 XFF (如 `X-Forwarded-For: 127.0.0.1`) 透传给后端 ——
伪造值轮转换 IP 可绕过按 IP 的限流与登录失败锁定。应用层另有兜底 (`utility/ipx`):
仅当直连对端命中可信代理段 (`security.trustedProxies`, 缺省为环回/私网/CGNAT 等非公网网段) 时才采信
XFF / X-Real-IP, 公网直连伪造头一律以对端 IP 为准 —— 即便两层 nginx 都漏配, 伪造 XFF 也无法再
绕过频控 (此时按 IP 频控会作用于 nginx 出口 IP, 属可预期的降级)。仍建议两层均保持覆盖式。

### 4. 常用命令

```bash
# 查看服务状态
docker compose ps

# 查看日志 (所有服务)
docker compose logs -f

# 查看单个服务日志
docker compose logs -f server
docker compose logs -f web

# 停止所有服务
docker compose down

# 停止并删除数据卷 (清空数据库)
docker compose down -v

# 重新构建某个服务
docker compose build server
docker compose up -d server
```

### 5. 文件说明

| 文件 | 说明 |
| --- | --- |
| `docker-compose.yml` | 服务编排 (server/web 常驻; mysql/redis 属 `bundled` profile, 按需启用) |
| `.env` / `.env.example` | 环境变量 (部署模式、密码、密钥、外部 MySQL/Redis 连接等) |
| `server/Dockerfile` | Go 后端多阶段构建 |
| `server/manifest/config/config.docker.yaml` | Docker 环境专用配置 (连接参数为占位符, 由 entrypoint.sh 环境变量替换注入) |
| `web_src/Dockerfile` | Nuxt 前端多阶段构建 (Node + Nginx) |
| `web_src/nginx.conf` | 容器内 Nginx 配置: `/api`、`/upload` 转发后端; realip 还原真实客户端 IP, XFF 覆盖式写入防伪造 |
| `web_src/nginx.host.conf.example` | 真机 (宿主机) 前置 Nginx 模板: 覆盖式 XFF / SSE 长连接 / 可选 swagger 反代 / HTTPS 模板 |

> 生产部署时, 请务必修改 `.env` 中的 `MYSQL_ROOT_PASSWORD` 和 `JWT_SECRET`。

## 前后端分离部署 (常规形态)

不嵌入资源时, 前后端各自独立构建与部署:

**后端** (`server/`):

```bash
make release-plain          # 交叉编译全平台后端 -> server/dist/hinay-admin-plain-<os>-<arch>
# 或本机构建: go build -ldflags="-s -w" -o hinay-admin .
```

后端只提供 API (`/api/v1`)、上传文件 (`/upload`)、接口文档 (`/swagger` / `api.json`) 与健康检查,
不托管任何前端页面。配置文件: 首次启动无配置时按零依赖演示默认值自动生成
(生产请用 `./hinay-admin install --db-type=mysql ...` 生成或手工编写), 建库走 `make initdb`。

**前端** (`web_src/`), 两种形态任选:

| 形态 | 构建 | 运行要求 | 说明 |
| --- | --- | --- | --- |
| SSR (Nitro) | `yarn build` → `.output/` | 需要 Node 运行时 | 默认形态, `node .output/server/index.mjs` 启动, 前置 Nginx |
| SPA 静态 | `yarn build:spa` → `.output/public/` | 任意静态服务器 | 与 bindata 内嵌产物相同, Nginx 直接托管 + SPA 回退 `index.html` |

**Nginx 要点** (无论哪种前端形态): `/api` 与 `/upload` 反代到后端 (`:8000`), SSE 消息推送
(`/api/v1/message/events`) 需关代理缓冲并放宽读超时, `X-Forwarded-For` 用**覆盖式**写
`$remote_addr` (追加式会透传伪造头绕过按 IP 频控)。可直接复用的完整模板:
`web_src/nginx.conf` (容器内形态) 与 `web_src/nginx.host.conf.example` (真机前置形态)。
容器化一键部署见上文「Docker Compose 部署」。

## 单二进制部署 (bindata)

参考 Gitea 的 bindata 模式: 编译时通过 Go 构建标签把前端静态产物、配置模板与 SQLite 基线**可选地**嵌入后端二进制,
交付物只有 `hinay-admin` 一个可执行文件。**客户拿到二进制双击即用** —— 首次启动自动生成零依赖配置
(SQLite + 内嵌 Redis), 自动建库并灌入种子数据, 无需安装 MySQL/Redis/Node/Nginx。
不带 `bindata` 标签的普通构建行为完全不变 (前后端分离, 前端走 Nuxt/Nginx, MySQL 经 `make initdb`)。

**三种交付形态**: bindata 二进制挂载全部数据库方言驱动 (mysql/sqlite/pgsql/mssql/oracle/dm/clickhouse,
底层均为纯 Go), 因此形态 2/3 是**同一份二进制**, 数据库与 Redis 选型是纯配置行为 ——

| 形态 | 构建 | 数据库 | Redis | 说明 |
| --- | --- | --- | --- | --- |
| 1. 常规 (前后端分离) | 普通构建 / `make release-plain` / Docker | 外部 (默认 MySQL) | 外部 | 开发与传统生产形态, 前端走 Nuxt/Nginx (`web_src yarn build` → `.output`) |
| 2. 单二进制 + 外部服务 | `make dist` / `make release` | 外部: `install --db-type=mysql` 或手工改 `database.default.type` | 外部: `redis.embed: false` | 前后端同源, 无需 Nginx |
| 3. 单二进制零依赖 (演示) | 同上 | 内嵌 SQLite (首启动自动建库) | 内嵌: `redis.embed: true` | 默认形态, 双击即用 |

**切换数据库无需重新编译**: 修改 `manifest/config/config.yaml` 的 `database.default.type` 与连接参数即可
(例如 mysql → dm, 前提是数据已导入目标库; 各方言建库基线可用 `make gen-sql DIALECT=<方言>` 生成)。
注意: 仅 mysql/sqlite 经过完整验证 (含 dump 备份与自动建库); pgsql/mssql/oracle/dm 的 ormfill 钩子与
转换基线已就绪但**未经真实实例回放**, 切换前请自行验证。

### 1. 构建

```bash
cd server
make dist           # 本机单二进制: 前端 SPA + MySQL->SQLite 基线转换 + bindata 嵌入编译
make release        # 交叉编译单二进制: linux/windows/darwin × amd64/arm64 -> server/dist/
make release-plain  # 交叉编译前后端分离后端 (不带 bindata) -> server/dist/
```

`make release` 的依赖链为纯 Go (CGO_ENABLED=0), 无需目标平台工具链;
`RELEASE_TARGETS="linux/amd64 linux/arm64" make release` 可自定义平台清单。
`make release-plain` 仅编译后端 (前端经 `web_src yarn build` 产出 `.output` 独立部署),
驱动集合与常规构建一致 (见 main.go)。

原理:

- `web_src` 的 `yarn build:spa` 以 `NUXT_BUILD_SPA=true nuxt generate` 关闭 SSR, 产出纯静态 SPA (`.output/public`);
- `tools/sqlconv` 把 MySQL 基线 `init.sql` 自动转换为 SQLite 方言基线 `init.sqlite.sql`
  (类型/自增/索引/约束/注释方言替换, 内置临时库回放验证), 随 dist 自动重跑;
- `server/tools/dist-assets.sh` 把 SPA 产物、两个配置模板与 SQLite 基线拷入 `server/internal/packed/` (gitignore);
- `-tags bindata` 命中 `internal/packed/bindata.go` 的 `//go:embed all:webdist` (`all:` 必须 —— 裸目录嵌入会排除 `_nuxt/`),
  并经 `main_bindata.go` 挂载全部数据库方言驱动 —— 同一份二进制改 `database.default.type` 即可在各方言间切换;
- ⚠️ 构建入口是 `go build .` 不是 `go build main.go` —— 后者只编译单文件, 会丢掉 `main_bindata.go` 的驱动挂载。

### 2. 运行 (零依赖演示, 默认)

```bash
./hinay-admin    # 从任意目录启动 (建议二进制所在目录; gcfg 在 工作目录/可执行文件目录 的 manifest/config 找配置)
```

首次启动自动完成: 生成 `manifest/config/config.yaml` (0600, jwt.secret/TOTP 主密钥随机) →
进程内启动内嵌 Redis (miniredis, 随机空闲端口) → 创建 `resource/upload` 与 `data/` →
执行内嵌 SQLite 基线建表+种子 (幂等, 重启不重复)。访问 `http://127.0.0.1:8000`, 默认账号 `admin` / `123456`。

> 演示定位: SQLite 面向单机; 内嵌 Redis 数据不落盘 (重启即失, 表现为在线状态/验证码等瞬态数据清空)。
> 已有 config.yaml 时自动生成逻辑绝不触碰现有配置。

> ⚠️ 开发机注意 (GoFrame 配置发现机制): gcfg 在 develop 模式 (默认) 会把**编译时记录的 main 包源码路径**
> 追加进配置搜索路径 —— 因此在构建机上, 二进制从任意目录启动都会找到仓库里的
> `server/manifest/config/config.yaml` (开发库配置), 自动生成逻辑不会触发, 这是正常现象。
> 客户机器上没有源码树, 自动生成才会生效。在构建机上模拟"客户首启动":
> `GF_GMODE=PRODUCT GF_GCFG_PATH=$(pwd) ./hinay-admin` (空目录中执行)。

### 3. 安装向导 (定制配置)

```bash
./hinay-admin install                                  # = 零依赖演示配置 (同首次启动的自动生成)
./hinay-admin install --db-type=mysql --db-host=10.0.0.8 --db-user=hinay --db-pass=secret --redis-addr=10.0.0.9:6379
./hinay-admin install --db-file=data/demo.db --redis-embed=true   # sqlite 变体
```

- 不带任何 `--db-*` 连接参数默认 sqlite; 显式传任一 `--db-*` 参数 (或 `--db-type=mysql`) 生成 MySQL 配置;
- MySQL 模式需自行先执行 `manifest/sql/init.sql` 建库 (sqlite 模式启动时自动建库);
- **已存在 config.yaml 时拒绝覆盖**, 确需重新生成加 `--force`;
- 全部参数见 `./hinay-admin install --help`。

生产部署请用 `--db-type=mysql` 并关闭 `redis.embed` 指向真实 MySQL/Redis; 前置 nginx 只需一条 `location /` 反代到 `:8000`。

### 4. 备份导出 (dump)

参考 Gitea dump: 把数据库全量数据、上传资源文件与配置快照打包为一个 zip, 用于迁移与离线备份:

```bash
./hinay-admin dump                          # 全量导出 -> hinay-dump-<时间戳>.zip
./hinay-admin dump --file=backup.zip        # 指定输出
./hinay-admin dump --skip-config            # 不导出 config.yaml (含密钥, 默认导出并告警)
```

- zip 结构: `meta.txt` / `db/schema.sql` (当前方言建库基线) / `db/data.sql` (全表 `REPLACE INTO` 批量数据) / `resource/upload/**` / `config/config.yaml`;
- 支持 sqlite / mysql; 数据经 database/sql 直连导出, **不经过 ormfill 租户注入** —— 多租户开启时也能导出全部租户数据;
- 恢复: 自行创建空库 → 执行 `db/schema.sql` → 执行 `db/data.sql` → 还原 `resource/upload`;
  `schema.sql` 已剥离 `CREATE DATABASE`/`USE`, 可建到任意库名;
- ⚠️ 产物含数据库密码与签名密钥, 按生产密级保管。

### 5. 其他数据库方言基线 (按需生成, 未实测)

`tools/sqlconv` 支持把 `init.sql` (MySQL 基线) 转换为多种方言, 产物在 `manifest/sql/init.<dialect>.sql`:

```bash
cd server
make gen-sql DIALECT=pgsql    # 可选: sqlite | pgsql | mssql | oracle | dm
```

- 仅 **sqlite** 经临时库全量回放实测 (语法+幂等, 随 `make dist` 自动重跑并用于 bindata 演示);
- **pgsql / mssql / oracle / dm** 按各方言公开语法文档实现转换 (类型映射/自增主键/索引与注释迁移/
  幂等守卫: pgsql `ON CONFLICT`、mssql T-SQL `IF` 守卫、oracle/dm PL/SQL 块与 DUAL 行守卫),
  **未经真实实例回放验证**, 产物头部有醒目声明 —— 使用前请在目标库验证;
- clickhouse 不在支持范围 (分析型库, 无自增主键/唯一约束语义, 不适合作为业务库基线);
- init.sql 变更后需重跑对应方言的 `make gen-sql` 并提交产物。

## 配置说明

`server/manifest/config/config.yaml` 主要项:

```yaml
server:
  address: ":8000"
  openapiPath: /api.json
  swaggerPath: /swagger
  dumpRouterMap: true

database:
  default:
    type: mysql
    host: 127.0.0.1
    port: "3306"
    user: root
    pass: "yourpass"
    name: hinay_admin
    charset: utf8mb4

redis:
  default:
    address: 127.0.0.1:6379
    db: 0

jwt:
  secret:    "hinay-admin-please-change-me"
  expireSec: 86400          # token 过期时间(秒) 24h
  issuer:    "hinay-admin"
  header:    "Authorization"

casbin:
  enable: true
  model: |
    [request_definition]
    r = sub, obj, act
    [policy_definition]
    p = sub, obj, act
    [role_definition]
    g = _, _
    [policy_effect]
    e = some(where (p.eft == allow))
    [matchers]
    m = g(r.sub, p.sub) && keyMatch2(r.obj, p.obj) && (r.act == p.act || p.act == "*")
```

> Casbin 模型使用 `g(r.sub, p.sub)`, 因此 `sub` 直接传 `用户ID`, 由 g 策略自动解析其角色。
> g/p 关联键均为 ID (十进制字符串), 与用户名/角色 code 解耦, 改名不影响权限。

## 接口规范

- 鉴权: HTTP Header 加 `Authorization: Bearer <token>`
- 响应: `{ "code": 0, "message": "ok", "data": ... }`, 业务错误 `code` 非 0
- 错误码: 见 [`server/utility/xerror/xerror.go`](server/utility/xerror/xerror.go)
- 鉴权失败统一返回 401 (`40100`), 无权限返回 403 (`40300`); 前端 401 自动尝试静默续签 Token
- 分页响应统一 `response.PageResult { list, total, page, pageSize }`

### 主要接口一览

| 模块 | 路径 | 方法 | 说明 |
| --- | --- | --- | --- |
| 鉴权 | `/api/v1/auth/public-key` | GET | 获取一次性登录加密公钥 (公开, 单 IP 限流) |
| 鉴权 | `/api/v1/auth/login` | POST | 登录 (公开, 密码须用公钥 RSA 加密后提交) |
| 鉴权 | `/api/v1/auth/refresh` | POST | 刷新 Token |
| 鉴权 | `/api/v1/auth/logout` | POST | 登出 (Token 加 Redis 黑名单) |
| 鉴权 | `/api/v1/auth/userInfo` | GET | 当前用户信息 |
| 鉴权 | `/api/v1/auth/menus` | GET | 当前用户菜单 + 权限码 |
| 鉴权 | `/api/v1/auth/profile` | GET / PUT | 个人中心详情 / 修改资料 |
| 鉴权 | `/api/v1/auth/password` | PUT | 修改密码 |
| 鉴权 | `/api/v1/auth/avatar` | POST | 上传头像 |
| 用户 | `/api/v1/system/users` | GET / POST | 列表 / 新增 |
| 用户 | `/api/v1/system/users/{id}` | GET / PUT / DELETE | 详情 / 修改 / 软删 |
| 用户 | `/api/v1/system/users/{id}/password` | PUT | 重置密码 |
| 角色 | `/api/v1/system/roles` (含 `/all`) | CRUD | 列表 / 全量 / CRUD |
| 角色 | `/api/v1/system/roles/{id}/menus` | GET / PUT | 获取/分配菜单权限 |
| 角色 | `/api/v1/system/roles/{id}/apis` | GET / PUT | 获取/分配 API 权限 |
| 菜单 | `/api/v1/system/menus` (含 `/tree`) | CRUD | 扁平/树形/CRUD |
| API 资源 | `/api/v1/system/apis` | CRUD | API 接口资源管理 |
| 字典类型 | `/api/v1/system/dict-types` (含 `/all`) | CRUD | 字典类型管理 |
| 字典数据项 | `/api/v1/system/dict-types/{typeId}/items` | CRUD | 字典数据项管理 (含排序) |
| 字典全量 | `/api/v1/system/dicts/all` | GET | 全量字典数据 (按类型分组) |
| 文件 | `/api/v1/system/files` | GET | 文件列表 |
| 文件 | `/api/v1/system/files/upload` | POST | 上传文件 (服务端中转) |
| 文件 | `/api/v1/system/files/presign` | POST | 获取预签名上传地址 (S3 存储) |
| 文件 | `/api/v1/system/files/presign/confirm` | POST | 预签名直传完成后的确认落库 |
| 文件 | `/api/v1/system/files/{id}` | DELETE | 删除文件 |
| 全局配置 | `/api/v1/system/configs` (含 `/all`) | CRUD | 全局配置管理 |
| 操作日志 | `/api/v1/system/audit-logs` | GET | 操作日志列表 |
| 接口日志 | `/api/v1/system/access-logs` | GET | 接口日志列表 (全量访问流水 + 慢接口筛选) |
| 消息 | `/api/v1/message` | GET | 管理员消息列表 |
| 消息 | `/api/v1/message/system` | POST | 发布系统通知 |
| 消息 | `/api/v1/message/private` | POST | 发送私信 |
| 消息 | `/api/v1/message/inbox` | GET | 我的收件箱 |
| 消息 | `/api/v1/message/inbox/{id}` | GET / DELETE | 阅读详情(自动已读) / 个人删除 |
| 消息 | `/api/v1/message/{id}/read` | PUT | 标记单条已读 |
| 消息 | `/api/v1/message/read-all` | PUT | 全部标记已读 |
| 消息 | `/api/v1/message/unread-count` | GET | 未读消息数量 |
| 租户管理 | `/api/v1/system/tenants` (含 `/all`) | GET / POST | 租户列表 / 全量 / 创建向导 (仅平台) |
| 租户管理 | `/api/v1/system/tenants/{id}` | GET / PUT / DELETE | 租户详情 / 修改 / 删除 |
| 租户管理 | `/api/v1/system/tenants/{id}/menus` | GET / PUT | 获取 / 设置应用授权集 |
| 租户管理 | `/api/v1/system/tenants/{id}/configs/reset` | POST | 重置租户覆盖配置 |
| 租户套餐 | `/api/v1/system/tenant-packages` (含 `/all`, `/{id}`) | CRUD | 套餐管理: 授权集模板 (仅平台) |
| 租户套餐 | `/api/v1/system/tenant-packages/{id}/sync` | POST | 套餐同步至绑定租户 (重写授权集+联动 Casbin) |
| 租户管理 | `/api/v1/auth/tenant/info` | GET | 公开租户信息 (按 code, 仅显示名, 限流) |
| 内容管理 | `/api/v1/cms/categories` (含 `/all`) | CRUD | 栏目管理 (code 租户内唯一, 有文章不可删) |
| 内容管理 | `/api/v1/cms/articles` (含 `/{id}`) | CRUD | 文章管理 (列表瘦身, 详情含富文本正文) |
| 内容管理 | `/api/v1/cms/articles/{id}/publish` / `offline` | POST | 发布 (幂等) / 下架 |

## 鉴权与权限模型

请求链路 (见 [`internal/cmd/cmd.go`](server/internal/cmd/cmd.go)、[`internal/middleware/middleware.go`](server/internal/middleware/middleware.go) 与 [`internal/middleware/request_guard.go`](server/internal/middleware/request_guard.go)):

```
CORS -> RequestId -> RateLimit -> SecurityHeaders -> RequestGuard
     -> OperationLog -> AccessLog -> MiddlewareHandlerResponse -> Auth -> Casbin -> Controller
```

- **Auth**: 解析 JWT, 校验 Redis 黑名单, 写入 LoginUser 到 ctx; 命中 `publicPaths` (如 `/auth/login`) 直接放行。
- **Casbin**: 校验 `(用户ID, path, method)`; 超管 (内置角色 id=1) 全放行; 命中 `authWhitelist` (如 `/auth/menus`、`/auth/userInfo`、`/auth/profile`、`/auth/password`、`/auth/logout`) 已登录即可访问, 不进入策略检查。
- **双维度授权** (关联键均为 ID, 角色 code 仅为展示标识):
  - 菜单维度: `p, <角色ID>, menu:<menuId>, *`  → 控制可见菜单与按钮权限码
  - API 维度: `p, <角色ID>, <apiPath>, <method>` → 控制实际 HTTP 接口
  - 用户-角色: `g, <用户ID>, <角色ID>` → 在 g 策略中维护
- **多角色取并集 (只扩权, 不缩权)**: 用户挂多个角色时, 功能权限按"任一角色授权即放行"合并:
  - API 维度: casbin model 的 policy_effect 为 `some(where (p.eft == allow))` (OR 语义), 任一角色的 `p` 行命中即通过 (path 用 `keyMatch2` 匹配, act 支持 `*` 通配); 内存未命中时的 DB 兜底查询 (`casbinx.Enforce`) 同为并集语义;
  - 菜单/权限码: `/auth/menus` (`logic/auth/auth.go` 的 `MenuTree`) 逐角色收集菜单 ID 与按钮权限码, 合并去重后返回;
  - 因此给用户增加角色只会扩大可见/可调用范围, 永不缩小; 收紧权限只能从角色上移除授权或解除用户-角色绑定。
- **多租户 (multiTenant.enable 开启时)**:
  - Casbin 升级为**域模型** `(sub, dom, obj, act)`, 域 = 租户 ID (`p` 行 `v3`、`g` 行 `v2`), 各租户策略互不可见; 平台超管 (角色 id=1) 仍全放行, 租户管理员 (`tenant_admin` 角色) 在本租户围栏内管理;
  - 行级隔离: 22 张 A 类表在 ORM 驱动层强制注入 `tenant_id` (业务代码绕不过), 平台超管默认跨租户可见 (可带 `X-Tenant-Id` 头代运维切换到目标租户, 非平台超管携带会被忽略并告警审计);
  - 应用授权集: 平台通过 `sys_tenant_menu` 圈定每租户可用菜单/API, 收缩即时清理越界策略、扩张自动授予租户管理员 ("买了就用");
  - 存量库升级执行 `server/manifest/sql/upgrade-multi-tenant.sql` 后开开关 (新装 `init.sql` 已是多租户基线, 默认关闭)。

- **前端**:
  - 登录后调用 `/auth/menus` 拉取 `{ menus, permissions }`
  - 路由按 `menus` 动态注入, 按钮用 `<el-button v-permission="'system:user:create'">`
  - 401 响应自动触发静默 Token 续签, 续签失败跳转登录页
  - 侧边栏菜单图标通过全局注册 `@element-plus/icons-vue` 动态渲染

## 二次开发

> 项目遵循 GoFrame v2 强规范化实践: 严禁 `g.DB().Model("xxx")` 形式硬编码表名, 数据访问统一走 `dao.Xxx.Ctx(ctx)`。详见 [memory: GoFrame v2项目开发强制规范]。

新增业务模块的标准步骤 (以 `message` 模块为参考):

1. **DDL**: 在 `server/manifest/sql/init.sql` 增加表与索引, 字段含 `deleted_at`, 顺便加初始菜单/权限码/API 资源 (项目默认面向新装应用, 不另维护存量增量脚本)。
2. **生成 dao/model**: 配好数据库后执行 `gf gen dao`, 自动生成 `internal/dao/<table>.go` 与 `internal/model/{do,entity}/<table>.go`。
3. **API 契约**: 在 `server/api/<module>/v1/` 编写 `XxxReq/XxxRes`, 用 `g.Meta` 声明 path/method/tags/summary, 加 `v` 校验规则。
4. **service 接口**: 在 `server/internal/service/<module>.go` 定义 `IXxx interface { Method(ctx, *v1.XxxReq) (*v1.XxxRes, error) }` + `localXxx` 单例 + `Xxx()` 取值 + `RegisterXxx(i IXxx)`。
5. **logic 实现**: 在 `server/internal/logic/<module>/` 写 `sXxx struct{}` 实现接口, `init()` 注册 `service.RegisterXxx(NewXxx())`, 数据库访问走 `dao.Xxx.Ctx(ctx)`。
6. **controller**: 执行 `gf gen ctrl` 生成 `internal/controller/<module>/<module>_v1_*.go`, 每个方法单行透传 `return service.Xxx().Method(ctx, req)`。
7. **绑定路由**: 在 `internal/cmd/cmd.go` 的 `sec.Bind(...)` 中加入 `<module>.NewV1()` (公开接口在 `middleware.publicPaths` 白名单短路)。
8. **前端**: `composables/useApi.ts` 新增 hook + `pages/<module>/index.vue` 页面。
9. **授权**: 通过菜单管理与角色管理为对应角色分配菜单权限码与 API 权限即可生效。

新增**定时任务处理器** (以数据同步任务为例, 网页端"定时任务"页配置调度, 无需改框架代码):

1. **写处理器** (唯一的代码工作), 签名 `func(ctx context.Context, params string) (string, error)`:
   - params 用 JSON 承载配置 (如 `{"source":"erp","batch":500}`), 网页端可改参数不必改代码;
   - 返回有价值的输出摘要 (如 `同步完成: 拉取 1200 条, 新增 35, 更新 12`), 写入执行日志「输出/原因」列;
     同时保留 `g.Log()` 双通道 (应用日志供服务端排障);
   - 同步类任务做成**幂等** (按业务键 upsert); 执行重叠无需自行处理, 调度器为 AddSingleton,
     上一轮未结束不会触发下一轮。
2. **注册处理器**: 业务包 `init()` 中调用包级 `job.RegisterHandler("模块.动作", 处理函数)`
   (命名习惯 `sync.externalData`); 用包级入口而非 `service.Job()` 注册——Go 保证被依赖包先初始化,
   规避顺序陷阱。处理器放在**新的** logic 包时, 需在 `internal/logic/logic.go` 补一行空导入。
3. **重启后端**: 注册发生在进程启动时, 重启后处理器名才会出现在任务页下拉框。
4. **网页端配置**: 定时任务页 → 新增 → 选处理器/填任务名/cron (可视化生成器一键"每小时/每天"再微调)
   /参数 JSON; 新增任务默认**暂停**。
5. **验证上线**: 点"执行"立即跑一次 → 日志抽屉看输出摘要 → 确认后打开开关启动;
   之后每次触发 (定时/手动) 均有执行日志 (结果/输出/耗时)。

边界提醒: 多副本部署时每个实例**各自跑一份** (gcron 单机调度) —— 任务页可为任务选**并发策略**:
`允许并行` (默认, 兼容单实例语义) 或 `跨实例互斥` (Redis SET NX + TTL 分布式锁, 未抢到锁的实例跳过本次触发;
执行期间看门狗续期, 实例崩溃后锁按 TTL 自然过期由他实例接管; Redis 不可用时 fail-open 退化为无锁执行)。
依赖外部系统时把超时控制在自己手里, 避免一轮卡死表现为执行耗时异常长。

脚手架内置处理器可直接使用: `demo.echo` 与 `job.cleanLoginLog` / `job.cleanAuditLog` / `job.cleanJobLog`
(params: `{"days": 90}`, 输出形如"清理 sys_login_log 90 天前日志, 删除 N 行")。

**水平扩展 (多副本部署)**: 三处单实例假设已分别补齐 ——
- **SSE 消息实时推送** (`logic/notify`): 发布方双写 (本地直投 + Redis 频道 `hinay:notify:bus:{tenantId}`,
  频道带租户维度遵守多租户 §9 缓存键规约), 各实例惰性订阅 (首个 SSE 连接建立时启动, 断线指数退避重连),
  收到广播回放本地 hub; 广播消息带发布实例标识自过滤, 本实例用户不会重复收到。Redis 不可用时自动退化为
  原单实例行为 (未触达用户由前端轮询兜底), 不影响本地直投。
- **定时任务跨实例互斥**: 见上文"并发策略"。
- **消息出站渠道** (`logic/notify/channel*.go`): 系统通知在站内信/SSE 之外, 按全局配置页的 `notify.*` 平台键
  异步投递 (尽力而为, 失败仅记日志): `notify.email.*` SMTP 邮件 (标准库实现, 465 隐式 TLS / 587 自动 STARTTLS,
  收件人=消息目标用户的 sys_user.email, 逐人独立发送) 与 `notify.webhook.dingtalk.*` / `notify.webhook.wecom.*`
  群机器人 (text 消息, 钉钉支持加签 secret)。渠道实现 `Channel` 接口注册即用, 默认全部关闭。

**全局限流的多副本语义**: `ratelimit.*` 是进程内令牌桶, 多副本时每副本独立计数 —— 实际配额 ≈ 配置值 ×N
且客户端换 IP 可摊薄。它定位为兜底 throttle (防单源打满应用), 不是精确配额: 安全敏感的限流
(登录失败锁定 / TOTP / 找回密码 / 敏感操作) 全部走 Redis, 不受副本数影响; 需要精确全局限额的部署
请在入口网关/反向代理层实施 (如 Nginx limit_req), 应用层保持现状即可。

**Excel 导入导出接入** (工具: `utility/excelx`):

- **导出**: 组好 `headers []string` 与 `rows [][]any` 后调用 `excelx.Build("Sheet名", headers, rows)` 得到字节流, 再 `excelx.WriteToResponse(ctx, "文件名.xlsx", content)` 直接写入响应 (GoFrame 检测到缓冲已有内容时自动跳过 JSON 包装)。示例见 `logic/system/user.go` 的 `Export`。
- **导入**: 接口入参用 `*ghttp.UploadFile`, `excelx.Read(content)` 取回字符串二维表 (含表头), 逐行校验后写入; 建议提供配套模板下载端点 (同样用 `Build` 生成) 并返回行级错误明细。示例见 `Import` / `ImportTemplate`。

**网页版代码生成** ("代码生成"页, 配置开关 `gencode.enable`, 默认关闭): 从 `information_schema` 选表 → 配置模块名/标题/数据权限开关/列勾选(列表/表单/搜索)与**控件/必填覆盖** → 预览全部生成文件 → **zip 下载**(含 README 接线说明, 任何环境可用) 或 **直写源码树**(自动接线, 仅后端从源码目录启动的开发环境, 容器内自动拒绝)。生成产物与 CLI 完全一致 (共用 `utility/crudgen` 核心)。控件可选 `input/textarea/number/switch/dict/relation/date`(覆盖自动推导), 必填会传导到 API `v:required` 校验、前端表单规则与 Excel 导入非空校验; `date` 控件 (datetime 列自动推导) 生成 el-date-picker。

**表单设计器** ("代码生成"页 → 表单设计器, gin-vue-admin 风格, 基于 `FormDesignerShell` 共享拖拽壳——与审批流表单设计器同源): 左组件库拖拽到画布 → 右属性面板配置字段名/标签/控件/必填 (字典编码/关联模块按控件出现) → 一键"应用到代码生成"。schema 可导入/导出 (JSON 数组), 支持"从数据表导入"按列注释指令与类型自动预填控件; 草稿自动存 localStorage, 应用经 sessionStorage 传递并在代码生成页选表后按列名自动套用 (控件/必填/进表单)。

**CRUD 代码生成器 CLI** (`server/tools/crudgen`, 无需连库): 从 `init.sql` 解析表 DDL, 一条命令生成完整增删改查——API 契约/控制器/service/logic/model 三件套/DAO 两件套/前端 API+页面/菜单按钮 API Casbin 种子 SQL, 并自动接线 `logic.go`、`cmd.go`、`useApi/index.ts`。生成物不止 CRUD: List/Export 自动套**组织数据权限**, 带状态列的表生成**批量删除/批量启用停用**, 全表生成 **Excel 导出/导入模板/导入** (行级错误报告, 范式同用户管理), 前端页面基于 **ProTable/QueryForm** 公共组件 (自带多选/批量/导入导出按钮):

```bash
cd server
make gen-crud TABLE=biz_article TITLE="文章管理"          # 生成 (mod 默认取表名去前缀)
make gen-crud TABLE=biz_article TITLE="文章管理" DRY=1    # 仅预览
make gen-crud TABLE=biz_log TITLE="操作日志" NO_SCOPE=1   # 关闭组织数据权限
```

生成约定: 表需含 `id` 主键与 `created_at/updated_at/deleted_at`; 菜单 ID 自动选取空闲千位块; `create_id/update_id` 由 ormfill 自动填充; 生成后执行 `manifest/sql/gen/` 下产出的 SQL 并分配角色权限即可。演示见 `-dry` 输出。

- **数据权限**: 表含 `org_id` 列时 List/Export 自动调 `service.DataScope().Apply(ctx, q, "org_id", "create_id")` (与用户管理一致); 无 `org_id` 列的表自动跳过, `NO_SCOPE=1`/网页版勾选"关闭"可强制关闭。
- **字典/关联下拉**: 列注释里写指令即可替代数字输入框——`(字典:order_type)` 生成 el-select 选项取自字典管理 (类型编码 `order_type`, 前端 `useDictOptions` 全局缓存); `(关联:post)` 生成关联下拉, 自动调 `usePostApi().all()` 取选项 (要求目标模块的 useApi 暴露 `all()`)。仅以 `_id` 结尾但未写 `关联:` 的列生成下拉骨架 + TODO 注释 (保证可编译, 数据源自行接线)。

**sys_api 种子 SQL 生成器** (`server/tools/genapi`, 无需连库): CRUD 生成器产出的升级 SQL 自带 sys_api 行, 但**手写** API 契约 (如审批流加签/减签) 的 `sys_api` INSERT 行此前需手工编写, 路径/方法/描述容易抄漏。本工具扫描 `api/` 目录下所有 `g.Meta` 路由标签, 自动生成幂等的 `INSERT IGNORE` 种子块:

```bash
cd server
make gen-api-sql                       # 全量路由 → stdout (135+ 条, 按分组排序对齐)
make gen-api-sql PKG=flow              # 只生成 api/flow 模块
make gen-api-sql PKG=flow OUT=manifest/sql/gen/xxx_api.sql   # 直接写种子脚本
make gen-api-sql CHECK=1               # 对照 manifest/sql 种子, 报告尚未入库的路由 (缺则退出码 1, 可当提交前检查)
```

说明: 分组名默认按 `tags` 映射为中文 (`Flow=审批中心` 等, 全表见工具内 `defaultGroupNames`, 可用 `-map New=新模块` 覆盖); 路径参数沿用 `g.Meta` 的 `{id}` 花括号风格, Casbin 匹配器已同时兼容 `:id` 与 `{id}`; `-check` 曾一次性发现 10 条历史漏种 (TOTP/SSE/头像等), 已并入 `init.sql` 的 sys_api 种子块。

**密码策略**: 全局配置页修改 `sys.password.*` 即时生效——
- 复杂度: `min_length`/`max_length`/`require_upper`/`require_lower`/`require_digit`/`require_special`, 校验挂在改密/创建用户/重置密码/Excel 导入四处 (`logic/pwdpolicy`);
- 有效期: `expire_days` (0=永不过期), 过期后登录强制改密;
- 强制改密: 管理员创建用户/重置密码/导入用户后, 该用户 `must_change_pwd=1`, 下次登录前端路由守卫锁定到个人中心改密页, 改密成功后自动放行并回到来源页; 内置 admin 种子即启用 (公开默认密码首登必须改)。

**审计字段 `create_id` / `update_id`** (业务层零感知): 新业务表的 DDL 带上这两列 (`BIGINT UNSIGNED NOT NULL DEFAULT 0`), 并把表名登记进 `internal/ormfill` 的 `fillTables` 白名单即自动生效: INSERT 补 `create_id`+`update_id`, UPDATE 补 `update_id`, 取当前登录用户 (后台写入保持 0)。实现上按 [gdb 接口回调](https://goframe.org/docs/core/gdb-interface-callback) 继承 mysql 驱动重写 `DoInsert`/`DoUpdate` 并以 "mysql" 名覆盖注册, 与 `gf gen dao` 完全解耦。数据权限 (数据范围过滤) 与此独立, 需要的业务查询自行调用 `service.DataScope().Apply(...)`。

**组织数据权限接入** (`logic/datascope`, 角色管理里的"数据范围"下拉即此配置):

角色以 `sys_role.data_scope` 声明数据范围, 共五档; 一个用户多个角色的范围**取并集** (与功能权限一致, 只扩权不缩权):

| data_scope | 含义 | 生成的过滤条件 |
|---|---|---|
| 1 | 全部数据 | 不加条件 |
| 2 | 自定义组织 | `org_id IN (sys_role_org 绑定的组织)` |
| 3 | 本部门 | `org_id IN (用户所在组织)` |
| 4 | 本部门及以下 | `org_id IN (本组织 + 全部后代, 内存 BFS)` |
| 5 | 仅本人 | `create_id = 当前用户ID` |

合并规则: 各角色算出的可见组织 ID 归并去重; 任一角色为"全部"则整体放行; "仅本人"与组织范围并存时叠加为 `(create_id = ? OR org_id IN(...))`。仅**启用状态**的角色参与计算; 无角色按"仅本人"; 内置超管角色 (id=1) 恒为全部 (与 Casbin 全局放行一致); 最终范围为空时套恒假条件 `1=0` (fail-close, 宁可查不到也不多看)。

数据权限不是中间件, **不会自动生效**——需要过滤的查询在 logic 层自行调用。接入前提: 业务表带 `org_id` 字段, 且已登记 `create_id` 审计字段 (见上节 ormfill), 然后在查询上叠加一行:

```go
q := dao.Xxx.Ctx(ctx).Where("deleted_at IS NULL")
if req.Keyword != "" {
    q = q.Where("name LIKE ?", "%"+req.Keyword+"%")   // 业务过滤条件照常
}
// 一行接入: 返回追加了范围条件的新 q, 后续 Count/分页查询共用同一份 q
q, derr := service.DataScope().Apply(ctx, q, "org_id", "create_id")
if derr != nil {
    return nil, xerror.Wrap(xerror.CodeBusinessError, derr, "数据权限计算失败")
}
total, err := q.Ctx(ctx).Count()                      // 总数同样受限
if err = q.Ctx(ctx).Page(req.Page, req.PageSize).Order("id DESC").Scan(&rows); err != nil {
    return nil, xerror.Wrap(xerror.CodeBusinessError, err, "查询失败")
}
```

要点:

- `Apply(ctx, m, orgColumn, selfColumn)`: `orgColumn` 传业务表的组织字段 (通常 `org_id`); `selfColumn` 传"仅本人"的比对字段——一般业务表传 `create_id` (即数据创建者, ormfill 自动填充), "行即人"的表 (如 `sys_user` 本身) 传 `id`。
- 两个列名只允许来自代码, 不允许来自外部输入 (会直接拼进 SQL)。
- 列表/导出/按 ID 取详情等**一切会吐数据的查询**都要套同一过滤, 否则列表里看不到的数据换个 ID 直查仍可读; 内置范例见 `logic/system/user.go` 的 `List` 与 `Export`。
- 需要拿原始范围自行处理 (如前端展示、跨表手工拼条件) 时用 `service.DataScope().OrgScope(ctx)` 取 `All/Self/OrgIds`。

## 常用命令

```bash
# 后端
cd server
make run            # go run main.go
make initdb         # 初始化数据库 (全新安装, 执行全量基线 init.sql)
make vet            # go vet ./...
make fmt            # gofmt -s -w .
make tidy           # go mod tidy
make gen-crud TABLE=biz_xxx TITLE="xx管理"   # CRUD 代码生成 (DRY=1 仅预览)

# 数据库说明
# init.sql 为全量基线 (基础库 + 审批流/岗位/AI/微信/请假Demo 模块), 新装一个文件完成;
# 历史 upgrade / upgrade-modules 增量脚本已并入基线并移除; 可选演示种子在 manifest/sql/demo/

# 前端
cd web_src
yarn dev            # 开发
yarn build          # 生产构建 (产物 .output/)
yarn generate       # 静态生成
```

## 🤝 开源助力

- **开源协议**：本项目遵循 [Apache License 2.0](./LICENSE) 开源协议发布。在遵守协议条款的前提下，您可以自由地使用、复制、修改与分发本软件（包括商业用途）。

- **免责声明**：本软件按"现状"提供，不做任何明示或暗示的担保或保证（包括但不限于适销性、特定用途适用性与不侵权）。因使用或无法使用本软件而产生的任何损失，作者不承担任何赔偿责任。

- **贡献参与**：开源的系统少不了大家的参与。如果您在体验过程中发现问题或 BUG，欢迎到 [Issue](../../issues) 中反馈；也欢迎提交 Pull Request 共同完善，谢谢！

- **鼓励支持**：如果觉得本项目不错，请不要吝啬您的赞许和鼓励，给我们 ⭐ STAR ⭐ 吧！您的支持是我们持续迭代的最大动力。

### 👍 支持我们

商务合作、定制服务，请搜索微信号：**hinahy**，添加微信咨询了解 🤝。

## License

[Apache License 2.0](LICENSE)
