package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayinMerchantProductModel = (*customTPayinMerchantProductModel)(nil)

type (
	// TPayinMerchantProductModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayinMerchantProductModel.
	TPayinMerchantProductModel interface {
		tPayinMerchantProductModel
	}

	customTPayinMerchantProductModel struct {
		*defaultTPayinMerchantProductModel
	}
)

// NewTPayinMerchantProductModel returns a model for the database table.
func NewTPayinMerchantProductModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayinMerchantProductModel {
	return &customTPayinMerchantProductModel{
		defaultTPayinMerchantProductModel: newTPayinMerchantProductModel(conn, c, opts...),
	}
}
