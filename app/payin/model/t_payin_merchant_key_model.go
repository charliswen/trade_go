package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayinMerchantKeyModel = (*customTPayinMerchantKeyModel)(nil)

type (
	// TPayinMerchantKeyModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayinMerchantKeyModel.
	TPayinMerchantKeyModel interface {
		tPayinMerchantKeyModel
	}

	customTPayinMerchantKeyModel struct {
		*defaultTPayinMerchantKeyModel
	}
)

// NewTPayinMerchantKeyModel returns a model for the database table.
func NewTPayinMerchantKeyModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayinMerchantKeyModel {
	return &customTPayinMerchantKeyModel{
		defaultTPayinMerchantKeyModel: newTPayinMerchantKeyModel(conn, c, opts...),
	}
}
