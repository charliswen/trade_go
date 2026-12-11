package adminapi_test

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/admin_api/svc"
	channelpb "trade_go/app/channel/rpc/pb"
	ledgerpb "trade_go/app/ledger/rpc/pb"
	merchantpb "trade_go/app/merchant/rpc/pb"
	payinpb "trade_go/app/payin/rpc/pb"
	payoutpb "trade_go/app/payout/rpc/pb"
)

var overviewUnavailable = status.Error(codes.Unavailable, "offline")

type overviewMerchantRPC struct {
	stubMerchantRPC
	items      []*merchantpb.MerchantInfo
	summaryErr error
}

func (s *overviewMerchantRPC) ListMerchants(_ context.Context, in *merchantpb.ListMerchantsReq, _ ...grpc.CallOption) (*merchantpb.ListMerchantsResp, error) {
	s.lastListReq = in
	if s.err != nil {
		return nil, s.err
	}
	return &merchantpb.ListMerchantsResp{Total: int64(len(s.items)), Items: s.items}, nil
}

func (s *overviewMerchantRPC) GetMerchantSummary(_ context.Context, _ *merchantpb.GetMerchantSummaryReq, _ ...grpc.CallOption) (*merchantpb.GetMerchantSummaryResp, error) {
	if s.summaryErr != nil {
		return nil, s.summaryErr
	}
	return &merchantpb.GetMerchantSummaryResp{TotalCount: 5, MerchantCount: 4, AgentCount: 1, KybPendingCount: 1, FirstPendingKybMerchantId: 11}, nil
}

type overviewLedgerRPC struct {
	ledgerpb.LedgerClient
	err error
}

func (s overviewLedgerRPC) ListAccounts(_ context.Context, req *ledgerpb.ListAccountsReq, _ ...grpc.CallOption) (*ledgerpb.ListAccountsResp, error) {
	if s.err != nil {
		return nil, s.err
	}
	if req.Currency == "USD" {
		switch req.OwnerType {
		case 1:
			if req.Page == 1 {
				items := make([]*ledgerpb.AccountInfo, req.PageSize)
				for i := range items {
					items[i] = &ledgerpb.AccountInfo{AvailableBalance: "0.000001", AdvanceBalance: "0.01", RollingReserveBalance: "0.02"}
				}
				return &ledgerpb.ListAccountsResp{Total: req.PageSize + 1, Items: items}, nil
			}
			return &ledgerpb.ListAccountsResp{Total: req.PageSize + 1, Items: []*ledgerpb.AccountInfo{{AvailableBalance: "90071992547409.123456", FixedReserveBalance: "1.50"}}}, nil
		case 2:
			return &ledgerpb.ListAccountsResp{Total: 1, Items: []*ledgerpb.AccountInfo{{AvailableBalance: "0.3", AdvanceBalance: "3", RollingReserveBalance: "1.51"}}}, nil
		}
	}
	switch {
	case req.OwnerType == 1 && req.OwnerId == 11:
		return &ledgerpb.ListAccountsResp{Total: 4, Items: []*ledgerpb.AccountInfo{
			{Id: 101, Currency: "USD", AvailableBalance: "184250.80", AdvanceBalance: "15000.00", RollingReserveBalance: "90071992547409.123456", FixedReserveBalance: "0.000001", PendingBalance: "12400.00", FrozenBalance: "3200.00", Status: 1},
			{Id: 102, Currency: "EUR"}, {Id: 103, Currency: "BRL"}, {Id: 104, Currency: "CAD"},
		}}, nil
	case req.OwnerType == 2 && req.OwnerId == 12:
		return &ledgerpb.ListAccountsResp{Total: 1, Items: []*ledgerpb.AccountInfo{{Id: 105, Currency: "USD", AvailableBalance: "99.00"}}}, nil
	}
	return nil, status.Error(codes.InvalidArgument, "unexpected owner")
}

