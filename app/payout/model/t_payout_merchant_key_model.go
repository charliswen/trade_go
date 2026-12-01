package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayoutMerchantKeyModel = (*customTPayoutMerchantKeyModel)(nil)

type (
	// TPayoutMerchantKeyModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayoutMerchantKeyModel.
	TPayoutMerchantKeyModel interface {
		tPayoutMerchantKeyModel
	}

	customTPayoutMerchantKeyModel struct {
		*defaultTPayoutMerchantKeyModel
	}
)

// NewTPayoutMerchantKeyModel returns a model for the database table.
func NewTPayoutMerchantKeyModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayoutMerchantKeyModel {
	return &customTPayoutMerchantKeyModel{
		defaultTPayoutMerchantKeyModel: newTPayoutMerchantKeyModel(conn, c, opts...),
	}
}
