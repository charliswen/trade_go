package mask_test

import (
	"strings"
	"testing"

	"trade_go/pkg/mask"
)

// TestMasking 验证银行卡号前 6 后 4 脱敏、邮箱脱敏以及嵌套 Map 中 CVV/密钥字段的递归擦除。
func TestMasking(t *testing.T) {
	if got := mask.CardPAN("4111 1111 1111 4242"); got != "411111******4242" {
		t.Fatalf("unexpected masked PAN: %s", got)
	}
	if got := mask.Email("alice@example.com"); got != "al***@example.com" {
		t.Fatalf("unexpected masked email: %s", got)
	}
	sanitized := mask.SanitizeMap(map[string]any{
		"order_no": "PI2612010001",
		"cvv":      "123",
		"nested":   map[string]any{"api_secret": "top-secret"},
	})
	if sanitized["cvv"] != "[REDACTED]" {
		t.Fatalf("expected cvv redacted: %+v", sanitized)
	}
	if sanitized["nested"].(map[string]any)["api_secret"] != "[REDACTED]" {
		t.Fatalf("expected nested api_secret redacted: %+v", sanitized)
	}
}

// TestPCIPANRedactionAndCardTruncation 验证 PCI DSS v4.0.1 兜底脱敏不变量：
// 1. 纯文本与非标准 JSON 键中的 Luhn 合法卡号（含空格/连字符）一律掩码为前 6 后 4，且不误伤带字母前缀的业务单号与非 Luhn 长数字；
// 2. 上游返回的 8+4 超长前缀卡号强制收敛为 6+4；卡 BIN 截断不超过 6 位。
func TestPCIPANRedactionAndCardTruncation(t *testing.T) {
	// 1. 纯文本 Luhn PAN 扫描（含连字符、空格与连续数字）
	raw := "err card=4242-4242-4242-4242 alt=5500 0000 0000 0004 order=PI261211000000001234 nonluhn=1234567890123456"
	got := mask.SanitizeTextPAN(raw)
	if strings.Contains(got, "4242-4242-4242-4242") || strings.Contains(got, "5500 0000 0000 0004") {
		t.Fatalf("plaintext PAN leaked in SanitizeTextPAN: %s", got)
	}
	if !strings.Contains(got, "424242******4242") || !strings.Contains(got, "550000******0004") {
		t.Fatalf("expected 6+4 masked PANs, got: %s", got)
	}
	if !strings.Contains(got, "PI261211000000001234") || !strings.Contains(got, "nonluhn=1234567890123456") {
		t.Fatalf("business order no or non-Luhn id should not be altered, got: %s", got)
	}

	// 2. SanitizeMap / SanitizeSlice 对非预设键名与数组元素的 Luhn PAN 擦除
	sanitized := mask.SanitizeMap(map[string]any{
		"upstream_note": "declined for 4111111111111111",
		"items":         []any{"card 4242-4242-4242-4242", map[string]any{"msg": "ok 5500000000000004"}},
	})
	if sanitized["upstream_note"] != "declined for 411111******1111" {
		t.Fatalf("expected non-standard key PAN redacted, got %v", sanitized["upstream_note"])
	}
	items := sanitized["items"].([]any)
	if items[0] != "card 424242******4242" {
		t.Fatalf("expected slice element PAN redacted, got %v", items[0])
	}
	if items[1].(map[string]any)["msg"] != "ok 550000******0004" {
		t.Fatalf("expected nested slice map PAN redacted, got %v", items[1])
	}

	// 3. 8+4 上游卡号强制收敛为 PCI 6+4，明文卡号同样强制收敛为 6+4
	if got := mask.SanitizeCardMasked("45320188****3310"); got != "453201******3310" {
		t.Fatalf("expected 8+4 truncated to 6+4, got %q", got)
	}
	if got := mask.SanitizeCardMasked("4532018812343310"); got != "453201******3310" {
		t.Fatalf("expected plaintext card truncated to 6+4, got %q", got)
	}
	if got := mask.SanitizeCardMasked("424242******4242"); got != "424242******4242" {
		t.Fatalf("expected standard 6+4 preserved, got %q", got)
	}

	// 4. 卡 BIN 强制截断至 6 位
	if got := mask.TruncateCardBIN("4532018812343310"); got != "453201" {
		t.Fatalf("expected 6-digit BIN, got %q", got)
	}
}
