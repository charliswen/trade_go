package model

import (
	"context"
	"database/sql"
	"fmt"

	"github.com/zeromicro/go-zero/core/stores/cache"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
)

var _ TPayinRefundModel = (*customTPayinRefundModel)(nil)

type (
	// TPayinRefundModel 扩展代收退款单表的事务写入与行缓存淘汰方法，供并发防超退行锁事务使用。
	TPayinRefundModel interface {
		tPayinRefundModel
		// InsertTx 在外部数据库事务中插入退款单（配合原单 SELECT ... FOR UPDATE 防止并发部分退款超退）。
		InsertTx(ctx context.Context, session sqlx.Session, data *TPayinRefund) (sql.Result, error)
		// EvictCache 事务提交后主动淘汰 id / idempotent_key / refund_no 三组行缓存（含负缓存防穿透）。
		EvictCache(ctx context.Context, id int64, idempotentKey, refundNo string) error
	}

	customTPayinRefundModel struct {
		*defaultTPayinRefundModel
	}
)

// NewTPayinRefundModel 创建带行缓存与事务写入能力的代收退款单 Model。
func NewTPayinRefundModel(conn sqlx.SqlConn, c cache.CacheConf, opts ...cache.Option) TPayinRefundModel {
	return &customTPayinRefundModel{
		defaultTPayinRefundModel: newTPayinRefundModel(conn, c, opts...),
	}
}

// InsertTx 在事务会话中执行 t_payin_refund 插入；调用方在事务提交后须调用 EvictCache 清理行缓存。
func (m *customTPayinRefundModel) InsertTx(ctx context.Context, session sqlx.Session, data *TPayinRefund) (sql.Result, error) {
	query := fmt.Sprintf("insert into %s (%s) values (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)", m.table, tPayinRefundRowsExpectAutoSet)
	return session.ExecCtx(ctx, query,
		data.RefundNo, data.IdempotentKey, data.OrderNo, data.MerchantId, data.MerchantNo,
		data.MerchantOrderNo, data.MerchantRefundNo, data.ChannelCode, data.ChannelRefundNo,
		data.MethodCode, data.Currency, data.OrderAmount, data.RefundAmount, data.RefundFee,
		data.ChannelRefundCost, data.MerchantDeductAmount, data.ReasonCode, data.ReasonDetail,
		data.SourcePreDisputeNo, data.Status, data.DeductStatus, data.LedgerJournalNo,
		data.PendingDeductNo, data.FailReason, data.OperatorType, data.OperatorId, data.CompletedAt,
	)
}

// EvictCache 淘汰退款单主键、幂等键与退款单号三组 Redis 行缓存。
func (m *customTPayinRefundModel) EvictCache(ctx context.Context, id int64, idempotentKey, refundNo string) error {
	keys := make([]string, 0, 3)
	if id > 0 {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTPayinRefundIdPrefix, id))
	}
	if idempotentKey != "" {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTPayinRefundIdempotentKeyPrefix, idempotentKey))
	}
	if refundNo != "" {
		keys = append(keys, fmt.Sprintf("%s%v", cacheTPayinRefundRefundNoPrefix, refundNo))
	}
	if len(keys) == 0 {
		return nil
	}
	return m.DelCacheCtx(ctx, keys...)
}
