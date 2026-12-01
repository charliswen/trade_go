package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayoutBatchModel = (*customTPayoutBatchModel)(nil)

type (
	// TPayoutBatchModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayoutBatchModel.
	TPayoutBatchModel interface {
		tPayoutBatchModel
	}

	customTPayoutBatchModel struct {
		*defaultTPayoutBatchModel
	}
)

// NewTPayoutBatchModel returns a model for the database table.
func NewTPayoutBatchModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayoutBatchModel {
	return &customTPayoutBatchModel{
		defaultTPayoutBatchModel: newTPayoutBatchModel(conn, c, opts...),
	}
}
