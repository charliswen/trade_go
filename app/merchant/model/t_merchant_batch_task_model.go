package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TMerchantBatchTaskModel = (*customTMerchantBatchTaskModel)(nil)

type (
	// TMerchantBatchTaskModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTMerchantBatchTaskModel.
	TMerchantBatchTaskModel interface {
		tMerchantBatchTaskModel
	}

	customTMerchantBatchTaskModel struct {
		*defaultTMerchantBatchTaskModel
	}
)

// NewTMerchantBatchTaskModel returns a model for the database table.
func NewTMerchantBatchTaskModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TMerchantBatchTaskModel {
	return &customTMerchantBatchTaskModel{
		defaultTMerchantBatchTaskModel: newTMerchantBatchTaskModel(conn, c, opts...),
	}
}
