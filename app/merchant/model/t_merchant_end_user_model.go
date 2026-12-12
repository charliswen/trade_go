package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TMerchantEndUserModel = (*customTMerchantEndUserModel)(nil)

type (
	// TMerchantEndUserModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTMerchantEndUserModel.
	TMerchantEndUserModel interface {
		tMerchantEndUserModel
	}

	customTMerchantEndUserModel struct {
		*defaultTMerchantEndUserModel
	}
)

// NewTMerchantEndUserModel returns a model for the database table.
func NewTMerchantEndUserModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TMerchantEndUserModel {
	return &customTMerchantEndUserModel{
		defaultTMerchantEndUserModel: newTMerchantEndUserModel(conn, c, opts...),
	}
}
