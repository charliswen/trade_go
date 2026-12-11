package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"github.com/zeromicro/go-zero/rest/pathvar"

	"trade_go/app/admin_api/svc"
	"trade_go/app/channel/router"
	chpb "trade_go/app/channel/rpc/pb"
	mchpb "trade_go/app/merchant/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
)

// --- 1. 通道自动熔断规则与人工恢复 ---

func listCircuitRulesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListCircuitRules(r.Context(), &chpb.ListCircuitRulesReq{
			BizType:     int32(parseInt64(q.Get("biz_type"), 0)),
			ChannelCode: q.Get("channel_code"),
			Status:      int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list circuit rules", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func upsertCircuitRuleHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		RuleCode           string `json:"rule_code"`
		RuleName           string `json:"rule_name"`
		BizType            int32  `json:"biz_type"`
		ChannelCode        string `json:"channel_code"`
		ChannelAccountID   uint64 `json:"channel_account_id"`
		WindowSeconds      int64  `json:"window_seconds"`
		MinRequests        int64  `json:"min_requests"`
		MinSuccessRate     string `json:"min_success_rate"`
		MaxConsecFails     int64  `json:"max_consec_fails"`
		MaxAvgLatencyMs    int64  `json:"max_avg_latency_ms"`
		TimeoutThresholdMs int64  `json:"timeout_threshold_ms"`
		RecoverRate        string `json:"recover_rate"`
		TriggerMode        int32  `json:"trigger_mode"`
		ActionType         int32  `json:"action_type"`
		DegradeWeight      int64  `json:"degrade_weight"`
		CooldownSeconds    int64  `json:"cooldown_seconds"`
		HalfOpenProbes     int64  `json:"half_open_probes"`
		AutoRecover        bool   `json:"auto_recover"`
		NotifyEnabled      bool   `json:"notify_enabled"`
		Status             int32  `json:"status"`
		Remark             string `json:"remark"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var req reqBody
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid JSON body"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.ChannelRpc.UpsertCircuitRule(r.Context(), &chpb.UpsertCircuitRuleReq{
			RuleCode:           req.RuleCode,
			RuleName:           req.RuleName,
			BizType:            req.BizType,
			ChannelCode:        req.ChannelCode,
			ChannelAccountId:   req.ChannelAccountID,
			WindowSeconds:      req.WindowSeconds,
			MinRequests:        req.MinRequests,
			MinSuccessRate:     req.MinSuccessRate,
			MaxConsecFails:     req.MaxConsecFails,
			MaxAvgLatencyMs:    req.MaxAvgLatencyMs,
			TimeoutThresholdMs: req.TimeoutThresholdMs,
			RecoverRate:        req.RecoverRate,
			TriggerMode:        req.TriggerMode,
			ActionType:         req.ActionType,
			DegradeWeight:      req.DegradeWeight,
			CooldownSeconds:    req.CooldownSeconds,
			HalfOpenProbes:     req.HalfOpenProbes,
			AutoRecover:        req.AutoRecover,
			NotifyEnabled:      req.NotifyEnabled,
			Status:             req.Status,
			Remark:             req.Remark,
			OperatorId:         operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to upsert circuit rule", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func resetCircuitStateHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		BizType              int32  `json:"biz_type"`
		ChannelCode          string `json:"channel_code"`
		ChannelAccountID     uint64 `json:"channel_account_id"`
		MethodCode           string `json:"method_code"`
		Currency             string `json:"currency"`
		RecoverAccountStatus bool   `json:"recover_account_status"`
		Reason               string `json:"reason"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var req reqBody
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid JSON body"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.ChannelRpc.ResetCircuitState(r.Context(), &chpb.ResetCircuitStateReq{
			BizType:              req.BizType,
			ChannelCode:          req.ChannelCode,
			ChannelAccountId:     req.ChannelAccountID,
			MethodCode:           req.MethodCode,
			Currency:             req.Currency,
			RecoverAccountStatus: req.RecoverAccountStatus,
			Reason:               req.Reason,
			OperatorId:           operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to reset circuit state", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listCircuitStatesHandler 查询实时四维状态，零样本和空列表也保留明确的汇总值。
func listCircuitStatesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		var bizType int64
		if raw := q.Get("biz_type"); raw != "" {
			var err error
			bizType, err = strconv.ParseInt(raw, 10, 32)
			if err != nil || bizType < 0 || bizType > 2 {
				errx.WriteError(w, r, errx.BadRequest("biz_type must be 0, 1 or 2"))
				return
			}
		}
		resp, err := svcCtx.ChannelRpc.ListCircuitStates(r.Context(), &chpb.ListCircuitStatesReq{
			BizType: int32(bizType), Currency: q.Get("currency"), State: q.Get("state"), Keyword: q.Get("keyword"),
			ChannelCode: q.Get("channel_code"), MethodCode: q.Get("method_code"),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list circuit states", err)
			return
		}
		items := resp.GetItems()
		if items == nil {
			items = []*chpb.CircuitStateInfo{}
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"items": items, "total_count": resp.GetTotalCount(), "closed_count": resp.GetClosedCount(),
			"half_open_count": resp.GetHalfOpenCount(), "open_count": resp.GetOpenCount(),
			"weighted_success_rate": resp.GetWeightedSuccessRate(), "global_config": globalCircuitConfigJSON(resp.GetGlobalConfig()),
		})
	}
}

