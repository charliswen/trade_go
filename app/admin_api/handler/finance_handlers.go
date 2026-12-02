package handler

import (
	"net/http"

	"github.com/charliswen/trade_go/app/admin_api/perm"
	"github.com/charliswen/trade_go/app/admin_api/svc"
	ledgerpb "github.com/charliswen/trade_go/app/ledger/rpc/pb"
	"github.com/charliswen/trade_go/pkg/errx"
)

// financeRoutes 声明财务与账务清结算域后台路由（转发至 ledger-rpc）。
func financeRoutes(svcCtx *svc.ServiceContext) []RouteSpec {
	return []RouteSpec{
		{Method: http.MethodGet, Path: "/v1/finance/accounts", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: listFinanceAccountsHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/finance/entries", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: listLedgerEntriesHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/finance/commission-statements", Auth: AuthPerm, Perms: []string{perm.FinanceView}, Handler: listCommissionStatementsHandler(svcCtx)},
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
			OwnerId:   uint64(parseInt64(q.Get("owner_id"), 0)),
			Currency:  q.Get("currency"),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list finance accounts", err))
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
			AccountId: uint64(parseInt64(q.Get("account_id"), 0)),
			OwnerType: int32(parseInt64(q.Get("owner_type"), 0)),
			OwnerId:   uint64(parseInt64(q.Get("owner_id"), 0)),
			Currency:  q.Get("currency"),
			BizType:   q.Get("biz_type"),
			BizNo:     q.Get("biz_no"),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list ledger entries", err))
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
			BeneficiaryId:   uint64(parseInt64(q.Get("beneficiary_id"), 0)),
			Status:          int32(parseInt64(q.Get("status"), 0)),
			PeriodKey:       q.Get("period_key"),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list commission statements", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
