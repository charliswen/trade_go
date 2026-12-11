package handler

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"

	"github.com/shopspring/decimal"

	channelpb "trade_go/app/channel/rpc/pb"
	ledgerpb "trade_go/app/ledger/rpc/pb"
	merchantpb "trade_go/app/merchant/rpc/pb"
	payinpb "trade_go/app/payin/rpc/pb"
	payoutpb "trade_go/app/payout/rpc/pb"
	"trade_go/pkg/dbx"
)

const overviewAccountMaxPages = 10

type overviewUSDPool struct {
	USDAvailableTotal string `json:"usd_available_total"`
	USDAdvanceTotal   string `json:"usd_advance_total"`
	USDReserveTotal   string `json:"usd_reserve_total"`
	USDPoolReady      bool   `json:"usd_pool_ready"`
}

type overviewBalance struct {
	Currency       string `json:"currency"`
	Available      string `json:"available"`
	Advance        string `json:"advance"`
	RollingReserve string `json:"rolling_reserve"`
	FixedReserve   string `json:"fixed_reserve"`
	ReserveTotal   string `json:"reserve_total"`
	Pending        string `json:"pending"`
	Frozen         string `json:"frozen"`
	Status         int32  `json:"status"`
}

// overviewCurrencyPermission 显式区分关闭的开关和未配置权限的币种。
type overviewCurrencyPermission struct {
	Currency        string `json:"currency"`
	PayinEnabled    bool   `json:"payin_enabled"`
	PayoutEnabled   bool   `json:"payout_enabled"`
	WithdrawEnabled bool   `json:"withdraw_enabled"`
}

type overviewCapability struct {
	overviewCurrencyPermission
	SettleCycle           string `json:"settle_cycle"`
	RollingReserveEnabled bool   `json:"rolling_reserve_enabled"`
	RollingReserveRate    string `json:"rolling_reserve_rate"`
	RollingReserveDays    uint32 `json:"rolling_reserve_days"`
	RollingReserveCap     string `json:"rolling_reserve_cap"`
	FixedReserveTarget    string `json:"fixed_reserve_target"`
}

// accounts 仅返回完整分页结果，避免把部分余额当作真实总额。
func (s *overviewSources) accounts(ctx context.Context, ownerType int32, ownerID uint64, currency string, pageSize int64) ([]*ledgerpb.AccountInfo, bool) {
	if s.svcCtx.LedgerRpc == nil {
		return nil, false
	}
	var accounts []*ledgerpb.AccountInfo
	for page := int64(1); page <= overviewAccountMaxPages; page++ {
		resp, ok := fetchOverview(ctx, s, "ledger", func() (*ledgerpb.ListAccountsResp, error) {
			return s.svcCtx.LedgerRpc.ListAccounts(ctx, &ledgerpb.ListAccountsReq{
				Page: page, PageSize: pageSize, OwnerType: ownerType, OwnerId: ownerID, Currency: currency,
			})
		})
		if !ok {
			return nil, false
		}
		accounts = append(accounts, resp.GetItems()...)
		if int64(len(accounts)) >= resp.GetTotal() {
			return accounts, true
		}
		if int64(len(resp.GetItems())) < pageSize {
			break
		}
	}
	s.markDegraded(ctx, "ledger", errors.New("incomplete account pagination"))
	return nil, false
}

func (s *overviewSources) usdPool(ctx context.Context) overviewUSDPool {
	unavailable := overviewUSDPool{USDAvailableTotal: "0.00", USDAdvanceTotal: "0.00", USDReserveTotal: "0.00"}
	available, advance, reserve := decimal.Zero, decimal.Zero, decimal.Zero
	for _, ownerType := range []int32{1, 2} {
		accounts, ok := s.accounts(ctx, ownerType, 0, "USD", dbx.MaxPageSize)
		if !ok {
			return unavailable
		}
		for _, acc := range accounts {
			a, err1 := decimal.NewFromString(overviewLedgerAmount(acc.GetAvailableBalance()))
			b, err2 := decimal.NewFromString(overviewLedgerAmount(acc.GetAdvanceBalance()))
			r, err3 := overviewReserve(acc)
			if err1 != nil || err2 != nil || err3 != nil {
				s.markDegraded(ctx, "ledger", errors.New("invalid USD account balance"))
				return unavailable
			}
			available, advance, reserve = available.Add(a), advance.Add(b), reserve.Add(r)
		}
	}
	return overviewUSDPool{formatOverviewAmount(available), formatOverviewAmount(advance), formatOverviewAmount(reserve), true}
}

