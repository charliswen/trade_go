package logic

import (
	"strings"
	"testing"

	"trade_go/pkg/mask"
)

// TestCardPayoutPCIZeroPlaintextStorage 验证卡出款识别、PCI 6+4 落库截断、SHA-256 摘要一致性和 extra_param 敏感字段清除。
func TestCardPayoutPCIZeroPlaintextStorage(t *testing.T) {
	// Luhn 合法的测试卡号（仅用于单测，非真实卡号）
	testPAN := "4532015112830366"
	spacedPAN := "4532-0151-1283-0366"

	if !isCardPayout("BANK_CARD", "BANK", testPAN) {
		t.Fatal("BANK_CARD must be detected as card payout")
	}
	if !isCardPayout("BANK_TRANSFER", "BANK", spacedPAN) {
		t.Fatal("Luhn-valid 16-digit PAN must be detected as card payout even under BANK_TRANSFER")
	}
	if isCardPayout("PIX", "PIX", "alice@example.com") {
		t.Fatal("PIX email must not be detected as card payout")
	}

	// 1. 落库仅保留 6+4 截断格式，不含明文卡号
	storedCard := maskPayeeAccountForStorage(spacedPAN, true)
	if storedCard != "453201******0366" {
		t.Fatalf("expected 6+4 masked PAN 453201******0366, got %q", storedCard)
	}
	if strings.Contains(storedCard, "511283") {
		t.Fatalf("stored card leaked middle PAN digits: %q", storedCard)
	}

	// 2. 摘要去空格与连字符后确定性一致，便于无明文索引防重
	h1 := hashPayeeAccount(testPAN, true)
	h2 := hashPayeeAccount(spacedPAN, true)
	if h1 == "" || h1 != h2 {
		t.Fatalf("expected identical hashes for same PAN, got %q vs %q", h1, h2)
	}

	// 3. 错误日志与 Outbox 账号脱敏，绝不回显明文账号
	logCard := maskPayeeAccountForLog(testPAN, true)
	if logCard != "453201******0366" {
		t.Fatalf("expected log card mask 453201******0366, got %q", logCard)
	}
	logBank := maskPayeeAccountForLog("DE89370400440532013000", false)
	if strings.Contains(logBank, "370400440532") {
		t.Fatalf("expected bank account masked in log, got %q", logBank)
	}

	// 4. extra_param 清洗：彻底剥离 card_valid / card_number / cvv，同时保留非敏感扩展参数
	rawExtra := `{"card_valid":"12/29","card_number":"4532015112830366","cvv":"123","purpose":"salary","note":"card 4532015112830366"}`
	cleaned := sanitizeExtraParamForStorage(rawExtra)
	for _, forbidden := range []string{"card_valid", "12/29", "4532015112830366", "cvv", `"123"`} {
		if strings.Contains(cleaned, forbidden) {
			t.Fatalf("sanitized extra_param still contains forbidden token %q: %s", forbidden, cleaned)
		}
	}
	if !strings.Contains(cleaned, `"purpose":"salary"`) {
		t.Fatalf("expected benign field preserved, got %s", cleaned)
	}
	if !strings.Contains(cleaned, "453201******0366") {
		t.Fatalf("expected embedded PAN in note to be masked as 6+4, got %s", cleaned)
	}

	// 5. 通道报文脱敏：mask.SanitizeMap 必须同时抹除 card_number 与 card_valid
	sanitizedPayload := mask.SanitizeMap(map[string]any{
		"card_number": testPAN,
		"card_valid":  "12/29",
		"amount":      "10.00",
	})
	if sanitizedPayload["card_number"] != "[REDACTED]" || sanitizedPayload["card_valid"] != "[REDACTED]" {
		t.Fatalf("expected card_number and card_valid redacted in SanitizeMap, got %+v", sanitizedPayload)
	}
}
