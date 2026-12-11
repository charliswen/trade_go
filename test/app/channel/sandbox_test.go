package channel_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/rest/pathvar"
	"github.com/zeromicro/go-zero/rest/router"

	"trade_go/app/channel/adapter"
	"trade_go/app/channel/adapter/impls"
	"trade_go/app/channel/adapter/impls/sandbox"
)

func newSandboxTestCred(whitelist string) adapter.AccountCredentials {
	return adapter.AccountCredentials{
		ChannelCode:        sandbox.AdapterCode,
		AccountCode:        "SBX_DEFAULT",
		CheckoutDomain:     "https://checkout.sandbox.local",
		WebhookIPWhitelist: whitelist,
	}
}

// TestSandboxZeroConfigAndNoMagicAmounts 验证沙盒通道零配置即可使用且不存在魔术金额陷阱：
// 无论尾数为 .01 / .02 / .03 / .05 还是整数金额，代收与代付拉单均如实返回 PENDING。
func TestSandboxZeroConfigAndNoMagicAmounts(t *testing.T) {
	ctx := context.Background()
	sbx := sandbox.New()

	meta := sbx.Metadata()
	if meta.Code != sandbox.AdapterCode || len(meta.ConfigSchema) != 0 {
		t.Fatalf("expected zero-config sandbox metadata, got code=%q schemaLen=%d", meta.Code, len(meta.ConfigSchema))
	}
	if !meta.Capabilities.SupportsPayin || !meta.Capabilities.SupportsPayout || !meta.Capabilities.SupportsPartialPayout {
		t.Fatalf("unexpected sandbox capabilities: %+v", meta.Capabilities)
	}

	// 空凭据且未配置域名时直接返回相对路径（不含硬编码假域名），且任意金额尾数均返回 PENDING
	var emptyCred adapter.AccountCredentials
	for _, amt := range []string{"100.00", "100.01", "100.02", "100.03", "100.05"} {
		ord := "PI_AMT_" + strings.ReplaceAll(amt, ".", "_")
		pi, err := sbx.CreatePayin(ctx, emptyCred, adapter.PayinRequest{
			OrderNo:  ord,
			Currency: "USD",
			Amount:   decimal.RequireFromString(amt),
		})
		if err != nil || pi.Status != adapter.StatusPending || pi.Checkout == nil || pi.Checkout.RedirectURL != "/sandbox/payin/"+ord {
			t.Fatalf("CreatePayin(%s) expected PENDING + relative checkout path, got resp=%+v err=%v", amt, pi, err)
		}

		po, err := sbx.CreatePayout(ctx, emptyCred, adapter.PayoutRequest{
			OrderNo:  "PO_AMT_" + strings.ReplaceAll(amt, ".", "_"),
			Currency: "USD",
			Amount:   decimal.RequireFromString(amt),
		})
		if err != nil || po.Status != adapter.StatusPending || !po.Cancelable {
			t.Fatalf("CreatePayout(%s) expected PENDING + Cancelable, got resp=%+v err=%v", amt, po, err)
		}
	}
}

