package handler

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/zeromicro/go-zero/rest/pathvar"

	"trade_go/app/admin_api/perm"
	"trade_go/app/admin_api/svc"
	"trade_go/app/merchant/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
)

// merchantRoutes 声明商户管理域全部后台路由（转发至 merchant-rpc）。
func merchantRoutes(svcCtx *svc.ServiceContext) []RouteSpec {
	return []RouteSpec{
		{Method: http.MethodGet, Path: "/v1/merchants", Auth: AuthPerm, Perms: []string{perm.MerchantView, perm.FinanceView}, Handler: listMerchantsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/merchants", Auth: AuthPerm, Perms: []string{perm.MerchantCreate}, Handler: createMerchantHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/merchants/:id", Auth: AuthPerm, Perms: []string{perm.MerchantView, perm.FinanceView}, Handler: getMerchantHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/merchants/:id/status", Auth: AuthPerm, Perms: []string{perm.MerchantStatus}, Handler: updateMerchantStatusHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/merchants/:id/referrers", Auth: AuthPerm, Perms: []string{perm.MerchantEdit, perm.FinanceCommissionManage}, Handler: bindReferrerHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/merchants/:id/users", Auth: AuthPerm, Perms: []string{perm.MerchantEdit}, Handler: upsertMerchantUserHandler(svcCtx)},
	}
}

// listMerchantsHandler 处理商户分页筛选列表查询（GET /v1/merchants），透传至 merchant-rpc。
func listMerchantsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.MerchantRpc.ListMerchants(r.Context(), &pb.ListMerchantsReq{
			Page:         parseInt64(q.Get("page"), 1),
			PageSize:     parseInt64(q.Get("page_size"), 20),
			MerchantType: int32(parseInt64(q.Get("merchant_type"), 0)),
			BusinessType: q.Get("business_type"),
			CountryCode:  q.Get("country_code"),
			Status:       int32(parseInt64(q.Get("status"), 0)),
			AgentId:      uint64(parseInt64(q.Get("agent_id"), 0)),
			Keyword:      q.Get("keyword"),
			SortField:    q.Get("sort_field"),
			SortOrder:    q.Get("sort_order"),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list merchants", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// createMerchantHandler 处理新增商户/代理/介绍人请求（POST /v1/merchants），自动附带当前操作员 ID 与来源 IP。
func createMerchantHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			MerchantNo      string `json:"merchant_no"`
			MerchantName    string `json:"merchant_name"`
			MerchantType    int32  `json:"merchant_type"`
			BusinessType    string `json:"business_type"`
			CountryCode     string `json:"country_code"`
			Timezone        string `json:"timezone"`
			Locale          string `json:"locale"`
			Email           string `json:"email"`
			PhoneCode       string `json:"phone_code"`
			Phone           string `json:"phone"`
			AgentID         uint64 `json:"agent_id"`
			PayinEnabled    bool   `json:"payin_enabled"`
			PayoutEnabled   bool   `json:"payout_enabled"`
			WithdrawEnabled bool   `json:"withdraw_enabled"`
			Remark          string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid create merchant body"))
			return
		}
		resp, err := svcCtx.MerchantRpc.CreateMerchant(r.Context(), &pb.CreateMerchantReq{
			MerchantNo:      body.MerchantNo,
			MerchantName:    body.MerchantName,
			MerchantType:    body.MerchantType,
			BusinessType:    body.BusinessType,
			CountryCode:     body.CountryCode,
			Timezone:        body.Timezone,
			Locale:          body.Locale,
			Email:           body.Email,
			PhoneCode:       body.PhoneCode,
			Phone:           body.Phone,
			AgentId:         body.AgentID,
			PayinEnabled:    body.PayinEnabled,
			PayoutEnabled:   body.PayoutEnabled,
			WithdrawEnabled: body.WithdrawEnabled,
			Remark:          body.Remark,
			CreateIp:        ac.ClientIP,
			OperatorId:      ac.AccountID,
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to create merchant", err))
			return
		}
		writeJSON(w, http.StatusCreated, resp)
	}
}

// getMerchantHandler 查询单个商户档案详情（GET /v1/merchants/:id）。
func getMerchantHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseUint(pathvar.Vars(r)["id"], 10, 64)
		if err != nil || id == 0 {
			errx.WriteError(w, r, errx.BadRequest("invalid merchant id"))
			return
		}
		resp, err := svcCtx.MerchantRpc.GetMerchant(r.Context(), &pb.GetMerchantReq{Id: id})
		if err != nil {
			errx.WriteError(w, r, errx.NotFound("merchant not found"))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// updateMerchantStatusHandler 处理商户状态变更（启用/冻结/关闭等，POST /v1/merchants/:id/status）。
func updateMerchantStatusHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		id, err := strconv.ParseUint(pathvar.Vars(r)["id"], 10, 64)
		if err != nil || id == 0 {
			errx.WriteError(w, r, errx.BadRequest("invalid merchant id"))
			return
		}
		var body struct {
			TargetStatus int32  `json:"target_status"`
			Reason       string `json:"reason"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid status update body"))
			return
		}
		resp, err := svcCtx.MerchantRpc.UpdateMerchantStatus(r.Context(), &pb.UpdateMerchantStatusReq{
			MerchantId:   id,
			TargetStatus: body.TargetStatus,
			Reason:       body.Reason,
			OperatorId:   ac.AccountID,
			ClientIp:     ac.ClientIP,
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to update merchant status", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// bindReferrerHandler 处理商户绑定介绍人/多级返佣关系（POST /v1/merchants/:id/referrers）。
func bindReferrerHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		id, err := strconv.ParseUint(pathvar.Vars(r)["id"], 10, 64)
		if err != nil || id == 0 {
			errx.WriteError(w, r, errx.BadRequest("invalid merchant id"))
			return
		}
		var body struct {
			ReferrerID uint64 `json:"referrer_id"`
			CoopMode   int32  `json:"coop_mode"`
			Remark     string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid bind referrer body"))
			return
		}
		resp, err := svcCtx.MerchantRpc.BindReferrer(r.Context(), &pb.BindReferrerReq{
			MerchantId: id,
			ReferrerId: body.ReferrerID,
			CoopMode:   body.CoopMode,
			Remark:     body.Remark,
			OperatorId: ac.AccountID,
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to bind referrer", err))
			return
		}
		writeJSON(w, http.StatusCreated, resp)
	}
}

// upsertMerchantUserHandler 维护商户门户子账号及登录密码（POST /v1/merchants/:id/users）。
func upsertMerchantUserHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		id, err := strconv.ParseUint(pathvar.Vars(r)["id"], 10, 64)
		if err != nil || id == 0 {
			errx.WriteError(w, r, errx.BadRequest("invalid merchant id"))
			return
		}
		var body struct {
			UserName      string `json:"user_name"`
			Email         string `json:"email"`
			PasswordPlain string `json:"password_plain"`
			RoleID        uint64 `json:"role_id"`
			IsMaster      bool   `json:"is_master"`
			Status        int32  `json:"status"`
			Locale        string `json:"locale"`
			Timezone      string `json:"timezone"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid merchant user body"))
			return
		}
		resp, err := svcCtx.MerchantRpc.UpsertMerchantUser(r.Context(), &pb.UpsertMerchantUserReq{
			MerchantId:    id,
			UserName:      body.UserName,
			Email:         body.Email,
			PasswordPlain: body.PasswordPlain,
			RoleId:        body.RoleID,
			IsMaster:      body.IsMaster,
			Status:        body.Status,
			Locale:        body.Locale,
			Timezone:      body.Timezone,
			ClientIp:      ac.ClientIP,
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to upsert merchant user", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
