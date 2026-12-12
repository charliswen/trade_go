// Package handler 实现商户自助门户（portal）的 HTTP 路由注册与租户强隔离处理函数。
// 所有受保护接口一律从已验签 JWT 会话中读取 merchant_id，绝不信任客户端透传的商户标识，彻底杜绝越权（IDOR）。
package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/rest/pathvar"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	chpb "trade_go/app/channel/rpc/pb"
	ledgerpb "trade_go/app/ledger/rpc/pb"
	merchantpb "trade_go/app/merchant/rpc/pb"
	notifypb "trade_go/app/notify/rpc/pb"
	payinpb "trade_go/app/payin/rpc/pb"
	payoutpb "trade_go/app/payout/rpc/pb"
	"trade_go/app/portal/auth"
	"trade_go/app/portal/internal/svc"
	"trade_go/pkg/errx"
	"trade_go/pkg/merchantdto"
	"trade_go/pkg/trace"
)

// RegisterHandlers 注册商户 Web 门户 BFF 全部公共与受保护路由。
func RegisterHandlers(server *rest.Server, svcCtx *svc.ServiceContext) {
	protect := func(h http.HandlerFunc) http.HandlerFunc {
		return trace.Middleware(svcCtx.JWT.Middleware(h))
	}

	server.AddRoutes([]rest.Route{
		// 健康探针与心跳
		{Method: http.MethodGet, Path: "/livez", Handler: svcCtx.HealthProbe.LivezHandler},
		{Method: http.MethodGet, Path: "/readyz", Handler: svcCtx.HealthProbe.ReadyzHandler},
		{Method: http.MethodGet, Path: "/portal/v1/ping", Handler: trace.Middleware(pingHandler)},

		// 商户子账号登录（公开入口）、改密与安全登出（受保护入口）
		{Method: http.MethodPost, Path: "/portal/v1/auth/login", Handler: trace.Middleware(loginHandler(svcCtx))},
		{Method: http.MethodPost, Path: "/portal/v1/auth/change-password", Handler: protect(changePasswordHandler(svcCtx))},
		{Method: http.MethodPost, Path: "/portal/v1/auth/logout", Handler: protect(logoutHandler(svcCtx))},

		// 受保护商户自助接口（强制按 JWT 中 merchant_id 隔离）
		{Method: http.MethodGet, Path: "/portal/v1/profile", Handler: protect(profileHandler(svcCtx))},
		{Method: http.MethodGet, Path: "/portal/v1/accounts", Handler: protect(listAccountsHandler(svcCtx))},
		{Method: http.MethodGet, Path: "/portal/v1/ledger/entries", Handler: protect(listLedgerEntriesHandler(svcCtx))},

		{Method: http.MethodGet, Path: "/portal/v1/payin/orders", Handler: protect(listPayinOrdersHandler(svcCtx))},
		{Method: http.MethodGet, Path: "/portal/v1/payin/orders/:order_no", Handler: protect(getPayinOrderHandler(svcCtx))},

		{Method: http.MethodGet, Path: "/portal/v1/payout/orders", Handler: protect(listPayoutOrdersHandler(svcCtx))},
		{Method: http.MethodGet, Path: "/portal/v1/payout/orders/:order_no", Handler: protect(getPayoutOrderHandler(svcCtx))},
		{Method: http.MethodPost, Path: "/portal/v1/payout/orders", Handler: protect(createPayoutOrderHandler(svcCtx))},

		{Method: http.MethodGet, Path: "/portal/v1/notify/tasks", Handler: protect(listNotifyTasksHandler(svcCtx))},
		{Method: http.MethodPost, Path: "/portal/v1/notify/resend", Handler: protect(resendNotifyHandler(svcCtx))},
		{Method: http.MethodPost, Path: "/portal/v1/notify/mock", Handler: protect(sendMockNotifyHandler(svcCtx))},

		{Method: http.MethodGet, Path: "/portal/v1/dictionaries", Handler: protect(dictionariesHandler(svcCtx))},
	})
}

func pingHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"service":  "trade-portal",
		"trace_id": trace.FromContext(r.Context()),
	})
}

