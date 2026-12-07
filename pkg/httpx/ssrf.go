package httpx

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"
)

var (
	// ErrOutboundURLInvalid 表示出站目标 URL 格式非法或协议不受支持。
	ErrOutboundURLInvalid = errors.New("httpx: invalid outbound url")
	// ErrOutboundHostBlocked 表示出站目标命中私网、回环、链路本地或云元数据网段（SSRF 拦截）。
	ErrOutboundHostBlocked = errors.New("httpx: outbound host or ip blocked by ssrf policy")
)

// OutboundURLOptions 控制面向商户回调/IM Webhook 等外部地址的 SSRF 与传输安全校验策略。
type OutboundURLOptions struct {
	AllowHTTP           bool // 是否允许明文 http://（生产环境必须为 false）
	AllowPrivateNetwork bool // 是否允许连接回环/RFC1918/内网地址（仅非 pro 本地联调显式开启）
}

// OutboundURLOptionsForMode 按 go-zero ServiceConf.Mode 构造出站安全策略：
// pro 模式恒定强制 HTTPS 且禁止任何内网/回环/元数据网段；仅非 pro 模式且 allowPrivateInDev=true 时放行本地联调。
func OutboundURLOptionsForMode(mode string, allowPrivateInDev bool) OutboundURLOptions {
	if strings.EqualFold(strings.TrimSpace(mode), "pro") || !allowPrivateInDev {
		return OutboundURLOptions{
			AllowHTTP:           false,
			AllowPrivateNetwork: false,
		}
	}
	return OutboundURLOptions{
		AllowHTTP:           true,
		AllowPrivateNetwork: true,
	}
}

// 额外需要阻断的非公网保留 CIDR（RFC 6598 CGNAT、IETF 协议保留、文档网段、基准测试网段、IPv4 保留段及 IPv6 特殊段）。
var extraBlockedPrefixes = mustParsePrefixes([]string{
	"0.0.0.0/8",          // RFC 1122 本网络
	"100.64.0.0/10",      // RFC 6598 CGNAT / 云厂商内网常用段
	"192.0.0.0/24",       // RFC 6890 IETF 协议分配
	"192.0.2.0/24",       // RFC 5737 TEST-NET-1
	"198.18.0.0/15",      // RFC 2544 基准测试网段
	"198.51.100.0/24",    // RFC 5737 TEST-NET-2
	"203.0.113.0/24",     // RFC 5737 TEST-NET-3
	"240.0.0.0/4",        // RFC 1112 保留地址及广播
	"64:ff9b::/96",       // RFC 6052 NAT64 熟知前缀
	"64:ff9b:1::/48",     // RFC 8215 本地 NAT64
	"100::/64",           // RFC 6666 丢弃前缀
	"2001:db8::/32",      // RFC 3849 文档示例段
	"2001::/23",          // RFC 2928 IETF 协议分配
	"fec0::/10",          // RFC 3879 已废弃站点本地地址
})

func mustParsePrefixes(cidrs []string) []netip.Prefix {
	out := make([]netip.Prefix, 0, len(cidrs))
	for _, s := range cidrs {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}

// IsForbiddenIP 判断目标 IP 是否属于非公网可路由地址（回环、RFC1918 私网、169.254 云元数据/链路本地、组播、CGNAT 等）。
func IsForbiddenIP(addr netip.Addr) bool {
	if !addr.IsValid() {
		return true
	}
	// 先解包 IPv4-mapped IPv6（如 ::ffff:127.0.0.1 / ::ffff:169.254.169.254），防止双栈绕过校验
	ip := addr.Unmap()
	if ip.IsLoopback() ||
		ip.IsPrivate() ||
		ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() ||
		ip.IsInterfaceLocalMulticast() ||
		ip.IsMulticast() ||
		ip.IsUnspecified() {
		return true
	}
	for _, pfx := range extraBlockedPrefixes {
		if pfx.Contains(ip) {
			return true
		}
	}
	return !ip.IsGlobalUnicast()
}

// ValidateOutboundURL 在发起出站 HTTP 请求或保存回调地址前执行静态 URL 与主机名安全校验：
// 拒绝非 https 协议（除非显式允许）、内嵌认证凭据（user:pass@host）、控制字符、本地/云元数据域名及非公网 IP 字面量。
func ValidateOutboundURL(rawURL string, opts OutboundURLOptions) error {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return fmt.Errorf("%w: empty url", ErrOutboundURLInvalid)
	}
	if len(trimmed) > 2048 {
		return fmt.Errorf("%w: url exceeds 2048 characters", ErrOutboundURLInvalid)
	}
	if strings.ContainsAny(trimmed, "\r\n\t") {
		return fmt.Errorf("%w: url contains control characters", ErrOutboundURLInvalid)
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" {
		return fmt.Errorf("%w: malformed url", ErrOutboundURLInvalid)
	}
	if u.User != nil {
		return fmt.Errorf("%w: userinfo in url is forbidden", ErrOutboundURLInvalid)
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "https":
	case "http":
		if !opts.AllowHTTP {
			return fmt.Errorf("%w: only https scheme is allowed", ErrOutboundURLInvalid)
		}
	default:
		return fmt.Errorf("%w: unsupported scheme %q", ErrOutboundURLInvalid, u.Scheme)
	}

	host := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(u.Hostname()), "."))
	if host == "" {
		return fmt.Errorf("%w: missing hostname", ErrOutboundURLInvalid)
	}
	if opts.AllowPrivateNetwork {
		return nil
	}

	// 阻断常见本机/集群内网/云元数据主机名
	if host == "localhost" ||
		strings.HasSuffix(host, ".localhost") ||
		strings.HasSuffix(host, ".local") ||
		strings.HasSuffix(host, ".internal") ||
		host == "metadata" ||
		host == "metadata.google.internal" ||
		host == "metadata.goog" {
		return fmt.Errorf("%w: hostname %q is not allowed", ErrOutboundHostBlocked, host)
	}

	if ip, parseErr := netip.ParseAddr(host); parseErr == nil {
		if IsForbiddenIP(ip) {
			return fmt.Errorf("%w: ip %s is not a public routable address", ErrOutboundHostBlocked, ip.String())
		}
	}
	return nil
}

