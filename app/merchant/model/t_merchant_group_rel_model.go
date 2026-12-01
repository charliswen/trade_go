package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TMerchantGroupRelModel = (*customTMerchantGroupRelModel)(nil)

type (
	// TMerchantGroupRelModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTMerchantGroupRelModel.
	TMerchantGroupRelModel interface {
		tMerchantGroupRelModel
	}

	customTMerchantGroupRelModel struct {
		*defaultTMerchantGroupRelModel
	}
)

// NewTMerchantGroupRelModel returns a model for the database table.
func NewTMerchantGroupRelModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TMerchantGroupRelModel {
	return &customTMerchantGroupRelModel{
		defaultTMerchantGroupRelModel: newTMerchantGroupRelModel(conn, c, opts...),
	}
}
