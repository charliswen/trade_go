package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TChannelConfigTemplateModel = (*customTChannelConfigTemplateModel)(nil)

type (
	// TChannelConfigTemplateModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTChannelConfigTemplateModel.
	TChannelConfigTemplateModel interface {
		tChannelConfigTemplateModel
	}

	customTChannelConfigTemplateModel struct {
		*defaultTChannelConfigTemplateModel
	}
)

// NewTChannelConfigTemplateModel returns a model for the database table.
func NewTChannelConfigTemplateModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TChannelConfigTemplateModel {
	return &customTChannelConfigTemplateModel{
		defaultTChannelConfigTemplateModel: newTChannelConfigTemplateModel(conn, c, opts...),
	}
}
