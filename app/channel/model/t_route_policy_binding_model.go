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
	tRoutePolicyBindingFieldNames          = builder.RawFieldNames(&TRoutePolicyBinding{})
	tRoutePolicyBindingRows                = strings.Join(tRoutePolicyBindingFieldNames, ",")
	tRoutePolicyBindingRowsExpectAutoSet   = strings.Join(stringx.Remove(tRoutePolicyBindingFieldNames, "`id`", "`create_at`", "`create_time`", "`created_at`", "`update_at`", "`update_time`", "`updated_at`"), ",")
	tRoutePolicyBindingRowsWithPlaceHolder = strings.Join(stringx.Remove(tRoutePolicyBindingFieldNames, "`id`", "`create_at`", "`create_time`", "`created_at`", "`update_at`", "`update_time`", "`updated_at`"), "=?,") + "=?"

	cacheTRoutePolicyBindingIdPrefix     = "cache:tRoutePolicyBinding:id:"
	cacheTRoutePolicyBindingUniquePrefix = "cache:tRoutePolicyBinding:groupBizCcy:"
)

// TRoutePolicyBindingModel 提供商户组按业务方向与币种绑定策略模板的数据访问接口。
type TRoutePolicyBindingModel interface {
	Insert(ctx context.Context, data *TRoutePolicyBinding) (sql.Result, error)
	FindOne(ctx context.Context, id int64) (*TRoutePolicyBinding, error)
	FindOneByGroupIdBizTypeCurrency(ctx context.Context, groupId, bizType int64, currency string) (*TRoutePolicyBinding, error)
	Update(ctx context.Context, data *TRoutePolicyBinding) error
	Delete(ctx context.Context, id int64) error
}

// TRoutePolicyBinding 对应 t_route_policy_binding 商户组-分币种路由策略模板绑定表。
type TRoutePolicyBinding struct {
	Id        int64     `db:"id"`         // 主键ID
	GroupId   int64     `db:"group_id"`   // 商户分组ID
	BizType   int64     `db:"biz_type"`   // 业务方向(1:代收Payin; 2:代付Payout)
	Currency  string    `db:"currency"`   // 绑定币种(ISO 4217)
	PolicyId  int64     `db:"policy_id"`  // 关联路由策略模板ID(t_route_policy.id)
	Priority  int64     `db:"priority"`   // 跨多组归属时的裁决优先级(越小越优先)
	Status    int64     `db:"status"`     // 状态(1:启用; 2:停用)
	CreatedAt time.Time `db:"created_at"` // 创建时间(UTC)
	UpdatedAt time.Time `db:"updated_at"` // 更新时间(UTC)
}

type defaultTRoutePolicyBindingModel struct {
	sqlc.CachedConn
	table string
}

// NewTRoutePolicyBindingModel 创建带 Redis 缓存的商户组模板绑定模型实例。
func NewTRoutePolicyBindingModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TRoutePolicyBindingModel {
	return &defaultTRoutePolicyBindingModel{
		CachedConn: sqlc.NewConn(conn, c, opts...),
		table:      "`t_route_policy_binding`",
	}
}

func (m *defaultTRoutePolicyBindingModel) Insert(ctx context.Context, data *TRoutePolicyBinding) (sql.Result, error) {
	idKey := fmt.Sprintf("%s%v", cacheTRoutePolicyBindingIdPrefix, data.Id)
	uniqKey := fmt.Sprintf("%s%d:%d:%s", cacheTRoutePolicyBindingUniquePrefix, data.GroupId, data.BizType, data.Currency)
	return m.ExecCtx(ctx, func(ctx context.Context, conn sqlx.SqlConn) (sql.Result, error) {
		query := fmt.Sprintf("insert into %s (%s) values (?, ?, ?, ?, ?, ?)", m.table, tRoutePolicyBindingRowsExpectAutoSet)
		return conn.ExecCtx(ctx, query, data.GroupId, data.BizType, data.Currency, data.PolicyId, data.Priority, data.Status)
	}, idKey, uniqKey)
}

