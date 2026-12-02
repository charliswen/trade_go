package handler

import (
	"encoding/json"
	"net/http"

	"github.com/charliswen/trade_go/app/admin_api/perm"
	"github.com/charliswen/trade_go/app/admin_api/svc"
	riskpb "github.com/charliswen/trade_go/app/risk/rpc/pb"
	"github.com/charliswen/trade_go/pkg/adminauth"
	"github.com/charliswen/trade_go/pkg/errx"
)

// riskRoutes 声明风控黑白灰名单与运营预警域后台路由（转发至 risk-rpc）。
func riskRoutes(svcCtx *svc.ServiceContext) []RouteSpec {
	return []RouteSpec{
		{Method: http.MethodGet, Path: "/v1/risk/name-list", Auth: AuthPerm, Perms: []string{perm.RiskView}, Handler: listRiskNameListHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/risk/name-list", Auth: AuthPerm, Perms: []string{perm.RiskListManage}, Handler: upsertRiskNameListHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/risk/alerts", Auth: AuthPerm, Perms: []string{perm.RiskView}, Handler: listRiskAlertsHandler(svcCtx)},
	}
}

// listRiskNameListHandler 分页查询风控黑白灰名单（GET /v1/risk/name-list）。
func listRiskNameListHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.RiskRpc.ListNameList(r.Context(), &riskpb.ListNameListReq{
			Page:        parseInt64(q.Get("page"), 1),
			PageSize:    parseInt64(q.Get("page_size"), 20),
			ListType:    int32(parseInt64(q.Get("list_type"), 0)),
			EntityType:  int32(parseInt64(q.Get("entity_type"), 0)),
			EntityValue: q.Get("entity_value"),
			MerchantId:  uint64(parseInt64(q.Get("merchant_id"), 0)),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list risk name list", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// upsertRiskNameListHandler 新增或更新统一风控黑白灰名单项（POST /v1/risk/name-list）。
func upsertRiskNameListHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			ListType    int32  `json:"list_type"`
			EntityType  int32  `json:"entity_type"`
			EntityValue string `json:"entity_value"`
			BizType     int32  `json:"biz_type"`
			MerchantID  uint64 `json:"merchant_id"`
			Reason      string `json:"reason"`
			ExpireAt    string `json:"expire_at"`
			Status      int32  `json:"status"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid risk name list body"))
			return
		}
		resp, err := svcCtx.RiskRpc.UpsertNameList(r.Context(), &riskpb.UpsertNameListReq{
			ListType:    body.ListType,
			EntityType:  body.EntityType,
			EntityValue: body.EntityValue,
			BizType:     body.BizType,
			MerchantId:  body.MerchantID,
			Reason:      body.Reason,
			ExpireAt:    body.ExpireAt,
			Status:      body.Status,
			OperatorId:  ac.AccountID,
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to upsert risk name list", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listRiskAlertsHandler 分页查询运营监控预警事件（GET /v1/risk/alerts）。
func listRiskAlertsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.RiskRpc.ListAlertEvents(r.Context(), &riskpb.ListAlertEventsReq{
			Page:       parseInt64(q.Get("page"), 1),
			PageSize:   parseInt64(q.Get("page_size"), 20),
			AlertScene: int32(parseInt64(q.Get("alert_scene"), 0)),
			Status:     int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list risk alerts", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