// SafeDialContext 构造防 DNS Rebinding 与 SSRF 的安全拨号函数：
// 在建立 TCP 连接前统一解析目标域名，要求解析出的全部 IP 均为公网可路由地址，再直接拨号已校验 IP，避免二次 DNS 解析绕过。
func SafeDialContext(base *net.Dialer, allowPrivate bool) func(ctx context.Context, network, addr string) (net.Conn, error) {
	if base == nil {
		base = &net.Dialer{
			Timeout:   8 * time.Second,
			KeepAlive: 30 * time.Second,
		}
	}
	if allowPrivate {
		return base.DialContext
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		host, port, err := net.SplitHostPort(addr)
		if err != nil {
			return nil, fmt.Errorf("%w: invalid dial address %q", ErrOutboundURLInvalid, addr)
		}
		if ip, parseErr := netip.ParseAddr(host); parseErr == nil {
			if IsForbiddenIP(ip) {
				return nil, fmt.Errorf("%w: ip %s blocked", ErrOutboundHostBlocked, ip.String())
			}
			return base.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
		}

		ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
		if err != nil {
			return nil, err
		}
		if len(ips) == 0 {
			return nil, fmt.Errorf("%w: no ip resolved for host %q", ErrOutboundHostBlocked, host)
		}
		// 校验全部解析结果，防止恶意域名在 DNS 响应中混入内网 IP 绕过（DNS Rebinding / Multi-A 攻击）
		for _, ip := range ips {
			if IsForbiddenIP(ip) {
				return nil, fmt.Errorf("%w: host %q resolved to blocked ip %s", ErrOutboundHostBlocked, host, ip.String())
			}
		}

		var lastErr error
		for _, ip := range ips {
			conn, dialErr := base.DialContext(ctx, network, net.JoinHostPort(ip.Unmap().String(), port))
			if dialErr == nil {
				return conn, nil
			}
			lastErr = dialErr
		}
		return nil, lastErr
	}
}

// NewSafeWebhookClient 构造专用于外部商户回调与 IM Webhook 推送的安全 *http.Client：
// 强制禁用 3xx 重定向跟随、禁用环境变量代理绕过、内置 Dial 级 SSRF 与 DNS Rebinding 阻断。
func NewSafeWebhookClient(timeout time.Duration, opts OutboundURLOptions) *http.Client {
	if timeout <= 0 {
		timeout = 8 * time.Second
	}
	dialer := &net.Dialer{
		Timeout:   minDuration(timeout, 8*time.Second),
		KeepAlive: 30 * time.Second,
	}
	tr := &http.Transport{
		Proxy:                 nil, // 禁止读取环境 HTTP_PROXY，防止经代理穿透内网 SSRF 防护
		DialContext:           SafeDialContext(dialer, opts.AllowPrivateNetwork),
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          100,
		MaxIdleConnsPerHost:   20,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   minDuration(timeout, 8*time.Second),
		ExpectContinueTimeout: 1 * time.Second,
	}
	return &http.Client{
		Transport: tr,
		Timeout:   timeout,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}
