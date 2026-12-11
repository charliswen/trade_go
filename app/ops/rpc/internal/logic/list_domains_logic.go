package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/ops/model"
	"trade_go/app/ops/rpc/internal/svc"
	"trade_go/app/ops/rpc/pb"
)

// ListDomainsLogic 实现平台域名池多维分页查询与顶部 KPI 汇总统计。
type ListDomainsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewListDomainsLogic 创建平台域名列表查询逻辑实例。
func NewListDomainsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ListDomainsLogic {
	return &ListDomainsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ListDomains 查询平台五类域名池，支持按类型、国家、区域、启停状态、SSL 状态及关键词筛选，并返回全局 KPI 统计。
func (l *ListDomainsLogic) ListDomains(in *pb.ListDomainsReq) (*pb.ListDomainsResp, error) {
	var allRows []model.TOpsDomain
	const qAll = "SELECT `id`,`domain_name`,`domain_type`,`domain_url`,`country_code`,`region`,`is_default`," +
		"`cname_target`,`dns_verified`,`ssl_mode`,`ssl_cert_pem`,`ssl_key_ciphertext`,`ssl_issuer`,`ssl_expires_at`," +
		"`ssl_days_left`,`latency_ms`,`last_check_status`,`last_check_error`,`last_check_at`,`status`,`remark`,`created_at`,`updated_at` " +
		"FROM `t_ops_domain` ORDER BY `domain_type` ASC, `is_default` DESC, `id` ASC"
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &allRows, qAll); err != nil {
		return nil, err
	}

	warnDays := defaultSSLWarnDays(l.svcCtx)
	summary := &pb.DomainKpiSummary{
		Total: int64(len(allRows)),
	}
	for i := range allRows {
		r := &allRows[i]
		if r.Status == 1 {
			summary.ActiveCount++
		}
		cls := ClassifyDomainSSLStatus(r, warnDays)
		switch cls {
		case "UNVERIFIED":
			summary.UnverifiedCount++
		case "WARN":
			summary.SslWarnCount++
		}
	}

	filterCountry := strings.ToUpper(strings.TrimSpace(in.GetCountryCode()))
	filterRegion := strings.ToLower(strings.TrimSpace(in.GetRegion()))
	filterSSL := strings.ToUpper(strings.TrimSpace(in.GetSslStatus()))
	filterKW := strings.ToLower(strings.TrimSpace(in.GetKeyword()))

	filtered := make([]*pb.DomainInfo, 0, len(allRows))
	for i := range allRows {
		r := &allRows[i]
		if in.GetDomainType() > 0 && r.DomainType != int64(in.GetDomainType()) {
			continue
		}
		if filterCountry != "" && strings.ToUpper(strings.TrimSpace(r.CountryCode)) != filterCountry {
			continue
		}
		if filterRegion != "" && !strings.Contains(strings.ToLower(r.Region), filterRegion) {
			continue
		}
		if in.GetStatus() > 0 && r.Status != int64(in.GetStatus()) {
			continue
		}
		if filterSSL != "" && ClassifyDomainSSLStatus(r, warnDays) != filterSSL {
			continue
		}
		if filterKW != "" {
			if !strings.Contains(strings.ToLower(r.DomainName), filterKW) &&
				!strings.Contains(strings.ToLower(r.DomainUrl), filterKW) &&
				!strings.Contains(strings.ToLower(r.CnameTarget), filterKW) &&
				!strings.Contains(strings.ToLower(r.Region), filterKW) &&
				!strings.Contains(strings.ToLower(r.Remark), filterKW) {
				continue
			}
		}
		filtered = append(filtered, domainModelToPB(r))
	}

	total := int64(len(filtered))
	page, pageSize := normalizePage(in.GetPage(), in.GetPageSize())
	start := int((page - 1) * pageSize)
	if start >= len(filtered) {
		return &pb.ListDomainsResp{
			Items:   nil,
			Total:   total,
			Summary: summary,
		}, nil
	}
	end := start + int(pageSize)
	if end > len(filtered) {
		end = len(filtered)
	}

	return &pb.ListDomainsResp{
		Items:   filtered[start:end],
		Total:   total,
		Summary: summary,
	}, nil
}
