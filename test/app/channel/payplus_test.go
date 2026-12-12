package channel_test

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"trade_go/app/channel/adapter"
	"trade_go/app/channel/adapter/impls/payplus"
	pkcrypto "trade_go/pkg/crypto"
)

func generateTestRSA2048(t *testing.T) (privB64, pubB64 string) {
	t.Helper()
	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}
	privDER, err := x509.MarshalPKCS8PrivateKey(priv)
	if err != nil {
		t.Fatalf("marshal pkcs8 priv: %v", err)
	}
	pubDER, err := x509.MarshalPKIXPublicKey(&priv.PublicKey)
	if err != nil {
		t.Fatalf("marshal pkix pub: %v", err)
	}
	return base64.StdEncoding.EncodeToString(privDER), base64.StdEncoding.EncodeToString(pubDER)
}

func jsonHTTPResp(status int, body any) *http.Response {
	b, _ := json.Marshal(body)
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(bytes.NewReader(b)),
	}
}

// TestPayPlusCryptoCrossLanguageVectors 验证 PayPlus AES-256-GCM 黄金向量与 Python 侧字节级完全一致，
// 以及 RSA-OAEP-SHA512 信封加解密、平铺/H5 两种代付 SHA-256 签名与 %.4f 回调验签兼容。
func TestPayPlusCryptoCrossLanguageVectors(t *testing.T) {
	// 1. 与 legacy Python aes.py 黄金测试向量逐字节对齐
	const (
		goldenKeyHex = "655e68defd7df95f395129cf075cdbdd53ef477b83b939b8a48dd8645a2a2556"
		goldenIVHex  = "6ab890898e6fbcc0670c8b7d"
		goldenCipher = "ariQiY5vvMBnDIt9NH+Z/ZLK288NdxsZOdrNWmny9/6T6hwMu95GxYCtjgurA+smP5xSV3/1aw=="
		goldenPlain  = "hello world 测试明文aaa"
	)
	dec, err := payplus.DecryptAESGCMBase64(goldenCipher, goldenKeyHex)
	if err != nil || string(dec) != goldenPlain {
		t.Fatalf("golden AES-GCM vector mismatch: got=%q err=%v", string(dec), err)
	}
	reEnc, err := payplus.EncryptAESGCMBase64([]byte(goldenPlain), goldenKeyHex, goldenIVHex)
	if err != nil || reEnc != goldenCipher {
		t.Fatalf("golden AES-GCM re-encrypt mismatch: got=%q want=%q err=%v", reEnc, goldenCipher, err)
	}

	// 2. RSA-OAEP-SHA512 + AES-256-GCM 混合信封往返校验
	privB64, pubB64 := generateTestRSA2048(t)
	env, keyHex, _, err := payplus.EncryptPayinEnvelope(pubB64, map[string]any{"platform_order_id": "PI_001", "amount": "100.00"})
	if err != nil {
		t.Fatalf("EncryptPayinEnvelope failed: %v", err)
	}
	decKey, err := pkcrypto.DecryptRSAOAEP(privB64, crypto.SHA512, env.ComponentX)
	if err != nil || string(decKey) != keyHex {
		t.Fatalf("server decrypt componentX mismatch: got=%q want=%q err=%v", string(decKey), keyHex, err)
	}
	decPayload, err := payplus.DecryptAESGCMBase64(env.ComponentDelta, string(decKey))
	if err != nil || !strings.Contains(string(decPayload), `"PI_001"`) {
		t.Fatalf("server decrypt componentDelta mismatch: got=%q err=%v", string(decPayload), err)
	}

	// 3. 官方文档黄金签名向量校验（旧版展平式嵌套 "_" + 数组 & 新版 H5 两层紧凑 JSON + 数组）
	officialPayload := map[string]any{
		"k1": 1,
		"k2": []int{1, 2},
		"k3": map[string]any{"b1": "test1", "a2": "test2"},
	}
	plainFlat := payplus.BuildPayoutSignPlain(officialPayload, false)
	if plainFlat != "k1=1&k2=[1,2]&k3_a2=test2&k3_b1=test1" {
		t.Fatalf("unexpected flat sign plain: %q", plainFlat)
	}
	// 注意：文档 FAQ Q8 示例中 SHA256("k1=1&k2=[1,2]&k3_a2=test2&k3_b1=test1123456") 对应的标准 SHA-256 摘要
	wantOfficialSig := pkcrypto.SHA256Hex([]byte("k1=1&k2=[1,2]&k3_a2=test2&k3_b1=test1123456"))
	if got := payplus.SignPayoutArgs(officialPayload, "123456", false); got != wantOfficialSig {
		t.Fatalf("official flat sign sha256 mismatch: got=%s want=%s", got, wantOfficialSig)
	}

	plainH5Official := payplus.BuildPayoutSignPlain(officialPayload, true)
	if plainH5Official != `k1=1&k2=[1,2]&k3={"a2":"test2","b1":"test1"}` {
		t.Fatalf("unexpected H5 official sign plain: %q", plainH5Official)
	}

	plainH5 := payplus.BuildPayoutSignPlain(map[string]any{
		"account_info":    map[string]any{"payee_id": "u1"},
		"connection_info": map[string]any{"country": "US"},
		"amount":          json.Number("10.00"),
		"currency":        "USD",
		"payout_types":    []string{"CREDIT_CARD", "PAYPAL", "APPLE_PAY"},
		"empty":           "",
	}, true)
	wantH5 := `account_info={"payee_id":"u1"}&amount=10.00&connection_info={"country":"US"}&currency=USD&payout_types=["CREDIT_CARD","PAYPAL","APPLE_PAY"]`
	if plainH5 != wantH5 {
		t.Fatalf("unexpected H5 sign plain:\ngot:  %s\nwant: %s", plainH5, wantH5)
	}

	// 4. 回调 %.4f 浮点数签名兼容校验
	cbBody := []byte(`{"event":"PAYOUT.ORDER.PAID","reference_id":"PO_99","payout_amount":10.5,"currency":"USD","status":"PAID"}`)
	sig4 := payplus.SignPayoutArgs(map[string]any{
		"event":         "PAYOUT.ORDER.PAID",
		"reference_id":  "PO_99",
		"payout_amount": "10.5000",
		"currency":      "USD",
		"status":        "PAID",
	}, "secret_key_123", false)
	if !payplus.VerifyPayoutCallbackSignature(cbBody, sig4, "secret_key_123") {
		t.Fatal("expected VerifyPayoutCallbackSignature to accept 4-decimal formatted callback signature")
	}
}

