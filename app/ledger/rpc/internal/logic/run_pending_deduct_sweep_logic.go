package logic

import (
	"context"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
	"trade_go/pkg/money"
)

// RunPendingDeductSweepLogic 定时/手动批量扫描可用余额为正且存在未结清待补扣欠款的商户账户，按 FIFO 顺序自动追缴回款。
type RunPendingDeductSweepLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewRunPendingDeductSweepLogic 创建待补扣批量追缴处理器。
func NewRunPendingDeductSweepLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RunPendingDeductSweepLogic {
	return &RunPendingDeductSweepLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// RunPendingDeductSweep 捞取可用余额大于 0 的待补扣队列记录，逐笔调用 OperatePendingDeduct(collect_now) 执行追缴。
func (l *RunPendingDeductSweepLogic) RunPendingDeductSweep(in *pb.RunPendingDeductSweepReq) (*pb.RunPendingDeductSweepResp, error) {
	limit := int(in.GetLimit())
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}

	var deductNos []string
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &deductNos,
		`SELECT d.deduct_no
		   FROM t_ledger_pending_deduct d
		   JOIN t_account a ON a.id = d.account_id
		  WHERE d.status IN (1, 3)
		    AND d.remain_amount > 0
		    AND a.available_balance > 0
		    AND a.status IN (1, 2)
		  ORDER BY d.created_at ASC, d.id ASC
		  LIMIT ?`, limit,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "query sweepable pending deducts failed: %v", err)
	}

	var processed, failed uint32
	totalCollected := decimal.Zero
	op := NewOperatePendingDeductLogic(l.ctx, l.svcCtx)
	for _, deductNo := range deductNos {
		resp, err := op.OperatePendingDeduct(&pb.OperatePendingDeductReq{
			DeductNo:   deductNo,
			Action:     "collect_now",
			OperatorId: 0,
			Remark:     "scheduled pending deduct sweep",
		})
		if err != nil {
			failed++
			l.Errorf("sweep pending deduct %s failed: %v", deductNo, err)
			continue
		}
		if resp != nil {
			if amt, pErr := money.Parse(resp.CollectedAmount); pErr == nil && amt.IsPositive() {
				processed++
				totalCollected = money.RoundAmount(totalCollected.Add(amt))
			}
		}
	}

	return &pb.RunPendingDeductSweepResp{
		ProcessedCount:       processed,
		FailedCount:          failed,
		TotalCollectedAmount: totalCollected.StringFixed(money.DBAmountScale),
	}, nil
}
