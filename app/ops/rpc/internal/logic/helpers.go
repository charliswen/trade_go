// Package logic 实现平台运维与全局配置域（ops-rpc）的核心业务逻辑。
package logic

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ops/domain"
	"trade_go/app/ops/model"
	"trade_go/app/ops/rpc/internal/svc"
	"trade_go/app/ops/rpc/pb"
	"trade_go/pkg/httpx"
)

// 复用领域包常量，保持单一定义源。
const (
	DomainTypeCallback      = domain.TypeCallback
	DomainTypeReturn        = domain.TypeReturn
	DomainTypeCheckout      = domain.TypeCheckout
	DomainTypeGateway       = domain.TypeGateway
	DomainTypeLogin         = domain.TypeLogin
	CheckStatusUnchecked    = domain.CheckStatusUnchecked
	CheckStatusHealthy      = domain.CheckStatusHealthy
	CheckStatusWarn         = domain.CheckStatusWarn
	CheckStatusFailed       = domain.CheckStatusFailed
	MaskedSecretPlaceholder = domain.MaskedSecretPlaceholder
)

// DomainProbeResult 为领域包探活结果的类型别名。
type DomainProbeResult = domain.ProbeResult

// ValidateDomainURL 委托领域包执行域名规范化与 SSRF 安全校验。
func ValidateDomainURL(raw string, mode string, allowPrivateInDev bool) (string, error) {
	return domain.ValidateURL(raw, mode, allowPrivateInDev)
}

// ClassifyDomainSSLStatus 委托领域包计算域名的 SSL/DNS 健康分类。
func ClassifyDomainSSLStatus(row *model.TOpsDomain, warnDays int32) string {
	return domain.ClassifySSLStatus(row, warnDays)
}

// ProbeDomain 委托领域包执行防 SSRF / 防 DNS-Rebinding 的全链路域名探活。
func ProbeDomain(ctx context.Context, rawURL, expectedCNAME string, opts httpx.OutboundURLOptions, timeout time.Duration, sslWarnDays int32) DomainProbeResult {
	return domain.Probe(ctx, rawURL, expectedCNAME, opts, timeout, sslWarnDays)
}

// domainModelToPB 将数据库域名记录转换为只读脱敏的 gRPC DomainInfo（绝不输出私钥密文或明文）。
func domainModelToPB(row *model.TOpsDomain) *pb.DomainInfo {
	if row == nil {
		return nil
	}
	info := &pb.DomainInfo{
		Id:              row.Id,
		DomainName:      row.DomainName,
		DomainType:      int32(row.DomainType),
		DomainUrl:       row.DomainUrl,
		CountryCode:     row.CountryCode,
		Region:          row.Region,
		IsDefault:       row.IsDefault == 1,
		CnameTarget:     row.CnameTarget,
		DnsVerified:     row.DnsVerified == 1,
		SslMode:         row.SslMode,
		SslCertPem:      row.SslCertPem.String,
		HasSslKey:       row.SslKeyCiphertext.Valid && strings.TrimSpace(row.SslKeyCiphertext.String) != "",
		SslIssuer:       row.SslIssuer,
		SslDaysLeft:     int32(row.SslDaysLeft),
		LatencyMs:       int32(row.LatencyMs),
		LastCheckStatus: int32(row.LastCheckStatus),
		LastCheckError:  row.LastCheckError,
		Status:          int32(row.Status),
		Remark:          row.Remark,
		CreatedAt:       formatTimeUTC(row.CreatedAt),
		UpdatedAt:       formatTimeUTC(row.UpdatedAt),
	}
	if row.SslExpiresAt.Valid {
		info.SslExpiresAt = formatTimeUTC(row.SslExpiresAt.Time)
	}
	if row.LastCheckAt.Valid {
		info.LastCheckAt = formatTimeUTC(row.LastCheckAt.Time)
	}
	return info
}