// loginHandler 校验商户号、子账号密码与可选 TOTP，签发商户门户 Bearer JWT。
func loginHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			MerchantNo string `json:"merchant_no"`
			UserName   string `json:"user_name"`
			Password   string `json:"password"`
			TOTPCode   string `json:"totp_code"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid login payload"))
			return
		}
		resp, err := svcCtx.MerchantRpc.AuthenticateMerchantUser(r.Context(), &merchantpb.AuthenticateMerchantUserReq{
			MerchantNo:    strings.TrimSpace(body.MerchantNo),
			UserName:      strings.TrimSpace(body.UserName),
			PasswordPlain: body.Password,
			TotpCode:      strings.TrimSpace(body.TOTPCode),
			ClientIp:      auth.ExtractClientIP(r),
		})
		if err != nil {
			writeRPCError(w, r, "authenticate merchant user failed", err)
			return
		}
		if !resp.Authenticated || resp.User == nil {
			errx.WriteError(w, r, errx.Unauthenticated(resp.DenyReason))
			return
		}

		token, exp, err := svcCtx.JWT.Issue(auth.Session{
			UserID:        resp.User.Id,
			MerchantID:    resp.User.MerchantId,
			MerchantNo:    resp.User.MerchantNo,
			UserName:      resp.User.UserName,
			RoleID:        resp.User.RoleId,
			IsMaster:      resp.User.IsMaster,
			MustChangePwd: resp.User.MustChangePwd,
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to issue session token", err))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"access_token":    token,
			"token_type":      "Bearer",
			"expires_at":      exp.UTC().Format(time.RFC3339),
			"must_change_pwd": resp.User.MustChangePwd,
			"user":            resp.User,
		})
	}
}

// changePasswordHandler 允许当前登录子账号在校验原密码后修改密码，解除首次登录强制改密标记并换发新令牌。
func changePasswordHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, _ := auth.FromContext(r.Context())
		var body struct {
			OldPassword string `json:"old_password"`
			NewPassword string `json:"new_password"`
			TOTPCode    string `json:"totp_code"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid change password payload"))
			return
		}
		if len(body.NewPassword) < 8 {
			errx.WriteError(w, r, errx.BadRequest("new_password must be at least 8 characters"))
			return
		}
		if body.NewPassword == body.OldPassword {
			errx.WriteError(w, r, errx.BadRequest("new_password must differ from old_password"))
			return
		}
		authResp, err := svcCtx.MerchantRpc.AuthenticateMerchantUser(r.Context(), &merchantpb.AuthenticateMerchantUserReq{
			MerchantNo:    sess.MerchantNo,
			UserName:      sess.UserName,
			PasswordPlain: body.OldPassword,
			TotpCode:      strings.TrimSpace(body.TOTPCode),
			ClientIp:      sess.ClientIP,
		})
		if err != nil {
			writeRPCError(w, r, "verify old password failed", err)
			return
		}
		if !authResp.Authenticated || authResp.User == nil {
			errx.WriteError(w, r, errx.Unauthenticated(authResp.DenyReason))
			return
		}

		updResp, err := svcCtx.MerchantRpc.UpsertMerchantUser(r.Context(), &merchantpb.UpsertMerchantUserReq{
			MerchantId:    sess.MerchantID,
			UserName:      sess.UserName,
			PasswordPlain: body.NewPassword,
			IsMaster:      sess.IsMaster,
			ClientIp:      sess.ClientIP,
		})
		if err != nil {
			writeRPCError(w, r, "update merchant user password failed", err)
			return
		}

		// 改密后立即吊销该子账号所有历史会话令牌（PCI Req 8 秒级吊销），再签发全新会话
		_ = svcCtx.JWT.RevokeUserSessions(r.Context(), sess.UserID)
		_ = svcCtx.JWT.RevokeSession(r.Context(), sess.SessionID)

		newToken, exp, err := svcCtx.JWT.Issue(auth.Session{
			UserID:        sess.UserID,
			MerchantID:    sess.MerchantID,
			MerchantNo:    sess.MerchantNo,
			UserName:      sess.UserName,
			RoleID:        sess.RoleID,
			IsMaster:      sess.IsMaster,
			MustChangePwd: false,
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to refresh session token", err))
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"access_token":    newToken,
			"token_type":      "Bearer",
			"expires_at":      exp.UTC().Format(time.RFC3339),
			"must_change_pwd": false,
			"user":            updResp.User,
		})
	}
}

// logoutHandler 立即吊销当前商户子账号会话令牌，防止已退出令牌继续被重放。
func logoutHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, _ := auth.FromContext(r.Context())
		if sess != nil && sess.SessionID != "" {
			_ = svcCtx.JWT.RevokeSession(r.Context(), sess.SessionID)
		}
		writeJSON(w, http.StatusOK, map[string]any{"logged_out": true})
	}
}

