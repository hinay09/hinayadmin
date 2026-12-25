package cmd

import (
	"bytes"
	"context"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
	"github.com/gogf/gf/v2/os/gcmd"
	"hinay.cn/admin/internal/controller/system"

	"hinay.cn/admin/internal/controller/ai"
	"hinay.cn/admin/internal/controller/auth"
	"hinay.cn/admin/internal/controller/cms"
	"hinay.cn/admin/internal/controller/flow"
	"hinay.cn/admin/internal/controller/leave"
	"hinay.cn/admin/internal/controller/message"
	"hinay.cn/admin/internal/controller/post"
	"hinay.cn/admin/internal/dbinit"
	"hinay.cn/admin/internal/emredis"
	"hinay.cn/admin/internal/logic/casbinx"
	"hinay.cn/admin/internal/middleware"
	"hinay.cn/admin/internal/ormfill"
	"hinay.cn/admin/internal/packed"
	"hinay.cn/admin/internal/service"
	"hinay.cn/admin/internal/storage"
	"hinay.cn/admin/utility/tenantx"
)

// Main 启动 HTTP 服务。
var Main = gcmd.Command{
	Name:  "main",
	Usage: "main",
	Brief: "start http server",
	Func: func(ctx context.Context, _ *gcmd.Parser) error {
		// 首次启动: 配置文件缺失时按零依赖演示默认值 (SQLite + 内嵌 Redis,
		// 密钥随机) 自动生成一份, 方便后续手工编辑; 已有配置绝不触碰。
		// gcfg 默认搜索 工作目录与可执行文件目录 的 manifest/config。
		if err := ensureConfig(ctx); err != nil {
			return err
		}

		// 内嵌 Redis (redis.embed=true 时): 必须在任何 g.Redis() 首次使用之前
		// 重定向 default 组 —— 本项目 Redis 使用全部发生在请求/任务期。
		if err := emredis.Start(ctx); err != nil {
			return err
		}

		// 数据库类型守卫 (须在任何数据库访问之前): 配置的 database.*.type 必须已装
		// ormfill 钩子 (审计填充 + 租户注入), 否则拒绝启动 —— 静默失效比启动失败危险。
		if err := ormfill.Guard(ctx); err != nil {
			return err
		}

		// SQLite 零依赖模式: 空库自动执行基线建表+种子 (幂等; MySQL 走 make initdb)。
		if err := dbinit.Ensure(ctx); err != nil {
			return err
		}

		// 预加载 Casbin 策略 (失败仅打日志, 不阻断启动)
		if _, err := casbinx.Reload(ctx); err != nil {
			g.Log().Warningf(ctx, "casbin reload on startup failed: %v", err)
		}

		// 多租户 + 本地存储形态告警 (docs/multi-tenant.md §6-file 评审四):
		// /upload 静态路由公开且无租户校验 —— "知 URL 即可访问";
		// SaaS 生产形态推荐 s3 私有桶 + 预签名, local+多租户定位私有部署/接受边界场景。
		if tenantx.Enabled(ctx) {
			if st, serr := storage.Current(ctx); serr == nil && st.Type() == storage.TypeLocal {
				g.Log().Warningf(ctx, "[multi-tenant] file.storage.type=local: /upload 静态文件公开可访问且无租户校验, 生产环境建议切换 s3 私有桶+预签名")
			}
		}

		// 启动定时任务调度 (失败仅打日志, 不阻断启动)
		if err := service.Job().Start(ctx); err != nil {
			g.Log().Warningf(ctx, "job scheduler start failed: %v", err)
		}

		s := g.Server()

		// 健康检查
		s.BindHandler("GET:/health", func(r *ghttp.Request) {
			r.Response.WriteJsonExit(g.Map{"code": 0, "message": "ok"})
		})

		// API 路由
		s.Group("/api/v1", func(grp *ghttp.RouterGroup) {
			// 注意: OperationLog 与 AccessLog 必须在 ghttp.MiddlewareHandlerResponse
			// 之外层注册, 其 defer 阶段才能读到最终响应的业务码与 HTTP 状态
			grp.Middleware(
				middleware.CORS,
				middleware.RequestId,
				middleware.RateLimit,
				middleware.SecurityHeaders,
				middleware.RequestGuard,
				middleware.OperationLog,
				middleware.AccessLog,
				ghttp.MiddlewareHandlerResponse,
			)

			// 鉴权
			grp.Group("/", func(sec *ghttp.RouterGroup) {
				sec.Middleware(middleware.Auth, middleware.Casbin)
				sec.Bind(
					ai.NewV1(),
					auth.NewV1(),
					cms.NewV1(),
					flow.NewV1(),
					leave.NewV1(),
					message.NewV1(),
					post.NewV1(),
					system.NewV1(),
				)
			})
		})

		// 微信公众号回调 (占位): 微信服务器直接调用, 不走鉴权;
		// 部署时需将 /wechat/callback 暴露公网 (nginx 反代规则同 /upload)。
		s.BindHandler("/wechat/callback", func(r *ghttp.Request) {
			service.Wechat().Callback(r)
		})

		// 上传文件静态服务(替代 AddStaticPath, 以便附加安全响应头): 仅本地存储注册。
		// S3 兼容存储模式下文件在对象存储, 访问走预签名 URL 直连, 本路由无意义;
		// 配置在 sys_config (file.storage.type), 启动时读取一次, 切换存储类型后需重启生效。
		if st, serr := storage.Current(ctx); serr != nil {
			g.Log().Warningf(ctx, "resolve file storage failed, fallback to local static serve: %v", serr)
			s.BindHandler("/upload/*path", serveUploadFile)
		} else if st.Type() == storage.TypeLocal {
			// 上传侧已做扩展名白名单与内容嗅探拦截(见 logic/system/file.go), 此处再加
			// nosniff + 非图片强制下载, 纵深防御浏览器将上传内容当页面执行(存储型 XSS)。
			s.BindHandler("/upload/*path", serveUploadFile)
		}

		// bindata 单二进制模式: 内嵌前端 SPA 静态托管, 前后端同源, 无需 nginx/Nuxt。
		// 兜底路由优先级最低 —— /api /upload /swagger /health 等已注册路由不受影响。
		if packed.HasWebDist {
			s.BindHandler("/*", serveSPA)
			g.Log().Info(ctx, "bindata 模式: 内嵌前端静态资源已挂载 (SPA 兜底)")
		}

		s.Run()
		return nil
	},
}

