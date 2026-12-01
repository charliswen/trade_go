package model

import (
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TChannelErrorMappingModel = (*customTChannelErrorMappingModel)(nil)

type (
	// TChannelErrorMappingModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTChannelErrorMappingModel.
	TChannelErrorMappingModel interface {
		tChannelErrorMappingModel
	}

	customTChannelErrorMappingModel struct {
		*defaultTChannelErrorMappingModel
	}
)

// NewTChannelErrorMappingModel returns a model for the database table.
func NewTChannelErrorMappingModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TChannelErrorMappingModel {
	return &customTChannelErrorMappingModel{
		defaultTChannelErrorMappingModel: newTChannelErrorMappingModel(conn, c, opts...),
	}
}
