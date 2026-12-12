package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/zeromicro/go-zero/rest/pathvar"

	"trade_go/app/admin_api/svc"
	ledgerpb "trade_go/app/ledger/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
)

// getFinanceJournalHandler 查询单张复式记账凭证详情、全部分录及实时借贷平衡核验（GET /v1/finance/journals/:journal_no）。
func getFinanceJournalHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		journalNo := strings.TrimSpace(pathvar.Vars(r)["journal_no"])
		if journalNo == "" {
			errx.WriteError(w, r, errx.BadRequest("journal_no is required"))
			return
		}
		resp, err := svcCtx.LedgerRpc.GetLedgerJournal(r.Context(), &ledgerpb.GetLedgerJournalReq{
			JournalNo: journalNo,
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to get ledger journal", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// checkFinanceTrialBalanceHandler 执行全平台多币种六池余额汇总与复式试算平衡核验（GET /v1/finance/trial-balance）。
func checkFinanceTrialBalanceHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp, err := svcCtx.LedgerRpc.CheckLedgerTrialBalance(r.Context(), &ledgerpb.CheckLedgerTrialBalanceReq{
			Currency: strings.TrimSpace(r.URL.Query().Get("currency")),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to check trial balance", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// operateFinancePendingItemHandler 对单笔待结算批次执行立即释放、暂停或恢复（POST /v1/finance/pending-items/:item_no/operate）。
func operateFinancePendingItemHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		itemNo := strings.TrimSpace(pathvar.Vars(r)["item_no"])
		var body struct {
			Action string `json:"action"`
			Remark string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid operate pending item body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.OperatePendingItem(r.Context(), &ledgerpb.OperatePendingItemReq{
			ItemNo:     itemNo,
			Action:     strings.TrimSpace(body.Action),
			OperatorId: operatorAccountID(ac),
			Remark:     strings.TrimSpace(body.Remark),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to operate pending item", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// operateFinanceReserveRecordHandler 对单笔滚动保证金台账执行立即释放、暂停或恢复（POST /v1/finance/reserves/:reserve_no/operate）。
func operateFinanceReserveRecordHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		reserveNo := strings.TrimSpace(pathvar.Vars(r)["reserve_no"])
		var body struct {
			Action string `json:"action"`
			Remark string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid operate reserve record body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.OperateReserveRecord(r.Context(), &ledgerpb.OperateReserveRecordReq{
			ReserveNo:  reserveNo,
			Action:     strings.TrimSpace(body.Action),
			OperatorId: operatorAccountID(ac),
			Remark:     strings.TrimSpace(body.Remark),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to operate reserve record", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// operateFinancePendingDeductHandler 对单笔待补扣欠款执行立即追缴或核销（POST /v1/finance/pending-deducts/:deduct_no/operate）。
func operateFinancePendingDeductHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		deductNo := strings.TrimSpace(pathvar.Vars(r)["deduct_no"])
		var body struct {
			Action string `json:"action"`
			Remark string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid operate pending deduct body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.OperatePendingDeduct(r.Context(), &ledgerpb.OperatePendingDeductReq{
			DeductNo:   deductNo,
			Action:     strings.TrimSpace(body.Action),
			OperatorId: operatorAccountID(ac),
			Remark:     strings.TrimSpace(body.Remark),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to operate pending deduct", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// runFinancePendingDeductSweepHandler 手动触发待补扣队列全量批量追缴（POST /v1/finance/pending-deducts/sweep）。
func runFinancePendingDeductSweepHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Limit int32 `json:"limit"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		resp, err := svcCtx.LedgerRpc.RunPendingDeductSweep(r.Context(), &ledgerpb.RunPendingDeductSweepReq{
			Limit: body.Limit,
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to run pending deduct sweep", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// runFinanceDueCommissionStatementsHandler 手动触发到期周期返佣方案批量出账单（POST /v1/finance/commission-statements/run-due）。
func runFinanceDueCommissionStatementsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			AsOfDate string `json:"as_of_date"`
			Limit    int32  `json:"limit"`
		}
		_ = json.NewDecoder(r.Body).Decode(&body)
		resp, err := svcCtx.LedgerRpc.RunDueCommissionStatements(r.Context(), &ledgerpb.RunDueCommissionStatementsReq{
			AsOfDate: strings.TrimSpace(body.AsOfDate),
			Limit:    body.Limit,
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to run due commission statements", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// simulateFinanceBusinessDateHandler 试算指定国家与基准日下的 T+N 工作日结算日及逐日跳过明细（GET /v1/finance/holidays/simulate）。
func simulateFinanceBusinessDateHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.LedgerRpc.SimulateBusinessDate(r.Context(), &ledgerpb.SimulateBusinessDateReq{
			CountryCode: strings.TrimSpace(q.Get("country_code")),
			BaseDate:    strings.TrimSpace(q.Get("base_date")),
			Days:        int32(parseInt64(q.Get("days"), 1)),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to simulate business date", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
