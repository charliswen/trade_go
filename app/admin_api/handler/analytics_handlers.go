package handler

import (
	"encoding/json"
	"net/http"

	"trade_go/app/admin_api/perm"
	"trade_go/app/admin_api/svc"
	anapb "trade_go/app/analytics/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
	"trade_go/pkg/trace"
)

// analyticsRoutes 声明数据看板与统计报表导出域后台路由（转发至 analytics-rpc）。
func analyticsRoutes(svcCtx *svc.ServiceContext) []RouteSpec {
	return []RouteSpec{
		{Method: http.MethodGet, Path: "/v1/dashboard/ping", Auth: AuthPerm, Perms: []string{perm.DashboardView}, Handler: dashboardPingHandler},
		{Method: http.MethodGet, Path: "/v1/dashboard/trends", Auth: AuthPerm, Perms: []string{perm.DashboardView}, Handler: getTrendDashboardHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/dashboard/daily-profit", Auth: AuthPerm, Perms: []string{perm.DashboardView}, Handler: listDailyProfitHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/dashboard/exports", Auth: AuthPerm, Perms: []string{perm.DashboardExport}, Handler: createExportTaskHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/dashboard/exports", Auth: AuthPerm, Perms: []string{perm.DashboardExport}, Handler: listExportTasksHandler(svcCtx)},
	}
}

// dashboardPingHandler 看板连通性探活接口，用于联调验证权限码校验链路。
func dashboardPingHandler(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "ok",
		"service":  "trade-admin-api",
		"trace_id": trace.FromContext(r.Context()),
	})
}

// getTrendDashboardHandler 查询 5 维趋势看板数据（GET /v1/dashboard/trends）。
func getTrendDashboardHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.AnalyticsRpc.GetTrendDashboard(r.Context(), &anapb.GetTrendDashboardReq{
			Dimension:   q.Get("dimension"),
			RangeType:   q.Get("range_type"),
			BizType:     int32(parseInt64(q.Get("biz_type"), 1)),
			Currency:    q.Get("currency"),
			MerchantId:  uint64(parseInt64(q.Get("merchant_id"), 0)),
			ChannelCode: q.Get("channel_code"),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to get trend dashboard", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listDailyProfitHandler 分页查询平台日毛利统计（GET /v1/dashboard/daily-profit）。
func listDailyProfitHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.AnalyticsRpc.ListDailyProfit(r.Context(), &anapb.ListDailyProfitReq{
			Page:       parseInt64(q.Get("page"), 1),
			PageSize:   parseInt64(q.Get("page_size"), 20),
			StartDate:  q.Get("start_date"),
			EndDate:    q.Get("end_date"),
			BizType:    int32(parseInt64(q.Get("biz_type"), 0)),
			Currency:   q.Get("currency"),
			MerchantId: uint64(parseInt64(q.Get("merchant_id"), 0)),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list daily profit", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// createExportTaskHandler 创建异步财务/统计报表导出任务（POST /v1/dashboard/exports）。
func createExportTaskHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			MerchantID   uint64 `json:"merchant_id"`
			ReportType   string `json:"report_type"`
			FileFormat   string `json:"file_format"`
			FilterParams string `json:"filter_params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid export task body"))
			return
		}
		resp, err := svcCtx.AnalyticsRpc.CreateExportTask(r.Context(), &anapb.CreateExportTaskReq{
			RequesterType: 1, // 1: 运营后台发起
			RequesterId:   ac.AccountID,
			MerchantId:    body.MerchantID,
			ReportType:    body.ReportType,
			FileFormat:    body.FileFormat,
			FilterParams:  body.FilterParams,
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to create export task", err))
			return
		}
		writeJSON(w, http.StatusCreated, resp)
	}
}

// listExportTasksHandler 分页查询报表导出任务列表（GET /v1/dashboard/exports）。
func listExportTasksHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.AnalyticsRpc.ListExportTasks(r.Context(), &anapb.ListExportTasksReq{
			Page:          parseInt64(q.Get("page"), 1),
			PageSize:      parseInt64(q.Get("page_size"), 20),
			RequesterType: int32(parseInt64(q.Get("requester_type"), 0)),
			MerchantId:    uint64(parseInt64(q.Get("merchant_id"), 0)),
			Status:        int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list export tasks", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
