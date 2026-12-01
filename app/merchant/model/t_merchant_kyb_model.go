package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TMerchantKybModel = (*customTMerchantKybModel)(nil)

type (
	// TMerchantKybModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTMerchantKybModel.
	TMerchantKybModel interface {
		tMerchantKybModel
	}

	customTMerchantKybModel struct {
		*defaultTMerchantKybModel
	}
)

// NewTMerchantKybModel returns a model for the database table.
func NewTMerchantKybModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TMerchantKybModel {
	return &customTMerchantKybModel{
		defaultTMerchantKybModel: newTMerchantKybModel(conn, c, opts...),
	}
}
