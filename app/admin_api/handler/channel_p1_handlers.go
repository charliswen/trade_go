package handler

import (
	"encoding/json"
	"net/http"

	"github.com/zeromicro/go-zero/rest/pathvar"

	"trade_go/app/admin_api/svc"
	chpb "trade_go/app/channel/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
)

// upsertPaymentMethodHandler 新增、编辑或启停全局支付方式字典（POST /v1/dictionaries/payment-methods）。
func upsertPaymentMethodHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			MethodCode     string `json:"method_code"`
			Category       int32  `json:"category"`
			Name           string `json:"name"`
			I18nKey        string `json:"i18n_key"`
			LogoUrl        string `json:"logo_url"`
			SupportPayin   bool   `json:"support_payin"`
			SupportPayout  bool   `json:"support_payout"`
			SupportRefund  bool   `json:"support_refund"`
			SupportPreauth bool   `json:"support_preauth"`
			Support3Ds     bool   `json:"support_3ds"`
			Status         int32  `json:"status"`
			Sort           int32  `json:"sort"`
			Remark         string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid upsert payment method body"))
			return
		}
		resp, err := svcCtx.ChannelRpc.UpsertPaymentMethod(r.Context(), &chpb.UpsertPaymentMethodReq{
			MethodCode:     body.MethodCode,
			Category:       body.Category,
			Name:           body.Name,
			I18NKey:        body.I18nKey,
			LogoUrl:        body.LogoUrl,
			SupportPayin:   body.SupportPayin,
			SupportPayout:  body.SupportPayout,
			SupportRefund:  body.SupportRefund,
			SupportPreauth: body.SupportPreauth,
			Support_3Ds:    body.Support3Ds,
			Status:         body.Status,
			Sort:           body.Sort,
			Remark:         body.Remark,
			OperatorId:     operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to upsert payment method", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listCardBinsHandler 分页查询卡 BIN 字典（GET /v1/channels/card-bins）。
func listCardBinsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListCardBins(r.Context(), &chpb.ListCardBinsReq{
			BinPrefix:     q.Get("bin_prefix"),
			CardScheme:    q.Get("card_scheme"),
			IssuerCountry: q.Get("issuer_country"),
			CardType:      int32(parseInt64(q.Get("card_type"), 0)),
			Page:          parseInt64(q.Get("page"), 1),
			PageSize:      parseInt64(q.Get("page_size"), 20),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list card bins", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// upsertCardBinHandler 新增或更新卡 BIN 字典项（POST /v1/channels/card-bins）。
func upsertCardBinHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			Bin           string `json:"bin"`
			CardScheme    string `json:"card_scheme"`
			CardType      int32  `json:"card_type"`
			IsCommercial  bool   `json:"is_commercial"`
			IssuerName    string `json:"issuer_name"`
			IssuerCountry string `json:"issuer_country"`
			CardCurrency  string `json:"card_currency"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid upsert card bin body"))
			return
		}
		resp, err := svcCtx.ChannelRpc.UpsertCardBin(r.Context(), &chpb.UpsertCardBinReq{
			Bin:           body.Bin,
			CardScheme:    body.CardScheme,
			CardType:      body.CardType,
			IsCommercial:  body.IsCommercial,
			IssuerName:    body.IssuerName,
			IssuerCountry: body.IssuerCountry,
			CardCurrency:  body.CardCurrency,
			OperatorId:    operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to upsert card bin", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// deleteCardBinHandler 删除指定卡 BIN 字典项（DELETE /v1/channels/card-bins/:id）。
func deleteCardBinHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		id := uint64(parseInt64(pathvar.Vars(r)["id"], 0))
		resp, err := svcCtx.ChannelRpc.DeleteCardBin(r.Context(), &chpb.DeleteCardBinReq{
			Id:         id,
			Bin:        r.URL.Query().Get("bin"),
			OperatorId: operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to delete card bin", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// deleteChannelDomainHandler 删除通道域名池记录（DELETE /v1/channels/domains/:id）。
func deleteChannelDomainHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		id := uint64(parseInt64(pathvar.Vars(r)["id"], 0))
		resp, err := svcCtx.ChannelRpc.DeleteChannelDomain(r.Context(), &chpb.DeleteChannelDomainReq{
			Id:         id,
			DomainName: r.URL.Query().Get("domain_name"),
			Reason:     r.URL.Query().Get("reason"),
			OperatorId: operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to delete channel domain", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// checkChannelDomainHandler 对指定域名执行 DNS、TLS 证书到期与 HTTPS 连通性探活（POST /v1/channels/domains/check）。
func checkChannelDomainHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Id         uint64 `json:"id"`
			DomainName string `json:"domain_name"`
			DomainUrl  string `json:"domain_url"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid check channel domain body"))
			return
		}
		resp, err := svcCtx.ChannelRpc.CheckChannelDomain(r.Context(), &chpb.CheckChannelDomainReq{
			Id:         body.Id,
			DomainName: body.DomainName,
			DomainUrl:  body.DomainUrl,
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to check channel domain", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// deleteCircuitRuleHandler 删除指定熔断规则（DELETE /v1/channels/circuit-rules/:code）。
func deleteCircuitRuleHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		code := pathvar.Vars(r)["code"]
		resp, err := svcCtx.ChannelRpc.DeleteCircuitRule(r.Context(), &chpb.DeleteCircuitRuleReq{
			Id:         uint64(parseInt64(r.URL.Query().Get("id"), 0)),
			RuleCode:   code,
			Reason:     r.URL.Query().Get("reason"),
			OperatorId: operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to delete circuit rule", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listCircuitStatesHandler 查询实时熔断状态看板快照（GET /v1/channels/circuit-states）。
func listCircuitStatesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListCircuitStates(r.Context(), &chpb.ListCircuitStatesReq{
			BizType:     int32(parseInt64(q.Get("biz_type"), 0)),
			ChannelCode: q.Get("channel_code"),
			State:       q.Get("state"),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list circuit states", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// setCircuitStateHandler 手动切换通道熔断状态（CLOSED / OPEN / HALF_OPEN，POST /v1/channels/circuit-states）。
func setCircuitStateHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			BizType              int32  `json:"biz_type"`
			ChannelCode          string `json:"channel_code"`
			ChannelAccountId     uint64 `json:"channel_account_id"`
			TargetState          string `json:"target_state"`
			CooldownSeconds      int64  `json:"cooldown_seconds"`
			HalfOpenProbes       int64  `json:"half_open_probes"`
			RecoverAccountStatus bool   `json:"recover_account_status"`
			Reason               string `json:"reason"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid set circuit state body"))
			return
		}
		resp, err := svcCtx.ChannelRpc.SetCircuitState(r.Context(), &chpb.SetCircuitStateReq{
			BizType:              body.BizType,
			ChannelCode:          body.ChannelCode,
			ChannelAccountId:     body.ChannelAccountId,
			TargetState:          body.TargetState,
			CooldownSeconds:      body.CooldownSeconds,
			HalfOpenProbes:       body.HalfOpenProbes,
			RecoverAccountStatus: body.RecoverAccountStatus,
			OperatorId:           operatorAccountID(ac),
			Reason:               body.Reason,
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to set circuit state", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listRoutingEventsHandler 查询通道容灾切换与熔断迁移事件（GET /v1/channels/routing-events）。
func listRoutingEventsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListRoutingEvents(r.Context(), &chpb.ListRoutingEventsReq{
			ChannelCode:   q.Get("channel_code"),
			EventType:     q.Get("event_type"),
			Currency:      q.Get("currency"),
			TriggerSource: int32(parseInt64(q.Get("trigger_source"), 0)),
			StartTime:     q.Get("start_time"),
			EndTime:       q.Get("end_time"),
			Page:          parseInt64(q.Get("page"), 1),
			PageSize:      parseInt64(q.Get("page_size"), 20),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list routing events", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listCostChangeLogsHandler 查询通道成本/返佣规则结构化变更记录（GET /v1/channels/cost-change-logs）。
func listCostChangeLogsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListCostChangeLogs(r.Context(), &chpb.ListCostChangeLogsReq{
			ChannelCode:     q.Get("channel_code"),
			Currency:        q.Get("currency"),
			BizType:         int32(parseInt64(q.Get("biz_type"), 0)),
			FeeScene:        int32(parseInt64(q.Get("fee_scene"), 0)),
			ChangeDirection: q.Get("change_direction"),
			OperatorId:      uint64(parseInt64(q.Get("operator_id"), 0)),
			StartTime:       q.Get("start_time"),
			EndTime:         q.Get("end_time"),
			Page:            parseInt64(q.Get("page"), 1),
			PageSize:        parseInt64(q.Get("page_size"), 20),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list cost change logs", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// testChannelProxyHandler 探测出口代理池节点连通性与延迟（POST /v1/channels/proxies/test）。
func testChannelProxyHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			ProxyName string `json:"proxy_name"`
			Id        uint64 `json:"id"`
			TimeoutMs int32  `json:"timeout_ms"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid test channel proxy body"))
			return
		}
		resp, err := svcCtx.ChannelRpc.TestChannelProxy(r.Context(), &chpb.TestChannelProxyReq{
			ProxyName: body.ProxyName,
			Id:        body.Id,
			TimeoutMs: body.TimeoutMs,
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to test channel proxy", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// refreshAllChannelBalancesHandler 一键批量刷新启用通道实时余额快照（POST /v1/channels/balances/refresh-all）。
func refreshAllChannelBalancesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			ChannelCode string `json:"channel_code"`
			Currency    string `json:"currency"`
		}
		// 允许空 body 直接触发全量刷新
		_ = json.NewDecoder(r.Body).Decode(&body)
		resp, err := svcCtx.ChannelRpc.RefreshAllChannelBalances(r.Context(), &chpb.RefreshAllChannelBalancesReq{
			ChannelCode: body.ChannelCode,
			Currency:    body.Currency,
			OperatorId:  operatorAccountID(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to refresh all channel balances", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
