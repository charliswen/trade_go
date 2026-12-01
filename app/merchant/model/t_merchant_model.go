package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TMerchantModel = (*customTMerchantModel)(nil)

type (
	// TMerchantModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTMerchantModel.
	TMerchantModel interface {
		tMerchantModel
	}

	customTMerchantModel struct {
		*defaultTMerchantModel
	}
)

// NewTMerchantModel returns a model for the database table.
func NewTMerchantModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TMerchantModel {
	return &customTMerchantModel{
		defaultTMerchantModel: newTMerchantModel(conn, c, opts...),
	}
}
