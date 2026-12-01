package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TMerchantAppModel = (*customTMerchantAppModel)(nil)

type (
	// TMerchantAppModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTMerchantAppModel.
	TMerchantAppModel interface {
		tMerchantAppModel
	}

	customTMerchantAppModel struct {
		*defaultTMerchantAppModel
	}
)

// NewTMerchantAppModel returns a model for the database table.
func NewTMerchantAppModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TMerchantAppModel {
	return &customTMerchantAppModel{
		defaultTMerchantAppModel: newTMerchantAppModel(conn, c, opts...),
	}
}
