package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TRiskAlertEventModel = (*customTRiskAlertEventModel)(nil)

type (
	// TRiskAlertEventModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTRiskAlertEventModel.
	TRiskAlertEventModel interface {
		tRiskAlertEventModel
	}

	customTRiskAlertEventModel struct {
		*defaultTRiskAlertEventModel
	}
)

// NewTRiskAlertEventModel returns a model for the database table.
func NewTRiskAlertEventModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TRiskAlertEventModel {
	return &customTRiskAlertEventModel{
		defaultTRiskAlertEventModel: newTRiskAlertEventModel(conn, c, opts...),
	}
}