// profileHandler 返回当前登录商户的基础档案、已开通币种及子账号会话信息。
func profileHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, _ := auth.FromContext(r.Context())
		resp, err := svcCtx.MerchantRpc.GetMerchant(r.Context(), &merchantpb.GetMerchantReq{
			Id: sess.MerchantID,
		})
		if err != nil {
			writeRPCError(w, r, "failed to query merchant profile", err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"session": map[string]any{
				"user_id":     sess.UserID,
				"merchant_id": sess.MerchantID,
				"merchant_no": sess.MerchantNo,
				"user_name":   sess.UserName,
				"is_master":   sess.IsMaster,
			},
			"merchant":   resp.Merchant,
			"currencies": resp.Currencies,
		})
	}
}

// listAccountsHandler 查询当前商户名下多币种六池资金账户（强制 owner_type=1, owner_id=session.MerchantID）。
func listAccountsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, _ := auth.FromContext(r.Context())
		q := r.URL.Query()
		resp, err := svcCtx.LedgerRpc.ListAccounts(r.Context(), &ledgerpb.ListAccountsReq{
			Page:      parseInt64(q.Get("page"), 1),
			PageSize:  parseInt64(q.Get("page_size"), 20),
			OwnerType: 1, // 1: 商户账户
			OwnerId:   sess.MerchantID,
			Currency:  strings.ToUpper(strings.TrimSpace(q.Get("currency"))),
		})
		if err != nil {
			writeRPCError(w, r, "failed to list merchant accounts", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listLedgerEntriesHandler 分页查询当前商户的复式账务流水（强制归属当前商户）。
func listLedgerEntriesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, _ := auth.FromContext(r.Context())
		q := r.URL.Query()
		resp, err := svcCtx.LedgerRpc.ListLedgerEntries(r.Context(), &ledgerpb.ListLedgerEntriesReq{
			Page:      parseInt64(q.Get("page"), 1),
			PageSize:  parseInt64(q.Get("page_size"), 20),
			OwnerType: 1,
			OwnerId:   sess.MerchantID,
			Currency:  strings.ToUpper(strings.TrimSpace(q.Get("currency"))),
			BizType:   strings.TrimSpace(q.Get("biz_type")),
			BizNo:     strings.TrimSpace(q.Get("biz_no")),
		})
		if err != nil {
			writeRPCError(w, r, "failed to list ledger entries", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listPayinOrdersHandler 分页查询当前商户名下代收订单。
func listPayinOrdersHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, _ := auth.FromContext(r.Context())
		q := r.URL.Query()
		resp, err := svcCtx.PayinRpc.ListPayinOrders(r.Context(), &payinpb.ListPayinOrdersReq{
			Page:            parseInt64(q.Get("page"), 1),
			PageSize:        parseInt64(q.Get("page_size"), 20),
			MerchantId:      sess.MerchantID,
			Currency:        strings.ToUpper(strings.TrimSpace(q.Get("currency"))),
			Status:          int32(parseInt64(q.Get("status"), 0)),
			OrderNo:         strings.TrimSpace(q.Get("order_no")),
			MerchantOrderNo: strings.TrimSpace(q.Get("merchant_order_no")),
			MethodCode:      strings.TrimSpace(q.Get("method_code")),
			MemberId:        strings.TrimSpace(q.Get("member_id")),
			ClientIp:        strings.TrimSpace(q.Get("client_ip")),
		})
		if err != nil {
			writeRPCError(w, r, "failed to list payin orders", err)
			return
		}
		writeJSON(w, http.StatusOK, merchantdto.FromPayinOrderList(resp.Total, resp.Items))
	}
}

// getPayinOrderHandler 查询单笔代收订单详情，并校验订单归属当前商户以防越权探测（严格按白名单 DTO 裁剪内部成本/利润字段）。
func getPayinOrderHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, _ := auth.FromContext(r.Context())
		orderNo := strings.TrimSpace(pathvar.Vars(r)["order_no"])
		resp, err := svcCtx.PayinRpc.GetPayinOrder(r.Context(), &payinpb.GetPayinOrderReq{
			OrderNo:    orderNo,
			MerchantId: sess.MerchantID,
		})
		if err != nil {
			writeRPCError(w, r, "failed to get payin order", err)
			return
		}
		if resp.Order == nil || resp.Order.MerchantId != sess.MerchantID {
			errx.WriteError(w, r, errx.NotFound("payin order not found"))
			return
		}
		writeJSON(w, http.StatusOK, &merchantdto.GetPayinResp{
			Order: merchantdto.FromPayinOrder(resp.Order),
		})
	}
}

