package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/admin_api/perm"
	"trade_go/app/admin_api/svc"
	chpb "trade_go/app/channel/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
)

// channelRoutes 声明渠道与路由域全部后台路由（转发至 channel-rpc）。
func channelRoutes(svcCtx *svc.ServiceContext) []RouteSpec {
	return []RouteSpec{
		{Method: http.MethodGet, Path: "/v1/channels", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listChannelsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: upsertChannelHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/channels/adapters", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listAdapterMetadataHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/channels/accounts", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listChannelAccountsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/accounts", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: upsertChannelAccountHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/channels/accounts/setup", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: getChannelAccountSetupHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/accounts/setup", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: saveChannelAccountSetupHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/channels/products", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listChannelProductsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/products", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: upsertChannelProductHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/channels/policies", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listChannelPoliciesHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/policies/batch", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: batchAssignChannelPoliciesHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/policies/clear", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: clearChannelPoliciesHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/channels/domains", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listChannelDomainsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/domains", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: upsertChannelDomainHandler(svcCtx)},
		{Method: http.MethodDelete, Path: "/v1/channels/domains/:id", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: deleteChannelDomainHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/domains/check", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: checkChannelDomainHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/channels/circuit-rules", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listCircuitRulesHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/circuit-rules", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: upsertCircuitRuleHandler(svcCtx)},
		{Method: http.MethodDelete, Path: "/v1/channels/circuit-rules/:code", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: deleteCircuitRuleHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/circuit-rules/reset", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: resetCircuitStateHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/channels/circuit-states", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listCircuitStatesHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/circuit-states", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: setCircuitStateHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/channels/schedules", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listChannelSchedulesHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/schedules", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: upsertChannelScheduleHandler(svcCtx)},
		{Method: http.MethodDelete, Path: "/v1/channels/schedules/:code", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: deleteChannelScheduleHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/channels/route-rules", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listRouteRulesHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/route-rules", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: upsertRouteRuleHandler(svcCtx)},
		{Method: http.MethodDelete, Path: "/v1/channels/route-rules/:code", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: deleteRouteRuleHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/channels/route-policies", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listRoutePoliciesHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/route-policies", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: upsertRoutePolicyHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/route-policies/simulate", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: simulateRouteHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/route-policies/:code/default", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: setDefaultRoutePolicyHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/route-policies/:code/status", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: toggleRoutePolicyStatusHandler(svcCtx)},
		{Method: http.MethodDelete, Path: "/v1/channels/route-policies/:code", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: deleteRoutePolicyHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/channels/route-policy-bindings", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listRoutePolicyBindingsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/route-policy-bindings", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: saveGroupRouteBindingsHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/channels/error-mappings", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listErrorMappingsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/error-mappings", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: upsertErrorMappingHandler(svcCtx)},
		{Method: http.MethodDelete, Path: "/v1/channels/error-mappings/:id", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: deleteErrorMappingHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/channels/banks", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listChannelBanksHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/banks", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: upsertChannelBankHandler(svcCtx)},
		{Method: http.MethodDelete, Path: "/v1/channels/banks/:id", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: deleteChannelBankHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/channels/cost-rules", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listChannelCostRulesHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/cost-rules", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: upsertChannelCostRuleHandler(svcCtx)},
		{Method: http.MethodDelete, Path: "/v1/channels/cost-rules/:code", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: deleteChannelCostRuleHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/cost-rules/estimate", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: estimateChannelCostHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/channels/balances", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listChannelBalancesHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/balances/refresh", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: refreshChannelBalanceHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/balances/refresh-all", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: refreshAllChannelBalancesHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/balances/alert", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: updateChannelBalanceAlertHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/channels/trade-logs", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listChannelTradeLogsHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/channels/audit-logs", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listChannelAuditLogsHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/channels/routing-events", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listRoutingEventsHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/channels/cost-change-logs", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listCostChangeLogsHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/channels/proxies", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listChannelProxiesHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/proxies", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: upsertChannelProxyHandler(svcCtx)},
		{Method: http.MethodDelete, Path: "/v1/channels/proxies/:name", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: deleteChannelProxyHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/proxies/test", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: testChannelProxyHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/channels/card-bins", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listCardBinsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/card-bins", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: upsertCardBinHandler(svcCtx)},
		{Method: http.MethodDelete, Path: "/v1/channels/card-bins/:id", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: deleteCardBinHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/dictionaries/payment-methods", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: upsertPaymentMethodHandler(svcCtx)},

		// 通道直连拨测与商户全链路测试
		{Method: http.MethodPost, Path: "/v1/channels/test/payin", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: testChannelPayinHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/test/payout", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: testChannelPayoutHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/test/query", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: testChannelQueryHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/test/merchant-payin", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: testMerchantPayinHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/test/merchant-payout", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: testMerchantPayoutHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/test/sandbox-callback", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: sandboxCallbackTestHandler(svcCtx)},
	}
}

// listAdapterMetadataHandler 查询所有已注册上游适配器的能力与配置表单 Schema（GET /v1/channels/adapters），
// 供管理后台前端在新增或编辑通道时动态渲染专属配置项表单。
func listAdapterMetadataHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp, err := svcCtx.ChannelRpc.ListAdapterMetadata(r.Context(), &chpb.ListAdapterMetadataReq{})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list adapter metadata", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listChannelsHandler 处理上游通道分页查询（GET /v1/channels），支持按国家码、币种、状态与关键词筛选。
func listChannelsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListChannels(r.Context(), &chpb.ListChannelsReq{
			Page:        parseInt64(q.Get("page"), 1),
			PageSize:    parseInt64(q.Get("page_size"), 20),
			Status:      int32(parseInt64(q.Get("status"), 0)),
			CountryCode: q.Get("country_code"),
			Keyword:     q.Get("keyword"),
			Currency:    q.Get("currency"),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list channels", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// upsertChannelHandler 新增或更新上游通道主配置（POST /v1/channels），含支持的国家与币种列表。
func upsertChannelHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			ChannelCode              string   `json:"channel_code"`
			ChannelName              string   `json:"channel_name"`
			ChannelType              int32    `json:"channel_type"`
			AdapterCode              string   `json:"adapter_code"`
			SupportedCountries       []string `json:"supported_countries"`
			SupportedCurrencies      []string `json:"supported_currencies"`
			Env                      int32    `json:"env"`
			ApiBaseUrl               string   `json:"api_base_url"`
			CallbackDomain           string   `json:"callback_domain"`
			CallbackToken            string   `json:"callback_token"`
			ReturnDomain             string   `json:"return_domain"`
			CheckoutDomain           string   `json:"checkout_domain"`
			WebhookIpWhitelist       string   `json:"webhook_ip_whitelist"`
			TimeoutMs                int64    `json:"timeout_ms"`
			SupportPartialAutoRefund bool     `json:"support_partial_auto_refund"`
			SyncOrder                bool     `json:"sync_order"`
			CheckBill                bool     `json:"check_bill"`
			CheckBillTime            string   `json:"check_bill_time"`
			Status                   int32    `json:"status"`
			Remark                   string   `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid upsert channel body"))
			return
		}
		resp, err := svcCtx.ChannelRpc.UpsertChannel(r.Context(), &chpb.UpsertChannelReq{
			ChannelCode:              body.ChannelCode,
			ChannelName:              body.ChannelName,
			ChannelType:              body.ChannelType,
			AdapterCode:              body.AdapterCode,
			SupportedCountries:       body.SupportedCountries,
			SupportedCurrencies:      body.SupportedCurrencies,
			Env:                      body.Env,
			ApiBaseUrl:               body.ApiBaseUrl,
			CallbackDomain:           body.CallbackDomain,
			CallbackToken:            body.CallbackToken,
			ReturnDomain:             body.ReturnDomain,
			CheckoutDomain:           body.CheckoutDomain,
			WebhookIpWhitelist:       body.WebhookIpWhitelist,
			TimeoutMs:                body.TimeoutMs,
			SupportPartialAutoRefund: body.SupportPartialAutoRefund,
			SyncOrder:                body.SyncOrder,
			CheckBill:                body.CheckBill,
			CheckBillTime:            body.CheckBillTime,
			Status:                   body.Status,
			Remark:                   body.Remark,
			OperatorId:               operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to upsert channel", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listChannelAccountsHandler 查询通道子商户（MID）列表（GET /v1/channels/accounts），支持多维筛选、分页及余额/额度聚合，严禁返回明文凭据。
func listChannelAccountsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListChannelAccounts(r.Context(), &chpb.ListChannelAccountsReq{
			ChannelCode: q.Get("channel_code"),
			Status:      int32(parseInt64(q.Get("status"), 0)),
			Currency:    q.Get("currency"),
			AdapterCode: q.Get("adapter_code"),
			Keyword:     q.Get("keyword"),
			Page:        parseInt64(q.Get("page"), 0),
			PageSize:    parseInt64(q.Get("page_size"), 0),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list channel accounts", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// upsertChannelAccountHandler 新增或更新通道子商户 MID 配置（POST /v1/channels/accounts），
// 兼容前端传入 JSON 对象 `config` 或字符串 `config_json`。
func upsertChannelAccountHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			AccountCode        string          `json:"account_code"`
			ChannelCode        string          `json:"channel_code"`
			AccountName        string          `json:"account_name"`
			Mid                string          `json:"mid"`
			Config             json.RawMessage `json:"config"`
			ConfigJson         string          `json:"config_json"`
			EgressProxy        string          `json:"egress_proxy"`
			SettlementCurrency     string          `json:"settlement_currency"`
			SettleCycle            string          `json:"settle_cycle"`
			DailyLimit             string          `json:"daily_limit"`
			MonthlyLimit       string          `json:"monthly_limit"`
			LimitCurrency      string          `json:"limit_currency"`
			LimitTimezone      string          `json:"limit_timezone"`
			Weight                int64           `json:"weight"`
			Status                int32           `json:"status"`
			Remark                string          `json:"remark"`
			ProxyPoolId           uint64          `json:"proxy_pool_id"`
			PollingMin            string          `json:"polling_min"`
			PollingMax            string          `json:"polling_max"`
			PollingRoundLimit     string          `json:"polling_round_limit"`
			PollingForceDrain      bool   `json:"polling_force_drain"`
			LinkedPayoutAccountId  uint64 `json:"linked_payout_account_id"`
			SyncOrderEnabled       *bool  `json:"sync_order_enabled"`
			SyncOrderIntervalSec   *int32 `json:"sync_order_interval_sec"`
			SyncBalanceEnabled     *bool  `json:"sync_balance_enabled"`
			SyncBalanceIntervalSec *int32 `json:"sync_balance_interval_sec"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid upsert channel account body"))
			return
		}
		cfgJSON := strings.TrimSpace(body.ConfigJson)
		if cfgJSON == "" && len(body.Config) > 0 && string(body.Config) != "null" {
			cfgJSON = string(body.Config)
		}
		resp, err := svcCtx.ChannelRpc.UpsertChannelAccount(r.Context(), &chpb.UpsertChannelAccountReq{
			AccountCode:           body.AccountCode,
			ChannelCode:           body.ChannelCode,
			AccountName:           body.AccountName,
			Mid:                   body.Mid,
			ConfigJson:            cfgJSON,
			EgressProxy:           body.EgressProxy,
			SettlementCurrency:    body.SettlementCurrency,
			SettleCycle:           body.SettleCycle,
			DailyLimit:            body.DailyLimit,
			MonthlyLimit:          body.MonthlyLimit,
			LimitCurrency:         body.LimitCurrency,
			LimitTimezone:         body.LimitTimezone,
			Weight:                body.Weight,
			Status:                body.Status,
			Remark:                body.Remark,
			OperatorId:            operatorAccountID(ac),
			ProxyPoolId:           body.ProxyPoolId,
			PollingMin:            body.PollingMin,
			PollingMax:            body.PollingMax,
			PollingRoundLimit:     body.PollingRoundLimit,
			PollingForceDrain:      body.PollingForceDrain,
			LinkedPayoutAccountId:  body.LinkedPayoutAccountId,
			SyncOrderEnabled:       body.SyncOrderEnabled,
			SyncOrderIntervalSec:   body.SyncOrderIntervalSec,
			SyncBalanceEnabled:     body.SyncBalanceEnabled,
			SyncBalanceIntervalSec: body.SyncBalanceIntervalSec,
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to upsert channel account", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// getChannelAccountSetupHandler 拉取一页式上游商户配置视图（GET /v1/channels/accounts/setup），
// 传 account_code 回显已有商户及全部开放方式与默认成本，仅传 channel_code 拉取新建表单模板。
func getChannelAccountSetupHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.GetChannelAccountSetup(r.Context(), &chpb.GetChannelAccountSetupReq{
			AccountCode: q.Get("account_code"),
			ChannelCode: q.Get("channel_code"),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to get channel account setup", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// saveChannelAccountSetupHandler 一页式保存上游商户配置（POST /v1/channels/accounts/setup），
// 一次提交同步写入商户 API 凭据（按勾选业务分组动态校验必填）+ 勾选开放的代收/代付方式 + 各方式单笔限额与默认成功交易成本。
func saveChannelAccountSetupHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			AccountCode             string          `json:"account_code"`
			ChannelCode             string          `json:"channel_code"`
			AccountName             string          `json:"account_name"`
			Mid                     string          `json:"mid"`
			Config                  json.RawMessage `json:"config"`
			ConfigJson              string          `json:"config_json"`
			EgressProxy             string          `json:"egress_proxy"`
			SettlementCurrency      string          `json:"settlement_currency"`
			SettleCycle             string          `json:"settle_cycle"`
			ChangeReason            string          `json:"change_reason"`
			DailyLimit              string          `json:"daily_limit"`
			MonthlyLimit            string          `json:"monthly_limit"`
			LimitCurrency           string          `json:"limit_currency"`
			LimitTimezone           string          `json:"limit_timezone"`
			Weight                  int64           `json:"weight"`
			Status                  int32           `json:"status"`
			Remark                  string          `json:"remark"`
			ProxyPoolId             uint64          `json:"proxy_pool_id"`
			PollingMin              string          `json:"polling_min"`
			PollingMax              string          `json:"polling_max"`
			PollingRoundLimit       string          `json:"polling_round_limit"`
			PollingForceDrain       bool            `json:"polling_force_drain"`
			LinkedPayoutAccountId   uint64          `json:"linked_payout_account_id"`
			SyncOrderEnabled        *bool           `json:"sync_order_enabled"`
			SyncOrderIntervalSec    *int32          `json:"sync_order_interval_sec"`
			SyncBalanceEnabled      *bool           `json:"sync_balance_enabled"`
			SyncBalanceIntervalSec  *int32          `json:"sync_balance_interval_sec"`
			DisableUnlistedProducts bool            `json:"disable_unlisted_products"`
			DisableUnlistedBizType  int32           `json:"disable_unlisted_biz_type"`
			ChannelName             string          `json:"channel_name"`
			AdapterCode             string          `json:"adapter_code"`
			ChannelType             int32           `json:"channel_type"`
			Env                     int32           `json:"env"`
			ApiBaseUrl              string          `json:"api_base_url"`
			CallbackDomain          string          `json:"callback_domain"`
			ReturnDomain            string          `json:"return_domain"`
			CheckoutDomain          string          `json:"checkout_domain"`
			WebhookIpWhitelist      string          `json:"webhook_ip_whitelist"`
			SupportedCountries      []string        `json:"supported_countries"`
			SupportedCurrencies     []string        `json:"supported_currencies"`
			Products                []struct {
				ProductCode       string `json:"product_code"`
				ProductName       string `json:"product_name"`
				BizType           int32  `json:"biz_type"`
				MethodCode        string `json:"method_code"`
				CountryCode       string `json:"country_code"`
				Currency          string `json:"currency"`
				ChannelMethodCode string `json:"channel_method_code"`
				IntegrationMode   int32  `json:"integration_mode"`
				MinAmount         string `json:"min_amount"`
				MaxAmount         string `json:"max_amount"`
				DailyLimit        string `json:"daily_limit"`
				FixedAmounts      string `json:"fixed_amounts"`
				Support3Ds        bool   `json:"support_3ds"`
				SupportPreauth    bool   `json:"support_preauth"`
				SupportRefund     bool   `json:"support_refund"`
				SettleDays        int32  `json:"settle_days"`
				Priority          int32  `json:"priority"`
				Weight            int64  `json:"weight"`
				Status            int32  `json:"status"`
				CostCalcMode      int32  `json:"cost_calc_mode"`
				CostRate          string `json:"cost_rate"`
				CostFixedFee      string `json:"cost_fixed_fee"`
				CostMinFee        string `json:"cost_min_fee"`
				CostMaxFee        string `json:"cost_max_fee"`
				CostFeeCurrency   string `json:"cost_fee_currency"`
				FailFixedFee      string `json:"fail_fixed_fee"`
				RebateRate        string `json:"rebate_rate"`
				RebateFixedFee    string `json:"rebate_fixed_fee"`
				ScheduleStartTime string `json:"schedule_start_time"`
				ScheduleEndTime   string `json:"schedule_end_time"`
				ScheduleTimezone  string `json:"schedule_timezone"`
				Remark            string `json:"remark"`
				SyncCostRules     bool   `json:"sync_cost_rules"`
				CostRules         []struct {
					FeeScene    int32  `json:"fee_scene"`
					CalcMode    int32  `json:"calc_mode"`
					Rate        string `json:"rate"`
					FixedFee    string `json:"fixed_fee"`
					MinFee      string `json:"min_fee"`
					MaxFee      string `json:"max_fee"`
					FeeCurrency string `json:"fee_currency"`
					RuleCode    string `json:"rule_code"`
				} `json:"cost_rules"`
			} `json:"products"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid save channel account setup body"))
			return
		}
		cfgJSON := strings.TrimSpace(body.ConfigJson)
		if cfgJSON == "" && len(body.Config) > 0 && string(body.Config) != "null" {
			cfgJSON = string(body.Config)
		}
		prods := make([]*chpb.AccountSetupProductItem, 0, len(body.Products))
		for _, p := range body.Products {
			costRules := make([]*chpb.AccountSetupCostRuleItem, 0, len(p.CostRules))
			for _, cr := range p.CostRules {
				costRules = append(costRules, &chpb.AccountSetupCostRuleItem{
					FeeScene:    cr.FeeScene,
					CalcMode:    cr.CalcMode,
					Rate:        cr.Rate,
					FixedFee:    cr.FixedFee,
					MinFee:      cr.MinFee,
					MaxFee:      cr.MaxFee,
					FeeCurrency: cr.FeeCurrency,
					RuleCode:    cr.RuleCode,
				})
			}
			prods = append(prods, &chpb.AccountSetupProductItem{
				ProductCode:       p.ProductCode,
				ProductName:       p.ProductName,
				BizType:           p.BizType,
				MethodCode:        p.MethodCode,
				CountryCode:       p.CountryCode,
				Currency:          p.Currency,
				ChannelMethodCode: p.ChannelMethodCode,
				IntegrationMode:   p.IntegrationMode,
				MinAmount:         p.MinAmount,
				MaxAmount:         p.MaxAmount,
				DailyLimit:        p.DailyLimit,
				FixedAmounts:      p.FixedAmounts,
				Support_3Ds:       p.Support3Ds,
				SupportPreauth:    p.SupportPreauth,
				SupportRefund:     p.SupportRefund,
				SettleDays:        p.SettleDays,
				Priority:          p.Priority,
				Weight:            p.Weight,
				Status:            p.Status,
				CostCalcMode:      p.CostCalcMode,
				CostRate:          p.CostRate,
				CostFixedFee:      p.CostFixedFee,
				CostMinFee:        p.CostMinFee,
				CostMaxFee:        p.CostMaxFee,
				CostFeeCurrency:   p.CostFeeCurrency,
				FailFixedFee:      p.FailFixedFee,
				RebateRate:        p.RebateRate,
				RebateFixedFee:    p.RebateFixedFee,
				ScheduleStartTime: p.ScheduleStartTime,
				ScheduleEndTime:   p.ScheduleEndTime,
				ScheduleTimezone:  p.ScheduleTimezone,
				Remark:            p.Remark,
				SyncCostRules:     p.SyncCostRules,
				CostRules:         costRules,
			})
		}
		resp, err := svcCtx.ChannelRpc.SaveChannelAccountSetup(r.Context(), &chpb.SaveChannelAccountSetupReq{
			AccountCode:             body.AccountCode,
			ChannelCode:             body.ChannelCode,
			AccountName:             body.AccountName,
			Mid:                     body.Mid,
			ConfigJson:              cfgJSON,
			EgressProxy:             body.EgressProxy,
			SettlementCurrency:      body.SettlementCurrency,
			SettleCycle:             body.SettleCycle,
			ChangeReason:            body.ChangeReason,
			DailyLimit:              body.DailyLimit,
			MonthlyLimit:            body.MonthlyLimit,
			LimitCurrency:           body.LimitCurrency,
			LimitTimezone:           body.LimitTimezone,
			Weight:                  body.Weight,
			Status:                  body.Status,
			Remark:                  body.Remark,
			Products:                prods,
			DisableUnlistedProducts: body.DisableUnlistedProducts,
			DisableUnlistedBizType:  body.DisableUnlistedBizType,
			ChannelName:             body.ChannelName,
			AdapterCode:             body.AdapterCode,
			ChannelType:             body.ChannelType,
			Env:                     body.Env,
			ApiBaseUrl:              body.ApiBaseUrl,
			CallbackDomain:          body.CallbackDomain,
			ReturnDomain:            body.ReturnDomain,
			CheckoutDomain:          body.CheckoutDomain,
			WebhookIpWhitelist:      body.WebhookIpWhitelist,
			SupportedCountries:      body.SupportedCountries,
			SupportedCurrencies:     body.SupportedCurrencies,
			OperatorId:              operatorAccountID(ac),
			ProxyPoolId:             body.ProxyPoolId,
			PollingMin:              body.PollingMin,
			PollingMax:              body.PollingMax,
			PollingRoundLimit:       body.PollingRoundLimit,
			PollingForceDrain:       body.PollingForceDrain,
			LinkedPayoutAccountId:   body.LinkedPayoutAccountId,
			SyncOrderEnabled:        body.SyncOrderEnabled,
			SyncOrderIntervalSec:    body.SyncOrderIntervalSec,
			SyncBalanceEnabled:      body.SyncBalanceEnabled,
			SyncBalanceIntervalSec:  body.SyncBalanceIntervalSec,
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to save channel account setup", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listChannelProductsHandler 查询通道产品档位列表（GET /v1/channels/products），支持按通道/MID/方式/国家/币种筛选。
func listChannelProductsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListChannelProducts(r.Context(), &chpb.ListChannelProductsReq{
			ChannelCode: q.Get("channel_code"),
			AccountCode: q.Get("account_code"),
			BizType:     int32(parseInt64(q.Get("biz_type"), 0)),
			MethodCode:  q.Get("method_code"),
			CountryCode: q.Get("country_code"),
			Currency:    q.Get("currency"),
			Status:      int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list channel products", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// upsertChannelProductHandler 新增或更新通道开通产品档位（POST /v1/channels/products），支持同方式配置多个不同限额档位。
func upsertChannelProductHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			ProductCode       string `json:"product_code"`
			ProductName       string `json:"product_name"`
			AccountCode       string `json:"account_code"`
			BizType           int32  `json:"biz_type"`
			MethodCode        string `json:"method_code"`
			CountryCode       string `json:"country_code"`
			Currency          string `json:"currency"`
			ChannelMethodCode string `json:"channel_method_code"`
			IntegrationMode   int32  `json:"integration_mode"`
			MinAmount         string `json:"min_amount"`
			MaxAmount         string `json:"max_amount"`
			DailyLimit        string `json:"daily_limit"`
			FixedAmounts      string `json:"fixed_amounts"`
			Support3DS        bool   `json:"support_3ds"`
			SupportPreauth    bool   `json:"support_preauth"`
			SupportRefund     bool   `json:"support_refund"`
			SettleDays        int32  `json:"settle_days"`
			Priority          int32  `json:"priority"`
			Weight            int64  `json:"weight"`
			Status            int32  `json:"status"`
			Remark            string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid upsert channel product body"))
			return
		}
		resp, err := svcCtx.ChannelRpc.UpsertChannelProduct(r.Context(), &chpb.UpsertChannelProductReq{
			ProductCode:       body.ProductCode,
			ProductName:       body.ProductName,
			AccountCode:       body.AccountCode,
			BizType:           body.BizType,
			MethodCode:        body.MethodCode,
			CountryCode:       body.CountryCode,
			Currency:          body.Currency,
			ChannelMethodCode: body.ChannelMethodCode,
			IntegrationMode:   body.IntegrationMode,
			MinAmount:         body.MinAmount,
			MaxAmount:         body.MaxAmount,
			DailyLimit:        body.DailyLimit,
			FixedAmounts:      body.FixedAmounts,
			Support_3Ds:       body.Support3DS,
			SupportPreauth:    body.SupportPreauth,
			SupportRefund:     body.SupportRefund,
			SettleDays:        body.SettleDays,
			Priority:          body.Priority,
			Weight:            body.Weight,
			Status:            body.Status,
			Remark:            body.Remark,
			OperatorId:        operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to upsert channel product", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listChannelPoliciesHandler 查询多主体（商户 / 商户组 / 代理）专属通道产品绑定列表（GET /v1/channels/policies）。
func listChannelPoliciesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListChannelPolicies(r.Context(), &chpb.ListChannelPoliciesReq{
			TargetType:       int32(parseInt64(q.Get("target_type"), 0)),
			TargetId:         uint64(parseInt64(q.Get("target_id"), 0)),
			BizType:          int32(parseInt64(q.Get("biz_type"), 0)),
			MethodCode:       q.Get("method_code"),
			Currency:         q.Get("currency"),
			ChannelProductId: uint64(parseInt64(q.Get("channel_product_id"), 0)),
			Status:           int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list channel policies", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// batchAssignChannelPoliciesHandler 批量给多个商户/商户组/代理指派多个通道产品（POST /v1/channels/policies/batch）。
func batchAssignChannelPoliciesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			TargetType     int32    `json:"target_type"`
			TargetIDs      []uint64 `json:"target_ids"`
			AppID          uint64   `json:"app_id"`
			ProductIDs     []uint64 `json:"product_ids"`
			PolicyType     int32    `json:"policy_type"`
			Mode           string   `json:"mode"`
			AllowFailover  bool     `json:"allow_failover"`
			WeightOverride int64    `json:"weight_override"`
			DailyLimit     string   `json:"daily_limit"`
			MonthlyLimit   string   `json:"monthly_limit"`
			Remark         string   `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid batch assign channel policies body"))
			return
		}
		resp, err := svcCtx.ChannelRpc.BatchAssignChannelPolicies(r.Context(), &chpb.BatchAssignChannelPoliciesReq{
			TargetType:     body.TargetType,
			TargetIds:      body.TargetIDs,
			AppId:          body.AppID,
			ProductIds:     body.ProductIDs,
			PolicyType:     body.PolicyType,
			Mode:           body.Mode,
			AllowFailover:  body.AllowFailover,
			WeightOverride: body.WeightOverride,
			DailyLimit:     body.DailyLimit,
			MonthlyLimit:   body.MonthlyLimit,
			Remark:         body.Remark,
			OperatorId:     operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to batch assign channel policies", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// clearChannelPoliciesHandler 清空指定商户/商户组/代理的专属通道策略（POST /v1/channels/policies/clear），使其恢复继承上级配置。
func clearChannelPoliciesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			TargetType int32    `json:"target_type"`
			TargetIDs  []uint64 `json:"target_ids"`
			BizType    int32    `json:"biz_type"`
			MethodCode string   `json:"method_code"`
			Currency   string   `json:"currency"`
			PolicyType int32    `json:"policy_type"`
			Remark     string   `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid clear channel policies body"))
			return
		}
		resp, err := svcCtx.ChannelRpc.ClearChannelPolicies(r.Context(), &chpb.ClearChannelPoliciesReq{
			TargetType: body.TargetType,
			TargetIds:  body.TargetIDs,
			BizType:    body.BizType,
			MethodCode: body.MethodCode,
			Currency:   body.Currency,
			PolicyType: body.PolicyType,
			OperatorId: operatorAccountID(ac),
			Remark:     body.Remark,
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to clear channel policies", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listChannelDomainsHandler 查询通道全局/分国家域名池列表（GET /v1/channels/domains）。
func listChannelDomainsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListChannelDomains(r.Context(), &chpb.ListChannelDomainsReq{
			DomainType:  int32(parseInt64(q.Get("domain_type"), 0)),
			CountryCode: q.Get("country_code"),
			Status:      int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list channel domains", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// upsertChannelDomainHandler 新增或更新全局/分国家兜底域名配置（POST /v1/channels/domains），落库即热更新生效。
func upsertChannelDomainHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			DomainName  string `json:"domain_name"`
			DomainType  int32  `json:"domain_type"`
			DomainUrl   string `json:"domain_url"`
			CountryCode string `json:"country_code"`
			Status      int32  `json:"status"`
			Remark      string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid upsert channel domain body"))
			return
		}
		resp, err := svcCtx.ChannelRpc.UpsertChannelDomain(r.Context(), &chpb.UpsertChannelDomainReq{
			DomainName:  body.DomainName,
			DomainType:  body.DomainType,
			DomainUrl:   body.DomainUrl,
			CountryCode: body.CountryCode,
			Status:      body.Status,
			Remark:      body.Remark,
			OperatorId:  operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to upsert channel domain", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listCurrenciesHandler 查询全局币种下拉字典（GET /v1/dictionaries/currencies），默认仅返回启用币种。
func listCurrenciesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListCurrencies(r.Context(), &chpb.ListCurrenciesReq{
			Status: int32(parseInt64(q.Get("status"), 1)),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list currencies", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listPaymentMethodsHandler 查询支付方式下拉字典（GET /v1/dictionaries/payment-methods），支持按大类筛选。
func listPaymentMethodsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListPaymentMethods(r.Context(), &chpb.ListPaymentMethodsReq{
			Status:   int32(parseInt64(q.Get("status"), 1)),
			Category: q.Get("category"),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list payment methods", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// operatorAccountID 从管理员上下文安全提取操作员账号 ID（上下文缺失时返回 0）。
func operatorAccountID(ac *adminauth.AdminContext) uint64 {
	if ac == nil {
		return 0
	}
	return ac.AccountID
}

// writeChannelRPCError 将 channel-rpc 返回的 gRPC 错误码精准映射为后台 REST 语义状态码（400/404/500）。
func writeChannelRPCError(w http.ResponseWriter, r *http.Request, fallbackMsg string, err error) {
	st, ok := status.FromError(err)
	if ok {
		switch st.Code() {
		case codes.InvalidArgument, codes.FailedPrecondition:
			errx.WriteError(w, r, errx.BadRequest(st.Message()))
			return
		case codes.NotFound:
			errx.WriteError(w, r, errx.NotFound(st.Message()))
			return
		}
	}
	errx.WriteError(w, r, errx.Internal(fallbackMsg, err))
}
