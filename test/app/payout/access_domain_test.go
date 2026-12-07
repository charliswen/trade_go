package payout_test

import (
	"strings"
	"testing"

	"github.com/charliswen/trade_go/app/payout/domain"
)

// TestPayoutAccessDomainIsolation 验证代付接入安全领域校验的物理隔离属性：
// 代付密钥编号以 POK 开头，仅接受 PAYOUT_* 回调事件并拒绝代收事件（如 REFUND / DISPUTE）。
func TestPayoutAccessDomainIsolation(t *testing.T) {
	keyNo, err := domain.GenerateKeyNo()
	if err != nil || !strings.HasPrefix(keyNo, "POK") || len(keyNo) != 19 {
		t.Fatalf("unexpected payout key_no: %q err=%v", keyNo, err)
	}

	if evs, err := domain.NormalizeWebhookEvents(""); err != nil || evs != domain.DefaultPayoutWebhookEvents {
		t.Fatalf("expected default payout events %q, got %q err=%v", domain.DefaultPayoutWebhookEvents, evs, err)
	}
	if evs, err := domain.NormalizeWebhookEvents("payout_fail, PAYOUT_SUCCESS, payout_fail"); err != nil || evs != "PAYOUT_FAIL,PAYOUT_SUCCESS" {
		t.Fatalf("unexpected normalized payout events: %q err=%v", evs, err)
	}
	if _, err := domain.NormalizeWebhookEvents("REFUND"); err == nil {
		t.Fatal("expected payin event REFUND rejected in payout domain")
	}
	if env, err := domain.NormalizeEnv(0); err != nil || env != domain.EnvProduction {
		t.Fatalf("expected default env Production(2), got %d err=%v", env, err)
	}
	if _, err := domain.NormalizeEnv(9); err == nil {
		t.Fatal("expected invalid env rejected")
	}
}
