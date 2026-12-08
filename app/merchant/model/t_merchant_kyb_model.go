package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TMerchantKybModel = (*customTMerchantKybModel)(nil)

type (
	// TMerchantKybModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTMerchantKybModel.
	TMerchantKybModel interface {
		tMerchantKybModel
		EvictCache(ctx context.Context, id, merchantId int64) error
	}

	customTMerchantKybModel struct {
		*defaultTMerchantKybModel
	}
)

// NewTMerchantKybModel returns a model for the database table.
func NewTMerchantKybModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TMerchantKybModel {
	return &customTMerchantKybModel{
		defaultTMerchantKybModel: newTMerchantKybModel(conn, c, opts...),
	}
}

func (m *customTMerchantKybModel) EvictCache(ctx context.Context, id, merchantId int64) error {
	var keys []string
	if id > 0 {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTMerchantKybIdPrefix, id))
	}
	if merchantId > 0 {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTMerchantKybMerchantIdPrefix, merchantId))
	}
	if len(keys) == 0 {
		return nil
	}
	return m.DelCacheCtx(ctx, keys...)
}
