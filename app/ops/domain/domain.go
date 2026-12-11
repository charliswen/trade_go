// Package domain 提供平台运维与全局配置域（ops）的无状态核心领域规则：
// 1. 域名规范化、SSRF/DNS-Rebinding 安全校验与全链路探活（DNS/CNAME/TLS/HTTPS）；
// 2. 五类默认兜底域名按「国家主域 > 国家备域 > 全球主域 > 全球备域」确定性解析；
// 3. SSL/DNS 健康态分级（OK / WARN / UNVERIFIED）与全局 KV 参数值类型校验。
package domain

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"trade_go/app/ops/model"
	"trade_go/pkg/httpx"
)

// 域名类型常量、探活状态常量与敏感值脱敏占位符。
const (
	TypeCallback = 1 // 回调域名（CALLBACK）
	TypeReturn   = 2 // 同步跳转域名（RETURN）
	TypeCheckout = 3 // 收银台域名（CHECKOUT）
	TypeGateway  = 4 // 商户 API 网关域名（GATEWAY）
	TypeLogin    = 5 // 商户/管理登录域名（LOGIN）

	CheckStatusUnchecked = 0 // 未探测
	CheckStatusHealthy   = 1 // 健康
	CheckStatusWarn      = 2 // 告警（证书临期或 CNAME 未校验通过）
	CheckStatusFailed    = 3 // 异常（解析/TLS/HTTPS 不可达或被 SSRF 拦截）

	MaskedSecretPlaceholder = "******"
)

// EffectiveDomains 表示按国家优先级与主域名标记解析出的五类默认兜底域名。
type EffectiveDomains struct {
	CallbackDomain string `json:"callback_domain"` // 异步回调域名（domain_type=1）
	ReturnDomain   string `json:"return_domain"`   // 同步跳转域名（domain_type=2）
	CheckoutDomain string `json:"checkout_domain"` // 收银台域名（domain_type=3）
	GatewayDomain  string `json:"gateway_domain"`  // 商户 API 网关域名（domain_type=4）
	LoginDomain    string `json:"login_domain"`    // 商户/管理登录域名（domain_type=5）
}

// ResolveDefaultDomainsFromRows 按确定性优先级从启用域名集合中解析五类兜底域名：
// 1. 指定国家主域名（country_code==country, is_default=1）
// 2. 指定国家其他启用域名（country_code==country, 按 id ASC）
// 3. 全球主域名（country_code=="", is_default=1）
// 4. 全球其他启用域名（country_code=="", 按 id ASC）
func ResolveDefaultDomainsFromRows(rows []model.TOpsDomain, countryCode string) EffectiveDomains {
	var out EffectiveDomains
	if len(rows) == 0 {
		return out
	}

	country := strings.ToUpper(strings.TrimSpace(countryCode))
	countryDefault := make(map[int64]string, 5)
	countryAny := make(map[int64]string, 5)
	globalDefault := make(map[int64]string, 5)
	globalAny := make(map[int64]string, 5)

	for _, r := range rows {
		if r.Status != 1 {
			continue
		}
		u := strings.TrimRight(strings.TrimSpace(r.DomainUrl), "/")
		if u == "" {
			continue
		}
		rc := strings.ToUpper(strings.TrimSpace(r.CountryCode))
		if rc == "" {
			if r.IsDefault == 1 {
				if _, ok := globalDefault[r.DomainType]; !ok {
					globalDefault[r.DomainType] = u
				}
			}
			if _, ok := globalAny[r.DomainType]; !ok {
				globalAny[r.DomainType] = u
			}
		} else if country != "" && rc == country {
			if r.IsDefault == 1 {
				if _, ok := countryDefault[r.DomainType]; !ok {
					countryDefault[r.DomainType] = u
				}
			}
			if _, ok := countryAny[r.DomainType]; !ok {
				countryAny[r.DomainType] = u
			}
		}
	}

	pick := func(dt int64) string {
		if u := countryDefault[dt]; u != "" {
			return u
		}
		if u := countryAny[dt]; u != "" {
			return u
		}
		if u := globalDefault[dt]; u != "" {
			return u
		}
		return globalAny[dt]
	}

	out.CallbackDomain = pick(TypeCallback)
	out.ReturnDomain = pick(TypeReturn)
	out.CheckoutDomain = pick(TypeCheckout)
	out.GatewayDomain = pick(TypeGateway)
	out.LoginDomain = pick(TypeLogin)
	return out
}

// NormalizeURL 规范化平台域名地址：纯主机名自动补齐 https://，统一小写主机名并去除末尾斜杠。
func NormalizeURL(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", errors.New("domain_url is required")
	}
	if !strings.Contains(s, "://") {
		s = "https://" + s
	}
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return "", fmt.Errorf("invalid domain_url %q", raw)
	}
	u.Scheme = strings.ToLower(u.Scheme)
	u.Host = strings.ToLower(u.Host)
	u.Path = strings.TrimRight(u.Path, "/")
	u.RawQuery = ""
	u.Fragment = ""
	return strings.TrimRight(u.String(), "/"), nil
}