func (s overviewLedgerRPC) GetAccountPolicy(_ context.Context, req *ledgerpb.GetAccountPolicyReq, _ ...grpc.CallOption) (*ledgerpb.GetAccountPolicyResp, error) {
	if req.AccountId == 105 {
		return nil, overviewUnavailable
	}
	policy := &ledgerpb.AccountPolicyInfo{}
	switch req.AccountId {
	case 101:
		policy.SettleCycleType, policy.SettleDays = 2, 2
		policy.RollingReserveEnabled, policy.RollingReserveDays = true, 90
		policy.RollingReserveRate, policy.RollingReserveCap, policy.FixedReserveTarget = "0.05", "50000.00", "4500.00"
	case 102:
		policy.SettleCycleType = 1
	case 103:
		policy.SettleCycleType = 3
	default:
		return &ledgerpb.GetAccountPolicyResp{Policy: &ledgerpb.AccountPolicyInfo{SettleCycleType: 3}}, nil
	}
	return &ledgerpb.GetAccountPolicyResp{Exists: true, Policy: policy}, nil
}

type overviewPayinRPC struct {
	payinpb.PayinClient
	err     error
	timeout bool
}

func (s overviewPayinRPC) ListPayinMerchantProducts(ctx context.Context, req *payinpb.ListPayinMerchantProductsReq, _ ...grpc.CallOption) (*payinpb.ListPayinMerchantProductsResp, error) {
	if s.timeout {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	if s.err != nil {
		return nil, s.err
	}
	if req.Status != 1 {
		return nil, status.Error(codes.InvalidArgument, "expected enabled products")
	}
	return &payinpb.ListPayinMerchantProductsResp{Items: []*payinpb.PayinMerchantProductInfo{{Currency: "USD", Status: 1}, {Currency: "USD", Status: 1}}}, nil
}

type overviewPayoutRPC struct {
	payoutpb.PayoutClient
	err error
}

func (s overviewPayoutRPC) ListPayoutMerchantProducts(_ context.Context, req *payoutpb.ListPayoutMerchantProductsReq, _ ...grpc.CallOption) (*payoutpb.ListPayoutMerchantProductsResp, error) {
	if req.Status != 1 {
		return nil, status.Error(codes.InvalidArgument, "expected enabled products")
	}
	return &payoutpb.ListPayoutMerchantProductsResp{}, s.err
}

type overviewChannelRPC struct {
	channelpb.ChannelClient
	err error
}

func (s overviewChannelRPC) ListChannelPolicies(_ context.Context, req *channelpb.ListChannelPoliciesReq, _ ...grpc.CallOption) (*channelpb.ListChannelPoliciesResp, error) {
	if s.err != nil {
		return nil, s.err
	}
	if req.Status != 1 || req.TargetType != 1 || req.TargetId == 0 {
		return nil, status.Error(codes.InvalidArgument, "expected enabled merchant policies")
	}
	return &channelpb.ListChannelPoliciesResp{Items: []*channelpb.ChannelPolicyInfo{
		{PolicyType: 1, Status: 1}, {PolicyType: 2, Status: 1}, {PolicyType: 3, Status: 1}, {PolicyType: 4, Status: 1},
	}}, nil
}

// TestMerchantsOverviewAggregation 验证列表与全库统计相互独立，资金池按主体分页精确求和，账户策略逐币种回填。
func TestMerchantsOverviewAggregation(t *testing.T) {
	merchant := &overviewMerchantRPC{items: []*merchantpb.MerchantInfo{
		{Id: 11, MerchantType: 2, KybStatus: 1, Currencies: []string{"EUR", "USD", "EUR"}, PayinEnabled: true, PayoutEnabled: true, WithdrawEnabled: true},
		{Id: 12, MerchantType: 1, Currencies: []string{"USD"}},
	}}
	rt := buildMerchantTestRouterWithContext(t, &svc.ServiceContext{
		MerchantRpc: merchant, LedgerRpc: overviewLedgerRPC{}, PayinRpc: overviewPayinRPC{},
		PayoutRpc: overviewPayoutRPC{}, ChannelRpc: overviewChannelRPC{},
	})
	rec := performMerchantReq(rt, http.MethodGet, "/v1/merchants/overview?direct_only=true&agent_id=9", "")
	if rec.Code != http.StatusOK || merchant.lastListReq == nil || !merchant.lastListReq.DirectOnly || !merchant.lastListReq.ExcludeReferrer || merchant.lastListReq.AgentId != 9 {
		t.Fatalf("overview query not forwarded: request=%+v response=%d %s", merchant.lastListReq, rec.Code, rec.Body)
	}
	var got struct {
		Total int
		Items []struct {
			Merchant struct {
				KybStatus int `json:"kyb_status"`
			}
			Balances     []map[string]json.RawMessage
			Capabilities []struct {
				Currency       string
				SettleCycle    string `json:"settle_cycle"`
				Payin          bool   `json:"payin_enabled"`
				Payout         bool   `json:"payout_enabled"`
				Withdraw       bool   `json:"withdraw_enabled"`
				ReserveEnabled bool   `json:"rolling_reserve_enabled"`
				ReserveRate    string `json:"rolling_reserve_rate"`
				ReserveDays    int    `json:"rolling_reserve_days"`
				ReserveCap     string `json:"rolling_reserve_cap"`
				FixedTarget    string `json:"fixed_reserve_target"`
			} `json:"currency_capabilities"`
			PayinCount   int `json:"payin_product_count"`
			PayoutCount  int `json:"payout_product_count"`
			ChannelCount int `json:"exclusive_channel_count"`
		}
		Summary  map[string]json.RawMessage
		Degraded []string `json:"degraded_sources"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if got.Total != 2 || len(got.Items) != 2 || !reflect.DeepEqual(got.Degraded, []string{"ledger"}) {
		t.Fatalf("unexpected overview: %s", rec.Body)
	}
	assertOverviewFields(t, got.Summary, map[string]string{
		"total_count": "5", "risk_count": "0", "first_pending_kyb_merchant_id": "11",
		"usd_available_total": `"90071992547409.423656"`, "usd_advance_total": `"5.00"`, "usd_reserve_total": `"7.01"`, "usd_pool_ready": "true",
	})
	m, a := got.Items[0], got.Items[1]
	if m.Merchant.KybStatus != 1 || m.PayinCount != 2 || m.PayoutCount != 0 || m.ChannelCount != 2 ||
		len(m.Balances) != 4 || len(a.Balances) != 1 || len(a.Capabilities) != 1 || len(m.Capabilities) != 4 {
		t.Fatalf("unexpected item data: %s", rec.Body)
	}
	assertOverviewFields(t, m.Balances[0], map[string]string{
		"currency": `"USD"`, "available": `"184250.80"`, "advance": `"15000.00"`, "rolling_reserve": `"90071992547409.123456"`,
		"fixed_reserve": `"0.000001"`, "reserve_total": `"90071992547409.123457"`, "pending": `"12400.00"`, "frozen": `"3200.00"`, "status": "1",
	})
	assertOverviewFields(t, a.Balances[0], map[string]string{"available": `"99.00"`})
	for i, want := range []struct{ currency, cycle string }{{"EUR", "D0"}, {"USD", "T+2"}, {"BRL", "T+0"}, {"CAD", ""}} {
		cap := m.Capabilities[i]
		if cap.Currency != want.currency || cap.SettleCycle != want.cycle ||
			cap.Payin != (want.currency == "USD") || !cap.Payout || !cap.Withdraw {
			t.Errorf("unexpected capability %d: %+v", i, cap)
		}
	}
	usd := m.Capabilities[1]
	if !usd.ReserveEnabled || usd.ReserveRate != "0.05" || usd.ReserveDays != 90 || usd.ReserveCap != "50000.00" || usd.FixedTarget != "4500.00" {
		t.Errorf("unexpected USD policy: %+v", usd)
	}
	if a.Capabilities[0].Payin || a.Capabilities[0].Payout || a.Capabilities[0].Withdraw || a.Capabilities[0].SettleCycle != "" {
		t.Errorf("global switches or policy fallback not respected: %+v", a.Capabilities[0])
	}
}

// TestMerchantsOverviewCurrencyPermissions 验证分币种权限优先，未配置权限的余额币种仍按总开关和产品回退。
func TestMerchantsOverviewCurrencyPermissions(t *testing.T) {
	merchant := &overviewMerchantRPC{items: []*merchantpb.MerchantInfo{
		{
			Id: 11, MerchantType: 2, Currencies: []string{"EUR", "BRL"},
			PayinEnabled: true, PayoutEnabled: true, WithdrawEnabled: true,
			CurrencyPermissions: []*merchantpb.MerchantCurrencyPermission{
				{Currency: "EUR", PayinEnabled: true, WithdrawEnabled: false},
				{Currency: "BRL", PayoutEnabled: true, WithdrawEnabled: true},
			},
		},
		{Id: 12, MerchantType: 1},
	}}
	rt := buildMerchantTestRouterWithContext(t, &svc.ServiceContext{
		MerchantRpc: merchant, LedgerRpc: overviewLedgerRPC{}, PayinRpc: overviewPayinRPC{},
		PayoutRpc: overviewPayoutRPC{}, ChannelRpc: overviewChannelRPC{},
	})
	rec := performMerchantReq(rt, http.MethodGet, "/v1/merchants/overview", "")
	var got struct {
		Items []struct {
			Merchant     map[string]json.RawMessage
			Capabilities []map[string]json.RawMessage `json:"currency_capabilities"`
		}
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if rec.Code != http.StatusOK || len(got.Items) != 2 || len(got.Items[0].Capabilities) != 4 {
		t.Fatalf("unexpected overview: %d %s", rec.Code, rec.Body)
	}
	var rawPermissions []map[string]json.RawMessage
	if err := json.Unmarshal(got.Items[0].Merchant["currency_permissions"], &rawPermissions); err != nil || len(rawPermissions) != 2 {
		t.Fatalf("permissions missing from merchant: %v (%s)", err, rec.Body)
	}
	assertOverviewFields(t, rawPermissions[0], map[string]string{
		"currency": `"EUR"`, "payin_enabled": "true", "payout_enabled": "false", "withdraw_enabled": "false",
	})
	assertOverviewFields(t, got.Items[1].Merchant, map[string]string{"currency_permissions": "[]"})
	for i, want := range []map[string]string{
		{"currency": `"EUR"`, "payin_enabled": "true", "payout_enabled": "false", "withdraw_enabled": "false"},
		{"currency": `"BRL"`, "payin_enabled": "false", "payout_enabled": "true", "withdraw_enabled": "true"},
		{"currency": `"USD"`, "payin_enabled": "true", "payout_enabled": "true", "withdraw_enabled": "true"},
		{"currency": `"CAD"`, "payin_enabled": "false", "payout_enabled": "true", "withdraw_enabled": "true"},
	} {
		assertOverviewFields(t, got.Items[0].Capabilities[i], want)
	}
}

// TestMerchantsOverviewDegradation 验证可选服务失败和超时后仍有列表、回退开关及稳定的 JSON 零值。
func TestMerchantsOverviewDegradation(t *testing.T) {
	merchant := &overviewMerchantRPC{items: []*merchantpb.MerchantInfo{{Id: 11, Currencies: []string{"USD"}, PayinEnabled: true, PayoutEnabled: true}}, summaryErr: overviewUnavailable}
	rt := buildMerchantTestRouterWithContext(t, &svc.ServiceContext{
		MerchantRpc: merchant, LedgerRpc: overviewLedgerRPC{err: overviewUnavailable},
		PayinRpc: overviewPayinRPC{timeout: true}, PayoutRpc: overviewPayoutRPC{err: overviewUnavailable},
		ChannelRpc: overviewChannelRPC{err: overviewUnavailable},
	})
	start := time.Now()
	rec := performMerchantReq(rt, http.MethodGet, "/v1/merchants/overview?merchant_type=3", "")
	if rec.Code != http.StatusOK || time.Since(start) > 4*time.Second || merchant.lastListReq == nil ||
		merchant.lastListReq.MerchantType != 3 || merchant.lastListReq.ExcludeReferrer {
		t.Fatalf("unexpected overview response/query: %+v %d %s", merchant.lastListReq, rec.Code, rec.Body)
	}
	var got struct {
		Items    []map[string]json.RawMessage
		Summary  map[string]json.RawMessage
		Degraded []string `json:"degraded_sources"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Degraded, []string{"channel", "ledger", "merchant_summary", "payin", "payout"}) || len(got.Items) != 1 {
		t.Fatalf("unexpected degraded result: %s", rec.Body)
	}
	assertOverviewFields(t, got.Summary, map[string]string{
		"total_count": "0", "usd_available_total": `"0.00"`, "usd_advance_total": `"0.00"`, "usd_reserve_total": `"0.00"`, "usd_pool_ready": "false",
	})
	assertOverviewFields(t, got.Items[0], map[string]string{"balances": "[]", "payin_product_count": "0", "payout_product_count": "0", "exclusive_channel_count": "0"})
	for _, want := range []string{`"payin_enabled":true`, `"payout_enabled":true`, `"kyb_status":0`, `"groups":[]`} {
		if !strings.Contains(rec.Body.String(), want) {
			t.Errorf("missing %s: %s", want, rec.Body)
		}
	}
}

// TestMerchantsOverviewSlowSourceIsolation 验证代收超时不会占满并发额度或阻塞后一条商户的通道数据。
func TestMerchantsOverviewSlowSourceIsolation(t *testing.T) {
	items := make([]*merchantpb.MerchantInfo, 10)
	for i := range items {
		items[i] = &merchantpb.MerchantInfo{Id: 11, MerchantType: 2, PayinEnabled: true}
	}
	rt := buildMerchantTestRouterWithContext(t, &svc.ServiceContext{
		MerchantRpc: &overviewMerchantRPC{items: items},
		LedgerRpc:   overviewLedgerRPC{}, PayinRpc: overviewPayinRPC{timeout: true},
		PayoutRpc: overviewPayoutRPC{}, ChannelRpc: overviewChannelRPC{},
	})
	rec := performMerchantReq(rt, http.MethodGet, "/v1/merchants/overview", "")
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected status %d: %s", rec.Code, rec.Body)
	}
	var got struct {
		Items    []map[string]json.RawMessage
		Degraded []string `json:"degraded_sources"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Items) != len(items) || !reflect.DeepEqual(got.Degraded, []string{"payin"}) {
		t.Fatalf("slow payin affected other sources: %s", rec.Body)
	}
	for _, item := range got.Items {
		assertOverviewFields(t, item, map[string]string{"payin_product_count": "0", "exclusive_channel_count": "2"})
	}
}

// TestMerchantsOverviewEmptyAndRequiredSource 验证空页仍返回全库指标，只有分页列表失败才走错误映射。
func TestMerchantsOverviewEmptyAndRequiredSource(t *testing.T) {
	for _, tc := range []struct {
		name   string
		err    error
		status int
	}{
		{name: "空页", status: http.StatusOK},
		{name: "列表失败", err: status.Error(codes.InvalidArgument, "invalid query"), status: http.StatusBadRequest},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rt := buildMerchantTestRouterWithContext(t, &svc.ServiceContext{
				MerchantRpc: &overviewMerchantRPC{stubMerchantRPC: stubMerchantRPC{err: tc.err}},
				LedgerRpc:   overviewLedgerRPC{}, PayinRpc: overviewPayinRPC{},
				PayoutRpc: overviewPayoutRPC{}, ChannelRpc: overviewChannelRPC{},
			})
			rec := performMerchantReq(rt, http.MethodGet, "/v1/merchants/overview", "")
			if rec.Code != tc.status {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tc.status, rec.Body)
			}
			if tc.err == nil {
				var got map[string]json.RawMessage
				if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
					t.Fatal(err)
				}
				assertOverviewFields(t, got, map[string]string{"total": "0", "items": "[]", "degraded_sources": "[]"})
			}
		})
	}
}

func assertOverviewFields(t *testing.T, got map[string]json.RawMessage, want map[string]string) {
	t.Helper()
	for key, value := range want {
		if string(got[key]) != value {
			t.Errorf("%s: got %s, want %s", key, got[key], value)
		}
	}
}