func (m *defaultTRoutePolicyBindingModel) FindOne(ctx context.Context, id int64) (*TRoutePolicyBinding, error) {
	idKey := fmt.Sprintf("%s%v", cacheTRoutePolicyBindingIdPrefix, id)
	var resp TRoutePolicyBinding
	err := m.QueryRowCtx(ctx, &resp, idKey, func(ctx context.Context, conn sqlx.SqlConn, v any) error {
		query := fmt.Sprintf("select %s from %s where `id` = ? limit 1", tRoutePolicyBindingRows, m.table)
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

func (m *defaultTRoutePolicyBindingModel) FindOneByGroupIdBizTypeCurrency(ctx context.Context, groupId, bizType int64, currency string) (*TRoutePolicyBinding, error) {
	uniqKey := fmt.Sprintf("%s%d:%d:%s", cacheTRoutePolicyBindingUniquePrefix, groupId, bizType, currency)
	var resp TRoutePolicyBinding
	err := m.QueryRowIndexCtx(ctx, &resp, uniqKey, m.formatPrimary, func(ctx context.Context, conn sqlx.SqlConn, v any) (any, error) {
		query := fmt.Sprintf("select %s from %s where `group_id` = ? and `biz_type` = ? and `currency` = ? limit 1", tRoutePolicyBindingRows, m.table)
		if err := conn.QueryRowCtx(ctx, &resp, query, groupId, bizType, currency); err != nil {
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

func (m *defaultTRoutePolicyBindingModel) Update(ctx context.Context, newData *TRoutePolicyBinding) error {
	data, err := m.FindOne(ctx, newData.Id)
	if err != nil {
		return err
	}
	idKey := fmt.Sprintf("%s%v", cacheTRoutePolicyBindingIdPrefix, data.Id)
	uniqKey := fmt.Sprintf("%s%d:%d:%s", cacheTRoutePolicyBindingUniquePrefix, data.GroupId, data.BizType, data.Currency)
	_, err = m.ExecCtx(ctx, func(ctx context.Context, conn sqlx.SqlConn) (sql.Result, error) {
		query := fmt.Sprintf("update %s set %s where `id` = ?", m.table, tRoutePolicyBindingRowsWithPlaceHolder)
		return conn.ExecCtx(ctx, query, newData.GroupId, newData.BizType, newData.Currency, newData.PolicyId, newData.Priority, newData.Status, newData.Id)
	}, idKey, uniqKey)
	return err
}

func (m *defaultTRoutePolicyBindingModel) Delete(ctx context.Context, id int64) error {
	data, err := m.FindOne(ctx, id)
	if err != nil {
		return err
	}
	idKey := fmt.Sprintf("%s%v", cacheTRoutePolicyBindingIdPrefix, id)
	uniqKey := fmt.Sprintf("%s%d:%d:%s", cacheTRoutePolicyBindingUniquePrefix, data.GroupId, data.BizType, data.Currency)
	_, err = m.ExecCtx(ctx, func(ctx context.Context, conn sqlx.SqlConn) (sql.Result, error) {
		query := fmt.Sprintf("delete from %s where `id` = ?", m.table)
		return conn.ExecCtx(ctx, query, id)
	}, idKey, uniqKey)
	return err
}

func (m *defaultTRoutePolicyBindingModel) formatPrimary(primary any) string {
	return fmt.Sprintf("%s%v", cacheTRoutePolicyBindingIdPrefix, primary)
}

func (m *defaultTRoutePolicyBindingModel) queryPrimary(ctx context.Context, conn sqlx.SqlConn, v, primary any) error {
	query := fmt.Sprintf("select %s from %s where `id` = ? limit 1", tRoutePolicyBindingRows, m.table)
	return conn.QueryRowCtx(ctx, v, query, primary)
}
