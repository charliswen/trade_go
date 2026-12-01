package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TRouteRuleModel = (*customTRouteRuleModel)(nil)

type (
	// TRouteRuleModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTRouteRuleModel.
	TRouteRuleModel interface {
		tRouteRuleModel
	}

	customTRouteRuleModel struct {
		*defaultTRouteRuleModel
	}
)

// NewTRouteRuleModel returns a model for the database table.
func NewTRouteRuleModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TRouteRuleModel {
	return &customTRouteRuleModel{
		defaultTRouteRuleModel: newTRouteRuleModel(conn, c, opts...),
	}
}
