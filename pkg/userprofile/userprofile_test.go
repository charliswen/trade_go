package userprofile_test

import (
	"strings"
	"testing"

	"trade_go/pkg/userprofile"
)

// TestNormalizeValidProfilePreserved 验证商户上传合法资料时完整保留且不触发兜底补全。
func TestNormalizeValidProfilePreserved(t *testing.T) {
	res := userprofile.Normalize("EU2612120001", userprofile.Profile{
		FullName:    "Alice Johnson",
		Email:       "Alice.J@example.org",
		Phone:       "+1 (415) 888-2345",
		CountryCode: "us",
		State:       "ca",
		City:        "San Francisco",
		Street1:     "100 Market Street",
		PostalCode:  "94105",
		Birthday:    "1992-06-15",
	})
	if res.HasGenerated {
		t.Fatalf("expected no generated fields, got %v", res.GeneratedFields)
	}
	if res.Profile.FirstName != "Alice" || res.Profile.LastName != "Johnson" {
		t.Fatalf("unexpected name split: %+v", res.Profile)
	}
	if res.Profile.Email != "alice.j@example.org" {
		t.Fatalf("expected lowercased email, got %q", res.Profile.Email)
	}
	if res.Profile.Phone != "+14158882345" {
		t.Fatalf("expected E.164 phone, got %q", res.Profile.Phone)
	}
	if res.Profile.State != "CA" || res.Profile.CountryCode != "US" {
		t.Fatalf("expected uppercase US/CA, got %s/%s", res.Profile.CountryCode, res.Profile.State)
	}
}

// TestNormalizeInvalidProfileDeterministicFallback 验证商户上传非法或缺失用户信息时按国家生成合规且稳定的兜底数据。
func TestNormalizeInvalidProfileDeterministicFallback(t *testing.T) {
	in := userprofile.Profile{
		FullName:    "12345!!!",
		Email:       "not-an-email",
		Phone:       "0000000000",
		CountryCode: "BR",
		State:       "InvalidStateName",
		City:        "1",
		Street1:     "",
		PostalCode:  "ABC",
	}
	r1 := userprofile.Normalize("EU2612129999", in)
	r2 := userprofile.Normalize("EU2612129999", in)

	if !r1.HasGenerated || len(r1.GeneratedFields) < 5 {
		t.Fatalf("expected multiple generated fields, got %v", r1.GeneratedFields)
	}
	if r1.Profile != r2.Profile {
		t.Fatalf("expected deterministic profile for same platform_user_no, got %+v vs %+v", r1.Profile, r2.Profile)
	}
	if !userprofile.IsValidEmail(r1.Profile.Email) {
		t.Fatalf("generated email invalid: %q", r1.Profile.Email)
	}
	if !strings.HasPrefix(r1.Profile.Phone, "+55") {
		t.Fatalf("expected BR +55 phone, got %q", r1.Profile.Phone)
	}
	if !userprofile.IsValidPostalCode(r1.Profile.PostalCode, "BR") {
		t.Fatalf("expected valid BR CEP, got %q", r1.Profile.PostalCode)
	}
}

// TestMergeValidIncomingOnlyOverridesValidFields 验证主档案增量更新规则：仅用新传入的合法字段覆盖，非法字段不破坏既有合规值。
func TestMergeValidIncomingOnlyOverridesValidFields(t *testing.T) {
	base := userprofile.Normalize("EU2612120002", userprofile.Profile{CountryCode: "US"}).Profile
	merged, changed := userprofile.MergeValidIncoming(base, userprofile.Profile{
		Email:      "new.valid@company.io",
		Phone:      "invalid-phone",
		PostalCode: "badzip",
		City:       "Austin",
	})
	if !changed {
		t.Fatalf("expected changed=true")
	}
	if merged.Email != "new.valid@company.io" || merged.City != "Austin" {
		t.Fatalf("expected valid fields updated, got %+v", merged)
	}
	if merged.Phone != base.Phone || merged.PostalCode != base.PostalCode {
		t.Fatalf("invalid fields should not overwrite base values: got %+v vs base %+v", merged, base)
	}
}

// TestFallbackMerchantUserIDByAccount 验证老商户代付不传用户号时按收款账号生成脱敏且稳定的兜底编号。
func TestFallbackMerchantUserIDByAccount(t *testing.T) {
	u1 := userprofile.FallbackMerchantUserIDByAccount("  US-1234 5678 90  ")
	u2 := userprofile.FallbackMerchantUserIDByAccount("us1234567890")
	if u1 != u2 {
		t.Fatalf("expected normalized account fallback to match: %q vs %q", u1, u2)
	}
	if !strings.HasPrefix(u1, "AUTO_ACCT_") || strings.Contains(u1, "1234") {
		t.Fatalf("expected masked AUTO_ACCT_ prefix without raw account digits, got %q", u1)
	}
}
