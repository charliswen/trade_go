// Package payutil 提供国际支付与跨境收单领域通用的校验、归一化与网络识别工具，
// 包括银行卡 Luhn 校验与卡组织识别、BIN 提取、邮箱/手机号/URL 校验、国家/币种归一化及 IP/CIDR 白名单校验。
package payutil

import (
	"fmt"
	"net"
	"net/http"
	"net/mail"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
)

// 国际主流卡组织标准编码常量（与 t_card_bin.card_scheme 保持一致）。
const (
	SchemeVisa       = "VISA"
	SchemeMastercard = "MASTERCARD"
	SchemeAmex       = "AMEX"
	SchemeJCB        = "JCB"
	SchemeUnionPay   = "UNIONPAY"
	SchemeDiscover   = "DISCOVER"
	SchemeDiners     = "DINERS"
)

var (
	reE164Phone    = regexp.MustCompile(`^\+?[1-9]\d{6,14}$`)
	reAlpha2       = regexp.MustCompile(`^[A-Z]{2}$`)
	reAlpha3       = regexp.MustCompile(`^[A-Z]{3}$`)
	reCardCleaners = strings.NewReplacer(" ", "", "-", "")
)

// CleanCardNumber 去除卡号中用户输入的空格与连字符。
func CleanCardNumber(cardNo string) string {
	return reCardCleaners.Replace(strings.TrimSpace(cardNo))
}

// LuhnValid 使用 Luhn（模 10）算法校验银行卡号合法性。
func LuhnValid(cardNo string) bool {
	cleaned := CleanCardNumber(cardNo)
	if len(cleaned) < 12 || len(cleaned) > 19 {
		return false
	}
	var sum int
	double := false
	for i := len(cleaned) - 1; i >= 0; i-- {
		ch := cleaned[i]
		if ch < '0' || ch > '9' {
			return false
		}
		d := int(ch - '0')
		if double {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		double = !double
	}
	return sum%10 == 0
}

// DetectCardScheme 根据卡号前缀规则与 Luhn 校验识别国际卡组织（未通过校验或无法识别返回空串）。
func DetectCardScheme(cardNo string) string {
	cleaned := CleanCardNumber(cardNo)
	if !LuhnValid(cleaned) {
		return ""
	}
	n := len(cleaned)
	first2, _ := strconv.Atoi(cleaned[:2])
	first3, _ := strconv.Atoi(cleaned[:3])
	first4, _ := strconv.Atoi(cleaned[:4])
	first6, _ := strconv.Atoi(cleaned[:6])

	switch {
	case strings.HasPrefix(cleaned, "4") && (n == 13 || n == 16 || n == 19):
		return SchemeVisa
	case n == 16 && ((first2 >= 51 && first2 <= 55) || (first4 >= 2221 && first4 <= 2720)):
		return SchemeMastercard
	case n == 15 && (strings.HasPrefix(cleaned, "34") || strings.HasPrefix(cleaned, "37")):
		return SchemeAmex
	case (n == 16 || n == 19) && (first4 >= 3528 && first4 <= 3589):
		return SchemeJCB
	case (n == 16 || n == 19) && strings.HasPrefix(cleaned, "62"):
		return SchemeUnionPay
	case (n == 16 || n == 19) && (strings.HasPrefix(cleaned, "6011") || strings.HasPrefix(cleaned, "65") ||
		(first3 >= 644 && first3 <= 649) || (first6 >= 622126 && first6 <= 622925)):
		return SchemeDiscover
	case (n == 14 || n == 16) && ((first3 >= 300 && first3 <= 305) || strings.HasPrefix(cleaned, "36") ||
		strings.HasPrefix(cleaned, "38") || strings.HasPrefix(cleaned, "39")):
		return SchemeDiners
	default:
		return ""
	}
}

// ExtractCardBIN 提取银行卡前 length 位 BIN（通常为 6 或 8 位），非数字或长度不足返回空串。
func ExtractCardBIN(cardNo string, length int) string {
	if length <= 0 {
		length = 6
	}
	cleaned := CleanCardNumber(cardNo)
	if len(cleaned) < length {
		return ""
	}
	for i := 0; i < len(cleaned); i++ {
		if cleaned[i] < '0' || cleaned[i] > '9' {
			return ""
		}
	}
	return cleaned[:length]
}

// IsValidEmail 校验邮箱格式是否合法（要求无显示名、包含有效域名与顶级域点号）。
func IsValidEmail(s string) bool {
	trimmed := strings.TrimSpace(s)
	if trimmed == "" || len(trimmed) > 254 {
		return false
	}
	addr, err := mail.ParseAddress(trimmed)
	if err != nil || addr.Address != trimmed {
		return false
	}
	at := strings.LastIndexByte(trimmed, '@')
	if at <= 0 || at >= len(trimmed)-1 {
		return false
	}
	domain := trimmed[at+1:]
	return strings.Contains(domain, ".") && !strings.HasPrefix(domain, ".") && !strings.HasSuffix(domain, ".")
}

// IsValidE164Phone 校验国际手机号是否符合 E.164 基本格式（允许可选 "+" 前缀，7~15 位非零开头数字）。
func IsValidE164Phone(s string) bool {
	cleaned := strings.NewReplacer(" ", "", "-", "", "(", "", ")", "").Replace(strings.TrimSpace(s))
	return reE164Phone.MatchString(cleaned)
}

// IsValidHTTPURL 校验回调/跳转链接是否为合法的 http 或 https URL 且包含非空 Host。
func IsValidHTTPURL(s string) bool {
	u, err := url.Parse(strings.TrimSpace(s))
	if err != nil {
		return false
	}
	scheme := strings.ToLower(u.Scheme)
	return (scheme == "http" || scheme == "https") && u.Host != ""
}

// NormalizeCountryCode 将国家码归一化为两位大写 ISO 3166-1 alpha-2；格式不合法时返回空串。
func NormalizeCountryCode(s string) string {
	c := strings.ToUpper(strings.TrimSpace(s))
	if !reAlpha2.MatchString(c) {
		return ""
	}
	return c
}

// NormalizeCurrencyCode 将币种码归一化为三位大写 ISO 4217；格式不合法时返回空串。
func NormalizeCurrencyCode(s string) string {
	c := strings.ToUpper(strings.TrimSpace(s))
	if !reAlpha3.MatchString(c) {
		return ""
	}
	return c
}

// ExtractClientIP 从 HTTP 请求头（X-Forwarded-For -> X-Real-IP -> RemoteAddr）中提取最左端真实客户端 IP，并自动剥离端口。
func ExtractClientIP(r *http.Request) string {
	if r == nil {
		return ""
	}
	if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
		first := strings.TrimSpace(strings.Split(xff, ",")[0])
		if ip := stripPort(first); ip != "" {
			return ip
		}
	}
	if xri := strings.TrimSpace(r.Header.Get("X-Real-IP")); xri != "" {
		if ip := stripPort(xri); ip != "" {
			return ip
		}
	}
	return stripPort(strings.TrimSpace(r.RemoteAddr))
}

