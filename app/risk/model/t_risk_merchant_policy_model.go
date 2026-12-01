package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TRiskMerchantPolicyModel = (*customTRiskMerchantPolicyModel)(nil)

type (
	// TRiskMerchantPolicyModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTRiskMerchantPolicyModel.
	TRiskMerchantPolicyModel interface {
		tRiskMerchantPolicyModel
	}

	customTRiskMerchantPolicyModel struct {
		*defaultTRiskMerchantPolicyModel
	}
)

// NewTRiskMerchantPolicyModel returns a model for the database table.
func NewTRiskMerchantPolicyModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TRiskMerchantPolicyModel {
	return &customTRiskMerchantPolicyModel{
		defaultTRiskMerchantPolicyModel: newTRiskMerchantPolicyModel(conn, c, opts...),
	}
}
