package logic

import (
	"database/sql"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/pb"
	"trade_go/pkg/money"
)

func parseOptionalSignedDecimal(raw, field string, scale int32) (decimal.Decimal, bool, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return decimal.Zero, false, nil
	}
	d, err := money.Parse(trimmed)
	if err != nil {
		return decimal.Zero, false, status.Errorf(codes.InvalidArgument, "invalid %s %q: %v", field, raw, err)
	}
	return d.Round(scale), true, nil
}

func parseOptionalRFC3339(raw, field string) (sql.NullTime, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return sql.NullTime{}, nil
	}
	t, err := time.Parse(time.RFC3339, trimmed)
	if err != nil {
		return sql.NullTime{}, status.Errorf(codes.InvalidArgument, "invalid %s %q: expected RFC3339", field, raw)
	}
	return sql.NullTime{Time: t.UTC(), Valid: true}, nil
}

func parseRequiredDate(raw, field string) (time.Time, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return time.Time{}, status.Errorf(codes.InvalidArgument, "%s is required (YYYY-MM-DD)", field)
	}
	t, err := time.Parse("2006-01-02", trimmed)
	if err != nil {
		return time.Time{}, status.Errorf(codes.InvalidArgument, "invalid %s %q: expected YYYY-MM-DD", field, raw)
	}
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC), nil
}

// beneficiaryToOwnerType 将返佣受益人类型（1:代理; 2:介绍人）映射为托管账户 owner_type（2:代理; 4:介绍人）。
func beneficiaryToOwnerType(beneficiaryType int64) (int64, error) {
	switch beneficiaryType {
	case kernel.BeneficiaryAgent:
		return kernel.OwnerAgent, nil
	case kernel.BeneficiaryReferrer:
		return kernel.OwnerReferrer, nil
	default:
		return 0, status.Errorf(codes.InvalidArgument, "invalid beneficiary_type %d", beneficiaryType)
	}
}

func holidayToPB(r *model.THolidayCalendar) *pb.HolidayInfo {
	if r == nil {
		return nil
	}
	return &pb.HolidayInfo{
		Id:           uint64(r.Id),
		CountryCode:  r.CountryCode,
		CalendarDate: r.CalendarDate.UTC().Format("2006-01-02"),
		DayType:      int32(r.DayType),
		Name:         r.Name,
		CreatedAt:    formatTime(r.CreatedAt),
	}
}

func commissionRuleToPB(r *model.TLedgerCommissionRule) *pb.CommissionRuleInfo {
	if r == nil {
		return nil
	}
	return &pb.CommissionRuleInfo{
		Id:              uint64(r.Id),
		RuleCode:        r.RuleCode,
		BeneficiaryType: int32(r.BeneficiaryType),
		BeneficiaryId:   uint64(r.BeneficiaryId),
		MerchantId:      uint64(r.MerchantId),
		BizType:         int32(r.BizType),
		MethodCode:      r.MethodCode,
		CountryCode:     r.CountryCode,
		Currency:        r.Currency,
		CalcMode:        int32(r.CalcMode),
		BaseFeeRate:     r.BaseFeeRate.StringFixed(money.DBRateScale),
		BaseFixedFee:    r.BaseFixedFee.StringFixed(money.DBAmountScale),
		CommRate:        r.CommRate.StringFixed(money.DBRateScale),
		CommFixedAmount: r.CommFixedAmount.StringFixed(money.DBAmountScale),
		MinCommAmount:   r.MinCommAmount.StringFixed(money.DBAmountScale),
		MaxCommAmount:   r.MaxCommAmount.StringFixed(money.DBAmountScale),
		Priority:        int32(r.Priority),
		EffectiveAt:     formatNullTime(r.EffectiveAt),
		ExpireAt:        formatNullTime(r.ExpireAt),
		Status:          int32(r.Status),
		Remark:          r.Remark,
		CreatedBy:       uint64(r.CreatedBy),
		UpdatedBy:       uint64(r.UpdatedBy),
		CreatedAt:       formatTime(r.CreatedAt),
		UpdatedAt:       formatTime(r.UpdatedAt),
	}
}