// TestSandboxPayinCheckoutAndManualCallbacks 验证代收收银台按钮模拟成功/失败回调，
// 以及代付后台手动模拟成功、部分成功（含资金守恒校验）、失败、未知状态 UNKNOWN、取消与回执单。
func TestSandboxPayinCheckoutAndManualCallbacks(t *testing.T) {
	ctx := context.Background()
	sbx := sandbox.New()
	cred := newSandboxTestCred("10.88.0.0/16")

	// 1. 代收拉单使用通道配置的 CheckoutDomain 生成沙盒收银台链接
	pi, err := sbx.CreatePayin(ctx, cred, adapter.PayinRequest{
		OrderNo:  "PI_SBX_001",
		Currency: "BRL",
		Amount:   decimal.RequireFromString("250.00"),
	})
	if err != nil || pi.Checkout.RedirectURL != "https://checkout.sandbox.local/sandbox/payin/PI_SBX_001" {
		t.Fatalf("unexpected payin checkout URL: resp=%+v err=%v", pi, err)
	}

	// 2. 收银台按钮模拟代收成功回调 + 白名单校验
	okBody, _ := json.Marshal(sandbox.CallbackPayload{
		BizType:  adapter.BizPayin,
		OrderNo:  "PI_SBX_001",
		Status:   "SUCCESS",
		Currency: "BRL",
		Amount:   "250.00",
	})
	if _, err := sbx.ParseCallback(ctx, cred, adapter.CallbackRequest{
		BizType:  adapter.BizPayin,
		SourceIP: "192.0.2.1",
		RawBody:  okBody,
	}); !errors.Is(err, adapter.ErrWebhookIPDenied) {
		t.Fatalf("expected ErrWebhookIPDenied for unlisted IP, got %v", err)
	}

	cbPayin, err := sbx.ParseCallback(ctx, cred, adapter.CallbackRequest{
		BizType:  adapter.BizPayin,
		SourceIP: "10.88.1.5",
		RawBody:  okBody,
	})
	if err != nil || cbPayin.Status != adapter.StatusSuccess || !cbPayin.SuccessAmount.Equal(decimal.RequireFromString("250.00")) || cbPayin.AckBody != "SUCCESS" {
		t.Fatalf("unexpected payin success callback: cb=%+v err=%v", cbPayin, err)
	}

	// 3. 代付后台手动模拟「部分成功」回调：自动补齐 failed_amount = amount - success_amount
	partialBody, _ := json.Marshal(sandbox.CallbackPayload{
		BizType:         adapter.BizPayout,
		OrderNo:         "PO_SBX_001",
		Status:          "PARTIAL_SUCCESS",
		Currency:        "BRL",
		Amount:          "1000.00",
		SuccessAmount:   "600.00",
		BankReferenceNo: "UTR_SBX_001",
	})
	cbPartial, err := sbx.ParseCallback(ctx, cred, adapter.CallbackRequest{
		BizType:  adapter.BizPayout,
		SourceIP: "10.88.1.5",
		RawBody:  partialBody,
	})
	if err != nil || cbPartial.Status != adapter.StatusPartialSuccess ||
		!cbPartial.SuccessAmount.Equal(decimal.RequireFromString("600.00")) ||
		!cbPartial.FailedAmount.Equal(decimal.RequireFromString("400.00")) {
		t.Fatalf("unexpected partial payout callback: cb=%+v err=%v", cbPartial, err)
	}

	// 部分成功金额不守恒（600 + 300 != 1000）必须被严格拦截
	badPartial, _ := json.Marshal(sandbox.CallbackPayload{
		BizType:       adapter.BizPayout,
		OrderNo:       "PO_SBX_002",
		Status:        "PARTIAL_SUCCESS",
		Currency:      "BRL",
		Amount:        "1000.00",
		SuccessAmount: "600.00",
		FailedAmount:  "300.00",
	})
	if _, err := sbx.ParseCallback(ctx, cred, adapter.CallbackRequest{
		BizType:  adapter.BizPayout,
		SourceIP: "10.88.1.5",
		RawBody:  badPartial,
	}); !errors.Is(err, adapter.ErrInvalidRequest) {
		t.Fatalf("expected ErrInvalidRequest on partial payout conservation mismatch, got %v", err)
	}

	// 未映射状态一律归一为 StatusUnknown（资金安全铁律）
	unknownBody, _ := json.Marshal(sandbox.CallbackPayload{
		BizType:  adapter.BizPayout,
		OrderNo:  "PO_SBX_003",
		Status:   "WEIRD_STATUS",
		Currency: "BRL",
		Amount:   "100.00",
	})
	cbUnknown, err := sbx.ParseCallback(ctx, cred, adapter.CallbackRequest{
		BizType:  adapter.BizPayout,
		SourceIP: "10.88.1.5",
		RawBody:  unknownBody,
	})
	if err != nil || cbUnknown.Status != adapter.StatusUnknown {
		t.Fatalf("expected StatusUnknown for unmapped status, got cb=%+v err=%v", cbUnknown, err)
	}

	// 4. 取消代付、回执单（URL / STRUCTURED）与余额查询
	cancelResp, err := sbx.CancelPayout(ctx, cred, adapter.CancelPayoutRequest{OrderNo: "PO_SBX_004", Reason: "manual cancel"})
	if err != nil || !cancelResp.Cancelled || cancelResp.Status != adapter.StatusFinalFail {
		t.Fatalf("CancelPayout failed: resp=%+v err=%v", cancelResp, err)
	}

	rcptURL, err := sbx.GetPayoutReceipt(ctx, cred, adapter.PayoutReceiptRequest{OrderNo: "PO_SBX_001", Currency: "BRL"})
	if err != nil || rcptURL.ReceiptType != adapter.ReceiptTypeURL || !strings.Contains(rcptURL.ReceiptURL, "/sandbox/receipt/PO_SBX_001") {
		t.Fatalf("GetPayoutReceipt URL failed: resp=%+v err=%v", rcptURL, err)
	}
	rcptStruct, err := sbx.GetPayoutReceipt(ctx, cred, adapter.PayoutReceiptRequest{OrderNo: "PO_SBX_001", Currency: "BRL", Format: "STRUCTURED"})
	if err != nil || rcptStruct.ReceiptType != adapter.ReceiptTypeStructured || rcptStruct.StructuredData["environment"] != "SANDBOX" {
		t.Fatalf("GetPayoutReceipt STRUCTURED failed: resp=%+v err=%v", rcptStruct, err)
	}

	bal, err := sbx.QueryBalance(ctx, cred, adapter.BalanceRequest{Currency: "BRL"})
	if err != nil || bal.Currency != "BRL" || !bal.Available.IsPositive() {
		t.Fatalf("QueryBalance failed: bal=%+v err=%v", bal, err)
	}
}

