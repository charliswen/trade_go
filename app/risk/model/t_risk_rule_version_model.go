package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TRiskRuleVersionModel = (*customTRiskRuleVersionModel)(nil)

type (
	// TRiskRuleVersionModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTRiskRuleVersionModel.
	TRiskRuleVersionModel interface {
		tRiskRuleVersionModel
	}

	customTRiskRuleVersionModel struct {
		*defaultTRiskRuleVersionModel
	}
)

// NewTRiskRuleVersionModel returns a model for the database table.
func NewTRiskRuleVersionModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TRiskRuleVersionModel {
	return &customTRiskRuleVersionModel{
		defaultTRiskRuleVersionModel: newTRiskRuleVersionModel(conn, c, opts...),
	}
}
