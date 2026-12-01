package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TMerchantGroupModel = (*customTMerchantGroupModel)(nil)

type (
	// TMerchantGroupModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTMerchantGroupModel.
	TMerchantGroupModel interface {
		tMerchantGroupModel
	}

	customTMerchantGroupModel struct {
		*defaultTMerchantGroupModel
	}
)

// NewTMerchantGroupModel returns a model for the database table.
func NewTMerchantGroupModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TMerchantGroupModel {
	return &customTMerchantGroupModel{
		defaultTMerchantGroupModel: newTMerchantGroupModel(conn, c, opts...),
	}
}