// TestDispatcherAutoLoadAndDisabledGuard 验证 Dispatcher 仅凭自定义账号编码自动加载配置，
// 停用账号拦截新下单但放行查单与回调履约。
func TestDispatcherAutoLoadAndDisabledGuard(t *testing.T) {
	ctx := context.Background()
	reg := adapter.NewRegistry()
	if err := reg.Register(sandbox.New()); err != nil {
		t.Fatalf("Register sandbox: %v", err)
	}

	loader := adapter.NewStaticCredentialLoader()
	cred := newSandboxTestCred("")
	loader.Put("SBX_ACTIVE", adapter.StaticAccountEntry{
		Enabled:     true,
		AdapterCode: sandbox.AdapterCode,
		Credentials: cred,
	})
	loader.Put("SBX_DISABLED", adapter.StaticAccountEntry{
		Enabled:     false,
		AdapterCode: sandbox.AdapterCode,
		Credentials: cred,
	})

	dispatcher := adapter.NewDispatcher(reg, loader)

	po, err := dispatcher.CreatePayout(ctx, "SBX_ACTIVE", adapter.PayoutRequest{
		OrderNo:  "PO_DISP_001",
		Currency: "USD",
		Amount:   decimal.RequireFromString("120.00"),
	})
	if err != nil || po.Status != adapter.StatusPending {
		t.Fatalf("Dispatcher.CreatePayout failed: resp=%+v err=%v", po, err)
	}

	// 停用账号禁止发起新单
	if _, err := dispatcher.CreatePayin(ctx, "SBX_DISABLED", adapter.PayinRequest{
		OrderNo:  "PI_BLOCKED",
		Currency: "USD",
		Amount:   decimal.RequireFromString("50.00"),
	}); !errors.Is(err, adapter.ErrChannelDisabled) {
		t.Fatalf("expected ErrChannelDisabled on disabled account, got %v", err)
	}

	// 停用账号仍放行查单与历史订单回调履约
	if q, err := dispatcher.QueryPayout(ctx, "SBX_DISABLED", adapter.QueryPayoutRequest{OrderNo: "PO_DISP_001"}); err != nil || q.ChannelOrderNo == "" {
		t.Fatalf("expected QueryPayout allowed on disabled account, got resp=%+v err=%v", q, err)
	}

	// 框架层统一回调白名单 + 防猜测 Token 校验：配置后非白名单 IP 或错误 Token 均在进入适配器前即被拦截
	wlCred := newSandboxTestCred("10.77.0.0/16")
	wlCred.CallbackToken = "tok_secret_99"
	loader.Put("SBX_WL", adapter.StaticAccountEntry{
		Enabled:     true,
		AdapterCode: sandbox.AdapterCode,
		Credentials: wlCred,
	})
	cbBody, _ := json.Marshal(sandbox.CallbackPayload{
		BizType: adapter.BizPayin, OrderNo: "PI_WL_1", Status: adapter.StatusSuccess, Currency: "USD", Amount: "10.00",
	})
	if tokRes, tokErr := dispatcher.ParseCallback(ctx, "SBX_WL", adapter.CallbackRequest{
		BizType: adapter.BizPayin, SourceIP: "10.77.2.3", CallbackToken: "wrong_tok", RawBody: cbBody,
	}); !errors.Is(tokErr, adapter.ErrWebhookSignInvalid) || tokRes == nil || tokRes.VerifyStatus != adapter.VerifySignFailed {
		t.Fatalf("expected Dispatcher to reject wrong callback token, got res=%+v err=%v", tokRes, tokErr)
	}
	if emptyTokRes, emptyTokErr := dispatcher.ParseCallback(ctx, "SBX_WL", adapter.CallbackRequest{
		BizType: adapter.BizPayin, SourceIP: "10.77.2.3", CallbackToken: "", RawBody: cbBody,
	}); !errors.Is(emptyTokErr, adapter.ErrWebhookSignInvalid) || emptyTokRes == nil || emptyTokRes.VerifyStatus != adapter.VerifySignFailed {
		t.Fatalf("expected Dispatcher to fail-closed on empty callback token when configured, got res=%+v err=%v", emptyTokRes, emptyTokErr)
	}
	deniedRes, deniedErr := dispatcher.ParseCallback(ctx, "SBX_WL", adapter.CallbackRequest{
		BizType: adapter.BizPayin, SourceIP: "198.51.100.1", CallbackToken: "tok_secret_99", RawBody: cbBody,
	})
	if !errors.Is(deniedErr, adapter.ErrWebhookIPDenied) || deniedRes == nil || deniedRes.VerifyStatus != adapter.VerifyIPRejected {
		t.Fatalf("expected Dispatcher to reject unlisted IP with VerifyIPRejected, got res=%+v err=%v", deniedRes, deniedErr)
	}
	okRes, okErr := dispatcher.ParseCallback(ctx, "SBX_WL", adapter.CallbackRequest{
		BizType: adapter.BizPayin, SourceIP: "10.77.2.3", CallbackToken: "tok_secret_99", RawBody: cbBody,
	})
	if okErr != nil || okRes.Status != adapter.StatusSuccess {
		t.Fatalf("expected whitelisted IP and valid token to pass Dispatcher.ParseCallback, got res=%+v err=%v", okRes, okErr)
	}
}

