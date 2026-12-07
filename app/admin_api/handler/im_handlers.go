package handler

import (
	"encoding/json"
	"net/http"

	"trade_go/app/admin_api/perm"
	"trade_go/app/admin_api/svc"
	impb "trade_go/app/im/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
	"trade_go/pkg/trace"
)

// imRoutes 声明 IM 群机器人、告警群配置与消息/指令审计域后台路由（转发至 im-rpc）。
func imRoutes(svcCtx *svc.ServiceContext) []RouteSpec {
	return []RouteSpec{
		{Method: http.MethodGet, Path: "/v1/im/bots", Auth: AuthPerm, Perms: []string{perm.IMView}, Handler: listIMBotsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/im/bots", Auth: AuthPerm, Perms: []string{perm.IMBotManage}, Handler: upsertIMBotHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/im/groups", Auth: AuthPerm, Perms: []string{perm.IMView}, Handler: listIMGroupsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/im/groups", Auth: AuthPerm, Perms: []string{perm.IMGroupManage}, Handler: upsertIMGroupHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/im/messages/send", Auth: AuthPerm, Perms: []string{perm.IMGroupManage}, Handler: sendIMMessageHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/im/messages", Auth: AuthPerm, Perms: []string{perm.IMView}, Handler: listIMMessageTasksHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/im/commands", Auth: AuthPerm, Perms: []string{perm.IMView}, Handler: listIMCommandLogsHandler(svcCtx)},
	}
}

func listIMBotsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ImRpc.ListBots(r.Context(), &impb.ListBotsReq{
			ImPlatform: int32(parseInt64(q.Get("im_platform"), 0)),
			Status:     int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list im bots", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func upsertIMBotHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var req impb.UpsertBotReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid im bot body"))
			return
		}
		req.OperatorId = ac.AccountID
		resp, err := svcCtx.ImRpc.UpsertBot(r.Context(), &req)
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to upsert im bot", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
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

func upsertIMGroupHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var req impb.UpsertGroupReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid im group body"))
			return
		}
		req.OperatorId = ac.AccountID
		resp, err := svcCtx.ImRpc.UpsertGroup(r.Context(), &req)
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to upsert im group", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func sendIMMessageHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var req impb.SendMessageReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid im send message body"))
			return
		}
		req.TraceId = trace.FromContext(r.Context())
		resp, err := svcCtx.ImRpc.SendMessage(r.Context(), &req)
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to send im message", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func listIMMessageTasksHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ImRpc.ListMessageTasks(r.Context(), &impb.ListMessageTasksReq{
			Page:     parseInt64(q.Get("page"), 1),
			PageSize: parseInt64(q.Get("page_size"), 20),
			GroupId:  uint64(parseInt64(q.Get("group_id"), 0)),
			BizRefNo: q.Get("biz_ref_no"),
			Status:   int32(parseInt64(q.Get("status"), 0)),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list im message tasks", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func listIMCommandLogsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ImRpc.ListCommandLogs(r.Context(), &impb.ListCommandLogsReq{
			Page:        parseInt64(q.Get("page"), 1),
			PageSize:    parseInt64(q.Get("page_size"), 20),
			GroupId:     uint64(parseInt64(q.Get("group_id"), 0)),
			MerchantId:  uint64(parseInt64(q.Get("merchant_id"), 0)),
			CommandType: q.Get("command_type"),
		})
		if err != nil {
			errx.WriteError(w, r, errx.Internal("failed to list im command logs", err))
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
