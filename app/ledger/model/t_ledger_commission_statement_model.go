package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerCommissionStatementModel = (*customTLedgerCommissionStatementModel)(nil)

type (
	// TLedgerCommissionStatementModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerCommissionStatementModel.
	TLedgerCommissionStatementModel interface {
		tLedgerCommissionStatementModel
	}

	customTLedgerCommissionStatementModel struct {
		*defaultTLedgerCommissionStatementModel
	}
)

// NewTLedgerCommissionStatementModel returns a model for the database table.
func NewTLedgerCommissionStatementModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerCommissionStatementModel {
	return &customTLedgerCommissionStatementModel{
		defaultTLedgerCommissionStatementModel: newTLedgerCommissionStatementModel(conn, c, opts...),
	}
}