func commissionPlanToPB(r *model.TLedgerCommissionPlan) *pb.CommissionPlanInfo {
	if r == nil {
		return nil
	}
	return &pb.CommissionPlanInfo{
		Id:               uint64(r.Id),
		PlanCode:         r.PlanCode,
		BeneficiaryType:  int32(r.BeneficiaryType),
		BeneficiaryId:    uint64(r.BeneficiaryId),
		Currency:         r.Currency,
		SettleCycle:      int32(r.SettleCycle),
		SettleDay:        uint32(r.SettleDay),
		SettleTime:       r.SettleTime,
		SettleTimezone:   r.SettleTimezone,
		HolidayDefer:     r.HolidayDefer != 0,
		GraceDays:        uint32(r.GraceDays),
		MinPayoutAmount:  r.MinPayoutAmount.StringFixed(money.DBAmountScale),
		DeductRefund:     r.DeductRefund != 0,
		DeductDispute:    r.DeductDispute != 0,
		PayoutMode:       int32(r.PayoutMode),
		AutoApprove:      r.AutoApprove != 0,
		PayoutCurrency:   r.PayoutCurrency,
		PayoutTargetInfo: nullableString(r.PayoutTargetInfo),
		Status:           int32(r.Status),
		Remark:           r.Remark,
		UpdatedBy:        uint64(r.UpdatedBy),
		CreatedAt:        formatTime(r.CreatedAt),
		UpdatedAt:        formatTime(r.UpdatedAt),
	}
}

func commissionToPB(r *model.TLedgerCommission) *pb.CommissionRecordInfo {
	if r == nil {
		return nil
	}
	return &pb.CommissionRecordInfo{
		Id:               uint64(r.Id),
		CommissionNo:     r.CommissionNo,
		BeneficiaryType:  int32(r.BeneficiaryType),
		AgentId:          uint64(r.AgentId),
		MerchantId:       uint64(r.MerchantId),
		BizType:          r.BizType,
		BizNo:            r.BizNo,
		EntryType:        int32(r.EntryType),
		MethodCode:       r.MethodCode,
		CalcMode:         int32(r.CalcMode),
		RuleId:           uint64(r.RuleId),
		Currency:         r.Currency,
		OrderAmount:      r.OrderAmount.StringFixed(money.DBAmountScale),
		MerchantFee:      r.MerchantFee.StringFixed(money.DBAmountScale),
		BaseFeeAmount:    r.BaseFeeAmount.StringFixed(money.DBAmountScale),
		CommissionRate:   r.CommissionRate.StringFixed(money.DBRateScale),
		CommFixedAmount:  r.CommFixedAmount.StringFixed(money.DBAmountScale),
		CommissionAmount: r.CommissionAmount.StringFixed(money.DBAmountScale),
		Status:           int32(r.Status),
		StatementNo:      r.StatementNo,
		JournalNo:        r.JournalNo,
		SettledAt:        formatNullTime(r.SettledAt),
		CreatedAt:        formatTime(r.CreatedAt),
	}
}

var statementSelectCols = []string{
	"id", "statement_no", "plan_id", "beneficiary_type", "beneficiary_id",
	"settle_cycle", "period_key", "period_start_at", "period_end_at", "currency",
	"trade_count", "clawback_count", "carry_over_in_amount", "gross_comm_amount",
	"clawback_amount", "manual_adjust_amount", "net_payable_amount",
	"min_payout_threshold", "carry_over_out_amount", "payout_mode",
	"payout_currency", "fx_rate", "payout_amount", "payout_target_info",
	"voucher_url", "journal_no", "status", "reviewer_id", "reviewed_at",
	"paid_by", "paid_at", "remark", "created_at", "updated_at",
}

