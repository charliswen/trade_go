package model

import (
	"context"
	"fmt"
	"strings"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TChannelModel = (*customTChannelModel)(nil)

type (
	// TChannelModel 扩展上游通道主表数据访问契约，在自动生成方法外提供基于回调 Token 反查能力。
	TChannelModel interface {
		tChannelModel
		FindOneByCallbackToken(ctx context.Context, callbackToken string) (*TChannel, error)
	}

	customTChannelModel struct {
		*defaultTChannelModel
	}
)

// NewTChannelModel 创建带缓存的上游通道主表 Model 实例。
func NewTChannelModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TChannelModel {
	return &customTChannelModel{
		defaultTChannelModel: newTChannelModel(conn, c, opts...),
	}
}

// FindOneByCallbackToken 按通道防猜测回调 Token 反查唯一通道配置（供公网 /webhook/{token} 边缘路由映射）。
func (m *customTChannelModel) FindOneByCallbackToken(ctx context.Context, callbackToken string) (*TChannel, error) {
	tok := strings.TrimSpace(callbackToken)
	if tok == "" {
		return nil, ErrNotFound
	}
	var resp TChannel
	query := fmt.Sprintf("select %s from %s where `callback_token` = ? limit 1", tChannelRows, m.table)
	err := m.QueryRowNoCacheCtx(ctx, &resp, query, tok)
	switch err {
	case nil:
		return &resp, nil
	case sqlx.ErrNotFound:
		return nil, ErrNotFound
	default:
		return nil, err
	}
}
