package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerReconcileBatchModel = (*customTLedgerReconcileBatchModel)(nil)

type (
	// TLedgerReconcileBatchModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerReconcileBatchModel.
	TLedgerReconcileBatchModel interface {
		tLedgerReconcileBatchModel
	}

	customTLedgerReconcileBatchModel struct {
		*defaultTLedgerReconcileBatchModel
	}
)

// NewTLedgerReconcileBatchModel returns a model for the database table.
func NewTLedgerReconcileBatchModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerReconcileBatchModel {
	return &customTLedgerReconcileBatchModel{
		defaultTLedgerReconcileBatchModel: newTLedgerReconcileBatchModel(conn, c, opts...),
	}
}
