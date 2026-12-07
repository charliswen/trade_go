package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
	"trade_go/pkg/dbx"
	"trade_go/pkg/money"
)

// GenerateCommissionStatementLogic 汇总指定受益人与账期的待结算分润台账，生成周期返佣结算单。
type GenerateCommissionStatementLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGenerateCommissionStatementLogic 创建周期返佣结算单生成处理器。
func NewGenerateCommissionStatementLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GenerateCommissionStatementLogic {
	return &GenerateCommissionStatementLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GenerateCommissionStatement 在事务内锁定账期内待结算分润、承接上期未达门槛滚存、校验起付门槛并生成周期结算单。
func (l *GenerateCommissionStatementLogic) GenerateCommissionStatement(in *pb.GenerateCommissionStatementReq) (*pb.GenerateCommissionStatementResp, error) {
	if int64(in.BeneficiaryType) != kernel.BeneficiaryAgent && int64(in.BeneficiaryType) != kernel.BeneficiaryReferrer {
		return nil, status.Error(codes.InvalidArgument, "beneficiary_type must be 1(agent) or 2(referrer)")
	}
	if in.BeneficiaryId == 0 {
		return nil, status.Error(codes.InvalidArgument, "beneficiary_id is required")
	}
	ccy := strings.ToUpper(strings.TrimSpace(in.Currency))
	if len(ccy) < 2 || len(ccy) > 16 {
		return nil, status.Error(codes.InvalidArgument, "currency must be 2-16 chars")
	}
	periodKey := strings.TrimSpace(in.PeriodKey)
	if periodKey == "" {
		return nil, status.Error(codes.InvalidArgument, "period_key is required")
	}
	startNull, err := parseOptionalRFC3339(in.PeriodStartAt, "period_start_at")
	if err != nil {
		return nil, err
	}
	endNull, err := parseOptionalRFC3339(in.PeriodEndAt, "period_end_at")
	if err != nil {
		return nil, err
	}
	if !startNull.Valid || !endNull.Valid || !endNull.Time.After(startNull.Time) {
		return nil, status.Error(codes.InvalidArgument, "valid period_start_at < period_end_at (RFC3339) is required")
	}

	explicitCarryIn, hasCarryIn, err := parseOptionalSignedDecimal(in.CarryOverInAmount, "carry_over_in_amount", money.DBAmountScale)
	if err != nil {
		return nil, err
	}
	manualAdjust, _, err := parseOptionalSignedDecimal(in.ManualAdjustAmount, "manual_adjust_amount", money.DBAmountScale)
	if err != nil {
		return nil, err
	}
	remark := strings.TrimSpace(in.Remark)

	var statementNo string
	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		// 1. 防止同一受益人同一账期+币种重复出单
		var dupCount int64
		if err := session.QueryRowCtx(ctx, &dupCount,
			`SELECT COUNT(*) FROM t_ledger_commission_statement
			  WHERE beneficiary_type = ? AND beneficiary_id = ? AND period_key = ? AND currency = ?`,
			in.BeneficiaryType, in.BeneficiaryId, periodKey, ccy,
		); err != nil {
			return err
		}
		if dupCount > 0 {
			return status.Errorf(codes.AlreadyExists, "commission statement already exists for beneficiary=%d period=%s currency=%s", in.BeneficiaryId, periodKey, ccy)
		}

		// 2. 加载结算方案快照（未配置时采用周结、入托管余额、0门槛默认配置）
		var planID int64
		var settleCycle int64 = 3
		var payoutMode int64 = 1
		payoutCcy := ccy
		var payoutTargetInfo sql.NullString
		minThreshold := decimal.Zero.Round(money.DBAmountScale)
		autoApprove := false

		var plan model.TLedgerCommissionPlan
		err := session.QueryRowCtx(ctx, &plan,
			`SELECT id, plan_code, beneficiary_type, beneficiary_id, currency, settle_cycle, settle_day,
			        settle_time, settle_timezone, holiday_defer, grace_days, min_payout_amount,
			        deduct_refund, deduct_dispute, payout_mode, auto_approve, payout_currency,
			        payout_target_info, status, remark, updated_by, created_at, updated_at
			   FROM t_ledger_commission_plan
			  WHERE beneficiary_type = ? AND beneficiary_id = ? AND currency = ? AND status = 1
			  LIMIT 1`,
			in.BeneficiaryType, in.BeneficiaryId, ccy,
		)
		if err == nil {
			planID = plan.Id
			settleCycle = plan.SettleCycle
			payoutMode = plan.PayoutMode
			minThreshold = plan.MinPayoutAmount.Round(money.DBAmountScale)
			if strings.TrimSpace(plan.PayoutCurrency) != "" {
				payoutCcy = strings.ToUpper(strings.TrimSpace(plan.PayoutCurrency))
			}
			payoutTargetInfo = plan.PayoutTargetInfo
			autoApprove = plan.AutoApprove != 0 && payoutMode == 1
		} else if !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, sqlx.ErrNotFound) {
			return err
		}

		// 3. 若未手工指定上期滚存，则自动承接最近一期 status=4 的滚存结余（仅限尚未被后续非滚存单承接的最近一笔）
		carryIn := explicitCarryIn
		if !hasCarryIn {
			var lastStmt struct {
				Status             int64           `db:"status"`
				CarryOverOutAmount decimal.Decimal `db:"carry_over_out_amount"`
			}
			err := session.QueryRowCtx(ctx, &lastStmt,
				`SELECT status, carry_over_out_amount
				   FROM t_ledger_commission_statement
				  WHERE beneficiary_type = ? AND beneficiary_id = ? AND currency = ?
				    AND status IN (1, 2, 3, 4)
				  ORDER BY id DESC
				  LIMIT 1`,
				in.BeneficiaryType, in.BeneficiaryId, ccy,
			)
			if err == nil && lastStmt.Status == kernel.StatementStatusCarryOver {
				carryIn = lastStmt.CarryOverOutAmount.Round(money.DBAmountScale)
			} else if err != nil && !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, sqlx.ErrNotFound) {
				return err
			}
		}

		// 4. 锁定账期窗口内的全部待结算分润台账（status=1）
		type commRow struct {
			ID               int64           `db:"id"`
			CommissionAmount decimal.Decimal `db:"commission_amount"`
		}
		var rows []commRow
		if err := session.QueryRowsCtx(ctx, &rows,
			`SELECT id, commission_amount
			   FROM t_ledger_commission
			  WHERE beneficiary_type = ? AND agent_id = ? AND currency = ?
			    AND status = 1 AND created_at >= ? AND created_at < ?
			  ORDER BY id ASC
			    FOR UPDATE`,
			in.BeneficiaryType, in.BeneficiaryId, ccy, startNull.Time, endNull.Time,
		); err != nil {
			return err
		}

		var tradeCount, clawbackCount int64
		grossComm := decimal.Zero
		clawbackAmt := decimal.Zero
		lockedIDs := make([]int64, 0, len(rows))
		for _, r := range rows {
			lockedIDs = append(lockedIDs, r.ID)
			if r.CommissionAmount.IsNegative() {
				clawbackCount++
				clawbackAmt = clawbackAmt.Add(r.CommissionAmount.Abs())
			} else {
				tradeCount++
				grossComm = grossComm.Add(r.CommissionAmount)
			}
		}

		summary, err := kernel.CalcStatementNetPayable(kernel.StatementSummaryInput{
			CarryOverIn:        carryIn,
			GrossComm:          grossComm,
			Clawback:           clawbackAmt,
			ManualAdjust:       manualAdjust,
			MinPayoutThreshold: minThreshold,
		})
		if err != nil {
			return err
		}

		stmtStatus := summary.InitialStatus
		var reviewerID int64
		var reviewedAt sql.NullTime
		if !summary.ShouldCarryOver && autoApprove {
			stmtStatus = kernel.StatementStatusApproved
			reviewerID = int64(in.OperatorId)
			reviewedAt = sql.NullTime{Time: time.Now().UTC(), Valid: true}
		}

		statementNo = l.svcCtx.IDGen.Next("CS")
		fxOne := decimal.NewFromInt(1).Round(money.DBRateScale)
		if _, err := session.ExecCtx(ctx,
			`INSERT INTO t_ledger_commission_statement (
			   statement_no, plan_id, beneficiary_type, beneficiary_id, settle_cycle,
			   period_key, period_start_at, period_end_at, currency, trade_count, clawback_count,
			   carry_over_in_amount, gross_comm_amount, clawback_amount, manual_adjust_amount,
			   net_payable_amount, min_payout_threshold, carry_over_out_amount, payout_mode,
			   payout_currency, fx_rate, payout_amount, payout_target_info, voucher_url, journal_no,
			   status, reviewer_id, reviewed_at, paid_by, remark
			 ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, '', '', ?, ?, ?, 0, ?)`,
			statementNo, planID, in.BeneficiaryType, in.BeneficiaryId, settleCycle,
			periodKey, startNull.Time, endNull.Time, ccy, tradeCount, clawbackCount,
			carryIn, grossComm.Round(money.DBAmountScale), clawbackAmt.Round(money.DBAmountScale), manualAdjust,
			summary.NetPayable, minThreshold, summary.CarryOverOut, payoutMode,
			payoutCcy, fxOne, summary.PayoutAmount, payoutTargetInfo,
			stmtStatus, reviewerID, reviewedAt, remark,
		); err != nil {
			return err
		}

		// 5. 锁定关联分润明细入当前结算单
		if len(lockedIDs) > 0 {
			updSQL, updArgs, err := dbx.Builder().
				Update("t_ledger_commission").
				Set("status", 2).
				Set("statement_no", statementNo).
				Where(sq.Eq{"id": lockedIDs}).
				ToSql()
			if err != nil {
				return err
			}
			if _, err := session.ExecCtx(ctx, updSQL, updArgs...); err != nil {
				return err
			}
		}
		return nil
	})
	if txErr != nil {
		return nil, mapKernelErr(txErr)
	}

	fresh, err := l.svcCtx.StatementModel.FindOneByStatementNo(l.ctx, statementNo)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload generated commission statement %s failed: %v", statementNo, err)
	}
	return &pb.GenerateCommissionStatementResp{Statement: commissionStatementToPB(fresh)}, nil
}
