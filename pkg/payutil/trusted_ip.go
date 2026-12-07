package payutil

import (
	"net/http"
	"net/netip"
	"strings"
)

// cloudflarePrefixes 维护 Cloudflare 官方 IPv4 与 IPv6 回源网段，
// 用于在可信代理链解析中识别经由 Cloudflare 转发的请求并安全采信 CF-Connecting-IP。
var cloudflarePrefixes = mustParsePrefixes(
	"173.245.48.0/20",
	"103.21.244.0/22",
	"103.22.200.0/22",
	"103.31.4.0/22",
	"141.101.64.0/18",
	"108.162.192.0/18",
	"190.93.240.0/20",
	"188.114.96.0/20",
	"197.234.240.0/22",
	"198.41.128.0/17",
	"162.158.0.0/15",
	"104.16.0.0/13",
	"104.24.0.0/14",
	"172.64.0.0/13",
	"131.0.72.0/22",
	"2400:cb00::/32",
	"2606:4700::/32",
	"2803:f800::/32",
	"2405:b500::/32",
	"2405:8100::/32",
	"2a06:98c0::/29",
	"2c0f:f248::/32",
)

func mustParsePrefixes(cidrs ...string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(cidrs))
	for _, c := range cidrs {
		out = append(out, netip.MustParsePrefix(c))
	}
	return out
}

// IsCloudflareIP 判断目标 IP 是否落在 Cloudflare 官方回源网段内。
func IsCloudflareIP(ip netip.Addr) bool {
	if !ip.IsValid() {
		return false
	}
	unmapped := ip.Unmap()
	for _, p := range cloudflarePrefixes {
		if p.Contains(unmapped) {
			return true
		}
	}
	return false
}

// IsTrustedProxyIP 判断地址是否属于可信内网代理（回环、RFC1918/ULA 私网或链路本地地址）。
func IsTrustedProxyIP(ip netip.Addr) bool {
	if !ip.IsValid() {
		return false
	}
	u := ip.Unmap()
	return u.IsLoopback() || u.IsPrivate() || u.IsLinkLocalUnicast()
}

// ExtractTrustedClientIP 沿可信代理链抗伪造地提取真实客户端 IP（参考生产防伪造实践）：
//  1. 若直连对端（RemoteAddr）既非内网代理也非 Cloudflare，则直接返回 RemoteAddr（客户端伪造的 XFF 全部忽略）；
//  2. 若直连对端为 Cloudflare 回源，优先采信 CF-Connecting-IP；
//  3. 若直连对端为内网入口代理，则从右向左逆序扫描 X-Forwarded-For，跳过内网代理跳，
//     遇到首个公网跳时：若为 Cloudflare 则采信 CF-Connecting-IP，否则即视为真实客户端 IP。
func ExtractTrustedClientIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	peerStr := stripPort(strings.TrimSpace(r.RemoteAddr))
	peer, err := netip.ParseAddr(peerStr)
	if err != nil {
		return ""
	}
	peer = peer.Unmap()

	if IsCloudflareIP(peer) {
		if cf := parseSingleAddr(r.Header.Get("CF-Connecting-IP")); cf.IsValid() {
			return cf.String()
		}
		return peer.String()
	}
	if !IsTrustedProxyIP(peer) {
		// 直连对端已是公网客户端，禁止采信其自报的 X-Forwarded-For 防止伪造绕过白名单
		return peer.String()
	}

	xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For"))
	if xff != "" {
		hops := strings.Split(xff, ",")
		for i := len(hops) - 1; i >= 0; i-- {
			hop := parseSingleAddr(hops[i])
			if !hop.IsValid() || !hop.IsGlobalUnicast() || IsTrustedProxyIP(hop) {
				continue
			}
			if IsCloudflareIP(hop) {
				if cf := parseSingleAddr(r.Header.Get("CF-Connecting-IP")); cf.IsValid() {
					return cf.String()
				}
				continue
			}
			return hop.String()
		}
	}

	if xri := parseSingleAddr(r.Header.Get("X-Real-IP")); xri.IsValid() && !IsTrustedProxyIP(xri) {
		return xri.String()
	}
	return peer.String()
}

func parseSingleAddr(raw string) netip.Addr {
	s := stripPort(strings.TrimSpace(raw))
	if s == "" {
		return netip.Addr{}
	}
	addr, err := netip.ParseAddr(s)
	if err != nil {
		return netip.Addr{}
	}
	return addr.Unmap()
}
