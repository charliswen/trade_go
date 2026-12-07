// Package logic 实现 payout-rpc 的代付订单、接入安全配置、产品限额、收费规则与风控二次确认策略业务逻辑。
package logic

import (
	"database/sql"
	"strings"
	"time"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/pb"
)

// toPayoutMerchantKeyInfo 将代付密钥实体转换为 gRPC 视图对象；绝不向外返回 secret_ciphertext 或明文 HMAC 密钥。
func toPayoutMerchantKeyInfo(m *model.TPayoutMerchantKey) *pb.PayoutMerchantKeyInfo {
	if m == nil {
		return nil
	}
	return &pb.PayoutMerchantKeyInfo{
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

// toPayoutMerchantIPInfo 将代付 API IP 白名单实体转换为 gRPC 视图对象。
func toPayoutMerchantIPInfo(m *model.TPayoutMerchantIp) *pb.PayoutMerchantIPInfo {
	if m == nil {
		return nil
	}
	return &pb.PayoutMerchantIPInfo{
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

// toPayoutMerchantWebhookInfo 将代付 Webhook 配置实体转换为 gRPC 视图对象。
func toPayoutMerchantWebhookInfo(m *model.TPayoutMerchantWebhook) *pb.PayoutMerchantWebhookInfo {
	if m == nil {
		return nil
	}
	return &pb.PayoutMerchantWebhookInfo{
		Id:              uint64(m.Id),
		MerchantId:      uint64(m.MerchantId),
		AppId:           uint64(m.AppId),
		NotifyUrl:       m.NotifyUrl,
		SubscribeEvents: m.SubscribeEvents,
		Status:          int32(m.Status),
		VerifyStatus:    int32(m.VerifyStatus),
		LastVerifiedAt:  formatNullTime(m.LastVerifiedAt),
		UpdatedBy:       uint64(m.UpdatedBy),
		CreatedAt:       m.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:       m.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// toPayoutMerchantProductInfo 将代付商户产品与限额实体转换为 gRPC 视图对象（金额统一十进制字符串输出）。
func toPayoutMerchantProductInfo(m *model.TPayoutMerchantProduct) *pb.PayoutMerchantProductInfo {
	if m == nil {
		return nil
	}
	return &pb.PayoutMerchantProductInfo{
		Id:          uint64(m.Id),
		MerchantId:  uint64(m.MerchantId),
		AppId:       uint64(m.AppId),
		MethodCode:  m.MethodCode,
		CountryCode: m.CountryCode,
		Currency:    m.Currency,
		MinAmount:   m.MinAmount.String(),
		MaxAmount:   m.MaxAmount.String(),
		DailyLimit:  m.DailyLimit.String(),
		Status:      int32(m.Status),
		Remark:      m.Remark,
		CreatedAt:   m.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:   m.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// toPayoutFeeRuleInfo 将代付及部分成功退回收费规则实体转换为 gRPC 视图对象（费率与阶梯阈值统一十进制字符串输出）。
func toPayoutFeeRuleInfo(m *model.TPayoutFeeRule) *pb.PayoutFeeRuleInfo {
	if m == nil {
		return nil
	}
	return &pb.PayoutFeeRuleInfo{
		Id:            uint64(m.Id),
		RuleCode:      m.RuleCode,
		TargetType:    int32(m.TargetType),
		TargetValue:   m.TargetValue,
		FeeScene:      int32(m.FeeScene),
		MethodCode:    m.MethodCode,
		CountryCode:   m.CountryCode,
		Currency:      m.Currency,
		ChannelCode:   m.ChannelCode,
		TierType:      int32(m.TierType),
		TierMinAmount: m.TierMinAmount.String(),
		TierMaxAmount: m.TierMaxAmount.String(),
		CalcMode:      int32(m.CalcMode),
		Rate:          m.Rate.String(),
		FixedFee:      m.FixedFee.String(),
		MinFee:        m.MinFee.String(),
		MaxFee:        m.MaxFee.String(),
		FeeCurrency:   m.FeeCurrency,
		Priority:      m.Priority,
		EffectiveAt:   m.EffectiveAt.UTC().Format(time.RFC3339),
		ExpiredAt:     formatNullTime(m.ExpiredAt),
		Version:       uint64(m.Version),
		Status:        int32(m.Status),
		Remark:        m.Remark,
		CreatedAt:     m.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:     m.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// toPayoutMerchantPolicyInfo 将代付风控与二次确认策略实体转换为 gRPC 视图对象。
func toPayoutMerchantPolicyInfo(m *model.TPayoutMerchantPolicy) *pb.PayoutMerchantPolicyInfo {
	if m == nil {
		return nil
	}
	return &pb.PayoutMerchantPolicyInfo{
		Id:                     uint64(m.Id),
		MerchantId:             uint64(m.MerchantId),
		AppId:                  uint64(m.AppId),
		Currency:               m.Currency,
		DeductMode:             int32(m.DeductMode),
		BalanceRatioLimit:      m.BalanceRatioLimit.String(),
		DupCheckIntervalSec:    uint32(m.DupCheckIntervalSec),
		ConfirmAmountThreshold: m.ConfirmAmountThreshold.String(),
		BurstWindowSec:         uint32(m.BurstWindowSec),
		BurstCountThreshold:    uint32(m.BurstCountThreshold),
		BurstHoldActive:        m.BurstHoldActive == 1,
		BurstReleasedAt:        formatNullTime(m.BurstReleasedAt),
		ConfirmApprovers:       m.ConfirmApprovers,
		ConfirmRemind_1Min:     uint32(m.ConfirmRemind1Min),
		ConfirmRemind_2Min:     uint32(m.ConfirmRemind2Min),
		ConfirmTimeoutMin:      uint32(m.ConfirmTimeoutMin),
		UnclaimedEnabled:       m.UnclaimedEnabled == 1,
		ApiVersion:             m.ApiVersion,
		Remark:                 m.Remark,
		CreatedAt:              m.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:              m.UpdatedAt.UTC().Format(time.RFC3339),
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

// webhookToPB 兼容代付回调查询 handler 的命名转换别名。
func webhookToPB(m *model.TPayoutMerchantWebhook) *pb.PayoutMerchantWebhookInfo {
	return toPayoutMerchantWebhookInfo(m)
}

// policyToPB 兼容代付策略查询 handler 的命名转换别名。
func policyToPB(m *model.TPayoutMerchantPolicy) *pb.PayoutMerchantPolicyInfo {
	return toPayoutMerchantPolicyInfo(m)
}
