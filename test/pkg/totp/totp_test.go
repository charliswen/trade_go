package totp_test

import (
	"strings"
	"testing"
	"time"

	"github.com/charliswen/trade_go/pkg/totp"
)

// TestTOTPGenerateVerifyAndSkewWindow 验证随机密钥生成、6 位验证码计算、±30 秒时钟偏移容错、
// 越界拒绝及标准 otpauth:// URI 生成。
func TestTOTPGenerateVerifyAndSkewWindow(t *testing.T) {
	secret, err := totp.GenerateSecret()
	if err != nil || len(secret) != 32 {
		t.Fatalf("GenerateSecret failed: secret=%q err=%v", secret, err)
	}

	now := time.Date(2026, 12, 2, 12, 0, 15, 0, time.UTC)
	code, err := totp.GenerateCode(secret, now)
	if err != nil || len(code) != 6 {
		t.Fatalf("GenerateCode failed: code=%q err=%v", code, err)
	}

	// 同时间步长通过
	if ok, err := totp.VerifyCode(secret, code, now, 1); err != nil || !ok {
		t.Fatalf("expected VerifyCode pass at same step, ok=%v err=%v", ok, err)
	}
	// +30 秒（偏移 +1 步长）容错通过
	if ok, err := totp.VerifyCode(secret, code, now.Add(30*time.Second), 1); err != nil || !ok {
		t.Fatalf("expected VerifyCode pass within +1 skew step, ok=%v err=%v", ok, err)
	}
	// +90 秒（偏移 +3 步长）超出容错窗口必须拒绝
	if ok, err := totp.VerifyCode(secret, code, now.Add(90*time.Second), 1); err != nil || ok {
		t.Fatalf("expected VerifyCode reject outside skew window, ok=%v err=%v", ok, err)
	}

	// 验证标准 RFC 6238 测试向量（密钥 "12345678901234567890" -> Base32 "GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ"）
	rfcCode, err := totp.GenerateCode("GEZDGNBVGY3TQOJQGEZDGNBVGY3TQOJQ", time.Unix(59, 0).UTC())
	if err != nil || rfcCode != "287082" {
		t.Fatalf("RFC 6238 vector mismatch: want=287082 got=%q err=%v", rfcCode, err)
	}

	uri := totp.BuildOTPAuthURI("TradeGo", "merchant@example.com", secret)
	if !strings.HasPrefix(uri, "otpauth://totp/") || !strings.Contains(uri, "secret="+secret) || !strings.Contains(uri, "issuer=TradeGo") {
		t.Fatalf("unexpected otpauth URI: %q", uri)
	}
}
