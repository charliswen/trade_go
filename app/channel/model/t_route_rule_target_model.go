package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TRouteRuleTargetModel = (*customTRouteRuleTargetModel)(nil)

type (
	// TRouteRuleTargetModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTRouteRuleTargetModel.
	TRouteRuleTargetModel interface {
		tRouteRuleTargetModel
	}

	customTRouteRuleTargetModel struct {
		*defaultTRouteRuleTargetModel
	}
)

// NewTRouteRuleTargetModel returns a model for the database table.
func NewTRouteRuleTargetModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TRouteRuleTargetModel {
	return &customTRouteRuleTargetModel{
		defaultTRouteRuleTargetModel: newTRouteRuleTargetModel(conn, c, opts...),
	}
}
