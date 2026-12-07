// Package logic 实现 merchant-rpc 的核心业务逻辑，包括商户开户、详情查询、分页筛选、状态变更与介绍人绑定。
package logic

import (
	"database/sql"
	"time"

	"github.com/charliswen/trade_go/app/merchant/model"
	"github.com/charliswen/trade_go/app/merchant/rpc/pb"
)

// toMerchantInfo 将数据库实体 TMerchant 转换为 gRPC 响应对象 pb.MerchantInfo（时间统一格式化为 UTC RFC3339）。
func toMerchantInfo(m *model.TMerchant) *pb.MerchantInfo {
	if m == nil {
		return nil
	}
	return &pb.MerchantInfo{
		Id:                uint64(m.Id),
		MerchantNo:        m.MerchantNo,
		MerchantName:      m.MerchantName,
		MerchantType:      int32(m.MerchantType),
		BusinessType:      m.BusinessType,
		CountryCode:       m.CountryCode,
		Timezone:          m.Timezone,
		Locale:            m.Locale,
		Email:             m.Email,
		PhoneCode:         m.PhoneCode,
		Phone:             m.Phone,
		AgentId:           uint64(m.AgentId),
		AgentIds:          m.AgentIds,
		Status:            int32(m.Status),
		PayinEnabled:      m.PayinEnabled == 1,
		PayoutEnabled:     m.PayoutEnabled == 1,
		WithdrawEnabled:   m.Withdraw == 1,
		RiskLevel:         uint32(m.RiskLevel),
		Remark:            m.Remark,
		CreatedAt:         m.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:         m.UpdatedAt.UTC().Format(time.RFC3339),
		EnableIpWhitelist: m.EnableIpWhitelist == 1,
		IpWhitelist:       nullableString(m.IpWhitelist),
		CreateIp:          m.CreateIp,
	}
}

// nullableString 安全读取 sql.NullString 的字符串内容，未设置时返回空串。
func nullableString(ns sql.NullString) string {
	if ns.Valid {
		return ns.String
	}
	return ""
}

// toMerchantGroupInfo 将商户分组实体转换为 gRPC 响应对象并附带关联商户计数。
func toMerchantGroupInfo(g *model.TMerchantGroup, merchantCount int64) *pb.MerchantGroupInfo {
	if g == nil {
		return nil
	}
	return &pb.MerchantGroupInfo{
		Id:            uint64(g.Id),
		GroupCode:     g.GroupCode,
		GroupName:     g.GroupName,
		Status:        int32(g.Status),
		Remark:        g.Remark,
		MerchantCount: merchantCount,
		CreatedAt:     g.CreatedAt.UTC().Format(time.RFC3339),
		UpdatedAt:     g.UpdatedAt.UTC().Format(time.RFC3339),
	}
}

// boolToInt64 将布尔开关转换为 MySQL TINYINT 标志值（true -> 1, false -> 0）。
func boolToInt64(v bool) int64 {
	if v {
		return 1
	}
	return 0
}
