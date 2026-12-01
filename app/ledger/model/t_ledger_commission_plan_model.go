package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerCommissionPlanModel = (*customTLedgerCommissionPlanModel)(nil)

type (
	// TLedgerCommissionPlanModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerCommissionPlanModel.
	TLedgerCommissionPlanModel interface {
		tLedgerCommissionPlanModel
	}

	customTLedgerCommissionPlanModel struct {
		*defaultTLedgerCommissionPlanModel
	}
)

// NewTLedgerCommissionPlanModel returns a model for the database table.
func NewTLedgerCommissionPlanModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerCommissionPlanModel {
	return &customTLedgerCommissionPlanModel{
		defaultTLedgerCommissionPlanModel: newTLedgerCommissionPlanModel(conn, c, opts...),
	}
}
