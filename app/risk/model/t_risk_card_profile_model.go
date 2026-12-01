package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TRiskCardProfileModel = (*customTRiskCardProfileModel)(nil)

type (
	// TRiskCardProfileModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTRiskCardProfileModel.
	TRiskCardProfileModel interface {
		tRiskCardProfileModel
	}

	customTRiskCardProfileModel struct {
		*defaultTRiskCardProfileModel
	}
)

// NewTRiskCardProfileModel returns a model for the database table.
func NewTRiskCardProfileModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TRiskCardProfileModel {
	return &customTRiskCardProfileModel{
		defaultTRiskCardProfileModel: newTRiskCardProfileModel(conn, c, opts...),
	}
}
