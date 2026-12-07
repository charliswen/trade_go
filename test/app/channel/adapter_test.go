package channel_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/charliswen/trade_go/app/channel/adapter"
	"github.com/charliswen/trade_go/app/channel/adapter/impls/sandbox"
	"github.com/charliswen/trade_go/pkg/crypto"
	"github.com/charliswen/trade_go/pkg/httpx"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) {
	return f(req)
}

// extendedStubAdapter 仅用于单元测试验证 Registry 对 PreauthAdapter / ReconcileAdapter 扩展接口的发现与排序。
type extendedStubAdapter struct {
	code string
}

func (s *extendedStubAdapter) Code() string { return s.code }
func (s *extendedStubAdapter) Metadata() adapter.ChannelMetadata {
	return adapter.ChannelMetadata{Code: s.code, Name: "Extended Stub"}
}
func (s *extendedStubAdapter) CreatePayin(context.Context, adapter.AccountCredentials, adapter.PayinRequest) (*adapter.PayinResponse, error) {
	return nil, adapter.ErrNotSupported
}
func (s *extendedStubAdapter) QueryPayin(context.Context, adapter.AccountCredentials, adapter.QueryPayinRequest) (*adapter.PayinResponse, error) {
	return nil, adapter.ErrNotSupported
}
func (s *extendedStubAdapter) CreateRefund(context.Context, adapter.AccountCredentials, adapter.RefundRequest) (*adapter.RefundResponse, error) {
	return nil, adapter.ErrNotSupported
}
func (s *extendedStubAdapter) QueryRefund(context.Context, adapter.AccountCredentials, adapter.QueryRefundRequest) (*adapter.RefundResponse, error) {
	return nil, adapter.ErrNotSupported
}
func (s *extendedStubAdapter) CreatePayout(context.Context, adapter.AccountCredentials, adapter.PayoutRequest) (*adapter.PayoutResponse, error) {
	return nil, adapter.ErrNotSupported
}
func (s *extendedStubAdapter) QueryPayout(context.Context, adapter.AccountCredentials, adapter.QueryPayoutRequest) (*adapter.PayoutResponse, error) {
	return nil, adapter.ErrNotSupported
}
func (s *extendedStubAdapter) CancelPayout(context.Context, adapter.AccountCredentials, adapter.CancelPayoutRequest) (*adapter.CancelPayoutResponse, error) {
	return nil, adapter.ErrNotSupported
}
func (s *extendedStubAdapter) GetPayoutReceipt(context.Context, adapter.AccountCredentials, adapter.PayoutReceiptRequest) (*adapter.PayoutReceiptResponse, error) {
	return nil, adapter.ErrNotSupported
}
func (s *extendedStubAdapter) ParseCallback(context.Context, adapter.AccountCredentials, adapter.CallbackRequest) (*adapter.CallbackResult, error) {
	return nil, adapter.ErrNotSupported
}
func (s *extendedStubAdapter) QueryBalance(context.Context, adapter.AccountCredentials, adapter.BalanceRequest) (*adapter.BalanceResponse, error) {
	return nil, adapter.ErrNotSupported
}
func (s *extendedStubAdapter) CapturePayin(context.Context, adapter.AccountCredentials, adapter.CaptureRequest) (*adapter.PayinResponse, error) {
	return nil, adapter.ErrNotSupported
}
func (s *extendedStubAdapter) VoidPayin(context.Context, adapter.AccountCredentials, adapter.VoidRequest) (*adapter.PayinResponse, error) {
	return nil, adapter.ErrNotSupported
}
func (s *extendedStubAdapter) DownloadBill(context.Context, adapter.AccountCredentials, adapter.BillRequest) (*adapter.BillResponse, error) {
	return nil, adapter.ErrNotSupported
}

// TestRegistryCapabilitiesAndSandboxRegistration 验证适配器注册表的防重注册、元数据列表字典序排序、
// 大小写不敏感查找，以及基础适配器与 Preauth/Reconcile 扩展接口的能力发现。
func TestRegistryCapabilitiesAndSandboxRegistration(t *testing.T) {
	reg := adapter.NewRegistry()
	if err := reg.Register(nil); err == nil {
		t.Fatal("expected error for nil adapter")
	}
	if err := reg.Register(&extendedStubAdapter{code: "alpha_psp"}); err != nil {
		t.Fatalf("Register alpha_psp: %v", err)
	}
	if err := reg.Register(&extendedStubAdapter{code: "alpha_psp"}); err == nil {
		t.Fatal("expected duplicate registration error")
	}
	if err := reg.Register(sandbox.New()); err != nil {
		t.Fatalf("Register sandbox: %v", err)
	}

	metas := reg.ListMetadata()
	if len(metas) != 2 || metas[0].Code != "alpha_psp" || metas[1].Code != sandbox.AdapterCode {
		t.Fatalf("unexpected sorted metadata list: %+v", metas)
	}

	// alpha_psp 实现 Preauth/Reconcile 扩展接口，sandbox 为轻量基础沙盒
	if _, ok := reg.GetPreauth("ALPHA_PSP"); !ok {
		t.Fatal("expected alpha_psp to implement PreauthAdapter")
	}
	if _, ok := reg.GetReconcile("alpha_psp"); !ok {
		t.Fatal("expected alpha_psp to implement ReconcileAdapter")
	}
	if _, ok := reg.GetPreauth(sandbox.AdapterCode); ok {
		t.Fatal("sandbox should not implement PreauthAdapter")
	}
	if _, ok := reg.Get("SANDBOX"); !ok {
		t.Fatal("expected case-insensitive lookup to find sandbox")
	}
}