// uploadRoot 上传文件物理根目录。
const uploadRoot = "resource/upload"

// serveUploadFile 带安全头的上传文件静态服务。
// 安全约束: 路径清洗后必须仍位于 uploadRoot 之下, 阻止 ../ 路径穿越。
func serveUploadFile(r *ghttp.Request) {
	root, err := filepath.Abs(uploadRoot)
	if err != nil {
		r.Response.WriteStatus(http.StatusInternalServerError)
		return
	}
	rel := r.Get("path").String()
	// 以 "/" 前缀做 Clean, 使 ".." 无法爬出根目录
	full := filepath.Join(root, filepath.Clean("/"+rel))
	if !strings.HasPrefix(full, root+string(filepath.Separator)) {
		r.Response.WriteStatus(http.StatusForbidden)
		return
	}
	fi, serr := os.Stat(full)
	if serr != nil || fi.IsDir() {
		r.Response.WriteStatus(http.StatusNotFound)
		return
	}

	h := r.Response.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Cache-Control", "public, max-age=86400")
	if storage.IsInlineExt(filepath.Ext(full)) {
		h.Set("Content-Disposition", "inline")
	} else {
		h.Set("Content-Disposition", "attachment")
	}
	r.Response.ServeFile(full)
}

// spaCSP 内嵌前端页面的 CSP, 与 web_src/nginx.conf 保持一致
// (Nuxt 水合脚本需要 script-src 'unsafe-inline')。
const spaCSP = "default-src 'self'; script-src 'self' 'unsafe-inline'; script-src-attr 'none'; " +
	"style-src 'self' 'unsafe-inline'; img-src 'self' data: blob:; font-src 'self' data:; " +
	"connect-src 'self'; object-src 'none'; base-uri 'self'; frame-ancestors 'self'"

// serveSPA bindata 模式的前端静态服务: 命中静态文件直接返回 (带缓存与安全头),
// 未命中的无扩展名路径按 SPA 约定回退 index.html (no-cache, 前端路由接管)。
// 仅 bindata 构建注册; packed.WebDist 为内嵌文件系统, 天然无路径穿越面。
func serveSPA(r *ghttp.Request) {
	upath := r.URL.Path
	// 未知 API 路径不吞掉 404 —— 否则客户端会拿到 200 + HTML, 排障困难。
	if strings.HasPrefix(upath, "/api/") {
		r.Response.WriteStatus(http.StatusNotFound)
		return
	}
	fsys := packed.WebDist
	if fsys == nil {
		r.Response.WriteStatus(http.StatusNotFound)
		return
	}

	name := strings.TrimPrefix(path.Clean("/"+upath), "/")
	// 根路径直接指向 SPA 入口 (path.Base("") == "." 会被下面的扩展名判断误杀)。
	if name == "" {
		serveSPAFile(r, fsys, "index.html")
		return
	}
	if fi, err := fs.Stat(fsys, name); err == nil && !fi.IsDir() {
		serveSPAFile(r, fsys, name)
		return
	}
	// 带扩展名的资源未命中按 404 —— 避免陈旧构建的 chunk 引用拿到 HTML 更难定位。
	if strings.Contains(path.Base(name), ".") {
		r.Response.WriteStatus(http.StatusNotFound)
		return
	}
	serveSPAFile(r, fsys, "index.html")
}

// serveSPAFile 从内嵌文件系统读取并输出静态文件, 附缓存策略与安全响应头。
func serveSPAFile(r *ghttp.Request, fsys fs.FS, name string) {
	data, err := fs.ReadFile(fsys, name)
	if err != nil {
		r.Response.WriteStatus(http.StatusNotFound)
		return
	}
	h := r.Response.Header()
	h.Set("X-Content-Type-Options", "nosniff")
	h.Set("Referrer-Policy", "strict-origin-when-cross-origin")
	if strings.HasSuffix(name, ".html") {
		// HTML 入口与 SPA 壳: 不缓存, 保证发版后刷新即生效。
		h.Set("Cache-Control", "no-cache")
		h.Set("Content-Security-Policy", spaCSP)
		h.Set("X-Frame-Options", "SAMEORIGIN")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
	} else if strings.HasPrefix(name, "_nuxt/") {
		// _nuxt 产物文件名带内容哈希, 可长缓存。
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "public, max-age=86400")
	}
	http.ServeContent(r.Response.Writer, r.Request, path.Base(name), time.Time{}, bytes.NewReader(data))
}
