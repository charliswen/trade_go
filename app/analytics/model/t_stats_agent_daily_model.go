package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TStatsAgentDailyModel = (*customTStatsAgentDailyModel)(nil)

type (
	// TStatsAgentDailyModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTStatsAgentDailyModel.
	TStatsAgentDailyModel interface {
		tStatsAgentDailyModel
	}

	customTStatsAgentDailyModel struct {
		*defaultTStatsAgentDailyModel
	}
)

// NewTStatsAgentDailyModel returns a model for the database table.
func NewTStatsAgentDailyModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TStatsAgentDailyModel {
	return &customTStatsAgentDailyModel{
		defaultTStatsAgentDailyModel: newTStatsAgentDailyModel(conn, c, opts...),
	}
}
