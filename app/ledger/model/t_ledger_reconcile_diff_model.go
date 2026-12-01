package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerReconcileDiffModel = (*customTLedgerReconcileDiffModel)(nil)

type (
	// TLedgerReconcileDiffModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerReconcileDiffModel.
	TLedgerReconcileDiffModel interface {
		tLedgerReconcileDiffModel
	}

	customTLedgerReconcileDiffModel struct {
		*defaultTLedgerReconcileDiffModel
	}
)

// NewTLedgerReconcileDiffModel returns a model for the database table.
func NewTLedgerReconcileDiffModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerReconcileDiffModel {
	return &customTLedgerReconcileDiffModel{
		defaultTLedgerReconcileDiffModel: newTLedgerReconcileDiffModel(conn, c, opts...),
	}
}
