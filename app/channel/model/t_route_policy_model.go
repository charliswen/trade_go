package model

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/stores/builder"
	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlc"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"github.com/zeromicro/go-zero/core/stringx"
)

var (
	tRoutePolicyFieldNames          = builder.RawFieldNames(&TRoutePolicy{})
	tRoutePolicyRows                = strings.Join(tRoutePolicyFieldNames, ",")
	tRoutePolicyRowsExpectAutoSet   = strings.Join(stringx.Remove(tRoutePolicyFieldNames, "`id`", "`create_at`", "`create_time`", "`created_at`", "`update_at`", "`update_time`", "`updated_at`"), ",")
	tRoutePolicyRowsWithPlaceHolder = strings.Join(stringx.Remove(tRoutePolicyFieldNames, "`id`", "`create_at`", "`create_time`", "`created_at`", "`update_at`", "`update_time`", "`updated_at`"), "=?,") + "=?"

	cacheTRoutePolicyIdPrefix         = "cache:tRoutePolicy:id:"
	cacheTRoutePolicyPolicyCodePrefix = "cache:tRoutePolicy:policyCode:"
)

// TRoutePolicyModel 提供 t_route_policy 策略模板主表的缓存读写接口。
type TRoutePolicyModel interface {
	Insert(ctx context.Context, data *TRoutePolicy) (sql.Result, error)
	FindOne(ctx context.Context, id int64) (*TRoutePolicy, error)
	FindOneByPolicyCode(ctx context.Context, policyCode string) (*TRoutePolicy, error)
	Update(ctx context.Context, data *TRoutePolicy) error
	Delete(ctx context.Context, id int64) error
}

// TRoutePolicy 对应 t_route_policy 智能路由策略模板主表。
type TRoutePolicy struct {
	Id                 int64     `db:"id"`                   // 策略模板ID
	PolicyCode         string    `db:"policy_code"`          // 策略模板唯一编码
	PolicyName         string    `db:"policy_name"`          // 策略模板名称
	BizType            int64     `db:"biz_type"`             // 业务方向(1:代收Payin; 2:代付Payout)
	Currency           string    `db:"currency"`             // 所属币种(ISO 4217)
	IsDefault          int64     `db:"is_default"`           // 是否为当前业务方向+币种的默认兜底模板(0:否; 1:是)
	CheckProductScope  int64     `db:"check_product_scope"`  // 校验通道∩适配器∩支付方式三方能力交集(0:否; 1:是)
	SkipOpenCb         int64     `db:"skip_open_cb"`         // 跳过熔断OPEN通道(0:否; 1:是)
	SkipLimitExceeded  int64     `db:"skip_limit_exceeded"`  // 校验金额区间与日限额(0:否; 1:是)
	SkipOffHours       int64     `db:"skip_off_hours"`       // 校验营业时间与维护窗口(0:否; 1:是)
	SkipLowBalance     int64     `db:"skip_low_balance"`     // 校验余额与水位轮循(代收水位/代付实时余额)(0:否; 1:是)
	PreferDrainPayout  int64     `db:"prefer_drain_payout"`  // 代付高水位优先消水调度(0:否; 1:是)
	AutoFailover       int64     `db:"auto_failover"`        // 下单失败是否自动级联切换备通道(0:否; 1:是)
	MaxFailoverRetries int64     `db:"max_failover_retries"` // 最多自动切备次数
	Status             int64     `db:"status"`               // 状态(1:启用; 2:停用)
	Description        string    `db:"description"`          // 模板说明
	CreatedAt          time.Time `db:"created_at"`           // 创建时间(UTC)
	UpdatedAt          time.Time `db:"updated_at"`           // 更新时间(UTC)
}

type defaultTRoutePolicyModel struct {
	sqlc.CachedConn
	table string
}

// NewTRoutePolicyModel 创建带 Redis 缓存的策略模板模型实例。
func NewTRoutePolicyModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TRoutePolicyModel {
	return &defaultTRoutePolicyModel{
		CachedConn: sqlc.NewConn(conn, c, opts...),
		table:      "`t_route_policy`",
	}
}

func (m *defaultTRoutePolicyModel) Insert(ctx context.Context, data *TRoutePolicy) (sql.Result, error) {
	idKey := fmt.Sprintf("%s%v", cacheTRoutePolicyIdPrefix, data.Id)
	codeKey := fmt.Sprintf("%s%v", cacheTRoutePolicyPolicyCodePrefix, data.PolicyCode)
	return m.ExecCtx(ctx, func(ctx context.Context, conn sqlx.SqlConn) (sql.Result, error) {
		query := fmt.Sprintf("insert into %s (%s) values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)", m.table, tRoutePolicyRowsExpectAutoSet)
		return conn.ExecCtx(ctx, query, data.PolicyCode, data.PolicyName, data.BizType, data.Currency, data.IsDefault, data.CheckProductScope, data.SkipOpenCb, data.SkipLimitExceeded, data.SkipOffHours, data.SkipLowBalance, data.PreferDrainPayout, data.AutoFailover, data.MaxFailoverRetries, data.Status, data.Description)
	}, idKey, codeKey)
}

