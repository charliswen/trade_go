package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerCommissionRuleModel = (*customTLedgerCommissionRuleModel)(nil)

type (
	// TLedgerCommissionRuleModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerCommissionRuleModel.
	TLedgerCommissionRuleModel interface {
		tLedgerCommissionRuleModel
		EvictCache(ctx context.Context, data *TLedgerCommissionRule) error
	}

	customTLedgerCommissionRuleModel struct {
		*defaultTLedgerCommissionRuleModel
	}
)

// NewTLedgerCommissionRuleModel returns a model for the database table.
func NewTLedgerCommissionRuleModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerCommissionRuleModel {
	return &customTLedgerCommissionRuleModel{
		defaultTLedgerCommissionRuleModel: newTLedgerCommissionRuleModel(conn, c, opts...),
	}
}

// EvictCache 清理返佣费率规则主键及 rule_code 唯一索引缓存。
func (m *customTLedgerCommissionRuleModel) EvictCache(ctx context.Context, data *TLedgerCommissionRule) error {
	if data == nil {
		return nil
	}
	return m.DelCacheCtx(ctx,
		fmt.Sprintf("%s%v", cacheTLedgerCommissionRuleIdPrefix, data.Id),
		fmt.Sprintf("%s%v", cacheTLedgerCommissionRuleRuleCodePrefix, data.RuleCode),
	)
}
