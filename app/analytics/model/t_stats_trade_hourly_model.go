package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TStatsTradeHourlyModel = (*customTStatsTradeHourlyModel)(nil)

type (
	// TStatsTradeHourlyModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTStatsTradeHourlyModel.
	TStatsTradeHourlyModel interface {
		tStatsTradeHourlyModel
	}

	customTStatsTradeHourlyModel struct {
		*defaultTStatsTradeHourlyModel
	}
)

// NewTStatsTradeHourlyModel returns a model for the database table.
func NewTStatsTradeHourlyModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TStatsTradeHourlyModel {
	return &customTStatsTradeHourlyModel{
		defaultTStatsTradeHourlyModel: newTStatsTradeHourlyModel(conn, c, opts...),
	}
}
