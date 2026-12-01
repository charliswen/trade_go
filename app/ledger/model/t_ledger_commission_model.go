package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerCommissionModel = (*customTLedgerCommissionModel)(nil)

type (
	// TLedgerCommissionModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerCommissionModel.
	TLedgerCommissionModel interface {
		tLedgerCommissionModel
	}

	customTLedgerCommissionModel struct {
		*defaultTLedgerCommissionModel
	}
)

// NewTLedgerCommissionModel returns a model for the database table.
func NewTLedgerCommissionModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerCommissionModel {
	return &customTLedgerCommissionModel{
		defaultTLedgerCommissionModel: newTLedgerCommissionModel(conn, c, opts...),
	}
}