// configModelToPB 将全局 KV 参数转换为 gRPC OpsConfigInfo，对敏感项执行强制脱敏。
func configModelToPB(row *model.TOpsConfig, decryptedValue string, revealSecret bool) *pb.OpsConfigInfo {
	if row == nil {
		return nil
	}
	val := row.ConfigValue.String
	if row.IsSecret == 1 {
		if revealSecret {
			val = decryptedValue
		} else {
			val = MaskedSecretPlaceholder
		}
	}
	return &pb.OpsConfigInfo{
		Id:          row.Id,
		ConfigGroup: row.ConfigGroup,
		ConfigKey:   row.ConfigKey,
		ConfigValue: val,
		ValueType:   row.ValueType,
		IsSecret:    row.IsSecret == 1,
		Status:      int32(row.Status),
		Version:     int32(row.Version),
		Description: row.Description,
		UpdatedBy:   row.UpdatedBy,
		CreatedAt:   formatTimeUTC(row.CreatedAt),
		UpdatedAt:   formatTimeUTC(row.UpdatedAt),
	}
}

func formatTimeUTC(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format(time.RFC3339)
}

func normalizePage(page, pageSize int32) (int32, int32) {
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 {
		pageSize = 20
	}
	if pageSize > 200 {
		pageSize = 200
	}
	return page, pageSize
}

func defaultSSLWarnDays(svcCtx *svc.ServiceContext) int32 {
	if svcCtx != nil && svcCtx.Config.Probe.SSLWarnDays > 0 {
		return svcCtx.Config.Probe.SSLWarnDays
	}
	return 30
}

func probeTimeout(svcCtx *svc.ServiceContext) time.Duration {
	if svcCtx != nil && svcCtx.Config.Probe.TimeoutMs > 0 {
		return time.Duration(svcCtx.Config.Probe.TimeoutMs) * time.Millisecond
	}
	return 6 * time.Second
}

// domainAuditSnapshot 构造域名脱敏审计快照，强制剔除证书私钥字段。
func domainAuditSnapshot(row *model.TOpsDomain) map[string]any {
	if row == nil {
		return nil
	}
	return map[string]any{
		"id":           row.Id,
		"domain_name":  row.DomainName,
		"domain_type":  row.DomainType,
		"domain_url":   row.DomainUrl,
		"country_code": row.CountryCode,
		"region":       row.Region,
		"is_default":   row.IsDefault == 1,
		"cname_target": row.CnameTarget,
		"ssl_mode":     row.SslMode,
		"has_ssl_key":  row.SslKeyCiphertext.Valid && strings.TrimSpace(row.SslKeyCiphertext.String) != "",
		"status":       row.Status,
		"remark":       row.Remark,
	}
}

// configAuditSnapshot 构造全局参数脱敏审计快照，对敏感项只记录占位符。
func configAuditSnapshot(row *model.TOpsConfig) map[string]any {
	if row == nil {
		return nil
	}
	val := row.ConfigValue.String
	if row.IsSecret == 1 {
		val = MaskedSecretPlaceholder
	}
	return map[string]any{
		"config_group": row.ConfigGroup,
		"config_key":   row.ConfigKey,
		"config_value": val,
		"value_type":   row.ValueType,
		"is_secret":    row.IsSecret == 1,
		"status":       row.Status,
		"version":      row.Version,
		"description":  row.Description,
	}
}

// writeAuditLog 写入运维变更审计流水（写入失败不阻断主流程）。
func writeAuditLog(ctx context.Context, svcCtx *svc.ServiceContext, action, targetType, targetID, operator, reason string, beforeObj, afterObj any) {
	if svcCtx == nil || svcCtx.AuditLogModel == nil {
		return
	}
	toNullJSON := func(v any) sql.NullString {
		if v == nil {
			return sql.NullString{}
		}
		b, err := json.Marshal(v)
		if err != nil {
			return sql.NullString{}
		}
		return sql.NullString{String: string(b), Valid: true}
	}
	op := strings.TrimSpace(operator)
	if op == "" {
		op = "system"
	}
	_, _ = svcCtx.AuditLogModel.Insert(ctx, &model.TOpsAuditLog{
		Action:     action,
		TargetType: targetType,
		TargetId:   targetID,
		Operator:   op,
		Reason:     strings.TrimSpace(reason),
		BeforeJson: toNullJSON(beforeObj),
		AfterJson:  toNullJSON(afterObj),
	})
}

// invalidArg 返回统一的 gRPC InvalidArgument 错误。
func invalidArg(format string, args ...any) error {
	return status.Errorf(codes.InvalidArgument, format, args...)
}