// TestPayPlusPayinLifecycleAndCallbacks 端到端模拟 PayPlus 代收服务器（真实 RSA-OAEP-SHA512 + AES-GCM 加解密）：
// 验证下单、查单、代收钱包余额、HTTP 503 强制 UNKNOWN 铁律及支付/退款/拒付三类异步回调。
func TestPayPlusPayinLifecycleAndCallbacks(t *testing.T) {
	privB64, pubB64 := generateTestRSA2048(t)
	var failNext503 bool

	mockClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if failNext503 {
				return jsonHTTPResp(http.StatusServiceUnavailable, map[string]any{"code": 503, "message": "upstream busy"}), nil
			}
			if r.Header.Get("x-Api-Key") != "pp_api_key" || r.Header.Get("x-client-id") != "pp_client" || r.Header.Get("x-app-id") != "109001" {
				return jsonHTTPResp(http.StatusUnauthorized, map[string]any{"code": 401, "message": "bad headers"}), nil
			}
			var env payplus.PayinEnvelope
			if err := json.NewDecoder(r.Body).Decode(&env); err != nil {
				t.Fatalf("server decode envelope: %v", err)
			}
			keyHexBytes, err := pkcrypto.DecryptRSAOAEP(privB64, crypto.SHA512, env.ComponentX)
			if err != nil {
				t.Fatalf("server decrypt componentX: %v", err)
			}
			plainBytes, err := payplus.DecryptAESGCMBase64(env.ComponentDelta, string(keyHexBytes))
			if err != nil {
				t.Fatalf("server decrypt componentDelta: %v", err)
			}
			var reqMap map[string]any
			_ = json.Unmarshal(plainBytes, &reqMap)

			var respData map[string]any
			switch r.URL.Path {
			case "/up-apis/merchant/payment":
				if reqMap["payment_method"] != float64(1) {
					t.Fatalf("expected payment_method=1 for APPLE_PAY, got %v", reqMap["payment_method"])
				}
				respData = map[string]any{
					"order_id": "PP_ORD_001",
					"link":     "https://pay.payplus.net/cashier/PP_ORD_001",
				}
			case "/up-apis/merchant/payment/detail":
				respData = map[string]any{
					"platform_order_id": reqMap["platform_order_id"],
					"order_id":          "PP_ORD_001",
					"amount":            "100.00",
					"order_status":      3,
					"pay_time":          1764840000,
				}
			case "/up-apis/merchant/refund":
				if reqMap["platform_order_id"] == "PI_PP_NO_REFUND" {
					return jsonHTTPResp(http.StatusOK, map[string]any{"code": 2004021, "message": "order status does not support refund"}), nil
				}
				// 按官方文档模拟加密解密后的嵌套 {code, message, data: {refund_status: 1}} 响应结构
				respData = map[string]any{
					"code":    200,
					"message": "Operation Successful",
					"data": map[string]any{
						"refund_status":  1,
						"refund_message": "Refund request accepted",
					},
				}
			case "/up-apis/merchant/getWalletBalance":
				respData = map[string]any{
					"currency_wallet": []map[string]any{
						{"currency": "USD", "total_balance": "12345.67"},
					},
				}
			default:
				return jsonHTTPResp(http.StatusNotFound, map[string]any{"code": 404, "message": "not found"}), nil
			}

			respJSON, _ := json.Marshal(respData)
			respIV, _ := pkcrypto.RandomHex(12)
			encResp, err := payplus.EncryptAESGCMBase64(respJSON, string(keyHexBytes), respIV)
			if err != nil {
				t.Fatalf("server encrypt resp: %v", err)
			}
			return jsonHTTPResp(http.StatusOK, map[string]any{
				"code":    200,
				"message": "ok",
				"data":    map[string]any{"componentDelta": encResp},
			}), nil
		}),
	}

	adp := payplus.NewWithHTTPClient(mockClient, func() time.Time { return time.Unix(1764840000, 0).UTC() })
	credJSON, _ := json.Marshal(map[string]any{
		"app_id":     "109001",
		"api_key":    "pp_api_key",
		"client_id":  "pp_client",
		"public_key": pubB64,
		"domain":     "https://shop.example.com",
	})
	cred := adapter.AccountCredentials{
		ChannelCode: "PP_US",
		AccountCode: "PP_US_MID1",
		APIBaseURL:  "https://pay-sandbox.payplus.net",
		ConfigJSON:  credJSON,
		ReturnURL:   "https://return.example.com",
	}

	// 1. 下单
	piResp, err := adp.CreatePayin(context.Background(), cred, adapter.PayinRequest{
		OrderNo:     "PI_PP_01",
		MethodCode:  "APPLE_PAY",
		CountryCode: "US",
		Currency:    "USD",
		Amount:      decimal.RequireFromString("100.00"),
		Payer:       &adapter.PayerInfo{UserID: "U100", FullName: "Alice Smith", Email: "alice@example.com"},
	})
	if err != nil || piResp.Status != adapter.StatusPending || piResp.ChannelOrderNo != "PP_ORD_001" ||
		piResp.Checkout == nil || piResp.Checkout.RedirectURL != "https://pay.payplus.net/cashier/PP_ORD_001" {
		t.Fatalf("CreatePayin mismatch: resp=%+v err=%v", piResp, err)
	}
	if strings.Contains(piResp.Transport.MaskedHeaders, "pp_api_key") {
		t.Fatalf("MaskedHeaders leaked api_key: %s", piResp.Transport.MaskedHeaders)
	}

	// 2. 查单 -> SUCCESS
	qResp, err := adp.QueryPayin(context.Background(), cred, adapter.QueryPayinRequest{OrderNo: "PI_PP_01", ChannelOrderNo: "PP_ORD_001"})
	if err != nil || qResp.Status != adapter.StatusSuccess || !qResp.ActualAmount.Equal(decimal.RequireFromString("100.00")) {
		t.Fatalf("QueryPayin mismatch: resp=%+v err=%v", qResp, err)
	}

	// 3. 代收钱包余额查询
	balResp, err := adp.QueryBalance(context.Background(), cred, adapter.BalanceRequest{Currency: "USD"})
	if err != nil || !balResp.Available.Equal(decimal.RequireFromString("12345.67")) {
		t.Fatalf("QueryBalance payin mismatch: resp=%+v err=%v", balResp, err)
	}

	// 4. HTTP 503 必须映射为 UNKNOWN
	failNext503 = true
	pi503, err := adp.CreatePayin(context.Background(), cred, adapter.PayinRequest{
		OrderNo: "PI_PP_503", MethodCode: "APPLE_PAY", CountryCode: "US", Currency: "USD", Amount: decimal.RequireFromString("10.00"),
	})
	if err != nil || pi503.Status != adapter.StatusUnknown {
		t.Fatalf("expected HTTP 503 -> UNKNOWN, got resp=%+v err=%v", pi503, err)
	}
	failNext503 = false

	// 5. 申请全额退款（POST /up-apis/merchant/refund）与 2004021 业务明确拒绝不误判为 UNKNOWN
	rfResp, err := adp.CreateRefund(context.Background(), cred, adapter.RefundRequest{
		RefundNo:       "RF_PP_01",
		OrderNo:        "PI_PP_01",
		ChannelOrderNo: "PP_ORD_001",
		Currency:       "USD",
		Amount:         decimal.RequireFromString("100.00"),
		Reason:         "用户申请退款!!! Customer requested - #1",
	})
	if err != nil || rfResp.Status != adapter.StatusPending {
		t.Fatalf("CreateRefund mismatch: resp=%+v err=%v", rfResp, err)
	}
	rfRej, err := adp.CreateRefund(context.Background(), cred, adapter.RefundRequest{
		RefundNo: "RF_PP_02", OrderNo: "PI_PP_NO_REFUND", Currency: "USD", Amount: decimal.RequireFromString("10.00"),
	})
	if err != nil || rfRej.Status != adapter.StatusFinalFail || rfRej.Error == nil || rfRej.Error.StdCode != "REFUND_REJECTED" {
		t.Fatalf("expected 2004021 -> FINAL_FAIL(REFUND_REJECTED), got resp=%+v err=%v", rfRej, err)
	}

	// 6. 支付成功/取消/退款/预拒付/拒付/欺诈回调解析（含文档中事件名前导空格、3DS 标识、8+4 卡号 PCI 6+4 截断与 biz_type=0 自动识别）
	cbCapture := []byte(`{"event":"PAYMENT.CAPTURE.COMPLETED","event_detail_name":"payment_captured","data":{"platform_order_id":"PI_PP_01","order_id":"PP_ORD_001","amount":"100.00","currency":"USD","order_status":3,"threeds_status":1,"card_number":"42424288****4242","transaction_time":1764840050}}`)
	cbRes, err := adp.ParseCallback(context.Background(), cred, adapter.CallbackRequest{BizType: 0, RawBody: cbCapture})
	if err != nil || cbRes.BizType != adapter.BizPayin || cbRes.Status != adapter.StatusSuccess || cbRes.CardMasked != "424242******4242" || cbRes.Is3DS == nil || !*cbRes.Is3DS || cbRes.AckBody != "success" {
		t.Fatalf("ParseCallback capture mismatch: res=%+v err=%v", cbRes, err)
	}

	cbRefundFail := []byte(`{"event":" PAYMENT.ORDER.REFUND","event_detail_name":"payment_refunded","data":{"platform_order_id":"PI_PP_01","order_id":"PP_ORD_001","amount":19.99,"currency":"USD","refund_status":4,"refund_reason":"insufficient balance","refund_timestamp":1764840080}}`)
	cbRefRes, err := adp.ParseCallback(context.Background(), cred, adapter.CallbackRequest{BizType: adapter.BizPayin, RawBody: cbRefundFail})
	if err != nil || cbRefRes.BizType != adapter.BizRefund || cbRefRes.Status != adapter.StatusFinalFail {
		t.Fatalf("ParseCallback refund fail mismatch: res=%+v err=%v", cbRefRes, err)
	}

	cbPreCB := []byte(`{"event":" PAYMENT.PRE.CHARGEBACK","event_detail_name":"payment_pre_chargeback","data":{"platform_order_id":"PI_PP_01","order_id":"PP_ORD_001","amount":100.00,"currency":"USD","pre_chargeback_timestamp":1764840090}}`)
	cbPreRes, err := adp.ParseCallback(context.Background(), cred, adapter.CallbackRequest{BizType: adapter.BizPayin, RawBody: cbPreCB})
	if err != nil || cbPreRes.BizType != adapter.BizDispute || cbPreRes.Status != adapter.StatusPending {
		t.Fatalf("ParseCallback pre-chargeback mismatch: res=%+v err=%v", cbPreRes, err)
	}

	cbDispute := []byte(`{"event":" PAYMENT.DISPUTE.DISPUTED","event_detail_name":"dispute","data":{"platform_order_id":"PI_PP_01","order_id":"PP_ORD_001","amount":"100.00","currency":"USD","dispute_timestamp":1764840100,"reason":"fraudulent"}}`)
	cbDispRes, err := adp.ParseCallback(context.Background(), cred, adapter.CallbackRequest{BizType: adapter.BizPayin, RawBody: cbDispute})
	if err != nil || cbDispRes.BizType != adapter.BizDispute || cbDispRes.Status != adapter.StatusSuccess || cbDispRes.RawMessage != "fraudulent" {
		t.Fatalf("ParseCallback dispute mismatch: res=%+v err=%v", cbDispRes, err)
	}
}

