package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TMerchantUserModel = (*customTMerchantUserModel)(nil)

type (
	// TMerchantUserModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTMerchantUserModel.
	TMerchantUserModel interface {
		tMerchantUserModel
	}

	customTMerchantUserModel struct {
		*defaultTMerchantUserModel
	}
)

// NewTMerchantUserModel returns a model for the database table.
func NewTMerchantUserModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TMerchantUserModel {
	return &customTMerchantUserModel{
		defaultTMerchantUserModel: newTMerchantUserModel(conn, c, opts...),
	}
}
