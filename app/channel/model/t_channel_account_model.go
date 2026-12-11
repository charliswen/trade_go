package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TChannelAccountModel = (*customTChannelAccountModel)(nil)

type (
	// TChannelAccountModel 扩展通道子商户账号（MID）表的数据访问契约。
	TChannelAccountModel interface {
		tChannelAccountModel
		FindPrimaryByChannelId(ctx context.Context, channelId int64) (*TChannelAccount, error)
	}

	customTChannelAccountModel struct {
		*defaultTChannelAccountModel
	}
)

// NewTChannelAccountModel 创建带缓存的通道子商户账号 Model 实例。
func NewTChannelAccountModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TChannelAccountModel {
	return &customTChannelAccountModel{
		defaultTChannelAccountModel: newTChannelAccountModel(conn, c, opts...),
	}
}

// FindPrimaryByChannelId 查询指定通道的首个主子商户账号（优先启用态 status=1，用于 /webhook/{token} 回调反查验签凭据）。
func (m *customTChannelAccountModel) FindPrimaryByChannelId(ctx context.Context, channelId int64) (*TChannelAccount, error) {
	if channelId <= 0 {
		return nil, ErrNotFound
	}
	var resp TChannelAccount
	query := fmt.Sprintf("select %s from %s where `channel_id` = ? order by case when `status` = 1 then 0 else 1 end, `id` asc limit 1", tChannelAccountRows, m.table)
	err := m.QueryRowNoCacheCtx(ctx, &resp, query, channelId)
	switch err {
	case nil:
		return &resp, nil
	case sqlx.ErrNotFound:
		return nil, ErrNotFound
	default:
		return nil, err
	}
}
