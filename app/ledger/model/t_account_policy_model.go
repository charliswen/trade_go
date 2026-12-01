package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TAccountPolicyModel = (*customTAccountPolicyModel)(nil)

type (
	// TAccountPolicyModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTAccountPolicyModel.
	TAccountPolicyModel interface {
		tAccountPolicyModel
	}

	customTAccountPolicyModel struct {
		*defaultTAccountPolicyModel
	}
)

// NewTAccountPolicyModel returns a model for the database table.
func NewTAccountPolicyModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TAccountPolicyModel {
	return &customTAccountPolicyModel{
		defaultTAccountPolicyModel: newTAccountPolicyModel(conn, c, opts...),
	}
}