// ValidateURL 按当前运行模式校验域名合法性与 SSRF 安全基线（pro 模式强制 HTTPS 且禁止内网/回环/元数据地址）。
func ValidateURL(raw string, mode string, allowPrivateInDev bool) (string, error) {
	normalized, err := NormalizeURL(raw)
	if err != nil {
		return "", err
	}
	opts := httpx.OutboundURLOptionsForMode(mode, allowPrivateInDev)
	if err := httpx.ValidateOutboundURL(normalized, opts); err != nil {
		return "", err
	}
	return normalized, nil
}

// ClassifySSLStatus 计算域名的 SSL/DNS 健康分类（OK / WARN / UNVERIFIED），用于列表筛选与 KPI 统计。
func ClassifySSLStatus(row *model.TOpsDomain, warnDays int32) string {
	if row == nil {
		return "UNVERIFIED"
	}
	if warnDays <= 0 {
		warnDays = 30
	}
	if row.DnsVerified == 0 || row.LastCheckStatus == CheckStatusUnchecked {
		return "UNVERIFIED"
	}
	if row.LastCheckStatus == CheckStatusFailed || row.LastCheckStatus == CheckStatusWarn || row.SslDaysLeft <= int64(warnDays) {
		return "WARN"
	}
	return "OK"
}

// ValidateConfigValue 校验平台全局 KV 参数值是否符合声明的 value_type（string / int / bool / json）。
func ValidateConfigValue(valueType, rawValue string) error {
	switch strings.ToLower(strings.TrimSpace(valueType)) {
	case "", "string":
		return nil
	case "int":
		if _, err := strconv.ParseInt(strings.TrimSpace(rawValue), 10, 64); err != nil {
			return errors.New("config_value must be a valid integer")
		}
		return nil
	case "bool":
		v := strings.ToLower(strings.TrimSpace(rawValue))
		if v != "true" && v != "false" && v != "1" && v != "0" {
			return errors.New("config_value must be true/false/1/0")
		}
		return nil
	case "json":
		if !json.Valid([]byte(rawValue)) {
			return errors.New("config_value must be valid JSON")
		}
		return nil
	default:
		return errors.New("value_type must be one of string, int, bool, json")
	}
}

// ProbeResult 封装单次域名 DNS/CNAME/TLS/HTTPS 探活的结构化结果。
type ProbeResult struct {
	DomainURL     string
	Reachable     bool
	DNSVerified   bool
	ResolvedCNAME string
	ResolvedIPs   []string
	HTTPStatus    int32
	LatencyMs     int32
	TLSValid      bool
	SSLIssuer     string
	SSLExpiresAt  time.Time
	SSLDaysLeft   int32
	CheckStatus   int32
	Message       string
	CheckedAt     time.Time
}

