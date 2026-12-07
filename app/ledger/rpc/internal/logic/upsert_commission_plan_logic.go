package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
	"trade_go/pkg/money"
)

// UpsertCommissionPlanLogic 创建或更新代理/介绍人定时返佣结算方案。
type UpsertCommissionPlanLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertCommissionPlanLogic 创建返佣结算方案写入处理器。
func NewUpsertCommissionPlanLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertCommissionPlanLogic {
	return &UpsertCommissionPlanLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertCommissionPlan 校验周期、执行日、时区与发放方式后幂等写入返佣结算方案（支持按受益人+币种覆盖）。
func (l *UpsertCommissionPlanLogic) UpsertCommissionPlan(in *pb.UpsertCommissionPlanReq) (*pb.UpsertCommissionPlanResp, error) {
	if in.BeneficiaryId == 0 {
		return nil, status.Error(codes.InvalidArgument, "beneficiary_id is required")
	}
	ccy := strings.ToUpper(strings.TrimSpace(in.Currency))
	payoutCcy := strings.ToUpper(strings.TrimSpace(in.PayoutCurrency))

	settleTime := strings.TrimSpace(in.SettleTime)
	if settleTime == "" {
		settleTime = "02:00"
	}
	settleTZ := strings.TrimSpace(in.SettleTimezone)
	if settleTZ == "" {
		settleTZ = "UTC"
	}
	settleCycle := in.SettleCycle
	if settleCycle == 0 {
		settleCycle = 3
	}
	payoutMode := in.PayoutMode
	if payoutMode == 0 {
		payoutMode = 1
	}

	minPayout, _, err := parseOptionalNonNegDecimal(in.MinPayoutAmount, "min_payout_amount", money.DBAmountScale)
	if err != nil {
		return nil, err
	}
	if err := kernel.ValidateCommissionPlan(kernel.CommissionPlanSpec{
		BeneficiaryType: int64(in.BeneficiaryType),
		SettleCycle:     int64(settleCycle),
		SettleDay:       in.SettleDay,
		SettleTime:      settleTime,
		SettleTimezone:  settleTZ,
		MinPayoutAmount: minPayout,
		PayoutMode:      int64(payoutMode),
		AutoApprove:     in.AutoApprove,
	}, ccy); err != nil {
		return nil, mapKernelErr(err)
	}

	planStatus := int64(in.Status)
	if planStatus == 0 {
		planStatus = 1
	}
	if planStatus != 1 && planStatus != 2 {
		return nil, status.Error(codes.InvalidArgument, "status must be 1(enabled) or 2(disabled)")
	}
	remark := strings.TrimSpace(in.Remark)
	targetInfo := nullStr(in.PayoutTargetInfo)

	// 按 id 或 (beneficiary_type, beneficiary_id, currency) 查找已有方案，防止重复建单
	var existing *model.TLedgerCommissionPlan
	if in.Id > 0 {
		found, err := l.svcCtx.CommissionPlanModel.FindOne(l.ctx, int64(in.Id))
		if err != nil {
			if errors.Is(err, model.ErrNotFound) || errors.Is(err, sql.ErrNoRows) {
				return nil, status.Errorf(codes.NotFound, "commission plan %d not found", in.Id)
			}
			return nil, status.Errorf(codes.Internal, "query commission plan %d failed: %v", in.Id, err)
		}
		existing = found
	} else {
		found, err := l.svcCtx.CommissionPlanModel.FindOneByBeneficiaryTypeBeneficiaryIdCurrency(
			l.ctx, int64(in.BeneficiaryType), int64(in.BeneficiaryId), ccy,
		)
		if err == nil {
			existing = found
		} else if !errors.Is(err, model.ErrNotFound) && !errors.Is(err, sql.ErrNoRows) {
			return nil, status.Errorf(codes.Internal, "lookup commission plan failed: %v", err)
		}
	}

	var targetID int64
	if existing != nil {
		planCode := strings.TrimSpace(in.PlanCode)
		if planCode == "" {
			planCode = existing.PlanCode
		}
		if _, err := l.svcCtx.DB.ExecCtx(l.ctx,
			`UPDATE t_ledger_commission_plan
			    SET plan_code = ?, beneficiary_type = ?, beneficiary_id = ?, currency = ?,
			        settle_cycle = ?, settle_day = ?, settle_time = ?, settle_timezone = ?,
			        holiday_defer = ?, grace_days = ?, min_payout_amount = ?,
			        deduct_refund = ?, deduct_dispute = ?, payout_mode = ?, auto_approve = ?,
			        payout_currency = ?, payout_target_info = ?, status = ?, remark = ?, updated_by = ?
			  WHERE id = ?`,
			planCode, in.BeneficiaryType, in.BeneficiaryId, ccy,
			settleCycle, in.SettleDay, settleTime, settleTZ,
			boolToInt64(in.HolidayDefer), in.GraceDays, minPayout,
			boolToInt64(in.DeductRefund), boolToInt64(in.DeductDispute), payoutMode, boolToInt64(in.AutoApprove),
			payoutCcy, targetInfo, planStatus, remark, in.OperatorId, existing.Id,
		); err != nil {
			if isMySQLDuplicateErr(err) {
				return nil, status.Errorf(codes.AlreadyExists, "plan_code %q already exists", planCode)
			}
			return nil, status.Errorf(codes.Internal, "update commission plan %d failed: %v", existing.Id, err)
		}
		_ = l.svcCtx.CommissionPlanModel.EvictCache(l.ctx, existing)
		targetID = existing.Id
	} else {
		planCode := strings.TrimSpace(in.PlanCode)
		if planCode == "" {
			planCode = l.svcCtx.IDGen.Next("CP")
		}
		res, err := l.svcCtx.DB.ExecCtx(l.ctx,
			`INSERT INTO t_ledger_commission_plan (
			   plan_code, beneficiary_type, beneficiary_id, currency, settle_cycle, settle_day,
			   settle_time, settle_timezone, holiday_defer, grace_days, min_payout_amount,
			   deduct_refund, deduct_dispute, payout_mode, auto_approve, payout_currency,
			   payout_target_info, status, remark, updated_by
			 ) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			planCode, in.BeneficiaryType, in.BeneficiaryId, ccy, settleCycle, in.SettleDay,
			settleTime, settleTZ, boolToInt64(in.HolidayDefer), in.GraceDays, minPayout,
			boolToInt64(in.DeductRefund), boolToInt64(in.DeductDispute), payoutMode, boolToInt64(in.AutoApprove), payoutCcy,
			targetInfo, planStatus, remark, in.OperatorId,
		)
		if err != nil {
			if isMySQLDuplicateErr(err) {
				return nil, status.Errorf(codes.AlreadyExists, "plan_code or beneficiary currency plan already exists")
			}
			return nil, status.Errorf(codes.Internal, "insert commission plan failed: %v", err)
		}
		targetID, err = res.LastInsertId()
		if err != nil {
			return nil, status.Errorf(codes.Internal, "read inserted commission plan id failed: %v", err)
		}
	}

	var saved model.TLedgerCommissionPlan
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &saved,
		`SELECT id, plan_code, beneficiary_type, beneficiary_id, currency, settle_cycle, settle_day,
		        settle_time, settle_timezone, holiday_defer, grace_days, min_payout_amount,
		        deduct_refund, deduct_dispute, payout_mode, auto_approve, payout_currency,
		        payout_target_info, status, remark, updated_by, created_at, updated_at
		   FROM t_ledger_commission_plan
		  WHERE id = ?`, targetID,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "reload commission plan %d failed: %v", targetID, err)
	}
	_ = l.svcCtx.CommissionPlanModel.EvictCache(l.ctx, &saved)

	return &pb.UpsertCommissionPlanResp{Plan: commissionPlanToPB(&saved)}, nil
}
