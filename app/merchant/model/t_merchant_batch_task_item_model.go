package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TMerchantBatchTaskItemModel = (*customTMerchantBatchTaskItemModel)(nil)

type (
	// TMerchantBatchTaskItemModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTMerchantBatchTaskItemModel.
	TMerchantBatchTaskItemModel interface {
		tMerchantBatchTaskItemModel
	}

	customTMerchantBatchTaskItemModel struct {
		*defaultTMerchantBatchTaskItemModel
	}
)

// NewTMerchantBatchTaskItemModel returns a model for the database table.
func NewTMerchantBatchTaskItemModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TMerchantBatchTaskItemModel {
	return &customTMerchantBatchTaskItemModel{
		defaultTMerchantBatchTaskItemModel: newTMerchantBatchTaskItemModel(conn, c, opts...),
	}
}
