package logic

import (
	"context"
	"sync"

	"github.com/zeromicro/go-zero/core/logx"

	"trade_go/app/ops/model"
	"trade_go/app/ops/rpc/internal/svc"
	"trade_go/app/ops/rpc/pb"
	"trade_go/pkg/httpx"
)

// CheckAllDomainsLogic 实现平台域名池并发批量巡检（受限于界并发池，防连接风暴）。
type CheckAllDomainsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCheckAllDomainsLogic 创建批量域名巡检逻辑实例。
func NewCheckAllDomainsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CheckAllDomainsLogic {
	return &CheckAllDomainsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CheckAllDomains 并发探测全部（或指定类型）平台域名的 DNS/SSL/HTTPS 状态，并批量持久化巡检结果。
func (l *CheckAllDomainsLogic) CheckAllDomains(in *pb.CheckAllDomainsReq) (*pb.CheckAllDomainsResp, error) {
	var rows []model.TOpsDomain
	const qAll = "SELECT `id`,`domain_name`,`domain_type`,`domain_url`,`country_code`,`region`,`is_default`," +
		"`cname_target`,`dns_verified`,`ssl_mode`,`ssl_cert_pem`,`ssl_key_ciphertext`,`ssl_issuer`,`ssl_expires_at`," +
		"`ssl_days_left`,`latency_ms`,`last_check_status`,`last_check_error`,`last_check_at`,`status`,`remark`,`created_at`,`updated_at` " +
		"FROM `t_ops_domain` ORDER BY `domain_type` ASC, `is_default` DESC, `id` ASC"
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows, qAll); err != nil {
		return nil, err
	}

	targets := make([]model.TOpsDomain, 0, len(rows))
	for _, r := range rows {
		if !in.GetIncludeDisabled() && r.Status != 1 {
			continue
		}
		if in.GetDomainType() > 0 && r.DomainType != int64(in.GetDomainType()) {
			continue
		}
		targets = append(targets, r)
	}

	results := make([]*pb.CheckDomainResp, len(targets))
	opts := httpx.OutboundURLOptionsForMode(l.svcCtx.Config.Mode, l.svcCtx.Config.Probe.AllowPrivateNetworkInDev)
	timeout := probeTimeout(l.svcCtx)
	warnDays := defaultSSLWarnDays(l.svcCtx)

	// 限制最大并发度为 5，防止一键全量探活打满出站文件描述符或触发对端风控限流
	const maxConcurrency = 5
	sem := make(chan struct{}, maxConcurrency)
	var wg sync.WaitGroup

	for i := range targets {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()

			row := targets[idx]
			res := ProbeDomain(l.ctx, row.DomainUrl, row.CnameTarget, opts, timeout, warnDays)
			persistProbeResult(l.ctx, l.svcCtx, &row, res)
			results[idx] = probeResultToPB(row.Id, res)
		}(i)
	}
	wg.Wait()

	resp := &pb.CheckAllDomainsResp{
		CheckedCount: int32(len(results)),
		Results:      results,
	}
	for _, item := range results {
		if item == nil {
			continue
		}
		switch item.CheckStatus {
		case CheckStatusHealthy:
			resp.HealthyCount++
		case CheckStatusWarn:
			resp.WarnCount++
		default:
			resp.FailedCount++
		}
	}

	writeAuditLog(l.ctx, l.svcCtx, "domain.check_all", "domain", "ALL", in.GetOperator(), "一键批量探活", nil, map[string]any{
		"checked_count": resp.CheckedCount,
		"healthy_count": resp.HealthyCount,
		"warn_count":    resp.WarnCount,
		"failed_count":  resp.FailedCount,
	})
	return resp, nil
}
