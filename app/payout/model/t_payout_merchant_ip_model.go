package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayoutMerchantIpModel = (*customTPayoutMerchantIpModel)(nil)

type (
	// TPayoutMerchantIpModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayoutMerchantIpModel.
	TPayoutMerchantIpModel interface {
		tPayoutMerchantIpModel
	}

	customTPayoutMerchantIpModel struct {
		*defaultTPayoutMerchantIpModel
	}
)

// NewTPayoutMerchantIpModel returns a model for the database table.
func NewTPayoutMerchantIpModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayoutMerchantIpModel {
	return &customTPayoutMerchantIpModel{
		defaultTPayoutMerchantIpModel: newTPayoutMerchantIpModel(conn, c, opts...),
	}
}
