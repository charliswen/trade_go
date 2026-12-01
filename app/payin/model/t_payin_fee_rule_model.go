package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayinFeeRuleModel = (*customTPayinFeeRuleModel)(nil)

type (
	// TPayinFeeRuleModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayinFeeRuleModel.
	TPayinFeeRuleModel interface {
		tPayinFeeRuleModel
	}

	customTPayinFeeRuleModel struct {
		*defaultTPayinFeeRuleModel
	}
)

// NewTPayinFeeRuleModel returns a model for the database table.
func NewTPayinFeeRuleModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayinFeeRuleModel {
	return &customTPayinFeeRuleModel{
		defaultTPayinFeeRuleModel: newTPayinFeeRuleModel(conn, c, opts...),
	}
}
