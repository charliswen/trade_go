package handler

import (
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/zeromicro/go-zero/rest/pathvar"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/admin_api/perm"
	"trade_go/app/admin_api/svc"
	"trade_go/app/merchant/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
)

// merchantRoutes 声明商户管理域全部后台路由（转发至 merchant-rpc）。
func merchantRoutes(svcCtx *svc.ServiceContext) []RouteSpec {
	routes := []RouteSpec{
		{Method: http.MethodGet, Path: "/v1/merchants", Auth: AuthPerm, Perms: []string{perm.MerchantView, perm.FinanceView}, Handler: listMerchantsHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/merchants/overview", Auth: AuthPerm, Perms: []string{perm.MerchantView, perm.FinanceView}, Handler: listMerchantsOverviewHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/merchants/check-no", Auth: AuthPerm, Perms: []string{perm.MerchantView, perm.MerchantCreate}, Handler: checkMerchantNoHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/merchants/referrers", Auth: AuthPerm, Perms: []string{perm.MerchantView, perm.FinanceCommissionManage, perm.FinanceView}, Handler: listReferrerBindingsHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/merchants/logs/login", Auth: AuthPerm, Perms: []string{perm.MerchantView}, Handler: listMerchantLoginLogsHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/merchants/logs/operate", Auth: AuthPerm, Perms: []string{perm.MerchantView}, Handler: listMerchantOperateLogsHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/merchants/logs/status", Auth: AuthPerm, Perms: []string{perm.MerchantView}, Handler: listMerchantStatusLogsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/merchants", Auth: AuthPerm, Perms: []string{perm.MerchantCreate}, Handler: createMerchantHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/merchants/:id", Auth: AuthPerm, Perms: []string{perm.MerchantView, perm.FinanceView}, Handler: getMerchantHandler(svcCtx)},
		{Method: http.MethodPut, Path: "/v1/merchants/:id", Auth: AuthPerm, Perms: []string{perm.MerchantEdit}, Handler: updateMerchantHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/merchants/:id/status", Auth: AuthPerm, Perms: []string{perm.MerchantStatus}, Handler: updateMerchantStatusHandler(svcCtx)},
		{Method: http.MethodPut, Path: "/v1/merchants/:id/portal-ip-whitelist", Auth: AuthPerm, Perms: []string{perm.AccessPortalIPManage}, Handler: updateMerchantPortalIPHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/merchants/:id/referrers", Auth: AuthPerm, Perms: []string{perm.MerchantEdit, perm.FinanceCommissionManage}, Handler: bindReferrerHandler(svcCtx)},
		{Method: http.MethodDelete, Path: "/v1/merchants/:id/referrers/:bindingId", Auth: AuthPerm, Perms: []string{perm.MerchantEdit, perm.FinanceCommissionManage}, Handler: unbindReferrerHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/merchants/:id/users", Auth: AuthPerm, Perms: []string{perm.MerchantView}, Handler: listMerchantUsersHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/merchants/:id/users", Auth: AuthPerm, Perms: []string{perm.MerchantEdit}, Handler: upsertMerchantUserHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/merchants/:id/users/:userId/status", Auth: AuthPerm, Perms: []string{perm.MerchantStatus}, Handler: updateMerchantUserStatusHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/merchants/:id/users/:userId/reset-password", Auth: AuthPerm, Perms: []string{perm.MerchantEdit}, Handler: resetMerchantUserCredentialHandler(svcCtx, 1)},
		{Method: http.MethodPost, Path: "/v1/merchants/:id/users/:userId/reset-funds-password", Auth: AuthPerm, Perms: []string{perm.MerchantEdit}, Handler: resetMerchantUserCredentialHandler(svcCtx, 2)},
		{Method: http.MethodPost, Path: "/v1/merchants/:id/users/:userId/reset-ga", Auth: AuthPerm, Perms: []string{perm.MerchantEdit}, Handler: resetMerchantUserCredentialHandler(svcCtx, 3)},
		{Method: http.MethodGet, Path: "/v1/merchants/:id/apps", Auth: AuthPerm, Perms: []string{perm.MerchantView}, Handler: listMerchantAppsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/merchants/:id/apps", Auth: AuthPerm, Perms: []string{perm.MerchantEdit}, Handler: upsertMerchantAppHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/merchant-groups", Auth: AuthPerm, Perms: []string{perm.MerchantView, perm.ChannelView}, Handler: listMerchantGroupsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/merchant-groups", Auth: AuthPerm, Perms: []string{perm.MerchantEdit}, Handler: createMerchantGroupHandler(svcCtx)},
		{Method: http.MethodPut, Path: "/v1/merchant-groups/:id", Auth: AuthPerm, Perms: []string{perm.MerchantEdit}, Handler: updateMerchantGroupHandler(svcCtx)},
	}
	return append(routes, merchantGovernanceRoutes(svcCtx)...)
}

// listMerchantsHandler 处理商户分页筛选列表查询（GET /v1/merchants），透传至 merchant-rpc。
func listMerchantsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		resp, err := svcCtx.MerchantRpc.ListMerchants(r.Context(), parseMerchantListQuery(r.URL.Query()))
		if err != nil {
			writeMerchantRPCError(w, r, "failed to list merchants", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// parseMerchantListQuery 保持列表与聚合端点的筛选和分页参数一致。
func parseMerchantListQuery(q url.Values) *pb.ListMerchantsReq {
	directOnly, _ := strconv.ParseBool(q.Get("direct_only"))
	excludeReferrer, _ := strconv.ParseBool(q.Get("exclude_referrer"))
	return &pb.ListMerchantsReq{
		Page:            parseInt64(q.Get("page"), 1),
		PageSize:        parseInt64(q.Get("page_size"), 20),
		MerchantType:    int32(parseInt64(q.Get("merchant_type"), 0)),
		BusinessType:    q.Get("business_type"),
		CountryCode:     q.Get("country_code"),
		Status:          int32(parseInt64(q.Get("status"), 0)),
		AgentId:         parseUint64(q.Get("agent_id")),
		GroupId:         parseUint64(q.Get("group_id")),
		AgentPathId:     parseUint64(q.Get("agent_path_id")),
		Currency:        q.Get("currency"),
		Keyword:         q.Get("keyword"),
		SortField:       q.Get("sort_field"),
		SortOrder:       q.Get("sort_order"),
		DirectOnly:      directOnly,
		ExcludeReferrer: excludeReferrer,
	}
}

// checkMerchantNoHandler 校验商户号可用性（GET /v1/merchants/check-no）。
func checkMerchantNoHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		merchantNo := strings.TrimSpace(r.URL.Query().Get("merchant_no"))
		resp, err := svcCtx.MerchantRpc.CheckMerchantNo(r.Context(), &pb.CheckMerchantNoReq{
			MerchantNo: merchantNo,
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to check merchant no", err)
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
			MerchantNo          string                           `json:"merchant_no"`
			MerchantName        string                           `json:"merchant_name"`
			MerchantType        int32                            `json:"merchant_type"`
			BusinessType        string                           `json:"business_type"`
			CountryCode         string                           `json:"country_code"`
			Timezone            string                           `json:"timezone"`
			Locale              string                           `json:"locale"`
			Email               string                           `json:"email"`
			PhoneCode           string                           `json:"phone_code"`
			Phone               string                           `json:"phone"`
			AgentID             uint64                           `json:"agent_id"`
			PayinEnabled        bool                             `json:"payin_enabled"`
			PayoutEnabled       bool                             `json:"payout_enabled"`
			WithdrawEnabled     bool                             `json:"withdraw_enabled"`
			Remark              string                           `json:"remark"`
			Currencies          []string                         `json:"currencies"`
			CurrencyPermissions []*pb.MerchantCurrencyPermission `json:"currency_permissions"`
			GroupIDs            []uint64                         `json:"group_ids"`
			EnableIPWhitelist   bool                             `json:"enable_ip_whitelist"`
			IPWhitelist         string                           `json:"ip_whitelist"`
			CreateMasterUser    *bool                            `json:"create_master_user"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid create merchant body"))
			return
		}
		// 后台开户默认同步生成主账号，除非调用方显式传 false
		createMasterUser := true
		if body.CreateMasterUser != nil {
			createMasterUser = *body.CreateMasterUser
		}
		resp, err := svcCtx.MerchantRpc.CreateMerchant(r.Context(), &pb.CreateMerchantReq{
			MerchantNo:          body.MerchantNo,
			MerchantName:        body.MerchantName,
			MerchantType:        body.MerchantType,
			BusinessType:        body.BusinessType,
			CountryCode:         body.CountryCode,
			Timezone:            body.Timezone,
			Locale:              body.Locale,
			Email:               body.Email,
			PhoneCode:           body.PhoneCode,
			Phone:               body.Phone,
			AgentId:             body.AgentID,
			PayinEnabled:        body.PayinEnabled,
			PayoutEnabled:       body.PayoutEnabled,
			WithdrawEnabled:     body.WithdrawEnabled,
			Remark:              body.Remark,
			CreateIp:            operatorClientIP(ac),
			OperatorId:          operatorAccountID(ac),
			Currencies:          body.Currencies,
			CurrencyPermissions: body.CurrencyPermissions,
			GroupIds:            body.GroupIDs,
			EnableIpWhitelist:   body.EnableIPWhitelist,
			IpWhitelist:         body.IPWhitelist,
			CreateMasterUser:    createMasterUser,
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to create merchant", err)
			return
		}
		writeJSON(w, http.StatusCreated, resp)
	}
}

// getMerchantHandler 查询单个商户档案详情（GET /v1/merchants/:id）。
func getMerchantHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := parsePathUint64(r, "id")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid merchant id"))
			return
		}
		resp, err := svcCtx.MerchantRpc.GetMerchant(r.Context(), &pb.GetMerchantReq{Id: id})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to get merchant", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// updateMerchantHandler 编辑商户基础资料、业务开关、币种与所属分组（PUT /v1/merchants/:id）。
func updateMerchantHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		id, ok := parsePathUint64(r, "id")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid merchant id"))
			return
		}
		var body struct {
			MerchantName        string                           `json:"merchant_name"`
			BusinessType        string                           `json:"business_type"`
			CountryCode         string                           `json:"country_code"`
			Timezone            string                           `json:"timezone"`
			Locale              string                           `json:"locale"`
			Email               string                           `json:"email"`
			PhoneCode           string                           `json:"phone_code"`
			Phone               string                           `json:"phone"`
			PayinEnabled        bool                             `json:"payin_enabled"`
			PayoutEnabled       bool                             `json:"payout_enabled"`
			WithdrawEnabled     bool                             `json:"withdraw_enabled"`
			RiskLevel           uint32                           `json:"risk_level"`
			Remark              string                           `json:"remark"`
			UpdateCurrencies    bool                             `json:"update_currencies"`
			Currencies          []string                         `json:"currencies"`
			CurrencyPermissions []*pb.MerchantCurrencyPermission `json:"currency_permissions"`
			UpdateGroups        bool                             `json:"update_groups"`
			GroupIDs            []uint64                         `json:"group_ids"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid update merchant body"))
			return
		}
		resp, err := svcCtx.MerchantRpc.UpdateMerchant(r.Context(), &pb.UpdateMerchantReq{
			MerchantId:          id,
			MerchantName:        body.MerchantName,
			BusinessType:        body.BusinessType,
			CountryCode:         body.CountryCode,
			Timezone:            body.Timezone,
			Locale:              body.Locale,
			Email:               body.Email,
			PhoneCode:           body.PhoneCode,
			Phone:               body.Phone,
			PayinEnabled:        body.PayinEnabled,
			PayoutEnabled:       body.PayoutEnabled,
			WithdrawEnabled:     body.WithdrawEnabled,
			RiskLevel:           body.RiskLevel,
			Remark:              body.Remark,
			UpdateCurrencies:    body.UpdateCurrencies,
			Currencies:          body.Currencies,
			CurrencyPermissions: body.CurrencyPermissions,
			UpdateGroups:        body.UpdateGroups,
			GroupIds:            body.GroupIDs,
			OperatorId:          operatorAccountID(ac),
			ClientIp:            operatorClientIP(ac),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to update merchant", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// updateMerchantStatusHandler 处理商户状态变更（启用/冻结/关闭等，POST /v1/merchants/:id/status）。
func updateMerchantStatusHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		id, ok := parsePathUint64(r, "id")
		if !ok {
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
			OperatorId:   operatorAccountID(ac),
			ClientIp:     operatorClientIP(ac),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to update merchant status", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// updateMerchantPortalIPHandler 更新商户后台登录 IP 白名单配置（PUT /v1/merchants/:id/portal-ip-whitelist）。
func updateMerchantPortalIPHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		id, ok := parsePathUint64(r, "id")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid merchant id"))
			return
		}
		var body struct {
			EnableIPWhitelist bool   `json:"enable_ip_whitelist"`
			IPWhitelist       string `json:"ip_whitelist"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid portal ip whitelist body"))
			return
		}
		resp, err := svcCtx.MerchantRpc.UpdateMerchantPortalIP(r.Context(), &pb.UpdateMerchantPortalIPReq{
			MerchantId:        id,
			EnableIpWhitelist: body.EnableIPWhitelist,
			IpWhitelist:       body.IPWhitelist,
			OperatorId:        operatorAccountID(ac),
			ClientIp:          operatorClientIP(ac),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to update merchant portal ip whitelist", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// bindReferrerHandler 处理商户绑定介绍人/多级返佣关系（POST /v1/merchants/:id/referrers）。
func bindReferrerHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		id, ok := parsePathUint64(r, "id")
		if !ok {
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
			OperatorId: operatorAccountID(ac),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to bind referrer", err)
			return
		}
		writeJSON(w, http.StatusCreated, resp)
	}
}

// listReferrerBindingsHandler 查询介绍人返佣绑定关系列表（GET /v1/merchants/referrers）。
func listReferrerBindingsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		onlyActive := strings.EqualFold(strings.TrimSpace(q.Get("only_active")), "true") || strings.TrimSpace(q.Get("only_active")) == "1"
		resp, err := svcCtx.MerchantRpc.ListReferrers(r.Context(), &pb.ListReferrersReq{
			MerchantId: parseUint64(q.Get("merchant_id")),
			ReferrerId: parseUint64(q.Get("referrer_id")),
			OnlyActive: onlyActive,
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to list referrer bindings", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// unbindReferrerHandler 软解绑商户与介绍人的返佣关联关系（DELETE /v1/merchants/:id/referrers/:bindingId）。
func unbindReferrerHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		merchantID, ok := parsePathUint64(r, "id")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid merchant id"))
			return
		}
		bindingID, ok := parsePathUint64(r, "bindingId")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid binding id"))
			return
		}
		resp, err := svcCtx.MerchantRpc.UnbindReferrer(r.Context(), &pb.UnbindReferrerReq{
			MerchantId: merchantID,
			BindingId:  bindingID,
			OperatorId: operatorAccountID(ac),
			Reason:     strings.TrimSpace(r.URL.Query().Get("reason")),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to unbind referrer", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// upsertMerchantUserHandler 维护商户门户子账号及登录密码（POST /v1/merchants/:id/users）。
func upsertMerchantUserHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		id, ok := parsePathUint64(r, "id")
		if !ok {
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
			ClientIp:      operatorClientIP(ac),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to upsert merchant user", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listMerchantUsersHandler 查询商户后台子账号列表（GET /v1/merchants/:id/users）。
func listMerchantUsersHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := parsePathUint64(r, "id")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid merchant id"))
			return
		}
		q := r.URL.Query()
		resp, err := svcCtx.MerchantRpc.ListMerchantUsers(r.Context(), &pb.ListMerchantUsersReq{
			MerchantId: id,
			Status:     int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to list merchant users", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// updateMerchantUserStatusHandler 更新商户子账号状态或解冻清零失败计数（POST /v1/merchants/:id/users/:userId/status）。
func updateMerchantUserStatusHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		id, ok := parsePathUint64(r, "id")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid merchant id"))
			return
		}
		userID, ok := parsePathUint64(r, "userId")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid user id"))
			return
		}
		var body struct {
			TargetStatus int32  `json:"target_status"`
			Reason       string `json:"reason"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid user status body"))
			return
		}
		resp, err := svcCtx.MerchantRpc.UpdateMerchantUserStatus(r.Context(), &pb.UpdateMerchantUserStatusReq{
			MerchantId:   id,
			UserId:       userID,
			TargetStatus: body.TargetStatus,
			Reason:       body.Reason,
			OperatorId:   operatorAccountID(ac),
			ClientIp:     operatorClientIP(ac),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to update merchant user status", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// resetMerchantUserCredentialHandler 重置商户子账号登录密码(1)、资金密码(2)或谷歌验证器(3)。
func resetMerchantUserCredentialHandler(svcCtx *svc.ServiceContext, credentialType int32) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		id, ok := parsePathUint64(r, "id")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid merchant id"))
			return
		}
		userID, ok := parsePathUint64(r, "userId")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid user id"))
			return
		}
		var body struct {
			Reason string `json:"reason"`
		}
		if r.Body != nil {
			if err := json.NewDecoder(r.Body).Decode(&body); err != nil && !errors.Is(err, io.EOF) {
				errx.WriteError(w, r, errx.BadRequest("invalid reset credential body"))
				return
			}
		}
		resp, err := svcCtx.MerchantRpc.ResetMerchantUserCredential(r.Context(), &pb.ResetMerchantUserCredentialReq{
			MerchantId:     id,
			UserId:         userID,
			CredentialType: credentialType,
			Reason:         body.Reason,
			OperatorId:     operatorAccountID(ac),
			ClientIp:       operatorClientIP(ac),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to reset merchant user credential", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listMerchantAppsHandler 查询商户应用/站点列表（GET /v1/merchants/:id/apps）。
func listMerchantAppsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		id, ok := parsePathUint64(r, "id")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid merchant id"))
			return
		}
		q := r.URL.Query()
		resp, err := svcCtx.MerchantRpc.ListMerchantApps(r.Context(), &pb.ListMerchantAppsReq{
			MerchantId: id,
			Status:     int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to list merchant apps", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// upsertMerchantAppHandler 新增或更新商户应用/站点（POST /v1/merchants/:id/apps）。
func upsertMerchantAppHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		id, ok := parsePathUint64(r, "id")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid merchant id"))
			return
		}
		var body struct {
			ID                uint64 `json:"id"`
			AppNo             string `json:"app_no"`
			AppName           string `json:"app_name"`
			AppType           int32  `json:"app_type"`
			Domain            string `json:"domain"`
			MCC               string `json:"mcc"`
			BillingDescriptor string `json:"billing_descriptor"`
			Status            int32  `json:"status"`
			Remark            string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid upsert merchant app body"))
			return
		}
		resp, err := svcCtx.MerchantRpc.UpsertMerchantApp(r.Context(), &pb.UpsertMerchantAppReq{
			Id:                body.ID,
			MerchantId:        id,
			AppNo:             body.AppNo,
			AppName:           body.AppName,
			AppType:           body.AppType,
			Domain:            body.Domain,
			Mcc:               body.MCC,
			BillingDescriptor: body.BillingDescriptor,
			Status:            body.Status,
			Remark:            body.Remark,
			OperatorId:        operatorAccountID(ac),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to upsert merchant app", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listMerchantGroupsHandler 分页查询商户分组列表（GET /v1/merchant-groups）。
func listMerchantGroupsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.MerchantRpc.ListMerchantGroups(r.Context(), &pb.ListMerchantGroupsReq{
			Page:     parseInt64(q.Get("page"), 1),
			PageSize: parseInt64(q.Get("page_size"), 20),
			Status:   int32(parseInt64(q.Get("status"), 0)),
			Keyword:  q.Get("keyword"),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to list merchant groups", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// createMerchantGroupHandler 新增商户分组（POST /v1/merchant-groups）。
func createMerchantGroupHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			GroupCode string `json:"group_code"`
			GroupName string `json:"group_name"`
			Status    int32  `json:"status"`
			Remark    string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid create merchant group body"))
			return
		}
		resp, err := svcCtx.MerchantRpc.CreateMerchantGroup(r.Context(), &pb.CreateMerchantGroupReq{
			GroupCode:  body.GroupCode,
			GroupName:  body.GroupName,
			Status:     body.Status,
			Remark:     body.Remark,
			OperatorId: operatorAccountID(ac),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to create merchant group", err)
			return
		}
		writeJSON(w, http.StatusCreated, resp)
	}
}

// updateMerchantGroupHandler 编辑商户分组名称、状态与备注（PUT /v1/merchant-groups/:id）。
func updateMerchantGroupHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		id, ok := parsePathUint64(r, "id")
		if !ok {
			errx.WriteError(w, r, errx.BadRequest("invalid merchant group id"))
			return
		}
		var body struct {
			GroupName string `json:"group_name"`
			Status    int32  `json:"status"`
			Remark    string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid update merchant group body"))
			return
		}
		resp, err := svcCtx.MerchantRpc.UpdateMerchantGroup(r.Context(), &pb.UpdateMerchantGroupReq{
			Id:         id,
			GroupName:  body.GroupName,
			Status:     body.Status,
			Remark:     body.Remark,
			OperatorId: operatorAccountID(ac),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to update merchant group", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listMerchantLoginLogsHandler 分页查询商户门户登录审计日志（GET /v1/merchants/logs/login）。
func listMerchantLoginLogsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.MerchantRpc.ListMerchantLoginLogs(r.Context(), &pb.ListMerchantLoginLogsReq{
			Page:       parseInt64(q.Get("page"), 1),
			PageSize:   parseInt64(q.Get("page_size"), 20),
			MerchantId: parseUint64(q.Get("merchant_id")),
			UserName:   q.Get("user_name"),
			Ip:         q.Get("ip"),
			Code:       q.Get("code"),
			StartTime:  q.Get("start_time"),
			EndTime:    q.Get("end_time"),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to list merchant login logs", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listMerchantOperateLogsHandler 分页查询商户门户操作审计日志（GET /v1/merchants/logs/operate）。
func listMerchantOperateLogsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.MerchantRpc.ListMerchantOperateLogs(r.Context(), &pb.ListMerchantOperateLogsReq{
			Page:           parseInt64(q.Get("page"), 1),
			PageSize:       parseInt64(q.Get("page_size"), 20),
			MerchantId:     parseUint64(q.Get("merchant_id")),
			Operator:       parseUint64(q.Get("operator")),
			PermissionCode: q.Get("permission_code"),
			Ip:             q.Get("ip"),
			Code:           q.Get("code"),
			StartTime:      q.Get("start_time"),
			EndTime:        q.Get("end_time"),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to list merchant operate logs", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listMerchantStatusLogsHandler 分页查询商户与子账号状态变更审计日志（GET /v1/merchants/logs/status）。
func listMerchantStatusLogsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.MerchantRpc.ListMerchantStatusLogs(r.Context(), &pb.ListMerchantStatusLogsReq{
			Page:       parseInt64(q.Get("page"), 1),
			PageSize:   parseInt64(q.Get("page_size"), 20),
			MerchantId: parseUint64(q.Get("merchant_id")),
			TargetType: int32(parseInt64(q.Get("target_type"), 0)),
			FieldName:  q.Get("field_name"),
			StartTime:  q.Get("start_time"),
			EndTime:    q.Get("end_time"),
		})
		if err != nil {
			writeMerchantRPCError(w, r, "failed to list merchant status logs", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// parseUint64 将无符号整型查询参数安全解析为 uint64，非法或负数均返回 0。
func parseUint64(s string) uint64 {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0
	}
	v, err := strconv.ParseUint(s, 10, 64)
	if err != nil {
		return 0
	}
	return v
}

// parsePathUint64 解析路径中的正整数 ID 参数，为空、非数字或 <=0 时返回 false。
func parsePathUint64(r *http.Request, key string) (uint64, bool) {
	v, err := strconv.ParseUint(strings.TrimSpace(pathvar.Vars(r)[key]), 10, 64)
	if err != nil || v == 0 {
		return 0, false
	}
	return v, true
}

// operatorClientIP 从管理员上下文安全提取终端来源 IP（上下文缺失时返回空字符串）。
func operatorClientIP(ac *adminauth.AdminContext) string {
	if ac == nil {
		return ""
	}
	return ac.ClientIP
}

// writeMerchantRPCError 将 merchant-rpc 返回的 gRPC 错误码映射为后台 REST 语义状态码（400/403/404/409/500）。
func writeMerchantRPCError(w http.ResponseWriter, r *http.Request, fallbackMsg string, err error) {
	st, ok := status.FromError(err)
	if ok {
		switch st.Code() {
		case codes.InvalidArgument, codes.FailedPrecondition:
			errx.WriteError(w, r, errx.BadRequest(st.Message()))
			return
		case codes.PermissionDenied:
			errx.WriteError(w, r, errx.Forbidden(st.Message()))
			return
		case codes.NotFound:
			errx.WriteError(w, r, errx.NotFound(st.Message()))
			return
		case codes.AlreadyExists, codes.Aborted:
			errx.WriteError(w, r, errx.Conflict(st.Message()))
			return
		}
	}
	errx.WriteError(w, r, errx.Internal(fallbackMsg, err))
}
