package handler

import (
	"net/http"

	"github.com/charliswen/trade_go/app/admin_api/perm"
	"github.com/charliswen/trade_go/app/admin_api/svc"
	payinpb "github.com/charliswen/trade_go/app/payin/rpc/pb"
	payoutpb "github.com/charliswen/trade_go/app/payout/rpc/pb"
	"github.com/charliswen/trade_go/pkg/errx"
)

// tradeRoutes 声明代收、代付与售后交易域后台路由（含由 trade 域下发的接入安全与收费配置路由）。
func tradeRoutes(svcCtx *svc.ServiceContext) []RouteSpec {
	specs := []RouteSpec{
		{Method: http.MethodGet, Path: "/v1/payin/orders", Auth: AuthPerm, Perms: []string{perm.TradePayinView}, Handler: listPayinOrdersHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/payout/orders", Auth: AuthPerm, Perms: []string{perm.TradePayoutView}, Handler: listPayoutOrdersHandler(svcCtx)},
	}
	return append(specs, accessRoutes(svcCtx)...)
}

// listPayinOrdersHandler 分页查询代收订单列表（GET /v1/payin/orders）。
func listPayinOrdersHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.PayinRpc.ListPayinOrders(r.Context(), &payinpb.ListPayinOrdersReq{
			Page:        parseInt64(q.Get("page"), 1),
			PageSize:    parseInt64(q.Get("page_size"), 20),
			MerchantId:  uint64(parseInt64(q.Get("merchant_id"), 0)),
			ChannelCode: q.Get("channel_code"),
			Currency:    q.Get("currency"),
			Status:      int32(parseInt64(q.Get("status"), 0)),
			OrderNo:     q.Get("order_no"),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list payin orders", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listPayoutOrdersHandler 分页查询代付订单列表（GET /v1/payout/orders）。
func listPayoutOrdersHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.PayoutRpc.ListPayoutOrders(r.Context(), &payoutpb.ListPayoutOrdersReq{
			Page:        parseInt64(q.Get("page"), 1),
			PageSize:    parseInt64(q.Get("page_size"), 20),
			MerchantId:  uint64(parseInt64(q.Get("merchant_id"), 0)),
			ChannelCode: q.Get("channel_code"),
			Currency:    q.Get("currency"),
			Status:      int32(parseInt64(q.Get("status"), 0)),
			OrderNo:     q.Get("order_no"),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list payout orders", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