// VerifyIPWhitelist 校验来源 IP 是否命中白名单（支持逗号或换行分隔的单 IP 与 IPv4/IPv6 CIDR 网段）。
// 白名单为空字符串时默认放行；自动剥离 sourceIP 中的端口号。
func VerifyIPWhitelist(sourceIP, whitelist string) bool {
	wl := strings.TrimSpace(whitelist)
	if wl == "" {
		return true
	}
	ipStr := stripPort(strings.TrimSpace(sourceIP))
	if ipStr == "" {
		return false
	}
	addr, err := netip.ParseAddr(ipStr)
	if err != nil {
		return false
	}
	addr = addr.Unmap()

	normalized := strings.NewReplacer("\r\n", ",", "\n", ",", ";", ",").Replace(wl)
	for _, item := range strings.Split(normalized, ",") {
		entry := strings.TrimSpace(item)
		if entry == "" {
			continue
		}
		if strings.Contains(entry, "/") {
			if prefix, pErr := netip.ParsePrefix(entry); pErr == nil && prefix.Contains(addr) {
				return true
			}
			continue
		}
		if allowed, aErr := netip.ParseAddr(entry); aErr == nil && allowed.Unmap() == addr {
			return true
		}
	}
	return false
}

// NormalizeIPWhitelist 校验并归一化白名单配置（支持逗号、分号、换行分隔的 IPv4/IPv6 与 CIDR）。
// 任何非法 IP 或网段格式都会返回明确错误，防止配置拼写错误导致线上回调被静默拦截。
func NormalizeIPWhitelist(whitelist string) (string, error) {
	wl := strings.TrimSpace(whitelist)
	if wl == "" {
		return "", nil
	}
	normalized := strings.NewReplacer("\r\n", ",", "\n", ",", ";", ",").Replace(wl)
	seen := make(map[string]struct{})
	out := make([]string, 0)
	for _, item := range strings.Split(normalized, ",") {
		entry := strings.TrimSpace(item)
		if entry == "" {
			continue
		}
		var canonical string
		if strings.Contains(entry, "/") {
			prefix, err := netip.ParsePrefix(entry)
			if err != nil {
				return "", fmt.Errorf("payutil: invalid CIDR %q: %w", entry, err)
			}
			canonical = prefix.Masked().String()
		} else {
			addr, err := netip.ParseAddr(entry)
			if err != nil {
				return "", fmt.Errorf("payutil: invalid IP %q: %w", entry, err)
			}
			canonical = addr.Unmap().String()
		}
		if _, dup := seen[canonical]; dup {
			continue
		}
		seen[canonical] = struct{}{}
		out = append(out, canonical)
	}
	return strings.Join(out, ","), nil
}

func stripPort(hostport string) string {
	if hostport == "" {
		return ""
	}
	if host, _, err := net.SplitHostPort(hostport); err == nil {
		return host
	}
	return strings.Trim(hostport, "[]")
}
