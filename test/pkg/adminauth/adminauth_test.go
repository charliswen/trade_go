package adminauth_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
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

// TestVerifierMatchesPlatformAdmin10LineCanonical 验证按 platform_admin 10 行规范构造的请求可验签通过，
// 且篡改 X-Admin-Login-Name 或 X-Trace-Id 时必须拒绝。
func TestVerifierMatchesPlatformAdmin10LineCanonical(t *testing.T) {
	now := time.Date(2026, 12, 4, 13, 0, 0, 0, time.UTC)
	secret := []byte("0123456789abcdef0123456789abcdef")

	verifier := adminauth.NewVerifier(adminauth.Config{
		ExpectedBizDomain: "acquiring",
		SigningKeys:       map[string][]byte{"v1": secret},
		MaxClockSkew:      60 * time.Second,
		NowFunc:           func() time.Time { return now },
	})

	perms := "acquiring.access,acquiring.merchant.view"
	digestSum := sha256.Sum256([]byte(perms))
	permsDigest := hex.EncodeToString(digestSum[:])
	ts := "1796389200"
	traceID := "5b32fadcf6286e2c3f80d6248449d9cd"

	canonical := strings.Join([]string{
		ts,
		"acquiring",
		http.MethodGet,
		"/v1/me",
		"1",
		"root",
		"true",
		permsDigest,
		"127.0.0.1",
		traceID,
	}, "\n")
	mac := hmac.New(sha256.New, secret)
	_, _ = mac.Write([]byte(canonical))
	sig := hex.EncodeToString(mac.Sum(nil))

	newReq := func() *http.Request {
		r := httptest.NewRequest(http.MethodGet, "/v1/me", nil)
		r.Header.Set(adminauth.HeaderBizDomain, "acquiring")
		r.Header.Set(adminauth.HeaderAccountID, "1")
		r.Header.Set(adminauth.HeaderLoginName, "root")
		r.Header.Set(adminauth.HeaderDisplayName, "%E8%B6%85%E7%AE%A1")
		r.Header.Set(adminauth.HeaderIsSuper, "true")
		r.Header.Set(adminauth.HeaderPermissions, perms)
		r.Header.Set(adminauth.HeaderPermissionsDigest, permsDigest)
		r.Header.Set(adminauth.HeaderClientIP, "127.0.0.1")
		r.Header.Set("X-Trace-Id", traceID)
		r.Header.Set(adminauth.HeaderTimestamp, ts)
		r.Header.Set(adminauth.HeaderKeyVersion, "v1")
		r.Header.Set(adminauth.HeaderSignature, sig)
		return r
	}

	ac, err := verifier.Verify(newReq())
	if err != nil {
		t.Fatalf("expected 10-line canonical verify success, got err: %v", err)
	}
	if ac.AccountID != 1 || ac.LoginName != "root" || ac.TraceID != traceID || !ac.IsSuper {
		t.Fatalf("unexpected admin context: %+v", ac)
	}

	reqTamperLogin := newReq()
	reqTamperLogin.Header.Set(adminauth.HeaderLoginName, "attacker")
	if _, err := verifier.Verify(reqTamperLogin); err == nil {
		t.Fatal("expected tampered X-Admin-Login-Name to fail verification")
	}

	reqTamperTrace := newReq()
	reqTamperTrace.Header.Set("X-Trace-Id", "00000000000000000000000000000000")
	if _, err := verifier.Verify(reqTamperTrace); err == nil {
		t.Fatal("expected tampered X-Trace-Id to fail verification")
	}
}
