package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/zeromicro/go-zero/rest/pathvar"

	"trade_go/app/admin_api/svc"
	chpb "trade_go/app/channel/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
)

// --- 1. 通道成本规则与精确试算 ---

func listChannelCostRulesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListChannelCostRules(r.Context(), &chpb.ListChannelCostRulesReq{
			ChannelCode:      q.Get("channel_code"),
			ChannelProductId: uint64(parseInt64(q.Get("channel_product_id"), 0)),
			BizType:          int32(parseInt64(q.Get("biz_type"), 0)),
			FeeScene:         int32(parseInt64(q.Get("fee_scene"), 0)),
			Status:           int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list channel cost rules", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func upsertChannelCostRuleHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		RuleCode         string `json:"rule_code"`
		ChannelProductID uint64 `json:"channel_product_id"`
		ChannelCode      string `json:"channel_code"`
		ChannelAccountID uint64 `json:"channel_account_id"`
		BizType          int32  `json:"biz_type"`
		FeeScene         int32  `json:"fee_scene"`
		CardScope        int32  `json:"card_scope"`
		IsCommercial     int32  `json:"is_commercial"`
		TierType         int32  `json:"tier_type"`
		TierMinAmount    string `json:"tier_min_amount"`
		TierMaxAmount    string `json:"tier_max_amount"`
		CalcMode         int32  `json:"calc_mode"`
		Rate             string `json:"rate"`
		FixedFee         string `json:"fixed_fee"`
		MinFee           string `json:"min_fee"`
		MaxFee           string `json:"max_fee"`
		FeeCurrency      string `json:"fee_currency"`
		Priority         int64  `json:"priority"`
		EffectiveAt      string `json:"effective_at"`
		ExpiredAt        string `json:"expired_at"`
		Status           int32  `json:"status"`
		Remark           string `json:"remark"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var req reqBody
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid JSON body"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.ChannelRpc.UpsertChannelCostRule(r.Context(), &chpb.UpsertChannelCostRuleReq{
			RuleCode:         req.RuleCode,
			ChannelProductId: req.ChannelProductID,
			ChannelCode:      req.ChannelCode,
			ChannelAccountId: req.ChannelAccountID,
			BizType:          req.BizType,
			FeeScene:         req.FeeScene,
			CardScope:        req.CardScope,
			IsCommercial:     req.IsCommercial,
			TierType:         req.TierType,
			TierMinAmount:    req.TierMinAmount,
			TierMaxAmount:    req.TierMaxAmount,
			CalcMode:         req.CalcMode,
			Rate:             req.Rate,
			FixedFee:         req.FixedFee,
			MinFee:           req.MinFee,
			MaxFee:           req.MaxFee,
			FeeCurrency:      req.FeeCurrency,
			Priority:         req.Priority,
			EffectiveAt:      req.EffectiveAt,
			ExpiredAt:        req.ExpiredAt,
			Status:           req.Status,
			Remark:           req.Remark,
			OperatorId:       operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to upsert channel cost rule", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func deleteChannelCostRuleHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		code := strings.TrimSpace(pathvar.Vars(r)["code"])
		if code == "" {
			errx.WriteError(w, r, errx.BadRequest("cost rule code is required"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.ChannelRpc.DeleteChannelCostRule(r.Context(), &chpb.DeleteChannelCostRuleReq{
			RuleCode:   code,
			OperatorId: operatorAccountID(ac),
			Reason:     r.URL.Query().Get("reason"),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to delete channel cost rule", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func estimateChannelCostHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		ChannelCode      string `json:"channel_code"`
		ChannelAccountID uint64 `json:"channel_account_id"`
		ChannelProductID uint64 `json:"channel_product_id"`
		BizType          int32  `json:"biz_type"`
		FeeScene         int32  `json:"fee_scene"`
		CardScope        int32  `json:"card_scope"`
		IsCommercial     int32  `json:"is_commercial"`
		Currency         string `json:"currency"`
		Amount           string `json:"amount"`
		DailyVolume      string `json:"daily_volume"`
		MonthlyVolume    string `json:"monthly_volume"`
		AtTime           string `json:"at_time"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var req reqBody
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid JSON body"))
			return
		}
		resp, err := svcCtx.ChannelRpc.EstimateChannelCost(r.Context(), &chpb.EstimateChannelCostReq{
			ChannelCode:      req.ChannelCode,
			ChannelAccountId: req.ChannelAccountID,
			ChannelProductId: req.ChannelProductID,
			BizType:          req.BizType,
			FeeScene:         req.FeeScene,
			CardScope:        req.CardScope,
			IsCommercial:     req.IsCommercial,
			Currency:         req.Currency,
			Amount:           req.Amount,
			DailyVolume:      req.DailyVolume,
			MonthlyVolume:    req.MonthlyVolume,
			AtTime:           req.AtTime,
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to estimate channel cost", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// --- 2. 通道余额快照看板、实时刷新与低水位预警 ---

func listChannelBalancesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListChannelBalances(r.Context(), &chpb.ListChannelBalancesReq{
			ChannelCode:    q.Get("channel_code"),
			AccountCode:    q.Get("account_code"),
			Currency:       q.Get("currency"),
			OnlyLowBalance: strings.EqualFold(q.Get("only_low_balance"), "true") || q.Get("only_low_balance") == "1",
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list channel balances", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func refreshChannelBalanceHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		ChannelCode string `json:"channel_code"`
		AccountCode string `json:"account_code"`
		Currency    string `json:"currency"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var req reqBody
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid JSON body"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.ChannelRpc.QueryBalance(r.Context(), &chpb.QueryBalanceReq{
			ChannelCode: req.ChannelCode,
			AccountCode: req.AccountCode,
			Currency:    req.Currency,
			OperatorId:  operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to refresh channel balance", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func updateChannelBalanceAlertHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		AccountCode    string `json:"account_code"`
		Currency       string `json:"currency"`
		AlertThreshold string `json:"alert_threshold"`
		Reason         string `json:"reason"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var req reqBody
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid JSON body"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.ChannelRpc.UpdateChannelBalanceAlert(r.Context(), &chpb.UpdateChannelBalanceAlertReq{
			AccountCode:    req.AccountCode,
			Currency:       req.Currency,
			AlertThreshold: req.AlertThreshold,
			OperatorId:     operatorAccountID(ac),
			Reason:         req.Reason,
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to update balance alert threshold", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// --- 3. 通道报文日志排查、变更审计查询与出口代理池 ---

func listChannelTradeLogsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListChannelTradeLogs(r.Context(), &chpb.ListChannelTradeLogsReq{
			BizType:        int32(parseInt64(q.Get("biz_type"), 1)),
			OrderNo:        q.Get("order_no"),
			ChannelOrderNo: q.Get("channel_order_no"),
			TraceId:        q.Get("trace_id"),
			ChannelCode:    q.Get("channel_code"),
			AccountCode:    q.Get("account_code"),
			Action:         q.Get("action"),
			OnlyTimeout:    strings.EqualFold(q.Get("only_timeout"), "true") || q.Get("only_timeout") == "1",
			VerifyStatus:   int32(parseInt64(q.Get("verify_status"), 0)),
			StartTime:      q.Get("start_time"),
			EndTime:        q.Get("end_time"),
			Page:           parseInt64(q.Get("page"), 1),
			PageSize:       parseInt64(q.Get("page_size"), 20),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list channel trade logs", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func listChannelAuditLogsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListChannelAuditLogs(r.Context(), &chpb.ListChannelAuditLogsReq{
			TargetType:    int32(parseInt64(q.Get("target_type"), 0)),
			ChannelCode:   q.Get("channel_code"),
			Action:        q.Get("action"),
			TriggerSource: int32(parseInt64(q.Get("trigger_source"), 0)),
			Page:          parseInt64(q.Get("page"), 1),
			PageSize:      parseInt64(q.Get("page_size"), 20),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list channel audit logs", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func listChannelProxiesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListChannelProxies(r.Context(), &chpb.ListChannelProxiesReq{
			Status:    int32(parseInt64(q.Get("status"), 0)),
			ProxyType: q.Get("proxy_type"),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list channel proxies", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func upsertChannelProxyHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		ProxyName string `json:"proxy_name"`
		ProxyType string `json:"proxy_type"`
		Endpoint  string `json:"endpoint"`
		AuthPlain string `json:"auth_plain"`
		ClearAuth bool   `json:"clear_auth"`
		EgressIP  string `json:"egress_ip"`
		Status    int32  `json:"status"`
		Remark    string `json:"remark"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		var req reqBody
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid JSON body"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.ChannelRpc.UpsertChannelProxy(r.Context(), &chpb.UpsertChannelProxyReq{
			ProxyName:  req.ProxyName,
			ProxyType:  req.ProxyType,
			Endpoint:   req.Endpoint,
			AuthPlain:  req.AuthPlain,
			ClearAuth:  req.ClearAuth,
			EgressIp:   req.EgressIP,
			Status:     req.Status,
			Remark:     req.Remark,
			OperatorId: operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to upsert channel proxy", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func deleteChannelProxyHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimSpace(pathvar.Vars(r)["name"])
		if name == "" {
			errx.WriteError(w, r, errx.BadRequest("proxy name is required"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.ChannelRpc.DeleteChannelProxy(r.Context(), &chpb.DeleteChannelProxyReq{
			ProxyName:  name,
			OperatorId: operatorAccountID(ac),
			Reason:     r.URL.Query().Get("reason"),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to delete channel proxy", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
