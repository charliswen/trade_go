package portal_test

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"trade_go/app/portal/auth"
)

// TestJWTIssueVerifyAndTamper 验证商户门户 HS256 JWT 签发、解析、过期失效、签名篡改与 alg=none 降级拦截。
func TestJWTIssueVerifyAndTamper(t *testing.T) {
	if _, err := auth.NewJWTManager("short-secret", time.Hour); err == nil {
		t.Fatalf("expected error for weak JWT secret shorter than 16 bytes")
	}

	baseTime := time.Date(2026, 12, 7, 10, 0, 0, 0, time.UTC)
	mgr, err := auth.NewJWTManager("test-portal-jwt-secret-key-0123456789", 30*time.Minute)
	if err != nil {
		t.Fatalf("NewJWTManager: %v", err)
	}
	mgr.SetNowFunc(func() time.Time { return baseTime })

	tok, exp, err := mgr.Issue(auth.Session{
		UserID:     101,
		MerchantID: 202,
		MerchantNo: "M20260001",
		UserName:   "owner",
		RoleID:     1,
		IsMaster:   true,
	})
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}
	if !exp.Equal(baseTime.Add(30 * time.Minute)) {
		t.Fatalf("unexpected exp %v", exp)
	}

	sess, err := mgr.Verify(tok)
	if err != nil {
		t.Fatalf("Verify valid token: %v", err)
	}
	if sess.MerchantID != 202 || sess.UserID != 101 || sess.MerchantNo != "M20260001" || !sess.IsMaster {
		t.Fatalf("unexpected session claims: %+v", sess)
	}

	// 篡改签名最后一位必须拒绝
	tampered := tok[:len(tok)-1] + "A"
	if tampered == tok {
		tampered = tok[:len(tok)-1] + "B"
	}
	if _, err := mgr.Verify(tampered); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken for tampered signature, got %v", err)
	}

	// 伪造 alg=none 头部必须拒绝
	parts := strings.Split(tok, ".")
	noneHdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"none","typ":"JWT"}`))
	if _, err := mgr.Verify(noneHdr + "." + parts[1] + "." + parts[2]); !errors.Is(err, auth.ErrInvalidToken) {
		t.Fatalf("expected ErrInvalidToken for alg=none downgrade, got %v", err)
	}

	// 推进时钟越过过期时间后必须返回 ErrExpiredToken
	mgr.SetNowFunc(func() time.Time { return baseTime.Add(31 * time.Minute) })
	if _, err := mgr.Verify(tok); !errors.Is(err, auth.ErrExpiredToken) {
		t.Fatalf("expected ErrExpiredToken after expiry, got %v", err)
	}
}

// TestJWTMiddleware 验证无 Token 返回 401、有效 Bearer Token 放行并准确注入会话与客户端 IP。
func TestJWTMiddleware(t *testing.T) {
	mgr, err := auth.NewJWTManager("test-portal-jwt-secret-key-0123456789", time.Hour)
	if err != nil {
		t.Fatalf("NewJWTManager: %v", err)
	}
	tok, _, err := mgr.Issue(auth.Session{
		UserID:     88,
		MerchantID: 99,
		MerchantNo: "M99",
		UserName:   "finance",
	})
	if err != nil {
		t.Fatalf("Issue: %v", err)
	}

	var gotSess *auth.Session
	handler := mgr.Middleware(func(w http.ResponseWriter, r *http.Request) {
		sess, ok := auth.FromContext(r.Context())
		if !ok {
			t.Errorf("expected session in context")
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		gotSess = sess
		w.WriteHeader(http.StatusOK)
	})

	// 1. 缺失 Authorization 应返回 401
	rec1 := httptest.NewRecorder()
	req1 := httptest.NewRequest(http.MethodGet, "/portal/v1/profile", nil)
	handler(rec1, req1)
	if rec1.Code != http.StatusUnauthorized {
		t.Fatalf("missing bearer status = %d, want 401", rec1.Code)
	}

	// 2. 经内网反代携带合法 Bearer Token 与 X-Forwarded-For 应放行并采信可信代理前的真实客户端公网 IP
	rec2 := httptest.NewRecorder()
	req2 := httptest.NewRequest(http.MethodGet, "/portal/v1/profile", nil)
	req2.RemoteAddr = "10.0.0.1:45678"
	req2.Header.Set("Authorization", "Bearer "+tok)
	req2.Header.Set("X-Forwarded-For", "203.0.113.10, 10.0.0.1")
	handler(rec2, req2)
	if rec2.Code != http.StatusOK {
		t.Fatalf("valid bearer status = %d, want 200", rec2.Code)
	}
	if gotSess == nil || gotSess.MerchantID != 99 || gotSess.ClientIP != "203.0.113.10" {
		t.Fatalf("unexpected injected session: %+v", gotSess)
	}

	// 3. 公网直连客户端伪造 X-Forwarded-For 时必须忽略伪造头，仅采信 RemoteAddr
	rec3 := httptest.NewRecorder()
	req3 := httptest.NewRequest(http.MethodGet, "/portal/v1/profile", nil)
	req3.RemoteAddr = "198.51.100.7:54321"
	req3.Header.Set("Authorization", "Bearer "+tok)
	req3.Header.Set("X-Forwarded-For", "127.0.0.1")
	handler(rec3, req3)
	if rec3.Code != http.StatusOK || gotSess.ClientIP != "198.51.100.7" {
		t.Fatalf("spoofed XFF must be ignored, got status=%d ip=%s", rec3.Code, gotSess.ClientIP)
	}
}

// TestJWTIdleTimeoutAndRevocation 验证 PCI Req 8.2.8 的 15 分钟空闲滑动超时、单会话登出吊销及改密全量吊销能力。
func TestJWTIdleTimeoutAndRevocation(t *testing.T) {
	now := time.Date(2026, 12, 12, 12, 0, 0, 0, time.UTC)
	mgr, err := auth.NewJWTManager("test-portal-jwt-secret-key-0123456789", 2*time.Hour)
	if err != nil {
		t.Fatalf("NewJWTManager: %v", err)
	}
	mgr.SetIdleTimeout(15 * time.Minute)
	mgr.SetNowFunc(func() time.Time { return now })

	tok1, _, err := mgr.Issue(auth.Session{UserID: 501, MerchantID: 601, MerchantNo: "M601", UserName: "ops"})
	if err != nil {
		t.Fatalf("Issue tok1: %v", err)
	}

	// 10 分钟后活跃访问应放行并刷新空闲滑动窗口
	now = now.Add(10 * time.Minute)
	sess1, err := mgr.Verify(tok1)
	if err != nil {
		t.Fatalf("Verify at +10m should succeed: %v", err)
	}

	// 再过 10 分钟（距上次活跃仅 10 分钟，距签发已 20 分钟）仍应保持活跃
	now = now.Add(10 * time.Minute)
	if _, err := mgr.Verify(tok1); err != nil {
		t.Fatalf("Verify at +20m with sliding touch should succeed: %v", err)
	}

	// 连续空闲 16 分钟超过 15 分钟红线，必须返回 ErrIdleTimeout
	now = now.Add(16 * time.Minute)
	if _, err := mgr.Verify(tok1); !errors.Is(err, auth.ErrIdleTimeout) {
		t.Fatalf("expected ErrIdleTimeout after 16m idle, got %v", err)
	}

	// 登出吊销单个会话（不影响同用户另一会话）
	tok2, _, err := mgr.Issue(auth.Session{UserID: 501, MerchantID: 601, MerchantNo: "M601", UserName: "ops"})
	if err != nil {
		t.Fatalf("Issue tok2: %v", err)
	}
	sess2, err := mgr.Verify(tok2)
	if err != nil || sess2.SessionID == "" || sess2.SessionID == sess1.SessionID {
		t.Fatalf("expected distinct SessionID, got err=%v sess2=%+v", err, sess2)
	}
	if err := mgr.RevokeSession(context.Background(), sess2.SessionID); err != nil {
		t.Fatalf("RevokeSession: %v", err)
	}
	if _, err := mgr.Verify(tok2); !errors.Is(err, auth.ErrSessionRevoked) {
		t.Fatalf("expected ErrSessionRevoked after logout, got %v", err)
	}

	// 改密/冻结全量吊销用户历史会话，同时新签发会话不受影响
	tokOld, _, err := mgr.Issue(auth.Session{UserID: 502, MerchantID: 602, MerchantNo: "M602", UserName: "admin"})
	if err != nil {
		t.Fatalf("Issue tokOld: %v", err)
	}
	if err := mgr.RevokeUserSessions(context.Background(), 502); err != nil {
		t.Fatalf("RevokeUserSessions: %v", err)
	}
	if _, err := mgr.Verify(tokOld); !errors.Is(err, auth.ErrSessionRevoked) {
		t.Fatalf("expected ErrSessionRevoked for pre-cutoff token, got %v", err)
	}
	now = now.Add(2 * time.Second)
	tokNew, _, err := mgr.Issue(auth.Session{UserID: 502, MerchantID: 602, MerchantNo: "M602", UserName: "admin"})
	if err != nil {
		t.Fatalf("Issue tokNew: %v", err)
	}
	if _, err := mgr.Verify(tokNew); err != nil {
		t.Fatalf("post-cutoff newly issued token should pass, got %v", err)
	}
}
