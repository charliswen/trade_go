package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TChannelCostRuleModel = (*customTChannelCostRuleModel)(nil)

type (
	// TChannelCostRuleModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTChannelCostRuleModel.
	TChannelCostRuleModel interface {
		tChannelCostRuleModel
	}

	customTChannelCostRuleModel struct {
		*defaultTChannelCostRuleModel
	}
)

// NewTChannelCostRuleModel returns a model for the database table.
func NewTChannelCostRuleModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TChannelCostRuleModel {
	return &customTChannelCostRuleModel{
		defaultTChannelCostRuleModel: newTChannelCostRuleModel(conn, c, opts...),
	}
}