// listPayoutOrdersHandler 分页查询当前商户名下代付订单（按商户白名单 DTO 裁剪内部通道与利润字段）。
func listPayoutOrdersHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, _ := auth.FromContext(r.Context())
		q := r.URL.Query()
		resp, err := svcCtx.PayoutRpc.ListPayoutOrders(r.Context(), &payoutpb.ListPayoutOrdersReq{
			Page:            parseInt64(q.Get("page"), 1),
			PageSize:        parseInt64(q.Get("page_size"), 20),
			MerchantId:      sess.MerchantID,
			Currency:        strings.ToUpper(strings.TrimSpace(q.Get("currency"))),
			Status:          int32(parseInt64(q.Get("status"), 0)),
			OrderNo:         strings.TrimSpace(q.Get("order_no")),
			MerchantOrderNo: strings.TrimSpace(q.Get("merchant_order_no")),
			MethodCode:      strings.TrimSpace(q.Get("method_code")),
		})
		if err != nil {
			writeRPCError(w, r, "failed to list payout orders", err)
			return
		}
		writeJSON(w, http.StatusOK, merchantdto.FromPayoutOrderList(resp.Total, resp.Items))
	}
}

// getPayoutOrderHandler 查询单笔代付订单详情，并校验订单归属当前商户（严格裁剪内部成本/利润字段）。
func getPayoutOrderHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, _ := auth.FromContext(r.Context())
		orderNo := strings.TrimSpace(pathvar.Vars(r)["order_no"])
		resp, err := svcCtx.PayoutRpc.GetPayoutOrder(r.Context(), &payoutpb.GetPayoutOrderReq{
			OrderNo:    orderNo,
			MerchantId: sess.MerchantID,
		})
		if err != nil {
			writeRPCError(w, r, "failed to get payout order", err)
			return
		}
		if resp.Order == nil || resp.Order.MerchantId != sess.MerchantID {
			errx.WriteError(w, r, errx.NotFound("payout order not found"))
			return
		}
		writeJSON(w, http.StatusOK, &merchantdto.GetPayoutResp{
			Order: merchantdto.FromPayoutOrder(resp.Order),
		})
	}
}

