// Package ipx 可信代理感知的客户端 IP 解析。
//
// 背景: GoFrame 的 GetClientIp() 无条件采信 X-Forwarded-For 首元素,
// 客户端伪造该头即可轮换 IP, 绕过一切按 IP 的频控 (全局限流 / public-key /
// captcha / tenant-info / 登录失败锁定 / 找回密码发码)。本包改为仅当直连
// 对端命中可信代理段 (security.trustedProxies) 时才采信转发头, 否则一律以
// 对端 IP 为准 —— 前置 nginx 正常传递真实 IP, 公网直连伪造头失效。
//
// 配置缺省时信任内置非公网网段: 环回 / RFC1918 私网 / CGNAT (100.64/10, 云上
// SLB 常用) / ULA / 链路本地 —— 公网攻击者的直连对端永不命中; 显式配置
// security.trustedProxies 后整体替代默认值 (公网 LB 前置时须追加其出口段)。
package ipx

import (
	"context"
	"net"
	"strings"
	"sync"

	"github.com/gogf/gf/v2/frame/g"
	"github.com/gogf/gf/v2/net/ghttp"
)

// defaultTrustedCIDRs 非公网可路由网段: 覆盖 docker 网络 / 内网反代 / 云上 LB。
var defaultTrustedCIDRs = []string{
	"127.0.0.0/8",
	"::1/128",
	"10.0.0.0/8",
	"172.16.0.0/12",
	"192.168.0.0/16",
	"100.64.0.0/10",
	"169.254.0.0/16",
	"fc00::/7",
	"fe80::/10",
}

// trustState 可信段缓存 (once 只读配置一次, 与 ratelimit 同语义: 变更需重启)。
type trustState struct {
	once  sync.Once
	cidrs []*net.IPNet
}

var state = &trustState{}

// trustedCIDRs 读取并缓存可信代理段。配置缺省/为空时使用内置非公网网段;
// 非法条目忽略并告警, 不整体拒绝启动。
func trustedCIDRs(ctx context.Context) []*net.IPNet {
	state.once.Do(func() {
		v, err := g.Cfg().Get(ctx, "security.trustedProxies")
		if err != nil {
			g.Log().Warningf(ctx, "读取 security.trustedProxies 失败, 使用内置默认可信段: %v", err)
		}
		list := v.Strings()
		if len(list) == 0 {
			list = defaultTrustedCIDRs
		}
		for _, s := range list {
			s = strings.TrimSpace(s)
			if s == "" {
				continue
			}
			if strings.Contains(s, "/") {
				if _, n, perr := net.ParseCIDR(s); perr == nil {
					state.cidrs = append(state.cidrs, n)
					continue
				}
			} else if ip := net.ParseIP(s); ip != nil {
				// 单个 IP 视为 /32 (/128) 主机段, 方便运维直写
				bits := 32
				if ip.To4() == nil {
					bits = 128
				}
				state.cidrs = append(state.cidrs, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
				continue
			}
			g.Log().Warningf(ctx, "security.trustedProxies 含无效条目 %q, 已忽略", s)
		}
	})
	return state.cidrs
}

// isTrusted 判断直连对端 IP 是否命中可信代理段。
func isTrusted(remote string, cidrs []*net.IPNet) bool {
	ip := net.ParseIP(strings.TrimSpace(remote))
	if ip == nil {
		return false
	}
	for _, n := range cidrs {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// pickClient 按可信判定挑选客户端 IP: 对端可信时依次采信 X-Forwarded-For 首元素、
// X-Real-IP (均需通过 IP 格式校验), 否则一律以对端 IP 为准。
func pickClient(remote string, trusted bool, xff, xRealIP string) string {
	if trusted {
		if first, _, _ := strings.Cut(xff, ","); first != "" {
			if ip := strings.TrimSpace(first); net.ParseIP(ip) != nil {
				return ip
			}
		}
		if ip := strings.TrimSpace(xRealIP); net.ParseIP(ip) != nil {
			return ip
		}
	}
	return remote
}

// FromRequest 解析请求的真实客户端 IP (安全敏感场景一律用它, 不要用 GetClientIp)。
func FromRequest(ctx context.Context, r *ghttp.Request) string {
	remote := r.GetRemoteIp()
	if remote == "" {
		return "unknown"
	}
	return pickClient(remote, isTrusted(remote, trustedCIDRs(ctx)),
		r.Header.Get("X-Forwarded-For"), r.Header.Get("X-Real-IP"))
}

// FromContext 从请求上下文解析真实客户端 IP (logic 层使用; 无请求时返回 "unknown")。
func FromContext(ctx context.Context) string {
	if r := g.RequestFromCtx(ctx); r != nil {
		return FromRequest(ctx, r)
	}
	return "unknown"
}
