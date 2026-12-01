package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayinCaseTimelineModel = (*customTPayinCaseTimelineModel)(nil)

type (
	// TPayinCaseTimelineModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayinCaseTimelineModel.
	TPayinCaseTimelineModel interface {
		tPayinCaseTimelineModel
	}

	customTPayinCaseTimelineModel struct {
		*defaultTPayinCaseTimelineModel
	}
)

// NewTPayinCaseTimelineModel returns a model for the database table.
func NewTPayinCaseTimelineModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayinCaseTimelineModel {
	return &customTPayinCaseTimelineModel{
		defaultTPayinCaseTimelineModel: newTPayinCaseTimelineModel(conn, c, opts...),
	}
}
