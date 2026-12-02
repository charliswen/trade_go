package channel_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/charliswen/trade_go/app/channel/adapter"
	"github.com/charliswen/trade_go/app/channel/adapter/mock"
	"github.com/charliswen/trade_go/app/channel/adapter/sandbox"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// TestRegistryCapabilitiesAndMockAdapter 验证适配器注册表的防重注册、元数据列表排序、扩展能力发现，
// 以及 mock_psp 适配器的代收、代付取消、回执单、退款查询与回调解析基本契约。
func TestRegistryCapabilitiesAndMockAdapter(t *testing.T) {
	reg := adapter.NewRegistry()
	if err := reg.Register(nil); err == nil {
		t.Fatal("expected error for nil adapter")
	}
	if err := reg.Register(mock.New()); err != nil {
		t.Fatalf("Register mock: %v", err)
	}
	if err := reg.Register(mock.New()); err == nil {
		t.Fatal("expected duplicate registration error")
	}
	if err := reg.Register(sandbox.New()); err != nil {
		t.Fatalf("Register sandbox: %v", err)
	}

	metas := reg.ListMetadata()
	if len(metas) != 2 || metas[0].Code != "mock_psp" || metas[1].Code != "sandbox_psp" {
		t.Fatalf("unexpected sorted metadata list: %+v", metas)
	}

	// mock_psp 未实现扩展接口，sandbox_psp 实现全部 3 个扩展接口
	if _, ok := reg.GetPreauth("mock_psp"); ok {
		t.Fatal("mock_psp should not implement PreauthAdapter")
	}
	if _, ok := reg.GetPreauth("SANDBOX_PSP"); !ok {
		t.Fatal("expected sandbox_psp to implement PreauthAdapter")
	}
	if _, ok := reg.GetReconcile("sandbox_psp"); !ok {
		t.Fatal("expected sandbox_psp to implement ReconcileAdapter")
	}
	if _, ok := reg.GetQuote("sandbox_psp"); !ok {
		t.Fatal("expected sandbox_psp to implement QuoteAdapter")
	}

	a, ok := reg.Get("MOCK_PSP")
	if !ok {
		t.Fatal("expected case-insensitive lookup to find mock_psp")
	}
	cred := adapter.AccountCredentials{ChannelCode: "mock_psp"}

	resp, err := a.CreatePayin(context.Background(), cred, adapter.PayinRequest{
		OrderNo:  "PI2612010001",
		Currency: "USD",
		Amount:   decimal.NewFromInt(100),
	})
	if err != nil || resp.Status != adapter.StatusPending || resp.Checkout == nil || resp.Checkout.RedirectURL == "" {
		t.Fatalf("CreatePayin failed: resp=%+v err=%v", resp, err)
	}

	refQ, err := a.QueryRefund(context.Background(), cred, adapter.QueryRefundRequest{RefundNo: "RF2612010001", Currency: "USD"})
	if err != nil || refQ.Status != adapter.StatusSuccess {
		t.Fatalf("QueryRefund failed: resp=%+v err=%v", refQ, err)
	}

	cancelResp, err := a.CancelPayout(context.Background(), cred, adapter.CancelPayoutRequest{
		OrderNo:        "PO2612010001",
		ChannelOrderNo: "MOCK_PO_PO2612010001",
	})
	if err != nil || !cancelResp.Cancelled || cancelResp.Status != adapter.StatusFinalFail {
		t.Fatalf("CancelPayout failed: resp=%+v err=%v", cancelResp, err)
	}

	receipt, err := a.GetPayoutReceipt(context.Background(), cred, adapter.PayoutReceiptRequest{
		OrderNo:        "PO2612010001",
		ChannelOrderNo: "MOCK_PO_PO2612010001",
	})
	if err != nil || receipt.ReceiptType != adapter.ReceiptTypeURL || receipt.ReceiptURL == "" {
		t.Fatalf("GetPayoutReceipt failed: resp=%+v err=%v", receipt, err)
	}

	cb, err := a.ParseCallback(context.Background(), cred, adapter.CallbackRequest{
		BizType:  adapter.BizPayin,
		SourceIP: "127.0.0.1",
		Headers:  http.Header{},
		RawBody:  []byte(`{"biz_type":1,"order_no":"PI2612010001","channel_order_no":"MOCK_PI_PI2612010001","status":"SUCCESS","amount":"100.00","currency":"USD"}`),
	})
	if err != nil || cb.Status != adapter.StatusSuccess || cb.AckBody != "SUCCESS" || cb.VerifyStatus != adapter.VerifyPassed {
		t.Fatalf("ParseCallback failed: cb=%+v err=%v", cb, err)
	}

	bal, err := a.QueryBalance(context.Background(), cred, adapter.BalanceRequest{Currency: "USD"})
	if err != nil || !bal.Total.Equal(bal.Available) {
		t.Fatalf("QueryBalance failed: bal=%+v err=%v", bal, err)
	}
}

