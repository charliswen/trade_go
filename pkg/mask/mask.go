// Package mask 提供 PCI-DSS 与安全合规所需的敏感信息脱敏工具（卡号、邮箱、手机号、密钥及 JSON 报文）。
package mask

import (
	"strings"
)

// sensitiveKeys 命中任意子串的键名在日志/报文留痕前必须强制替换为 [REDACTED]。
var sensitiveKeys = []string{
	"password", "passwd", "pwd", "secret", "token", "cvv", "cvc",
	"pan", "card_number", "card_no", "private_key", "totp", "ga",
	"authorization", "cookie", "api_key", "apikey", "access_key",
}

// CardPAN 对银行卡号进行 PCI 合规掩码，仅保留前 6 位 BIN 与后 4 位。
func CardPAN(pan string) string {
	s := strings.ReplaceAll(strings.TrimSpace(pan), " ", "")
	s = strings.ReplaceAll(s, "-", "")
	n := len(s)
	if n == 0 {
		return ""
	}
	if n <= 10 {
		return strings.Repeat("*", n)
	}
	return s[:6] + strings.Repeat("*", n-10) + s[n-4:]
}

// Email 对邮箱用户名部分脱敏（例如 al***@example.com）。
func Email(email string) string {
	s := strings.TrimSpace(email)
	at := strings.IndexByte(s, '@')
	if at <= 0 {
		return ""
	}
	local, domain := s[:at], s[at:]
	if len(local) <= 2 {
		return local[:1] + "***" + domain
	}
	return local[:2] + "***" + domain
}

// Phone 对手机号中间位脱敏，保留首尾各 2 位。
func Phone(phone string) string {
	s := strings.TrimSpace(phone)
	n := len(s)
	if n == 0 {
		return ""
	}
	if n <= 4 {
		return strings.Repeat("*", n)
	}
	return s[:2] + strings.Repeat("*", n-4) + s[n-2:]
}

// Secret 对密钥/凭证脱敏，最多保留末尾 4 位用于排查定位。
func Secret(secret string) string {
	n := len(secret)
	if n == 0 {
		return ""
	}
	if n <= 8 {
		return "********"
	}
	return "****" + secret[n-4:]
}

// SanitizeMap 深拷贝并递归脱敏任意 map 中的敏感键，用于报文与请求头落库前清洗。
func SanitizeMap(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}
	out := make(map[string]any, len(src))
	for k, v := range src {
		if isSensitiveKey(k) {
			out[k] = "[REDACTED]"
			continue
		}
		switch typed := v.(type) {
		case map[string]any:
			out[k] = SanitizeMap(typed)
		case []any:
			out[k] = sanitizeSlice(typed)
		default:
			out[k] = v
		}
	}
	return out
}

func sanitizeSlice(src []any) []any {
	out := make([]any, len(src))
	for i, item := range src {
		if m, ok := item.(map[string]any); ok {
			out[i] = SanitizeMap(m)
		} else {
			out[i] = item
		}
	}
	return out
}

func isSensitiveKey(k string) bool {
	// 将连字符统一归一化为下划线，确保 HTTP 请求头（如 X-Api-Key / X-Access-Key）与 JSON 键名一致触发脱敏
	lk := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(k)), "-", "_")
	for _, s := range sensitiveKeys {
		if strings.Contains(lk, s) {
			return true
		}
	}
	return false
}
