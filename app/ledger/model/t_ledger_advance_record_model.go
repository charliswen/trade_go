package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerAdvanceRecordModel = (*customTLedgerAdvanceRecordModel)(nil)

type (
	// TLedgerAdvanceRecordModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerAdvanceRecordModel.
	TLedgerAdvanceRecordModel interface {
		tLedgerAdvanceRecordModel
	}

	customTLedgerAdvanceRecordModel struct {
		*defaultTLedgerAdvanceRecordModel
	}
)

// NewTLedgerAdvanceRecordModel returns a model for the database table.
func NewTLedgerAdvanceRecordModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerAdvanceRecordModel {
	return &customTLedgerAdvanceRecordModel{
		defaultTLedgerAdvanceRecordModel: newTLedgerAdvanceRecordModel(conn, c, opts...),
	}
}