func (s *overviewSources) item(ctx context.Context, m *merchantpb.MerchantInfo) merchantOverviewItem {
	item := merchantOverviewItem{
		Merchant: overviewMerchantInfo{
			MerchantInfo: m, KybStatus: m.GetKybStatus(),
			Currencies: append([]string{}, m.GetCurrencies()...), Groups: append([]*merchantpb.MerchantGroupBrief{}, m.GetGroups()...),
			CurrencyPermissions: make([]overviewCurrencyPermission, 0, len(m.GetCurrencyPermissions())),
		},
		Balances:             []overviewBalance{},
		CurrencyCapabilities: []overviewCapability{},
	}
	var tasks sync.WaitGroup
	var policies map[string]*ledgerpb.AccountPolicyInfo
	var payinCurrencies, payoutCurrencies map[string]bool
	tasks.Go(func() {
		item.Balances, policies = s.accountDetails(ctx, m)
	})
	if s.svcCtx.PayinRpc != nil {
		tasks.Go(func() {
			resp, _ := fetchOverview(ctx, s, "payin", func() (*payinpb.ListPayinMerchantProductsResp, error) {
				return s.svcCtx.PayinRpc.ListPayinMerchantProducts(ctx, &payinpb.ListPayinMerchantProductsReq{MerchantId: m.GetId(), Status: 1})
			})
			item.PayinProductCount, payinCurrencies = overviewProducts(resp.GetItems())
		})
	}
	if s.svcCtx.PayoutRpc != nil {
		tasks.Go(func() {
			resp, _ := fetchOverview(ctx, s, "payout", func() (*payoutpb.ListPayoutMerchantProductsResp, error) {
				return s.svcCtx.PayoutRpc.ListPayoutMerchantProducts(ctx, &payoutpb.ListPayoutMerchantProductsReq{MerchantId: m.GetId(), Status: 1})
			})
			item.PayoutProductCount, payoutCurrencies = overviewProducts(resp.GetItems())
		})
	}
	if s.svcCtx.ChannelRpc != nil {
		tasks.Go(func() {
			resp, _ := fetchOverview(ctx, s, "channel", func() (*channelpb.ListChannelPoliciesResp, error) {
				return s.svcCtx.ChannelRpc.ListChannelPolicies(ctx, &channelpb.ListChannelPoliciesReq{TargetType: 1, TargetId: m.GetId(), Status: 1})
			})
			for _, policy := range resp.GetItems() {
				if policy.GetPolicyType() == 1 || policy.GetPolicyType() == 4 {
					item.ExclusiveChannelCount++
				}
			}
		})
	}
	tasks.Wait()

	permissions := make(map[string]overviewCurrencyPermission, len(m.GetCurrencyPermissions()))
	for _, p := range m.GetCurrencyPermissions() {
		ccy := overviewCurrency(p.GetCurrency())
		if _, exists := permissions[ccy]; exists || ccy == "" {
			continue
		}
		entry := overviewCurrencyPermission{
			Currency: ccy, PayinEnabled: p.GetPayinEnabled(), PayoutEnabled: p.GetPayoutEnabled(), WithdrawEnabled: p.GetWithdrawEnabled(),
		}
		permissions[ccy] = entry
		item.Merchant.CurrencyPermissions = append(item.Merchant.CurrencyPermissions, entry)
	}

	seen := make(map[string]bool)
	addCurrency := func(raw string) {
		ccy := overviewCurrency(raw)
		if ccy == "" || seen[ccy] {
			return
		}
		seen[ccy] = true
		policy := policies[ccy]
		permission, configured := permissions[ccy]
		if !configured {
			permission = overviewCurrencyPermission{
				Currency:        ccy,
				PayinEnabled:    m.GetPayinEnabled() && (item.PayinProductCount == 0 || payinCurrencies[ccy]),
				PayoutEnabled:   m.GetPayoutEnabled() && (item.PayoutProductCount == 0 || payoutCurrencies[ccy]),
				WithdrawEnabled: m.GetWithdrawEnabled(),
			}
		}
		item.CurrencyCapabilities = append(item.CurrencyCapabilities, overviewCapability{
			overviewCurrencyPermission: permission,
			SettleCycle:                overviewSettleCycle(policy),
			RollingReserveEnabled:      policy.GetRollingReserveEnabled(),
			RollingReserveRate:         policy.GetRollingReserveRate(),
			RollingReserveDays:         policy.GetRollingReserveDays(),
			RollingReserveCap:          policy.GetRollingReserveCap(),
			FixedReserveTarget:         policy.GetFixedReserveTarget(),
		})
	}
	for _, ccy := range m.GetCurrencies() {
		addCurrency(ccy)
	}
	for _, permission := range item.Merchant.CurrencyPermissions {
		addCurrency(permission.Currency)
	}
	for _, balance := range item.Balances {
		addCurrency(balance.Currency)
	}
	return item
}

