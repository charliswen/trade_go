package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayoutFeeRuleModel = (*customTPayoutFeeRuleModel)(nil)

type (
	// TPayoutFeeRuleModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTPayoutFeeRuleModel.
	TPayoutFeeRuleModel interface {
		tPayoutFeeRuleModel
	}

	customTPayoutFeeRuleModel struct {
		*defaultTPayoutFeeRuleModel
	}
)

// NewTPayoutFeeRuleModel returns a model for the database table.
func NewTPayoutFeeRuleModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayoutFeeRuleModel {
	return &customTPayoutFeeRuleModel{
		defaultTPayoutFeeRuleModel: newTPayoutFeeRuleModel(conn, c, opts...),
	}
}
