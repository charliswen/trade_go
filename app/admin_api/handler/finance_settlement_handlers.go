package handler

import (
	"encoding/json"
	"net/http"

	"trade_go/app/admin_api/svc"
	ledgerpb "trade_go/app/ledger/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
)

// listFinanceHolidaysHandler 分页查询结算节假日与调休工作日历（GET /v1/finance/holidays）。
func listFinanceHolidaysHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.LedgerRpc.ListHolidays(r.Context(), &ledgerpb.ListHolidaysReq{
			Page:        parseInt64(q.Get("page"), 1),
			PageSize:    parseInt64(q.Get("page_size"), 50),
			CountryCode: q.Get("country_code"),
			StartDate:   q.Get("start_date"),
			EndDate:     q.Get("end_date"),
			DayType:     int32(parseInt64(q.Get("day_type"), 0)),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to list holidays", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// upsertFinanceHolidayHandler 新增或更新节假日日历配置（POST /v1/finance/holidays）。
func upsertFinanceHolidayHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			CountryCode  string `json:"country_code"`
			CalendarDate string `json:"calendar_date"`
			DayType      int32  `json:"day_type"`
			Name         string `json:"name"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid upsert holiday body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.UpsertHoliday(r.Context(), &ledgerpb.UpsertHolidayReq{
			CountryCode:  body.CountryCode,
			CalendarDate: body.CalendarDate,
			DayType:      body.DayType,
			Name:         body.Name,
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to upsert holiday", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// deleteFinanceHolidayHandler 删除指定节假日记录（DELETE /v1/finance/holidays/:id）。
func deleteFinanceHolidayHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := parsePathUint64(r, "id")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid holiday id"))
			return
		}
		resp, err := svcCtx.LedgerRpc.DeleteHoliday(r.Context(), &ledgerpb.DeleteHolidayReq{Id: id})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to delete holiday", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// importFinanceHolidaysHandler 离线批量导入年度法定节假日与调休 JSON（POST /v1/finance/holidays/import）。
// 替代在线拉取公网节假日接口，满足 PCI DSS 账务核心零公网出站红线。
func importFinanceHolidaysHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			CountryCode string `json:"country_code"`
			Year        int32  `json:"year"`
			Overwrite   bool   `json:"overwrite"`
			Items       []struct {
				CountryCode  string `json:"country_code"`
				CalendarDate string `json:"calendar_date"`
				DayType      int32  `json:"day_type"`
				Name         string `json:"name"`
			} `json:"items"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid import holidays body"))
			return
		}
		items := make([]*ledgerpb.ImportHolidayItem, 0, len(body.Items))
		for _, it := range body.Items {
			items = append(items, &ledgerpb.ImportHolidayItem{
				CountryCode:  it.CountryCode,
				CalendarDate: it.CalendarDate,
				DayType:      it.DayType,
				Name:         it.Name,
			})
		}
		resp, err := svcCtx.LedgerRpc.ImportHolidays(r.Context(), &ledgerpb.ImportHolidaysReq{
			CountryCode: body.CountryCode,
			Year:        body.Year,
			Overwrite:   body.Overwrite,
			Items:       items,
			OperatorId:  operatorAccountID(ac),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to import holidays", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// syncFinanceHolidaysHandler 从内网/开发配置源拉取指定国家当年法定节假日（POST /v1/finance/holidays/sync；生产模式禁用）。
func syncFinanceHolidaysHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			CountryCode     string `json:"country_code"`
			Year            int32  `json:"year"`
			Overwrite       bool   `json:"overwrite"`
			IncludeRegional bool   `json:"include_regional"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid sync holidays body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.SyncHolidays(r.Context(), &ledgerpb.SyncHolidaysReq{
			CountryCode:     body.CountryCode,
			Year:            body.Year,
			Overwrite:       body.Overwrite,
			IncludeRegional: body.IncludeRegional,
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to sync holidays", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listFinanceCommissionRulesHandler 分页查询代理与介绍人返佣费率规则（GET /v1/finance/commission-rules）。
func listFinanceCommissionRulesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.LedgerRpc.ListCommissionRules(r.Context(), &ledgerpb.ListCommissionRulesReq{
			Page:            parseInt64(q.Get("page"), 1),
			PageSize:        parseInt64(q.Get("page_size"), 20),
			BeneficiaryType: int32(parseInt64(q.Get("beneficiary_type"), 0)),
			BeneficiaryId:   parseUint64(q.Get("beneficiary_id")),
			MerchantId:      parseUint64(q.Get("merchant_id")),
			BizType:         int32(parseInt64(q.Get("biz_type"), 0)),
			Currency:        q.Get("currency"),
			Status:          int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to list commission rules", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// upsertFinanceCommissionRuleHandler 创建或更新返佣费率规则（POST /v1/finance/commission-rules）。
func upsertFinanceCommissionRuleHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			ID              uint64 `json:"id"`
			RuleCode        string `json:"rule_code"`
			BeneficiaryType int32  `json:"beneficiary_type"`
			BeneficiaryID   uint64 `json:"beneficiary_id"`
			MerchantID      uint64 `json:"merchant_id"`
			BizType         int32  `json:"biz_type"`
			MethodCode      string `json:"method_code"`
			CountryCode     string `json:"country_code"`
			Currency        string `json:"currency"`
			CalcMode        int32  `json:"calc_mode"`
			BaseFeeRate     string `json:"base_fee_rate"`
			BaseFixedFee    string `json:"base_fixed_fee"`
			CommRate        string `json:"comm_rate"`
			CommFixedAmount string `json:"comm_fixed_amount"`
			MinCommAmount   string `json:"min_comm_amount"`
			MaxCommAmount   string `json:"max_comm_amount"`
			Priority        int32  `json:"priority"`
			EffectiveAt     string `json:"effective_at"`
			ExpireAt        string `json:"expire_at"`
			Status          int32  `json:"status"`
			Remark          string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid commission rule body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.UpsertCommissionRule(r.Context(), &ledgerpb.UpsertCommissionRuleReq{
			Id:              body.ID,
			RuleCode:        body.RuleCode,
			BeneficiaryType: body.BeneficiaryType,
			BeneficiaryId:   body.BeneficiaryID,
			MerchantId:      body.MerchantID,
			BizType:         body.BizType,
			MethodCode:      body.MethodCode,
			CountryCode:     body.CountryCode,
			Currency:        body.Currency,
			CalcMode:        body.CalcMode,
			BaseFeeRate:     body.BaseFeeRate,
			BaseFixedFee:    body.BaseFixedFee,
			CommRate:        body.CommRate,
			CommFixedAmount: body.CommFixedAmount,
			MinCommAmount:   body.MinCommAmount,
			MaxCommAmount:   body.MaxCommAmount,
			Priority:        body.Priority,
			EffectiveAt:     body.EffectiveAt,
			ExpireAt:        body.ExpireAt,
			Status:          body.Status,
			Remark:          body.Remark,
			OperatorId:      operatorAccountID(ac),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to upsert commission rule", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listFinanceCommissionPlansHandler 分页查询定时返佣结算方案（GET /v1/finance/commission-plans）。
func listFinanceCommissionPlansHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.LedgerRpc.ListCommissionPlans(r.Context(), &ledgerpb.ListCommissionPlansReq{
			Page:            parseInt64(q.Get("page"), 1),
			PageSize:        parseInt64(q.Get("page_size"), 20),
			BeneficiaryType: int32(parseInt64(q.Get("beneficiary_type"), 0)),
			BeneficiaryId:   parseUint64(q.Get("beneficiary_id")),
			Currency:        q.Get("currency"),
			SettleCycle:     int32(parseInt64(q.Get("settle_cycle"), 0)),
			Status:          int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to list commission plans", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// upsertFinanceCommissionPlanHandler 创建或更新定时返佣结算方案（POST /v1/finance/commission-plans）。
func upsertFinanceCommissionPlanHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			ID               uint64 `json:"id"`
			PlanCode         string `json:"plan_code"`
			BeneficiaryType  int32  `json:"beneficiary_type"`
			BeneficiaryID    uint64 `json:"beneficiary_id"`
			Currency         string `json:"currency"`
			SettleCycle      int32  `json:"settle_cycle"`
			SettleDay        uint32 `json:"settle_day"`
			SettleTime       string `json:"settle_time"`
			SettleTimezone   string `json:"settle_timezone"`
			HolidayDefer     bool   `json:"holiday_defer"`
			GraceDays        uint32 `json:"grace_days"`
			MinPayoutAmount  string `json:"min_payout_amount"`
			DeductRefund     bool   `json:"deduct_refund"`
			DeductDispute    bool   `json:"deduct_dispute"`
			PayoutMode       int32  `json:"payout_mode"`
			AutoApprove      bool   `json:"auto_approve"`
			PayoutCurrency   string `json:"payout_currency"`
			PayoutTargetInfo string `json:"payout_target_info"`
			Status           int32  `json:"status"`
			Remark           string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid commission plan body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.UpsertCommissionPlan(r.Context(), &ledgerpb.UpsertCommissionPlanReq{
			Id:               body.ID,
			PlanCode:         body.PlanCode,
			BeneficiaryType:  body.BeneficiaryType,
			BeneficiaryId:    body.BeneficiaryID,
			Currency:         body.Currency,
			SettleCycle:      body.SettleCycle,
			SettleDay:        body.SettleDay,
			SettleTime:       body.SettleTime,
			SettleTimezone:   body.SettleTimezone,
			HolidayDefer:     body.HolidayDefer,
			GraceDays:        body.GraceDays,
			MinPayoutAmount:  body.MinPayoutAmount,
			DeductRefund:     body.DeductRefund,
			DeductDispute:    body.DeductDispute,
			PayoutMode:       body.PayoutMode,
			AutoApprove:      body.AutoApprove,
			PayoutCurrency:   body.PayoutCurrency,
			PayoutTargetInfo: body.PayoutTargetInfo,
			Status:           body.Status,
			Remark:           body.Remark,
			OperatorId:       operatorAccountID(ac),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to upsert commission plan", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listFinanceCommissionsHandler 分页查询代理与介绍人分润台账明细（GET /v1/finance/commissions）。
func listFinanceCommissionsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.LedgerRpc.ListCommissions(r.Context(), &ledgerpb.ListCommissionsReq{
			Page:            parseInt64(q.Get("page"), 1),
			PageSize:        parseInt64(q.Get("page_size"), 20),
			BeneficiaryType: int32(parseInt64(q.Get("beneficiary_type"), 0)),
			BeneficiaryId:   parseUint64(q.Get("beneficiary_id")),
			MerchantId:      parseUint64(q.Get("merchant_id")),
			Currency:        q.Get("currency"),
			Status:          int32(parseInt64(q.Get("status"), 0)),
			StatementNo:     q.Get("statement_no"),
			BizNo:           q.Get("biz_no"),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to list commissions", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// generateFinanceCommissionStatementHandler 汇总待结算分润生成周期返佣结算单（POST /v1/finance/commission-statements/generate）。
func generateFinanceCommissionStatementHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			BeneficiaryType    int32  `json:"beneficiary_type"`
			BeneficiaryID      uint64 `json:"beneficiary_id"`
			Currency           string `json:"currency"`
			PeriodKey          string `json:"period_key"`
			PeriodStartAt      string `json:"period_start_at"`
			PeriodEndAt        string `json:"period_end_at"`
			CarryOverInAmount  string `json:"carry_over_in_amount"`
			ManualAdjustAmount string `json:"manual_adjust_amount"`
			Remark             string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid generate statement body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.GenerateCommissionStatement(r.Context(), &ledgerpb.GenerateCommissionStatementReq{
			BeneficiaryType:    body.BeneficiaryType,
			BeneficiaryId:      body.BeneficiaryID,
			Currency:           body.Currency,
			PeriodKey:          body.PeriodKey,
			PeriodStartAt:      body.PeriodStartAt,
			PeriodEndAt:        body.PeriodEndAt,
			CarryOverInAmount:  body.CarryOverInAmount,
			ManualAdjustAmount: body.ManualAdjustAmount,
			Remark:             body.Remark,
			OperatorId:         operatorAccountID(ac),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to generate commission statement", err)
			return
		}
		writeJSON(w, http.StatusCreated, resp)
	}
}

// reviewFinanceCommissionStatementHandler 审核周期返佣结算单（POST /v1/finance/commission-statements/:statement_no/review）。
func reviewFinanceCommissionStatementHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		statementNo, ok := parsePathString(r, "statement_no")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid statement_no"))
			return
		}
		var body struct {
			Action             int32  `json:"action"`
			ManualAdjustAmount string `json:"manual_adjust_amount"`
			Remark             string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid review statement body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.ReviewCommissionStatement(r.Context(), &ledgerpb.ReviewCommissionStatementReq{
			StatementNo:        statementNo,
			Action:             body.Action,
			ManualAdjustAmount: body.ManualAdjustAmount,
			Remark:             body.Remark,
			ReviewerId:         operatorAccountID(ac),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to review commission statement", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// payFinanceCommissionStatementHandler 发放周期返佣结算单（POST /v1/finance/commission-statements/:statement_no/pay）。
func payFinanceCommissionStatementHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		statementNo, ok := parsePathString(r, "statement_no")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid statement_no"))
			return
		}
		var body struct {
			PayoutCurrency string `json:"payout_currency"`
			FxRate         string `json:"fx_rate"`
			VoucherURL     string `json:"voucher_url"`
			Remark         string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid pay statement body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.PayCommissionStatement(r.Context(), &ledgerpb.PayCommissionStatementReq{
			StatementNo:    statementNo,
			PayoutCurrency: body.PayoutCurrency,
			FxRate:         body.FxRate,
			VoucherUrl:     body.VoucherURL,
			Remark:         body.Remark,
			PaidBy:         operatorAccountID(ac),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to pay commission statement", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listFinanceReconcileBatchesHandler 分页查询三方对账批次列表（GET /v1/finance/reconcile/batches）。
func listFinanceReconcileBatchesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.LedgerRpc.ListReconcileBatches(r.Context(), &ledgerpb.ListReconcileBatchesReq{
			Page:          parseInt64(q.Get("page"), 1),
			PageSize:      parseInt64(q.Get("page_size"), 20),
			ChannelCode:   q.Get("channel_code"),
			ReconcileDate: q.Get("reconcile_date"),
			BizType:       q.Get("biz_type"),
			Currency:      q.Get("currency"),
			Status:        int32(parseInt64(q.Get("status"), 0)),
			BatchNo:       q.Get("batch_no"),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to list reconcile batches", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// createFinanceReconcileBatchHandler 创建日终三方对账批次并录入差错明细（POST /v1/finance/reconcile/batches）。
func createFinanceReconcileBatchHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ChannelCode      string `json:"channel_code"`
			ReconcileDate    string `json:"reconcile_date"`
			BizType          string `json:"biz_type"`
			Currency         string `json:"currency"`
			LocalCount       uint32 `json:"local_count"`
			LocalAmount      string `json:"local_amount"`
			ChannelCount     uint32 `json:"channel_count"`
			ChannelAmount    string `json:"channel_amount"`
			ChannelFeeAmount string `json:"channel_fee_amount"`
			BillFileKey      string `json:"bill_file_key"`
			Diffs            []struct {
				OrderNo        string `json:"order_no"`
				ChannelOrderNo string `json:"channel_order_no"`
				DiffType       int32  `json:"diff_type"`
				LocalAmount    string `json:"local_amount"`
				ChannelAmount  string `json:"channel_amount"`
				LocalStatus    string `json:"local_status"`
				ChannelStatus  string `json:"channel_status"`
				Remark         string `json:"remark"`
			} `json:"diffs"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid create reconcile batch body"))
			return
		}
		diffs := make([]*ledgerpb.CreateReconcileDiffInput, 0, len(body.Diffs))
		for _, d := range body.Diffs {
			diffs = append(diffs, &ledgerpb.CreateReconcileDiffInput{
				OrderNo:        d.OrderNo,
				ChannelOrderNo: d.ChannelOrderNo,
				DiffType:       d.DiffType,
				LocalAmount:    d.LocalAmount,
				ChannelAmount:  d.ChannelAmount,
				LocalStatus:    d.LocalStatus,
				ChannelStatus:  d.ChannelStatus,
				Remark:         d.Remark,
			})
		}
		resp, err := svcCtx.LedgerRpc.CreateReconcileBatch(r.Context(), &ledgerpb.CreateReconcileBatchReq{
			ChannelCode:      body.ChannelCode,
			ReconcileDate:    body.ReconcileDate,
			BizType:          body.BizType,
			Currency:         body.Currency,
			LocalCount:       body.LocalCount,
			LocalAmount:      body.LocalAmount,
			ChannelCount:     body.ChannelCount,
			ChannelAmount:    body.ChannelAmount,
			ChannelFeeAmount: body.ChannelFeeAmount,
			BillFileKey:      body.BillFileKey,
			Diffs:            diffs,
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to create reconcile batch", err)
			return
		}
		writeJSON(w, http.StatusCreated, resp)
	}
}

// listFinanceReconcileDiffsHandler 分页查询对账差错明细（GET /v1/finance/reconcile/diffs）。
func listFinanceReconcileDiffsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.LedgerRpc.ListReconcileDiffs(r.Context(), &ledgerpb.ListReconcileDiffsReq{
			Page:          parseInt64(q.Get("page"), 1),
			PageSize:      parseInt64(q.Get("page_size"), 20),
			BatchNo:       q.Get("batch_no"),
			ChannelCode:   q.Get("channel_code"),
			ReconcileDate: q.Get("reconcile_date"),
			DiffType:      int32(parseInt64(q.Get("diff_type"), 0)),
			HandleStatus:  int32(parseInt64(q.Get("handle_status"), 0)),
			OrderNo:       q.Get("order_no"),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to list reconcile diffs", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// handleFinanceReconcileDiffHandler 处理三方对账差错单（POST /v1/finance/reconcile/diffs/:diff_no/handle）。
func handleFinanceReconcileDiffHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		diffNo, ok := parsePathString(r, "diff_no")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid diff_no"))
			return
		}
		var body struct {
			HandleStatus int32  `json:"handle_status"`
			AdjustNo     string `json:"adjust_no"`
			Remark       string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid handle reconcile diff body"))
			return
		}
		resp, err := svcCtx.LedgerRpc.HandleReconcileDiff(r.Context(), &ledgerpb.HandleReconcileDiffReq{
			DiffNo:       diffNo,
			HandleStatus: body.HandleStatus,
			AdjustNo:     body.AdjustNo,
			Remark:       body.Remark,
			HandlerId:    operatorAccountID(ac),
		})
		if err != nil {
			writeLedgerRPCError(w, r, "failed to handle reconcile diff", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
