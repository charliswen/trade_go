package domain

import "fmt"

// BusinessPermissions 表示代收、代付和提现三个独立开关。
type BusinessPermissions struct {
	Payin    bool
	Payout   bool
	Withdraw bool
}

// CurrencyPermission 表示一个开通币种的业务开关。
type CurrencyPermission struct {
	Currency string
	BusinessPermissions
}

// NormalizeCurrencyPermissions 校验币种、按首次出现的顺序去重，重复时保留首条配置。
func NormalizeCurrencyPermissions(input []CurrencyPermission) ([]CurrencyPermission, error) {
	normalized := make([]CurrencyPermission, 0, len(input))
	seen := make(map[string]struct{}, len(input))
	for _, permission := range input {
		currencies, err := NormalizeCurrencies([]string{permission.Currency})
		if err != nil {
			return nil, err
		}
		if len(currencies) == 0 {
			return nil, fmt.Errorf("currency is required in currency_permissions")
		}
		permission.Currency = currencies[0]
		if _, ok := seen[permission.Currency]; ok {
			continue
		}
		seen[permission.Currency] = struct{}{}
		normalized = append(normalized, permission)
	}
	return normalized, nil
}

// AggregateCurrencyPermissions 从开通币种分别汇总三个商户总开关。
func AggregateCurrencyPermissions(permissions []CurrencyPermission) (result BusinessPermissions) {
	for _, permission := range permissions {
		result.Payin = result.Payin || permission.Payin
		result.Payout = result.Payout || permission.Payout
		result.Withdraw = result.Withdraw || permission.Withdraw
	}
	return result
}
