package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerReserveRecordModel = (*customTLedgerReserveRecordModel)(nil)

type (
	// TLedgerReserveRecordModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerReserveRecordModel.
	TLedgerReserveRecordModel interface {
		tLedgerReserveRecordModel
	}

	customTLedgerReserveRecordModel struct {
		*defaultTLedgerReserveRecordModel
	}
)

// NewTLedgerReserveRecordModel returns a model for the database table.
func NewTLedgerReserveRecordModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerReserveRecordModel {
	return &customTLedgerReserveRecordModel{
		defaultTLedgerReserveRecordModel: newTLedgerReserveRecordModel(conn, c, opts...),
	}
}
