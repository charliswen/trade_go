package payin_test

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"trade_go/app/channel/adapter"
	"trade_go/app/channel/adapter/impls/sandbox"
	payinpb "trade_go/app/payin/rpc/pb"
	"trade_go/app/payin/statemachine"
	"trade_go/pkg/merchantdto"
)

// TestSandboxPreauthCaptureAndVoidFlow 验证内置沙盒适配器完整支持国际卡预授权下单、全额/部分请款、撤销与脱敏卡元数据返回。
func TestSandboxPreauthCaptureAndVoidFlow(t *testing.T) {
	adp := sandbox.New()
	if !adp.Metadata().Capabilities.SupportsPreauth {
		t.Fatal("sandbox adapter must declare SupportsPreauth=true")
	}

	cred := adapter.AccountCredentials{
		ChannelCode:    "SANDBOX",
		AccountCode:    "SBX_MID_01",
		CheckoutDomain: "https://pay.example.com",
	}

	// 1. 发起 AUTH_ONLY 预授权下单（开启 auto_authorize 便于单测直达 AUTHORIZED）
	createResp, err := adp.CreatePayin(context.Background(), cred, adapter.PayinRequest{
		OrderNo:     "PI2612129001",
		MethodCode:  "CARD",
		CountryCode: "US",
		Currency:    "USD",
		Amount:      decimal.RequireFromString("100.00"),
		Preauth:     true,
		Payer:       &adapter.PayerInfo{FullName: "Jane Doe"},
		Extra:       map[string]any{"auto_authorize": true},
	})
	if err != nil {
		t.Fatalf("CreatePayin preauth failed: %v", err)
	}
	if createResp.Status != adapter.StatusAuthorized {
		t.Fatalf("expected AUTHORIZED, got %s", createResp.Status)
	}
	if createResp.CardMeta == nil || len(createResp.CardMeta.CardBin) != 6 || createResp.CardMeta.CardLast4 != "1111" {
		t.Fatalf("expected PCI 6+4 card meta, got %+v", createResp.CardMeta)
	}

	// 2. 部分请款（65.50 USD）
	capResp, err := adp.CapturePayin(context.Background(), cred, adapter.CaptureRequest{
		OrderNo:        "PI2612129001",
		ChannelOrderNo: createResp.ChannelOrderNo,
		CaptureNo:      "CAP_PI2612129001",
		Currency:       "USD",
		Amount:         decimal.RequireFromString("65.50"),
	})
	if err != nil {
		t.Fatalf("CapturePayin failed: %v", err)
	}
	if capResp.Status != adapter.StatusSuccess || !capResp.ActualAmount.Equal(decimal.RequireFromString("65.50")) {
		t.Fatalf("unexpected capture resp: %+v", capResp)
	}
	if capResp.CardMeta == nil || capResp.CardMeta.AuthCode == "" || capResp.CardMeta.ARN == "" || capResp.CardMeta.RRN == "" {
		t.Fatalf("expected AuthCode/ARN/RRN on capture, got %+v", capResp.CardMeta)
	}

	// 3. 预授权撤销
	voidResp, err := adp.VoidPayin(context.Background(), cred, adapter.VoidRequest{
		OrderNo:        "PI2612129002",
		ChannelOrderNo: "SBX_PI_PI2612129002",
		Reason:         "merchant cancelled order",
	})
	if err != nil {
		t.Fatalf("VoidPayin failed: %v", err)
	}
	if voidResp.Status != adapter.StatusVoided {
		t.Fatalf("expected VOIDED, got %s", voidResp.Status)
	}
}

// TestPreauthStateMachineTransitions 验证预授权相关状态机流转的确定性与防非法跨态保护。
func TestPreauthStateMachineTransitions(t *testing.T) {
	if !statemachine.CanTransition(statemachine.OrderStatusPending, statemachine.OrderStatusAuthorized) {
		t.Fatal("PENDING -> AUTHORIZED should be allowed")
	}
	if !statemachine.CanTransition(statemachine.OrderStatusAuthorized, statemachine.OrderStatusSuccess) {
		t.Fatal("AUTHORIZED -> SUCCESS (capture) should be allowed")
	}
	if !statemachine.CanTransition(statemachine.OrderStatusAuthorized, statemachine.OrderStatusVoided) {
		t.Fatal("AUTHORIZED -> VOIDED should be allowed")
	}
	if statemachine.CanTransition(statemachine.OrderStatusSuccess, statemachine.OrderStatusVoided) {
		t.Fatal("SUCCESS -> VOIDED must be rejected")
	}
	if statemachine.CanTransition(statemachine.OrderStatusVoided, statemachine.OrderStatusSuccess) {
		t.Fatal("VOIDED -> SUCCESS must be rejected")
	}
	if st, ok := statemachine.MapChannelStandardStatus("AUTHORIZED"); !ok || st != statemachine.OrderStatusAuthorized {
		t.Fatalf("expected AUTHORIZED mapping, got %d %v", st, ok)
	}
	if st, ok := statemachine.MapChannelStandardStatus("VOIDED"); !ok || st != statemachine.OrderStatusVoided {
		t.Fatalf("expected VOIDED mapping, got %d %v", st, ok)
	}
}

// TestMerchantDTOAfterSalesWhitelistAndSanitization 验证新增退款与收银台会话 DTO 严格裁剪商业机密并脱敏 PAN。
func TestMerchantDTOAfterSalesWhitelistAndSanitization(t *testing.T) {
	refundDTO := merchantdto.FromPayinRefund(&payinpb.PayinRefundInfo{
		RefundNo:             "RF2612120001",
		OrderNo:              "PI2612120001",
		MerchantOrderNo:      "MO100",
		MerchantRefundNo:     "MR100",
		ChannelCode:          "SECRET_PSP_CHANNEL",
		ChannelRefundNo:      "CH_REF_999",
		Currency:             "USD",
		OrderAmount:          "100.00",
		RefundAmount:         "50.00",
		RefundFee:            "1.50",
		MerchantDeductAmount: "51.50",
		Status:               3,
		DeductStatus:         3,
		FailReason:           "declined for card 4111111111111111",
	})
	rawRefund, _ := json.Marshal(refundDTO)
	sRefund := string(rawRefund)
	if strings.Contains(sRefund, "SECRET_PSP_CHANNEL") || strings.Contains(sRefund, "CH_REF_999") {
		t.Fatalf("refund DTO leaked internal channel info: %s", sRefund)
	}
	if strings.Contains(sRefund, "4111111111111111") {
		t.Fatalf("refund DTO failed to sanitize PAN in fail_reason: %s", sRefund)
	}

	sessionDTO := merchantdto.FromCheckoutSession(&payinpb.GetCheckoutSessionResp{
		OrderNo:           "PI2612120001",
		MerchantNo:        "M20260001",
		MethodCode:        "CARD",
		Currency:          "USD",
		Amount:            "100.00",
		TradeMode:         2,
		Status:            2,
		StatusName:        "PENDING",
		HostedRedirectUrl: "https://psp.example.com/checkout/abc",
		FailReason:        "issuer rejected 5555555555554444",
	})
	rawSess, _ := json.Marshal(sessionDTO)
	if strings.Contains(string(rawSess), "5555555555554444") {
		t.Fatalf("checkout session DTO failed to sanitize PAN: %s", string(rawSess))
	}
}
