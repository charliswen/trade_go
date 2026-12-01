package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TRiskNameListModel = (*customTRiskNameListModel)(nil)

type (
	// TRiskNameListModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTRiskNameListModel.
	TRiskNameListModel interface {
		tRiskNameListModel
	}

	customTRiskNameListModel struct {
		*defaultTRiskNameListModel
	}
)

// NewTRiskNameListModel returns a model for the database table.
func NewTRiskNameListModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TRiskNameListModel {
	return &customTRiskNameListModel{
		defaultTRiskNameListModel: newTRiskNameListModel(conn, c, opts...),
	}
}
