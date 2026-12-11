package handler

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/zeromicro/go-zero/rest/pathvar"

	"trade_go/app/admin_api/perm"
	"trade_go/app/admin_api/svc"
	opspb "trade_go/app/ops/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
)

// opsRoutes 注册平台运维与全局配置域路由（域名池管理、主域切换、批量探活、全局 KV 参数与运维审计流水）。
func opsRoutes(svcCtx *svc.ServiceContext) []RouteSpec {
	return []RouteSpec{
		// 兼容尚未迁移的后台页面，域名数据和规则一律由 ops-rpc 管理。
		{Method: http.MethodGet, Path: "/v1/channels/domains", Auth: AuthPerm, Perms: []string{perm.ChannelView}, Handler: listLegacyDomainsViaOps(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/channels/domains", Auth: AuthPerm, Perms: []string{perm.ChannelManage}, Handler: upsertLegacyDomainViaOps(svcCtx)},

		// 平台五类域名池管理
		{Method: http.MethodGet, Path: "/v1/ops/domains", Auth: AuthPerm, Perms: []string{perm.OpsView}, Handler: listOpsDomainsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/ops/domains", Auth: AuthPerm, Perms: []string{perm.OpsDomainManage}, Handler: upsertOpsDomainHandler(svcCtx)},
		{Method: http.MethodDelete, Path: "/v1/ops/domains/:id", Auth: AuthPerm, Perms: []string{perm.OpsDomainManage}, Handler: deleteOpsDomainHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/ops/domains/:id/default", Auth: AuthPerm, Perms: []string{perm.OpsDomainManage}, Handler: setDefaultOpsDomainHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/ops/domains/check", Auth: AuthPerm, Perms: []string{perm.OpsView}, Handler: checkOpsDomainHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/ops/domains/check-all", Auth: AuthPerm, Perms: []string{perm.OpsDomainManage}, Handler: checkAllOpsDomainsHandler(svcCtx)},

		// 平台全局 KV 参数配置
		{Method: http.MethodGet, Path: "/v1/ops/configs", Auth: AuthPerm, Perms: []string{perm.OpsView}, Handler: listOpsConfigsHandler(svcCtx)},
		{Method: http.MethodPost, Path: "/v1/ops/configs", Auth: AuthPerm, Perms: []string{perm.OpsConfigManage}, Handler: upsertOpsConfigHandler(svcCtx)},

		// 平台运维审计日志
		{Method: http.MethodGet, Path: "/v1/ops/audit-logs", Auth: AuthPerm, Perms: []string{perm.OpsView}, Handler: listOpsAuditLogsHandler(svcCtx)},
	}
}

func operatorLoginName(ac *adminauth.AdminContext) string {
	if ac == nil {
		return "system"
	}
	if s := strings.TrimSpace(ac.LoginName); s != "" {
		return s
	}
	if s := strings.TrimSpace(ac.DisplayName); s != "" {
		return s
	}
	return "system"
}

// listOpsDomainsHandler 查询平台域名池及顶部 KPI 汇总（GET /v1/ops/domains）。
func listOpsDomainsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.OpsRpc.ListDomains(r.Context(), &opspb.ListDomainsReq{
			DomainType:  int32(parseInt64(q.Get("domain_type"), 0)),
			CountryCode: q.Get("country_code"),
			Region:      q.Get("region"),
			Status:      int32(parseInt64(q.Get("status"), 0)),
			SslStatus:   q.Get("ssl_status"),
			Keyword:     q.Get("keyword"),
			Page:        int32(parseInt64(q.Get("page"), 1)),
			PageSize:    int32(parseInt64(q.Get("page_size"), 20)),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list ops domains", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// upsertOpsDomainHandler 新增或编辑平台域名（POST /v1/ops/domains），落库后联动刷新 ops/channel 热更新缓存。
func upsertOpsDomainHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			Id          int64  `json:"id"`
			DomainName  string `json:"domain_name"`
			DomainType  int32  `json:"domain_type"`
			DomainUrl   string `json:"domain_url"`
			CountryCode string `json:"country_code"`
			Region      string `json:"region"`
			IsDefault   bool   `json:"is_default"`
			CnameTarget string `json:"cname_target"`
			SslMode     string `json:"ssl_mode"`
			SslCertPem  string `json:"ssl_cert_pem"`
			SslKeyPem   string `json:"ssl_key_pem"`
			ClearSslKey bool   `json:"clear_ssl_key"`
			Status      int32  `json:"status"`
			Remark      string `json:"remark"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid upsert ops domain body"))
			return
		}
		resp, err := svcCtx.OpsRpc.UpsertDomain(r.Context(), &opspb.UpsertDomainReq{
			Id:          body.Id,
			DomainName:  body.DomainName,
			DomainType:  body.DomainType,
			DomainUrl:   body.DomainUrl,
			CountryCode: body.CountryCode,
			Region:      body.Region,
			IsDefault:   body.IsDefault,
			CnameTarget: body.CnameTarget,
			SslMode:     body.SslMode,
			SslCertPem:  body.SslCertPem,
			SslKeyPem:   body.SslKeyPem,
			ClearSslKey: body.ClearSslKey,
			Status:      body.Status,
			Remark:      body.Remark,
			Operator:    operatorLoginName(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to upsert ops domain", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// deleteOpsDomainHandler 删除指定备用域名（DELETE /v1/ops/domains/:id），主域名受后端保护不可直接删除。
func deleteOpsDomainHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		id := parseInt64(pathvar.Vars(r)["id"], 0)
		resp, err := svcCtx.OpsRpc.DeleteDomain(r.Context(), &opspb.DeleteDomainReq{
			Id:       id,
			Operator: operatorLoginName(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to delete ops domain", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// setDefaultOpsDomainHandler 切换同类型同国家的默认主域名（POST /v1/ops/domains/:id/default）。
func setDefaultOpsDomainHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		id := parseInt64(pathvar.Vars(r)["id"], 0)
		resp, err := svcCtx.OpsRpc.SetDefaultDomain(r.Context(), &opspb.SetDefaultDomainReq{
			Id:       id,
			Operator: operatorLoginName(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to set default ops domain", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// checkOpsDomainHandler 对单个域名执行 SSRF 安全的 DNS/CNAME/TLS/HTTPS 探活（POST /v1/ops/domains/check）。
func checkOpsDomainHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			Id          int64  `json:"id"`
			DomainUrl   string `json:"domain_url"`
			CnameTarget string `json:"cname_target"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid check ops domain body"))
			return
		}
		resp, err := svcCtx.OpsRpc.CheckDomain(r.Context(), &opspb.CheckDomainReq{
			Id:          body.Id,
			DomainUrl:   body.DomainUrl,
			CnameTarget: body.CnameTarget,
			Operator:    operatorLoginName(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to check ops domain", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// checkAllOpsDomainsHandler 一键并发巡检全部（或指定类型）域名（POST /v1/ops/domains/check-all）。
func checkAllOpsDomainsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			DomainType      int32 `json:"domain_type"`
			IncludeDisabled bool  `json:"include_disabled"`
		}
		// 允许空 Body 直接触发全量启用域名探活
		_ = json.NewDecoder(r.Body).Decode(&body)
		resp, err := svcCtx.OpsRpc.CheckAllDomains(r.Context(), &opspb.CheckAllDomainsReq{
			DomainType:      body.DomainType,
			IncludeDisabled: body.IncludeDisabled,
			Operator:        operatorLoginName(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to check all ops domains", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listOpsConfigsHandler 查询平台全局 KV 参数列表（GET /v1/ops/configs），敏感项恒定脱敏。
func listOpsConfigsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.OpsRpc.ListConfigs(r.Context(), &opspb.ListConfigsReq{
			ConfigGroup: q.Get("config_group"),
			Keyword:     q.Get("keyword"),
			Status:      int32(parseInt64(q.Get("status"), 0)),
			Page:        int32(parseInt64(q.Get("page"), 1)),
			PageSize:    int32(parseInt64(q.Get("page_size"), 50)),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list ops configs", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// upsertOpsConfigHandler 新增或更新平台全局 KV 参数（POST /v1/ops/configs）。
func upsertOpsConfigHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		ac, _ := adminauth.FromContext(r.Context())
		var body struct {
			ConfigGroup string `json:"config_group"`
			ConfigKey   string `json:"config_key"`
			ConfigValue string `json:"config_value"`
			ValueType   string `json:"value_type"`
			IsSecret    bool   `json:"is_secret"`
			Status      int32  `json:"status"`
			Description string `json:"description"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid upsert ops config body"))
			return
		}
		resp, err := svcCtx.OpsRpc.UpsertConfig(r.Context(), &opspb.UpsertConfigReq{
			ConfigGroup: body.ConfigGroup,
			ConfigKey:   body.ConfigKey,
			ConfigValue: body.ConfigValue,
			ValueType:   body.ValueType,
			IsSecret:    body.IsSecret,
			Status:      body.Status,
			Description: body.Description,
			Operator:    operatorLoginName(ac),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to upsert ops config", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}

// listOpsAuditLogsHandler 查询平台运维配置变更审计流水（GET /v1/ops/audit-logs）。
func listOpsAuditLogsHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		resp, err := svcCtx.OpsRpc.ListOpsAuditLogs(r.Context(), &opspb.ListOpsAuditLogsReq{
			Action:     q.Get("action"),
			TargetType: q.Get("target_type"),
			TargetId:   q.Get("target_id"),
			Operator:   q.Get("operator"),
			Page:       int32(parseInt64(q.Get("page"), 1)),
			PageSize:   int32(parseInt64(q.Get("page_size"), 20)),
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list ops audit logs", err)
			return
		}
		writeJSON(w, http.StatusOK, resp)
	}
}
