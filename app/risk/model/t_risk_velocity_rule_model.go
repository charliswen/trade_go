package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TRiskVelocityRuleModel = (*customTRiskVelocityRuleModel)(nil)

type (
	// TRiskVelocityRuleModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTRiskVelocityRuleModel.
	TRiskVelocityRuleModel interface {
		tRiskVelocityRuleModel
	}

	customTRiskVelocityRuleModel struct {
		*defaultTRiskVelocityRuleModel
	}
)

// NewTRiskVelocityRuleModel returns a model for the database table.
func NewTRiskVelocityRuleModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TRiskVelocityRuleModel {
	return &customTRiskVelocityRuleModel{
		defaultTRiskVelocityRuleModel: newTRiskVelocityRuleModel(conn, c, opts...),
	}
}
