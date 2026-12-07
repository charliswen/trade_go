package handler

import (
	"encoding/json"
	"net/http"

	"trade_go/app/admin_api/perm"
	"trade_go/app/admin_api/svc"
	payinpb "trade_go/app/payin/rpc/pb"
	payoutpb "trade_go/app/payout/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
)

// accessRoutes 声明商户接入安全（密钥 / API IP 白名单 / Webhook）、产品限额、收费规则与代付风控策略后台路由：
// 严格遵循代收（acquiring.access.payin_manage）与代付（acquiring.access.payout_manage）写权限物理隔离，
// 绝不向外暴露网关内网鉴权解析接口（ResolvePayinAPIAuth / ResolvePayoutAPIAuth）。
func accessRoutes(svcCtx *svc.ServiceContext) []RouteSpec {
	return []RouteSpec{
		// 代收接入安全与定价（12 条）
		{Method: http.MethodGet, Path: "/v1/access/payin/keys", Auth: AuthPerm, Perms: []string{perm.AccessView}, Handler: accessListPayinMerchantKeysHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/access/payin/keys", Auth: AuthPerm, Perms: []string{perm.AccessPayinManage}, Handler: accessCreatePayinMerchantKeyHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/access/payin/keys/:id/status", Auth: AuthPerm, Perms: []string{perm.AccessPayinManage}, Handler: accessUpdatePayinMerchantKeyStatusHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/access/payin/ips", Auth: AuthPerm, Perms: []string{perm.AccessView}, Handler: accessListPayinMerchantIPsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/access/payin/ips", Auth: AuthPerm, Perms: []string{perm.AccessPayinManage}, Handler: accessUpsertPayinMerchantIPHandler(svcCtx)},
		{Method: http.MethodDelete, Path: "/v1/access/payin/ips/:id", Auth: AuthPerm, Perms: []string{perm.AccessPayinManage}, Handler: accessDeletePayinMerchantIPHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/access/payin/webhooks", Auth: AuthPerm, Perms: []string{perm.AccessView}, Handler: accessListPayinMerchantWebhooksHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/access/payin/webhooks", Auth: AuthPerm, Perms: []string{perm.AccessPayinManage}, Handler: accessUpsertPayinMerchantWebhookHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/access/payin/products", Auth: AuthPerm, Perms: []string{perm.AccessView}, Handler: accessListPayinMerchantProductsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/access/payin/products", Auth: AuthPerm, Perms: []string{perm.AccessPayinManage}, Handler: accessUpsertPayinMerchantProductHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/access/payin/fee-rules", Auth: AuthPerm, Perms: []string{perm.AccessView}, Handler: accessListPayinFeeRulesHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/access/payin/fee-rules", Auth: AuthPerm, Perms: []string{perm.AccessPayinManage}, Handler: accessUpsertPayinFeeRuleHandler(svcCtx)},

		// 代付接入安全、定价与风控策略（14 条）
		{Method: http.MethodGet, Path: "/v1/access/payout/keys", Auth: AuthPerm, Perms: []string{perm.AccessView}, Handler: accessListPayoutMerchantKeysHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/access/payout/keys", Auth: AuthPerm, Perms: []string{perm.AccessPayoutManage}, Handler: accessCreatePayoutMerchantKeyHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/access/payout/keys/:id/status", Auth: AuthPerm, Perms: []string{perm.AccessPayoutManage}, Handler: accessUpdatePayoutMerchantKeyStatusHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/access/payout/ips", Auth: AuthPerm, Perms: []string{perm.AccessView}, Handler: accessListPayoutMerchantIPsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/access/payout/ips", Auth: AuthPerm, Perms: []string{perm.AccessPayoutManage}, Handler: accessUpsertPayoutMerchantIPHandler(svcCtx)},
		{Method: http.MethodDelete, Path: "/v1/access/payout/ips/:id", Auth: AuthPerm, Perms: []string{perm.AccessPayoutManage}, Handler: accessDeletePayoutMerchantIPHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/access/payout/webhooks", Auth: AuthPerm, Perms: []string{perm.AccessView}, Handler: accessListPayoutMerchantWebhooksHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/access/payout/webhooks", Auth: AuthPerm, Perms: []string{perm.AccessPayoutManage}, Handler: accessUpsertPayoutMerchantWebhookHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/access/payout/products", Auth: AuthPerm, Perms: []string{perm.AccessView}, Handler: accessListPayoutMerchantProductsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/access/payout/products", Auth: AuthPerm, Perms: []string{perm.AccessPayoutManage}, Handler: accessUpsertPayoutMerchantProductHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/access/payout/fee-rules", Auth: AuthPerm, Perms: []string{perm.AccessView}, Handler: accessListPayoutFeeRulesHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/access/payout/fee-rules", Auth: AuthPerm, Perms: []string{perm.AccessPayoutManage}, Handler: accessUpsertPayoutFeeRuleHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/access/payout/policies", Auth: AuthPerm, Perms: []string{perm.AccessView}, Handler: accessListPayoutMerchantPoliciesHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/access/payout/policies", Auth: AuthPerm, Perms: []string{perm.AccessPayoutManage}, Handler: accessUpsertPayoutMerchantPolicyHandler(svcCtx)},
	}
}

