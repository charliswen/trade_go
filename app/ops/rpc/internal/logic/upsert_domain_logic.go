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
)

// UpsertDomainLogic 实现平台域名的创建与编辑，保障主域名保护、SSRF 校验、SSL 私钥 AEAD 加密与跨服务热更。
type UpsertDomainLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertDomainLogic 创建域名写入逻辑实例。
func NewUpsertDomainLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertDomainLogic {
	return &UpsertDomainLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertDomain 创建或更新平台域名记录（支持按 ID 或 domain_name 定位更新），并联动失效 ops/channel 缓存。
func (l *UpsertDomainLogic) UpsertDomain(in *pb.UpsertDomainReq) (*pb.UpsertDomainResp, error) {
	domainName := strings.TrimSpace(in.GetDomainName())
	if domainName == "" {
		return nil, invalidArg("domain_name is required")
	}
	if in.GetDomainType() < DomainTypeCallback || in.GetDomainType() > DomainTypeLogin {
		return nil, invalidArg("domain_type must be in 1..5")
	}

	normalizedURL, err := ValidateDomainURL(
		in.GetDomainUrl(),
		l.svcCtx.Config.Mode,
		l.svcCtx.Config.Probe.AllowPrivateNetworkInDev,
	)
	if err != nil {
		return nil, invalidArg("invalid domain_url: %v", err)
	}

	countryCode := strings.ToUpper(strings.TrimSpace(in.GetCountryCode()))
	region := strings.TrimSpace(in.GetRegion())
	cnameTarget := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(in.GetCnameTarget())), ".")
	sslMode := strings.ToUpper(strings.TrimSpace(in.GetSslMode()))
	if sslMode == "" {
		sslMode = "AUTO"
	}
	if sslMode != "AUTO" && sslMode != "CUSTOM" {
		return nil, invalidArg("ssl_mode must be AUTO or CUSTOM")
	}

	st := int64(in.GetStatus())
	if st == 0 {
		st = 1
	}
	if st != 1 && st != 2 {
		return nil, invalidArg("status must be 1(active) or 2(disabled)")
	}

	// 支持按 ID 精准更新（允许改名）或按 domain_name 幂等更新
	var existing *model.TOpsDomain
	if in.GetId() > 0 {
		found, fErr := l.svcCtx.DomainModel.FindOne(l.ctx, in.GetId())
		if fErr != nil {
			if errors.Is(fErr, model.ErrNotFound) {
				return nil, status.Errorf(codes.NotFound, "domain id=%d not found", in.GetId())
			}
			return nil, fErr
		}
		existing = found
	} else {
		found, fErr := l.svcCtx.DomainModel.FindOneByDomainName(l.ctx, domainName)
		if fErr != nil && !errors.Is(fErr, model.ErrNotFound) {
			return nil, fErr
		}
		existing = found
	}

	// 主域名硬性保护：处于默认主域名状态时不允许直接停用，必须先将其他启用域名设为主域
	wantDefault := in.GetIsDefault()
	if existing != nil && existing.IsDefault == 1 {
		if st == 2 {
			return nil, status.Error(codes.FailedPrecondition, "默认主域名禁止直接停用，请先切换其他启用域名为主域名")
		}
		// 编辑主域名若未显式通过 SetDefaultDomain 切走，则保持主域身份不被意外清空
		wantDefault = true
	}
	if wantDefault && st != 1 {
		return nil, status.Error(codes.FailedPrecondition, "停用状态的域名不能设为默认主域名")
	}

	// 处理自定义 SSL 私钥：仅接受加密后密文落库，严禁明文保存
	var sslKeyCipher sql.NullString
	if existing != nil {
		sslKeyCipher = existing.SslKeyCiphertext
	}
	if in.GetClearSslKey() || sslMode == "AUTO" {
		sslKeyCipher = sql.NullString{}
	}
	if rawKey := strings.TrimSpace(in.GetSslKeyPem()); rawKey != "" {
		if l.svcCtx.AEAD == nil {
			return nil, status.Error(codes.FailedPrecondition, "未配置主加密密钥（SecretCrypto / OPS_SECRET_KEY_V1），拒绝存储 SSL 私钥")
		}
		enc, encErr := l.svcCtx.AEAD.Encrypt([]byte(rawKey))
		if encErr != nil {
			return nil, status.Errorf(codes.Internal, "encrypt ssl key failed: %v", encErr)
		}
		sslKeyCipher = sql.NullString{String: enc, Valid: true}
	}

	var sslCert sql.NullString
	if sslMode == "CUSTOM" {
		if cert := strings.TrimSpace(in.GetSslCertPem()); cert != "" {
			sslCert = sql.NullString{String: cert, Valid: true}
		} else if existing != nil {
			sslCert = existing.SslCertPem
		}
	}

	isDefaultInt := int64(0)
	if wantDefault {
		isDefaultInt = 1
	}

	beforeSnap := domainAuditSnapshot(existing)

	var saved *model.TOpsDomain
	if existing == nil {
		row := &model.TOpsDomain{
			DomainName:       domainName,
			DomainType:       int64(in.GetDomainType()),
			DomainUrl:        normalizedURL,
			CountryCode:      countryCode,
			Region:           region,
			IsDefault:        isDefaultInt,
			CnameTarget:      cnameTarget,
			SslMode:          sslMode,
			SslCertPem:       sslCert,
			SslKeyCiphertext: sslKeyCipher,
			Status:           st,
			Remark:           strings.TrimSpace(in.GetRemark()),
		}
		res, insErr := l.svcCtx.DomainModel.Insert(l.ctx, row)
		if insErr != nil {
			return nil, insErr
		}
		id, _ := res.LastInsertId()
		row.Id = id
		saved, err = l.svcCtx.DomainModel.FindOne(l.ctx, id)
		if err != nil {
			saved = row
		}
	} else {
		// 若域名 URL 或期望 CNAME 发生变化，重置 DNS 验证状态以便重新探测
		urlChanged := existing.DomainUrl != normalizedURL || existing.CnameTarget != cnameTarget
		existing.DomainName = domainName
		existing.DomainType = int64(in.GetDomainType())
		existing.DomainUrl = normalizedURL
		existing.CountryCode = countryCode
		existing.Region = region
		existing.IsDefault = isDefaultInt
		existing.CnameTarget = cnameTarget
		existing.SslMode = sslMode
		existing.SslCertPem = sslCert
		existing.SslKeyCiphertext = sslKeyCipher
		existing.Status = st
		existing.Remark = strings.TrimSpace(in.GetRemark())
		if urlChanged {
			existing.DnsVerified = 0
			existing.LastCheckStatus = CheckStatusUnchecked
			existing.LastCheckError = ""
		}
		if updErr := l.svcCtx.DomainModel.Update(l.ctx, existing); updErr != nil {
			return nil, updErr
		}
		saved = existing
	}

	// 若本次将域名设为默认主域，原子清除同类型同国家下其他域名的主域标记
	if saved.IsDefault == 1 {
		if err := clearSiblingDefaults(l.ctx, l.svcCtx, saved.DomainType, saved.CountryCode, saved.Id); err != nil {
			return nil, err
		}
	}

	_ = l.svcCtx.OpsCache.InvalidateDomains(l.ctx, "upsert_domain:"+saved.DomainName)
	writeAuditLog(l.ctx, l.svcCtx, "domain.upsert", "domain", saved.DomainName, in.GetOperator(), saved.Remark, beforeSnap, domainAuditSnapshot(saved))

	return &pb.UpsertDomainResp{
		Domain: domainModelToPB(saved),
	}, nil
}

