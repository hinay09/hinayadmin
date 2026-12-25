ROOT_DIR    = $(shell pwd)
NAMESPACE   = "default"
DEPLOY_NAME = "hinay-admin"
DOCKER_NAME = "hinay-admin"

include ./hack/hack-cli.mk
include ./hack/hack.mk

# ===== Hinay Admin 自定义命令 =====

# 本地运行后端 (开发模式)
.PHONY: run
run:
	@go run main.go

# 初始化数据库 (请在 manifest/config/config.yaml 中配好 MySQL 连接)
# 默认: make initdb DB_USER=root DB_PASS=hinay_admin DB_NAME=hinay_admin DB_HOST=127.0.0.1 DB_PORT=3306
# 覆写: make initdb DB_USER=xxx DB_PASS=xxx DB_NAME=xxx
DB_USER ?= root
DB_PASS ?= hinay_admin
DB_NAME ?= hinay_admin
DB_HOST ?= 127.0.0.1
DB_PORT ?= 3306

.PHONY: initdb
initdb:
	@echo ">> 确保数据库 $(DB_NAME) 存在"
	@mysql -u$(DB_USER) -p'$(DB_PASS)' -h$(DB_HOST) -P$(DB_PORT) -e "CREATE DATABASE IF NOT EXISTS $(DB_NAME) DEFAULT CHARSET utf8mb4 COLLATE utf8mb4_general_ci;"
	@echo ">> 执行 manifest/sql/init.sql"
	@mysql -u$(DB_USER) -p'$(DB_PASS)' -h$(DB_HOST) -P$(DB_PORT) $(DB_NAME) < manifest/sql/init.sql
	@echo ">> 数据库初始化完成"

# 仅编译验证
.PHONY: vet
vet:
	@go vet ./...

# MySQL 基线 -> 目标方言基线转换 (tools/sqlconv; init.sql 变更后须重跑并提交产物)
# 用法: make gen-sql DIALECT=pgsql   (可选: sqlite|pgsql|mssql|oracle|dm)
# sqlite 产物经临时库回放实测; 其余方言按公开语法文档实现, 未经真实实例回放, 见产物头注释。
DIALECT ?= sqlite
.PHONY: gen-sql
gen-sql:
	@go run ./tools/sqlconv -dialect $(DIALECT)

# 快捷别名: 重新生成 sqlite 基线 (bindata 演示依赖; make dist 会自动重跑)
.PHONY: gen-sqlite-sql
gen-sqlite-sql:
	@go run ./tools/sqlconv -dialect sqlite

# 单二进制安装包: 前端 SPA 静态构建 -> SQLite 基线转换 -> 资源拷贝 -> bindata 嵌入编译
# 产物 server/hinay-admin 自带前端/配置模板/SQLite 基线, 部署机执行 ./hinay-admin 即可运行
# (首启动自动生成零依赖配置: SQLite + 内嵌 Redis + 自动建库; ./hinay-admin install 可带参生成)
.PHONY: dist
dist:
	@echo ">> 前端 SPA 构建 (web_src/.output/public)"
	@cd ../web_src && yarn build:spa
	@go run ./tools/sqlconv -dialect sqlite
	@bash tools/dist-assets.sh
	@go build -tags bindata -ldflags="-s -w" -o hinay-admin .
	@echo ">> 单二进制构建完成: server/hinay-admin (部署: ./hinay-admin 即可, 或先 ./hinay-admin install 定制配置)"

# 交叉编译发布: 同一份 bindata 资源, 产出全平台二进制到 server/dist/
# (纯 Go 依赖链, CGO_ENABLED=0; 数据库/redis 选型为运行时配置, 见 README「单二进制部署」)
RELEASE_TARGETS ?= linux/amd64 linux/arm64 windows/amd64 darwin/amd64 darwin/arm64
.PHONY: release
release:
	@echo ">> 前端 SPA 构建 (web_src/.output/public)"
	@cd ../web_src && yarn build:spa
	@go run ./tools/sqlconv -dialect sqlite
	@bash tools/dist-assets.sh
	@mkdir -p dist
	@for t in $(RELEASE_TARGETS); do \
		os=$${t%/*}; arch=$${t#*/}; \
		out=dist/hinay-admin-$$os-$$arch; \
		if [ "$$os" = "windows" ]; then out=$$out.exe; fi; \
		echo ">> 构建 $$out"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -tags bindata -ldflags="-s -w" -o $$out . || exit 1; \
	done
	@echo ">> 交叉编译完成, 产物在 server/dist/"

# 交叉编译 (前后端分离形态): 仅后端, 不带 bindata —— 前端独立部署
# (web_src yarn build -> .output 经 Node/Nginx 或 Dockerfile; 驱动同常规构建, 见 main.go)
.PHONY: release-plain
release-plain:
	@mkdir -p dist
	@for t in $(RELEASE_TARGETS); do \
		os=$${t%/*}; arch=$${t#*/}; \
		out=dist/hinay-admin-plain-$$os-$$arch; \
		if [ "$$os" = "windows" ]; then out=$$out.exe; fi; \
		echo ">> 构建 $$out"; \
		CGO_ENABLED=0 GOOS=$$os GOARCH=$$arch go build -ldflags="-s -w" -o $$out . || exit 1; \
	done
	@echo ">> 交叉编译完成 (前后端分离, 仅后端), 产物在 server/dist/"

.PHONY: tenant-lint
tenant-lint: ## 多租户工程规约静态检查 (手写DML/Cache/tenant_id条件/外键)
	@bash tools/tenant-lint.sh

# 代码格式化
.PHONY: fmt
fmt:
	@gofmt -s -w .

# 清理依赖
.PHONY: tidy
tidy:
	@go mod tidy

# CRUD 代码生成器: 从 init.sql 解析表 DDL, 生成前后端完整增删改查 + 种子 SQL
# 用法: make gen-crud TABLE=biz_article TITLE="文章管理" [MOD=article] [NO_SCOPE=1] [DRY=1]
.PHONY: gen-crud
gen-crud:
	@if [ -z "$(TABLE)" ]; then echo "用法: make gen-crud TABLE=<表名> TITLE=\"中文标题\" [MOD=模块名] [NO_SCOPE=1] [DRY=1]"; exit 1; fi
	@if [ -n "$(DRY)" ]; then \
		go run ./tools/crudgen -table $(TABLE) -title "$(TITLE)" $(if $(MOD),-mod $(MOD),) $(if $(NO_SCOPE),-no-scope,) -dry; \
	else \
		go run ./tools/crudgen -table $(TABLE) -title "$(TITLE)" $(if $(MOD),-mod $(MOD),) $(if $(NO_SCOPE),-no-scope,); \
	fi

# sys_api 种子 SQL 生成器: 扫描 api/ 的 g.Meta 路由自动生成 INSERT IGNORE (补齐手写 API 的种子)
# 用法: make gen-api-sql [PKG=flow] [OUT=manifest/sql/gen/xxx.sql] [CHECK=1]
.PHONY: gen-api-sql
gen-api-sql:
	@go run ./tools/genapi $(if $(PKG),-pkg $(PKG),) $(if $(OUT),-out $(OUT),) $(if $(CHECK),-check,)
