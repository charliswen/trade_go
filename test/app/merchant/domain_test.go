package merchant_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charliswen/trade_go/app/merchant/domain"
	"github.com/charliswen/trade_go/pkg/crypto"
)

// TestValidateAndGenerateMerchantNo 验证商户号格式校验边界以及自动生成商户号的合规性与随机性。
func TestValidateAndGenerateMerchantNo(t *testing.T) {
	validCases := []string{"M12345678", "TEST_01", "merch-abc-99", "  ABCD  "}
	for _, tc := range validCases {
		if err := domain.ValidateMerchantNo(tc); err != nil {
			t.Fatalf("expected valid merchant_no %q, got err: %v", tc, err)
		}
	}

	invalidCases := []string{
		"",
		"   ",
		"ABC",                   // 少于 4 位
		"_M12345",               // 非字母数字开头
		"-M12345",               // 非字母数字开头
		"M123 456",              // 含空白
		"M123@456",              // 非法字符
		strings.Repeat("A", 33), // 超过 32 位
	}
	for _, tc := range invalidCases {
		if err := domain.ValidateMerchantNo(tc); err == nil {
			t.Fatalf("expected invalid merchant_no %q to fail", tc)
		}
	}

	genPattern := regexp.MustCompile(`^M[1-9][0-9]{7}$`)
	seen := make(map[string]struct{}, 32)
	for i := 0; i < 32; i++ {
		no, err := domain.GenerateMerchantNo()
		if err != nil {
			t.Fatalf("GenerateMerchantNo failed: %v", err)
		}
		if !genPattern.MatchString(no) {
			t.Fatalf("generated merchant_no %q does not match M[1-9][0-9]{7}", no)
		}
		if err := domain.ValidateMerchantNo(no); err != nil {
			t.Fatalf("generated merchant_no %q failed ValidateMerchantNo: %v", no, err)
		}
		seen[no] = struct{}{}
	}
	if len(seen) < 2 {
		t.Fatalf("expected generated merchant_no to be random, got %d unique values", len(seen))
	}
}

// TestNormalizeAndValidateIPWhitelist 验证 IPv4/IPv6/CIDR 多分隔符白名单归一化、去重及非法格式拒绝。
func TestNormalizeAndValidateIPWhitelist(t *testing.T) {
	got, err := domain.NormalizeAndValidateIPWhitelist("")
	if err != nil || got != "" {
		t.Fatalf("empty whitelist expected ('', nil), got (%q, %v)", got, err)
	}

	raw := " 192.168.1.10 , 10.0.0.5/24;\n192.168.1.10\t2001:db8::1  2001:db8:0:0::1 "
	got, err = domain.NormalizeAndValidateIPWhitelist(raw)
	if err != nil {
		t.Fatalf("expected valid whitelist, got err: %v", err)
	}
	want := "192.168.1.10,10.0.0.0/24,2001:db8::1"
	if got != want {
		t.Fatalf("normalized whitelist mismatch: got %q, want %q", got, want)
	}

	for _, bad := range []string{"999.1.1.1", "10.0.0.0/99", "not-an-ip", "1.2.3.4," + "bad_ip"} {
		if _, err := domain.NormalizeAndValidateIPWhitelist(bad); err == nil {
			t.Fatalf("expected error for invalid IP whitelist %q", bad)
		}
	}
}

// TestNormalizeCurrencies 验证币种大小写归一化、保序去重及非法编码拦截。
func TestNormalizeCurrencies(t *testing.T) {
	got, err := domain.NormalizeCurrencies([]string{" usd ", "EUR", "", "usd", "usdt", "SGD"})
	if err != nil {
		t.Fatalf("NormalizeCurrencies unexpected err: %v", err)
	}
	want := []string{"USD", "EUR", "USDT", "SGD"}
	if len(got) != len(want) {
		t.Fatalf("len mismatch: got %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("index %d: got %q, want %q", i, got[i], want[i])
		}
	}

	for _, bad := range [][]string{{"US"}, {"USD-T"}, {"人民币"}, {strings.Repeat("A", 17)}} {
		if _, err := domain.NormalizeCurrencies(bad); err == nil {
			t.Fatalf("expected error for invalid currencies %v", bad)
		}
	}
}

