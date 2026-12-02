package channel_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"image/png"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/charliswen/trade_go/app/channel/adapter"
	"github.com/charliswen/trade_go/app/channel/adapter/mock"
	"github.com/charliswen/trade_go/app/channel/adapter/sandbox"
	"github.com/charliswen/trade_go/pkg/crypto"
)

// RunAdapterComplianceSuite 提供可复用于任意上游 PSP 适配器的通用合规测试套件，
// 验证元数据一致性、基础代收/代付/退款/取消/回执/余额调用契约及响应不变量。
func RunAdapterComplianceSuite(t *testing.T, a adapter.ChannelAdapter, cred adapter.AccountCredentials) {
	t.Helper()
	ctx := context.Background()

	if strings.TrimSpace(a.Code()) == "" {
		t.Fatal("compliance: Code() must not be empty")
	}
	meta := a.Metadata()
	if !strings.EqualFold(meta.Code, a.Code()) {
		t.Fatalf("compliance: Metadata().Code=%q != Code()=%q", meta.Code, a.Code())
	}
	if meta.Name == "" {
		t.Fatal("compliance: Metadata().Name must not be empty")
	}

	if meta.Capabilities.SupportsPayin {
		piResp, err := a.CreatePayin(ctx, cred, adapter.PayinRequest{
			OrderNo:     "PI_COMP_001",
			MethodCode:  "CARD",
			CountryCode: "US",
			Currency:    "USD",
			MinorUnit:   2,
			Amount:      decimal.RequireFromString("50.00"),
			ReturnURL:   "https://merchant.example.com/return",
			NotifyURL:   "https://gateway.example.com/webhook",
		})
		if err != nil {
			t.Fatalf("compliance: CreatePayin failed: %v", err)
		}
		if piResp.ChannelOrderNo == "" || piResp.Status == "" {
			t.Fatalf("compliance: CreatePayin missing ChannelOrderNo/Status: %+v", piResp)
		}
		qResp, err := a.QueryPayin(ctx, cred, adapter.QueryPayinRequest{
			OrderNo:        "PI_COMP_001",
			ChannelOrderNo: piResp.ChannelOrderNo,
			Currency:       "USD",
		})
		if err != nil || qResp.ChannelOrderNo == "" {
			t.Fatalf("compliance: QueryPayin failed: resp=%+v err=%v", qResp, err)
		}
	}

	if meta.Capabilities.SupportsPayout {
		poResp, err := a.CreatePayout(ctx, cred, adapter.PayoutRequest{
			OrderNo:     "PO_COMP_001",
			MethodCode:  "BANK_TRANSFER",
			CountryCode: "US",
			Currency:    "USD",
			MinorUnit:   2,
			Amount:      decimal.RequireFromString("25.00"),
			Beneficiary: adapter.BeneficiaryInfo{
				AccountType: "BANK_ACCOUNT",
				BankCode:    "CHASE",
				AccountNo:   "123456789012",
				AccountName: "Alice Compliance",
			},
		})
		if err != nil || poResp.ChannelOrderNo == "" {
			t.Fatalf("compliance: CreatePayout failed: resp=%+v err=%v", poResp, err)
		}
		if meta.Capabilities.SupportsPayoutCancel {
			cResp, err := a.CancelPayout(ctx, cred, adapter.CancelPayoutRequest{
				OrderNo:        "PO_COMP_001",
				ChannelOrderNo: poResp.ChannelOrderNo,
				Currency:       "USD",
				Reason:         "compliance check",
			})
			if err != nil || cResp == nil || cResp.Status == "" {
				t.Fatalf("compliance: CancelPayout failed: resp=%+v err=%v", cResp, err)
			}
		}
	}

	if meta.Capabilities.SupportsBalance {
		bal, err := a.QueryBalance(ctx, cred, adapter.BalanceRequest{Currency: "USD"})
		if err != nil || bal.Currency != "USD" {
			t.Fatalf("compliance: QueryBalance failed: bal=%+v err=%v", bal, err)
		}
		expectedTotal := bal.Available.Add(bal.Frozen).Add(bal.Unsettled)
		if !bal.Total.Equal(expectedTotal) {
			t.Fatalf("compliance: balance total conservation violated: total=%s sum=%s", bal.Total, expectedTotal)
		}
	}
}

func newSandboxTestCred(whitelist string) adapter.AccountCredentials {
	cfgBytes, _ := json.Marshal(map[string]any{
		"merchant_id":         "SBX_MID_TEST",
		"api_key":             "sbx_live_secret_api_key_xyz",
		"webhook_secret":      "sbx_live_webhook_secret_abc",
		"enable_magic_amount": true,
		"clock_skew_seconds":  60,
		"initial_balances": map[string]string{
			"USD": "10000.00",
			"BRL": "50000.00",
		},
	})
	return adapter.AccountCredentials{
		ChannelCode:        sandbox.AdapterCode,
		AccountCode:        "SBX_ACC_001",
		MID:                "SBX_MID_TEST",
		Environment:        "sandbox",
		ConfigJSON:         cfgBytes,
		WebhookIPWhitelist: whitelist,
	}
}

