package model

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TChannelAccountModel = (*customTChannelAccountModel)(nil)

type (
	// TChannelAccountModel 定义通道账号读写及人工熔断恢复操作。
	TChannelAccountModel interface {
		tChannelAccountModel
		RecoverCircuitStatus(ctx context.Context, account *TChannelAccount) (bool, error)
	}

	customTChannelAccountModel struct {
		*defaultTChannelAccountModel
	}
)

// NewTChannelAccountModel 创建支持缓存的通道账号模型。
func NewTChannelAccountModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TChannelAccountModel {
	return &customTChannelAccountModel{
		defaultTChannelAccountModel: newTChannelAccountModel(conn, c, opts...),
	}
}

// RecoverCircuitStatus 只恢复仍处于降级状态的账号，不覆写并发修改的其他配置。
func (m *customTChannelAccountModel) RecoverCircuitStatus(ctx context.Context, account *TChannelAccount) (bool, error) {
	idKey := fmt.Sprintf("%s%d", cacheTChannelAccountIdPrefix, account.Id)
	codeKey := cacheTChannelAccountAccountCodePrefix + account.AccountCode
	res, err := m.ExecCtx(ctx, func(ctx context.Context, conn sqlx.SqlConn) (sql.Result, error) {
		return conn.ExecCtx(ctx, "UPDATE t_channel_account SET status = 1 WHERE id = ? AND status = 2", account.Id)
	}, idKey, codeKey)
	if err != nil {
		return false, err
	}
	changed, err := res.RowsAffected()
	return changed > 0, err
}