// TestGenerateRandomPassword 验证初始密码长度约束、字符集强度及与 PBKDF2 哈希校验闭环。
func TestGenerateRandomPassword(t *testing.T) {
	if _, err := domain.GenerateRandomPassword(7); err == nil {
		t.Fatal("expected error for password length < 8")
	}

	for i := 0; i < 20; i++ {
		pwd, err := domain.GenerateRandomPassword(12)
		if err != nil {
			t.Fatalf("GenerateRandomPassword failed: %v", err)
		}
		if len(pwd) != 12 {
			t.Fatalf("expected length 12, got %d", len(pwd))
		}
		var hasUpper, hasLower, hasDigit bool
		for _, ch := range pwd {
			if strings.ContainsRune("0O1lI", ch) {
				t.Fatalf("password %q contains ambiguous character %q", pwd, ch)
			}
			switch {
			case ch >= 'A' && ch <= 'Z':
				hasUpper = true
			case ch >= 'a' && ch <= 'z':
				hasLower = true
			case ch >= '0' && ch <= '9':
				hasDigit = true
			}
		}
		if !hasUpper || !hasLower || !hasDigit {
			t.Fatalf("password %q missing required character classes", pwd)
		}
	}

	pwd, err := domain.GenerateRandomPassword(12)
	if err != nil {
		t.Fatalf("GenerateRandomPassword failed: %v", err)
	}
	hash, err := crypto.HashPasswordWithIterations(pwd, 1000)
	if err != nil {
		t.Fatalf("HashPasswordWithIterations failed: %v", err)
	}
	ok, err := crypto.VerifyPassword(pwd, hash)
	if err != nil || !ok {
		t.Fatalf("VerifyPassword failed: ok=%v err=%v", ok, err)
	}
}

// TestDiffStringsAndUint64s 验证币种与分组关联的增量差集计算及去重逻辑。
func TestDiffStringsAndUint64s(t *testing.T) {
	addS, remS := domain.DiffStrings([]string{"USD", "EUR", "EUR"}, []string{"EUR", "GBP", "GBP", "SGD"})
	if strings.Join(addS, ",") != "GBP,SGD" {
		t.Fatalf("unexpected string toAdd: %v", addS)
	}
	if strings.Join(remS, ",") != "USD" {
		t.Fatalf("unexpected string toRemove: %v", remS)
	}

	addID, remID := domain.DiffUint64s([]uint64{1, 2, 3}, []uint64{2, 4, 4})
	if len(addID) != 1 || addID[0] != 4 {
		t.Fatalf("unexpected uint64 toAdd: %v", addID)
	}
	if len(remID) != 2 || remID[0] != 1 || remID[1] != 3 {
		t.Fatalf("unexpected uint64 toRemove: %v", remID)
	}

	ids := domain.NormalizeUniqueIDs([]uint64{0, 3, 1, 3, 0, 2})
	if len(ids) != 3 || ids[0] != 3 || ids[1] != 1 || ids[2] != 2 {
		t.Fatalf("unexpected NormalizeUniqueIDs: %v", ids)
	}
}

// TestValidateGroupCode 验证商户分组编码的长度与字符集校验规则。
func TestValidateGroupCode(t *testing.T) {
	for _, okCode := range []string{"VIP", "tier_1", "GAME-SG", "  g1  "} {
		if err := domain.ValidateGroupCode(okCode); err != nil {
			t.Fatalf("expected valid group_code %q, got err: %v", okCode, err)
		}
	}
	for _, badCode := range []string{"", " ", "A", "_vip", "-vip", "vip group", "vip@1", strings.Repeat("G", 65)} {
		if err := domain.ValidateGroupCode(badCode); err == nil {
			t.Fatalf("expected invalid group_code %q to fail", badCode)
		}
	}
}

// TestValidateAndGenerateAppNo 验证应用编号校验及 APP 前缀随机编号生成规则。
func TestValidateAndGenerateAppNo(t *testing.T) {
	for _, okApp := range []string{"APP1234", "web_shop-01", "  M1APP  "} {
		if err := domain.ValidateAppNo(okApp); err != nil {
			t.Fatalf("expected valid app_no %q, got err: %v", okApp, err)
		}
	}
	for _, badApp := range []string{"", "  ", "APP", "_app1", "app 1", strings.Repeat("A", 65)} {
		if err := domain.ValidateAppNo(badApp); err == nil {
			t.Fatalf("expected invalid app_no %q to fail", badApp)
		}
	}

	appPattern := regexp.MustCompile(`^APP[0-9A-F]{12}$`)
	seen := make(map[string]struct{}, 16)
	for i := 0; i < 16; i++ {
		appNo, err := domain.GenerateAppNo()
		if err != nil {
			t.Fatalf("GenerateAppNo failed: %v", err)
		}
		if !appPattern.MatchString(appNo) {
			t.Fatalf("generated app_no %q does not match ^APP[0-9A-F]{12}$", appNo)
		}
		if err := domain.ValidateAppNo(appNo); err != nil {
			t.Fatalf("generated app_no %q failed ValidateAppNo: %v", appNo, err)
		}
		seen[appNo] = struct{}{}
	}
	if len(seen) < 2 {
		t.Fatalf("expected random app_no values, got %d unique", len(seen))
	}
}

// TestValidateMCC 验证 4 位数字行业分类代码（含允许留空回退 KYB MCC）的校验规则。
func TestValidateMCC(t *testing.T) {
	for _, okMCC := range []string{"", "   ", "5411", " 7995 "} {
		if err := domain.ValidateMCC(okMCC); err != nil {
			t.Fatalf("expected valid mcc %q, got err: %v", okMCC, err)
		}
	}
	for _, badMCC := range []string{"123", "12345", "54AB", "54-1"} {
		if err := domain.ValidateMCC(badMCC); err == nil {
			t.Fatalf("expected invalid mcc %q to fail", badMCC)
		}
	}
}