// TestConfigSchemaValidationSplitAndAEADRoundTrip 验证通道 ConfigSchema 必填项校验、
// 敏感/非敏感字段自动拆分，以及经 VersionedAEAD（AES-256-GCM）加解密闭环还原。
func TestConfigSchemaValidationSplitAndAEADRoundTrip(t *testing.T) {
	schema := []adapter.ConfigFieldSpec{
		{Key: "merchant_id", Name: "商户号", FieldType: adapter.FieldTypeText, Required: true, Secret: false},
		{Key: "api_key", Name: "API 密钥", FieldType: adapter.FieldTypePassword, Required: true, Secret: true},
		{Key: "timeout_sec", Name: "超时秒数", FieldType: adapter.FieldTypeInt, DefaultValue: "15", Secret: false},
		{Key: "enable_3ds", Name: "启用 3DS", FieldType: adapter.FieldTypeBool, DefaultValue: "false", Secret: false},
	}

	// 缺少必填 api_key 必须报错
	if _, _, err := adapter.ValidateAndSplitConfig(schema, map[string]any{"merchant_id": "M001"}); err == nil {
		t.Fatal("expected validation error when required secret api_key is missing")
	}

	secretJSON, extraJSON, err := adapter.ValidateAndSplitConfig(schema, map[string]any{
		"merchant_id": "M001",
		"api_key":     "live_sk_123456",
		"timeout_sec": "30",
		"enable_3ds":  "true",
	})
	if err != nil {
		t.Fatalf("ValidateAndSplitConfig failed: %v", err)
	}
	if strings.Contains(string(extraJSON), "live_sk_123456") {
		t.Fatalf("secret api_key leaked into extraJSON: %s", extraJSON)
	}
	if !strings.Contains(string(secretJSON), "live_sk_123456") {
		t.Fatalf("expected api_key in secretJSON: %s", secretJSON)
	}

	aead, err := crypto.NewVersionedAEAD("v1", map[string][]byte{
		"v1": bytes.Repeat([]byte{0x42}, 32),
	})
	if err != nil {
		t.Fatalf("NewVersionedAEAD: %v", err)
	}
	cipherText, err := aead.Encrypt(secretJSON)
	if err != nil || !strings.HasPrefix(cipherText, "v1:") || strings.Contains(cipherText, "live_sk_123456") {
		t.Fatalf("Encrypt failed or leaked plaintext: cipher=%q err=%v", cipherText, err)
	}
	plain, err := aead.Decrypt(cipherText)
	if err != nil {
		t.Fatalf("Decrypt: %v", err)
	}
	if !strings.Contains(string(plain), "live_sk_123456") || !strings.Contains(string(extraJSON), "M001") {
		t.Fatalf("unexpected decrypted/extra config: plain=%s extra=%s", plain, extraJSON)
	}
}

// TestTransportMetaFromHTTP 验证通道层直接复用 pkg/httpx 后，TransportMetaFromHTTP 能准确映射耗时、状态码与脱敏审计报文。
func TestTransportMetaFromHTTP(t *testing.T) {
	okClient := &http.Client{
		Transport: roundTripFunc(func(req *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"ok":true,"secret":"top_secret_val"}`)),
			}, nil
		}),
	}
	res, err := httpx.DoJSON(context.Background(), okClient, http.MethodPost,
		"https://psp.example.com/v1/payout",
		map[string]string{"Authorization": "Bearer live_secret_999"},
		map[string]any{"order_no": "PO001", "api_key": "live_api_key_999"},
	)
	if err != nil {
		t.Fatalf("httpx.DoJSON unexpected err: %v", err)
	}

	meta := adapter.TransportMetaFromHTTP(res, "")
	if meta.HTTPStatus != http.StatusOK || meta.Endpoint != "/v1/payout" {
		t.Fatalf("unexpected TransportMeta: %+v", meta)
	}
	if strings.Contains(meta.MaskedHeaders, "live_secret_999") ||
		strings.Contains(meta.MaskedRequest, "live_api_key_999") ||
		strings.Contains(meta.MaskedResponse, "top_secret_val") {
		t.Fatalf("sensitive value leaked in TransportMeta: %+v", meta)
	}

	emptyMeta := adapter.TransportMetaFromHTTP(nil, "/fallback")
	if emptyMeta.Endpoint != "/fallback" || emptyMeta.HTTPStatus != 0 {
		t.Fatalf("unexpected nil-response TransportMeta: %+v", emptyMeta)
	}
}