// createPayoutOrderHandler 商户在自助后台发起单笔代付下单（固定 order_from=2）：
//   - 前置校验主账号或已授出款角色子账号权限（禁止只读无角色子账号越权出款）；
//   - 强制二次身份核验（校验操作密码 + TOTP MFA + 子账号未冻结实时状态）；
//   - 透传 member_id 与收款人信息，并严格按商户白名单 DTO 裁剪响应出参。
func createPayoutOrderHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, _ := auth.FromContext(r.Context())
		if sess.MustChangePwd {
			errx.WriteError(w, r, errx.Forbidden("must change initial password before submitting payout"))
			return
		}
		// 子账号 RBAC 红线：非主账号且未绑定授权操作角色（RoleID==0 的只读子账号）严禁发起代付出款
		if !sess.IsMaster && sess.RoleID == 0 {
			errx.WriteError(w, r, errx.Forbidden("sub-account lacks payout initiation role"))
			return
		}
		var body struct {
			AppID           uint64 `json:"app_id"`
			MerchantOrderNo string `json:"merchant_order_no"`
			MethodCode      string `json:"method_code"`
			CountryCode     string `json:"country_code"`
			Currency        string `json:"currency"`
			ApplyAmount     string `json:"apply_amount"`
			BankCode        string `json:"bank_code"`
			AccountNo       string `json:"account_no"`
			AccountName     string `json:"account_name"`
			MemberID        string `json:"member_id"`
			NotifyURL       string `json:"notify_url"`
			PayeeType       string `json:"payee_type"`
			BankName        string `json:"bank_name"`
			PayeePhone      string `json:"payee_phone"`
			PayeeEmail      string `json:"payee_email"`
			PayeeFirstName  string `json:"payee_first_name"`
			PayeeLastName   string `json:"payee_last_name"`
			ExtraParam      string `json:"extra_param"`
			Remark          string `json:"remark"`
			AuthPassword    string `json:"auth_password"` // 出款二次确认密码（与登录/资金口令核验，并实时检验子账号未被冻结）
			TOTPCode        string `json:"totp_code"`     // 出款二次 MFA 验证码（子账号开启 TOTP 时必填）
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid create payout body"))
			return
		}
		if strings.TrimSpace(body.AuthPassword) == "" {
			errx.WriteError(w, r, errx.BadRequest("auth_password is required to authorize portal payout"))
			return
		}

		// 1. 资金写操作二次强认证（核验操作密码 + TOTP MFA，并实时核查该子账号是否已被冻结或停用）
		stepUpResp, err := svcCtx.MerchantRpc.AuthenticateMerchantUser(r.Context(), &merchantpb.AuthenticateMerchantUserReq{
			MerchantNo:    sess.MerchantNo,
			UserName:      sess.UserName,
			PasswordPlain: body.AuthPassword,
			TotpCode:      strings.TrimSpace(body.TOTPCode),
			ClientIp:      sess.ClientIP,
		})
		if err != nil {
			writeRPCError(w, r, "step-up authentication for payout failed", err)
			return
		}
		if !stepUpResp.Authenticated || stepUpResp.User == nil {
			errx.WriteError(w, r, errx.Forbidden("payout step-up verification failed: "+stepUpResp.DenyReason))
			return
		}

		// 2. 实时校验商户状态、代付开关与分组/代理链（防止旧 JWT 在商户被冻结或关闭代付后继续出款）
		accessResp, err := svcCtx.MerchantRpc.VerifyMerchantAccess(r.Context(), &merchantpb.VerifyMerchantAccessReq{
			MerchantId: sess.MerchantID,
			MerchantNo: sess.MerchantNo,
			AppId:      body.AppID,
			BizType:    2, // 2: 代付
		})
		if err != nil {
			writeRPCError(w, r, "failed to verify merchant payout access", err)
			return
		}
		if !accessResp.Allowed {
			errx.WriteError(w, r, errx.Forbidden(accessResp.DenyReason))
			return
		}

		resp, err := svcCtx.PayoutRpc.CreatePayoutOrder(r.Context(), &payoutpb.CreatePayoutOrderReq{
			TraceId:         trace.FromContext(r.Context()),
			MerchantId:      sess.MerchantID,
			MerchantNo:      sess.MerchantNo,
			AppId:           body.AppID,
			MerchantOrderNo: strings.TrimSpace(body.MerchantOrderNo),
			MethodCode:      strings.TrimSpace(body.MethodCode),
			CountryCode:     strings.ToUpper(strings.TrimSpace(body.CountryCode)),
			Currency:        strings.ToUpper(strings.TrimSpace(body.Currency)),
			ApplyAmount:     strings.TrimSpace(body.ApplyAmount),
			BankCode:        strings.TrimSpace(body.BankCode),
			AccountNo:       strings.TrimSpace(body.AccountNo),
			AccountName:     strings.TrimSpace(body.AccountName),
			MemberId:        strings.TrimSpace(body.MemberID),
			NotifyUrl:       strings.TrimSpace(body.NotifyURL),
			PayeeType:       strings.TrimSpace(body.PayeeType),
			BankName:        strings.TrimSpace(body.BankName),
			PayeePhone:      strings.TrimSpace(body.PayeePhone),
			PayeeEmail:      strings.TrimSpace(body.PayeeEmail),
			PayeeFirstName:  strings.TrimSpace(body.PayeeFirstName),
			PayeeLastName:   strings.TrimSpace(body.PayeeLastName),
			ExtraParam:      strings.TrimSpace(body.ExtraParam),
			ClientIp:        sess.ClientIP,
			Remark:          strings.TrimSpace(body.Remark),
			OrderFrom:       2, // 2: 商户后台自助下单
			T1UnixMs:        time.Now().UTC().UnixMilli(),
			GroupIds:        accessResp.GroupIds,
			AgentChain:      accessResp.AgentChain,
		})
		if err != nil {
			writeRPCError(w, r, "failed to create payout order", err)
			return
		}
		writeJSON(w, http.StatusCreated, &merchantdto.CreatePayoutResp{
			Order:          merchantdto.FromPayoutOrder(resp.Order),
			RequireConfirm: resp.RequireConfirm,
			ConfirmNo:      resp.ConfirmNo,
		})
	}
}

