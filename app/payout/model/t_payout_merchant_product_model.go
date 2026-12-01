package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayoutMerchantProductModel = (*customTPayoutMerchantProductModel)(nil)

type (
	// TPayoutMerchantProductModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayoutMerchantProductModel.
	TPayoutMerchantProductModel interface {
		tPayoutMerchantProductModel
	}

	customTPayoutMerchantProductModel struct {
		*defaultTPayoutMerchantProductModel
	}
)

// NewTPayoutMerchantProductModel returns a model for the database table.
func NewTPayoutMerchantProductModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayoutMerchantProductModel {
	return &customTPayoutMerchantProductModel{
		defaultTPayoutMerchantProductModel: newTPayoutMerchantProductModel(conn, c, opts...),
	}
}
