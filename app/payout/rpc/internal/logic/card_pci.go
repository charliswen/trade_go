package logic

import (
	"encoding/json"
	"strings"

	"trade_go/pkg/crypto"
	"trade_go/pkg/mask"
)

// cardSensitiveExtraKeys 定义 PCI DSS 严禁落库至 extra_param 的卡号/有效期/安全码等键名（小写下划线归一化）。
var cardSensitiveExtraKeys = map[string]struct{}{
	"pan":         {},
	"card_no":     {},
	"card_number": {},
	"card_valid":  {},
	"card_expiry": {},
	"expiry":      {},
	"exp_date":    {},
	"exp_month":   {},
	"exp_year":    {},
	"cvv":         {},
	"cvv2":        {},
	"cvc":         {},
	"cid":         {},
	"pin":         {},
	"track1":      {},
	"track2":      {},
}

// isCardPayout 判断该笔代付是否属于银行卡出款或收款账号本身命中 13~19 位 Luhn 合法卡号（纵深防御，确保任何明文 PAN 永不落库）。
func isCardPayout(methodCode, payeeType, accountNo string) bool {
	mc := strings.ToUpper(strings.TrimSpace(methodCode))
	pt := strings.ToUpper(strings.TrimSpace(payeeType))
	switch mc {
	case "BANK_CARD", "CARD", "OCT", "VISA_DIRECT", "MASTERCARD_SEND":
		return true
	}
	if pt == "CARD" || pt == "BANK_CARD" {
		return true
	}
	return looksLikeCardPAN(accountNo)
}

// looksLikeCardPAN 检测字符串去除空格与连字符后是否为 13~19 位通过 Luhn 校验的银行卡号。
func looksLikeCardPAN(raw string) bool {
	cleaned := stripCardSeparators(raw)
	n := len(cleaned)
	if n < 13 || n > 19 {
		return false
	}
	sum := 0
	alt := false
	for i := n - 1; i >= 0; i-- {
		c := cleaned[i]
		if c < '0' || c > '9' {
			return false
		}
		d := int(c - '0')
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

func stripCardSeparators(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.ReplaceAll(s, " ", "")
	s = strings.ReplaceAll(s, "-", "")
	return s
}

func isMaskedAccount(raw string) bool {
	return strings.Contains(raw, "*")
}

// hashPayeeAccount 计算收款账号的确定性 SHA-256 摘要（卡号先去除空格与连字符），用于防重查询与风控，杜绝明文索引。
func hashPayeeAccount(accountNo string, isCard bool) string {
	var norm string
	if isCard {
		norm = stripCardSeparators(accountNo)
	} else {
		norm = strings.ToLower(strings.TrimSpace(accountNo))
	}
	if norm == "" {
		return ""
	}
	return crypto.SHA256Hex([]byte(norm))
}

// maskPayeeAccountForStorage 返回可安全落库的收款账号：
// 卡出款/疑似 PAN 严格执行 PCI 6+4 截断（mask.CardPAN）；非卡账户（银行户/IBAN/PIX/邮箱等）保持原值以便异步/重派发。
func maskPayeeAccountForStorage(accountNo string, isCard bool) string {
	trimmed := strings.TrimSpace(accountNo)
	if trimmed == "" {
		return ""
	}
	if isCard {
		return mask.SanitizeCardMasked(trimmed)
	}
	return trimmed
}

// maskPayeeAccountForLog 用于错误提示、Outbox、审计日志的收款账号脱敏（绝不输出明文账号或卡号）。
func maskPayeeAccountForLog(accountNo string, isCard bool) string {
	trimmed := strings.TrimSpace(accountNo)
	if trimmed == "" {
		return ""
	}
	if isCard || looksLikeCardPAN(trimmed) {
		return mask.SanitizeCardMasked(trimmed)
	}
	return mask.Secret(trimmed)
}

// sanitizeExtraParamForStorage 清洗商户透传的 extra_param，在持久化到 t_payout_order 前彻底剔除卡号/有效期/CVV 等敏感字段，
// 并对剩余字符串执行 Luhn PAN 兜底脱敏，严守 PCI DSS Req 3.5.1 零明文落库红线。
func sanitizeExtraParamForStorage(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(trimmed), &obj); err != nil {
		return truncateStr(mask.SanitizeTextPAN(trimmed), 500)
	}
	cleaned := stripSensitiveCardMap(obj)
	if len(cleaned) == 0 {
		return ""
	}
	b, err := json.Marshal(cleaned)
	if err != nil {
		return ""
	}
	return truncateStr(string(b), 500)
}

func stripSensitiveCardMap(src map[string]any) map[string]any {
	out := make(map[string]any, len(src))
	for k, v := range src {
		lk := strings.ReplaceAll(strings.ToLower(strings.TrimSpace(k)), "-", "_")
		if _, banned := cardSensitiveExtraKeys[lk]; banned {
			continue
		}
		switch tv := v.(type) {
		case map[string]any:
			nested := stripSensitiveCardMap(tv)
			if len(nested) > 0 {
				out[k] = nested
			}
		case []any:
			out[k] = stripSensitiveCardSlice(tv)
		case string:
			out[k] = mask.SanitizeTextPAN(tv)
		default:
			out[k] = v
		}
	}
	return out
}

func stripSensitiveCardSlice(src []any) []any {
	out := make([]any, 0, len(src))
	for _, item := range src {
		switch tv := item.(type) {
		case map[string]any:
			out = append(out, stripSensitiveCardMap(tv))
		case []any:
			out = append(out, stripSensitiveCardSlice(tv))
		case string:
			out = append(out, mask.SanitizeTextPAN(tv))
		default:
			out = append(out, item)
		}
	}
	return out
}
