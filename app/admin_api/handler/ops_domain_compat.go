package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"

	"trade_go/app/admin_api/svc"
	"trade_go/app/ops/rpc/ops"
	"trade_go/app/ops/rpc/pb"
	"trade_go/pkg/adminauth"
	"trade_go/pkg/errx"
)

// legacyDomainJSON 只返回旧通道页面需要的字段，避免将运维证书配置暴露给旧客户端。
func legacyDomainJSON(d *pb.DomainInfo) map[string]any {
	return map[string]any{
		"id": d.GetId(), "domain_name": d.GetDomainName(), "domain_type": d.GetDomainType(),
		"domain_url": d.GetDomainUrl(), "country_code": d.GetCountryCode(), "status": d.GetStatus(),
		"remark": d.GetRemark(), "created_at": d.GetCreatedAt(),
	}
}

// walkOpsDomains 按页委托 ops-rpc 查询，兼容旧页面的前端分页。
func walkOpsDomains(ctx context.Context, rpc ops.Ops, req *pb.ListDomainsReq, visit func(*pb.DomainInfo) bool) error {
	req.Page, req.PageSize = 1, 200
	for {
		resp, err := rpc.ListDomains(ctx, req)
		if err != nil {
			return err
		}
		for _, row := range resp.GetItems() {
			if !visit(row) {
				return nil
			}
		}
		if len(resp.GetItems()) < int(req.PageSize) || int64(req.Page)*int64(req.PageSize) >= resp.GetTotal() {
			return nil
		}
		req.Page++
	}
}

func listLegacyDomainsViaOps(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if svcCtx.OpsRpc == nil {
			http.Error(w, "ops-rpc unavailable", http.StatusServiceUnavailable)
			return
		}
		q := r.URL.Query()
		items := make([]map[string]any, 0)
		err := walkOpsDomains(r.Context(), svcCtx.OpsRpc, &pb.ListDomainsReq{
			DomainType:  int32(parseInt64(q.Get("domain_type"), 0)),
			CountryCode: q.Get("country_code"),
			Status:      int32(parseInt64(q.Get("status"), 0)),
		}, func(row *pb.DomainInfo) bool {
			items = append(items, legacyDomainJSON(row))
			return true
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to list ops domains", err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"items": items})
	}
}

func upsertLegacyDomainViaOps(svcCtx *svc.ServiceContext) http.HandlerFunc {
	type request struct {
		Name    string `json:"domain_name"`
		Type    int32  `json:"domain_type"`
		URL     string `json:"domain_url"`
		Country string `json:"country_code"`
		Status  int32  `json:"status"`
		Remark  string `json:"remark"`
	}
	return func(w http.ResponseWriter, r *http.Request) {
		if svcCtx.OpsRpc == nil {
			http.Error(w, "ops-rpc unavailable", http.StatusServiceUnavailable)
			return
		}
		var body request
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			errx.WriteError(w, r, errx.BadRequest("invalid domain body"))
			return
		}
		name := strings.TrimSpace(body.Name)
		if name == "" {
			errx.WriteError(w, r, errx.BadRequest("domain_name is required"))
			return
		}
		ac, _ := adminauth.FromContext(r.Context())
		in := &pb.UpsertDomainReq{
			DomainName: name, DomainType: body.Type, DomainUrl: body.URL, CountryCode: body.Country,
			Status: body.Status, Remark: body.Remark, Operator: operatorLoginName(ac),
		}
		// 旧表单不包含运维字段。按原有域名名称匹配更新，并保留已有的 TLS 和 DNS 设置。
		err := walkOpsDomains(r.Context(), svcCtx.OpsRpc, &pb.ListDomainsReq{Keyword: name}, func(row *pb.DomainInfo) bool {
			if !strings.EqualFold(row.GetDomainName(), name) {
				return true
			}
			in.Id, in.Region, in.IsDefault, in.CnameTarget = row.GetId(), row.GetRegion(), row.GetIsDefault(), row.GetCnameTarget()
			in.SslMode = row.GetSslMode()
			// ops-rpc 自行保留已有证书与密钥，兼容层不处理证书内容。
			return false
		})
		if err != nil {
			writeChannelRPCError(w, r, "failed to load ops domain before update", err)
			return
		}
		resp, err := svcCtx.OpsRpc.UpsertDomain(r.Context(), in)
		if err != nil {
			writeChannelRPCError(w, r, "failed to upsert ops domain", err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"domain": legacyDomainJSON(resp.GetDomain())})
	}
}
