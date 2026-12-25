// Package emredis 内嵌 Redis (miniredis): 单二进制零依赖演示场景下,
// 配置 redis.embed=true 时在进程内启动一个 Redis 协议兼容的内存服务,
// 并把 gredis 的 default 组重定向到它 —— 客户拿到二进制即可跑通全部功能
// (登录 RSA 密钥/JWT 黑名单/失败锁定/SSE 通知广播等), 无需安装 Redis。
//
// 定位: 仅供演示/试用 (数据不落盘, 重启即失); 生产必须关闭 embed 指向真实 Redis。
// miniredis 兼容本项目用到的全部命令族 (GETDEL/SET NX PX/EXPIRE/INCR/pub-sub 等);
// 不支持的边缘命令 (如 INFO 的字段全集) 仅影响监控页展示精度。
package emredis

import (
	"context"

	"github.com/alicebob/miniredis/v2"
	"github.com/gogf/gf/v2/database/gredis"
	"github.com/gogf/gf/v2/frame/g"
)

// server 持有内嵌实例生命周期 (进程级, 随进程退出回收)。
var server *miniredis.Miniredis

// Start 按配置启动内嵌 Redis 并重定向 gredis default 组。
// 必须在任何 g.Redis() 首次使用之前调用 (gredis 实例按组名缓存,
// 已创建的实例不受 SetConfig 影响) —— 本项目 Redis 使用全部发生在
// 请求/任务期 (无 init 期使用), 在 Main 启动早期调用即可。
func Start(ctx context.Context) error {
	if !g.Cfg().MustGet(ctx, "redis.embed", false).Bool() {
		return nil
	}
	s := miniredis.NewMiniRedis()
	// 随机空闲端口, 避免与部署机上真实 Redis 撞 6379。
	if err := s.StartAddr("127.0.0.1:0"); err != nil {
		return err
	}
	server = s
	// 保留文件里 db 等其他设置, 只改地址。
	rc := gredis.Config{Address: s.Addr()}
	if v := g.Cfg().MustGet(ctx, "redis.default.db", 0); v.Int() > 0 {
		rc.Db = v.Int()
	}
	gredis.SetConfig(&rc, "default")
	g.Log().Warningf(ctx, "内嵌 Redis (miniredis) 已启动: %s —— 仅供演示, 数据不落盘; 生产请关闭 redis.embed 并指向真实 Redis", s.Addr())
	return nil
}
