package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/zeromicro/go-zero/rest/pathvar"

	"trade_go/app/admin_api/perm"
	"trade_go/app/admin_api/svc"
	ledgerpb "trade_go/app/ledger/rpc/pb"
	"trade_go/app/merchant/rpc/pb"
	payinpb "trade_go/app/payin/rpc/pb"
	payoutpb "trade_go/app/payout/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
)

// merchantGovernanceRoutes 声明商户治理域路由（KYB 审核、配置模板库与代收/代付分离批量修改）。
func merchantGovernanceRoutes(svcCtx *svc.ServiceContext) []RouteSpec {
	return []RouteSpec{
		{Method: http.MethodGet, Path: "/v1/merchant-kybs", Auth: AuthPerm, Perms: []string{perm.MerchantView, perm.MerchantKYBReview}, Handler: listMerchantKYBsHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/merchants/:id/kyb", Auth: AuthPerm, Perms: []string{perm.MerchantView, perm.MerchantKYBReview}, Handler: getMerchantKYBHandler(svcCtx)},
		{Method: http.MethodPut, Path: "/v1/merchants/:id/kyb", Auth: AuthPerm, Perms: []string{perm.MerchantEdit, perm.MerchantKYBReview}, Handler: upsertMerchantKYBHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/merchants/:id/kyb/review", Auth: AuthPerm, Perms: []string{perm.MerchantKYBReview}, Handler: reviewMerchantKYBHandler(svcCtx)},

		{Method: http.MethodGet, Path: "/v1/merchant-templates", Auth: AuthPerm, Perms: []string{perm.MerchantView, perm.MerchantCreate, perm.MerchantTemplateManage}, Handler: listMerchantTemplatesHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/merchant-templates", Auth: AuthPerm, Perms: []string{perm.MerchantTemplateManage}, Handler: upsertMerchantTemplateHandler(svcCtx)},
		{Method: http.MethodDelete, Path: "/v1/merchant-templates/:id", Auth: AuthPerm, Perms: []string{perm.MerchantTemplateManage}, Handler: deleteMerchantTemplateHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/merchant-templates/:id/use", Auth: AuthPerm, Perms: []string{perm.MerchantCreate, perm.MerchantTemplateManage}, Handler: useMerchantTemplateHandler(svcCtx)},

		{Method: http.MethodGet, Path: "/v1/merchant-batch-tasks", Auth: AuthPerm, Perms: []string{perm.MerchantView, perm.MerchantBatchEdit}, Handler: listMerchantBatchTasksHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/merchant-batch-tasks/:batch_no", Auth: AuthPerm, Perms: []string{perm.MerchantView, perm.MerchantBatchEdit}, Handler: getMerchantBatchTaskHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/merchant-batch-tasks", Auth: AuthPerm, Perms: []string{perm.MerchantBatchEdit}, Handler: createMerchantBatchTaskHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/merchant-batch-tasks/:batch_no/review", Auth: AuthPerm, Perms: []string{perm.MerchantBatchEdit}, Handler: reviewMerchantBatchTaskHandler(svcCtx)},
	}
}

func listMerchantKYBsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		rawStatus := strings.TrimSpace(q.Get("kyb_status"))
		kybStatus := int32(parseInt64(rawStatus, 0))
		resp, err := svcCtx.MerchantRpc.ListMerchantKYBs(r.Context(), &pb.ListMerchantKYBsReq{
			Page:         parseInt64(q.Get("page"), 1),
			PageSize:     parseInt64(q.Get("page_size"), 20),
			MerchantId:   parseUint64(q.Get("merchant_id")),
			KybStatus:    kybStatus,
			FilterStatus: rawStatus != "",
			RegCountry:   strings.TrimSpace(q.Get("reg_country")),
			Keyword:      strings.TrimSpace(q.Get("keyword")),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to list merchant kybs", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func getMerchantKYBHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		merchantID, ok := parsePathUint64(r, "id")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid merchant id"))
			return
		}
		resp, err := svcCtx.MerchantRpc.GetMerchantKYB(r.Context(), &pb.GetMerchantKYBReq{
			MerchantId: merchantID,
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to get merchant kyb", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func upsertMerchantKYBHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		merchantID, ok := parsePathUint64(r, "id")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid merchant id"))
			return
		}
		var body struct {
			LegalName       string `json:"legal_name"`
			DbaName         string `json:"dba_name"`
			EntityType      int32  `json:"entity_type"`
			RegCountry      string `json:"reg_country"`
			RegNo           string `json:"reg_no"`
			TaxID           string `json:"tax_id"`
			MCC             string `json:"mcc"`
			WebsiteURL      string `json:"website_url"`
			RegAddress      string `json:"reg_address"`
			ContactName     string `json:"contact_name"`
			ContactEmail    string `json:"contact_email"`
			UboInfo         string `json:"ubo_info"`
			Documents       string `json:"documents"`
			SubmitForReview bool   `json:"submit_for_review"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid merchant kyb body"))
			return
		}
		resp, err := svcCtx.MerchantRpc.UpsertMerchantKYB(r.Context(), &pb.UpsertMerchantKYBReq{
			MerchantId:      merchantID,
			LegalName:       body.LegalName,
			DbaName:         body.DbaName,
			EntityType:      body.EntityType,
			RegCountry:      body.RegCountry,
			RegNo:           body.RegNo,
			TaxId:           body.TaxID,
			Mcc:             body.MCC,
			WebsiteUrl:      body.WebsiteURL,
			RegAddress:      body.RegAddress,
			ContactName:     body.ContactName,
			ContactEmail:    body.ContactEmail,
			UboInfo:         body.UboInfo,
			Documents:       body.Documents,
			SubmitForReview: body.SubmitForReview,
			OperatorId:      operatorAccountID(ac),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to save merchant kyb", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func reviewMerchantKYBHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		merchantID, ok := parsePathUint64(r, "id")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid merchant id"))
			return
		}
		var body struct {
			TargetStatus int32  `json:"target_status"`
			RejectReason string `json:"reject_reason"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid review merchant kyb body"))
			return
		}
		resp, err := svcCtx.MerchantRpc.ReviewMerchantKYB(r.Context(), &pb.ReviewMerchantKYBReq{
			MerchantId:   merchantID,
			TargetStatus: body.TargetStatus,
			RejectReason: body.RejectReason,
			OperatorId:   operatorAccountID(ac),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to review merchant kyb", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func listMerchantTemplatesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.MerchantRpc.ListMerchantTemplates(r.Context(), &pb.ListMerchantTemplatesReq{
			Page:     parseInt64(q.Get("page"), 1),
			PageSize: parseInt64(q.Get("page_size"), 20),
			Status:   int32(parseInt64(q.Get("status"), 0)),
			Keyword:  strings.TrimSpace(q.Get("keyword")),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to list merchant templates", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func upsertMerchantTemplateHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			ID            uint64 `json:"id"`
			TemplateNo    string `json:"template_no"`
			TemplateName  string `json:"template_name"`
			Description   string `json:"description"`
			ConfigPayload string `json:"config_payload"`
			Status        int32  `json:"status"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid merchant template body"))
			return
		}
		resp, err := svcCtx.MerchantRpc.UpsertMerchantTemplate(r.Context(), &pb.UpsertMerchantTemplateReq{
			Id:            body.ID,
			TemplateNo:    body.TemplateNo,
			TemplateName:  body.TemplateName,
			Description:   body.Description,
			ConfigPayload: body.ConfigPayload,
			Status:        body.Status,
			OperatorId:    operatorAccountID(ac),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to save merchant template", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func deleteMerchantTemplateHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		id, ok := parsePathUint64(r, "id")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid template id"))
			return
		}
		resp, err := svcCtx.MerchantRpc.DeleteMerchantTemplate(r.Context(), &pb.DeleteMerchantTemplateReq{
			Id:         id,
			OperatorId: operatorAccountID(ac),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to delete merchant template", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func useMerchantTemplateHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := parsePathUint64(r, "id")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid template id"))
			return
		}
		resp, err := svcCtx.MerchantRpc.IncrementTemplateUsage(r.Context(), &pb.IncrementTemplateUsageReq{
			Id: id,
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to increment template usage", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func listMerchantBatchTasksHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.MerchantRpc.ListMerchantBatchTasks(r.Context(), &pb.ListMerchantBatchTasksReq{
			Page:     parseInt64(q.Get("page"), 1),
			PageSize: parseInt64(q.Get("page_size"), 20),
			BizType:  int32(parseInt64(q.Get("biz_type"), 0)),
			Status:   int32(parseInt64(q.Get("status"), 0)),
			BatchNo:  strings.TrimSpace(q.Get("batch_no")),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to list merchant batch tasks", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func getMerchantBatchTaskHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		batchNo := strings.TrimSpace(pathvar.Vars(r)["batch_no"])
		if batchNo == "" {
			errx.WriteError(w, r, errx.BadRequest("batch_no is required"))
			return
		}
		resp, err := svcCtx.MerchantRpc.GetMerchantBatchTask(r.Context(), &pb.GetMerchantBatchTaskReq{
			BatchNo: batchNo,
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to get merchant batch task", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func createMerchantBatchTaskHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			BatchNo          string   `json:"batch_no"`
			BizType          int32    `json:"biz_type"`
			ChangeFields     string   `json:"change_fields"`
			MethodOpType     int32    `json:"method_op_type"`
			NewConfigPayload string   `json:"new_config_payload"`
			MerchantIDs      []uint64 `json:"merchant_ids"`
			Reason           string   `json:"reason"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid create batch task body"))
			return
		}
		resp, err := svcCtx.MerchantRpc.CreateMerchantBatchTask(r.Context(), &pb.CreateMerchantBatchTaskReq{
			BatchNo:          body.BatchNo,
			BizType:          body.BizType,
			ChangeFields:     body.ChangeFields,
			MethodOpType:     body.MethodOpType,
			NewConfigPayload: body.NewConfigPayload,
			MerchantIds:      body.MerchantIDs,
			Reason:           body.Reason,
			OperatorId:       operatorAccountID(ac),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to create merchant batch task", err)
			return
		}
		writeJSON(w, http.StatusCreated, resp)
	}
}

type batchConfigPayload struct {
	PaymentMethod *batchPaymentMethodPayload `json:"payment_method,omitempty"`
	FeeRule       *batchFeeRulePayload       `json:"fee_rule,omitempty"`
	SettlePolicy  *batchSettlePolicyPayload  `json:"settle_policy,omitempty"`
	PayoutPolicy  *batchPayoutPolicyPayload  `json:"payout_policy,omitempty"`
}

type batchPaymentMethodPayload struct {
	AppID          uint64   `json:"app_id"`
	MethodCode     string   `json:"method_code"`
	MethodCodes    []string `json:"method_codes"`
	CountryCode    string   `json:"country_code"`
	Currency       string   `json:"currency"`
	MinAmount      string   `json:"min_amount"`
	MaxAmount      string   `json:"max_amount"`
	DailyLimit     string   `json:"daily_limit"`
	PayInfoEnabled *bool    `json:"pay_info_enabled"`
	ApiVersion     string   `json:"api_version"`
	Remark         string   `json:"remark"`
}

type batchFeeRulePayload struct {
	FeeScene      int32  `json:"fee_scene"`
	MethodCode    string `json:"method_code"`
	CountryCode   string `json:"country_code"`
	Currency      string `json:"currency"`
	ChannelCode   string `json:"channel_code"`
	TierType      int32  `json:"tier_type"`
	TierMinAmount string `json:"tier_min_amount"`
	TierMaxAmount string `json:"tier_max_amount"`
	CalcMode      int32  `json:"calc_mode"`
	Rate          string `json:"rate"`
	FixedFee      string `json:"fixed_fee"`
	MinFee        string `json:"min_fee"`
	MaxFee        string `json:"max_fee"`
	FeeCurrency   string `json:"fee_currency"`
	Priority      int32  `json:"priority"`
	Status        int32  `json:"status"`
	Remark        string `json:"remark"`
}

type batchSettlePolicyPayload struct {
	Currency              string  `json:"currency"`
	SettleCycleType       *int32  `json:"settle_cycle_type"`
	SettleDays            *uint32 `json:"settle_days"`
	SettleTime            *string `json:"settle_time"`
	SettleTimezone        *string `json:"settle_timezone"`
	RollingReserveEnabled *bool   `json:"rolling_reserve_enabled"`
	RollingReserveRate    *string `json:"rolling_reserve_rate"`
	RollingReserveDays    *uint32 `json:"rolling_reserve_days"`
	RollingReserveCap     *string `json:"rolling_reserve_cap"`
	FixedReserveTarget    *string `json:"fixed_reserve_target"`
	FixedReserveAutoFill  *bool   `json:"fixed_reserve_auto_fill"`
	WarnBalance           *string `json:"warn_balance"`
	Remark                string  `json:"remark"`
}

type batchPayoutPolicyPayload struct {
	AppID                  uint64  `json:"app_id"`
	Currency               string  `json:"currency"`
	DeductMode             *int32  `json:"deduct_mode"`
	BalanceRatioLimit      *string `json:"balance_ratio_limit"`
	DupCheckIntervalSec    *uint32 `json:"dup_check_interval_sec"`
	ConfirmAmountThreshold *string `json:"confirm_amount_threshold"`
	BurstWindowSec         *uint32 `json:"burst_window_sec"`
	BurstCountThreshold    *uint32 `json:"burst_count_threshold"`
	ConfirmApprovers       *string `json:"confirm_approvers"`
	ConfirmRemind1Min      *uint32 `json:"confirm_remind_1_min"`
	ConfirmRemind2Min      *uint32 `json:"confirm_remind_2_min"`
	ConfirmTimeoutMin      *uint32 `json:"confirm_timeout_min"`
	UnclaimedEnabled       *bool   `json:"unclaimed_enabled"`
	ApiVersion             *string `json:"api_version"`
	Remark                 string  `json:"remark"`
}

// reviewMerchantBatchTaskHandler 审批或驳回批量修改任务：
// 强校验 Maker-Checker 双人复核，通过后严格按 biz_type 隔离执行并逐户留存改前/改后快照与单户失败隔离。
func reviewMerchantBatchTaskHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		batchNo := strings.TrimSpace(pathvar.Vars(r)["batch_no"])
		if batchNo == "" {
			errx.WriteError(w, r, errx.BadRequest("batch_no is required"))
			return
		}
		var body struct {
			Action       int32  `json:"action"`
			RejectReason string `json:"reject_reason"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid review batch task body"))
			return
		}
		if body.Action != 1 && body.Action != 2 {
			errx.WriteError(w, r, errx.BadRequest("action must be 1 (approve) or 2 (reject)"))
			return
		}

		detail, err := svcCtx.MerchantRpc.GetMerchantBatchTask(r.Context(), &pb.GetMerchantBatchTaskReq{
			BatchNo: batchNo,
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to get merchant batch task", err)
			return
		}
		task := detail.Task
		if task == nil {
			errx.WriteError(w, r, errx.NotFound("merchant batch task not found"))
			return
		}
		if task.Status != 1 {
			errx.WriteError(w, r, errx.BadRequest("batch task is not pending approval"))
			return
		}

		reviewerID := operatorAccountID(ac)
		if reviewerID == 0 || reviewerID == task.OperatorId {
			errx.WriteError(w, r, errx.Forbidden("maker-checker violation: reviewer cannot be the same as operator"))
			return
		}

		if body.Action == 2 {
			resp, err := svcCtx.MerchantRpc.FinalizeMerchantBatchTask(r.Context(), &pb.FinalizeMerchantBatchTaskReq{
				BatchNo:      batchNo,
				Action:       2,
				ReviewerId:   reviewerID,
				RejectReason: body.RejectReason,
			})
			if err != nil {
				writeMerchantRPCError(w, r, "failed to reject merchant batch task", err)
				return
			}
			writeJSON(w, http.StatusOK, resp)
			return
		}

		var payload batchConfigPayload
		if raw := strings.TrimSpace(task.NewConfigPayload); raw != "" {
			if err := json.Unmarshal([]byte(raw), &payload); err != nil {
				errx.WriteError(w, r, errx.BadRequest("invalid task new_config_payload json"))
				return
			}
		}
		fields := splitBatchFields(task.ChangeFields)

		results := make([]*pb.BatchTaskItemResult, 0, len(detail.Items))
		for _, item := range detail.Items {
			if item == nil || item.Status != 1 {
				continue
			}
			var itemRes *pb.BatchTaskItemResult
			switch task.BizType {
			case 1:
				itemRes = executePayinBatchForMerchant(r.Context(), svcCtx, task, item, fields, &payload, reviewerID)
			case 2:
				itemRes = executePayoutBatchForMerchant(r.Context(), svcCtx, task, item, fields, &payload, reviewerID)
			default:
				itemRes = &pb.BatchTaskItemResult{
					MerchantId: item.MerchantId,
					Status:     3,
					FailReason: fmt.Sprintf("unsupported biz_type %d", task.BizType),
				}
			}
			results = append(results, itemRes)
		}

		resp, err := svcCtx.MerchantRpc.FinalizeMerchantBatchTask(r.Context(), &pb.FinalizeMerchantBatchTaskReq{
			BatchNo:     batchNo,
			Action:      1,
			ReviewerId:  reviewerID,
			ItemResults: results,
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to finalize merchant batch task", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func executePayinBatchForMerchant(
	ctx context.Context,
	svcCtx *svc.ServiceContext,
	task *pb.MerchantBatchTaskInfo,
	item *pb.MerchantBatchTaskItemInfo,
	fields []string,
	payload *batchConfigPayload,
	operatorID uint64,
) *pb.BatchTaskItemResult {
	beforeSnap := map[string]any{}
	afterSnap := map[string]any{}

	fail := func(err error) *pb.BatchTaskItemResult {
		return &pb.BatchTaskItemResult{
			MerchantId:   item.MerchantId,
			Status:       3,
			BeforeConfig: marshalBatchSnapshot(beforeSnap),
			FailReason:   err.Error(),
		}
	}

	for _, field := range fields {
		switch field {
		case "payment_method":
			if payload.PaymentMethod == nil {
				return fail(errors.New("payment_method payload is missing"))
			}
			pm := payload.PaymentMethod
			methods := collectBatchMethodCodes(pm.MethodCode, pm.MethodCodes)
			if len(methods) == 0 {
				return fail(errors.New("payment_method.method_code is required"))
			}
			listResp, err := svcCtx.PayinRpc.ListPayinMerchantProducts(ctx, &payinpb.ListPayinMerchantProductsReq{
				MerchantId:  item.MerchantId,
				AppId:       pm.AppID,
				CountryCode: strings.ToUpper(strings.TrimSpace(pm.CountryCode)),
				Currency:    strings.ToUpper(strings.TrimSpace(pm.Currency)),
			})
			if err != nil {
				return fail(fmt.Errorf("list payin products: %w", err))
			}
			beforeSnap["payment_method"] = listResp.Items
			byCode := make(map[string]*payinpb.PayinMerchantProductInfo, len(listResp.Items))
			for _, existing := range listResp.Items {
				if existing != nil {
					byCode[strings.ToUpper(existing.MethodCode)] = existing
				}
			}

			remark := fallbackRemark(pm.Remark, "batch:"+task.BatchNo)
			country := strings.ToUpper(strings.TrimSpace(pm.CountryCode))
			currency := strings.ToUpper(strings.TrimSpace(pm.Currency))
			minAmt := defaultAmountStr(pm.MinAmount, "0")
			maxAmt := defaultAmountStr(pm.MaxAmount, "0")
			dailyLimit := defaultAmountStr(pm.DailyLimit, "0")
			payInfoEnabled := false
			if pm.PayInfoEnabled != nil {
				payInfoEnabled = *pm.PayInfoEnabled
			}
			updatedProducts := make([]*payinpb.PayinMerchantProductInfo, 0, len(methods))

			switch task.MethodOpType {
			case 2: // 移除（停用指定支付方式）
				for _, code := range methods {
					existing := byCode[code]
					if existing == nil {
						continue
					}
					res, err := svcCtx.PayinRpc.UpsertPayinMerchantProduct(ctx, &payinpb.UpsertPayinMerchantProductReq{
						Id:             existing.Id,
						MerchantId:     existing.MerchantId,
						AppId:          existing.AppId,
						MethodCode:     existing.MethodCode,
						CountryCode:    existing.CountryCode,
						Currency:       existing.Currency,
						MinAmount:      existing.MinAmount,
						MaxAmount:      existing.MaxAmount,
						DailyLimit:     existing.DailyLimit,
						PayInfoEnabled: existing.PayInfoEnabled,
						ApiVersion:     existing.ApiVersion,
						Status:         2,
						Remark:         remark,
						OperatorId:     operatorID,
					})
					if err != nil {
						return fail(fmt.Errorf("disable payin product %s: %w", code, err))
					}
					updatedProducts = append(updatedProducts, res.Item)
				}
			case 3: // 替换：先停用非目标启用项，再启用目标项
				wanted := make(map[string]struct{}, len(methods))
				for _, code := range methods {
					wanted[code] = struct{}{}
				}
				for _, existing := range listResp.Items {
					if existing == nil || existing.Status != 1 {
						continue
					}
					if _, keep := wanted[strings.ToUpper(existing.MethodCode)]; keep {
						continue
					}
					if _, err := svcCtx.PayinRpc.UpsertPayinMerchantProduct(ctx, &payinpb.UpsertPayinMerchantProductReq{
						Id:             existing.Id,
						MerchantId:     existing.MerchantId,
						AppId:          existing.AppId,
						MethodCode:     existing.MethodCode,
						CountryCode:    existing.CountryCode,
						Currency:       existing.Currency,
						MinAmount:      existing.MinAmount,
						MaxAmount:      existing.MaxAmount,
						DailyLimit:     existing.DailyLimit,
						PayInfoEnabled: existing.PayInfoEnabled,
						ApiVersion:     existing.ApiVersion,
						Status:         2,
						Remark:         remark,
						OperatorId:     operatorID,
					}); err != nil {
						return fail(fmt.Errorf("replace disable payin product %s: %w", existing.MethodCode, err))
					}
				}
				fallthrough
			default: // 1:增加（或 3:替换后的目标项启用）
				for _, code := range methods {
					var existingID uint64
					if existing := byCode[code]; existing != nil {
						existingID = existing.Id
					}
					res, err := svcCtx.PayinRpc.UpsertPayinMerchantProduct(ctx, &payinpb.UpsertPayinMerchantProductReq{
						Id:             existingID,
						MerchantId:     item.MerchantId,
						AppId:          pm.AppID,
						MethodCode:     code,
						CountryCode:    country,
						Currency:       currency,
						MinAmount:      minAmt,
						MaxAmount:      maxAmt,
						DailyLimit:     dailyLimit,
						PayInfoEnabled: payInfoEnabled,
						ApiVersion:     strings.TrimSpace(pm.ApiVersion),
						Status:         1,
						Remark:         remark,
						OperatorId:     operatorID,
					})
					if err != nil {
						return fail(fmt.Errorf("upsert payin product %s: %w", code, err))
					}
					updatedProducts = append(updatedProducts, res.Item)
				}
			}
			afterSnap["payment_method"] = updatedProducts

		case "fee_rule":
			if payload.FeeRule == nil {
				return fail(errors.New("fee_rule payload is missing"))
			}
			fr := payload.FeeRule
			targetVal := strconv.FormatUint(item.MerchantId, 10)
			feeScene := fr.FeeScene
			if feeScene == 0 {
				feeScene = 1
			}
			calcMode := fr.CalcMode
			if calcMode == 0 {
				calcMode = 1
			}
			st := fr.Status
			if st == 0 {
				st = 1
			}
			listResp, err := svcCtx.PayinRpc.ListPayinFeeRules(ctx, &payinpb.ListPayinFeeRulesReq{
				TargetType:  4,
				TargetValue: targetVal,
				FeeScene:    feeScene,
				MethodCode:  strings.ToUpper(strings.TrimSpace(fr.MethodCode)),
				CountryCode: strings.ToUpper(strings.TrimSpace(fr.CountryCode)),
				Currency:    strings.ToUpper(strings.TrimSpace(fr.Currency)),
				ChannelCode: strings.TrimSpace(fr.ChannelCode),
			})
			if err != nil {
				return fail(fmt.Errorf("list payin fee rules: %w", err))
			}
			beforeSnap["fee_rule"] = listResp.Items
			var matchID uint64
			var ruleCode string
			if len(listResp.Items) > 0 && listResp.Items[0] != nil {
				matchID = listResp.Items[0].Id
				ruleCode = listResp.Items[0].RuleCode
			}
			res, err := svcCtx.PayinRpc.UpsertPayinFeeRule(ctx, &payinpb.UpsertPayinFeeRuleReq{
				Id:          matchID,
				RuleCode:    ruleCode,
				TargetType:  4,
				TargetValue: targetVal,
				FeeScene:    feeScene,
				MethodCode:  strings.ToUpper(strings.TrimSpace(fr.MethodCode)),
				CountryCode: strings.ToUpper(strings.TrimSpace(fr.CountryCode)),
				Currency:    strings.ToUpper(strings.TrimSpace(fr.Currency)),
				ChannelCode: strings.TrimSpace(fr.ChannelCode),
				CalcMode:    calcMode,
				Rate:        defaultAmountStr(fr.Rate, "0"),
				FixedFee:    defaultAmountStr(fr.FixedFee, "0"),
				MinFee:      defaultAmountStr(fr.MinFee, "0"),
				MaxFee:      defaultAmountStr(fr.MaxFee, "0"),
				FeeCurrency: strings.ToUpper(strings.TrimSpace(fr.FeeCurrency)),
				Priority:    fr.Priority,
				Status:      st,
				Remark:      fallbackRemark(fr.Remark, "batch:"+task.BatchNo),
				OperatorId:  operatorID,
			})
			if err != nil {
				return fail(fmt.Errorf("upsert payin fee rule: %w", err))
			}
			afterSnap["fee_rule"] = res.Item

		case "settle_policy":
			if payload.SettlePolicy == nil {
				return fail(errors.New("settle_policy payload is missing"))
			}
			sp := payload.SettlePolicy
			accResp, err := svcCtx.LedgerRpc.ListAccounts(ctx, &ledgerpb.ListAccountsReq{
				Page:      1,
				PageSize:  20,
				OwnerType: 1,
				OwnerId:   item.MerchantId,
				Currency:  strings.ToUpper(strings.TrimSpace(sp.Currency)),
			})
			if err != nil {
				return fail(fmt.Errorf("list merchant ledger accounts: %w", err))
			}
			if len(accResp.Items) == 0 || accResp.Items[0] == nil {
				return fail(errors.New("merchant ledger account not found"))
			}
			account := accResp.Items[0]
			polResp, err := svcCtx.LedgerRpc.GetAccountPolicy(ctx, &ledgerpb.GetAccountPolicyReq{
				AccountId: account.Id,
			})
			if err != nil {
				return fail(fmt.Errorf("get account policy: %w", err))
			}
			beforeSnap["settle_policy"] = polResp.Policy

			req := &ledgerpb.UpsertAccountPolicyReq{
				AccountId:       account.Id,
				SettleCycleType: 2,
				SettleDays:      1,
				SettleTime:      "00:00",
				SettleTimezone:  "UTC",
				WithdrawFeeType: 1,
				Remark:          fallbackRemark(sp.Remark, "batch:"+task.BatchNo),
				OperatorId:      operatorID,
			}
			if polResp.Exists && polResp.Policy != nil {
				p := polResp.Policy
				req.SettleCycleType = p.SettleCycleType
				req.SettleDays = p.SettleDays
				req.SettleTime = p.SettleTime
				req.SettleTimezone = p.SettleTimezone
				req.RollingReserveEnabled = p.RollingReserveEnabled
				req.RollingReserveRate = p.RollingReserveRate
				req.RollingReserveDays = p.RollingReserveDays
				req.RollingReserveCap = p.RollingReserveCap
				req.FixedReserveTarget = p.FixedReserveTarget
				req.FixedReserveAutoFill = p.FixedReserveAutoFill
				req.AdvanceEnabled = p.AdvanceEnabled
				req.AdvanceLimit = p.AdvanceLimit
				req.AdvanceAutoRepay = p.AdvanceAutoRepay
				req.WarnBalance = p.WarnBalance
				req.WithdrawFeeType = p.WithdrawFeeType
				req.WithdrawFeeRate = p.WithdrawFeeRate
				req.WithdrawFeeFixed = p.WithdrawFeeFixed
				req.WithdrawFxMarkup = p.WithdrawFxMarkup
			}
			if sp.SettleCycleType != nil {
				req.SettleCycleType = *sp.SettleCycleType
			}
			if sp.SettleDays != nil {
				req.SettleDays = *sp.SettleDays
			}
			if sp.SettleTime != nil {
				req.SettleTime = *sp.SettleTime
			}
			if sp.SettleTimezone != nil {
				req.SettleTimezone = *sp.SettleTimezone
			}
			if sp.RollingReserveEnabled != nil {
				req.RollingReserveEnabled = *sp.RollingReserveEnabled
			}
			if sp.RollingReserveRate != nil {
				req.RollingReserveRate = *sp.RollingReserveRate
			}
			if sp.RollingReserveDays != nil {
				req.RollingReserveDays = *sp.RollingReserveDays
			}
			if sp.RollingReserveCap != nil {
				req.RollingReserveCap = *sp.RollingReserveCap
			}
			if sp.FixedReserveTarget != nil {
				req.FixedReserveTarget = *sp.FixedReserveTarget
			}
			if sp.FixedReserveAutoFill != nil {
				req.FixedReserveAutoFill = *sp.FixedReserveAutoFill
			}
			if sp.WarnBalance != nil {
				req.WarnBalance = *sp.WarnBalance
			}

			res, err := svcCtx.LedgerRpc.UpsertAccountPolicy(ctx, req)
			if err != nil {
				return fail(fmt.Errorf("upsert account policy: %w", err))
			}
			afterSnap["settle_policy"] = res.Policy
		default:
			return fail(fmt.Errorf("unsupported payin field: %s", field))
		}
	}

	return &pb.BatchTaskItemResult{
		MerchantId:   item.MerchantId,
		Status:       2,
		BeforeConfig: marshalBatchSnapshot(beforeSnap),
		AfterConfig:  marshalBatchSnapshot(afterSnap),
	}
}

func executePayoutBatchForMerchant(
	ctx context.Context,
	svcCtx *svc.ServiceContext,
	task *pb.MerchantBatchTaskInfo,
	item *pb.MerchantBatchTaskItemInfo,
	fields []string,
	payload *batchConfigPayload,
	operatorID uint64,
) *pb.BatchTaskItemResult {
	beforeSnap := map[string]any{}
	afterSnap := map[string]any{}

	fail := func(err error) *pb.BatchTaskItemResult {
		return &pb.BatchTaskItemResult{
			MerchantId:   item.MerchantId,
			Status:       3,
			BeforeConfig: marshalBatchSnapshot(beforeSnap),
			FailReason:   err.Error(),
		}
	}

	for _, field := range fields {
		switch field {
		case "payment_method":
			if payload.PaymentMethod == nil {
				return fail(errors.New("payment_method payload is missing"))
			}
			pm := payload.PaymentMethod
			methods := collectBatchMethodCodes(pm.MethodCode, pm.MethodCodes)
			if len(methods) == 0 {
				return fail(errors.New("payment_method.method_code is required"))
			}
			listResp, err := svcCtx.PayoutRpc.ListPayoutMerchantProducts(ctx, &payoutpb.ListPayoutMerchantProductsReq{
				MerchantId:  item.MerchantId,
				AppId:       pm.AppID,
				CountryCode: strings.ToUpper(strings.TrimSpace(pm.CountryCode)),
				Currency:    strings.ToUpper(strings.TrimSpace(pm.Currency)),
			})
			if err != nil {
				return fail(fmt.Errorf("list payout products: %w", err))
			}
			beforeSnap["payment_method"] = listResp.Items
			byCode := make(map[string]*payoutpb.PayoutMerchantProductInfo, len(listResp.Items))
			for _, existing := range listResp.Items {
				if existing != nil {
					byCode[strings.ToUpper(existing.MethodCode)] = existing
				}
			}

			remark := fallbackRemark(pm.Remark, "batch:"+task.BatchNo)
			country := strings.ToUpper(strings.TrimSpace(pm.CountryCode))
			currency := strings.ToUpper(strings.TrimSpace(pm.Currency))
			minAmt := defaultAmountStr(pm.MinAmount, "0")
			maxAmt := defaultAmountStr(pm.MaxAmount, "0")
			dailyLimit := defaultAmountStr(pm.DailyLimit, "0")
			updatedProducts := make([]*payoutpb.PayoutMerchantProductInfo, 0, len(methods))

			switch task.MethodOpType {
			case 2:
				for _, code := range methods {
					existing := byCode[code]
					if existing == nil {
						continue
					}
					res, err := svcCtx.PayoutRpc.UpsertPayoutMerchantProduct(ctx, &payoutpb.UpsertPayoutMerchantProductReq{
						Id:          existing.Id,
						MerchantId:  existing.MerchantId,
						AppId:       existing.AppId,
						MethodCode:  existing.MethodCode,
						CountryCode: existing.CountryCode,
						Currency:    existing.Currency,
						MinAmount:   existing.MinAmount,
						MaxAmount:   existing.MaxAmount,
						DailyLimit:  existing.DailyLimit,
						Status:      2,
						Remark:      remark,
						OperatorId:  operatorID,
					})
					if err != nil {
						return fail(fmt.Errorf("disable payout product %s: %w", code, err))
					}
					updatedProducts = append(updatedProducts, res.Item)
				}
			case 3:
				wanted := make(map[string]struct{}, len(methods))
				for _, code := range methods {
					wanted[code] = struct{}{}
				}
				for _, existing := range listResp.Items {
					if existing == nil || existing.Status != 1 {
						continue
					}
					if _, keep := wanted[strings.ToUpper(existing.MethodCode)]; keep {
						continue
					}
					if _, err := svcCtx.PayoutRpc.UpsertPayoutMerchantProduct(ctx, &payoutpb.UpsertPayoutMerchantProductReq{
						Id:          existing.Id,
						MerchantId:  existing.MerchantId,
						AppId:       existing.AppId,
						MethodCode:  existing.MethodCode,
						CountryCode: existing.CountryCode,
						Currency:    existing.Currency,
						MinAmount:   existing.MinAmount,
						MaxAmount:   existing.MaxAmount,
						DailyLimit:  existing.DailyLimit,
						Status:      2,
						Remark:      remark,
						OperatorId:  operatorID,
					}); err != nil {
						return fail(fmt.Errorf("replace disable payout product %s: %w", existing.MethodCode, err))
					}
				}
				fallthrough
			default:
				for _, code := range methods {
					var existingID uint64
					if existing := byCode[code]; existing != nil {
						existingID = existing.Id
					}
					res, err := svcCtx.PayoutRpc.UpsertPayoutMerchantProduct(ctx, &payoutpb.UpsertPayoutMerchantProductReq{
						Id:          existingID,
						MerchantId:  item.MerchantId,
						AppId:       pm.AppID,
						MethodCode:  code,
						CountryCode: country,
						Currency:    currency,
						MinAmount:   minAmt,
						MaxAmount:   maxAmt,
						DailyLimit:  dailyLimit,
						Status:      1,
						Remark:      remark,
						OperatorId:  operatorID,
					})
					if err != nil {
						return fail(fmt.Errorf("upsert payout product %s: %w", code, err))
					}
					updatedProducts = append(updatedProducts, res.Item)
				}
			}
			afterSnap["payment_method"] = updatedProducts

		case "fee_rule":
			if payload.FeeRule == nil {
				return fail(errors.New("fee_rule payload is missing"))
			}
			fr := payload.FeeRule
			targetVal := strconv.FormatUint(item.MerchantId, 10)
			feeScene := fr.FeeScene
			if feeScene == 0 {
				feeScene = 1
			}
			calcMode := fr.CalcMode
			if calcMode == 0 {
				calcMode = 1
			}
			st := fr.Status
			if st == 0 {
				st = 1
			}
			listResp, err := svcCtx.PayoutRpc.ListPayoutFeeRules(ctx, &payoutpb.ListPayoutFeeRulesReq{
				TargetType:  4,
				TargetValue: targetVal,
				FeeScene:    feeScene,
				MethodCode:  strings.ToUpper(strings.TrimSpace(fr.MethodCode)),
				CountryCode: strings.ToUpper(strings.TrimSpace(fr.CountryCode)),
				Currency:    strings.ToUpper(strings.TrimSpace(fr.Currency)),
				ChannelCode: strings.TrimSpace(fr.ChannelCode),
			})
			if err != nil {
				return fail(fmt.Errorf("list payout fee rules: %w", err))
			}
			beforeSnap["fee_rule"] = listResp.Items
			var matchID uint64
			var ruleCode string
			if len(listResp.Items) > 0 && listResp.Items[0] != nil {
				matchID = listResp.Items[0].Id
				ruleCode = listResp.Items[0].RuleCode
			}
			res, err := svcCtx.PayoutRpc.UpsertPayoutFeeRule(ctx, &payoutpb.UpsertPayoutFeeRuleReq{
				Id:            matchID,
				RuleCode:      ruleCode,
				TargetType:    4,
				TargetValue:   targetVal,
				FeeScene:      feeScene,
				MethodCode:    strings.ToUpper(strings.TrimSpace(fr.MethodCode)),
				CountryCode:   strings.ToUpper(strings.TrimSpace(fr.CountryCode)),
				Currency:      strings.ToUpper(strings.TrimSpace(fr.Currency)),
				ChannelCode:   strings.TrimSpace(fr.ChannelCode),
				TierType:      fr.TierType,
				TierMinAmount: defaultAmountStr(fr.TierMinAmount, "0"),
				TierMaxAmount: defaultAmountStr(fr.TierMaxAmount, "0"),
				CalcMode:      calcMode,
				Rate:          defaultAmountStr(fr.Rate, "0"),
				FixedFee:      defaultAmountStr(fr.FixedFee, "0"),
				MinFee:        defaultAmountStr(fr.MinFee, "0"),
				MaxFee:        defaultAmountStr(fr.MaxFee, "0"),
				FeeCurrency:   strings.ToUpper(strings.TrimSpace(fr.FeeCurrency)),
				Priority:      fr.Priority,
				Status:        st,
				Remark:        fallbackRemark(fr.Remark, "batch:"+task.BatchNo),
				OperatorId:    operatorID,
			})
			if err != nil {
				return fail(fmt.Errorf("upsert payout fee rule: %w", err))
			}
			afterSnap["fee_rule"] = res.Item

		case "payout_policy":
			if payload.PayoutPolicy == nil {
				return fail(errors.New("payout_policy payload is missing"))
			}
			pp := payload.PayoutPolicy
			currency := strings.ToUpper(strings.TrimSpace(pp.Currency))
			listResp, err := svcCtx.PayoutRpc.ListPayoutMerchantPolicies(ctx, &payoutpb.ListPayoutMerchantPoliciesReq{
				MerchantId: item.MerchantId,
				AppId:      pp.AppID,
				Currency:   currency,
			})
			if err != nil {
				return fail(fmt.Errorf("list payout policies: %w", err))
			}
			beforeSnap["payout_policy"] = listResp.Items

			req := &payoutpb.UpsertPayoutMerchantPolicyReq{
				MerchantId:        item.MerchantId,
				AppId:             pp.AppID,
				Currency:          currency,
				DeductMode:        1,
				BalanceRatioLimit: "1",
				BurstWindowSec:    5,
				Remark:            fallbackRemark(pp.Remark, "batch:"+task.BatchNo),
				OperatorId:        operatorID,
			}
			if len(listResp.Items) > 0 && listResp.Items[0] != nil {
				cur := listResp.Items[0]
				req.DeductMode = cur.DeductMode
				req.BalanceRatioLimit = cur.BalanceRatioLimit
				req.DupCheckIntervalSec = cur.DupCheckIntervalSec
				req.ConfirmAmountThreshold = cur.ConfirmAmountThreshold
				req.BurstWindowSec = cur.BurstWindowSec
				req.BurstCountThreshold = cur.BurstCountThreshold
				req.ConfirmApprovers = cur.ConfirmApprovers
				req.ConfirmRemind_1Min = cur.ConfirmRemind_1Min
				req.ConfirmRemind_2Min = cur.ConfirmRemind_2Min
				req.ConfirmTimeoutMin = cur.ConfirmTimeoutMin
				req.UnclaimedEnabled = cur.UnclaimedEnabled
				req.ApiVersion = cur.ApiVersion
			}
			if pp.DeductMode != nil {
				req.DeductMode = *pp.DeductMode
			}
			if pp.BalanceRatioLimit != nil {
				req.BalanceRatioLimit = *pp.BalanceRatioLimit
			}
			if pp.DupCheckIntervalSec != nil {
				req.DupCheckIntervalSec = *pp.DupCheckIntervalSec
			}
			if pp.ConfirmAmountThreshold != nil {
				req.ConfirmAmountThreshold = *pp.ConfirmAmountThreshold
			}
			if pp.BurstWindowSec != nil {
				req.BurstWindowSec = *pp.BurstWindowSec
			}
			if pp.BurstCountThreshold != nil {
				req.BurstCountThreshold = *pp.BurstCountThreshold
			}
			if pp.ConfirmApprovers != nil {
				req.ConfirmApprovers = *pp.ConfirmApprovers
			}
			if pp.ConfirmRemind1Min != nil {
				req.ConfirmRemind_1Min = *pp.ConfirmRemind1Min
			}
			if pp.ConfirmRemind2Min != nil {
				req.ConfirmRemind_2Min = *pp.ConfirmRemind2Min
			}
			if pp.ConfirmTimeoutMin != nil {
				req.ConfirmTimeoutMin = *pp.ConfirmTimeoutMin
			}
			if pp.UnclaimedEnabled != nil {
				req.UnclaimedEnabled = *pp.UnclaimedEnabled
			}
			if pp.ApiVersion != nil {
				req.ApiVersion = *pp.ApiVersion
			}
			res, err := svcCtx.PayoutRpc.UpsertPayoutMerchantPolicy(ctx, req)
			if err != nil {
				return fail(fmt.Errorf("upsert payout merchant policy: %w", err))
			}
			afterSnap["payout_policy"] = res.Item
		default:
			return fail(fmt.Errorf("unsupported payout field: %s", field))
		}
	}

	return &pb.BatchTaskItemResult{
		MerchantId:   item.MerchantId,
		Status:       2,
		BeforeConfig: marshalBatchSnapshot(beforeSnap),
		AfterConfig:  marshalBatchSnapshot(afterSnap),
	}
}

func splitBatchFields(raw string) []string {
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if f := strings.TrimSpace(strings.ToLower(p)); f != "" {
			out = append(out, f)
		}
	}
	return out
}

func collectBatchMethodCodes(single string, list []string) []string {
	seen := make(map[string]struct{})
	out := make([]string, 0, 1+len(list))
	add := func(s string) {
		for _, part := range strings.Split(s, ",") {
			code := strings.ToUpper(strings.TrimSpace(part))
			if code == "" {
				continue
			}
			if _, ok := seen[code]; ok {
				continue
			}
			seen[code] = struct{}{}
			out = append(out, code)
		}
	}
	add(single)
	for _, item := range list {
		add(item)
	}
	return out
}

func defaultAmountStr(val, fallback string) string {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return fallback
	}
	return trimmed
}

func fallbackRemark(val, fallback string) string {
	trimmed := strings.TrimSpace(val)
	if trimmed == "" {
		return fallback
	}
	return trimmed
}

func marshalBatchSnapshot(snap map[string]any) string {
	if len(snap) == 0 {
		return ""
	}
	raw, err := json.Marshal(snap)
	if err != nil {
		return ""
	}
	return string(raw)
}