// TestDispatcherTokenOnlyCallbackAndWebhookRouting 验证统一匿名回调入口 /webhook/{token} 的完整行为：
// 1. 经 CachedCredentialLoader 包装后，仅凭 callback_token（不传通道编码与 biz_type）即可反查唯一通道并自动识别业务方向；
// 2. 未知 Token 返回 ErrOrderNotFound；非白名单 IP 返回 ErrWebhookIPDenied 且回调日志仍能记录归属 ChannelCode 并对明文 PAN 脱敏；
// 3. go-zero patrouter 同时注册 /webhook/:token、/webhook/channel/:biz/:channel/:token 与 /webhook/im/:platform/:bot_code 无冲突。
func TestDispatcherTokenOnlyCallbackAndWebhookRouting(t *testing.T) {
	ctx := context.Background()
	reg := impls.MustNewRegistry()
	loader := adapter.NewStaticCredentialLoader()

	cred := newSandboxTestCred("10.88.0.0/16")
	cred.ChannelCode = "CH_TOKEN_ONLY"
	cred.AccountCode = "ACC_TOKEN_ONLY"
	cred.CallbackToken = "tok_rand_a1b2c3d4"
	loader.Put("CH_TOKEN_ONLY", adapter.StaticAccountEntry{
		Enabled:     true,
		AdapterCode: sandbox.AdapterCode,
		Credentials: cred,
	})

	cached := adapter.NewCachedCredentialLoader(loader, time.Minute)
	dispatcher := adapter.NewDispatcher(reg, cached)

	// 1. 仅凭 Token 反查并自动识别代付业务方向，同时校验报文中的明文卡号在 MaskedRawPayload 中已脱敏
	payoutBody := []byte(`{"biz_type":2,"order_no":"PO_TOK_01","status":"SUCCESS","currency":"USD","amount":"88.00","raw_message":"card 4111111111111111 paid"}`)
	res, err := dispatcher.ParseCallback(ctx, "", adapter.CallbackRequest{
		BizType:       0,
		SourceIP:      "10.88.1.9",
		CallbackToken: "tok_rand_a1b2c3d4",
		RawBody:       payoutBody,
	})
	if err != nil {
		t.Fatalf("token-only ParseCallback failed: %v", err)
	}
	if res.ChannelCode != "CH_TOKEN_ONLY" || res.AccountCode != "ACC_TOKEN_ONLY" || res.BizType != adapter.BizPayout || res.Status != adapter.StatusSuccess {
		t.Fatalf("unexpected token-only result: %+v", res)
	}
	if strings.Contains(res.MaskedRawPayload, "4111111111111111") || !strings.Contains(res.MaskedRawPayload, "411111******1111") {
		t.Fatalf("expected sandbox MaskedRawPayload to redact plaintext PAN, got %s", res.MaskedRawPayload)
	}

	// 2. 未知 Token 必须返回 ErrOrderNotFound
	if _, err := dispatcher.ParseCallback(ctx, "", adapter.CallbackRequest{
		SourceIP:      "10.88.1.9",
		CallbackToken: "tok_nonexistent",
		RawBody:       payoutBody,
	}); !errors.Is(err, adapter.ErrOrderNotFound) {
		t.Fatalf("expected ErrOrderNotFound for unknown token, got %v", err)
	}

	// 3. 命中 Token 但 IP 非白名单时必须拦截且仍填充 ChannelCode 以便落审计日志
	ipRes, ipErr := dispatcher.ParseCallback(ctx, "", adapter.CallbackRequest{
		SourceIP:      "203.0.113.99",
		CallbackToken: "tok_rand_a1b2c3d4",
		RawBody:       payoutBody,
	})
	if !errors.Is(ipErr, adapter.ErrWebhookIPDenied) || ipRes == nil || ipRes.ChannelCode != "CH_TOKEN_ONLY" {
		t.Fatalf("expected ErrWebhookIPDenied with ChannelCode populated, got res=%+v err=%v", ipRes, ipErr)
	}

	// 4. 校验 go-zero 路由器同时承载统一 /webhook/:token、旧版 /webhook/channel/:biz/:channel/:token 与 IM 回调路由无冲突
	rt := router.NewRouter()
	var hitRoute, hitToken string
	if err := rt.Handle(http.MethodPost, "/webhook/:token", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hitRoute = "unified"
		hitToken = pathvar.Vars(r)["token"]
		w.WriteHeader(http.StatusOK)
	})); err != nil {
		t.Fatalf("register /webhook/:token failed: %v", err)
	}
	if err := rt.Handle(http.MethodPost, "/webhook/channel/:biz/:channel/:token", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hitRoute = "legacy"
		hitToken = pathvar.Vars(r)["token"]
		w.WriteHeader(http.StatusOK)
	})); err != nil {
		t.Fatalf("register legacy webhook route failed: %v", err)
	}
	if err := rt.Handle(http.MethodPost, "/webhook/im/:platform/:bot_code", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hitRoute = "im"
		hitToken = pathvar.Vars(r)["bot_code"]
		w.WriteHeader(http.StatusOK)
	})); err != nil {
		t.Fatalf("register im webhook route failed: %v", err)
	}

	rec1 := httptest.NewRecorder()
	rt.ServeHTTP(rec1, httptest.NewRequest(http.MethodPost, "/webhook/tok_rand_a1b2c3d4", nil))
	if rec1.Code != http.StatusOK || hitRoute != "unified" || hitToken != "tok_rand_a1b2c3d4" {
		t.Fatalf("unified route dispatch mismatch: code=%d route=%q tok=%q", rec1.Code, hitRoute, hitToken)
	}

	rec2 := httptest.NewRecorder()
	rt.ServeHTTP(rec2, httptest.NewRequest(http.MethodPost, "/webhook/channel/payin/CH1/tok_legacy", nil))
	if rec2.Code != http.StatusOK || hitRoute != "legacy" || hitToken != "tok_legacy" {
		t.Fatalf("legacy route dispatch mismatch: code=%d route=%q tok=%q", rec2.Code, hitRoute, hitToken)
	}

	rec3 := httptest.NewRecorder()
	rt.ServeHTTP(rec3, httptest.NewRequest(http.MethodPost, "/webhook/im/telegram/bot01", nil))
	if rec3.Code != http.StatusOK || hitRoute != "im" || hitToken != "bot01" {
		t.Fatalf("im route dispatch mismatch: code=%d route=%q tok=%q", rec3.Code, hitRoute, hitToken)
	}
}
