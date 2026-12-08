package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TMerchantBatchTaskModel = (*customTMerchantBatchTaskModel)(nil)

type (
	// TMerchantBatchTaskModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTMerchantBatchTaskModel.
	TMerchantBatchTaskModel interface {
		tMerchantBatchTaskModel
		EvictCache(ctx context.Context, id int64, batchNo string) error
	}

	customTMerchantBatchTaskModel struct {
		*defaultTMerchantBatchTaskModel
	}
)

// NewTMerchantBatchTaskModel returns a model for the database table.
func NewTMerchantBatchTaskModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TMerchantBatchTaskModel {
	return &customTMerchantBatchTaskModel{
		defaultTMerchantBatchTaskModel: newTMerchantBatchTaskModel(conn, c, opts...),
	}
}

func (m *customTMerchantBatchTaskModel) EvictCache(ctx context.Context, id int64, batchNo string) error {
	var keys []string
	if id > 0 {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTMerchantBatchTaskIdPrefix, id))
	}
	if batchNo != "" {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTMerchantBatchTaskBatchNoPrefix, batchNo))
	}
	if len(keys) == 0 {
		return nil
	}
	return m.DelCacheCtx(ctx, keys...)
}
