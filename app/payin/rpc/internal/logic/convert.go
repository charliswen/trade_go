// Package logic 实现 payin-rpc 的代收交易订单、接入安全配置、产品限额与收费规则业务逻辑。
package logic

import (
	"database/sql"
	"strings"
	"time"

	"github.com/charliswen/trade_go/app/payin/model"
	"github.com/charliswen/trade_go/app/payin/rpc/pb"
)

// toPayinMerchantKeyInfo 将代收密钥实体转换为 gRPC 视图对象；绝不向外返回 secret_ciphertext 或明文 HMAC 密钥。
func toPayinMerchantKeyInfo(m *model.TPayinMerchantKey) *pb.PayinMerchantKeyInfo {
	if m == nil {
		return nil
	}
	return &pb.PayinMerchantKeyInfo{
		Id:             uint64(m.Id),
		KeyNo:          m.KeyNo,
		MerchantId:     uint64(m.MerchantId),
		AppId:          uint64(m.AppId),
		Env:            int32(m.Env),
		KeyName:        m.KeyName,
		SignAlg:        m.SignAlg,
		KeyBits:        uint32(m.KeyBits),
		PublicKey:      nullableString(m.PublicKey),
		HasSecret:      m.SecretCiphertext.Valid && strings.TrimSpace(m.SecretCiphertext.String) != "",
		PlatformKeyVer: m.PlatformKeyVer,
		Status:         int32(m.Status),
		ExpiredAt:      formatNullTime(m.ExpiredAt),
		CreatedBy:      uint64(m.CreatedBy),
		UpdatedBy:      uint64(m.UpdatedBy),
		CreatedAt:      m.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:      m.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// toPayinMerchantIPInfo 将代收 API IP 白名单实体转换为 gRPC 视图对象。
func toPayinMerchantIPInfo(m *model.TPayinMerchantIp) *pb.PayinMerchantIPInfo {
	if m == nil {
		return nil
	}
	return &pb.PayinMerchantIPInfo{
		Id:         uint64(m.Id),
		MerchantId: uint64(m.MerchantId),
		AppId:      uint64(m.AppId),
		IpAddr:     m.IpAddr,
		Status:     int32(m.Status),
		Remark:     m.Remark,
		CreatedBy:  uint64(m.CreatedBy),
		UpdatedBy:  uint64(m.UpdatedBy),
		CreatedAt:  m.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:  m.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// toPayinMerchantWebhookInfo 将代收 Webhook 配置实体转换为 gRPC 视图对象。
func toPayinMerchantWebhookInfo(m *model.TPayinMerchantWebhook) *pb.PayinMerchantWebhookInfo {
	if m == nil {
		return nil
	}
	return &pb.PayinMerchantWebhookInfo{
		Id:              uint64(m.Id),
		MerchantId:      uint64(m.MerchantId),
		AppId:           uint64(m.AppId),
		NotifyUrl:       m.NotifyUrl,
		ReturnUrl:       m.ReturnUrl,
		SubscribeEvents: m.SubscribeEvents,
		Status:          int32(m.Status),
		VerifyStatus:    int32(m.VerifyStatus),
		LastVerifiedAt:  formatNullTime(m.LastVerifiedAt),
		UpdatedBy:       uint64(m.UpdatedBy),
		CreatedAt:       m.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:       m.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// toPayinMerchantProductInfo 将代收商户产品与限额实体转换为 gRPC 视图对象（金额统一十进制字符串输出）。
func toPayinMerchantProductInfo(m *model.TPayinMerchantProduct) *pb.PayinMerchantProductInfo {
	if m == nil {
		return nil
	}
	return &pb.PayinMerchantProductInfo{
		Id:             uint64(m.Id),
		MerchantId:     uint64(m.MerchantId),
		AppId:          uint64(m.AppId),
		MethodCode:     m.MethodCode,
		CountryCode:    m.CountryCode,
		Currency:       m.Currency,
		MinAmount:      m.MinAmount.String(),
		MaxAmount:      m.MaxAmount.String(),
		DailyLimit:     m.DailyLimit.String(),
		PayInfoEnabled: m.PayInfoEnabled == 1,
		ApiVersion:     m.ApiVersion,
		Status:         int32(m.Status),
		Remark:         m.Remark,
		CreatedAt:      m.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:      m.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// toPayinFeeRuleInfo 将代收及争议收费规则实体转换为 gRPC 视图对象（费率与金额统一十进制字符串输出）。
func toPayinFeeRuleInfo(m *model.TPayinFeeRule) *pb.PayinFeeRuleInfo {
	if m == nil {
		return nil
	}
	return &pb.PayinFeeRuleInfo{
		Id:          uint64(m.Id),
		RuleCode:    m.RuleCode,
		TargetType:  int32(m.TargetType),
		TargetValue: m.TargetValue,
		FeeScene:    int32(m.FeeScene),
		MethodCode:  m.MethodCode,
		CountryCode: m.CountryCode,
		Currency:    m.Currency,
		ChannelCode: m.ChannelCode,
		CalcMode:    int32(m.CalcMode),
		Rate:        m.Rate.String(),
		FixedFee:    m.FixedFee.String(),
		MinFee:      m.MinFee.String(),
		MaxFee:      m.MaxFee.String(),
		FeeCurrency: m.FeeCurrency,
		Priority:    int32(m.Priority),
		EffectiveAt: m.EffectiveAt.UTC().Format(time.RFC3339),
		ExpiredAt:   formatNullTime(m.ExpiredAt),
		Version:     uint32(m.Version),
		Status:      int32(m.Status),
		Remark:      m.Remark,
		CreatedAt:   m.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:   m.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// isDuplicateEntryErr 判断底层 SQL 错误是否为 MySQL 唯一键冲突（1062）。
func isDuplicateEntryErr(err error) bool {
	if err == nil {
		return false
	}
	msg := err.Error()
	return strings.Contains(msg, "Duplicate entry") || strings.Contains(msg, "Error 1062")
}

// nullableString 安全读取 sql.NullString 内容，空值返回空串。
func nullableString(ns sql.NullString) string {
	if ns.Valid {
		return ns.String
	}
	return ""
}

// formatNullTime 将可空 UTC 时间格式化为 RFC3339 字符串，未设置时返回空串。
func formatNullTime(nt sql.NullTime) string {
	if nt.Valid && !nt.Time.IsZero() {
		return nt.Time.UTC().Format(time.RFC3339)
	}
	return ""
}