// Probe 对目标域名执行防 SSRF / 防 DNS-Rebinding 的全链路探活（DNS 解析 -> CNAME 校验 -> TLS 证书 -> HTTPS 延迟）。
func Probe(ctx context.Context, rawURL, expectedCNAME string, opts httpx.OutboundURLOptions, timeout time.Duration, sslWarnDays int32) ProbeResult {
	now := time.Now().UTC()
	res := ProbeResult{
		DomainURL:   rawURL,
		CheckStatus: CheckStatusFailed,
		CheckedAt:   now,
	}
	if timeout <= 0 {
		timeout = 6 * time.Second
	}
	if sslWarnDays <= 0 {
		sslWarnDays = 30
	}

	normalized, err := NormalizeURL(rawURL)
	if err != nil {
		res.Message = err.Error()
		return res
	}
	res.DomainURL = normalized
	if err := httpx.ValidateOutboundURL(normalized, opts); err != nil {
		res.Message = fmt.Sprintf("URL 安全校验拦截: %v", err)
		return res
	}

	u, _ := url.Parse(normalized)
	host := u.Hostname()
	port := u.Port()
	if port == "" {
		if u.Scheme == "https" {
			port = "443"
		} else {
			port = "80"
		}
	}

	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// 1. 解析目标 IP 并校验全部 IP 均为公网可路由地址（防 DNS Rebinding / 多 A 记录夹带内网 IP）
	var resolvedAddrs []netip.Addr
	if literalIP, parseErr := netip.ParseAddr(host); parseErr == nil {
		if !opts.AllowPrivateNetwork && httpx.IsForbiddenIP(literalIP) {
			res.Message = fmt.Sprintf("目标 IP %s 被 SSRF 策略拦截", literalIP.String())
			return res
		}
		resolvedAddrs = []netip.Addr{literalIP.Unmap()}
	} else {
		ips, dnsErr := net.DefaultResolver.LookupNetIP(probeCtx, "ip", host)
		if dnsErr != nil || len(ips) == 0 {
			res.Message = fmt.Sprintf("DNS 解析失败: %v", dnsErr)
			return res
		}
		for _, ip := range ips {
			if !opts.AllowPrivateNetwork && httpx.IsForbiddenIP(ip) {
				res.Message = fmt.Sprintf("DNS 返回非公网 IP %s，已触发 SSRF 拦截", ip.String())
				return res
			}
			resolvedAddrs = append(resolvedAddrs, ip.Unmap())
		}
	}
	for _, ip := range resolvedAddrs {
		res.ResolvedIPs = append(res.ResolvedIPs, ip.String())
	}

	// 2. CNAME 核验
	wantCNAME := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(expectedCNAME)), ".")
	if cname, cErr := net.DefaultResolver.LookupCNAME(probeCtx, host); cErr == nil {
		res.ResolvedCNAME = strings.TrimSuffix(strings.ToLower(strings.TrimSpace(cname)), ".")
	}
	if wantCNAME == "" {
		res.DNSVerified = len(resolvedAddrs) > 0
	} else {
		res.DNSVerified = res.ResolvedCNAME != "" && (res.ResolvedCNAME == wantCNAME || strings.HasSuffix(res.ResolvedCNAME, "."+wantCNAME))
	}

	// 3. TLS 握手检查证书颁发者与剩余有效天数（使用 SafeDialContext 防二次 DNS Rebinding）
	baseDialer := &net.Dialer{Timeout: timeout}
	safeDial := httpx.SafeDialContext(baseDialer, opts.AllowPrivateNetwork)
	var warnings []string
	if !res.DNSVerified && wantCNAME != "" {
		warnings = append(warnings, fmt.Sprintf("CNAME 未匹配期望目标 %s（当前: %s）", wantCNAME, res.ResolvedCNAME))
	}

	if u.Scheme == "https" {
		rawConn, dialErr := safeDial(probeCtx, "tcp", net.JoinHostPort(host, port))
		if dialErr != nil {
			res.Message = fmt.Sprintf("TCP/SSRF 拨号失败: %v", dialErr)
			return res
		}
		tlsConn := tls.Client(rawConn, &tls.Config{
			ServerName: host,
			MinVersion: tls.VersionTLS12,
		})
		if hsErr := tlsConn.HandshakeContext(probeCtx); hsErr != nil {
			_ = tlsConn.Close()
			res.Message = fmt.Sprintf("TLS 握手或证书校验失败: %v", hsErr)
			return res
		}
		state := tlsConn.ConnectionState()
		_ = tlsConn.Close()
		res.TLSValid = true
		if len(state.PeerCertificates) > 0 {
			leaf := state.PeerCertificates[0]
			res.SSLExpiresAt = leaf.NotAfter.UTC()
			if leaf.Issuer.CommonName != "" {
				res.SSLIssuer = leaf.Issuer.CommonName
			} else if len(leaf.Issuer.Organization) > 0 {
				res.SSLIssuer = leaf.Issuer.Organization[0]
			}
			days := int32(math.Floor(time.Until(leaf.NotAfter).Hours() / 24))
			res.SSLDaysLeft = days
			if days <= 0 {
				warnings = append(warnings, "SSL 证书已过期")
			} else if days <= sslWarnDays {
				warnings = append(warnings, fmt.Sprintf("SSL 证书剩余 %d 天，即将到期", days))
			}
		}
	}

	// 4. 发起防重定向、禁环境变量代理的 HTTPS HEAD 探测并记录延迟
	client := httpx.NewSafeWebhookClient(timeout, opts)
	req, err := http.NewRequestWithContext(probeCtx, http.MethodHead, normalized, nil)
	if err != nil {
		res.Message = fmt.Sprintf("构造探测请求失败: %v", err)
		return res
	}
	req.Header.Set("User-Agent", "TradeGo-Ops-DomainProbe/1.0")
	start := time.Now()
	resp, httpErr := client.Do(req)
	res.LatencyMs = int32(time.Since(start).Milliseconds())
	if httpErr != nil {
		res.Message = fmt.Sprintf("HTTPS 探活不可达: %v", httpErr)
		return res
	}
	_ = resp.Body.Close()
	res.HTTPStatus = int32(resp.StatusCode)
	res.Reachable = resp.StatusCode > 0 && resp.StatusCode < 500
	if !res.Reachable {
		res.Message = fmt.Sprintf("目标返回服务端错误 HTTP %d", resp.StatusCode)
		return res
	}

	if len(warnings) > 0 {
		res.CheckStatus = CheckStatusWarn
		res.Message = strings.Join(warnings, "；")
		return res
	}
	res.CheckStatus = CheckStatusHealthy
	res.Message = fmt.Sprintf("探活正常（HTTP %d，延迟 %dms）", res.HTTPStatus, res.LatencyMs)
	return res
}
