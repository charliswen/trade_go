package channel_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/charliswen/trade_go/app/channel/adapter"
	"github.com/charliswen/trade_go/app/channel/adapter/mock"
)

// TestRegistryAndMockAdapter 验证上游渠道适配器注册表的防重注册、大小写不敏感查找，
// 以及 mock_psp 模拟适配器的代收下单与 Webhook 回调解析流程。
func TestRegistryAndMockAdapter(t *testing.T) {
	reg := adapter.NewRegistry()
	if err := reg.Register(mock.New()); err != nil {
		t.Fatalf("Register: %v", err)
	}
	if err := reg.Register(mock.New()); err == nil {
		t.Fatal("expected duplicate registration error")
	}

	a, ok := reg.Get("MOCK_PSP")
	if !ok {
		t.Fatal("expected case-insensitive lookup to find mock_psp")
	}

	resp, err := a.CreatePayin(context.Background(), adapter.AccountCredentials{ChannelCode: "mock_psp"}, adapter.PayinRequest{
		OrderNo:  "PI2612010001",
		Currency: "USD",
		Amount:   decimal.NewFromInt(100),
	})
	if err != nil || resp.Status != adapter.StatusPending {
		t.Fatalf("CreatePayin failed: resp=%+v err=%v", resp, err)
	}

	cb, err := a.ParseCallback(context.Background(), adapter.AccountCredentials{}, http.Header{}, []byte(`{"biz_type":1,"order_no":"PI2612010001","channel_order_no":"MOCK_PI_PI2612010001","status":"SUCCESS","amount":"100.00","currency":"USD"}`))
	if err != nil || cb.Status != adapter.StatusSuccess || cb.AckBody != "SUCCESS" {
		t.Fatalf("ParseCallback failed: cb=%+v err=%v", cb, err)
	}
}