// TestSandboxComplianceSuite 使用通用合规套件验证 sandbox_psp 满足所有核心契约。
func TestSandboxComplianceSuite(t *testing.T) {
	sbx := sandbox.New()
	RunAdapterComplianceSuite(t, sbx, newSandboxTestCred(""))
}

// TestSandboxPayinScenariosPreauthAndRefund 验证沙盒代收全场景（魔术金额与显式场景、3DS、少付/超付、
// 跨币种 USD 包装汇率、超时 UNKNOWN 铁律、零密钥泄漏、预授权请款/撤销及退款全生命周期）。
func TestSandboxPayinScenariosPreauthAndRefund(t *testing.T) {
	ctx := context.Background()
	sbx := sandbox.New()
	cred := newSandboxTestCred("")

	// 1. 常规 PIX 扫码 PENDING + 脱敏检查（确保 api_key / webhook_secret / 卡号 / CVV 绝不泄漏）
	pixResp, err := sbx.CreatePayin(ctx, cred, adapter.PayinRequest{
		OrderNo:     "PI_PIX_001",
		MethodCode:  "PIX",
		CountryCode: "BR",
		Currency:    "USD",
		PayCurrency: "BRL",
		Amount:      decimal.RequireFromString("100.00"),
		Card: &adapter.CardInput{
			Number: "4111111111111111",
			CVV:    "789",
		},
	})
	if err != nil {
		t.Fatalf("CreatePayin PIX failed: %v", err)
	}
	if pixResp.Status != adapter.StatusPending || pixResp.Checkout == nil || pixResp.Checkout.Type != adapter.ActionQRCode || pixResp.Checkout.QRCode == "" {
		t.Fatalf("expected PIX QRCode PENDING, got %+v", pixResp)
	}
	if pixResp.FX == nil || pixResp.FX.OriginalCurrency != "BRL" || !pixResp.FX.OriginalAmount.Equal(decimal.RequireFromString("545.00")) {
		t.Fatalf("expected USD->BRL FX 545.00, got %+v", pixResp.FX)
	}
	// 强校验零敏感信息泄漏
	for _, secret := range []string{"sbx_live_secret_api_key_xyz", "sbx_live_webhook_secret_abc", "4111111111111111", `"cvv":"789"`} {
		if strings.Contains(pixResp.Transport.MaskedHeaders, secret) ||
			strings.Contains(pixResp.Transport.MaskedRequest, secret) ||
			strings.Contains(pixResp.Transport.MaskedResponse, secret) {
			t.Fatalf("sensitive value %q leaked in TransportMeta: %+v", secret, pixResp.Transport)
		}
	}

	// 2. VA 虚拟账户收银台指引
	vaResp, err := sbx.CreatePayin(ctx, cred, adapter.PayinRequest{
		OrderNo:    "PI_VA_001",
		MethodCode: "VA",
		Currency:   "IDR",
		Amount:     decimal.RequireFromString("200000"),
	})
	if err != nil || vaResp.Checkout == nil || vaResp.Checkout.Type != adapter.ActionVirtualAccount || vaResp.Checkout.BankTransfer == nil || vaResp.Checkout.BankTransfer.AccountNo == "" {
		t.Fatalf("expected VA BankTransfer checkout, got %+v err=%v", vaResp, err)
	}

	// 3. 魔术金额尾数场景：.01 成功 / .02 3DS / .03 明确失败 / .04 部分收款 / .05 超额收款 / .99 超时 UNKNOWN
	cases := []struct {
		orderNo      string
		amount       string
		wantStatus   adapter.StandardStatus
		wantFinalErr bool
	}{
		{"PI_M_01", "100.01", adapter.StatusSuccess, false},
		{"PI_M_02", "100.02", adapter.StatusRequiresAction, false},
		{"PI_M_03", "100.03", adapter.StatusFinalFail, true},
		{"PI_M_04", "100.04", adapter.StatusPartialSuccess, false},
		{"PI_M_05", "100.05", adapter.StatusOverpaid, false},
		{"PI_M_99", "100.99", adapter.StatusUnknown, false},
	}
	for _, tc := range cases {
		r, err := sbx.CreatePayin(ctx, cred, adapter.PayinRequest{
			OrderNo:    tc.orderNo,
			MethodCode: "CARD",
			Currency:   "USD",
			Amount:     decimal.RequireFromString(tc.amount),
		})
		if err != nil {
			t.Fatalf("magic case %s unexpected err: %v", tc.orderNo, err)
		}
		if r.Status != tc.wantStatus {
			t.Fatalf("magic case %s: want status=%s got=%s", tc.orderNo, tc.wantStatus, r.Status)
		}
		if tc.wantStatus == adapter.StatusUnknown {
			if r.Error == nil || r.Error.IsFinalFail {
				t.Fatalf("TIMEOUT_UNKNOWN must never set IsFinalFail=true: %+v", r.Error)
			}
		}
		if tc.wantFinalErr && (r.Error == nil || !r.Error.IsFinalFail) {
			t.Fatalf("FINAL_FAIL must set IsFinalFail=true: %+v", r.Error)
		}
		if tc.wantStatus == adapter.StatusRequiresAction && (r.Checkout == nil || r.Checkout.Type != adapter.Action3DSChallenge) {
			t.Fatalf("expected 3DS challenge action, got %+v", r.Checkout)
		}
		if tc.wantStatus == adapter.StatusOverpaid && !r.ActualAmount.GreaterThan(r.Amount) {
			t.Fatalf("expected OVERPAID actual > amount, got actual=%s amount=%s", r.ActualAmount, r.Amount)
		}
	}

	// 4. 预授权请款与撤销
	pre1, err := sbx.CreatePayin(ctx, cred, adapter.PayinRequest{
		OrderNo:    "PI_PRE_001",
		MethodCode: "CARD",
		Currency:   "USD",
		Amount:     decimal.RequireFromString("200.00"),
		Preauth:    true,
	})
	if err != nil || pre1.Status != adapter.StatusPending {
		t.Fatalf("preauth create failed: resp=%+v err=%v", pre1, err)
	}
	capResp, err := sbx.CapturePayin(ctx, cred, adapter.CaptureRequest{
		OrderNo:        "PI_PRE_001",
		ChannelOrderNo: pre1.ChannelOrderNo,
		CaptureNo:      "CAP_001",
		Currency:       "USD",
		Amount:         decimal.RequireFromString("150.00"),
	})
	if err != nil || capResp.Status != adapter.StatusSuccess || !capResp.ActualAmount.Equal(decimal.RequireFromString("150.00")) {
		t.Fatalf("CapturePayin failed: resp=%+v err=%v", capResp, err)
	}
	// 已请款订单禁止再撤销
	if _, err := sbx.VoidPayin(ctx, cred, adapter.VoidRequest{OrderNo: "PI_PRE_001"}); err == nil {
		t.Fatal("expected VoidPayin after capture to fail")
	}

	pre2, _ := sbx.CreatePayin(ctx, cred, adapter.PayinRequest{
		OrderNo:    "PI_PRE_002",
		MethodCode: "CARD",
		Currency:   "USD",
		Amount:     decimal.RequireFromString("80.00"),
		Preauth:    true,
	})
	voidResp, err := sbx.VoidPayin(ctx, cred, adapter.VoidRequest{
		OrderNo:        "PI_PRE_002",
		ChannelOrderNo: pre2.ChannelOrderNo,
		Reason:         "customer cancelled",
	})
	if err != nil || voidResp.Status != adapter.StatusFinalFail {
		t.Fatalf("VoidPayin failed: resp=%+v err=%v", voidResp, err)
	}

	// 5. 部分退款 + 退款查单 + 防超额退款
	rf1, err := sbx.CreateRefund(ctx, cred, adapter.RefundRequest{
		RefundNo:       "RF_001",
		OrderNo:        "PI_PRE_001",
		ChannelOrderNo: pre1.ChannelOrderNo,
		Currency:       "USD",
		Amount:         decimal.RequireFromString("100.00"),
		Reason:         "partial refund",
	})
	if err != nil || rf1.Status != adapter.StatusSuccess || rf1.PaymentReference == "" {
		t.Fatalf("CreateRefund failed: resp=%+v err=%v", rf1, err)
	}
	rfQ, err := sbx.QueryRefund(ctx, cred, adapter.QueryRefundRequest{
		RefundNo:        "RF_001",
		ChannelRefundNo: rf1.ChannelRefundNo,
		Currency:        "USD",
	})
	if err != nil || rfQ.Status != adapter.StatusSuccess || !rfQ.RefundAmount.Equal(decimal.RequireFromString("100.00")) {
		t.Fatalf("QueryRefund failed: resp=%+v err=%v", rfQ, err)
	}
	// 剩余可退 50.00，申请退 60.00 必须报错
	if _, err := sbx.CreateRefund(ctx, cred, adapter.RefundRequest{
		RefundNo: "RF_002",
		OrderNo:  "PI_PRE_001",
		Currency: "USD",
		Amount:   decimal.RequireFromString("60.00"),
	}); !errors.Is(err, adapter.ErrInvalidRequest) {
		t.Fatalf("expected over-refund ErrInvalidRequest, got %v", err)
	}
}

