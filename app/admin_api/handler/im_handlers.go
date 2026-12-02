package handler

import (
	"net/http"

	"github.com/charliswen/trade_go/app/admin_api/perm"
	"github.com/charliswen/trade_go/app/admin_api/svc"
	impb "github.com/charliswen/trade_go/app/im/rpc/pb"
	"github.com/charliswen/trade_go/pkg/errx"
)

// imRoutes 声明 IM 群机器人与告警群管理域后台路由（转发至 im-rpc）。
func imRoutes(svcCtx *svc.ServiceContext) []RouteSpec {
	return []RouteSpec{
		{Method: http.MethodGet, Path: "/v1/im/groups", Auth: AuthPerm, Perms: []string{perm.IMView}, Handler: listIMGroupsHandler(svcCtx)},
	}
}

// listIMGroupsHandler 分页查询运营告警群与商户专属服务群配置（GET /v1/im/groups）。
func listIMGroupsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ImRpc.ListGroups(r.Context(), &impb.ListGroupsReq{
			Page:       parseInt64(q.Get("page"), 1),
			PageSize:   parseInt64(q.Get("page_size"), 20),
			GroupType:  int32(parseInt64(q.Get("group_type"), 0)),
			MerchantId: uint64(parseInt64(q.Get("merchant_id"), 0)),
			Status:     int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list im groups", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