// listNotifyTasksHandler 分页查询当前商户的异步 Webhook 通知任务。
func listNotifyTasksHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, _ := auth.FromContext(r.Context())
		q := r.URL.Query()
		resp, err := svcCtx.NotifyRpc.ListWebhookTasks(r.Context(), &notifypb.ListWebhookTasksReq{
			Page:       parseInt64(q.Get("page"), 1),
			PageSize:   parseInt64(q.Get("page_size"), 20),
			MerchantId: sess.MerchantID,
			OrderNo:    strings.TrimSpace(q.Get("order_no")),
			Status:     int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			writeRPCError(w, r, "failed to list notify tasks", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// resendNotifyHandler 商户自助补发回调通知（交由 notify_rpc 原子校验 notify_no 归属当前商户，无分页截断）。
func resendNotifyHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, _ := auth.FromContext(r.Context())
		var body struct {
			NotifyNo string `json:"notify_no"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.NotifyNo) == "" {
			errx.WriteError(w, r, errx.BadRequest("notify_no is required"))
			return
		}
		resp, err := svcCtx.NotifyRpc.ResendWebhook(r.Context(), &notifypb.ResendWebhookReq{
			TraceId:     trace.FromContext(r.Context()),
			NotifyNo:    strings.TrimSpace(body.NotifyNo),
			OperatorId:  sess.UserID,
			TriggerType: 4, // 4: 商户门户自助补发
			MerchantId:  sess.MerchantID,
		})
		if err != nil {
			writeRPCError(w, r, "failed to resend webhook", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// sendMockNotifyHandler 商户在自助联调台发起授权模拟回调（仅写 mock 审计表，不触碰真实订单与资金）。
func sendMockNotifyHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		sess, _ := auth.FromContext(r.Context())
		var body struct {
			BizType     int32  `json:"biz_type"`
			MockOrderNo string `json:"mock_order_no"`
			MockStatus  string `json:"mock_status"`
			TargetURL   string `json:"target_url"`
			PayloadJSON string `json:"payload_json"`
			Reason      string `json:"reason"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid mock callback payload"))
			return
		}
		resp, err := svcCtx.NotifyRpc.SendMockCallback(r.Context(), &notifypb.SendMockCallbackReq{
			TraceId:        trace.FromContext(r.Context()),
			MerchantId:     sess.MerchantID,
			BizType:        body.BizType,
			MockOrderNo:    strings.TrimSpace(body.MockOrderNo),
			MockStatus:     strings.TrimSpace(body.MockStatus),
			TargetUrl:      strings.TrimSpace(body.TargetURL),
			PayloadJson:    body.PayloadJSON,
			OperatorId:     sess.UserID,
			OperatorSource: 2, // 2: 商户门户自助发起
			ClientIp:       sess.ClientIP,
			Reason:         strings.TrimSpace(body.Reason),
		})
		if err != nil {
			writeRPCError(w, r, "failed to send mock callback", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// dictionariesHandler 返回启用中的币种与支付方式公共字典，供商户门户下拉筛选渲染。
func dictionariesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		curResp, err := svcCtx.ChannelRpc.ListCurrencies(r.Context(), &chpb.ListCurrenciesReq{Status: 1})
		if err != nil {
			writeRPCError(w, r, "failed to list currencies", err)
			return
		}
		pmResp, err := svcCtx.ChannelRpc.ListPaymentMethods(r.Context(), &chpb.ListPaymentMethodsReq{Status: 1})
		if err != nil {
			writeRPCError(w, r, "failed to list payment methods", err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{
			"currencies":      curResp.Items,
			"payment_methods": pmResp.Items,
		})
	}
}

func writeJSON(w http.ResponseWriter, statusCode int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(statusCode)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeRPCError(w http.ResponseWriter, r *http.Request, fallback string, err error) {
	if st, ok := status.FromError(err); ok {
		switch st.Code() {
		case codes.InvalidArgument, codes.FailedPrecondition:
			errx.WriteError(w, r, errx.BadRequest(st.Message()))
			return
		case codes.NotFound:
			errx.WriteError(w, r, errx.NotFound(st.Message()))
			return
		case codes.Unauthenticated:
			errx.WriteError(w, r, errx.Unauthenticated(st.Message()))
			return
		case codes.PermissionDenied:
			errx.WriteError(w, r, errx.Forbidden(st.Message()))
			return
		}
	}
	errx.WriteError(w, r, errx.Internal(fallback, err))
}

func parseInt64(s string, def int64) int64 {
	if s == "" {
		return def
	}
	v, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return def
	}
	return v
}