// TestSandboxPayoutCancelReceiptAndBalance 验证代付下单、部分成功金额守恒、取消订单（含超时 UNKNOWN 铁律与余额回补）、
// 获取多形态回执单（URL / 真实 PNG Base64 解码 / PDF Base64 / HTML / 结构化）及四维余额实时联动。
func TestSandboxPayoutCancelReceiptAndBalance(t *testing.T) {
	ctx := context.Background()
	sbx := sandbox.New()
	cred := newSandboxTestCred("")

	// 1. 发起 PENDING 代付 -> 验证 Available 扣减 & Frozen 增加 -> 取消订单 -> 验证余额完整回补
	poPending, err := sbx.CreatePayout(ctx, cred, adapter.PayoutRequest{
		OrderNo:     "PO_CANCEL_001",
		MethodCode:  "BANK_TRANSFER",
		CountryCode: "US",
		Currency:    "USD",
		Amount:      decimal.RequireFromString("500.00"),
		Beneficiary: adapter.BeneficiaryInfo{
			AccountType: "BANK_ACCOUNT",
			BankCode:    "BOFA",
			AccountNo:   "4400112233445566",
			AccountName: "Bob Pending",
		},
	})
	if err != nil || poPending.Status != adapter.StatusPending {
		t.Fatalf("CreatePayout pending failed: resp=%+v err=%v", poPending, err)
	}

	balMid, err := sbx.QueryBalance(ctx, cred, adapter.BalanceRequest{Currency: "USD"})
	if err != nil || !balMid.Available.Equal(decimal.RequireFromString("9500.00")) || !balMid.Frozen.Equal(decimal.RequireFromString("500.00")) {
		t.Fatalf("expected available=9500 frozen=500, got %+v err=%v", balMid, err)
	}

	// 待出款订单获取回执应提示未就绪
	notReady, err := sbx.GetPayoutReceipt(ctx, cred, adapter.PayoutReceiptRequest{OrderNo: "PO_CANCEL_001"})
	if err != nil || notReady.Error == nil || notReady.Error.StdCode != "RECEIPT_NOT_READY" {
		t.Fatalf("expected RECEIPT_NOT_READY for pending payout, got resp=%+v err=%v", notReady, err)
	}

	// 取消超时场景：必须返回 Cancelled=false 且 Status=UNKNOWN（严禁误解冻）
	cancelTimeout, err := sbx.CancelPayout(ctx, cred, adapter.CancelPayoutRequest{
		OrderNo:        "PO_CANCEL_001",
		ChannelOrderNo: poPending.ChannelOrderNo,
		Extra:          map[string]any{sandbox.ExtraScenarioKey: sandbox.ScenarioTimeoutUnknown},
	})
	if err != nil || cancelTimeout.Cancelled || cancelTimeout.Status != adapter.StatusUnknown {
		t.Fatalf("expected cancel timeout -> Cancelled=false & UNKNOWN, got resp=%+v err=%v", cancelTimeout, err)
	}

	// 正常取消 PENDING 代付 -> Cancelled=true + FINAL_FAIL + 冻结资金退回可用余额
	cancelOK, err := sbx.CancelPayout(ctx, cred, adapter.CancelPayoutRequest{
		OrderNo:        "PO_CANCEL_001",
		ChannelOrderNo: poPending.ChannelOrderNo,
		Reason:         "merchant requested cancel",
	})
	if err != nil || !cancelOK.Cancelled || cancelOK.Status != adapter.StatusFinalFail {
		t.Fatalf("expected cancel success, got resp=%+v err=%v", cancelOK, err)
	}
	balRestored, _ := sbx.QueryBalance(ctx, cred, adapter.BalanceRequest{Currency: "USD"})
	if !balRestored.Available.Equal(decimal.RequireFromString("10000.00")) || !balRestored.Frozen.IsZero() {
		t.Fatalf("expected balance restored to 10000/0, got %+v", balRestored)
	}

	// 2. 即时成功代付 -> 拒绝取消 + 获取 URL / PNG Base64 / PDF Base64 / HTML / Structured 五种回执形态
	poSuccess, err := sbx.CreatePayout(ctx, cred, adapter.PayoutRequest{
		OrderNo:     "PO_SUCCESS_001",
		MethodCode:  "PIX",
		CountryCode: "BR",
		Currency:    "USD",
		Amount:      decimal.RequireFromString("1000.01"), // .01 魔术尾数 -> SUCCESS
		Purpose:     "Supplier Settlement",
		Beneficiary: adapter.BeneficiaryInfo{
			AccountType:  "EWALLET",
			BankCode:     "PIX",
			IdentifyType: "CPF",
			AccountNo:    "09876543210",
			AccountName:  "Joao Silva",
		},
	})
	if err != nil || poSuccess.Status != adapter.StatusSuccess || poSuccess.BankReferenceNo == "" {
		t.Fatalf("CreatePayout success failed: resp=%+v err=%v", poSuccess, err)
	}

	// 已出款成功订单不可取消
	cancelDenied, err := sbx.CancelPayout(ctx, cred, adapter.CancelPayoutRequest{
		OrderNo:        "PO_SUCCESS_001",
		ChannelOrderNo: poSuccess.ChannelOrderNo,
	})
	if err != nil || cancelDenied.Cancelled || cancelDenied.Status != adapter.StatusSuccess {
		t.Fatalf("expected cancel denied on SUCCESS payout, got resp=%+v err=%v", cancelDenied, err)
	}

	// 2a. URL 链接回执
	rURL, err := sbx.GetPayoutReceipt(ctx, cred, adapter.PayoutReceiptRequest{
		OrderNo:    "PO_SUCCESS_001",
		Format:     "URL",
		ShowFee:    true,
		ShowRemark: true,
	})
	if err != nil || rURL.ReceiptType != adapter.ReceiptTypeURL || rURL.ReceiptURL == "" || rURL.URLExpiresAt == nil {
		t.Fatalf("GetPayoutReceipt URL failed: resp=%+v err=%v", rURL, err)
	}
	if rURL.StructuredData["fee_amount"] == nil || rURL.StructuredData["remark"] != "Supplier Settlement" {
		t.Fatalf("expected fee_amount and remark in StructuredData: %+v", rURL.StructuredData)
	}

	// 2b. PNG 图像 Base64 回执（强校验：Base64 可解码为真实合法 PNG 图片，且日志响应已被截断）
	rImg, err := sbx.GetPayoutReceipt(ctx, cred, adapter.PayoutReceiptRequest{
		OrderNo: "PO_SUCCESS_001",
		Format:  "BASE64",
	})
	if err != nil || rImg.ReceiptType != adapter.ReceiptTypeBase64 || rImg.ContentType != "image/png" || rImg.ContentBase64 == "" {
		t.Fatalf("GetPayoutReceipt BASE64 PNG failed: resp=%+v err=%v", rImg, err)
	}
	pngBytes, err := base64.StdEncoding.DecodeString(rImg.ContentBase64)
	if err != nil {
		t.Fatalf("invalid base64 png: %v", err)
	}
	img, err := png.Decode(bytes.NewReader(pngBytes))
	if err != nil || img.Bounds().Dx() <= 0 || img.Bounds().Dy() <= 0 {
		t.Fatalf("decoded png invalid: img=%v err=%v", img, err)
	}

	// 2c. PDF Base64 回执
	rPDF, err := sbx.GetPayoutReceipt(ctx, cred, adapter.PayoutReceiptRequest{
		OrderNo: "PO_SUCCESS_001",
		Format:  "PDF",
	})
	if err != nil || rPDF.ReceiptType != adapter.ReceiptTypeBase64 || rPDF.ContentType != "application/pdf" {
		t.Fatalf("GetPayoutReceipt PDF failed: resp=%+v err=%v", rPDF, err)
	}
	pdfBytes, err := base64.StdEncoding.DecodeString(rPDF.ContentBase64)
	if err != nil || !bytes.HasPrefix(pdfBytes, []byte("%PDF-1.4")) {
		t.Fatalf("invalid pdf header: err=%v prefix=%q", err, string(pdfBytes[:minInt(len(pdfBytes), 16)]))
	}

	// 2d. HTML 与 STRUCTURED 回执
	rHTML, err := sbx.GetPayoutReceipt(ctx, cred, adapter.PayoutReceiptRequest{OrderNo: "PO_SUCCESS_001", Format: "HTML"})
	if err != nil || rHTML.ReceiptType != adapter.ReceiptTypeHTML || !strings.Contains(rHTML.HTMLContent, "PO_SUCCESS_001") {
		t.Fatalf("GetPayoutReceipt HTML failed: resp=%+v err=%v", rHTML, err)
	}
	rStruct, err := sbx.GetPayoutReceipt(ctx, cred, adapter.PayoutReceiptRequest{OrderNo: "PO_SUCCESS_001", Format: "STRUCTURED"})
	if err != nil || rStruct.ReceiptType != adapter.ReceiptTypeStructured || rStruct.StructuredData["bank_reference_no"] == "" {
		t.Fatalf("GetPayoutReceipt STRUCTURED failed: resp=%+v err=%v", rStruct, err)
	}

	// 3. 部分成功代付：强校验 SuccessAmount + FailedAmount == Amount
	poPartial, err := sbx.CreatePayout(ctx, cred, adapter.PayoutRequest{
		OrderNo:  "PO_PARTIAL_001",
		Currency: "USD",
		Amount:   decimal.RequireFromString("100.04"), // .04 -> PARTIAL_SUCCESS
	})
	if err != nil || poPartial.Status != adapter.StatusPartialSuccess {
		t.Fatalf("CreatePayout partial failed: resp=%+v err=%v", poPartial, err)
	}
	if !poPartial.SuccessAmount.Add(poPartial.FailedAmount).Equal(poPartial.Amount) {
		t.Fatalf("partial payout conservation failed: success=%s failed=%s total=%s",
			poPartial.SuccessAmount, poPartial.FailedAmount, poPartial.Amount)
	}

	// 4. 对账单与实时汇率扩展接口验证
	bill, err := sbx.DownloadBill(ctx, cred, adapter.BillRequest{BizType: adapter.BizPayout, Currency: "USD"})
	if err != nil || len(bill.Items) < 3 || bill.FileURL == "" {
		t.Fatalf("DownloadBill failed: bill=%+v err=%v", bill, err)
	}
	quote, err := sbx.QueryExchangeRate(ctx, cred, adapter.QuoteRequest{
		SourceCurrency: "USD",
		TargetCurrency: "BRL",
		BizType:        adapter.BizPayin,
	})
	if err != nil || !quote.ExchangeRate.Equal(decimal.RequireFromString("5.4500")) {
		t.Fatalf("QueryExchangeRate failed: quote=%+v err=%v", quote, err)
	}
}

