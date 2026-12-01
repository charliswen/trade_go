package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TMerchantStatusLogModel = (*customTMerchantStatusLogModel)(nil)

type (
	// TMerchantStatusLogModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTMerchantStatusLogModel.
	TMerchantStatusLogModel interface {
		tMerchantStatusLogModel
	}

	customTMerchantStatusLogModel struct {
		*defaultTMerchantStatusLogModel
	}
)

// NewTMerchantStatusLogModel returns a model for the database table.
func NewTMerchantStatusLogModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TMerchantStatusLogModel {
	return &customTMerchantStatusLogModel{
		defaultTMerchantStatusLogModel: newTMerchantStatusLogModel(conn, c, opts...),
	}
}