// TestHTTPClientHelpersAndSecurityGuards 验证公共 HTTP 工具的代理校验、5xx/超时 UNKNOWN 判定、
// 敏感请求头/报文脱敏、大字段截断、CIDR 白名单校验及通用 JSON Map 精度安全解码。
func TestHTTPClientHelpersAndSecurityGuards(t *testing.T) {
	// 1. 代理协议校验
	if _, err := adapter.NewHTTPClient(5*time.Second, "http://127.0.0.1:8080"); err != nil {
		t.Fatalf("expected valid http proxy, got err=%v", err)
	}
	if _, err := adapter.NewHTTPClient(5*time.Second, "socks5://127.0.0.1:1080"); err != nil {
		t.Fatalf("expected valid socks5 proxy, got err=%v", err)
	}
	if _, err := adapter.NewHTTPClient(5*time.Second, "ftp://127.0.0.1:21"); err == nil {
		t.Fatal("expected unsupported proxy scheme error")
	}

	// 2. 正常 200 响应 + 密钥脱敏 + 超长 Base64 截断
	longB64 := strings.Repeat("A", 1024)
	okClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"ok":true,"secret":"top_secret_val","voucher_base64":"` + longB64 + `"}`)),
			}, nil
		}),
	}
	res, err := adapter.DoJSON(context.Background(), okClient, adapter.JSONRequest{
		URL:     "https://psp.example.com/v1/payout/receipt",
		Headers: map[string]string{"Authorization": "Bearer live_secret_999"},
		Body:    map[string]any{"order_no": "PO001", "api_key": "live_api_key_999"},
	})
	if err != nil {
		t.Fatalf("DoJSON 200 unexpected err: %v", err)
	}
	if res.IsUncertain || res.HTTPStatus != http.StatusOK {
		t.Fatalf("expected certain 200 result, got %+v", res)
	}
	if strings.Contains(res.Transport.MaskedHeaders, "live_secret_999") {
		t.Fatalf("Authorization secret leaked in MaskedHeaders: %s", res.Transport.MaskedHeaders)
	}
	if strings.Contains(res.Transport.MaskedRequest, "live_api_key_999") {
		t.Fatalf("api_key leaked in MaskedRequest: %s", res.Transport.MaskedRequest)
	}
	if strings.Contains(res.Transport.MaskedResponse, "top_secret_val") || !strings.Contains(res.Transport.MaskedResponse, "[TRUNCATED") {
		t.Fatalf("expected MaskedResponse to redact secret and truncate long base64: %s", res.Transport.MaskedResponse)
	}

	// 3. HTTP 503 必须打标 IsUncertain=true（严禁直接判为终态失败）
	err503Client := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusServiceUnavailable,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"msg":"upstream overloaded"}`)),
			}, nil
		}),
	}
	res503, err := adapter.DoJSON(context.Background(), err503Client, adapter.JSONRequest{
		URL: "https://psp.example.com/v1/payout",
	})
	if err != nil || !res503.IsUncertain || res503.HTTPStatus != http.StatusServiceUnavailable {
		t.Fatalf("expected HTTP 503 to set IsUncertain=true, got res=%+v err=%v", res503, err)
	}

	// 4. 网络超时/连接错误必须打标 IsUncertain=true
	timeoutClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return nil, context.DeadlineExceeded
		}),
	}
	resTimeout, err := adapter.DoJSON(context.Background(), timeoutClient, adapter.JSONRequest{
		URL: "https://psp.example.com/v1/payout",
	})
	if !errors.Is(err, context.DeadlineExceeded) || !resTimeout.IsUncertain {
		t.Fatalf("expected timeout to return DeadlineExceeded & IsUncertain=true, got res=%+v err=%v", resTimeout, err)
	}

	// 5. Webhook IP CIDR 白名单校验（支持单 IP、CIDR、带端口与 IPv6）
	if !adapter.VerifyWebhookIP("10.20.30.40", "") {
		t.Fatal("empty whitelist should allow any ip")
	}
	wl := "203.0.113.10, 198.51.100.0/24, 2001:db8::/32"
	if !adapter.VerifyWebhookIP("203.0.113.10:54321", wl) {
		t.Fatal("expected exact IPv4 with port to pass")
	}
	if !adapter.VerifyWebhookIP("198.51.100.88", wl) {
		t.Fatal("expected IPv4 inside CIDR to pass")
	}
	if !adapter.VerifyWebhookIP("2001:db8::1", wl) {
		t.Fatal("expected IPv6 inside CIDR to pass")
	}
	if adapter.VerifyWebhookIP("192.0.2.5", wl) {
		t.Fatal("expected unlisted IP to be rejected")
	}
	if adapter.VerifyWebhookIP("", wl) {
		t.Fatal("expected empty source ip to be rejected when whitelist is set")
	}

	// 6. DecodeJSONMap 保留未知扩展字段与大整数精度
	m, err := adapter.DecodeJSONMap([]byte(`{"orderId":"M1","bigId":9007199254740993123,"future_field":"v2"}`))
	if err != nil {
		t.Fatalf("DecodeJSONMap failed: %v", err)
	}
	if m["future_field"] != "v2" {
		t.Fatalf("expected future_field preserved, got %+v", m)
	}
	if buf := bytes.NewBufferString(m["bigId"].(interface{ String() string }).String()).String(); buf != "9007199254740993123" {
		t.Fatalf("expected exact big int string, got %q", buf)
	}
}
