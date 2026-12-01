package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TMerchantCurrencyModel = (*customTMerchantCurrencyModel)(nil)

type (
	// TMerchantCurrencyModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTMerchantCurrencyModel.
	TMerchantCurrencyModel interface {
		tMerchantCurrencyModel
	}

	customTMerchantCurrencyModel struct {
		*defaultTMerchantCurrencyModel
	}
)

// NewTMerchantCurrencyModel returns a model for the database table.
func NewTMerchantCurrencyModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TMerchantCurrencyModel {
	return &customTMerchantCurrencyModel{
		defaultTMerchantCurrencyModel: newTMerchantCurrencyModel(conn, c, opts...),
	}
}