// TestPayPlusPayoutLifecycleH5AndConfirmCallback 端到端模拟 PayPlus 代付服务器：
// 验证受益人建档失败回退反查、PayPal/CashApp/ApplePay H5 领取链接代付、5xx 强制 UNKNOWN、
// 双接口查单（detail+status）、商户二次确认回调（PAYOUT.ORDER.CREATE_CONFIRM）及代付余额查询。
func TestPayPlusPayoutLifecycleH5AndConfirmCallback(t *testing.T) {
	const (
		payoutAppID  = "200087"
		payoutAPIKey = "pp_payout_secret"
	)
	var (
		fail503           bool
		beneficiaryCalled int
		statusQueryCalled int
	)

	mockClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			if fail503 {
				return jsonHTTPResp(http.StatusServiceUnavailable, map[string]any{"code": 503, "message": "timeout"}), nil
			}
			if r.Header.Get("AppId") != payoutAppID {
				return jsonHTTPResp(http.StatusUnauthorized, map[string]any{"code": 401, "message": "bad appid"}), nil
			}
			rawBody, _ := io.ReadAll(r.Body)
			isH5 := r.URL.Path == "/rest/v2/h5/session/create"
			dec := json.NewDecoder(bytes.NewReader(rawBody))
			dec.UseNumber()
			var reqMap map[string]any
			_ = dec.Decode(&reqMap)
			expectedSig := payplus.SignPayoutArgs(reqMap, payoutAPIKey, isH5)
			if r.Header.Get("Authorization") != expectedSig {
				t.Fatalf("signature mismatch on %s: got=%s want=%s", r.URL.Path, r.Header.Get("Authorization"), expectedSig)
			}

			switch r.URL.Path {
			case "/rest/v2/beneficiaries/create":
				beneficiaryCalled++
				// 模拟受益人已存在触发自动回退 query
				return jsonHTTPResp(http.StatusOK, map[string]any{"code": 409, "message": "already exists"}), nil
			case "/rest/v2/beneficiaries/query":
				beneficiaryCalled++
				return jsonHTTPResp(http.StatusOK, map[string]any{"code": 200, "message": "ok", "data": map[string]any{"beneficiary_id": "BEN_7788"}}), nil
			case "/rest/v2/payouts/paypal":
				if reqMap["beneficiary_id"] != "BEN_7788" {
					t.Fatalf("expected beneficiary_id BEN_7788, got %v", reqMap["beneficiary_id"])
				}
				return jsonHTTPResp(http.StatusOK, map[string]any{
					"code": 200, "message": "ok",
					"data": map[string]any{"transaction_id": "T_PP_OUT_1", "transaction_status": "PROCESSING"},
				}), nil
			case "/rest/v2/h5/session/create":
				return jsonHTTPResp(http.StatusOK, map[string]any{
					"code": 200, "message": "ok",
					"data": map[string]any{"h5Token": "H5_TOK_888", "h5Url": "https://claim.payplus.net/H5_TOK_888"},
				}), nil
			case "/rest/v2/payouts/bankTransfer":
				return jsonHTTPResp(http.StatusOK, map[string]any{
					"code": 200, "message": "ok",
					"data": map[string]any{"transaction_id": "T_PP_BT_1", "transaction_status": "PROCESSING"},
				}), nil
			case "/rest/v2/payouts/cancel":
				if reqMap["transaction_id"] == "T_PP_NOCANCEL" {
					return jsonHTTPResp(http.StatusOK, map[string]any{"code": 1001500, "message": "order is not cancelable"}), nil
				}
				return jsonHTTPResp(http.StatusOK, map[string]any{"code": 200, "data": "ok", "message": "Operation Successful"}), nil
			case "/rest/v2/cards/validate":
				return jsonHTTPResp(http.StatusOK, map[string]any{
					"code": 200, "message": "Operation Successful",
					"data": map[string]any{"valid_status": "VALID", "card_number": reqMap["card_number"], "card_valid": reqMap["card_valid"]},
				}), nil
			case "/rest/v2/h5/order/audit/confirm":
				return jsonHTTPResp(http.StatusOK, map[string]any{"code": 200, "data": "ok", "message": "Operation Successful"}), nil
			case "/rest/v2/h5/beneficiaries/query":
				return jsonHTTPResp(http.StatusOK, map[string]any{
					"code": 200, "message": "Operation Successful",
					"data": map[string]any{"beneficiary_id": 50001, "payee_id": "u_h5", "pay_type": "CREDIT_CARD", "card_number": "411111******1111", "card_valid": "12/2028"},
				}), nil
			case "/rest/v2/payouts/detail":
				return jsonHTTPResp(http.StatusOK, map[string]any{
					"code": 200, "message": "ok",
					"data": map[string]any{
						"transaction_id": "T_PP_OUT_1", "reference_id": "PO_PP_01",
						"amount": "50.00", "currency": "USD", "fee": "1.00",
						"payer_reference":    "XTG PAYMENTS PTE. LTD.",
						"transaction_status": "PROCESSING",
					},
				}), nil
			case "/rest/v2/payouts/status":
				statusQueryCalled++
				return jsonHTTPResp(http.StatusOK, map[string]any{
					"code": 200, "message": "ok",
					"data": map[string]any{
						"transaction_status": "PROCESSING",
						"is_unclaimed":       true,
						"is_cancelable":      true,
					},
				}), nil
			case "/rest/v1/payouts/balance/query":
				return jsonHTTPResp(http.StatusOK, map[string]any{
					"code": 200, "message": "ok",
					"data": []map[string]any{{"currency": "USD", "amount": "551.38"}},
				}), nil
			default:
				return jsonHTTPResp(http.StatusNotFound, map[string]any{"code": 404, "message": "unknown path"}), nil
			}
		}),
	}

	adp := payplus.NewWithHTTPClient(mockClient, func() time.Time { return time.Unix(1764840000, 0).UTC() })
	credJSON, _ := json.Marshal(map[string]any{
		"app_id":  payoutAppID,
		"api_key": payoutAPIKey,
	})
	cred := adapter.AccountCredentials{
		ChannelCode: "PP_OUT_US",
		AccountCode: "PP_OUT_MID1",
		APIBaseURL:  "https://sandbox-api.payplus.net",
		ConfigJSON:  credJSON,
	}

	// 1. PayPal 直付（验证受益人 create->query 幂等回退）
	po1, err := adp.CreatePayout(context.Background(), cred, adapter.PayoutRequest{
		OrderNo: "PO_PP_01", MethodCode: "PAYPAL", CountryCode: "US", Currency: "USD",
		Amount:      decimal.RequireFromString("50.00"),
		Beneficiary: adapter.BeneficiaryInfo{AccountNo: "bob@example.com", AccountName: "Bob Lee"},
	})
	if err != nil || po1.Status != adapter.StatusPending || po1.ChannelOrderNo != "T_PP_OUT_1" || beneficiaryCalled != 2 {
		t.Fatalf("CreatePayout PayPal failed: resp=%+v calls=%d err=%v", po1, beneficiaryCalled, err)
	}

	// 2. CashApp 非法标签拦截
	poBadTag, err := adp.CreatePayout(context.Background(), cred, adapter.PayoutRequest{
		OrderNo: "PO_PP_BADTAG", MethodCode: "CASH_APP", CountryCode: "US", Currency: "USD",
		Amount:      decimal.RequireFromString("20.00"),
		Beneficiary: adapter.BeneficiaryInfo{AccountNo: "$12345"},
		Extra:       map[string]any{"beneficiary_id": "BEN_7788"},
	})
	if err != nil || poBadTag.Status != adapter.StatusFinalFail {
		t.Fatalf("expected invalid cashapp tag -> FINAL_FAIL, got resp=%+v err=%v", poBadTag, err)
	}

	// 3. Apple Pay H5 领取链接代付
	poH5, err := adp.CreatePayout(context.Background(), cred, adapter.PayoutRequest{
		OrderNo: "PO_PP_H5", MethodCode: "APPLE_PAY", CountryCode: "US", Currency: "USD",
		Amount: decimal.RequireFromString("30.00"),
	})
	if err != nil || poH5.Status != adapter.StatusPending || poH5.ClaimToken != "H5_TOK_888" || poH5.ClaimURL == "" || !poH5.Unclaimed {
		t.Fatalf("CreatePayout H5 failed: resp=%+v err=%v", poH5, err)
	}

	// 4. 代付 503 严守 UNKNOWN 铁律
	fail503 = true
	po503, err := adp.CreatePayout(context.Background(), cred, adapter.PayoutRequest{
		OrderNo: "PO_PP_503", MethodCode: "APPLE_PAY", CountryCode: "US", Currency: "USD",
		Amount: decimal.RequireFromString("30.00"),
	})
	if err != nil || po503.Status != adapter.StatusUnknown || (po503.Error != nil && po503.Error.IsFinalFail) {
		t.Fatalf("expected payout 503 -> UNKNOWN with IsFinalFail=false, got resp=%+v err=%v", po503, err)
	}
	fail503 = false

	// 5. 双接口联合查单（detail 补 fee/payer_reference + status 补 is_unclaimed/is_cancelable）
	qPo, err := adp.QueryPayout(context.Background(), cred, adapter.QueryPayoutRequest{OrderNo: "PO_PP_01", ChannelOrderNo: "T_PP_OUT_1"})
	if err != nil || qPo.Status != adapter.StatusPending || !qPo.Unclaimed || !qPo.Cancelable ||
		!qPo.FeeAmount.Equal(decimal.RequireFromString("1.00")) || qPo.BankReferenceNo != "XTG PAYMENTS PTE. LTD." || statusQueryCalled != 1 {
		t.Fatalf("QueryPayout dual-call failed: resp=%+v statusCalls=%d err=%v", qPo, statusQueryCalled, err)
	}

	// 5.1 EUR IBAN & GBP SortCode 银行账户出款
	poEUR, err := adp.CreatePayout(context.Background(), cred, adapter.PayoutRequest{
		OrderNo: "PO_PP_EUR", MethodCode: "BANK_TRANSFER", CountryCode: "DE", Currency: "EUR",
		Amount:      decimal.RequireFromString("25.00"),
		Beneficiary: adapter.BeneficiaryInfo{AccountNo: "DE91100110012621417938"},
		Extra:       map[string]any{"beneficiary_id": "BEN_7788"},
	})
	if err != nil || poEUR.Status != adapter.StatusPending || poEUR.ChannelOrderNo != "T_PP_BT_1" {
		t.Fatalf("CreatePayout EUR bankTransfer failed: resp=%+v err=%v", poEUR, err)
	}

	// 5.2 PayPal 订单取消接口（200 -> Cancelled=true + FINAL_FAIL；1001500 -> Cancelled=false + UNKNOWN）
	cancelOK, err := adp.CancelPayout(context.Background(), cred, adapter.CancelPayoutRequest{
		OrderNo: "PO_PP_01", ChannelOrderNo: "T_PP_OUT_1",
	})
	if err != nil || !cancelOK.Cancelled || cancelOK.Status != adapter.StatusFinalFail {
		t.Fatalf("CancelPayout success mismatch: resp=%+v err=%v", cancelOK, err)
	}
	cancelDeny, err := adp.CancelPayout(context.Background(), cred, adapter.CancelPayoutRequest{
		OrderNo: "PO_PP_02", ChannelOrderNo: "T_PP_NOCANCEL",
	})
	if err != nil || cancelDeny.Cancelled || cancelDeny.Status != adapter.StatusUnknown {
		t.Fatalf("expected 1001500 cancel error -> Cancelled=false & UNKNOWN, got resp=%+v err=%v", cancelDeny, err)
	}

	// 5.3 官方扩展接口：卡预校验 / H5 审核确认（含 audit_result=0 签名）/ H5 受益人查询
	cardVal, err := adp.ValidateCard(context.Background(), cred, payplus.CardValidateRequest{
		CardNumber: "4242424242424242", CardValid: "01/2029", Currency: "USD", Country: "US",
	})
	if err != nil || cardVal.ValidStatus != "VALID" {
		t.Fatalf("ValidateCard mismatch: resp=%+v err=%v", cardVal, err)
	}
	if _, err := adp.AuditConfirmH5Order(context.Background(), cred, payplus.H5AuditConfirmRequest{
		ChannelOrderNo: "T_PP_H5_1", ReferenceID: "H5_TOK_888", Approved: false, AuditComment: "risk reject",
	}); err != nil {
		t.Fatalf("AuditConfirmH5Order failed: %v", err)
	}
	h5Ben, err := adp.QueryH5Beneficiary(context.Background(), cred, payplus.H5BeneficiaryQueryRequest{
		PayeeID: "u_h5", PayType: "CREDIT_CARD",
	})
	if err != nil || !h5Ben.Found || h5Ben.CardMasked != "411111******1111" {
		t.Fatalf("QueryH5Beneficiary mismatch: resp=%+v err=%v", h5Ben, err)
	}

	// 6. 商户二次确认回调（PAYOUT.ORDER.CREATE_CONFIRM 官方使用 amount+currency）+ 篡改签名拦截 + PAID 官方回调（payout_amount+payout_currency+payout_fee）
	confirmMap := map[string]any{
		"event":          "PAYOUT.ORDER.CREATE_CONFIRM",
		"reference_id":   "H5_TOK_888",
		"transaction_id": "T_PP_H5_1",
		"currency":       "USD",
		"amount":         json.Number("30.00"),
	}
	confirmBody, _ := json.Marshal(confirmMap)
	confirmSig := payplus.SignPayoutArgs(confirmMap, payoutAPIKey, false)
	cbConfirm, err := adp.ParseCallback(context.Background(), cred, adapter.CallbackRequest{
		BizType: adapter.BizPayout,
		Headers: http.Header{"Authorization": []string{confirmSig}},
		RawBody: confirmBody,
	})
	if err != nil || !cbConfirm.IsConfirm || cbConfirm.ClaimToken != "H5_TOK_888" ||
		!cbConfirm.Amount.Equal(decimal.RequireFromString("30.00")) || cbConfirm.Currency != "USD" || cbConfirm.AckBody != "success" {
		t.Fatalf("ParseCallback CREATE_CONFIRM mismatch: res=%+v err=%v", cbConfirm, err)
	}

	paidMap := map[string]any{
		"transaction_id":      "T_PP_OUT_1",
		"reference_id":        "PO_PP_01",
		"payout_amount":       json.Number("50.00"),
		"payout_currency":     "USD",
		"payout_fee":          json.Number("1.00"),
		"payout_fee_currency": "USD",
		"status":              "PAID",
		"timestamp":           1764840050000,
	}
	paidBody, _ := json.Marshal(paidMap)
	paidSig := payplus.SignPayoutArgs(paidMap, payoutAPIKey, false)
	cbPaid, err := adp.ParseCallback(context.Background(), cred, adapter.CallbackRequest{
		BizType: 0, // 验证统一 /webhook/{token} 回调在 biz_type=0 时自动识别代付通知
		Headers: http.Header{"Authorization": []string{paidSig}},
		RawBody: paidBody,
	})
	if err != nil || cbPaid.BizType != adapter.BizPayout || cbPaid.Status != adapter.StatusSuccess || cbPaid.Currency != "USD" ||
		!cbPaid.SuccessAmount.Equal(decimal.RequireFromString("50.00")) || !cbPaid.FeeAmount.Equal(decimal.RequireFromString("1.00")) {
		t.Fatalf("ParseCallback PAID mismatch: res=%+v err=%v", cbPaid, err)
	}

	badRes, badErr := adp.ParseCallback(context.Background(), cred, adapter.CallbackRequest{
		BizType: adapter.BizPayout,
		Headers: http.Header{"Authorization": []string{"deadbeef"}},
		RawBody: confirmBody,
	})
	if badErr == nil || badRes == nil || badRes.VerifyStatus != adapter.VerifySignFailed || badRes.AckBody != "unauthorized" {
		t.Fatalf("expected invalid signature -> VerifySignFailed + unauthorized, got res=%+v err=%v", badRes, badErr)
	}

	// 7. 代付余额查询（验证官方文档 amount 字段）
	balResp, err := adp.QueryBalance(context.Background(), cred, adapter.BalanceRequest{Currency: "USD"})
	if err != nil || !balResp.Available.Equal(decimal.RequireFromString("551.38")) {
		t.Fatalf("QueryBalance payout mismatch: resp=%+v err=%v", balResp, err)
	}
}