// TestSandboxCallbackSecurityAndStateSync 验证沙盒 Webhook 回调的 IP 白名单、防重放时间窗、
// HMAC-SHA256 验签、未知扩展字段兼容性以及回调驱动内存状态机同步。
func TestSandboxCallbackSecurityAndStateSync(t *testing.T) {
	ctx := context.Background()
	sbx := sandbox.New()
	cred := newSandboxTestCred("10.88.0.0/16")

	// 先创建一笔 PENDING 代付单，待回调驱动转为 SUCCESS
	po, err := sbx.CreatePayout(ctx, cred, adapter.PayoutRequest{
		OrderNo:  "PO_CB_001",
		Currency: "USD",
		Amount:   decimal.RequireFromString("300.00"),
	})
	if err != nil || po.Status != adapter.StatusPending {
		t.Fatalf("CreatePayout failed: resp=%+v err=%v", po, err)
	}

	now := time.Now().UTC()
	payload := map[string]any{
		"biz_type":          int8(adapter.BizPayout),
		"event_type":        "payout.succeeded",
		"order_no":          "PO_CB_001",
		"channel_order_no":  po.ChannelOrderNo,
		"status":            "SUCCESS",
		"amount":            "300.00",
		"success_amount":    "300.00",
		"fee_amount":        "1.00",
		"currency":          "USD",
		"bank_reference_no": "UTR_CB_998877",
		"paid_at":           now.Format(time.RFC3339),
		"upstream_new_ext":  "should_not_break_signature",
	}
	headers, body, err := sandbox.BuildSignedCallback("sbx_live_webhook_secret_abc", payload, now)
	if err != nil {
		t.Fatalf("BuildSignedCallback failed: %v", err)
	}

	// 1. 非白名单 IP -> VerifyIPRejected
	ipRes, ipErr := sbx.ParseCallback(ctx, cred, adapter.CallbackRequest{
		SourceIP: "203.0.113.99",
		Headers:  headers,
		RawBody:  body,
	})
	if !errors.Is(ipErr, adapter.ErrWebhookIPDenied) || ipRes.VerifyStatus != adapter.VerifyIPRejected {
		t.Fatalf("expected IP rejected, got res=%+v err=%v", ipRes, ipErr)
	}

	// 2. 时间戳过期 -> VerifyReplayRejected
	oldHeaders, oldBody, _ := sandbox.BuildSignedCallback("sbx_live_webhook_secret_abc", payload, now.Add(-10*time.Minute))
	repRes, repErr := sbx.ParseCallback(ctx, cred, adapter.CallbackRequest{
		SourceIP: "10.88.1.5",
		Headers:  oldHeaders,
		RawBody:  oldBody,
	})
	if !errors.Is(repErr, adapter.ErrWebhookReplay) || repRes.VerifyStatus != adapter.VerifyReplayRejected {
		t.Fatalf("expected replay rejected, got res=%+v err=%v", repRes, repErr)
	}

	// 3. 签名篡改 -> VerifySignFailed
	badHeaders := headers.Clone()
	badHeaders.Set(sandbox.HeaderSignature, "deadbeef")
	sigRes, sigErr := sbx.ParseCallback(ctx, cred, adapter.CallbackRequest{
		SourceIP: "10.88.1.5",
		Headers:  badHeaders,
		RawBody:  body,
	})
	if !errors.Is(sigErr, adapter.ErrWebhookSignInvalid) || sigRes.VerifyStatus != adapter.VerifySignFailed {
		t.Fatalf("expected sign invalid, got res=%+v err=%v", sigRes, sigErr)
	}

	// 4. 全部校验通过 -> VerifyPassed 且沙盒内该订单状态与冻结余额同步更新
	okRes, okErr := sbx.ParseCallback(ctx, cred, adapter.CallbackRequest{
		SourceIP: "10.88.1.5:43210",
		Headers:  headers,
		RawBody:  body,
	})
	if okErr != nil || okRes.VerifyStatus != adapter.VerifyPassed || okRes.Status != adapter.StatusSuccess || okRes.AckBody != "SUCCESS" {
		t.Fatalf("expected callback pass, got res=%+v err=%v", okRes, okErr)
	}

	qPo, err := sbx.QueryPayout(ctx, cred, adapter.QueryPayoutRequest{OrderNo: "PO_CB_001"})
	if err != nil || qPo.Status != adapter.StatusSuccess || qPo.BankReferenceNo != "UTR_CB_998877" {
		t.Fatalf("expected callback to sync payout state, got %+v err=%v", qPo, err)
	}
	bal, _ := sbx.QueryBalance(ctx, cred, adapter.BalanceRequest{Currency: "USD"})
	if !bal.Frozen.IsZero() || !bal.Available.Equal(decimal.RequireFromString("9700.00")) {
		t.Fatalf("expected frozen cleared & available=9700 after payout callback, got %+v", bal)
	}
}

