package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TChannelCircuitRuleModel = (*customTChannelCircuitRuleModel)(nil)

type (
	// TChannelCircuitRuleModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTChannelCircuitRuleModel.
	TChannelCircuitRuleModel interface {
		tChannelCircuitRuleModel
	}

	customTChannelCircuitRuleModel struct {
		*defaultTChannelCircuitRuleModel
	}
)

// NewTChannelCircuitRuleModel returns a model for the database table.
func NewTChannelCircuitRuleModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TChannelCircuitRuleModel {
	return &customTChannelCircuitRuleModel{
		defaultTChannelCircuitRuleModel: newTChannelCircuitRuleModel(conn, c, opts...),
	}
}
