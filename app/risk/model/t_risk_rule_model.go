package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TRiskRuleModel = (*customTRiskRuleModel)(nil)

type (
	// TRiskRuleModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTRiskRuleModel.
	TRiskRuleModel interface {
		tRiskRuleModel
	}

	customTRiskRuleModel struct {
		*defaultTRiskRuleModel
	}
)

// NewTRiskRuleModel returns a model for the database table.
func NewTRiskRuleModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TRiskRuleModel {
	return &customTRiskRuleModel{
		defaultTRiskRuleModel: newTRiskRuleModel(conn, c, opts...),
	}
}
