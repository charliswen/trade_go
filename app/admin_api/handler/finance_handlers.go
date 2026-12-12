package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/zeromicro/go-zero/rest/pathvar"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/admin_api/perm"
	"trade_go/app/admin_api/svc"
	ledgerpb "trade_go/app/ledger/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
)

// financeRoutes 声明财务与账务清结算域后台路由（转发至 ledger-rpc）。
func financeRoutes(svcCtx *svc.ServiceContext) []RouteSpec {
	return []RouteSpec{
		// 3A: 托管账户、结算策略、分录及五类资金台账查询
		{Method: http.MethodGet, Path: "/v1/finance/accounts", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: listFinanceAccountsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/accounts", Auth: AuthPerm, Perms: []string{perm.FinancePolicyEdit}, Handler: ensureFinanceAccountHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/accounts/:id/status", Auth: AuthPerm, Perms: []string{perm.FinancePolicyEdit}, Handler: updateFinanceAccountStatusHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/finance/accounts/:id/policy", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: getFinanceAccountPolicyHandler(svcCtx)},
		{Method: http.MethodPut, Path: "/v1/finance/accounts/:id/policy", Auth: AuthPerm, Perms: []string{perm.FinancePolicyEdit}, Handler: upsertFinanceAccountPolicyHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/finance/entries", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: listLedgerEntriesHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/finance/journals/:journal_no", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: getFinanceJournalHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/finance/trial-balance", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: checkFinanceTrialBalanceHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/finance/commission-statements", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: listCommissionStatementsHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/finance/freezes", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: listFinanceFreezesHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/finance/pending-items", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: listFinancePendingItemsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/pending-items/:item_no/operate", Auth: AuthPerm, Perms: []string{perm.FinanceReserveManage}, Handler: operateFinancePendingItemHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/finance/reserves", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: listFinanceReservesHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/reserves/:reserve_no/operate", Auth: AuthPerm, Perms: []string{perm.FinanceReserveManage}, Handler: operateFinanceReserveRecordHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/finance/advances", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: listFinanceAdvancesHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/finance/pending-deducts", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: listFinancePendingDeductsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/pending-deducts/:deduct_no/operate", Auth: AuthPerm, Perms: []string{perm.FinanceAdjustCreate}, Handler: operateFinancePendingDeductHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/pending-deducts/sweep", Auth: AuthPerm, Perms: []string{perm.FinanceAdjustCreate}, Handler: runFinancePendingDeductSweepHandler(svcCtx)},

		// 3B: 内充、提现、人工调账（Maker-Checker）及专项资金运营
		{Method: http.MethodGet, Path: "/v1/finance/deposits", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: listFinanceDepositsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/deposits", Auth: AuthPerm, Perms: []string{perm.FinanceDepositApprove}, Handler: createFinanceDepositHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/deposits/:deposit_no/review", Auth: AuthPerm, Perms: []string{perm.FinanceDepositApprove}, Handler: reviewFinanceDepositHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/finance/withdraws", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: listFinanceWithdrawsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/withdraws", Auth: AuthPerm, Perms: []string{perm.FinanceWithdrawApprove}, Handler: createFinanceWithdrawHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/withdraws/:withdraw_no/review", Auth: AuthPerm, Perms: []string{perm.FinanceWithdrawApprove}, Handler: reviewFinanceWithdrawHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/withdraws/:withdraw_no/complete", Auth: AuthPerm, Perms: []string{perm.FinanceWithdrawApprove}, Handler: completeFinanceWithdrawHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/finance/adjusts", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: listFinanceAdjustsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/adjusts", Auth: AuthPerm, Perms: []string{perm.FinanceAdjustCreate}, Handler: createFinanceAdjustHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/adjusts/:adjust_no/review", Auth: AuthPerm, Perms: []string{perm.FinanceAdjustApprove, perm.FinanceAdjustCreate}, Handler: reviewFinanceAdjustHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/reserves/operate", Auth: AuthPerm, Perms: []string{perm.FinanceReserveManage}, Handler: operateFinanceFixedReserveHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/advances/grant", Auth: AuthPerm, Perms: []string{perm.FinanceReserveManage}, Handler: grantFinanceAdvanceHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/freezes/operate", Auth: AuthPerm, Perms: []string{perm.FinanceAdjustCreate}, Handler: operateFinanceManualFreezeHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/transfers", Auth: AuthPerm, Perms: []string{perm.FinanceReserveManage}, Handler: transferFinanceMerchantBalanceHandler(svcCtx)},

		// 3C: 节假日日历、返佣规则/方案/结算单与三方对账
		{Method: http.MethodGet, Path: "/v1/finance/holidays", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: listFinanceHolidaysHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/finance/holidays/simulate", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: simulateFinanceBusinessDateHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/holidays", Auth: AuthPerm, Perms: []string{perm.FinancePolicyEdit}, Handler: upsertFinanceHolidayHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/holidays/import", Auth: AuthPerm, Perms: []string{perm.FinancePolicyEdit}, Handler: importFinanceHolidaysHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/holidays/sync", Auth: AuthPerm, Perms: []string{perm.FinancePolicyEdit}, Handler: syncFinanceHolidaysHandler(svcCtx)},
		{Method: http.MethodDelete, Path: "/v1/finance/holidays/:id", Auth: AuthPerm, Perms: []string{perm.FinancePolicyEdit}, Handler: deleteFinanceHolidayHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/finance/commission-rules", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: listFinanceCommissionRulesHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/commission-rules", Auth: AuthPerm, Perms: []string{perm.FinanceCommissionManage}, Handler: upsertFinanceCommissionRuleHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/finance/commission-plans", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: listFinanceCommissionPlansHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/commission-plans", Auth: AuthPerm, Perms: []string{perm.FinanceCommissionManage}, Handler: upsertFinanceCommissionPlanHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/finance/commissions", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: listFinanceCommissionsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/commission-statements/generate", Auth: AuthPerm, Perms: []string{perm.FinanceCommissionManage}, Handler: generateFinanceCommissionStatementHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/commission-statements/run-due", Auth: AuthPerm, Perms: []string{perm.FinanceCommissionManage}, Handler: runFinanceDueCommissionStatementsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/commission-statements/:statement_no/review", Auth: AuthPerm, Perms: []string{perm.FinanceCommissionApprove}, Handler: reviewFinanceCommissionStatementHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/commission-statements/:statement_no/pay", Auth: AuthPerm, Perms: []string{perm.FinanceCommissionApprove}, Handler: payFinanceCommissionStatementHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/finance/reconcile/batches", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: listFinanceReconcileBatchesHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/reconcile/batches", Auth: AuthPerm, Perms: []string{perm.FinanceReconcileHandle}, Handler: createFinanceReconcileBatchHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/finance/reconcile/diffs", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: listFinanceReconcileDiffsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/finance/reconcile/diffs/:diff_no/handle", Auth: AuthPerm, Perms: []string{perm.FinanceReconcileHandle}, Handler: handleFinanceReconcileDiffHandler(svcCtx)},
	}
}

// listFinanceAccountsHandler 分页查询多币种六池资金账户（GET /v1/finance/accounts）。
func listFinanceAccountsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.LedgerRpc.ListAccounts(r.Context(), &ledgerpb.ListAccountsReq{
			Page:      parseInt64(q.Get("page"), 1),
			PageSize:  parseInt64(q.Get("page_size"), 20),
			OwnerType: int32(parseInt64(q.Get("owner_type"), 0)),
			OwnerId:   parseUint64(q.Get("owner_id")),
			Currency:  q.Get("currency"),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to list finance accounts", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// ensureFinanceAccountHandler 幂等开立/获取资金账户（POST /v1/finance/accounts）。
func ensureFinanceAccountHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			OwnerType      int32  `json:"owner_type"`
			OwnerID        uint64 `json:"owner_id"`
			Currency       string `json:"currency"`
			AccountSubType string `json:"account_sub_type"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid ensure account body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.EnsureAccount(r.Context(), &ledgerpb.EnsureAccountReq{
			OwnerType:      body.OwnerType,
			OwnerId:        body.OwnerID,
			Currency:       body.Currency,
			AccountSubType: body.AccountSubType,
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to ensure finance account", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// updateFinanceAccountStatusHandler 更新资金账户风控/销户状态（POST /v1/finance/accounts/:id/status）。
func updateFinanceAccountStatusHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		accountID, ok := parsePathUint64(r, "id")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid account id"))
			return
		}
		var body struct {
			Status int32  `json:"status"`
			Remark string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid update account status body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.UpdateAccountStatus(r.Context(), &ledgerpb.UpdateAccountStatusReq{
			AccountId:  accountID,
			Status:     body.Status,
			OperatorId: operatorAccountID(ac),
			Remark:     body.Remark,
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to update finance account status", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// getFinanceAccountPolicyHandler 查询指定账户的结算/保证金/预支/预警策略（GET /v1/finance/accounts/:id/policy）。
func getFinanceAccountPolicyHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		accountID, ok := parsePathUint64(r, "id")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid account id"))
			return
		}
		resp, err := svcCtx.LedgerRpc.GetAccountPolicy(r.Context(), &ledgerpb.GetAccountPolicyReq{
			AccountId: accountID,
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to get account policy", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// upsertFinanceAccountPolicyHandler 创建或更新指定账户的结算与风控策略（PUT /v1/finance/accounts/:id/policy）。
func upsertFinanceAccountPolicyHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		accountID, ok := parsePathUint64(r, "id")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid account id"))
			return
		}
		var body struct {
			SettleCycleType       int32  `json:"settle_cycle_type"`
			SettleDays            uint32 `json:"settle_days"`
			SettleTime            string `json:"settle_time"`
			SettleTimezone        string `json:"settle_timezone"`
			RollingReserveEnabled bool   `json:"rolling_reserve_enabled"`
			RollingReserveRate    string `json:"rolling_reserve_rate"`
			RollingReserveDays    uint32 `json:"rolling_reserve_days"`
			RollingReserveCap     string `json:"rolling_reserve_cap"`
			FixedReserveTarget    string `json:"fixed_reserve_target"`
			FixedReserveAutoFill  bool   `json:"fixed_reserve_auto_fill"`
			AdvanceEnabled        bool   `json:"advance_enabled"`
			AdvanceLimit          string `json:"advance_limit"`
			AdvanceAutoRepay      bool   `json:"advance_auto_repay"`
			WarnBalance           string `json:"warn_balance"`
			WithdrawFeeType       int32  `json:"withdraw_fee_type"`
			WithdrawFeeRate       string `json:"withdraw_fee_rate"`
			WithdrawFeeFixed      string `json:"withdraw_fee_fixed"`
			WithdrawFxMarkup      string `json:"withdraw_fx_markup"`
			Remark                string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid account policy body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.UpsertAccountPolicy(r.Context(), &ledgerpb.UpsertAccountPolicyReq{
			AccountId:             accountID,
			SettleCycleType:       body.SettleCycleType,
			SettleDays:            body.SettleDays,
			SettleTime:            body.SettleTime,
			SettleTimezone:        body.SettleTimezone,
			RollingReserveEnabled: body.RollingReserveEnabled,
			RollingReserveRate:    body.RollingReserveRate,
			RollingReserveDays:    body.RollingReserveDays,
			RollingReserveCap:     body.RollingReserveCap,
			FixedReserveTarget:    body.FixedReserveTarget,
			FixedReserveAutoFill:  body.FixedReserveAutoFill,
			AdvanceEnabled:        body.AdvanceEnabled,
			AdvanceLimit:          body.AdvanceLimit,
			AdvanceAutoRepay:      body.AdvanceAutoRepay,
			WarnBalance:           body.WarnBalance,
			WithdrawFeeType:       body.WithdrawFeeType,
			WithdrawFeeRate:       body.WithdrawFeeRate,
			WithdrawFeeFixed:      body.WithdrawFeeFixed,
			WithdrawFxMarkup:      body.WithdrawFxMarkup,
			Remark:                body.Remark,
			OperatorId:            operatorAccountID(ac),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to upsert account policy", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listLedgerEntriesHandler 分页查询账务复式分录明细流水（GET /v1/finance/entries）。
func listLedgerEntriesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.LedgerRpc.ListLedgerEntries(r.Context(), &ledgerpb.ListLedgerEntriesReq{
			Page:      parseInt64(q.Get("page"), 1),
			PageSize:  parseInt64(q.Get("page_size"), 20),
			AccountId: parseUint64(q.Get("account_id")),
			OwnerType: int32(parseInt64(q.Get("owner_type"), 0)),
			OwnerId:   parseUint64(q.Get("owner_id")),
			Currency:  q.Get("currency"),
			BizType:   q.Get("biz_type"),
			BizNo:     q.Get("biz_no"),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to list ledger entries", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listCommissionStatementsHandler 分页查询代理与介绍人周期返佣结算单（GET /v1/finance/commission-statements）。
func listCommissionStatementsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.LedgerRpc.ListCommissionStatements(r.Context(), &ledgerpb.ListCommissionStatementsReq{
			Page:            parseInt64(q.Get("page"), 1),
			PageSize:        parseInt64(q.Get("page_size"), 20),
			BeneficiaryType: int32(parseInt64(q.Get("beneficiary_type"), 0)),
			BeneficiaryId:   parseUint64(q.Get("beneficiary_id")),
			Status:          int32(parseInt64(q.Get("status"), 0)),
			PeriodKey:       q.Get("period_key"),
			Currency:        q.Get("currency"),
			StatementNo:     q.Get("statement_no"),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to list commission statements", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listFinanceFreezesHandler 分页查询资金冻结记录（GET /v1/finance/freezes）。
func listFinanceFreezesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.LedgerRpc.ListFreezeRecords(r.Context(), &ledgerpb.ListFreezeRecordsReq{
			Page:       parseInt64(q.Get("page"), 1),
			PageSize:   parseInt64(q.Get("page_size"), 20),
			AccountId:  parseUint64(q.Get("account_id")),
			OwnerType:  int32(parseInt64(q.Get("owner_type"), 0)),
			OwnerId:    parseUint64(q.Get("owner_id")),
			Currency:   q.Get("currency"),
			FreezeType: int32(parseInt64(q.Get("freeze_type"), 0)),
			Status:     int32(parseInt64(q.Get("status"), 0)),
			BizNo:      q.Get("biz_no"),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to list freeze records", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listFinancePendingItemsHandler 分页查询待结算批次台账（GET /v1/finance/pending-items）。
func listFinancePendingItemsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.LedgerRpc.ListPendingItems(r.Context(), &ledgerpb.ListPendingItemsReq{
			Page:       parseInt64(q.Get("page"), 1),
			PageSize:   parseInt64(q.Get("page_size"), 20),
			AccountId:  parseUint64(q.Get("account_id")),
			MerchantId: parseUint64(q.Get("merchant_id")),
			Currency:   q.Get("currency"),
			Status:     int32(parseInt64(q.Get("status"), 0)),
			BizNo:      q.Get("biz_no"),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to list pending items", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listFinanceReservesHandler 分页查询保证金（滚动/定额）台账（GET /v1/finance/reserves）。
func listFinanceReservesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.LedgerRpc.ListReserveRecords(r.Context(), &ledgerpb.ListReserveRecordsReq{
			Page:        parseInt64(q.Get("page"), 1),
			PageSize:    parseInt64(q.Get("page_size"), 20),
			AccountId:   parseUint64(q.Get("account_id")),
			MerchantId:  parseUint64(q.Get("merchant_id")),
			Currency:    q.Get("currency"),
			ReserveType: int32(parseInt64(q.Get("reserve_type"), 0)),
			Status:      int32(parseInt64(q.Get("status"), 0)),
			BizNo:       q.Get("biz_no"),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to list reserve records", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listFinanceAdvancesHandler 分页查询预支/透支台账（GET /v1/finance/advances）。
func listFinanceAdvancesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.LedgerRpc.ListAdvanceRecords(r.Context(), &ledgerpb.ListAdvanceRecordsReq{
			Page:      parseInt64(q.Get("page"), 1),
			PageSize:  parseInt64(q.Get("page_size"), 20),
			AccountId: parseUint64(q.Get("account_id")),
			OwnerType: int32(parseInt64(q.Get("owner_type"), 0)),
			OwnerId:   parseUint64(q.Get("owner_id")),
			Currency:  q.Get("currency"),
			Status:    int32(parseInt64(q.Get("status"), 0)),
			BizNo:     q.Get("biz_no"),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to list advance records", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listFinancePendingDeductsHandler 分页查询待补扣队列（GET /v1/finance/pending-deducts）。
func listFinancePendingDeductsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.LedgerRpc.ListPendingDeducts(r.Context(), &ledgerpb.ListPendingDeductsReq{
			Page:       parseInt64(q.Get("page"), 1),
			PageSize:   parseInt64(q.Get("page_size"), 20),
			AccountId:  parseUint64(q.Get("account_id")),
			MerchantId: parseUint64(q.Get("merchant_id")),
			Currency:   q.Get("currency"),
			SourceType: int32(parseInt64(q.Get("source_type"), 0)),
			Status:     int32(parseInt64(q.Get("status"), 0)),
			BizNo:      q.Get("biz_no"),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to list pending deducts", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// parsePathString 提取并裁剪路径字符串参数，为空时返回 false。
func parsePathString(r *http.Request, key string) (string, bool) {
	v := strings.TrimSpace(pathvar.Vars(r)[key])
	if v == "" {
		return "", false
	}
	return v, true
}

// writeLedgerRPCError 将 ledger-rpc 返回的 gRPC 错误码精确映射为后台 REST 语义状态码（400/403/404/409/500）。
func writeLedgerRPCError(w http.ResponseWriter, r *http.Request, fallbackMsg string, err error) {
	st, ok := status.FromError(err)
	if ok {
		switch st.Code() {
		case codes.InvalidArgument:
			errx.WriteError(w, r, errx.BadRequest(st.Message()))
			return
		case codes.PermissionDenied:
			errx.WriteError(w, r, errx.Forbidden(st.Message()))
			return
		case codes.NotFound:
			errx.WriteError(w, r, errx.NotFound(st.Message()))
			return
		case codes.FailedPrecondition, codes.AlreadyExists, codes.Aborted:
			errx.WriteError(w, r, errx.Conflict(st.Message()))
			return
		case codes.Unavailable:
			errx.WriteError(w, r, errx.New(http.StatusBadGateway, "UPSTREAM_UNAVAILABLE", st.Message()))
			return
		}
	}
	errx.WriteError(w, r, errx.Internal(fallbackMsg, err))
}
