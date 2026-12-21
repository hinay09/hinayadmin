package ipx

import (
	"net"
	"testing"
)

// setTrustedForTest 覆盖可信段缓存并注册还原。
func setTrustedForTest(t *testing.T, cidrList ...string) {
	t.Helper()
	old := state
	state = &trustState{}
	state.once.Do(func() {}) // 标记已触发, 阻止再读配置
	for _, s := range cidrList {
		_, n, err := net.ParseCIDR(s)
		if err != nil {
			t.Fatalf("bad test cidr %q: %v", s, err)
		}
		state.cidrs = append(state.cidrs, n)
	}
	t.Cleanup(func() { state = old })
}

// TestPickClientUntrustedPeer 对端不可信 (公网直连): 伪造的 XFF / X-Real-IP 一律忽略。
func TestPickClientUntrustedPeer(t *testing.T) {
	setTrustedForTest(t, "10.0.0.0/8")
	remote := "203.0.113.9" // 公网对端 (TEST-NET-3)
	if got := pickClient(remote, isTrusted(remote, state.cidrs), "127.0.0.1", "1.2.3.4"); got != remote {
		t.Fatalf("不可信对端应以对端 IP 为准, got %q", got)
	}
}

// TestPickClientTrustedPeer 对端可信 (内网反代): 采信 XFF 首元素, 缺失时 X-Real-IP 兜底。
func TestPickClientTrustedPeer(t *testing.T) {
	setTrustedForTest(t, "172.16.0.0/12")
	remote := "172.18.0.2" // docker 网络中的 nginx 容器
	trusted := isTrusted(remote, state.cidrs)
	if !trusted {
		t.Fatalf("docker 网段对端应判定为可信")
	}
	if got := pickClient(remote, trusted, "203.0.113.9, 172.18.0.2", ""); got != "203.0.113.9" {
		t.Fatalf("可信对端应取 XFF 首元素, got %q", got)
	}
	if got := pickClient(remote, trusted, "", "198.51.100.7"); got != "198.51.100.7" {
		t.Fatalf("XFF 缺失应回退 X-Real-IP, got %q", got)
	}
	if got := pickClient(remote, trusted, "", ""); got != remote {
		t.Fatalf("转发头全缺失应回退对端 IP, got %q", got)
	}
}

// TestPickClientMalformedHeaders 转发头内容非法 (伪造垃圾值) 时不得作为频控键。
func TestPickClientMalformedHeaders(t *testing.T) {
	setTrustedForTest(t, "10.0.0.0/8")
	remote := "10.1.2.3"
	trusted := isTrusted(remote, state.cidrs)
	if got := pickClient(remote, trusted, "not-an-ip", "also-bad"); got != remote {
		t.Fatalf("非法转发头应回退对端 IP, got %q", got)
	}
}

// TestIsTrustedDefaults 内置默认段: 非公网网段命中, 公网 IP 不命中。
func TestIsTrustedDefaults(t *testing.T) {
	var defaults []*net.IPNet
	for _, s := range defaultTrustedCIDRs {
		_, n, err := net.ParseCIDR(s)
		if err != nil {
			t.Fatalf("内置默认段 %q 解析失败: %v", s, err)
		}
		defaults = append(defaults, n)
	}
	for _, ip := range []string{"127.0.0.1", "10.2.3.4", "172.18.0.2", "192.168.1.1", "100.64.0.1", "::1"} {
		if !isTrusted(ip, defaults) {
			t.Fatalf("非公网地址 %s 应命中默认可信段", ip)
		}
	}
	for _, ip := range []string{"203.0.113.9", "8.8.8.8", "2606:4700::1111"} {
		if isTrusted(ip, defaults) {
			t.Fatalf("公网地址 %s 不应命中默认可信段", ip)
		}
	}
}