// TestConfigSchemaValidationSplitAndAEADRoundTrip 验证通道自声明 ConfigSchema 的必填校验、
// 非法键过滤、敏感/非敏感自动拆分、VersionedAEAD 加密存储闭环以及 AccountCredentials 便捷读取方法。
func TestConfigSchemaValidationSplitAndAEADRoundTrip(t *testing.T) {
	sbx := sandbox.New()
	meta := sbx.Metadata()
	if len(meta.ConfigSchema) == 0 || len(meta.TradeWays) == 0 {
		t.Fatalf("expected sandbox_psp to declare ConfigSchema and TradeWays, got %+v", meta)
	}

	// 1. 缺少必填敏感字段（api_key / webhook_secret）必须报错
	if _, _, err := adapter.ValidateAndSplitConfig(meta.ConfigSchema, map[string]any{
		"merchant_id": "M001",
	}); !errors.Is(err, adapter.ErrInvalidCredentials) {
		t.Fatalf("expected ErrInvalidCredentials for missing required config, got %v", err)
	}

	// 2. 完整输入（含未声明的未知键）-> 自动过滤未知键、按 Secret 拆分为密文配置与普通扩展配置
	secretJSON, extraJSON, err := adapter.ValidateAndSplitConfig(meta.ConfigSchema, map[string]any{
		"api_key":             "sk_live_001",
		"webhook_secret":      "whsec_live_001",
		"enable_magic_amount": false,
		"clock_skew_seconds":  "120",
		"initial_balances":    `{"USD":"8888.00"}`,
		"unknown_junk_key":    "should_be_dropped",
	})
	if err != nil {
		t.Fatalf("ValidateAndSplitConfig failed: %v", err)
	}
	if !strings.Contains(string(secretJSON), "sk_live_001") || strings.Contains(string(extraJSON), "sk_live_001") {
		t.Fatalf("secret key misplaced: secret=%s extra=%s", secretJSON, extraJSON)
	}
	if strings.Contains(string(secretJSON), "unknown_junk_key") || strings.Contains(string(extraJSON), "unknown_junk_key") {
		t.Fatalf("unknown key should be filtered out: secret=%s extra=%s", secretJSON, extraJSON)
	}

	// 3. 模拟加密落库 credentials_ciphertext 与解密加载到 AccountCredentials
	aead, err := crypto.NewVersionedAEAD("v1", map[string][]byte{
		"v1": []byte("0123456789abcdef0123456789abcdef"),
	})
	if err != nil {
		t.Fatalf("NewVersionedAEAD failed: %v", err)
	}
	cipherText, err := aead.Encrypt(secretJSON)
	if err != nil {
		t.Fatalf("Encrypt failed: %v", err)
	}
	plainSecret, err := aead.Decrypt(cipherText)
	if err != nil {
		t.Fatalf("Decrypt failed: %v", err)
	}
	extraMap, err := adapter.DecodeJSONMap(extraJSON)
	if err != nil {
		t.Fatalf("DecodeJSONMap extraJSON failed: %v", err)
	}

	cred := adapter.AccountCredentials{
		ChannelCode: "MY_CUSTOM_SBX",
		AccountCode: "MY_CUSTOM_SBX_ACC01",
		ConfigJSON:  plainSecret,
		ExtraConfig: extraMap,
	}
	if cred.GetConfig("api_key") != "sk_live_001" || cred.GetConfig("webhook_secret") != "whsec_live_001" {
		t.Fatalf("GetConfig failed: api_key=%q webhook_secret=%q", cred.GetConfig("api_key"), cred.GetConfig("webhook_secret"))
	}
	if cred.GetConfigBool("enable_magic_amount", true) != false || cred.GetConfigInt64("clock_skew_seconds", 0) != 120 {
		t.Fatalf("typed config getters failed: magic=%v skew=%d",
			cred.GetConfigBool("enable_magic_amount", true), cred.GetConfigInt64("clock_skew_seconds", 0))
	}

	parsedCfg, err := sandbox.ParseConfig(cred)
	if err != nil || parsedCfg.APIKey != "sk_live_001" || parsedCfg.MagicAmountEnabled() != false || parsedCfg.InitialBalances["USD"] != "8888.00" {
		t.Fatalf("ParseConfig from split cred failed: cfg=%+v err=%v", parsedCfg, err)
	}
}