// clearSiblingDefaults 将同类型、同国家下除 keepID 以外的所有主域名标记置 0，确保每组仅有一个主域。
func clearSiblingDefaults(ctx context.Context, svcCtx *svc.ServiceContext, domainType int64, countryCode string, keepID int64) error {
	var siblings []model.TOpsDomain
	const q = "SELECT `id`,`domain_name`,`domain_type`,`domain_url`,`country_code`,`region`,`is_default`," +
		"`cname_target`,`dns_verified`,`ssl_mode`,`ssl_cert_pem`,`ssl_key_ciphertext`,`ssl_issuer`,`ssl_expires_at`," +
		"`ssl_days_left`,`latency_ms`,`last_check_status`,`last_check_error`,`last_check_at`,`status`,`remark`,`created_at`,`updated_at` " +
		"FROM `t_ops_domain` WHERE `domain_type` = ? AND `country_code` = ? AND `is_default` = 1 AND `id` <> ?"
	if err := svcCtx.DB.QueryRowsCtx(ctx, &siblings, q, domainType, countryCode, keepID); err != nil {
		return err
	}
	for i := range siblings {
		siblings[i].IsDefault = 0
		if err := svcCtx.DomainModel.Update(ctx, &siblings[i]); err != nil {
			return err
		}
	}
	return nil
}
