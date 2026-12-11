package logic

import (
	"context"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/merchant/rpc/internal/svc"
	"trade_go/app/merchant/rpc/pb"
)

// GetMerchantSummaryLogic 查询全库商户和代理的指标。
type GetMerchantSummaryLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
}

// NewGetMerchantSummaryLogic 创建商户全库统计处理器。
func NewGetMerchantSummaryLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetMerchantSummaryLogic {
	return &GetMerchantSummaryLogic{ctx: ctx, svcCtx: svcCtx}
}

// GetMerchantSummary 在同一条查询内计算主体和 KYB 指标，介绍人不计入任一指标。
func (l *GetMerchantSummaryLogic) GetMerchantSummary(_ *pb.GetMerchantSummaryReq) (*pb.GetMerchantSummaryResp, error) {
	// KYB 表按 merchant_id 唯一，左连接既保留未提交的主体，也不会重复计数。
	const query = `
SELECT COUNT(*) AS total_count,
       COUNT(CASE WHEN m.merchant_type = 2 THEN 1 END) AS merchant_count,
       COUNT(CASE WHEN m.merchant_type = 1 THEN 1 END) AS agent_count,
       COUNT(CASE WHEN m.status = 1 THEN 1 END) AS active_count,
       COUNT(CASE WHEN m.status IN (3, 5, 6) THEN 1 END) AS risk_count,
       COUNT(CASE WHEN m.status = 5 THEN 1 END) AS observe_count,
       COUNT(CASE WHEN m.status = 6 THEN 1 END) AS throttle_count,
       COUNT(CASE WHEN m.status = 3 THEN 1 END) AS frozen_count,
       COUNT(CASE WHEN k.kyb_status = 1 THEN 1 END) AS kyb_pending_count,
       COUNT(CASE WHEN k.kyb_status = 3 THEN 1 END) AS kyb_rejected_count,
       COALESCE(MIN(CASE WHEN k.kyb_status = 1 THEN m.id END), 0) AS first_pending_kyb_merchant_id
FROM t_merchant m
LEFT JOIN t_merchant_kyb k ON k.merchant_id = m.id
WHERE m.merchant_type IN (1, 2)`
	var row struct {
		TotalCount                int64  `db:"total_count"`
		MerchantCount             int64  `db:"merchant_count"`
		AgentCount                int64  `db:"agent_count"`
		ActiveCount               int64  `db:"active_count"`
		RiskCount                 int64  `db:"risk_count"`
		ObserveCount              int64  `db:"observe_count"`
		ThrottleCount             int64  `db:"throttle_count"`
		FrozenCount               int64  `db:"frozen_count"`
		KybPendingCount           int64  `db:"kyb_pending_count"`
		KybRejectedCount          int64  `db:"kyb_rejected_count"`
		FirstPendingKybMerchantID uint64 `db:"first_pending_kyb_merchant_id"`
	}
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &row, query); err != nil {
		return nil, status.Errorf(codes.Internal, "query merchant summary failed: %v", err)
	}
	return &pb.GetMerchantSummaryResp{
		TotalCount: row.TotalCount, MerchantCount: row.MerchantCount, AgentCount: row.AgentCount,
		ActiveCount: row.ActiveCount, RiskCount: row.RiskCount, ObserveCount: row.ObserveCount,
		ThrottleCount: row.ThrottleCount, FrozenCount: row.FrozenCount,
		KybPendingCount: row.KybPendingCount, KybRejectedCount: row.KybRejectedCount,
		FirstPendingKybMerchantId: row.FirstPendingKybMerchantID,
	}, nil
}
