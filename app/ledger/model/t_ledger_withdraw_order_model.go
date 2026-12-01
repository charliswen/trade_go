package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerWithdrawOrderModel = (*customTLedgerWithdrawOrderModel)(nil)

type (
	// TLedgerWithdrawOrderModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerWithdrawOrderModel.
	TLedgerWithdrawOrderModel interface {
		tLedgerWithdrawOrderModel
	}

	customTLedgerWithdrawOrderModel struct {
		*defaultTLedgerWithdrawOrderModel
	}
)

// NewTLedgerWithdrawOrderModel returns a model for the database table.
func NewTLedgerWithdrawOrderModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerWithdrawOrderModel {
	return &customTLedgerWithdrawOrderModel{
		defaultTLedgerWithdrawOrderModel: newTLedgerWithdrawOrderModel(conn, c, opts...),
	}
}
