package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TStatsTradeDailyModel = (*customTStatsTradeDailyModel)(nil)

type (
	// TStatsTradeDailyModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTStatsTradeDailyModel.
	TStatsTradeDailyModel interface {
		tStatsTradeDailyModel
	}

	customTStatsTradeDailyModel struct {
		*defaultTStatsTradeDailyModel
	}
)

// NewTStatsTradeDailyModel returns a model for the database table.
func NewTStatsTradeDailyModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TStatsTradeDailyModel {
	return &customTStatsTradeDailyModel{
		defaultTStatsTradeDailyModel: newTStatsTradeDailyModel(conn, c, opts...),
	}
}
