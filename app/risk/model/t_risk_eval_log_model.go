package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TRiskEvalLogModel = (*customTRiskEvalLogModel)(nil)

type (
	// TRiskEvalLogModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTRiskEvalLogModel.
	TRiskEvalLogModel interface {
		tRiskEvalLogModel
	}

	customTRiskEvalLogModel struct {
		*defaultTRiskEvalLogModel
	}
)

// NewTRiskEvalLogModel returns a model for the database table.
func NewTRiskEvalLogModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TRiskEvalLogModel {
	return &customTRiskEvalLogModel{
		defaultTRiskEvalLogModel: newTRiskEvalLogModel(conn, c, opts...),
	}
}