// TestDispatcherAutoLoadConfigH5ClaimAndConfirmCallback 验证调用方仅传入自定义通道编码时，
// Dispatcher 自动加载配置、校验启停状态（停用通道禁发新单但允许查单与回调）、支持 H5 领取链接代付与商户二次确认回调。
func TestDispatcherAutoLoadConfigH5ClaimAndConfirmCallback(t *testing.T) {
	ctx := context.Background()
	reg := adapter.NewRegistry()
	sbx := sandbox.New()
	if err := reg.Register(sbx); err != nil {
		t.Fatalf("Register sandbox: %v", err)
	}
	if err := reg.Register(mock.New()); err != nil {
		t.Fatalf("Register mock: %v", err)
	}

	loader := adapter.NewStaticCredentialLoader()
	activeCred := newSandboxTestCred("10.99.0.0/16")
	activeCred.ChannelCode = "MY_US_SBX"
	activeCred.AccountCode = "MY_US_SBX_MID01"
	activeCred.CallbackURL = "https://cb.tradego.local/v1/webhook/tok_us_01"
	activeCred.ReturnURL = "https://pay.tradego.local/return"

	loader.Put("MY_US_SBX_MID01", adapter.StaticAccountEntry{
		Enabled:     true,
		AdapterCode: sandbox.AdapterCode,
		Credentials: activeCred,
	})
	loader.Put("MY_US_SBX_DISABLED", adapter.StaticAccountEntry{
		Enabled:     false,
		AdapterCode: sandbox.AdapterCode,
		Credentials: activeCred,
	})

	dispatcher := adapter.NewDispatcher(reg, loader)

	// 1. 仅传自定义编码 "MY_US_SBX_MID01" 发起 H5 领取型代付 -> 自动加载配置并返回 ClaimURL/ClaimToken/Unclaimed/Cancelable
	poResp, err := dispatcher.CreatePayout(ctx, "MY_US_SBX_MID01", adapter.PayoutRequest{
		OrderNo:    "PO_H5_001",
		MethodCode: "H5_CLAIM",
		Currency:   "USD",
		Amount:     decimal.RequireFromString("120.00"),
		Beneficiary: adapter.BeneficiaryInfo{
			AccountName: "Charlie Claim",
			AccountNo:   "charlie@example.com",
		},
	})
	if err != nil {
		t.Fatalf("Dispatcher.CreatePayout failed: %v", err)
	}
	if poResp.Status != adapter.StatusPending || poResp.ClaimURL == "" || poResp.ClaimToken == "" || !poResp.Unclaimed || !poResp.Cancelable {
		t.Fatalf("expected H5_CLAIM payout with ClaimURL/ClaimToken/Unclaimed/Cancelable, got %+v", poResp)
	}

	// 2. 模拟 PayPlus 风格“商户二次确认回调（PAYOUT.ORDER.CREATE_CONFIRM）”：仅传自定义编码自动加载白名单与密钥
	now := time.Now().UTC()
	confirmPayload := map[string]any{
		"biz_type":         int8(adapter.BizPayout),
		"event_type":       "PAYOUT.ORDER.CREATE_CONFIRM",
		"order_no":         "PO_H5_001",
		"channel_order_no": poResp.ChannelOrderNo,
		"claim_token":      poResp.ClaimToken,
		"amount":           "120.00",
		"currency":         "USD",
	}
	cbHeaders, cbBody, err := sandbox.BuildSignedCallback("sbx_live_webhook_secret_abc", confirmPayload, now)
	if err != nil {
		t.Fatalf("BuildSignedCallback failed: %v", err)
	}
	confirmRes, err := dispatcher.ParseCallback(ctx, "MY_US_SBX_MID01", adapter.CallbackRequest{
		SourceIP: "10.99.1.10",
		Headers:  cbHeaders,
		RawBody:  cbBody,
	})
	if err != nil || !confirmRes.IsConfirm || confirmRes.ClaimToken != poResp.ClaimToken || confirmRes.AckBody != "SUCCESS" {
		t.Fatalf("expected IsConfirm=true callback, got res=%+v err=%v", confirmRes, err)
	}
	// 二次确认回调不应提前把 PENDING 订单变更为终态
	qPo, err := dispatcher.QueryPayout(ctx, "MY_US_SBX_MID01", adapter.QueryPayoutRequest{OrderNo: "PO_H5_001"})
	if err != nil || qPo.Status != adapter.StatusPending || !qPo.Unclaimed {
		t.Fatalf("expected order to remain PENDING/Unclaimed after confirm callback, got %+v err=%v", qPo, err)
	}

	// 3. 已停用自定义通道：禁止发起新代收/代付（ErrChannelDisabled），但仍允许查单与回调履约
	if _, err := dispatcher.CreatePayin(ctx, "MY_US_SBX_DISABLED", adapter.PayinRequest{
		OrderNo:  "PI_BLOCKED",
		Currency: "USD",
		Amount:   decimal.RequireFromString("10.00"),
	}); !errors.Is(err, adapter.ErrChannelDisabled) {
		t.Fatalf("expected ErrChannelDisabled for disabled channel CreatePayin, got %v", err)
	}
	if _, err := dispatcher.CreatePayout(ctx, "MY_US_SBX_DISABLED", adapter.PayoutRequest{
		OrderNo:  "PO_BLOCKED",
		Currency: "USD",
		Amount:   decimal.RequireFromString("10.00"),
	}); !errors.Is(err, adapter.ErrChannelDisabled) {
		t.Fatalf("expected ErrChannelDisabled for disabled channel CreatePayout, got %v", err)
	}
	// 停用通道仍可正常查单和验签回调
	if qDisabled, err := dispatcher.QueryPayout(ctx, "MY_US_SBX_DISABLED", adapter.QueryPayoutRequest{OrderNo: "PO_H5_001"}); err != nil || qDisabled.ChannelOrderNo == "" {
		t.Fatalf("expected disabled channel QueryPayout to succeed, got %+v err=%v", qDisabled, err)
	}
	if _, err := dispatcher.ParseCallback(ctx, "MY_US_SBX_DISABLED", adapter.CallbackRequest{
		SourceIP: "10.99.1.10",
		Headers:  cbHeaders,
		RawBody:  cbBody,
	}); err != nil {
		t.Fatalf("expected disabled channel ParseCallback to succeed, got %v", err)
	}
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
