package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
)

// HandleReconcileDiffLogic 处理三方对账差错单并在批次全部差错完结后自动推进批次为“差异已处理”。
type HandleReconcileDiffLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewHandleReconcileDiffLogic 创建对账差错处置处理器。
func NewHandleReconcileDiffLogic(ctx context.Context, svcCtx *svc.ServiceContext) *HandleReconcileDiffLogic {
	return &HandleReconcileDiffLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// HandleReconcileDiff 更新差错单处置状态（补单/调账中、已平账、挂账忽略），关联调账单号并检查父批次是否闭环。
func (l *HandleReconcileDiffLogic) HandleReconcileDiff(in *pb.HandleReconcileDiffReq) (*pb.HandleReconcileDiffResp, error) {
	diffNo := strings.TrimSpace(in.DiffNo)
	if diffNo == "" {
		return nil, status.Error(codes.InvalidArgument, "diff_no is required")
	}
	if int64(in.HandleStatus) < kernel.ReconcileDiffHandling || int64(in.HandleStatus) > kernel.ReconcileDiffIgnored {
		return nil, status.Error(codes.InvalidArgument, "handle_status must be 2(handling), 3(resolved), or 4(ignored)")
	}
	if in.HandlerId == 0 {
		return nil, status.Error(codes.InvalidArgument, "handler_id is required")
	}

	var cachedDiff *model.TLedgerReconcileDiff
	var batchNoToEvict string
	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		var diff model.TLedgerReconcileDiff
		err := session.QueryRowCtx(ctx, &diff,
			`SELECT id, diff_no, batch_no, channel_code, reconcile_date, biz_type, currency,
			        order_no, channel_order_no, diff_type, local_amount, channel_amount,
			        local_status, channel_status, handle_status, adjust_no, handler_id,
			        handled_at, remark, created_at, updated_at
			   FROM t_ledger_reconcile_diff
			  WHERE diff_no = ?
			    FOR UPDATE`, diffNo,
		)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) || errors.Is(err, sqlx.ErrNotFound) {
				return status.Errorf(codes.NotFound, "reconcile diff %s not found", diffNo)
			}
			return err
		}
		cachedDiff = &diff

		adjustNo := strings.TrimSpace(in.AdjustNo)
		if adjustNo == "" {
			adjustNo = diff.AdjustNo
		}
		remark := strings.TrimSpace(in.Remark)
		if remark == "" {
			remark = diff.Remark
		}
		handledAt := diff.HandledAt
		if int64(in.HandleStatus) == kernel.ReconcileDiffResolved || int64(in.HandleStatus) == kernel.ReconcileDiffIgnored {
			handledAt = sql.NullTime{Time: time.Now().UTC(), Valid: true}
		}

		if _, err := session.ExecCtx(ctx,
			`UPDATE t_ledger_reconcile_diff
			    SET handle_status = ?,
			        adjust_no = ?,
			        handler_id = ?,
			        handled_at = ?,
			        remark = ?
			  WHERE id = ?`,
			in.HandleStatus, adjustNo, in.HandlerId, handledAt, remark, diff.Id,
		); err != nil {
			return err
		}

		// 若所属对账批次内已不存在待处理(1)或调账中(2)差错，自动将对账批次推进至 4(差异已处理)
		var unresolved int64
		if err := session.QueryRowCtx(ctx, &unresolved,
			`SELECT COUNT(*) FROM t_ledger_reconcile_diff
			  WHERE batch_no = ? AND handle_status IN (1, 2)`,
			diff.BatchNo,
		); err != nil {
			return err
		}
		nextBatchStatus := kernel.ReconcileBatchHasDiff
		if unresolved == 0 {
			nextBatchStatus = kernel.ReconcileBatchResolved
		}
		if _, err := session.ExecCtx(ctx,
			`UPDATE t_ledger_reconcile_batch
			    SET status = ?
			  WHERE batch_no = ? AND status IN (3, 4)`,
			nextBatchStatus, diff.BatchNo,
		); err != nil {
			return err
		}
		batchNoToEvict = diff.BatchNo
		return nil
	})
	if txErr != nil {
		return nil, mapKernelErr(txErr)
	}

	if cachedDiff != nil {
		_ = l.svcCtx.ReconcileDiffModel.EvictCache(l.ctx, cachedDiff)
	}
	if batchNoToEvict != "" {
		if b, err := l.svcCtx.ReconcileBatchModel.FindOneByBatchNo(l.ctx, batchNoToEvict); err == nil {
			_ = l.svcCtx.ReconcileBatchModel.EvictCache(l.ctx, b)
		}
	}

	fresh, err := l.svcCtx.ReconcileDiffModel.FindOneByDiffNo(l.ctx, diffNo)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload handled reconcile diff %s failed: %v", diffNo, err)
	}
	return &pb.HandleReconcileDiffResp{Diff: reconcileDiffToPB(fresh)}, nil
}
