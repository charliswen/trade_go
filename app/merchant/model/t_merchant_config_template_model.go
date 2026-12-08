package model

import (
	"context"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TMerchantConfigTemplateModel = (*customTMerchantConfigTemplateModel)(nil)

type (
	// TMerchantConfigTemplateModel is an interface to be customized, add more methods here,
	// and implement the added methods in customTMerchantConfigTemplateModel.
	TMerchantConfigTemplateModel interface {
		tMerchantConfigTemplateModel
		EvictCache(ctx context.Context, id int64, templateNo, templateName string) error
	}

	customTMerchantConfigTemplateModel struct {
		*defaultTMerchantConfigTemplateModel
	}
)

// NewTMerchantConfigTemplateModel returns a model for the database table.
func NewTMerchantConfigTemplateModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TMerchantConfigTemplateModel {
	return &customTMerchantConfigTemplateModel{
		defaultTMerchantConfigTemplateModel: newTMerchantConfigTemplateModel(conn, c, opts...),
	}
}

func (m *customTMerchantConfigTemplateModel) EvictCache(ctx context.Context, id int64, templateNo, templateName string) error {
	var keys []string
	if id > 0 {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTMerchantConfigTemplateIdPrefix, id))
	}
	if templateNo != "" {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTMerchantConfigTemplateTemplateNoPrefix, templateNo))
	}
	if templateName != "" {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTMerchantConfigTemplateTemplateNamePrefix, templateName))
	}
	if len(keys) == 0 {
		return nil
	}
	return m.DelCacheCtx(ctx, keys...)
}