func (m *defaultTRoutePolicyModel) FindOne(ctx context.Context, id int64) (*TRoutePolicy, error) {
	idKey := fmt.Sprintf("%s%v", cacheTRoutePolicyIdPrefix, id)
	var resp TRoutePolicy
	err := m.QueryRowCtx(ctx, &resp, idKey, func(ctx context.Context, conn sqlx.SqlConn, v any) error {
		query := fmt.Sprintf("select %s from %s where `id` = ? limit 1", tRoutePolicyRows, m.table)
		return conn.QueryRowCtx(ctx, v, query, id)
	})
	switch err {
	case nil:
		return &resp, nil
	case sqlc.ErrNotFound:
		return nil, ErrNotFound
	default:
		return nil, err
	}
}

func (m *defaultTRoutePolicyModel) FindOneByPolicyCode(ctx context.Context, policyCode string) (*TRoutePolicy, error) {
	codeKey := fmt.Sprintf("%s%v", cacheTRoutePolicyPolicyCodePrefix, policyCode)
	var resp TRoutePolicy
	err := m.QueryRowIndexCtx(ctx, &resp, codeKey, m.formatPrimary, func(ctx context.Context, conn sqlx.SqlConn, v any) (any, error) {
		query := fmt.Sprintf("select %s from %s where `policy_code` = ? limit 1", tRoutePolicyRows, m.table)
		if err := conn.QueryRowCtx(ctx, &resp, query, policyCode); err != nil {
			return nil, err
		}
		return resp.Id, nil
	}, m.queryPrimary)
	switch err {
	case nil:
		return &resp, nil
	case sqlc.ErrNotFound:
		return nil, ErrNotFound
	default:
		return nil, err
	}
}

func (m *defaultTRoutePolicyModel) Update(ctx context.Context, newData *TRoutePolicy) error {
	data, err := m.FindOne(ctx, newData.Id)
	if err != nil {
		return err
	}
	idKey := fmt.Sprintf("%s%v", cacheTRoutePolicyIdPrefix, data.Id)
	codeKey := fmt.Sprintf("%s%v", cacheTRoutePolicyPolicyCodePrefix, data.PolicyCode)
	_, err = m.ExecCtx(ctx, func(ctx context.Context, conn sqlx.SqlConn) (sql.Result, error) {
		query := fmt.Sprintf("update %s set %s where `id` = ?", m.table, tRoutePolicyRowsWithPlaceHolder)
		return conn.ExecCtx(ctx, query, newData.PolicyCode, newData.PolicyName, newData.BizType, newData.Currency, newData.IsDefault, newData.CheckProductScope, newData.SkipOpenCb, newData.SkipLimitExceeded, newData.SkipOffHours, newData.SkipLowBalance, newData.PreferDrainPayout, newData.AutoFailover, newData.MaxFailoverRetries, newData.Status, newData.Description, newData.Id)
	}, idKey, codeKey)
	return err
}

func (m *defaultTRoutePolicyModel) Delete(ctx context.Context, id int64) error {
	data, err := m.FindOne(ctx, id)
	if err != nil {
		return err
	}
	idKey := fmt.Sprintf("%s%v", cacheTRoutePolicyIdPrefix, id)
	codeKey := fmt.Sprintf("%s%v", cacheTRoutePolicyPolicyCodePrefix, data.PolicyCode)
	_, err = m.ExecCtx(ctx, func(ctx context.Context, conn sqlx.SqlConn) (sql.Result, error) {
		query := fmt.Sprintf("delete from %s where `id` = ?", m.table)
		return conn.ExecCtx(ctx, query, id)
	}, idKey, codeKey)
	return err
}

func (m *defaultTRoutePolicyModel) formatPrimary(primary any) string {
	return fmt.Sprintf("%s%v", cacheTRoutePolicyIdPrefix, primary)
}

func (m *defaultTRoutePolicyModel) queryPrimary(ctx context.Context, conn sqlx.SqlConn, v, primary any) error {
	query := fmt.Sprintf("select %s from %s where `id` = ? limit 1", tRoutePolicyRows, m.table)
	return conn.QueryRowCtx(ctx, v, query, primary)
}
