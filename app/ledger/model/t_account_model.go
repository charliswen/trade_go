package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TAccountModel = (*customTAccountModel)(nil)

type (
	// TAccountModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTAccountModel.
	TAccountModel interface {
		tAccountModel
		EvictCache(ctx context.Context, data *TAccount) error
	}

	customTAccountModel struct {
		*defaultTAccountModel
	}
)

// NewTAccountModel returns a model for the database table.
func NewTAccountModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TAccountModel {
	return &customTAccountModel{
		defaultTAccountModel: newTAccountModel(conn, c, opts...),
	}
}

// EvictCache 清理资金账户全部唯一索引关联的 Redis 行缓存。
func (m *customTAccountModel) EvictCache(ctx context.Context, data *TAccount) error {
	if data == nil {
		return nil
	}
	idKey := fmt.Sprintf("%s%v", cacheTAccountIdPrefix, data.Id)
	noKey := fmt.Sprintf("%s%v", cacheTAccountAccountNoPrefix, data.AccountNo)
	ownerKey := fmt.Sprintf("%s%v:%v:%v:%v", cacheTAccountOwnerTypeOwnerIdAccountSubTypeCurrencyPrefix, data.OwnerType, data.OwnerId, data.AccountSubType, data.Currency)
	return m.DelCacheCtx(ctx, idKey, noKey, ownerKey)
}