type accessKeyCreateBody struct {
	MerchantID     uint64 `json:"merchant_id"`
	AppID          uint64 `json:"app_id"`
	Env            int32  `json:"env"`
	KeyName        string `json:"key_name"`
	SignAlg        string `json:"sign_alg"`
	PublicKey      string `json:"public_key"`
	PlatformKeyVer string `json:"platform_key_ver"`
	ExpiredAt      string `json:"expired_at"`
}

type accessKeyStatusBody struct {
	TargetStatus int32 `json:"target_status"`
}

type accessIPUpsertBody struct {
	ID         uint64 `json:"id"`
	MerchantID uint64 `json:"merchant_id"`
	AppID      uint64 `json:"app_id"`
	IpAddr     string `json:"ip_addr"`
	Status     int32  `json:"status"`
	Remark     string `json:"remark"`
}

func handleAccessQuery[Resp any](errMsg string, call func(r *http.Request) (Resp, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp, err := call(r)
		if err != nil {
			writeMerchantRPCError(w, r, errMsg, err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func handleAccessJSON[ReqBody any, Resp any](invalidMsg, errMsg string, call func(r *http.Request, ac *adminauth.AdminContext, body ReqBody) (Resp, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body ReqBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest(invalidMsg))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := call(r, ac, body)
		if err != nil {
			writeMerchantRPCError(w, r, errMsg, err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// ---------- 代收接入安全与定价 Handlers ----------

func accessListPayinMerchantKeysHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return handleAccessQuery("failed to list payin merchant keys", func(r *http.Request) (*payinpb.ListPayinMerchantKeysResp, error) {
		q := r.URL.Query()
		return svcCtx.PayinRpc.ListPayinMerchantKeys(r.Context(), &payinpb.ListPayinMerchantKeysReq{
			MerchantId: parseUint64(q.Get("merchant_id")),
			AppId:      parseUint64(q.Get("app_id")),
			Env:        int32(parseInt64(q.Get("env"), 0)),
			Status:     int32(parseInt64(q.Get("status"), 0)),
		})
	})
}

func accessCreatePayinMerchantKeyHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return handleAccessJSON("invalid create payin key body", "failed to create payin merchant key", func(r *http.Request, ac *adminauth.AdminContext, body accessKeyCreateBody) (*payinpb.CreatePayinMerchantKeyResp, error) {
		return svcCtx.PayinRpc.CreatePayinMerchantKey(r.Context(), &payinpb.CreatePayinMerchantKeyReq{
			MerchantId:     body.MerchantID,
			AppId:          body.AppID,
			Env:            body.Env,
			KeyName:        body.KeyName,
			SignAlg:        body.SignAlg,
			PublicKey:      body.PublicKey,
			PlatformKeyVer: body.PlatformKeyVer,
			ExpiredAt:      body.ExpiredAt,
			OperatorId:     operatorAccountID(ac),
		})
	})
}

func accessUpdatePayinMerchantKeyStatusHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := parsePathUint64(r, "id")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid key id"))
			return
		}
		var body accessKeyStatusBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid key status body"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.PayinRpc.UpdatePayinMerchantKeyStatus(r.Context(), &payinpb.UpdatePayinMerchantKeyStatusReq{
			Id:           id,
			TargetStatus: body.TargetStatus,
			OperatorId:   operatorAccountID(ac),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to update payin key status", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func accessListPayinMerchantIPsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return handleAccessQuery("failed to list payin merchant ips", func(r *http.Request) (*payinpb.ListPayinMerchantIPsResp, error) {
		q := r.URL.Query()
		return svcCtx.PayinRpc.ListPayinMerchantIPs(r.Context(), &payinpb.ListPayinMerchantIPsReq{
			MerchantId: parseUint64(q.Get("merchant_id")),
			AppId:      parseUint64(q.Get("app_id")),
			Status:     int32(parseInt64(q.Get("status"), 0)),
		})
	})
}

func accessUpsertPayinMerchantIPHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return handleAccessJSON("invalid upsert payin ip body", "failed to save payin merchant ip", func(r *http.Request, ac *adminauth.AdminContext, body accessIPUpsertBody) (*payinpb.UpsertPayinMerchantIPResp, error) {
		return svcCtx.PayinRpc.UpsertPayinMerchantIP(r.Context(), &payinpb.UpsertPayinMerchantIPReq{
			Id:         body.ID,
			MerchantId: body.MerchantID,
			AppId:      body.AppID,
			IpAddr:     body.IpAddr,
			Status:     body.Status,
			Remark:     body.Remark,
			OperatorId: operatorAccountID(ac),
		})
	})
}

func accessDeletePayinMerchantIPHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := parsePathUint64(r, "id")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid ip rule id"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.PayinRpc.DeletePayinMerchantIP(r.Context(), &payinpb.DeletePayinMerchantIPReq{
			Id:         id,
			OperatorId: operatorAccountID(ac),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to delete payin merchant ip", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func accessListPayinMerchantWebhooksHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return handleAccessQuery("failed to list payin webhooks", func(r *http.Request) (*payinpb.ListPayinMerchantWebhooksResp, error) {
		q := r.URL.Query()
		return svcCtx.PayinRpc.ListPayinMerchantWebhooks(r.Context(), &payinpb.ListPayinMerchantWebhooksReq{
			MerchantId: parseUint64(q.Get("merchant_id")),
			AppId:      parseUint64(q.Get("app_id")),
			Status:     int32(parseInt64(q.Get("status"), 0)),
		})
	})
}

func accessUpsertPayinMerchantWebhookHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		MerchantID      uint64 `json:"merchant_id"`
		AppID           uint64 `json:"app_id"`
		NotifyUrl       string `json:"notify_url"`
		ReturnUrl       string `json:"return_url"`
		SubscribeEvents string `json:"subscribe_events"`
		Status          int32  `json:"status"`
	}
	return handleAccessJSON("invalid payin webhook body", "failed to save payin webhook", func(r *http.Request, ac *adminauth.AdminContext, body reqBody) (*payinpb.UpsertPayinMerchantWebhookResp, error) {
		return svcCtx.PayinRpc.UpsertPayinMerchantWebhook(r.Context(), &payinpb.UpsertPayinMerchantWebhookReq{
			MerchantId:      body.MerchantID,
			AppId:           body.AppID,
			NotifyUrl:       body.NotifyUrl,
			ReturnUrl:       body.ReturnUrl,
			SubscribeEvents: body.SubscribeEvents,
			Status:          body.Status,
			OperatorId:      operatorAccountID(ac),
		})
	})
}

func accessListPayinMerchantProductsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return handleAccessQuery("failed to list payin merchant products", func(r *http.Request) (*payinpb.ListPayinMerchantProductsResp, error) {
		q := r.URL.Query()
		return svcCtx.PayinRpc.ListPayinMerchantProducts(r.Context(), &payinpb.ListPayinMerchantProductsReq{
			MerchantId:  parseUint64(q.Get("merchant_id")),
			AppId:       parseUint64(q.Get("app_id")),
			MethodCode:  q.Get("method_code"),
			CountryCode: q.Get("country_code"),
			Currency:    q.Get("currency"),
			Status:      int32(parseInt64(q.Get("status"), 0)),
		})
	})
}

func accessUpsertPayinMerchantProductHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		ID             uint64 `json:"id"`
		MerchantID     uint64 `json:"merchant_id"`
		AppID          uint64 `json:"app_id"`
		MethodCode     string `json:"method_code"`
		CountryCode    string `json:"country_code"`
		Currency       string `json:"currency"`
		MinAmount      string `json:"min_amount"`
		MaxAmount      string `json:"max_amount"`
		DailyLimit     string `json:"daily_limit"`
		PayInfoEnabled bool   `json:"pay_info_enabled"`
		ApiVersion     string `json:"api_version"`
		Status         int32  `json:"status"`
		Remark         string `json:"remark"`
	}
	return handleAccessJSON("invalid payin product body", "failed to save payin merchant product", func(r *http.Request, ac *adminauth.AdminContext, body reqBody) (*payinpb.UpsertPayinMerchantProductResp, error) {
		return svcCtx.PayinRpc.UpsertPayinMerchantProduct(r.Context(), &payinpb.UpsertPayinMerchantProductReq{
			Id:             body.ID,
			MerchantId:     body.MerchantID,
			AppId:          body.AppID,
			MethodCode:     body.MethodCode,
			CountryCode:    body.CountryCode,
			Currency:       body.Currency,
			MinAmount:      body.MinAmount,
			MaxAmount:      body.MaxAmount,
			DailyLimit:     body.DailyLimit,
			PayInfoEnabled: body.PayInfoEnabled,
			ApiVersion:     body.ApiVersion,
			Status:         body.Status,
			Remark:         body.Remark,
			OperatorId:     operatorAccountID(ac),
		})
	})
}

func accessListPayinFeeRulesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return handleAccessQuery("failed to list payin fee rules", func(r *http.Request) (*payinpb.ListPayinFeeRulesResp, error) {
		q := r.URL.Query()
		return svcCtx.PayinRpc.ListPayinFeeRules(r.Context(), &payinpb.ListPayinFeeRulesReq{
			TargetType:  int32(parseInt64(q.Get("target_type"), 0)),
			TargetValue: q.Get("target_value"),
			FeeScene:    int32(parseInt64(q.Get("fee_scene"), 0)),
			MethodCode:  q.Get("method_code"),
			CountryCode: q.Get("country_code"),
			Currency:    q.Get("currency"),
			ChannelCode: q.Get("channel_code"),
			Status:      int32(parseInt64(q.Get("status"), 0)),
		})
	})
}

func accessUpsertPayinFeeRuleHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		ID          uint64 `json:"id"`
		RuleCode    string `json:"rule_code"`
		TargetType  int32  `json:"target_type"`
		TargetValue string `json:"target_value"`
		FeeScene    int32  `json:"fee_scene"`
		MethodCode  string `json:"method_code"`
		CountryCode string `json:"country_code"`
		Currency    string `json:"currency"`
		ChannelCode string `json:"channel_code"`
		CalcMode    int32  `json:"calc_mode"`
		Rate        string `json:"rate"`
		FixedFee    string `json:"fixed_fee"`
		MinFee      string `json:"min_fee"`
		MaxFee      string `json:"max_fee"`
		FeeCurrency string `json:"fee_currency"`
		Priority    int64  `json:"priority"`
		EffectiveAt string `json:"effective_at"`
		ExpiredAt   string `json:"expired_at"`
		Status      int32  `json:"status"`
		Remark      string `json:"remark"`
	}
	return handleAccessJSON("invalid payin fee rule body", "failed to save payin fee rule", func(r *http.Request, ac *adminauth.AdminContext, body reqBody) (*payinpb.UpsertPayinFeeRuleResp, error) {
		return svcCtx.PayinRpc.UpsertPayinFeeRule(r.Context(), &payinpb.UpsertPayinFeeRuleReq{
			Id:          body.ID,
			RuleCode:    body.RuleCode,
			TargetType:  body.TargetType,
			TargetValue: body.TargetValue,
			FeeScene:    body.FeeScene,
			MethodCode:  body.MethodCode,
			CountryCode: body.CountryCode,
			Currency:    body.Currency,
			ChannelCode: body.ChannelCode,
			CalcMode:    body.CalcMode,
			Rate:        body.Rate,
			FixedFee:    body.FixedFee,
			MinFee:      body.MinFee,
			MaxFee:      body.MaxFee,
			FeeCurrency: body.FeeCurrency,
			Priority:    body.Priority,
			EffectiveAt: body.EffectiveAt,
			ExpiredAt:   body.ExpiredAt,
			Status:      body.Status,
			Remark:      body.Remark,
			OperatorId:  operatorAccountID(ac),
		})
	})
}

// ---------- 代付接入安全、定价与风控策略 Handlers ----------

func accessListPayoutMerchantKeysHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return handleAccessQuery("failed to list payout merchant keys", func(r *http.Request) (*payoutpb.ListPayoutMerchantKeysResp, error) {
		q := r.URL.Query()
		return svcCtx.PayoutRpc.ListPayoutMerchantKeys(r.Context(), &payoutpb.ListPayoutMerchantKeysReq{
			MerchantId: parseUint64(q.Get("merchant_id")),
			AppId:      parseUint64(q.Get("app_id")),
			Env:        int32(parseInt64(q.Get("env"), 0)),
			Status:     int32(parseInt64(q.Get("status"), 0)),
		})
	})
}

func accessCreatePayoutMerchantKeyHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return handleAccessJSON("invalid create payout key body", "failed to create payout merchant key", func(r *http.Request, ac *adminauth.AdminContext, body accessKeyCreateBody) (*payoutpb.CreatePayoutMerchantKeyResp, error) {
		return svcCtx.PayoutRpc.CreatePayoutMerchantKey(r.Context(), &payoutpb.CreatePayoutMerchantKeyReq{
			MerchantId:     body.MerchantID,
			AppId:          body.AppID,
			Env:            body.Env,
			KeyName:        body.KeyName,
			SignAlg:        body.SignAlg,
			PublicKey:      body.PublicKey,
			PlatformKeyVer: body.PlatformKeyVer,
			ExpiredAt:      body.ExpiredAt,
			OperatorId:     operatorAccountID(ac),
		})
	})
}

func accessUpdatePayoutMerchantKeyStatusHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := parsePathUint64(r, "id")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid key id"))
			return
		}
		var body accessKeyStatusBody
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid key status body"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.PayoutRpc.UpdatePayoutMerchantKeyStatus(r.Context(), &payoutpb.UpdatePayoutMerchantKeyStatusReq{
			Id:           id,
			TargetStatus: body.TargetStatus,
			OperatorId:   operatorAccountID(ac),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to update payout key status", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func accessListPayoutMerchantIPsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return handleAccessQuery("failed to list payout merchant ips", func(r *http.Request) (*payoutpb.ListPayoutMerchantIPsResp, error) {
		q := r.URL.Query()
		return svcCtx.PayoutRpc.ListPayoutMerchantIPs(r.Context(), &payoutpb.ListPayoutMerchantIPsReq{
			MerchantId: parseUint64(q.Get("merchant_id")),
			AppId:      parseUint64(q.Get("app_id")),
			Status:     int32(parseInt64(q.Get("status"), 0)),
		})
	})
}

func accessUpsertPayoutMerchantIPHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return handleAccessJSON("invalid upsert payout ip body", "failed to save payout merchant ip", func(r *http.Request, ac *adminauth.AdminContext, body accessIPUpsertBody) (*payoutpb.UpsertPayoutMerchantIPResp, error) {
		return svcCtx.PayoutRpc.UpsertPayoutMerchantIP(r.Context(), &payoutpb.UpsertPayoutMerchantIPReq{
			Id:         body.ID,
			MerchantId: body.MerchantID,
			AppId:      body.AppID,
			IpAddr:     body.IpAddr,
			Status:     body.Status,
			Remark:     body.Remark,
			OperatorId: operatorAccountID(ac),
		})
	})
}

func accessDeletePayoutMerchantIPHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := parsePathUint64(r, "id")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid ip rule id"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		resp, err := svcCtx.PayoutRpc.DeletePayoutMerchantIP(r.Context(), &payoutpb.DeletePayoutMerchantIPReq{
			Id:         id,
			OperatorId: operatorAccountID(ac),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to delete payout merchant ip", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func accessListPayoutMerchantWebhooksHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return handleAccessQuery("failed to list payout webhooks", func(r *http.Request) (*payoutpb.ListPayoutMerchantWebhooksResp, error) {
		q := r.URL.Query()
		return svcCtx.PayoutRpc.ListPayoutMerchantWebhooks(r.Context(), &payoutpb.ListPayoutMerchantWebhooksReq{
			MerchantId: parseUint64(q.Get("merchant_id")),
			AppId:      parseUint64(q.Get("app_id")),
			Status:     int32(parseInt64(q.Get("status"), 0)),
		})
	})
}

func accessUpsertPayoutMerchantWebhookHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		MerchantID      uint64 `json:"merchant_id"`
		AppID           uint64 `json:"app_id"`
		NotifyUrl       string `json:"notify_url"`
		SubscribeEvents string `json:"subscribe_events"`
		Status          int32  `json:"status"`
	}
	return handleAccessJSON("invalid payout webhook body", "failed to save payout webhook", func(r *http.Request, ac *adminauth.AdminContext, body reqBody) (*payoutpb.UpsertPayoutMerchantWebhookResp, error) {
		return svcCtx.PayoutRpc.UpsertPayoutMerchantWebhook(r.Context(), &payoutpb.UpsertPayoutMerchantWebhookReq{
			MerchantId:      body.MerchantID,
			AppId:           body.AppID,
			NotifyUrl:       body.NotifyUrl,
			SubscribeEvents: body.SubscribeEvents,
			Status:          body.Status,
			OperatorId:      operatorAccountID(ac),
		})
	})
}

func accessListPayoutMerchantProductsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return handleAccessQuery("failed to list payout merchant products", func(r *http.Request) (*payoutpb.ListPayoutMerchantProductsResp, error) {
		q := r.URL.Query()
		return svcCtx.PayoutRpc.ListPayoutMerchantProducts(r.Context(), &payoutpb.ListPayoutMerchantProductsReq{
			MerchantId:  parseUint64(q.Get("merchant_id")),
			AppId:       parseUint64(q.Get("app_id")),
			MethodCode:  q.Get("method_code"),
			CountryCode: q.Get("country_code"),
			Currency:    q.Get("currency"),
			Status:      int32(parseInt64(q.Get("status"), 0)),
		})
	})
}

func accessUpsertPayoutMerchantProductHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		ID          uint64 `json:"id"`
		MerchantID  uint64 `json:"merchant_id"`
		AppID       uint64 `json:"app_id"`
		MethodCode  string `json:"method_code"`
		CountryCode string `json:"country_code"`
		Currency    string `json:"currency"`
		MinAmount   string `json:"min_amount"`
		MaxAmount   string `json:"max_amount"`
		DailyLimit  string `json:"daily_limit"`
		Status      int32  `json:"status"`
		Remark      string `json:"remark"`
	}
	return handleAccessJSON("invalid payout product body", "failed to save payout merchant product", func(r *http.Request, ac *adminauth.AdminContext, body reqBody) (*payoutpb.UpsertPayoutMerchantProductResp, error) {
		return svcCtx.PayoutRpc.UpsertPayoutMerchantProduct(r.Context(), &payoutpb.UpsertPayoutMerchantProductReq{
			Id:          body.ID,
			MerchantId:  body.MerchantID,
			AppId:       body.AppID,
			MethodCode:  body.MethodCode,
			CountryCode: body.CountryCode,
			Currency:    body.Currency,
			MinAmount:   body.MinAmount,
			MaxAmount:   body.MaxAmount,
			DailyLimit:  body.DailyLimit,
			Status:      body.Status,
			Remark:      body.Remark,
			OperatorId:  operatorAccountID(ac),
		})
	})
}

func accessListPayoutFeeRulesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return handleAccessQuery("failed to list payout fee rules", func(r *http.Request) (*payoutpb.ListPayoutFeeRulesResp, error) {
		q := r.URL.Query()
		return svcCtx.PayoutRpc.ListPayoutFeeRules(r.Context(), &payoutpb.ListPayoutFeeRulesReq{
			TargetType:  int32(parseInt64(q.Get("target_type"), 0)),
			TargetValue: q.Get("target_value"),
			FeeScene:    int32(parseInt64(q.Get("fee_scene"), 0)),
			MethodCode:  q.Get("method_code"),
			CountryCode: q.Get("country_code"),
			Currency:    q.Get("currency"),
			ChannelCode: q.Get("channel_code"),
			Status:      int32(parseInt64(q.Get("status"), 0)),
		})
	})
}

func accessUpsertPayoutFeeRuleHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		ID            uint64 `json:"id"`
		RuleCode      string `json:"rule_code"`
		TargetType    int32  `json:"target_type"`
		TargetValue   string `json:"target_value"`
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
		Priority      int64  `json:"priority"`
		EffectiveAt   string `json:"effective_at"`
		ExpiredAt     string `json:"expired_at"`
		Status        int32  `json:"status"`
		Remark        string `json:"remark"`
	}
	return handleAccessJSON("invalid payout fee rule body", "failed to save payout fee rule", func(r *http.Request, ac *adminauth.AdminContext, body reqBody) (*payoutpb.UpsertPayoutFeeRuleResp, error) {
		return svcCtx.PayoutRpc.UpsertPayoutFeeRule(r.Context(), &payoutpb.UpsertPayoutFeeRuleReq{
			Id:            body.ID,
			RuleCode:      body.RuleCode,
			TargetType:    body.TargetType,
			TargetValue:   body.TargetValue,
			FeeScene:      body.FeeScene,
			MethodCode:    body.MethodCode,
			CountryCode:   body.CountryCode,
			Currency:      body.Currency,
			ChannelCode:   body.ChannelCode,
			TierType:      body.TierType,
			TierMinAmount: body.TierMinAmount,
			TierMaxAmount: body.TierMaxAmount,
			CalcMode:      body.CalcMode,
			Rate:          body.Rate,
			FixedFee:      body.FixedFee,
			MinFee:        body.MinFee,
			MaxFee:        body.MaxFee,
			FeeCurrency:   body.FeeCurrency,
			Priority:      body.Priority,
			EffectiveAt:   body.EffectiveAt,
			ExpiredAt:     body.ExpiredAt,
			Status:        body.Status,
			Remark:        body.Remark,
			OperatorId:    operatorAccountID(ac),
		})
	})
}

func accessListPayoutMerchantPoliciesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return handleAccessQuery("failed to list payout merchant policies", func(r *http.Request) (*payoutpb.ListPayoutMerchantPoliciesResp, error) {
		q := r.URL.Query()
		return svcCtx.PayoutRpc.ListPayoutMerchantPolicies(r.Context(), &payoutpb.ListPayoutMerchantPoliciesReq{
			MerchantId: parseUint64(q.Get("merchant_id")),
			AppId:      parseUint64(q.Get("app_id")),
			Currency:   q.Get("currency"),
		})
	})
}

func accessUpsertPayoutMerchantPolicyHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type reqBody struct {
		MerchantID             uint64 `json:"merchant_id"`
		AppID                  uint64 `json:"app_id"`
		Currency               string `json:"currency"`
		DeductMode             int32  `json:"deduct_mode"`
		BalanceRatioLimit      string `json:"balance_ratio_limit"`
		DupCheckIntervalSec    uint32 `json:"dup_check_interval_sec"`
		ConfirmAmountThreshold string `json:"confirm_amount_threshold"`
		BurstWindowSec         uint32 `json:"burst_window_sec"`
		BurstCountThreshold    uint32 `json:"burst_count_threshold"`
		ReleaseBurstHold       bool   `json:"release_burst_hold"`
		ConfirmApprovers       string `json:"confirm_approvers"`
		ConfirmRemind1Min      uint32 `json:"confirm_remind_1_min"`
		ConfirmRemind2Min      uint32 `json:"confirm_remind_2_min"`
		ConfirmTimeoutMin      uint32 `json:"confirm_timeout_min"`
		UnclaimedEnabled       bool   `json:"unclaimed_enabled"`
		ApiVersion             string `json:"api_version"`
		Remark                 string `json:"remark"`
	}
	return handleAccessJSON("invalid payout policy body", "failed to save payout merchant policy", func(r *http.Request, ac *adminauth.AdminContext, body reqBody) (*payoutpb.UpsertPayoutMerchantPolicyResp, error) {
		return svcCtx.PayoutRpc.UpsertPayoutMerchantPolicy(r.Context(), &payoutpb.UpsertPayoutMerchantPolicyReq{
			MerchantId:             body.MerchantID,
			AppId:                  body.AppID,
			Currency:               body.Currency,
			DeductMode:             body.DeductMode,
			BalanceRatioLimit:      body.BalanceRatioLimit,
			DupCheckIntervalSec:    body.DupCheckIntervalSec,
			ConfirmAmountThreshold: body.ConfirmAmountThreshold,
			BurstWindowSec:         body.BurstWindowSec,
			BurstCountThreshold:    body.BurstCountThreshold,
			ReleaseBurstHold:       body.ReleaseBurstHold,
			ConfirmApprovers:       body.ConfirmApprovers,
			ConfirmRemind_1Min:     body.ConfirmRemind1Min,
			ConfirmRemind_2Min:     body.ConfirmRemind2Min,
			ConfirmTimeoutMin:      body.ConfirmTimeoutMin,
			UnclaimedEnabled:       body.UnclaimedEnabled,
			ApiVersion:             body.ApiVersion,
			Remark:                 body.Remark,
			OperatorId:             operatorAccountID(ac),
		})
	})
}
