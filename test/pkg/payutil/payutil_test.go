package payutil_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/charliswen/trade_go/pkg/payutil"
)

// TestCardLuhnSchemeAndBIN 验证银行卡 Luhn 校验、主流国际卡组织识别及 6/8 位 BIN 提取。
func TestCardLuhnSchemeAndBIN(t *testing.T) {
	cases := []struct {
		card   string
		scheme string
	}{
		{"4111 1111 1111 1111", payutil.SchemeVisa},
		{"5555-5555-5555-4444", payutil.SchemeMastercard},
		{"378282246310005", payutil.SchemeAmex},
		{"3530111333300000", payutil.SchemeJCB},
		{"6011111111111117", payutil.SchemeDiscover},
		{"30569309025904", payutil.SchemeDiners},
		{"6200000000000005", payutil.SchemeUnionPay},
	}
	for _, tc := range cases {
		if !payutil.LuhnValid(tc.card) {
			t.Fatalf("expected valid Luhn for %s", tc.card)
		}
		if got := payutil.DetectCardScheme(tc.card); got != tc.scheme {
			t.Fatalf("card %s: want scheme=%s got=%s", tc.card, tc.scheme, got)
		}
	}
	if payutil.LuhnValid("4111111111111112") {
		t.Fatal("expected invalid check digit to fail Luhn")
	}
	if bin := payutil.ExtractCardBIN("4111 1111 1111 1111", 6); bin != "411111" {
		t.Fatalf("unexpected 6-digit BIN: %q", bin)
	}
}

// TestValidatorsClientIPAndWhitelist 验证邮箱、E.164 手机号、HTTP URL、国家/币种归一化、
// 客户端 IP 提取及多格式 IP/CIDR 白名单匹配。
func TestValidatorsClientIPAndWhitelist(t *testing.T) {
	if !payutil.IsValidEmail("alice.smith@example.com") || payutil.IsValidEmail("bad@localhost") {
		t.Fatal("email validation mismatch")
	}
	if !payutil.IsValidE164Phone("+1 (415) 555-2671") || payutil.IsValidE164Phone("00123") {
		t.Fatal("phone validation mismatch")
	}
	if !payutil.IsValidHTTPURL("https://merchant.example.com/notify") || payutil.IsValidHTTPURL("ftp://bad.example.com") {
		t.Fatal("url validation mismatch")
	}
	if payutil.NormalizeCountryCode(" us ") != "US" || payutil.NormalizeCountryCode("USA") != "" {
		t.Fatal("country code normalization mismatch")
	}
	if payutil.NormalizeCurrencyCode(" brl ") != "BRL" || payutil.NormalizeCurrencyCode("US") != "" {
		t.Fatal("currency code normalization mismatch")
	}

	req := httptest.NewRequest(http.MethodPost, "/webhook", nil)
	req.Header.Set("X-Forwarded-For", "203.0.113.55:443, 10.0.0.1")
	if ip := payutil.ExtractClientIP(req); ip != "203.0.113.55" {
		t.Fatalf("expected XFF leftmost IP without port, got %q", ip)
	}

	wl := "203.0.113.55\n198.51.100.0/24; 2001:db8::/32"
	if !payutil.VerifyIPWhitelist("203.0.113.55:1234", wl) || !payutil.VerifyIPWhitelist("198.51.100.9", wl) ||
		!payutil.VerifyIPWhitelist("2001:db8::99", wl) || payutil.VerifyIPWhitelist("192.0.2.1", wl) {
		t.Fatal("IP whitelist matching mismatch")
	}
}

// TestTrustedClientIPAndCloudflare 验证抗伪造真实客户端 IP 提取：公网直连忽略伪造 XFF、
// 内网代理链逆序跳过伪造前缀、命中 Cloudflare 回源网段时采信 CF-Connecting-IP。
func TestTrustedClientIPAndCloudflare(t *testing.T) {
	// 1. 公网直连且伪造 X-Forwarded-For -> 必须忽略伪造头，返回 RemoteAddr
	rDirect := httptest.NewRequest(http.MethodGet, "/", nil)
	rDirect.RemoteAddr = "198.51.100.77:51234"
	rDirect.Header.Set("X-Forwarded-For", "1.2.3.4")
	if got := payutil.ExtractTrustedClientIP(rDirect); got != "198.51.100.77" {
		t.Fatalf("direct public peer should ignore spoofed XFF, got %q", got)
	}

	// 2. 经内网入口代理转发，客户端在 XFF 头部伪造 8.8.8.8 -> 逆序跳过私网跳取真实公网 203.0.113.20
	rProxy := httptest.NewRequest(http.MethodGet, "/", nil)
	rProxy.RemoteAddr = "10.0.1.5:43210"
	rProxy.Header.Set("X-Forwarded-For", "8.8.8.8, 203.0.113.20, 10.0.1.2")
	if got := payutil.ExtractTrustedClientIP(rProxy); got != "203.0.113.20" {
		t.Fatalf("trusted proxy chain should return rightmost public hop, got %q", got)
	}

	// 3. 经 Cloudflare -> 内网 Nginx 转发 -> 命中 Cloudflare 网段后采信 CF-Connecting-IP
	rCF := httptest.NewRequest(http.MethodGet, "/", nil)
	rCF.RemoteAddr = "10.0.1.5:43210"
	rCF.Header.Set("X-Forwarded-For", "9.9.9.9, 104.16.10.25")
	rCF.Header.Set("CF-Connecting-IP", "198.51.100.99")
	if got := payutil.ExtractTrustedClientIP(rCF); got != "198.51.100.99" {
		t.Fatalf("expected CF-Connecting-IP when hop is Cloudflare, got %q", got)
	}
}

// TestNormalizeIPWhitelist 验证回调白名单配置的归一化、去重及非法 IP/CIDR 拦截。
func TestNormalizeIPWhitelist(t *testing.T) {
	got, err := payutil.NormalizeIPWhitelist(" 203.0.113.10 ;\n 10.99.1.5/16 , 203.0.113.10 ")
	if err != nil {
		t.Fatalf("NormalizeIPWhitelist failed: %v", err)
	}
	if got != "203.0.113.10,10.99.0.0/16" {
		t.Fatalf("unexpected normalized whitelist: %q", got)
	}
	if _, err := payutil.NormalizeIPWhitelist("192.168.1.999"); err == nil {
		t.Fatal("expected error for invalid IP")
	}
	if _, err := payutil.NormalizeIPWhitelist("10.0.0.0/99"); err == nil {
		t.Fatal("expected error for invalid CIDR")
	}
}