// TestPayPlusGroupedConfigSchemaAndTradeWays 验证 PayPlus 方案 A 分组表单动态必填校验与全量 TradeWays 国家/币种元数据：
// - 仅勾选代付方式时只需填写 payout 分组，不要求填代收 RSA 公钥/client_id；
// - 勾选代收方式时强制要求 payin 分组必填；
// - 增量编辑留空敏感字段时 MergeConfigMaps 自动保留历史密钥。
func TestPayPlusGroupedConfigSchemaAndTradeWays(t *testing.T) {
	meta := payplus.New().Metadata()
	if len(meta.TradeWays) == 0 {
		t.Fatal("expected non-empty PayPlus TradeWays")
	}
	for _, w := range meta.TradeWays {
		if len(w.SupportedCountries) == 0 || len(w.SupportedCurrencies) == 0 {
			t.Fatalf("trade way %s (biz=%d) missing SupportedCountries/SupportedCurrencies", w.MethodCode, w.BizType)
		}
	}

	// 1. 仅激活代付分组：只填 payout_app_id + payout_api_key 即可通过校验
	payoutOnly := map[string]any{
		"payout_app_id":  "200087",
		"payout_api_key": "payout_secret_only",
	}
	sec1, ext1, err := adapter.ValidateAndSplitConfigForGroups(meta.ConfigSchema, payoutOnly, map[adapter.ConfigGroup]bool{
		adapter.ConfigGroupPayout: true,
	})
	if err != nil {
		t.Fatalf("expected payout-only config to pass, got err=%v", err)
	}
	if !strings.Contains(string(sec1), "payout_api_key") || !strings.Contains(string(ext1), "payout_app_id") {
		t.Fatalf("unexpected split: sec=%s ext=%s", string(sec1), string(ext1))
	}

	// 2. 激活代收分组但缺 public_key -> 拒绝
	if _, _, err := adapter.ValidateAndSplitConfigForGroups(meta.ConfigSchema, map[string]any{
		"app_id":    "109001",
		"api_key":   "payin_key",
		"client_id": "cli_01",
	}, map[adapter.ConfigGroup]bool{
		adapter.ConfigGroupPayin: true,
	}); err == nil {
		t.Fatal("expected missing payin public_key to fail when payin group is active")
	}

	// 3. 历史密钥与新提交配置合并（编辑留空密钥不覆盖旧密钥）
	merged := adapter.MergeConfigMaps(
		map[string]any{"api_key": "old_payin_key", "public_key": "old_rsa_pub"},
		map[string]any{"app_id": "109001", "client_id": "cli_01"},
		map[string]any{"api_key": "", "payout_app_id": "200087", "payout_api_key": "new_payout_key"},
	)
	sec2, _, err := adapter.ValidateAndSplitConfigForGroups(meta.ConfigSchema, merged, map[adapter.ConfigGroup]bool{
		adapter.ConfigGroupPayin:  true,
		adapter.ConfigGroupPayout: true,
	})
	if err != nil {
		t.Fatalf("expected merged payin+payout config to pass, got err=%v", err)
	}
	if !strings.Contains(string(sec2), "old_payin_key") || !strings.Contains(string(sec2), "new_payout_key") {
		t.Fatalf("expected merged secrets to retain old_payin_key and add new_payout_key, got %s", string(sec2))
	}
}

