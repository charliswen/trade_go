package merchantdto_test

import (
	"encoding/json"
	"strings"
	"testing"

	payinpb "trade_go/app/payin/rpc/pb"
	payoutpb "trade_go/app/payout/rpc/pb"
	"trade_go/pkg/merchantdto"
)

// TestFromPayinOrderStripsInternalSecrets 验证代收商户白名单 DTO 绝不序列化任何商业机密或内部路由/风控字段，并脱敏报错文本中的卡号。
func TestFromPayinOrderStripsInternalSecrets(t *testing.T) {
	raw := &payinpb.PayinOrderInfo{
		OrderNo:          "PI202612120001",
		MerchantOrderNo:  "MORD-1001",
		MerchantNo:       "M1001",
		AppId:            10,
		MethodCode:       "VISA",
		CountryCode:      "US",
		Currency:         "USD",
		Amount:           "100.00",
		ActualPaidAmount: "100.00",
		MerchantFee:      "3.50",
		SettleAmount:     "96.50",
		Status:           3,
		NotifyStatus:     2,
		PayUrl:           "https://pay.example.com/checkout/1",
		FailReason:       "card 4111111111111111 declined by issuer",
		MemberId:         "u_001",
		// 以下字段均为严禁向商户暴露的内部机密字段
		ChannelCode:      "payplus",
		AccountCode:      "MID-SECRET-99",
		ChannelProductId: 88,
		ChannelOrderNo:   "CH-ORD-777",
		ChannelCostFee:   "1.20",
		PlatformProfit:   "2.30",
		AgentCommission:  "0.50",
		FeeRuleSnapshot:  `{"cost_rate":"0.012"}`,
		RiskScore:        72,
		RiskDecision:     2,
		RiskEvalNo:       "RE-001",
		PlatformUserNo:   "EU261212000001",
	}

	dto := merchantdto.FromPayinOrder(raw)
	if dto == nil {
		t.Fatalf("expected non-nil dto")
	}
	b, err := json.Marshal(dto)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}

	forbiddenKeys := []string{
		"channel_code", "account_code", "channel_product_id", "channel_order_no",
		"channel_cost_fee", "platform_profit", "agent_commission", "channel_rebate",
		"fee_rule_snapshot", "risk_score", "risk_decision", "risk_eval_no",
		"platform_user_no", "raw_error_code", "ledger_status",
	}
	for _, k := range forbiddenKeys {
		if _, exists := m[k]; exists {
			t.Errorf("forbidden internal key %q leaked into merchant PayinOrder JSON: %s", k, string(b))
		}
	}
	if strings.Contains(string(b), "4111111111111111") {
		t.Errorf("plaintext PAN leaked in FailReason: %s", string(b))
	}
	if dto.OrderNo != raw.OrderNo || dto.MerchantFee != "3.50" || dto.SettleAmount != "96.50" {
		t.Errorf("expected merchant-visible fields preserved, got %+v", dto)
	}
}

// TestFromPayoutOrderStripsInternalSecrets 验证代付商户白名单 DTO 严格裁剪通道成本/净利润/路由编码并兜底脱敏卡号。
func TestFromPayoutOrderStripsInternalSecrets(t *testing.T) {
	raw := &payoutpb.PayoutOrderInfo{
		OrderNo:            "PO202612120001",
		MerchantOrderNo:    "MP-1001",
		MerchantNo:         "M1001",
		AppId:              10,
		MethodCode:         "CARD_PAYOUT",
		CountryCode:        "US",
		Currency:           "USD",
		DeductMode:         1,
		ApplyAmount:        "200.00",
		SuccessAmount:      "200.00",
		MerchantFee:        "4.00",
		ActualDeductAmount: "204.00",
		PayeeReceiveAmount: "200.00",
		Status:             5,
		PayeeAccount:       "4111111111111111",
		FailReason:         "card 4111111111111111 rejected",
		MemberId:           "u_002",
		// 内部机密字段
		ChannelCode:    "payplus",
		AccountCode:    "MID-PAYOUT-01",
		ChannelOrderNo: "CH-PO-888",
		ChannelCostFee: "1.00",
		PlatformProfit: "3.00",
		PlatformUserNo: "EU261212000002",
	}

	dto := merchantdto.FromPayoutOrder(raw)
	if dto == nil {
		t.Fatalf("expected non-nil dto")
	}
	b, err := json.Marshal(dto)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatalf("json.Unmarshal: %v", err)
	}

	forbiddenKeys := []string{
		"channel_code", "account_code", "channel_order_no",
		"channel_cost_fee", "platform_profit", "platform_user_no",
		"raw_error_code", "ledger_status", "risk_score", "risk_decision",
	}
	for _, k := range forbiddenKeys {
		if _, exists := m[k]; exists {
			t.Errorf("forbidden internal key %q leaked into merchant PayoutOrder JSON: %s", k, string(b))
		}
	}
	if strings.Contains(string(b), "4111111111111111") {
		t.Errorf("plaintext PAN leaked in PayoutOrder JSON: %s", string(b))
	}
	if dto.ApplyAmount != "200.00" || dto.MerchantFee != "4.00" {
		t.Errorf("expected merchant-visible fields preserved, got %+v", dto)
	}
}
