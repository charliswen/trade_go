package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ops/model"
	"trade_go/app/ops/rpc/internal/svc"
	"trade_go/app/ops/rpc/pb"
	"trade_go/pkg/httpx"
)

// CheckDomainLogic 实现单域名的 SSRF 安全 DNS/CNAME/TLS/HTTPS 探活，并将结果持久化回写数据库。
type CheckDomainLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCheckDomainLogic 创建单域名探活逻辑实例。
func NewCheckDomainLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CheckDomainLogic {
	return &CheckDomainLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CheckDomain 按 ID 探测已入库域名并回写健康指标，或按临时 URL 探测未入库域名。
func (l *CheckDomainLogic) CheckDomain(in *pb.CheckDomainReq) (*pb.CheckDomainResp, error) {
	var (
		row         *model.TOpsDomain
		targetURL   = strings.TrimSpace(in.GetDomainUrl())
		cnameTarget = strings.TrimSpace(in.GetCnameTarget())
	)

	if in.GetId() > 0 {
		found, err := l.svcCtx.DomainModel.FindOne(l.ctx, in.GetId())
		if err != nil {
			if errors.Is(err, model.ErrNotFound) {
				return nil, status.Errorf(codes.NotFound, "domain id=%d not found", in.GetId())
			}
			return nil, err
		}
		row = found
		if targetURL == "" {
			targetURL = row.DomainUrl
		}
		if cnameTarget == "" {
			cnameTarget = row.CnameTarget
		}
	}
	if targetURL == "" {
		return nil, invalidArg("id or domain_url is required")
	}

	opts := httpx.OutboundURLOptionsForMode(l.svcCtx.Config.Mode, l.svcCtx.Config.Probe.AllowPrivateNetworkInDev)
	res := ProbeDomain(l.ctx, targetURL, cnameTarget, opts, probeTimeout(l.svcCtx), defaultSSLWarnDays(l.svcCtx))

	// 若针对已入库域名探活，将最新 DNS 验证态、SSL 证书到期、延迟与状态持久化回写 t_ops_domain
	if row != nil {
		persistProbeResult(l.ctx, l.svcCtx, row, res)
		writeAuditLog(l.ctx, l.svcCtx, "domain.check", "domain", row.DomainName, in.GetOperator(), res.Message, nil, map[string]any{
			"dns_verified":  res.DNSVerified,
			"tls_valid":     res.TLSValid,
			"ssl_days_left": res.SSLDaysLeft,
			"latency_ms":    res.LatencyMs,
			"check_status":  res.CheckStatus,
		})
	}

	return probeResultToPB(in.GetId(), res), nil
}

// persistProbeResult 将探活结果持久化写入 t_ops_domain，保留行缓存一致性。
func persistProbeResult(ctx context.Context, svcCtx *svc.ServiceContext, row *model.TOpsDomain, res DomainProbeResult) {
	if svcCtx == nil || svcCtx.DomainModel == nil || row == nil {
		return
	}
	if res.DNSVerified {
		row.DnsVerified = 1
	} else {
		row.DnsVerified = 0
	}
	if res.SSLIssuer != "" {
		row.SslIssuer = res.SSLIssuer
	}
	if !res.SSLExpiresAt.IsZero() {
		row.SslExpiresAt = sql.NullTime{Time: res.SSLExpiresAt, Valid: true}
		row.SslDaysLeft = int64(res.SSLDaysLeft)
	} else if !res.TLSValid {
		row.SslDaysLeft = 0
	}
	row.LatencyMs = int64(res.LatencyMs)
	row.LastCheckStatus = int64(res.CheckStatus)
	row.LastCheckError = truncateString(res.Message, 500)
	row.LastCheckAt = sql.NullTime{Time: res.CheckedAt, Valid: true}
	_ = svcCtx.DomainModel.Update(ctx, row)
}

func probeResultToPB(id int64, res DomainProbeResult) *pb.CheckDomainResp {
	resp := &pb.CheckDomainResp{
		Id:            id,
		DomainUrl:     res.DomainURL,
		Reachable:     res.Reachable,
		DnsVerified:   res.DNSVerified,
		ResolvedCname: res.ResolvedCNAME,
		ResolvedIps:   res.ResolvedIPs,
		HttpStatus:    res.HTTPStatus,
		LatencyMs:     res.LatencyMs,
		TlsValid:      res.TLSValid,
		SslIssuer:     res.SSLIssuer,
		SslDaysLeft:   res.SSLDaysLeft,
		CheckStatus:   res.CheckStatus,
		Message:       res.Message,
		CheckedAt:     formatTimeUTC(res.CheckedAt),
	}
	if !res.SSLExpiresAt.IsZero() {
		resp.SslExpiresAt = formatTimeUTC(res.SSLExpiresAt)
	}
	return resp
}

func truncateString(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return s[:maxLen]
}
