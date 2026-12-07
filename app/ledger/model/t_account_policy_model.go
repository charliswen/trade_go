package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TAccountPolicyModel = (*customTAccountPolicyModel)(nil)

type (
	// TAccountPolicyModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTAccountPolicyModel.
	TAccountPolicyModel interface {
		tAccountPolicyModel
		EvictCache(ctx context.Context, data *TAccountPolicy) error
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

// EvictCache 清理账户策略表主键及 account_id 唯一索引缓存。
func (m *customTAccountPolicyModel) EvictCache(ctx context.Context, data *TAccountPolicy) error {
	if data == nil {
		return nil
	}
	idKey := fmt.Sprintf("%s%v", cacheTAccountPolicyIdPrefix, data.Id)
	accKey := fmt.Sprintf("%s%v", cacheTAccountPolicyAccountIdPrefix, data.AccountId)
	return m.DelCacheCtx(ctx, idKey, accKey)
}
