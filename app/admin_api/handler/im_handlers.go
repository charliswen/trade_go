package handler

import (
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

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
		{Method: http.MethodPost, Path: "/v1/im/messages/broadcast", Auth: AuthPerm, Perms: []string{perm.IMGroupManage}, Handler: broadcastIMMessageHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/im/messages", Auth: AuthPerm, Perms: []string{perm.IMView}, Handler: listIMMessageTasksHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/im/commands", Auth: AuthPerm, Perms: []string{perm.IMView}, Handler: listIMCommandLogsHandler(svcCtx)},
		{Method: http.MethodGet, Path: "/v1/im/templates", Auth: AuthPerm, Perms: []string{perm.IMView}, Handler: listIMTemplatesHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/im/templates", Auth: AuthPerm, Perms: []string{perm.IMTemplateManage}, Handler: upsertIMTemplateHandler(svcCtx)},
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
			writeIMRPCError(w, r, "failed to list im bots", err)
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
		req.OperatorId = operatorAccountID(ac)
		resp, err := svcCtx.ImRpc.UpsertBot(r.Context(), &req)
		if err != nil {
			writeIMRPCError(w, r, "failed to upsert im bot", err)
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
			writeIMRPCError(w, r, "failed to list im groups", err)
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
		req.OperatorId = operatorAccountID(ac)
		resp, err := svcCtx.ImRpc.UpsertGroup(r.Context(), &req)
		if err != nil {
			writeIMRPCError(w, r, "failed to upsert im group", err)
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
			writeIMRPCError(w, r, "failed to send im message", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func broadcastIMMessageHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var req impb.BroadcastMerchantMessageReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid im broadcast message body"))
			return
		}
		req.TraceId = trace.FromContext(r.Context())
		req.OperatorId = operatorAccountID(ac)
		resp, err := svcCtx.ImRpc.BroadcastMerchantMessage(r.Context(), &req)
		if err != nil {
			writeIMRPCError(w, r, "failed to broadcast im message", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func listIMMessageTasksHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.ImRpc.ListMessageTasks(r.Context(), &impb.ListMessageTasksReq{
			Page:      parseInt64(q.Get("page"), 1),
			PageSize:  parseInt64(q.Get("page_size"), 20),
			GroupId:   uint64(parseInt64(q.Get("group_id"), 0)),
			BizRefNo:  q.Get("biz_ref_no"),
			Status:    int32(parseInt64(q.Get("status"), 0)),
			SceneCode: q.Get("scene_code"),
		})
		if err != nil {
			writeIMRPCError(w, r, "failed to list im message tasks", err)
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
			writeIMRPCError(w, r, "failed to list im command logs", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func listIMTemplatesHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		req := &impb.ListTemplatesReq{
			SceneCode: q.Get("scene_code"),
			Locale:    q.Get("locale"),
			Status:    int32(parseInt64(q.Get("status"), 0)),
		}
		if rawPlat := strings.TrimSpace(q.Get("im_platform")); rawPlat != "" {
			if p, err := strconv.ParseInt(rawPlat, 10, 32); err == nil && p >= 0 {
				req.ImPlatform = int32(p)
				req.FilterPlatform = true
			}
		}
		resp, err := svcCtx.ImRpc.ListTemplates(r.Context(), req)
		if err != nil {
			writeIMRPCError(w, r, "failed to list im templates", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

func upsertIMTemplateHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var req impb.UpsertTemplateReq
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid im template body"))
			return
		}
		req.OperatorId = operatorAccountID(ac)
		resp, err := svcCtx.ImRpc.UpsertTemplate(r.Context(), &req)
		if err != nil {
			writeIMRPCError(w, r, "failed to upsert im template", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// writeIMRPCError 将 im-rpc 返回的 gRPC 错误码映射为后台 REST 语义状态码（400/404/409/502/500）。
func writeIMRPCError(w http.ResponseWriter, r *http.Request, fallbackMsg string, err error) {
	st, ok := status.FromError(err)
	if ok {
		switch st.Code() {
		case codes.InvalidArgument, codes.FailedPrecondition:
			errx.WriteError(w, r, errx.BadRequest(st.Message()))
			return
		case codes.NotFound:
			errx.WriteError(w, r, errx.NotFound(st.Message()))
			return
		case codes.AlreadyExists, codes.Aborted:
			errx.WriteError(w, r, errx.Conflict(st.Message()))
			return
		case codes.Unavailable:
			errx.WriteError(w, r, errx.New(http.StatusBadGateway, "UPSTREAM_UNAVAILABLE", st.Message()))
			return
		}
	}
	errx.WriteError(w, r, errx.Internal(fallbackMsg, err))
}
