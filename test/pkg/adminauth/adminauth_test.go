package adminauth_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/charliswen/trade_go/pkg/adminauth"
)

// TestVerifierSuccessAndPermissionCheck 验证 platform_admin 网关签名加签/验签闭环，
// 包括中文显示名解转义、上下文注入以及 RequireAnyPermission 放行校验。
func TestVerifierSuccessAndPermissionCheck(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	secret := []byte("0123456789abcdef0123456789abcdef")

	verifier := adminauth.NewVerifier(adminauth.Config{
		ExpectedBizDomain: "acquiring",
		SigningKeys:       map[string][]byte{"v1": secret},
		MaxClockSkew:      60 * time.Second,
		NowFunc:           func() time.Time { return now },
	})

	req := httptest.NewRequest(http.MethodPost, "/v1/withdraws/WD261201001/approve", nil)
	adminauth.SignRequest(req, "v1", secret, &adminauth.AdminContext{
		BizDomain:   "acquiring",
		AccountID:   10001,
		LoginName:   "alice",
		DisplayName: "张财务",
		IsSuper:     false,
		Permissions: map[string]struct{}{
			"acquiring.finance.withdraw_approve": {},
		},
		ClientIP: "203.0.113.10",
		TraceID:  "trace-12345",
	}, now)

	var gotAdmin *adminauth.AdminContext
	handler := verifier.Middleware(adminauth.RequireAnyPermission("acquiring.finance.withdraw_approve", "acquiring.finance.adjust_approve")(func(w http.ResponseWriter, r *http.Request) {
		ac, ok := adminauth.FromContext(r.Context())
		if !ok {
			t.Fatal("expected admin context")
		}
		gotAdmin = ac
		w.WriteHeader(http.StatusOK)
	}))

	rec := httptest.NewRecorder()
	handler(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	if gotAdmin.AccountID != 10001 || gotAdmin.DisplayName != "张财务" || gotAdmin.ClientIP != "203.0.113.10" {
		t.Fatalf("unexpected admin context: %+v", gotAdmin)
	}
}

// TestVerifierRejectsExpiredAndTampered 验证网关验签器的防重放与防篡改能力：
// 1. 时间戳过期拒绝；2. 篡改 X-Admin-Is-Super 提权拒绝；3. 缺少对应权限码返回 403。
func TestVerifierRejectsExpiredAndTampered(t *testing.T) {
	now := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	secret := []byte("0123456789abcdef0123456789abcdef")

	verifier := adminauth.NewVerifier(adminauth.Config{
		ExpectedBizDomain: "acquiring",
		SigningKeys:       map[string][]byte{"v1": secret},
		MaxClockSkew:      60 * time.Second,
		NowFunc:           func() time.Time { return now },
	})

	// 1. Expired timestamp
	reqExpired := httptest.NewRequest(http.MethodGet, "/v1/merchants", nil)
	adminauth.SignRequest(reqExpired, "v1", secret, &adminauth.AdminContext{
		BizDomain: "acquiring", AccountID: 1, IsSuper: true,
	}, now.Add(-120*time.Second))
	if _, err := verifier.Verify(reqExpired); err == nil {
		t.Fatal("expected expired signature to fail")
	}

	// 2. Tampered IsSuper header
	reqTampered := httptest.NewRequest(http.MethodGet, "/v1/merchants", nil)
	adminauth.SignRequest(reqTampered, "v1", secret, &adminauth.AdminContext{
		BizDomain: "acquiring", AccountID: 1, IsSuper: false,
	}, now)
	reqTampered.Header.Set(adminauth.HeaderIsSuper, "true")
	if _, err := verifier.Verify(reqTampered); err == nil {
		t.Fatal("expected tampered signature to fail")
	}

	// 3. Missing permission returns 403
	reqNoPerm := httptest.NewRequest(http.MethodGet, "/v1/merchants", nil)
	adminauth.SignRequest(reqNoPerm, "v1", secret, &adminauth.AdminContext{
		BizDomain: "acquiring", AccountID: 2, IsSuper: false,
		Permissions: map[string]struct{}{"acquiring.merchant.view": {}},
	}, now)
	rec := httptest.NewRecorder()
	verifier.Middleware(adminauth.RequirePermission("acquiring.finance.adjust_approve")(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))(rec, reqNoPerm)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403, got %d", rec.Code)
	}
}
