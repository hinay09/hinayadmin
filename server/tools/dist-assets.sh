#!/usr/bin/env bash
# 把 bindata 构建需要的资源拷贝进 internal/packed:
#   1. 前端 SPA 构建产物 (web_src/.output/public, 需先 yarn build:spa) -> webdist/
#   2. 配置模板 manifest/config/{config.yaml.default, config.demo.yaml}
#   3. SQLite 基线 manifest/sql/init.sqlite.sql (需先 make gen-sqlite-sql / dist 自动执行)
# 以上拷贝都是构建期生成物, 已 gitignore, 不入库。
set -euo pipefail

ROOT="$(cd "$(dirname "$0")/.." && pwd)"
WEB_OUT="$ROOT/../web_src/.output/public"
PACKED="$ROOT/internal/packed"

if [ ! -f "$WEB_OUT/index.html" ]; then
    echo "未找到前端 SPA 构建产物 $WEB_OUT" >&2
    echo "请先执行: cd ../web_src && yarn build:spa" >&2
    exit 1
fi
if [ ! -f "$ROOT/manifest/sql/init.sqlite.sql" ]; then
    echo "未找到 SQLite 基线 manifest/sql/init.sqlite.sql" >&2
    echo "请先执行: make gen-sqlite-sql" >&2
    exit 1
fi

rm -rf "$PACKED/webdist"
mkdir -p "$PACKED"
cp -R "$WEB_OUT" "$PACKED/webdist"
cp "$ROOT/manifest/config/config.yaml.default" "$PACKED/config.yaml.default"
cp "$ROOT/manifest/config/config.demo.yaml" "$PACKED/config.demo.yaml"
cp "$ROOT/manifest/sql/init.sqlite.sql" "$PACKED/init.sqlite.sql"
cp "$ROOT/manifest/sql/init.sql" "$PACKED/init.sql"

echo ">> bindata 资源就绪: internal/packed/{webdist, config.yaml.default, config.demo.yaml, init.sqlite.sql, init.sql}"
