package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TMerchantChannelPolicyModel = (*customTMerchantChannelPolicyModel)(nil)

type (
	// TMerchantChannelPolicyModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTMerchantChannelPolicyModel.
	TMerchantChannelPolicyModel interface {
		tMerchantChannelPolicyModel
	}

	customTMerchantChannelPolicyModel struct {
		*defaultTMerchantChannelPolicyModel
	}
)

// NewTMerchantChannelPolicyModel returns a model for the database table.
func NewTMerchantChannelPolicyModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TMerchantChannelPolicyModel {
	return &customTMerchantChannelPolicyModel{
		defaultTMerchantChannelPolicyModel: newTMerchantChannelPolicyModel(conn, c, opts...),
	}
}
