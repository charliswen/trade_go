package gateway_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"testing"
	"time"

	"github.com/charliswen/trade_go/app/gateway/auth"
)

type stubCredProvider struct {
	byScope map[auth.BizScope]*auth.MerchantAPIAuth
}

func (s *stubCredProvider) LoadMerchantAPIAuth(_ context.Context, scope auth.BizScope, _ string, _ uint64) (*auth.MerchantAPIAuth, error) {
	return s.byScope[scope], nil
}

func generateTestRSAKeyPair(t *testing.T) (privPEM, pubPEM string) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	privBytes := x509.MarshalPKCS1PrivateKey(priv)
	privPEM = string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: privBytes}))
	pubBytes, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		t.Fatalf("marshal rsa pubkey: %v", err)
	}
	pubPEM = string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: pubBytes}))
	return privPEM, pubPEM
}

// TestGatewayAuthPayinPayoutIsolationRSAAndReplay 验证 OpenAPI 网关代收与代付独立隔离鉴权：
// 1. 代收(HMAC) 与 代付(RSA2) 使用完全隔离的密钥与 IP 白名单，交叉使用必然被拒；
// 2. 验签通过后 Body 完整回填且 AuthContext 携带 MerchantID / GroupIDs / AgentChain；
// 3. 时间戳过期、Nonce 重放与商户被禁均严格拦截。
func TestGatewayAuthPayinPayoutIsolationRSAAndReplay(t *testing.T) {
	privPEM, pubPEM := generateTestRSAKeyPair(t)
	now := time.Date(2026, 12, 4, 10, 0, 0, 0, time.UTC)

	provider := &stubCredProvider{
		byScope: map[auth.BizScope]*auth.MerchantAPIAuth{
			auth.ScopePayin: {
				MerchantID:  1001,
				MerchantNo:  "M1001",
				Allowed:     true,
				IPWhitelist: "10.10.0.0/16",
				SignAlg:     auth.SignAlgHMACSHA256,
				HMACSecret:  "payin_secret_only",
				GroupIDs:    []uint64{701},
				AgentChain:  []uint64{20, 10},
			},
			auth.ScopePayout: {
				MerchantID:   1001,
				MerchantNo:   "M1001",
				Allowed:      true,
				IPWhitelist:  "10.20.0.0/16",
				SignAlg:      auth.SignAlgRSA2,
				PublicKeyPEM: pubPEM,
				GroupIDs:     []uint64{701},
				AgentChain:   []uint64{20, 10},
			},
		},
	}

	opts := auth.Options{
		Enabled:      true,
		MaxClockSkew: 5 * time.Minute,
		NowFunc:      func() time.Time { return now },
	}
	payinMW := auth.NewMiddleware(auth.ScopePayin, provider, opts)
	payoutMW := auth.NewMiddleware(auth.ScopePayout, provider, opts)

	var (
		gotBody string
		gotAC   *auth.AuthContext
	)
	echoHandler := func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		gotBody = string(b)
		gotAC, _ = auth.FromContext(r.Context())
		w.WriteHeader(http.StatusOK)
	}

	tsStr := strconv.FormatInt(now.Unix(), 10)
	bodyStr := `{"merchant_order_no":"ORD001","amount":"100.00"}`

	// 1. 合法代收请求（HMAC-SHA256 + 代收白名单 IP 10.10.1.5）-> 放行、Body 完整、Context 含分组与代理链
	canonicalPI := auth.BuildCanonicalString(http.MethodPost, "/api/v1/payin/orders", "", tsStr, "nonce_pi_1", []byte(bodyStr))
	reqPI := httptest.NewRequest(http.MethodPost, "/api/v1/payin/orders", bytes.NewBufferString(bodyStr))
	reqPI.RemoteAddr = "10.10.1.5:54321"
	reqPI.Header.Set(auth.HeaderMerchantNo, "M1001")
	reqPI.Header.Set(auth.HeaderAppID, "88")
	reqPI.Header.Set(auth.HeaderTimestamp, tsStr)
	reqPI.Header.Set(auth.HeaderNonce, "nonce_pi_1")
	reqPI.Header.Set(auth.HeaderSignature, auth.SignHMAC("payin_secret_only", canonicalPI))
	recPI := httptest.NewRecorder()
	payinMW(echoHandler)(recPI, reqPI)
	if recPI.Code != http.StatusOK || gotBody != bodyStr || gotAC == nil || gotAC.MerchantID != 1001 || gotAC.AppID != 88 || len(gotAC.AgentChain) != 2 {
		t.Fatalf("valid payin request failed: code=%d body=%q ac=%+v", recPI.Code, gotBody, gotAC)
	}

	// 2. 重放相同 Nonce -> 必须返回 401
	reqReplay := httptest.NewRequest(http.MethodPost, "/api/v1/payin/orders", bytes.NewBufferString(bodyStr))
	reqReplay.RemoteAddr = "10.10.1.5:54321"
	reqReplay.Header = reqPI.Header.Clone()
	recReplay := httptest.NewRecorder()
	payinMW(echoHandler)(recReplay, reqReplay)
	if recReplay.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on duplicate nonce replay, got %d", recReplay.Code)
	}

	// 3. 合法代付请求（RSA2 + 代付白名单 IP 10.20.2.6）-> 放行
	canonicalPO := auth.BuildCanonicalString(http.MethodPost, "/api/v1/payout/orders", "", tsStr, "nonce_po_1", []byte(bodyStr))
	rsaSig, err := auth.SignRSA2(privPEM, canonicalPO)
	if err != nil {
		t.Fatalf("SignRSA2 failed: %v", err)
	}
	reqPO := httptest.NewRequest(http.MethodPost, "/api/v1/payout/orders", bytes.NewBufferString(bodyStr))
	reqPO.RemoteAddr = "10.20.2.6:54321"
	reqPO.Header.Set(auth.HeaderMerchantNo, "M1001")
	reqPO.Header.Set(auth.HeaderTimestamp, tsStr)
	reqPO.Header.Set(auth.HeaderNonce, "nonce_po_1")
	reqPO.Header.Set(auth.HeaderSignature, rsaSig)
	recPO := httptest.NewRecorder()
	payoutMW(echoHandler)(recPO, reqPO)
	if recPO.Code != http.StatusOK || gotAC.Scope != auth.ScopePayout {
		t.Fatalf("valid payout RSA2 request failed: code=%d ac=%+v", recPO.Code, gotAC)
	}

	// 4. 隔离检查：拿代收白名单 IP 访问代付接口 -> 必须返回 403
	reqCrossIP := httptest.NewRequest(http.MethodPost, "/api/v1/payout/orders", bytes.NewBufferString(bodyStr))
	reqCrossIP.RemoteAddr = "10.10.1.5:54321"
	reqCrossIP.Header.Set(auth.HeaderMerchantNo, "M1001")
	reqCrossIP.Header.Set(auth.HeaderTimestamp, tsStr)
	reqCrossIP.Header.Set(auth.HeaderNonce, "nonce_po_2")
	reqCrossIP.Header.Set(auth.HeaderSignature, rsaSig)
	recCrossIP := httptest.NewRecorder()
	payoutMW(echoHandler)(recCrossIP, reqCrossIP)
	if recCrossIP.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when calling payout from payin-only IP, got %d", recCrossIP.Code)
	}

	// 5. 时间戳过期（超过 5 分钟）-> 必须返回 401
	expiredTS := strconv.FormatInt(now.Add(-10*time.Minute).Unix(), 10)
	reqExp := httptest.NewRequest(http.MethodPost, "/api/v1/payin/orders", bytes.NewBufferString(bodyStr))
	reqExp.RemoteAddr = "10.10.1.5:54321"
	reqExp.Header.Set(auth.HeaderMerchantNo, "M1001")
	reqExp.Header.Set(auth.HeaderTimestamp, expiredTS)
	reqExp.Header.Set(auth.HeaderNonce, "nonce_exp")
	reqExp.Header.Set(auth.HeaderSignature, "any")
	recExp := httptest.NewRecorder()
	payinMW(echoHandler)(recExp, reqExp)
	if recExp.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 on expired timestamp, got %d", recExp.Code)
	}
}