// TestPayPlusEndUserIdentityAndBindingReuse 验证 PayPlus 适配器的平台统一用户编号透传、E.164 手机号区号剥离，
// 以及代付首次建档返回 UpstreamUserID、二次拉单复用缓存 UpstreamUserID 跳过受益人建档的完整链路。
func TestPayPlusEndUserIdentityAndBindingReuse(t *testing.T) {
	privB64, pubB64 := generateTestRSA2048(t)
	var (
		gotPayinUserID   string
		gotPayinPhone    string
		gotPayinAreaCode string
	)

	payinClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			var env payplus.PayinEnvelope
			if err := json.NewDecoder(r.Body).Decode(&env); err != nil {
				t.Fatalf("decode envelope: %v", err)
			}
			keyHexBytes, err := pkcrypto.DecryptRSAOAEP(privB64, crypto.SHA512, env.ComponentX)
			if err != nil {
				t.Fatalf("decrypt componentX: %v", err)
			}
			plainBytes, err := payplus.DecryptAESGCMBase64(env.ComponentDelta, string(keyHexBytes))
			if err != nil {
				t.Fatalf("decrypt componentDelta: %v", err)
			}
			var reqMap map[string]any
			_ = json.Unmarshal(plainBytes, &reqMap)
			if acct, ok := reqMap["account_info"].(map[string]any); ok {
				gotPayinUserID, _ = acct["merchant_user_id"].(string)
				gotPayinPhone, _ = acct["phone"].(string)
				gotPayinAreaCode, _ = acct["area_code"].(string)
			}
			respJSON, _ := json.Marshal(map[string]any{
				"order_id":    "PP_ORD_USER_1",
				"link":        "https://pay.payplus.net/cashier/PP_ORD_USER_1",
				"customer_id": "PP_CUST_9001",
			})
			respIV, _ := pkcrypto.RandomHex(12)
			encResp, _ := payplus.EncryptAESGCMBase64(respJSON, string(keyHexBytes), respIV)
			return jsonHTTPResp(http.StatusOK, map[string]any{
				"code": 200, "message": "ok", "data": map[string]any{"componentDelta": encResp},
			}), nil
		}),
	}

	payinAdp := payplus.NewWithHTTPClient(payinClient, func() time.Time { return time.Unix(1764840000, 0).UTC() })
	payinCredJSON, _ := json.Marshal(map[string]any{
		"app_id": "109001", "api_key": "pp_api_key", "client_id": "pp_client",
		"public_key": pubB64, "domain": "https://shop.example.com",
	})
	payinCred := adapter.AccountCredentials{
		ChannelCode: "PP_US", AccountCode: "PP_US_MID1",
		APIBaseURL: "https://pay-sandbox.payplus.net", ConfigJSON: payinCredJSON, ReturnURL: "https://ret.example.com",
	}

	piResp, err := payinAdp.CreatePayin(context.Background(), payinCred, adapter.PayinRequest{
		OrderNo: "PI_EU_01", MethodCode: "CREDIT_CARD", CountryCode: "US", Currency: "USD",
		Amount: decimal.RequireFromString("58.00"),
		Payer: &adapter.PayerInfo{
			UserID:         "M_RAW_USER_42",
			PlatformUserNo: "EU261212000001",
			FirstName:      "Alice",
			LastName:       "Walker",
			FullName:       "Alice Walker",
			Email:          "alice@example.com",
			Phone:          "+14155551234",
			BillingAddress: &adapter.AddressInfo{Country: "US", State: "CA", City: "San Francisco", Street1: "535 Mission St", PostalCode: "94105"},
		},
	})
	if err != nil {
		t.Fatalf("CreatePayin failed: %v", err)
	}
	if gotPayinUserID != "EU261212000001" {
		t.Fatalf("expected PlatformUserNo EU261212000001 uploaded to PayPlus, got %q", gotPayinUserID)
	}
	if gotPayinAreaCode != "1" || gotPayinPhone != "4155551234" {
		t.Fatalf("expected stripped US phone (area=1, phone=4155551234), got area=%q phone=%q", gotPayinAreaCode, gotPayinPhone)
	}
	if piResp.UpstreamUserID != "PP_CUST_9001" {
		t.Fatalf("expected UpstreamUserID PP_CUST_9001 extracted from response, got %q", piResp.UpstreamUserID)
	}

	// 验证代付：首次创建受益人并透传 PlatformUserNo & 剥离区号后的手机号；二次拉单传入 UpstreamUserID 时彻底跳过建档请求
	const (
		payoutAppID  = "200087"
		payoutAPIKey = "pp_payout_secret"
	)
	var (
		beneficiaryCalls int
		gotPayeeID       string
		gotBenPhone      string
		gotH5Phone       string
		gotPayoutBenIDs  []string
	)
	payoutClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			rawBody, _ := io.ReadAll(r.Body)
			dec := json.NewDecoder(bytes.NewReader(rawBody))
			dec.UseNumber()
			var reqMap map[string]any
			_ = dec.Decode(&reqMap)
			switch r.URL.Path {
			case "/rest/v2/beneficiaries/create":
				beneficiaryCalls++
				gotPayeeID, _ = reqMap["payee_id"].(string)
				gotBenPhone, _ = reqMap["phone"].(string)
				return jsonHTTPResp(http.StatusOK, map[string]any{
					"code": 200, "message": "ok", "data": map[string]any{"beneficiary_id": "BEN_FIRST_99"},
				}), nil
			case "/rest/v2/beneficiaries/query":
				beneficiaryCalls++
				return jsonHTTPResp(http.StatusOK, map[string]any{"code": 404, "message": "unexpected query"}), nil
			case "/rest/v2/payouts/paypal":
				bid, _ := reqMap["beneficiary_id"].(string)
				gotPayoutBenIDs = append(gotPayoutBenIDs, bid)
				return jsonHTTPResp(http.StatusOK, map[string]any{
					"code": 200, "message": "ok",
					"data": map[string]any{"transaction_id": "T_PP_REUSE_" + bid, "transaction_status": "PROCESSING"},
				}), nil
			case "/rest/v2/h5/session/create":
				if acct, ok := reqMap["account_info"].(map[string]any); ok {
					gotH5Phone, _ = acct["phone"].(string)
				}
				return jsonHTTPResp(http.StatusOK, map[string]any{
					"code": 200, "message": "ok",
					"data": map[string]any{"h5Token": "H5_REUSE_1", "h5Url": "https://claim.payplus.net/H5_REUSE_1"},
				}), nil
			default:
				return jsonHTTPResp(http.StatusNotFound, map[string]any{"code": 404, "message": "unknown"}), nil
			}
		}),
	}
	payoutAdp := payplus.NewWithHTTPClient(payoutClient, func() time.Time { return time.Unix(1764840000, 0).UTC() })
	payoutCredJSON, _ := json.Marshal(map[string]any{"app_id": payoutAppID, "api_key": payoutAPIKey})
	payoutCred := adapter.AccountCredentials{
		ChannelCode: "PP_OUT_US", AccountCode: "PP_OUT_MID1",
		APIBaseURL: "https://sandbox-api.payplus.net", ConfigJSON: payoutCredJSON,
	}

	// 首次代付：未传 UpstreamUserID -> 调 /rest/v2/beneficiaries/create 建档并返回 UpstreamUserID=BEN_FIRST_99
	poFirst, err := payoutAdp.CreatePayout(context.Background(), payoutCred, adapter.PayoutRequest{
		OrderNo: "PO_EU_01", MethodCode: "PAYPAL", CountryCode: "US", Currency: "USD",
		Amount: decimal.RequireFromString("25.00"),
		Beneficiary: adapter.BeneficiaryInfo{
			UserID:         "M_RAW_USER_42",
			PlatformUserNo: "EU261212000001",
			AccountNo:      "alice@example.com",
			AccountName:    "Alice Walker",
			FirstName:      "Alice",
			LastName:       "Walker",
			Email:          "alice@example.com",
			Phone:          "+14155551234",
			Birthday:       "1992-05-12",
			Address:        &adapter.AddressInfo{Country: "US", State: "CA", City: "San Francisco", Street1: "535 Mission St", PostalCode: "94105"},
		},
	})
	if err != nil || poFirst.UpstreamUserID != "BEN_FIRST_99" || beneficiaryCalls != 1 {
		t.Fatalf("first payout expected BEN_FIRST_99 with 1 beneficiary call, got resp=%+v calls=%d err=%v", poFirst, beneficiaryCalls, err)
	}
	if gotPayeeID != "EU261212000001" || gotBenPhone != "4155551234" {
		t.Fatalf("unexpected beneficiary create args: payee_id=%q phone=%q", gotPayeeID, gotBenPhone)
	}

	// 二次代付：命中缓存传入 UpstreamUserID=BEN_FIRST_99 -> 彻底跳过受益人建档接口直接出款
	poSecond, err := payoutAdp.CreatePayout(context.Background(), payoutCred, adapter.PayoutRequest{
		OrderNo: "PO_EU_02", MethodCode: "PAYPAL", CountryCode: "US", Currency: "USD",
		Amount: decimal.RequireFromString("35.00"),
		Beneficiary: adapter.BeneficiaryInfo{
			UserID:         "M_RAW_USER_42",
			PlatformUserNo: "EU261212000001",
			UpstreamUserID: "BEN_FIRST_99",
			AccountNo:      "alice@example.com",
			AccountName:    "Alice Walker",
		},
	})
	if err != nil || poSecond.UpstreamUserID != "BEN_FIRST_99" || beneficiaryCalls != 1 {
		t.Fatalf("second payout should reuse BEN_FIRST_99 with 0 extra beneficiary calls, got resp=%+v calls=%d err=%v", poSecond, beneficiaryCalls, err)
	}
	if len(gotPayoutBenIDs) != 2 || gotPayoutBenIDs[0] != "BEN_FIRST_99" || gotPayoutBenIDs[1] != "BEN_FIRST_99" {
		t.Fatalf("expected both payouts to use BEN_FIRST_99, got %v", gotPayoutBenIDs)
	}

	// H5 代付模式：验证 E.164 手机号正确转换为 +1-4155551234（无重复国家码）
	if _, err := payoutAdp.CreatePayout(context.Background(), payoutCred, adapter.PayoutRequest{
		OrderNo: "PO_EU_H5", MethodCode: "APPLE_PAY", CountryCode: "US", Currency: "USD",
		Amount: decimal.RequireFromString("15.00"),
		Beneficiary: adapter.BeneficiaryInfo{
			PlatformUserNo: "EU261212000001",
			AccountName:    "Alice Walker",
			Phone:          "+14155551234",
		},
	}); err != nil {
		t.Fatalf("H5 payout failed: %v", err)
	}
	if gotH5Phone != "+1-4155551234" {
		t.Fatalf("expected H5 phone +1-4155551234, got %q", gotH5Phone)
	}
}
