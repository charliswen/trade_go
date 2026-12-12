package notify_test

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/rsa"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"trade_go/app/notify/dispatcher"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// TestNotifyDispatcherDeliverAndSign 验证商户异步回调投递器的签名头、模拟回调标识、成功回执判定与阶梯退避曲线（纯离线内存 RoundTripper）。
func TestNotifyDispatcherDeliverAndSign(t *testing.T) {
	secret := "test-webhook-secret"
	var gotSig, gotTs, gotNotifyNo, gotMock string
	var gotBody []byte

	cli := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			gotSig = r.Header.Get(dispatcher.HeaderSignature)
			gotTs = r.Header.Get(dispatcher.HeaderTimestamp)
			gotNotifyNo = r.Header.Get(dispatcher.HeaderNotifyNo)
			gotMock = r.Header.Get(dispatcher.HeaderMockCallback)
			gotBody, _ = io.ReadAll(r.Body)
			if r.URL.Path == "/fail" {
				return &http.Response{
					StatusCode: http.StatusInternalServerError,
					Body:       io.NopCloser(bytes.NewBufferString("ERROR")),
					Header:     make(http.Header),
				}, nil
			}
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewBufferString("SUCCESS")),
				Header:     make(http.Header),
			}, nil
		}),
	}

	d := dispatcher.NewHTTPDispatcherWithClient(cli)
	payload := []byte(`{"order_no":"PI_TEST_01","status":"SUCCESS"}`)

	// 1. 正常投递 + 校验 HMAC-SHA256 签名一致性
	res := d.Deliver(context.Background(), dispatcher.DeliverRequest{
		NotifyNo:   "NT_TEST_01",
		EventType:  "PAYIN_SUCCESS",
		TargetURL:  "https://merchant.example/ok",
		SignType:   "HMAC-SHA256",
		SignSecret: secret,
		Payload:    payload,
		TraceID:    "tr-notify-1",
		IsMock:     true,
	})
	if !res.IsSuccess || res.HTTPStatus != 200 || gotMock != "true" {
		t.Fatalf("expected success delivery with X-Mock-Callback=true, got res=%+v mock=%q", res, gotMock)
	}
	expectedSig := dispatcher.SignPayload(secret, gotTs, gotNotifyNo, gotBody)
	if gotSig == "" || gotSig != expectedSig {
		t.Fatalf("signature mismatch: got=%s expected=%s", gotSig, expectedSig)
	}

	// 2. 商户返回 HTTP 500 必须判为失败以触发阶梯退避重试
	failRes := d.Deliver(context.Background(), dispatcher.DeliverRequest{
		NotifyNo:  "NT_TEST_02",
		EventType: "PAYIN_SUCCESS",
		TargetURL: "https://merchant.example/fail",
		Payload:   payload,
	})
	if failRes.IsSuccess || failRes.HTTPStatus != 500 {
		t.Fatalf("expected failed delivery on HTTP 500, got %+v", failRes)
	}

	// 3. 阶梯退避时间单调递增校验
	if dispatcher.NextRetryDelay(1) != 15*time.Second || dispatcher.NextRetryDelay(4) != 5*time.Minute || dispatcher.NextRetryDelay(99) != 2*time.Hour {
		t.Fatalf("unexpected retry schedule: d1=%v d4=%v d99=%v",
			dispatcher.NextRetryDelay(1), dispatcher.NextRetryDelay(4), dispatcher.NextRetryDelay(99))
	}
}

