package merchant_test

import (
	"reflect"
	"testing"

	"trade_go/app/merchant/domain"
)

// TestNormalizeAndAggregateCurrencyPermissions 验证币种保序去重、首条配置优先，并按各项开关独立取并集。
func TestNormalizeAndAggregateCurrencyPermissions(t *testing.T) {
	input := []domain.CurrencyPermission{
		{Currency: " usd ", BusinessPermissions: domain.BusinessPermissions{Payin: true}},
		{Currency: "USD", BusinessPermissions: domain.BusinessPermissions{Payout: true}},
		{Currency: "brl", BusinessPermissions: domain.BusinessPermissions{Withdraw: true}},
		{Currency: "eUr"},
	}
	got, err := domain.NormalizeCurrencyPermissions(input)
	want := []domain.CurrencyPermission{
		{Currency: "USD", BusinessPermissions: input[0].BusinessPermissions},
		{Currency: "BRL", BusinessPermissions: input[2].BusinessPermissions},
		{Currency: "EUR"},
	}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("normalized permissions = %+v, %v, want %+v", got, err, want)
	}
	if agg := domain.AggregateCurrencyPermissions(got); agg != (domain.BusinessPermissions{Payin: true, Withdraw: true}) {
		t.Fatalf("unexpected aggregate: %+v", agg)
	}
	if agg := domain.AggregateCurrencyPermissions([]domain.CurrencyPermission{{Currency: "USD"}}); agg != (domain.BusinessPermissions{}) {
		t.Fatalf("all-disabled currency produced nonzero aggregate: %+v", agg)
	}
	if agg := domain.AggregateCurrencyPermissions([]domain.CurrencyPermission{{Currency: "USD", BusinessPermissions: domain.BusinessPermissions{Payout: true}}}); agg != (domain.BusinessPermissions{Payout: true}) {
		t.Fatalf("payout-only currency produced wrong aggregate: %+v", agg)
	}
}

// TestNormalizeCurrencyPermissionsInvalidCode 验证非法或缺失的币种编码不会被当作可写入的权限。
func TestNormalizeCurrencyPermissionsInvalidCode(t *testing.T) {
	for _, code := range []string{" ", "X", "US-D", "ABCDEFGHIJKLMNOPQ"} {
		_, err := domain.NormalizeCurrencyPermissions([]domain.CurrencyPermission{{Currency: code}})
		if err == nil {
			t.Errorf("expected error for %q", code)
		}
	}
}
