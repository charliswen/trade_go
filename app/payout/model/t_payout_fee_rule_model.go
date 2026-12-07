package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayoutFeeRuleModel = (*customTPayoutFeeRuleModel)(nil)

type (
	// TPayoutFeeRuleModel 封装 t_payout_fee_rule 数据访问与缓存失效扩展方法。
	TPayoutFeeRuleModel interface {
		tPayoutFeeRuleModel
		// EvictCache 在代付收费规则新增或修订后清理主键与 rule_code 二级索引缓存。
		EvictCache(ctx context.Context, id int64, ruleCode string) error
	}

	customTPayoutFeeRuleModel struct {
		*defaultTPayoutFeeRuleModel
	}
)

// NewTPayoutFeeRuleModel 创建带缓存失效能力的 t_payout_fee_rule 数据访问实例。
func NewTPayoutFeeRuleModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayoutFeeRuleModel {
	return &customTPayoutFeeRuleModel{
		defaultTPayoutFeeRuleModel: newTPayoutFeeRuleModel(conn, c, opts...),
	}
}

// EvictCache 清理指定代付收费规则 ID 与 rule_code 对应的 Redis 行缓存。
func (m *customTPayoutFeeRuleModel) EvictCache(ctx context.Context, id int64, ruleCode string) error {
	keys := make([]string, 0, 2)
	if id > 0 {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTPayoutFeeRuleIdPrefix, id))
	}
	if ruleCode != "" {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTPayoutFeeRuleRuleCodePrefix, ruleCode))
	}
	if len(keys) == 0 {
		return nil
	}
	return m.DelCacheCtx(ctx, keys...)
}
