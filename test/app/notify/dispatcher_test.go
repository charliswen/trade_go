package notify_test

import (
	"bytes"
	"context"
	"io"
	"net/http"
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
