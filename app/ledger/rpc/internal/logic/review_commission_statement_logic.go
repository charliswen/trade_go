package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
	"trade_go/pkg/money"
)

// ReviewCommissionStatementLogic 审核周期返佣结算单（支持通过、核调人工差额并重算滚存或驳回释放分润明细）。
type ReviewCommissionStatementLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewReviewCommissionStatementLogic 创建周期返佣结算单审核处理器。
func NewReviewCommissionStatementLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ReviewCommissionStatementLogic {
	return &ReviewCommissionStatementLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ReviewCommissionStatement 按 action(1:通过; 2:驳回) 执行并发加锁审批并同步联动关联分润明细状态。
func (l *ReviewCommissionStatementLogic) ReviewCommissionStatement(in *pb.ReviewCommissionStatementReq) (*pb.ReviewCommissionStatementResp, error) {
	statementNo := strings.TrimSpace(in.StatementNo)
	if statementNo == "" {
		return nil, status.Error(codes.InvalidArgument, "statement_no is required")
	}
	if in.Action != 1 && in.Action != 2 {
		return nil, status.Error(codes.InvalidArgument, "action must be 1(approve) or 2(reject)")
	}
	if in.ReviewerId == 0 {
		return nil, status.Error(codes.InvalidArgument, "reviewer_id is required")
	}

	manualAdjust, hasAdjust, err := parseOptionalSignedDecimal(in.ManualAdjustAmount, "manual_adjust_amount", money.DBAmountScale)
	if err != nil {
		return nil, err
	}
	remark := strings.TrimSpace(in.Remark)
	if in.Action == 2 && remark == "" {
		return nil, status.Error(codes.InvalidArgument, "remark is required when rejecting commission statement")
	}

	var cachedStmt *model.TLedgerCommissionStatement
	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		var stmt model.TLedgerCommissionStatement
		err := session.QueryRowCtx(ctx, &stmt,
			`SELECT id, statement_no, plan_id, beneficiary_type, beneficiary_id, settle_cycle,
			        period_key, period_start_at, period_end_at, currency, trade_count, clawback_count,
			        carry_over_in_amount, gross_comm_amount, clawback_amount, manual_adjust_amount,
			        net_payable_amount, min_payout_threshold, carry_over_out_amount, payout_mode,
			        payout_currency, fx_rate, payout_amount, payout_target_info, voucher_url, journal_no,
			        status, reviewer_id, reviewed_at, paid_by, paid_at, remark, created_at, updated_at
			   FROM t_ledger_commission_statement
			  WHERE statement_no = ?
			    FOR UPDATE`, statementNo,
		)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) || errors.Is(err, sqlx.ErrNotFound) {
				return status.Errorf(codes.NotFound, "commission statement %s not found", statementNo)
			}
			return err
		}
		cachedStmt = &stmt

		wantIdemStatus := kernel.StatementStatusApproved
		if in.Action == 2 {
			wantIdemStatus = kernel.StatementStatusRejected
		}
		if stmt.Status != kernel.StatementStatusPending {
			if stmt.Status == wantIdemStatus {
				return nil
			}
			return status.Errorf(codes.FailedPrecondition, "commission statement %s is in status %d and cannot be reviewed", statementNo, stmt.Status)
		}

		now := time.Now().UTC()
		finalRemark := remark
		if finalRemark == "" {
			finalRemark = stmt.Remark
		}

		if in.Action == 1 {
			adjAmt := stmt.ManualAdjustAmount
			if hasAdjust {
				adjAmt = manualAdjust
			}
			summary, err := kernel.CalcStatementNetPayable(kernel.StatementSummaryInput{
				CarryOverIn:        stmt.CarryOverInAmount,
				GrossComm:          stmt.GrossCommAmount,
				Clawback:           stmt.ClawbackAmount,
				ManualAdjust:       adjAmt,
				MinPayoutThreshold: stmt.MinPayoutThreshold,
			})
			if err != nil {
				return err
			}
			nextStatus := kernel.StatementStatusApproved
			if summary.ShouldCarryOver {
				nextStatus = kernel.StatementStatusCarryOver
			}
			payoutAmt := decimal.Zero.Round(money.DBAmountScale)
			if !summary.ShouldCarryOver {
				payoutAmt = money.RoundAmount(summary.PayoutAmount.Mul(stmt.FxRate))
			}

			if _, err := session.ExecCtx(ctx,
				`UPDATE t_ledger_commission_statement
				    SET manual_adjust_amount = ?,
				        net_payable_amount = ?,
				        carry_over_out_amount = ?,
				        payout_amount = ?,
				        status = ?,
				        reviewer_id = ?,
				        reviewed_at = ?,
				        remark = ?
				  WHERE id = ?`,
				adjAmt, summary.NetPayable, summary.CarryOverOut, payoutAmt,
				nextStatus, in.ReviewerId, now, finalRemark, stmt.Id,
			); err != nil {
				return err
			}
			return nil
		}

		// 驳回作废结算单，并释放已锁定的分润台账回待结算状态（status=1）以便重新出单
		if _, err := session.ExecCtx(ctx,
			`UPDATE t_ledger_commission_statement
			    SET status = ?,
			        reviewer_id = ?,
			        reviewed_at = ?,
			        remark = ?
			  WHERE id = ?`,
			kernel.StatementStatusRejected, in.ReviewerId, now, finalRemark, stmt.Id,
		); err != nil {
			return err
		}
		if _, err := session.ExecCtx(ctx,
			`UPDATE t_ledger_commission
			    SET status = 1, statement_no = ''
			  WHERE statement_no = ? AND status = 2`,
			statementNo,
		); err != nil {
			return err
		}
		return nil
	})
	if txErr != nil {
		return nil, mapKernelErr(txErr)
	}

	if cachedStmt != nil {
		_ = l.svcCtx.StatementModel.EvictCache(l.ctx, cachedStmt)
	}
	fresh, err := l.svcCtx.StatementModel.FindOneByStatementNo(l.ctx, statementNo)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload reviewed commission statement %s failed: %v", statementNo, err)
	}
	return &pb.ReviewCommissionStatementResp{Statement: commissionStatementToPB(fresh)}, nil
}
