// Package mask 提供 PCI-DSS 与安全合规所需的敏感信息脱敏工具（卡号、邮箱、手机号、密钥及 JSON 报文）。
package mask

import (
	"strings"
)

// sensitiveKeys 命中任意子串的键名在日志/报文留痕前必须强制替换为 [REDACTED]。
var sensitiveKeys = []string{
	"password", "passwd", "pwd", "secret", "token", "cvv", "cvv2", "cvc", "cid",
	"pan", "card_number", "card_no", "card_valid", "card_expiry", "expiry", "exp_date",
	"private_key", "totp", "ga",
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

// TruncateCardBIN 将与卡号末 4 位同表存储的卡 BIN 强制截断为最多前 6 位（遵循 PCI SSC 8-Digit BIN 截断规范）。
func TruncateCardBIN(bin string) string {
	var b strings.Builder
	for i := 0; i < len(bin); i++ {
		if bin[i] >= '0' && bin[i] <= '9' {
			b.WriteByte(bin[i])
			if b.Len() == 6 {
				break
			}
		}
	}
	return b.String()
}

// SanitizeCardMasked 对上游返回的卡号或已部分脱敏卡号执行 PCI 6+4 兜底强制截断：
// 1. 若上游返回明文 11~19 位卡号，强制掩码为「前 6 位 + * + 末 4 位」；
// 2. 若上游返回如 8+4（45320188****3310）超长前缀脱敏卡号，强制收敛为最多前 6 位 + * + 末 4 位。
func SanitizeCardMasked(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	cleaned := strings.ReplaceAll(strings.ReplaceAll(s, " ", ""), "-", "")
	if !strings.Contains(cleaned, "*") {
		allDigits := true
		for i := 0; i < len(cleaned); i++ {
			if cleaned[i] < '0' || cleaned[i] > '9' {
				allDigits = false
				break
			}
		}
		if allDigits {
			return CardPAN(cleaned)
		}
		return SanitizeTextPAN(s)
	}

	firstStar := strings.IndexByte(cleaned, '*')
	lastStar := strings.LastIndexByte(cleaned, '*')
	prefix := cleaned[:firstStar]
	suffix := cleaned[lastStar+1:]
	if len(prefix) > 6 {
		prefix = prefix[:6]
	}
	if len(suffix) > 4 {
		suffix = suffix[len(suffix)-4:]
	}
	starLen := len(cleaned) - len(prefix) - len(suffix)
	if starLen < 4 {
		starLen = 4
	}
	return prefix + strings.Repeat("*", starLen) + suffix
}

// SanitizeTextPAN 扫描任意纯文本（如异常响应体、非标准字段值、错误栈）中的 13~19 位 Luhn 合法卡号并自动掩码为前 6 后 4，
// 防止上游 PSP 或商户将明文 PAN 写入非预设键名导致 PCI-DSS 日志泄漏。
func SanitizeTextPAN(s string) string {
	if len(s) < 13 {
		return s
	}
	var out strings.Builder
	n := len(s)
	lastFlush := 0
	for i := 0; i < n; {
		if !isASCIIDigit(s[i]) {
			i++
			continue
		}
		// 若数字紧贴字母前缀（如订单号 PI261210... 或十六进制哈希），跳过整段避免误伤业务单号
		if i > 0 && isASCIIAlphaNum(s[i-1]) {
			for i < n && isASCIIDigit(s[i]) {
				i++
			}
			continue
		}

		j := i
		var digits [24]byte
		dLen := 0
		lastDigitEnd := i
		for j < n {
			c := s[j]
			if isASCIIDigit(c) {
				if dLen < len(digits) {
					digits[dLen] = c
				}
				dLen++
				j++
				lastDigitEnd = j
				continue
			}
			if (c == ' ' || c == '-') && j+1 < n && isASCIIDigit(s[j+1]) {
				j++
				continue
			}
			break
		}

		// 检查右边界不能紧贴字母或数字（防止截断更长纯数字或十六进制串）
		rightOK := lastDigitEnd >= n || !isASCIIAlphaNum(s[lastDigitEnd])
		if rightOK && dLen >= 13 && dLen <= 19 && luhnValidBytes(digits[:dLen]) {
			if out.Len() == 0 {
				out.Grow(n)
			}
			out.WriteString(s[lastFlush:i])
			out.WriteString(CardPAN(string(digits[:dLen])))
			lastFlush = lastDigitEnd
		}
		i = lastDigitEnd
	}
	if lastFlush == 0 {
		return s
	}
	out.WriteString(s[lastFlush:])
	return out.String()
}

func isASCIIDigit(b byte) bool {
	return b >= '0' && b <= '9'
}

func isASCIIAlphaNum(b byte) bool {
	return (b >= '0' && b <= '9') || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// luhnValidBytes 执行 ISO/IEC 7812 Luhn 模 10 校验，过滤非卡号数字序列。
func luhnValidBytes(digits []byte) bool {
	sum := 0
	alt := false
	for i := len(digits) - 1; i >= 0; i-- {
		d := int(digits[i] - '0')
		if alt {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		alt = !alt
	}
	return sum%10 == 0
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
			out[k] = SanitizeSlice(typed)
		case string:
			out[k] = SanitizeTextPAN(typed)
		default:
			out[k] = v
		}
	}
	return out
}

// SanitizeSlice 递归脱敏 JSON 数组中的对象、嵌套数组及纯文本 PAN 字符串。
func SanitizeSlice(src []any) []any {
	out := make([]any, len(src))
	for i, item := range src {
		switch typed := item.(type) {
		case map[string]any:
			out[i] = SanitizeMap(typed)
		case []any:
			out[i] = SanitizeSlice(typed)
		case string:
			out[i] = SanitizeTextPAN(typed)
		default:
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
