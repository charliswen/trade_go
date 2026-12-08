package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TLedgerCommissionPlanModel = (*customTLedgerCommissionPlanModel)(nil)

type (
	// TLedgerCommissionPlanModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTLedgerCommissionPlanModel.
	TLedgerCommissionPlanModel interface {
		tLedgerCommissionPlanModel
		EvictCache(ctx context.Context, data *TLedgerCommissionPlan) error
	}

	customTLedgerCommissionPlanModel struct {
		*defaultTLedgerCommissionPlanModel
	}
)

// NewTLedgerCommissionPlanModel returns a model for the database table.
func NewTLedgerCommissionPlanModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TLedgerCommissionPlanModel {
	return &customTLedgerCommissionPlanModel{
		defaultTLedgerCommissionPlanModel: newTLedgerCommissionPlanModel(conn, c, opts...),
	}
}

// EvictCache 清理返佣结算方案主键、plan_code 与受益人币种唯一索引缓存。
func (m *customTLedgerCommissionPlanModel) EvictCache(ctx context.Context, data *TLedgerCommissionPlan) error {
	if data == nil {
		return nil
	}
	return m.DelCacheCtx(ctx,
		fmt.Sprintf("%s%v", cacheTLedgerCommissionPlanIdPrefix, data.Id),
		fmt.Sprintf("%s%v", cacheTLedgerCommissionPlanPlanCodePrefix, data.PlanCode),
		fmt.Sprintf("%s%v:%v:%v", cacheTLedgerCommissionPlanBeneficiaryTypeBeneficiaryIdCurrencyPrefix, data.BeneficiaryType, data.BeneficiaryId, data.Currency),
	)
}