func commissionStatementToPB(r *model.TLedgerCommissionStatement) *pb.CommissionStatementInfo {
	if r == nil {
		return nil
	}
	return &pb.CommissionStatementInfo{
		Id:                 uint64(r.Id),
		StatementNo:        r.StatementNo,
		PlanId:             uint64(r.PlanId),
		BeneficiaryType:    int32(r.BeneficiaryType),
		BeneficiaryId:      uint64(r.BeneficiaryId),
		SettleCycle:        int32(r.SettleCycle),
		PeriodKey:          r.PeriodKey,
		PeriodStartAt:      formatTime(r.PeriodStartAt),
		PeriodEndAt:        formatTime(r.PeriodEndAt),
		Currency:           r.Currency,
		TradeCount:         uint32(r.TradeCount),
		ClawbackCount:      uint32(r.ClawbackCount),
		CarryOverInAmount:  r.CarryOverInAmount.StringFixed(money.DBAmountScale),
		GrossCommAmount:    r.GrossCommAmount.StringFixed(money.DBAmountScale),
		ClawbackAmount:     r.ClawbackAmount.StringFixed(money.DBAmountScale),
		ManualAdjustAmount: r.ManualAdjustAmount.StringFixed(money.DBAmountScale),
		NetPayableAmount:   r.NetPayableAmount.StringFixed(money.DBAmountScale),
		MinPayoutThreshold: r.MinPayoutThreshold.StringFixed(money.DBAmountScale),
		CarryOverOutAmount: r.CarryOverOutAmount.StringFixed(money.DBAmountScale),
		PayoutMode:         int32(r.PayoutMode),
		PayoutCurrency:     r.PayoutCurrency,
		FxRate:             r.FxRate.StringFixed(money.DBRateScale),
		PayoutAmount:       r.PayoutAmount.StringFixed(money.DBAmountScale),
		PayoutTargetInfo:   nullableString(r.PayoutTargetInfo),
		VoucherUrl:         r.VoucherUrl,
		JournalNo:          r.JournalNo,
		Status:             int32(r.Status),
		ReviewerId:         uint64(r.ReviewerId),
		ReviewedAt:         formatNullTime(r.ReviewedAt),
		PaidBy:             uint64(r.PaidBy),
		PaidAt:             formatNullTime(r.PaidAt),
		Remark:             r.Remark,
		CreatedAt:          formatTime(r.CreatedAt),
		UpdatedAt:          formatTime(r.UpdatedAt),
	}
}

func reconcileBatchToPB(r *model.TLedgerReconcileBatch) *pb.ReconcileBatchInfo {
	if r == nil {
		return nil
	}
	return &pb.ReconcileBatchInfo{
		Id:               uint64(r.Id),
		BatchNo:          r.BatchNo,
		ChannelCode:      r.ChannelCode,
		ReconcileDate:    r.ReconcileDate.UTC().Format("2006-01-02"),
		BizType:          r.BizType,
		Currency:         r.Currency,
		LocalCount:       uint32(r.LocalCount),
		LocalAmount:      r.LocalAmount.StringFixed(money.DBAmountScale),
		ChannelCount:     uint32(r.ChannelCount),
		ChannelAmount:    r.ChannelAmount.StringFixed(money.DBAmountScale),
		ChannelFeeAmount: r.ChannelFeeAmount.StringFixed(money.DBAmountScale),
		DiffCount:        uint32(r.DiffCount),
		Status:           int32(r.Status),
		BillFileKey:      r.BillFileKey,
		ErrorMsg:         r.ErrorMsg,
		CreatedAt:        formatTime(r.CreatedAt),
		UpdatedAt:        formatTime(r.UpdatedAt),
	}
}

func reconcileDiffToPB(r *model.TLedgerReconcileDiff) *pb.ReconcileDiffInfo {
	if r == nil {
		return nil
	}
	return &pb.ReconcileDiffInfo{
		Id:             uint64(r.Id),
		DiffNo:         r.DiffNo,
		BatchNo:        r.BatchNo,
		ChannelCode:    r.ChannelCode,
		ReconcileDate:  r.ReconcileDate.UTC().Format("2006-01-02"),
		BizType:        r.BizType,
		Currency:       r.Currency,
		OrderNo:        r.OrderNo,
		ChannelOrderNo: r.ChannelOrderNo,
		DiffType:       int32(r.DiffType),
		LocalAmount:    r.LocalAmount.StringFixed(money.DBAmountScale),
		ChannelAmount:  r.ChannelAmount.StringFixed(money.DBAmountScale),
		LocalStatus:    r.LocalStatus,
		ChannelStatus:  r.ChannelStatus,
		HandleStatus:   int32(r.HandleStatus),
		AdjustNo:       r.AdjustNo,
		HandlerId:      uint64(r.HandlerId),
		HandledAt:      formatNullTime(r.HandledAt),
		Remark:         r.Remark,
		CreatedAt:      formatTime(r.CreatedAt),
		UpdatedAt:      formatTime(r.UpdatedAt),
	}
}