// TestNotifyDispatcherRSA2AndSSRFGuard 验证平台非对称 RSA2 回调回签与验签闭环（消除跨商户共享对称密钥）
// 以及默认 SSRF 策略拦截云元数据与私网地址，绝不发出底层 HTTP 请求。
func TestNotifyDispatcherRSA2AndSSRFGuard(t *testing.T) {
	privKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatalf("generate rsa key: %v", err)
	}

	called := 0
	var gotSignType, gotKeyVer, gotSig, gotTs, gotNo string
	var gotBody []byte
	cli := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			called++
			gotSignType = r.Header.Get(dispatcher.HeaderSignType)
			gotKeyVer = r.Header.Get(dispatcher.HeaderKeyVersion)
			gotSig = r.Header.Get(dispatcher.HeaderSignature)
			gotTs = r.Header.Get(dispatcher.HeaderTimestamp)
			gotNo = r.Header.Get(dispatcher.HeaderNotifyNo)
			gotBody, _ = io.ReadAll(r.Body)
			return &http.Response{
				StatusCode: http.StatusOK,
				Body:       io.NopCloser(bytes.NewBufferString("SUCCESS")),
				Header:     make(http.Header),
			}, nil
		}),
	}
	d := dispatcher.NewHTTPDispatcherWithClient(cli)

	// 1. 平台 RSA2 非对称签名投递 + 公钥验签通过
	payload := []byte(`{"order_no":"PI_RSA2_01","status":"SUCCESS"}`)
	res := d.Deliver(context.Background(), dispatcher.DeliverRequest{
		NotifyNo:      "NT_RSA2_01",
		EventType:     "PAYIN_SUCCESS",
		TargetURL:     "https://merchant.example/rsa-cb",
		SignType:      dispatcher.SignTypeRSA2,
		KeyVersion:    "v2",
		RSAPrivateKey: privKey,
		Payload:       payload,
	})
	if !res.IsSuccess || gotSignType != dispatcher.SignTypeRSA2 || gotKeyVer != "v2" {
		t.Fatalf("expected RSA2 delivery with X-Key-Version=v2, got res=%+v type=%q ver=%q", res, gotSignType, gotKeyVer)
	}
	if err := dispatcher.VerifyPayloadRSA2(&privKey.PublicKey, gotTs, gotNo, gotBody, gotSig); err != nil {
		t.Fatalf("RSA2 signature verification failed: %v", err)
	}
	if err := dispatcher.VerifyPayloadRSA2(&privKey.PublicKey, gotTs, gotNo, []byte(`{"tampered":true}`), gotSig); err == nil {
		t.Fatalf("expected tampered body to fail RSA2 verification")
	}

	// 2. SSRF 目标必须在发起 HTTP 请求前即被阻断，called 计数不增加
	prevCalled := called
	for _, evilURL := range []string{
		"http://169.254.169.254/latest/meta-data/",
		"http://127.0.0.1:18090/livez",
		"https://10.0.0.1/admin",
		"https://localhost/internal",
	} {
		ssrfRes := d.Deliver(context.Background(), dispatcher.DeliverRequest{
			NotifyNo:      "NT_SSRF",
			EventType:     "MOCK_SUCCESS",
			TargetURL:     evilURL,
			RSAPrivateKey: privKey,
			Payload:       payload,
			IsMock:        true,
		})
		if ssrfRes.IsSuccess || ssrfRes.HTTPStatus != 0 || ssrfRes.ResponseBody != "" || !strings.Contains(ssrfRes.ErrorMsg, "httpx:") {
			t.Fatalf("expected SSRF url %q blocked before HTTP call, got %+v", evilURL, ssrfRes)
		}
	}
	if called != prevCalled {
		t.Fatalf("expected zero HTTP calls for SSRF urls, got %d extra calls", called-prevCalled)
	}
}

// TestResolveAndInferNotifyDomain 验证代收域与代付域物理分表路由规则：
// 代收/退款/预拒付/正式拒付归入 payin，代付归入 payout，提现（biz_type=6）不支持异步回调。
func TestResolveAndInferNotifyDomain(t *testing.T) {
	payinTypes := []int32{
		dispatcher.BizTypePayin,
		dispatcher.BizTypeRefund,
		dispatcher.BizTypePreDispute,
		dispatcher.BizTypeDispute,
	}
	for _, bt := range payinTypes {
		dom, ok := dispatcher.ResolveDomainByBizType(bt)
		if !ok || dom != dispatcher.BizDomainPayin {
			t.Fatalf("expected biz_type=%d -> payin, got (%q, %v)", bt, dom, ok)
		}
	}

	if dom, ok := dispatcher.ResolveDomainByBizType(dispatcher.BizTypePayout); !ok || dom != dispatcher.BizDomainPayout {
		t.Fatalf("expected biz_type=2 -> payout, got (%q, %v)", dom, ok)
	}
	for _, invalid := range []int32{0, 6, 99} {
		if dom, ok := dispatcher.ResolveDomainByBizType(invalid); ok || dom != "" {
			t.Fatalf("expected unsupported biz_type=%d rejected, got (%q, %v)", invalid, dom, ok)
		}
	}

	cases := []struct {
		notifyNo string
		orderNo  string
		want     string
	}{
		{"NI2612120001", "", dispatcher.BizDomainPayin},
		{"NO2612120001", "", dispatcher.BizDomainPayout},
		{"", "PI2612120001", dispatcher.BizDomainPayin},
		{"", "RF2612120001", dispatcher.BizDomainPayin},
		{"", "PD2612120001", dispatcher.BizDomainPayin},
		{"", "CB2612120001", dispatcher.BizDomainPayin},
		{"", "PO2612120001", dispatcher.BizDomainPayout},
		{"NT2612120001", "", ""},
		{"", "", ""},
	}
	for _, tc := range cases {
		if got := dispatcher.InferDomainFromRef(tc.notifyNo, tc.orderNo); got != tc.want {
			t.Fatalf("InferDomainFromRef(%q, %q) = %q, want %q", tc.notifyNo, tc.orderNo, got, tc.want)
		}
	}
}
