package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TStatsDisputeMonthlyModel = (*customTStatsDisputeMonthlyModel)(nil)

type (
	// TStatsDisputeMonthlyModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTStatsDisputeMonthlyModel.
	TStatsDisputeMonthlyModel interface {
		tStatsDisputeMonthlyModel
	}

	customTStatsDisputeMonthlyModel struct {
		*defaultTStatsDisputeMonthlyModel
	}
)

// NewTStatsDisputeMonthlyModel returns a model for the database table.
func NewTStatsDisputeMonthlyModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TStatsDisputeMonthlyModel {
	return &customTStatsDisputeMonthlyModel{
		defaultTStatsDisputeMonthlyModel: newTStatsDisputeMonthlyModel(conn, c, opts...),
	}
}
