package handler

import (
	"net/http"

	"github.com/charliswen/trade_go/app/admin_api/perm"
	"github.com/charliswen/trade_go/app/admin_api/svc"
	chpb "github.com/charliswen/trade_go/app/channel/rpc/pb"
	"github.com/charliswen/trade_go/pkg/errx"
)

// channelRoutes 声明渠道与路由域全部后台路由（转发至 channel-rpc）。
func channelRoutes(svcCtx *svc.ServiceContext) []RouteSpec {
	return []RouteSpec{
		{Method: http.MethodGet, Path: "/v1/channels", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listChannelsHandler(svcCtx)},
	}
}

// listChannelsHandler 处理上游通道分页查询（GET /v1/channels），透传至 channel-rpc。
func listChannelsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListChannels(r.Context(), &chpb.ListChannelsReq{
			Page:        parseInt64(q.Get("page"), 1),
			PageSize:    parseInt64(q.Get("page_size"), 20),
			Status:      int32(parseInt64(q.Get("status"), 0)),
			CountryCode: q.Get("country_code"),
			Keyword:     q.Get("keyword"),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list channels", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listCurrenciesHandler 查询全局币种下拉字典（GET /v1/dictionaries/currencies），默认仅返回启用币种。
func listCurrenciesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListCurrencies(r.Context(), &chpb.ListCurrenciesReq{
			Status: int32(parseInt64(q.Get("status"), 1)),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list currencies", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listPaymentMethodsHandler 查询支付方式下拉字典（GET /v1/dictionaries/payment-methods），支持按大类筛选。
func listPaymentMethodsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ChannelRpc.ListPaymentMethods(r.Context(), &chpb.ListPaymentMethodsReq{
			Status:   int32(parseInt64(q.Get("status"), 1)),
			Category: q.Get("category"),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list payment methods", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
