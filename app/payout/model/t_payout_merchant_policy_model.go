package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayoutMerchantPolicyModel = (*customTPayoutMerchantPolicyModel)(nil)

type (
	// TPayoutMerchantPolicyModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayoutMerchantPolicyModel.
	TPayoutMerchantPolicyModel interface {
		tPayoutMerchantPolicyModel
	}

	customTPayoutMerchantPolicyModel struct {
		*defaultTPayoutMerchantPolicyModel
	}
)

// NewTPayoutMerchantPolicyModel returns a model for the database table.
func NewTPayoutMerchantPolicyModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayoutMerchantPolicyModel {
	return &customTPayoutMerchantPolicyModel{
		defaultTPayoutMerchantPolicyModel: newTPayoutMerchantPolicyModel(conn, c, opts...),
	}
}