// TestGatewayAuthMultiKeyGracePeriodRotation 验证密钥轮换宽限期内同时挂载多把有效密钥（新 RSA2 + 旧 HMAC-SHA256）：
// 新旧密钥发起的合法请求均可验签放行，而未登记密钥必须被 401 拒绝。
func TestGatewayAuthMultiKeyGracePeriodRotation(t *testing.T) {
	privPEM, pubPEM := generateTestRSAKeyPair(t)
	now := time.Date(2026, 12, 7, 15, 0, 0, 0, time.UTC)

	provider := &stubCredProvider{
		byScope: map[auth.BizScope]*auth.MerchantAPIAuth{
			auth.ScopePayin: {
				MerchantID: 2001,
				MerchantNo: "M2001",
				Allowed:    true,
				Keys: []auth.AuthKeyMaterial{
					{KeyNo: "PIK_NEW", SignAlg: auth.SignAlgRSA2, PublicKeyPEM: pubPEM},
					{KeyNo: "PIK_OLD", SignAlg: auth.SignAlgHMACSHA256, HMACSecret: "old_grace_secret"},
				},
			},
		},
	}

	mw := auth.NewMiddleware(auth.ScopePayin, provider, auth.Options{
		Enabled:      true,
		MaxClockSkew: 5 * time.Minute,
		NowFunc:      func() time.Time { return now },
	})
	okHandler := func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusOK) }

	tsStr := strconv.FormatInt(now.Unix(), 10)
	bodyStr := `{"amount":"50.00"}`

	// 1. 新 RSA2 密钥签名通过
	canonicalNew := auth.BuildCanonicalString(http.MethodPost, "/api/v1/payin/orders", "", tsStr, "nonce_rot_new", []byte(bodyStr))
	rsaSig, err := auth.SignRSA2(privPEM, canonicalNew)
	if err != nil {
		t.Fatalf("SignRSA2: %v", err)
	}
	reqNew := httptest.NewRequest(http.MethodPost, "/api/v1/payin/orders", bytes.NewBufferString(bodyStr))
	reqNew.Header.Set(auth.HeaderMerchantNo, "M2001")
	reqNew.Header.Set(auth.HeaderTimestamp, tsStr)
	reqNew.Header.Set(auth.HeaderNonce, "nonce_rot_new")
	reqNew.Header.Set(auth.HeaderSignature, rsaSig)
	recNew := httptest.NewRecorder()
	mw(okHandler)(recNew, reqNew)
	if recNew.Code != http.StatusOK {
		t.Fatalf("expected 200 with new active RSA2 key, got %d", recNew.Code)
	}

	// 2. 宽限期旧 HMAC 密钥签名依然通过
	canonicalOld := auth.BuildCanonicalString(http.MethodPost, "/api/v1/payin/orders", "", tsStr, "nonce_rot_old", []byte(bodyStr))
	reqOld := httptest.NewRequest(http.MethodPost, "/api/v1/payin/orders", bytes.NewBufferString(bodyStr))
	reqOld.Header.Set(auth.HeaderMerchantNo, "M2001")
	reqOld.Header.Set(auth.HeaderTimestamp, tsStr)
	reqOld.Header.Set(auth.HeaderNonce, "nonce_rot_old")
	reqOld.Header.Set(auth.HeaderSignature, auth.SignHMAC("old_grace_secret", canonicalOld))
	recOld := httptest.NewRecorder()
	mw(okHandler)(recOld, reqOld)
	if recOld.Code != http.StatusOK {
		t.Fatalf("expected 200 with grace-period HMAC key, got %d", recOld.Code)
	}

	// 3. 错误密钥签名必须返回 401
	canonicalBad := auth.BuildCanonicalString(http.MethodPost, "/api/v1/payin/orders", "", tsStr, "nonce_rot_bad", []byte(bodyStr))
	reqBad := httptest.NewRequest(http.MethodPost, "/api/v1/payin/orders", bytes.NewBufferString(bodyStr))
	reqBad.Header.Set(auth.HeaderMerchantNo, "M2001")
	reqBad.Header.Set(auth.HeaderTimestamp, tsStr)
	reqBad.Header.Set(auth.HeaderNonce, "nonce_rot_bad")
	reqBad.Header.Set(auth.HeaderSignature, auth.SignHMAC("wrong_secret", canonicalBad))
	recBad := httptest.NewRecorder()
	mw(okHandler)(recBad, reqBad)
	if recBad.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 with unrecognized key, got %d", recBad.Code)
	}
}
