package httpx_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"trade_go/pkg/httpx"
)

type rtFunc func(*http.Request) (*http.Response, error)

func (f rtFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestHTTPXJSONFormAndBinaryDownload 验证通用 HTTP 客户端的 JSON 请求脱敏、Form 表单提交、
// 二进制文件流下载（含 RFC 5987 文件名解析）及 5xx/429 不确定态判定。
func TestHTTPXJSONFormAndBinaryDownload(t *testing.T) {
	ctx := context.Background()

	// 1. 代理协议校验
	if _, err := httpx.NewClient(5*time.Second, "socks5://127.0.0.1:1080"); err != nil {
		t.Fatalf("expected valid socks5 proxy: %v", err)
	}
	if _, err := httpx.NewClient(5*time.Second, "gopher://127.0.0.1:70"); err == nil {
		t.Fatal("expected error for unsupported proxy scheme")
	}

	// 2. Form 表单提交 + 敏感键脱敏
	var gotFormBody, gotCT string
	formClient := &http.Client{
		Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
			b, _ := io.ReadAll(r.Body)
			gotFormBody = string(b)
			gotCT = r.Header.Get("Content-Type")
			return &http.Response{
				StatusCode: http.StatusOK,
				Header:     http.Header{"Content-Type": []string{"application/json"}},
				Body:       io.NopCloser(strings.NewReader(`{"code":"00","msg":"ok"}`)),
			}, nil
		}),
	}
	form := url.Values{}
	form.Set("order_no", "PI001")
	form.Set("secret", "form_secret_123")
	formResp, err := httpx.DoForm(ctx, formClient, http.MethodPost, "https://psp.example.com/pay", map[string]string{
		"X-Api-Key": "header_secret_456",
	}, form)
	if err != nil || formResp.StatusCode != http.StatusOK {
		t.Fatalf("DoForm failed: resp=%+v err=%v", formResp, err)
	}
	if !strings.Contains(gotCT, "application/x-www-form-urlencoded") || !strings.Contains(gotFormBody, "order_no=PI001") {
		t.Fatalf("unexpected form request: ct=%q body=%q", gotCT, gotFormBody)
	}
	if strings.Contains(formResp.MaskedRequest, "form_secret_123") || strings.Contains(formResp.MaskedHeaders, "header_secret_456") {
		t.Fatalf("secret leaked in form audit logs: headers=%s req=%s", formResp.MaskedHeaders, formResp.MaskedRequest)
	}

	// 3. 二进制 PDF/ZIP 下载 + RFC 5987 Content-Disposition 文件名解析
	pdfPayload := []byte("%PDF-1.4\nbinary_content_here")
	binClient := &http.Client{
		Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusOK,
				Header: http.Header{
					"Content-Type":        []string{"application/zip"},
					"Content-Disposition": []string{"attachment;filename*=UTF-8''vouchers_20261202.zip"},
				},
				Body: io.NopCloser(bytes.NewReader(pdfPayload)),
			}, nil
		}),
	}
	binResp, err := httpx.DownloadBinary(ctx, binClient, http.MethodPost, "https://psp.example.com/voucher/pdf", nil, map[string]any{"orderNos": []string{"PO1"}})
	if err != nil {
		t.Fatalf("DownloadBinary failed: %v", err)
	}
	if !bytes.Equal(binResp.Body, pdfPayload) || binResp.FileName != "vouchers_20261202.zip" {
		t.Fatalf("unexpected binary response: file=%q len=%d", binResp.FileName, len(binResp.Body))
	}
	if !strings.HasPrefix(binResp.MaskedResponse, "[BINARY ") {
		t.Fatalf("expected compact binary summary in MaskedResponse, got %q", binResp.MaskedResponse)
	}

	// 4. HTTP 429 限流应打标 IsUncertain=true
	limitClient := &http.Client{
		Transport: rtFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{
				StatusCode: http.StatusTooManyRequests,
				Header:     make(http.Header),
				Body:       io.NopCloser(strings.NewReader(`{"error":"rate_limited"}`)),
			}, nil
		}),
	}
	res429, err := httpx.DoJSON(ctx, limitClient, http.MethodPost, "https://psp.example.com/payout", nil, map[string]any{"order_no": "PO1"})
	if err != nil || !res429.IsUncertain {
		t.Fatalf("expected HTTP 429 to set IsUncertain=true, got res=%+v err=%v", res429, err)
	}
}

// TestMaskJSONBytesPCIPAN 验证 httpx.MaskJSONBytes 对非 JSON 异常文本及 JSON 数组中的明文 Luhn 卡号均能兜底脱敏。
func TestMaskJSONBytesPCIPAN(t *testing.T) {
	rawText := []byte("<html>502 Bad Gateway card=4242 4242 4242 4242</html>")
	maskedText := httpx.MaskJSONBytes(rawText)
	if strings.Contains(maskedText, "4242 4242 4242 4242") || !strings.Contains(maskedText, "424242******4242") {
		t.Fatalf("expected non-JSON plaintext PAN masked, got %q", maskedText)
	}

	rawArr := []byte(`[{"note":"card 4111111111111111","cvv":"999"}]`)
	maskedArr := httpx.MaskJSONBytes(rawArr)
	if strings.Contains(maskedArr, "4111111111111111") || strings.Contains(maskedArr, "999") {
		t.Fatalf("expected JSON array PAN and cvv masked, got %q", maskedArr)
	}
	if !strings.Contains(maskedArr, "411111******1111") || !strings.Contains(maskedArr, "[REDACTED]") {
		t.Fatalf("unexpected JSON array masked output: %q", maskedArr)
	}
}
