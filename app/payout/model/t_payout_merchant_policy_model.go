package model

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayoutMerchantPolicyModel = (*customTPayoutMerchantPolicyModel)(nil)

type (
	// TPayoutMerchantPolicyModel 封装 t_payout_merchant_policy 数据访问与缓存失效扩展方法。
	TPayoutMerchantPolicyModel interface {
		tPayoutMerchantPolicyModel
		// EvictCache 在代付风控策略变更后清理主键与 (merchant_id, app_id, currency) 索引缓存。
		EvictCache(ctx context.Context, id, merchantID, appID int64, currency string) error
		// GetAllowEmptyMemberID 查询该代付策略是否允许老商户不传 member_id（默认 false）。
		GetAllowEmptyMemberID(ctx context.Context, policyID int64) (bool, error)
		// SetAllowEmptyMemberID 更新代付策略的 allow_empty_member_id 开关。
		SetAllowEmptyMemberID(ctx context.Context, policyID int64, allow bool) error
		// GetAllowEmptyMemberIDMap 批量查询一组策略 ID 对应的 allow_empty_member_id 开关值。
		GetAllowEmptyMemberIDMap(ctx context.Context, policyIDs []int64) (map[int64]bool, error)
	}

	customTPayoutMerchantPolicyModel struct {
		*defaultTPayoutMerchantPolicyModel
	}

	policyAllowEmptyRow struct {
		Id                 int64 `db:"id"`
		AllowEmptyMemberId int64 `db:"allow_empty_member_id"`
	}
)

// NewTPayoutMerchantPolicyModel 创建带缓存失效能力的 t_payout_merchant_policy 数据访问实例。
func NewTPayoutMerchantPolicyModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayoutMerchantPolicyModel {
	return &customTPayoutMerchantPolicyModel{
		defaultTPayoutMerchantPolicyModel: newTPayoutMerchantPolicyModel(conn, c, opts...),
	}
}

// EvictCache 清理指定代付风控策略 ID 与 (merchant_id, app_id, currency) 对应的 Redis 行缓存。
func (m *customTPayoutMerchantPolicyModel) EvictCache(ctx context.Context, id, merchantID, appID int64, currency string) error {
	keys := make([]string, 0, 2)
	if id > 0 {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTPayoutMerchantPolicyIdPrefix, id))
	}
	if merchantID > 0 {
		keys = append(keys, fmt.Sprintf("%s%v:%v:%v", cacheTPayoutMerchantPolicyMerchantIdAppIdCurrencyPrefix, merchantID, appID, currency))
	}
	if len(keys) == 0 {
		return nil
	}
	return m.DelCacheCtx(ctx, keys...)
}

// GetAllowEmptyMemberID 查询指定代付策略是否开启「允许不传用户编号（老商户兼容）」开关。
func (m *customTPayoutMerchantPolicyModel) GetAllowEmptyMemberID(ctx context.Context, policyID int64) (bool, error) {
	if policyID <= 0 {
		return false, nil
	}
	var val int64
	query := fmt.Sprintf("SELECT `allow_empty_member_id` FROM %s WHERE `id` = ? LIMIT 1", m.table)
	err := m.QueryRowNoCacheCtx(ctx, &val, query, policyID)
	if err != nil {
		if err == sql.ErrNoRows {
			return false, nil
		}
		return false, err
	}
	return val == 1, nil
}

// SetAllowEmptyMemberID 设置指定代付策略的 allow_empty_member_id 开关。
func (m *customTPayoutMerchantPolicyModel) SetAllowEmptyMemberID(ctx context.Context, policyID int64, allow bool) error {
	if policyID <= 0 {
		return nil
	}
	var val int64
	if allow {
		val = 1
	}
	query := fmt.Sprintf("UPDATE %s SET `allow_empty_member_id` = ? WHERE `id` = ?", m.table)
	_, err := m.ExecNoCacheCtx(ctx, query, val, policyID)
	return err
}

// GetAllowEmptyMemberIDMap 批量加载策略 ID 到 allow_empty_member_id 的映射。
func (m *customTPayoutMerchantPolicyModel) GetAllowEmptyMemberIDMap(ctx context.Context, policyIDs []int64) (map[int64]bool, error) {
	out := make(map[int64]bool, len(policyIDs))
	if len(policyIDs) == 0 {
		return out, nil
	}
	holders := make([]string, len(policyIDs))
	args := make([]any, len(policyIDs))
	for i, id := range policyIDs {
		holders[i] = "?"
		args[i] = id
	}
	query := fmt.Sprintf("SELECT `id`, `allow_empty_member_id` FROM %s WHERE `id` IN (%s)", m.table, strings.Join(holders, ","))
	var rows []policyAllowEmptyRow
	if err := m.QueryRowsNoCacheCtx(ctx, &rows, query, args...); err != nil {
		return out, err
	}
	for _, r := range rows {
		out[r.Id] = r.AllowEmptyMemberId == 1
	}
	return out, nil
}
