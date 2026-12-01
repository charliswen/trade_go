package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TRiskAlertRuleModel = (*customTRiskAlertRuleModel)(nil)

type (
	// TRiskAlertRuleModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTRiskAlertRuleModel.
	TRiskAlertRuleModel interface {
		tRiskAlertRuleModel
	}

	customTRiskAlertRuleModel struct {
		*defaultTRiskAlertRuleModel
	}
)

// NewTRiskAlertRuleModel returns a model for the database table.
func NewTRiskAlertRuleModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TRiskAlertRuleModel {
	return &customTRiskAlertRuleModel{
		defaultTRiskAlertRuleModel: newTRiskAlertRuleModel(conn, c, opts...),
	}
}
