package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerDepositOrderModel = (*customTLedgerDepositOrderModel)(nil)

type (
	// TLedgerDepositOrderModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerDepositOrderModel.
	TLedgerDepositOrderModel interface {
		tLedgerDepositOrderModel
	}

	customTLedgerDepositOrderModel struct {
		*defaultTLedgerDepositOrderModel
	}
)

// NewTLedgerDepositOrderModel returns a model for the database table.
func NewTLedgerDepositOrderModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerDepositOrderModel {
	return &customTLedgerDepositOrderModel{
		defaultTLedgerDepositOrderModel: newTLedgerDepositOrderModel(conn, c, opts...),
	}
}