// accountDetails 保留可读余额，单个账户策略失败只影响该策略。
func (s *overviewSources) accountDetails(ctx context.Context, m *merchantpb.MerchantInfo) ([]overviewBalance, map[string]*ledgerpb.AccountPolicyInfo) {
	ownerType := int32(1)
	if m.GetMerchantType() == 1 {
		ownerType = 2
	}
	balances := []overviewBalance{}
	accounts, ok := s.accounts(ctx, ownerType, m.GetId(), "", 50)
	if !ok {
		return balances, nil
	}
	for _, acc := range accounts {
		reserve, err := overviewReserve(acc)
		if err != nil {
			s.markDegraded(ctx, "ledger", errors.New("invalid account reserve balance"))
			continue
		}
		balances = append(balances, overviewBalance{
			Currency: overviewCurrency(acc.GetCurrency()), Available: overviewLedgerAmount(acc.GetAvailableBalance()),
			Advance: overviewLedgerAmount(acc.GetAdvanceBalance()), RollingReserve: overviewLedgerAmount(acc.GetRollingReserveBalance()),
			FixedReserve: overviewLedgerAmount(acc.GetFixedReserveBalance()), ReserveTotal: formatOverviewAmount(reserve),
			Pending: overviewLedgerAmount(acc.GetPendingBalance()), Frozen: overviewLedgerAmount(acc.GetFrozenBalance()),
			Status: acc.GetStatus(),
		})
	}

	policies := make([]*ledgerpb.AccountPolicyInfo, len(accounts))
	overviewForEach(len(accounts), func(i int) {
		resp, _ := fetchOverview(ctx, s, "ledger", func() (*ledgerpb.GetAccountPolicyResp, error) {
			return s.svcCtx.LedgerRpc.GetAccountPolicy(ctx, &ledgerpb.GetAccountPolicyReq{AccountId: accounts[i].GetId()})
		})
		if resp.GetExists() {
			policies[i] = resp.GetPolicy()
		}
	})

	byCurrency := make(map[string]*ledgerpb.AccountPolicyInfo)
	for i, policy := range policies {
		ccy := overviewCurrency(accounts[i].GetCurrency())
		if policy != nil && byCurrency[ccy] == nil {
			byCurrency[ccy] = policy
		}
	}
	return balances, byCurrency
}

func overviewProducts[T interface{ GetCurrency() string }](items []T) (int, map[string]bool) {
	currencies := make(map[string]bool)
	for _, item := range items {
		currencies[overviewCurrency(item.GetCurrency())] = true
	}
	return len(items), currencies
}

func overviewCurrency(value string) string {
	return strings.ToUpper(strings.TrimSpace(value))
}

func overviewSettleCycle(policy *ledgerpb.AccountPolicyInfo) string {
	switch policy.GetSettleCycleType() {
	case 1:
		return fmt.Sprintf("D%d", policy.GetSettleDays())
	case 2:
		return fmt.Sprintf("T+%d", policy.GetSettleDays())
	case 3:
		return "T+0"
	default:
		return ""
	}
}

func overviewLedgerAmount(value string) string {
	if value == "" {
		return "0.00"
	}
	return value
}

func overviewReserve(acc *ledgerpb.AccountInfo) (decimal.Decimal, error) {
	rolling, err := decimal.NewFromString(overviewLedgerAmount(acc.GetRollingReserveBalance()))
	if err != nil {
		return decimal.Zero, err
	}
	fixed, err := decimal.NewFromString(overviewLedgerAmount(acc.GetFixedReserveBalance()))
	if err != nil {
		return decimal.Zero, err
	}
	return rolling.Add(fixed), nil
}

// formatOverviewAmount 至少保留两位小数，账本精度高于两位时不舍入。
func formatOverviewAmount(amount decimal.Decimal) string {
	value := amount.String()
	_, fraction, _ := strings.Cut(value, ".")
	if len(fraction) < 2 {
		return amount.StringFixed(2)
	}
	return value
}
