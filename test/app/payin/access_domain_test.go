package payin_test

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/charliswen/trade_go/app/payin/domain"
)

// TestPayinAccessDomainValidators 验证代收接入安全的纯领域校验不变量：
// 仅允许 RSA2 / HMAC-SHA256、强制 RSA >= 2048 位、禁止停用密钥复启用、单条 IP/CIDR 规范化及 HTTPS/事件校验。
func TestPayinAccessDomainValidators(t *testing.T) {
	// 1. 签名算法校验（拒绝 MD5 等旧算法）
	if alg, err := domain.NormalizeSignAlg(" rsa2 "); err != nil || alg != domain.SignAlgRSA2 {
		t.Fatalf("expected RSA2, got alg=%q err=%v", alg, err)
	}
	if alg, err := domain.NormalizeSignAlg("hmac-sha256"); err != nil || alg != domain.SignAlgHMACSHA256 {
		t.Fatalf("expected HMAC-SHA256, got alg=%q err=%v", alg, err)
	}
	if _, err := domain.NormalizeSignAlg("MD5"); err == nil {
		t.Fatal("expected MD5 rejected")
	}

	// 2. RSA 公钥规范化与 >= 2048 位约束
	priv2048, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("GenerateKey 2048: %v", err)
	}
	pkixDER, _ := x509.MarshalPKIXPublicKey(&priv2048.PublicKey)
	bareB64 := base64.StdEncoding.EncodeToString(pkixDER)
	pemText, bits, err := domain.ValidateAndNormalizeRSAPublicKey(bareB64)
	if err != nil || bits != 2048 || !strings.Contains(pemText, "BEGIN PUBLIC KEY") {
		t.Fatalf("expected normalized 2048-bit PEM, got bits=%d err=%v", bits, err)
	}

	priv1024, err := rsa.GenerateKey(rand.Reader, 1024)
	if err != nil {
		t.Fatalf("GenerateKey 1024: %v", err)
	}
	weakDER, _ := x509.MarshalPKIXPublicKey(&priv1024.PublicKey)
	if _, _, err := domain.ValidateAndNormalizeRSAPublicKey(base64.StdEncoding.EncodeToString(weakDER)); err == nil {
		t.Fatal("expected 1024-bit RSA key rejected")
	}

	// 3. 密钥状态机：生效 <-> 宽限期 -> 停用，已停用禁止再启用
	if err := domain.ValidateKeyStatusTransition(domain.KeyStatusActive, domain.KeyStatusGrace); err != nil {
		t.Fatalf("active -> grace should be allowed: %v", err)
	}
	if err := domain.ValidateKeyStatusTransition(domain.KeyStatusActive, domain.KeyStatusActive); err == nil {
		t.Fatal("no-op transition should fail")
	}
	if err := domain.ValidateKeyStatusTransition(domain.KeyStatusDisabled, domain.KeyStatusActive); err == nil {
		t.Fatal("reactivating disabled key must fail")
	}

	// 4. key_no 与 HMAC secret 生成
	keyNo, err := domain.GenerateKeyNo()
	if err != nil || !strings.HasPrefix(keyNo, "PIK") || len(keyNo) != 19 {
		t.Fatalf("unexpected payin key_no: %q err=%v", keyNo, err)
	}
	sec, err := domain.GenerateHMACSecret()
	if err != nil || len(sec) != 64 {
		t.Fatalf("unexpected hmac secret len=%d err=%v", len(sec), err)
	}

	// 5. 单条 IP/CIDR 校验
	if got, err := domain.ValidateSingleIPOrCIDR("10.10.1.99/24"); err != nil || got != "10.10.1.0/24" {
		t.Fatalf("expected masked CIDR 10.10.1.0/24, got %q err=%v", got, err)
	}
	if _, err := domain.ValidateSingleIPOrCIDR("10.10.1.1,10.10.1.2"); err == nil {
		t.Fatal("expected comma-separated multi IP rejected")
	}

	// 6. Webhook URL 与事件归一化
	if _, err := domain.ValidateWebhookURL("http://example.com/cb", true); err == nil {
		t.Fatal("expected non-localhost http webhook rejected")
	}
	if u, err := domain.ValidateWebhookURL("http://127.0.0.1:8080/cb", true); err != nil || u != "http://127.0.0.1:8080/cb" {
		t.Fatalf("expected localhost http allowed for dev: %q err=%v", u, err)
	}
	if evs, err := domain.NormalizeWebhookEvents("refund, PAYIN_SUCCESS , refund"); err != nil || evs != "REFUND,PAYIN_SUCCESS" {
		t.Fatalf("unexpected normalized events: %q err=%v", evs, err)
	}
	if _, err := domain.NormalizeWebhookEvents("PAYOUT_SUCCESS"); err == nil {
		t.Fatal("expected payout event rejected in payin domain")
	}
}
