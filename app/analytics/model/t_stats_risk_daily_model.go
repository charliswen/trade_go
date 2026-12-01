package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TStatsRiskDailyModel = (*customTStatsRiskDailyModel)(nil)

type (
	// TStatsRiskDailyModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTStatsRiskDailyModel.
	TStatsRiskDailyModel interface {
		tStatsRiskDailyModel
	}

	customTStatsRiskDailyModel struct {
		*defaultTStatsRiskDailyModel
	}
)

// NewTStatsRiskDailyModel returns a model for the database table.
func NewTStatsRiskDailyModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TStatsRiskDailyModel {
	return &customTStatsRiskDailyModel{
		defaultTStatsRiskDailyModel: newTStatsRiskDailyModel(conn, c, opts...),
	}
}