// setCircuitStateHandler 从认证上下文填充操作人，不信任请求体提供的操作人。
func setCircuitStateHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req chpb.SetCircuitStateReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid JSON body"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		req.OperatorId = operatorAccountID(ac)
		resp, err := svcCtx.ChannelRpc.SetCircuitState(r.Context(), &req)
		if err != nil {
			writeChannelRPCError(w, r, "failed to set circuit state", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func globalCircuitConfigJSON(config *chpb.GlobalCircuitConfig) map[string]any {
	return map[string]any{
		"window_minutes": config.GetWindowMinutes(), "min_samples": config.GetMinSamples(),
		"min_success_rate": config.GetMinSuccessRate(), "max_consec_failures": config.GetMaxConsecFailures(),
		"timeout_threshold_ms": config.GetTimeoutThresholdMs(), "cooldown_seconds": config.GetCooldownSeconds(),
		"half_open_probes": config.GetHalfOpenProbes(), "recover_rate": config.GetRecoverRate(),
		"updated_at": config.GetUpdatedAt(),
	}
}

// getGlobalCircuitConfigHandler 返回代收和代付共用的默认阈值。
func getGlobalCircuitConfigHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp, err := svcCtx.ChannelRpc.GetGlobalCircuitConfig(r.Context(), &chpb.GetGlobalCircuitConfigReq{})
		if err != nil {
			writeChannelRPCError(w, r, "failed to get global circuit config", err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"config": globalCircuitConfigJSON(resp.GetConfig())})
	}
}

// saveGlobalCircuitConfigHandler 将请求体的八项阈值与已认证操作人提交到 RPC。
func saveGlobalCircuitConfigHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var config chpb.GlobalCircuitConfig
		if err := json.NewDecoder(r.Body).Decode(&config); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid JSON body"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.ChannelRpc.SaveGlobalCircuitConfig(r.Context(), &chpb.SaveGlobalCircuitConfigReq{
			Config: &config, OperatorId: operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to save global circuit config", err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"config": globalCircuitConfigJSON(resp.GetConfig())})
	}
}

// --- 2. 通道定时维护/营业窗口计划 ---

func listChannelSchedulesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListChannelSchedules(r.Context(), &chpb.ListChannelSchedulesReq{
			ScopeType: int32(parseInt64(q.Get("scope_type"), 0)),
			ScopeId:   uint64(parseInt64(q.Get("scope_id"), 0)),
			Status:    int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list channel schedules", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func upsertChannelScheduleHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		ScheduleCode string `json:"schedule_code"`
		ScheduleName string `json:"schedule_name"`
		ScopeType    int32  `json:"scope_type"`
		ScopeID      uint64 `json:"scope_id"`
		ActionType   int32  `json:"action_type"`
		TargetWeight int64  `json:"target_weight"`
		ScheduleType int32  `json:"schedule_type"`
		Timezone     string `json:"timezone"`
		Weekdays     string `json:"weekdays"`
		StartTime    string `json:"start_time"`
		EndTime      string `json:"end_time"`
		StartAt      string `json:"start_at"`
		EndAt        string `json:"end_at"`
		Status       int32  `json:"status"`
		Remark       string `json:"remark"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var req reqBody
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid JSON body"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.ChannelRpc.UpsertChannelSchedule(r.Context(), &chpb.UpsertChannelScheduleReq{
			ScheduleCode: req.ScheduleCode,
			ScheduleName: req.ScheduleName,
			ScopeType:    req.ScopeType,
			ScopeId:      req.ScopeID,
			ActionType:   req.ActionType,
			TargetWeight: req.TargetWeight,
			ScheduleType: req.ScheduleType,
			Timezone:     req.Timezone,
			Weekdays:     req.Weekdays,
			StartTime:    req.StartTime,
			EndTime:      req.EndTime,
			StartAt:      req.StartAt,
			EndAt:        req.EndAt,
			Status:       req.Status,
			Remark:       req.Remark,
			OperatorId:   operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to upsert channel schedule", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func deleteChannelScheduleHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code := strings.TrimSpace(pathvar.Vars(r)["code"])
		if code == "" {
			errx.WriteError(w, r, errx.BadRequest("schedule code is required"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.ChannelRpc.DeleteChannelSchedule(r.Context(), &chpb.DeleteChannelScheduleReq{
			ScheduleCode: code,
			OperatorId:   operatorAccountID(ac),
			Reason:       r.URL.Query().Get("reason"),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to delete channel schedule", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// --- 3. 全局/分组/商户路由规则管理 ---

func listRouteRulesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListRouteRules(r.Context(), &chpb.ListRouteRulesReq{
			BizType:     int32(parseInt64(q.Get("biz_type"), 0)),
			TargetType:  int32(parseInt64(q.Get("target_type"), 0)),
			TargetId:    uint64(parseInt64(q.Get("target_id"), 0)),
			CountryCode: q.Get("country_code"),
			Currency:    q.Get("currency"),
			Status:      int32(parseInt64(q.Get("status"), 0)),
			PolicyId:    uint64(parseInt64(q.Get("policy_id"), 0)),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list route rules", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func upsertRouteRuleHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type targetBody struct {
		ChannelProductID uint64 `json:"channel_product_id"`
		ChannelAccountID uint64 `json:"channel_account_id"`
		ChannelCode      string `json:"channel_code"`
		Weight           int64  `json:"weight"`
		Sort             int64  `json:"sort"`
		Status           int32  `json:"status"`
	}
	type reqBody struct {
		RuleCode        string       `json:"rule_code"`
		RuleName        string       `json:"rule_name"`
		PolicyID        uint64       `json:"policy_id"`
		BizType         int32        `json:"biz_type"`
		TargetType      int32        `json:"target_type"`
		TargetID        uint64       `json:"target_id"`
		MethodCode      string       `json:"method_code"`
		CountryCode     string       `json:"country_code"`
		Currency        string       `json:"currency"`
		MCC             string       `json:"mcc"`
		CardBinPrefix   string       `json:"card_bin_prefix"`
		MinAmount       string       `json:"min_amount"`
		MaxAmount       string       `json:"max_amount"`
		Strategy        int32        `json:"strategy"`
		EnableFailover  bool         `json:"enable_failover"`
		CustomCbRate    string       `json:"custom_cb_rate"`
		ConsecSwitchCnt int64        `json:"consec_switch_cnt"`
		Priority        int64        `json:"priority"`
		Status          int32        `json:"status"`
		Remark          string       `json:"remark"`
		Targets         []targetBody `json:"targets"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var req reqBody
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid JSON body"))
			return
		}
		pbTargets := make([]*chpb.RouteRuleTargetInfo, 0, len(req.Targets))
		for _, t := range req.Targets {
			pbTargets = append(pbTargets, &chpb.RouteRuleTargetInfo{
				ChannelProductId: t.ChannelProductID,
				ChannelAccountId: t.ChannelAccountID,
				ChannelCode:      t.ChannelCode,
				Weight:           t.Weight,
				Sort:             t.Sort,
				Status:           t.Status,
			})
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.ChannelRpc.UpsertRouteRule(r.Context(), &chpb.UpsertRouteRuleReq{
			RuleCode:        req.RuleCode,
			RuleName:        req.RuleName,
			PolicyId:        req.PolicyID,
			BizType:         req.BizType,
			TargetType:      req.TargetType,
			TargetId:        req.TargetID,
			MethodCode:      req.MethodCode,
			CountryCode:     req.CountryCode,
			Currency:        req.Currency,
			Mcc:             req.MCC,
			CardBinPrefix:   req.CardBinPrefix,
			MinAmount:       req.MinAmount,
			MaxAmount:       req.MaxAmount,
			Strategy:        req.Strategy,
			EnableFailover:  req.EnableFailover,
			CustomCbRate:    req.CustomCbRate,
			ConsecSwitchCnt: req.ConsecSwitchCnt,
			Priority:        req.Priority,
			Status:          req.Status,
			Remark:          req.Remark,
			Targets:         pbTargets,
			OperatorId:      operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to upsert route rule", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func deleteRouteRuleHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code := strings.TrimSpace(pathvar.Vars(r)["code"])
		if code == "" {
			errx.WriteError(w, r, errx.BadRequest("rule code is required"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.ChannelRpc.DeleteRouteRule(r.Context(), &chpb.DeleteRouteRuleReq{
			RuleCode:   code,
			OperatorId: operatorAccountID(ac),
			Reason:     r.URL.Query().Get("reason"),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to delete route rule", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// --- 4. 上游错误码标准化映射 ---

func listErrorMappingsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListErrorMappings(r.Context(), &chpb.ListErrorMappingsReq{
			ChannelCode: q.Get("channel_code"),
			BizType:     int32(parseInt64(q.Get("biz_type"), 0)),
			RawCode:     q.Get("raw_code"),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list error mappings", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func upsertErrorMappingHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		ChannelCode   string `json:"channel_code"`
		BizType       int32  `json:"biz_type"`
		RawCode       string `json:"raw_code"`
		StdCode       string `json:"std_code"`
		ErrorCategory int32  `json:"error_category"`
		IsFinalFail   bool   `json:"is_final_fail"`
		AllowFailover bool   `json:"allow_failover"`
		I18nKey       string `json:"i18n_key"`
		Remark        string `json:"remark"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var req reqBody
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid JSON body"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.ChannelRpc.UpsertErrorMapping(r.Context(), &chpb.UpsertErrorMappingReq{
			ChannelCode:   req.ChannelCode,
			BizType:       req.BizType,
			RawCode:       req.RawCode,
			StdCode:       req.StdCode,
			ErrorCategory: req.ErrorCategory,
			IsFinalFail:   req.IsFinalFail,
			AllowFailover: req.AllowFailover,
			I18NKey:       req.I18nKey,
			Remark:        req.Remark,
			OperatorId:    operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to upsert error mapping", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func deleteErrorMappingHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseUint(pathvar.Vars(r)["id"], 10, 64)
		if err != nil || id == 0 {
			errx.WriteError(w, r, errx.BadRequest("invalid error mapping id"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.ChannelRpc.DeleteErrorMapping(r.Context(), &chpb.DeleteErrorMappingReq{
			Id:         id,
			OperatorId: operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to delete error mapping", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// --- 5. 平台与上游通道银行编码映射 ---

func listChannelBanksHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListChannelBanks(r.Context(), &chpb.ListChannelBanksReq{
			CountryCode: q.Get("country_code"),
			ChannelCode: q.Get("channel_code"),
			BankCode:    q.Get("bank_code"),
			Status:      int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list channel banks", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func upsertChannelBankHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		CountryCode     string `json:"country_code"`
		BankCode        string `json:"bank_code"`
		BankName        string `json:"bank_name"`
		BankShortName   string `json:"bank_short_name"`
		SwiftBIC        string `json:"swift_bic"`
		ChannelCode     string `json:"channel_code"`
		ChannelBankCode string `json:"channel_bank_code"`
		SupportPayin    bool   `json:"support_payin"`
		SupportPayout   bool   `json:"support_payout"`
		Status          int32  `json:"status"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var req reqBody
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid JSON body"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.ChannelRpc.UpsertChannelBank(r.Context(), &chpb.UpsertChannelBankReq{
			CountryCode:     req.CountryCode,
			BankCode:        req.BankCode,
			BankName:        req.BankName,
			BankShortName:   req.BankShortName,
			SwiftBic:        req.SwiftBIC,
			ChannelCode:     req.ChannelCode,
			ChannelBankCode: req.ChannelBankCode,
			SupportPayin:    req.SupportPayin,
			SupportPayout:   req.SupportPayout,
			Status:          req.Status,
			OperatorId:      operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to upsert channel bank", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func deleteChannelBankHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseUint(pathvar.Vars(r)["id"], 10, 64)
		if err != nil || id == 0 {
			errx.WriteError(w, r, errx.BadRequest("invalid channel bank id"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.ChannelRpc.DeleteChannelBank(r.Context(), &chpb.DeleteChannelBankReq{
			Id:         id,
			OperatorId: operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to delete channel bank", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// --- 3.1 原型对齐：路由策略模板（t_route_policy）、商户组模板绑定与路由模拟演练 ---

func listRoutePoliciesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListRoutePolicies(r.Context(), &chpb.ListRoutePoliciesReq{
			BizType:  int32(parseInt64(q.Get("biz_type"), 0)),
			Currency: q.Get("currency"),
			Status:   int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list route policies", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func upsertRoutePolicyHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type targetBody struct {
		ChannelProductID uint64 `json:"channel_product_id"`
		ChannelAccountID uint64 `json:"channel_account_id"`
		ChannelCode      string `json:"channel_code"`
		Weight           int64  `json:"weight"`
		Sort             int64  `json:"sort"`
		Status           int32  `json:"status"`
	}
	type ruleBody struct {
		RuleCode        string       `json:"rule_code"`
		RuleName        string       `json:"rule_name"`
		MethodCode      string       `json:"method_code"`
		MinAmount       string       `json:"min_amount"`
		MaxAmount       string       `json:"max_amount"`
		Strategy        int32        `json:"strategy"`
		CustomCbRate    string       `json:"custom_cb_rate"`
		ConsecSwitchCnt int64        `json:"consec_switch_cnt"`
		Priority        int64        `json:"priority"`
		Status          int32        `json:"status"`
		Targets         []targetBody `json:"targets"`
	}
	type reqBody struct {
		PolicyCode         string     `json:"policy_code"`
		PolicyName         string     `json:"policy_name"`
		BizType            int32      `json:"biz_type"`
		Currency           string     `json:"currency"`
		IsDefault          bool       `json:"is_default"`
		CheckProductScope  bool       `json:"check_product_scope"`
		SkipOpenCB         bool       `json:"skip_open_cb"`
		SkipLimitExceeded  bool       `json:"skip_limit_exceeded"`
		SkipOffHours       bool       `json:"skip_off_hours"`
		SkipLowBalance     bool       `json:"skip_low_balance"`
		PreferDrainPayout  bool       `json:"prefer_drain_payout"`
		AutoFailover       bool       `json:"auto_failover"`
		MaxFailoverRetries int32      `json:"max_failover_retries"`
		Status             int32      `json:"status"`
		Description        string     `json:"description"`
		Rules              []ruleBody `json:"rules"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var req reqBody
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid JSON body"))
			return
		}
		pbRules := make([]*chpb.RoutePolicyRuleItem, 0, len(req.Rules))
		for _, rule := range req.Rules {
			pbTargets := make([]*chpb.RouteRuleTargetInfo, 0, len(rule.Targets))
			for _, t := range rule.Targets {
				pbTargets = append(pbTargets, &chpb.RouteRuleTargetInfo{
					ChannelProductId: t.ChannelProductID,
					ChannelAccountId: t.ChannelAccountID,
					ChannelCode:      t.ChannelCode,
					Weight:           t.Weight,
					Sort:             t.Sort,
					Status:           t.Status,
				})
			}
			pbRules = append(pbRules, &chpb.RoutePolicyRuleItem{
				RuleCode:        rule.RuleCode,
				RuleName:        rule.RuleName,
				MethodCode:      rule.MethodCode,
				MinAmount:       rule.MinAmount,
				MaxAmount:       rule.MaxAmount,
				Strategy:        rule.Strategy,
				CustomCbRate:    rule.CustomCbRate,
				ConsecSwitchCnt: rule.ConsecSwitchCnt,
				Priority:        rule.Priority,
				Status:          rule.Status,
				Targets:         pbTargets,
			})
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.ChannelRpc.UpsertRoutePolicy(r.Context(), &chpb.UpsertRoutePolicyReq{
			PolicyCode:         req.PolicyCode,
			PolicyName:         req.PolicyName,
			BizType:            req.BizType,
			Currency:           req.Currency,
			IsDefault:          req.IsDefault,
			CheckProductScope:  req.CheckProductScope,
			SkipOpenCb:         req.SkipOpenCB,
			SkipLimitExceeded:  req.SkipLimitExceeded,
			SkipOffHours:       req.SkipOffHours,
			SkipLowBalance:     req.SkipLowBalance,
			PreferDrainPayout:  req.PreferDrainPayout,
			AutoFailover:       req.AutoFailover,
			MaxFailoverRetries: req.MaxFailoverRetries,
			Status:             req.Status,
			Description:        req.Description,
			Rules:              pbRules,
			OperatorId:         operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to upsert route policy", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func setDefaultRoutePolicyHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code := strings.TrimSpace(pathvar.Vars(r)["code"])
		if code == "" {
			errx.WriteError(w, r, errx.BadRequest("policy code is required"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.ChannelRpc.SetDefaultRoutePolicy(r.Context(), &chpb.SetDefaultRoutePolicyReq{
			PolicyCode: code,
			OperatorId: operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to set default route policy", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func toggleRoutePolicyStatusHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		Status int32 `json:"status"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		code := strings.TrimSpace(pathvar.Vars(r)["code"])
		if code == "" {
			errx.WriteError(w, r, errx.BadRequest("policy code is required"))
			return
		}
		var req reqBody
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid JSON body"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.ChannelRpc.ToggleRoutePolicyStatus(r.Context(), &chpb.ToggleRoutePolicyStatusReq{
			PolicyCode: code,
			Status:     req.Status,
			OperatorId: operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to toggle route policy status", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func deleteRoutePolicyHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code := strings.TrimSpace(pathvar.Vars(r)["code"])
		if code == "" {
			errx.WriteError(w, r, errx.BadRequest("policy code is required"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.ChannelRpc.DeleteRoutePolicy(r.Context(), &chpb.DeleteRoutePolicyReq{
			PolicyCode: code,
			OperatorId: operatorAccountID(ac),
			Reason:     r.URL.Query().Get("reason"),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to delete route policy", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func listRoutePolicyBindingsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListRoutePolicyBindings(r.Context(), &chpb.ListRoutePolicyBindingsReq{
			GroupId:  uint64(parseInt64(q.Get("group_id"), 0)),
			BizType:  int32(parseInt64(q.Get("biz_type"), 0)),
			Currency: q.Get("currency"),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list route policy bindings", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func saveGroupRouteBindingsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		GroupID  uint64 `json:"group_id"`
		BizType  int32  `json:"biz_type"`
		Currency string `json:"currency"`
		PolicyID uint64 `json:"policy_id"`
		Priority int64  `json:"priority"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var req reqBody
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid JSON body"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.ChannelRpc.SaveGroupRouteBindings(r.Context(), &chpb.SaveGroupRouteBindingsReq{
			GroupId:    req.GroupID,
			BizType:    req.BizType,
			Currency:   req.Currency,
			PolicyId:   req.PolicyID,
			Priority:   req.Priority,
			OperatorId: operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to save group route binding", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func simulateRouteHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		BizType     int32    `json:"biz_type"`
		MerchantID  uint64   `json:"merchant_id"`
		GroupIDs    []uint64 `json:"group_ids"`
		AgentChain  []uint64 `json:"agent_chain"`
		MethodCode  string   `json:"method_code"`
		CountryCode string   `json:"country_code"`
		Currency    string   `json:"currency"`
		Amount      string   `json:"amount"`
		SimTime     string   `json:"sim_time"`
		CardBin     string   `json:"card_bin"`
		AppID       uint64   `json:"app_id"`
		MCC         string   `json:"mcc"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var req reqBody
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid JSON body"))
			return
		}
		groupIDs := req.GroupIDs
		agentChain := req.AgentChain
		// 若指定了商户但未显式传入分组与代理链，自动从 merchant-rpc 解析真实归属以匹配线上行为
		if req.MerchantID > 0 && svcCtx.MerchantRpc != nil && (len(groupIDs) == 0 || len(agentChain) == 0) {
			if mResp, mErr := svcCtx.MerchantRpc.GetMerchant(r.Context(), &mchpb.GetMerchantReq{Id: req.MerchantID}); mErr == nil && mResp != nil {
				if len(groupIDs) == 0 {
					groupIDs = mResp.GroupIds
				}
				if len(agentChain) == 0 && mResp.Merchant != nil {
					agentChain = router.ParseAgentChain(mResp.Merchant.AgentId, mResp.Merchant.AgentIds)
				}
			}
		}
		resp, err := svcCtx.ChannelRpc.SimulateRoute(r.Context(), &chpb.SimulateRouteReq{
			BizType:     req.BizType,
			MerchantId:  req.MerchantID,
			GroupIds:    groupIDs,
			AgentChain:  agentChain,
			MethodCode:  req.MethodCode,
			CountryCode: req.CountryCode,
			Currency:    req.Currency,
			Amount:      req.Amount,
			SimTime:     req.SimTime,
			CardBin:     req.CardBin,
			AppId:       req.AppID,
			Mcc:         req.MCC,
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to simulate route", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
