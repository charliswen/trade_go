package logic

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
)

// RunDueCommissionStatementsLogic 按启用中的周期返佣结算方案（日结/周结/双周结/月结，含宽限期 grace_days 与节假日顺延 holiday_defer）
// 自动扫描已到达出单日的账期并批量生成返佣周期结算单。
type RunDueCommissionStatementsLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewRunDueCommissionStatementsLogic 创建周期返佣自动出账单处理器。
func NewRunDueCommissionStatementsLogic(ctx context.Context, svcCtx *svc.ServiceContext) *RunDueCommissionStatementsLogic {
	return &RunDueCommissionStatementsLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// DueCommissionPeriod 表示某结算方案在指定基准日下已闭合且到期可出单的账期窗口。
type DueCommissionPeriod struct {
	PeriodKey string
	StartAt   time.Time
	EndAt     time.Time
	DueDate   time.Time
}

// ComputeDueCommissionPeriod 计算指定结算方案在 asOfUTC 日期是否已到出单日（考虑 grace_days 宽限期与 holiday_defer 节假日顺延）。
// 支持 settle_cycle: 2=日结, 3=周结(周一至周日), 4=双周结(1-15日 / 16-月末), 5=月结(自然月)。
func ComputeDueCommissionPeriod(settleCycle int64, graceDays uint32, holidayDefer bool, asOfUTC time.Time, holidayOverrides map[string]int64) (DueCommissionPeriod, bool) {
	today := time.Date(asOfUTC.UTC().Year(), asOfUTC.UTC().Month(), asOfUTC.UTC().Day(), 0, 0, 0, 0, time.UTC)

	var (
		start, end time.Time
		periodKey  string
	)
	switch settleCycle {
	case 2: // 日结：上一自然日 [D-1, D)
		end = today
		start = today.AddDate(0, 0, -1)
		periodKey = start.Format("2006-01-02")
	case 3: // 周结：上一个完整自然周（周一 00:00 至 本周一 00:00）
		wd := int(today.Weekday())
		if wd == 0 {
			wd = 7 // Sunday -> 7
		}
		thisMonday := today.AddDate(0, 0, -(wd - 1))
		end = thisMonday
		start = thisMonday.AddDate(0, 0, -7)
		isoYear, isoWeek := start.ISOWeek()
		periodKey = fmt.Sprintf("%04d-W%02d", isoYear, isoWeek)
	case 4: // 双周结：上半月 [1日, 16日) 或 上月下半月 [16日, 本月1日)
		firstOfMonth := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
		if today.Day() >= 16 {
			start = firstOfMonth
			end = firstOfMonth.AddDate(0, 0, 15)
			periodKey = fmt.Sprintf("%s-H1", start.Format("2006-01"))
		} else {
			prevMonthFirst := firstOfMonth.AddDate(0, -1, 0)
			start = prevMonthFirst.AddDate(0, 0, 15)
			end = firstOfMonth
			periodKey = fmt.Sprintf("%s-H2", prevMonthFirst.Format("2006-01"))
		}
	case 5: // 月结：上一个完整自然月
		firstOfMonth := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, time.UTC)
		start = firstOfMonth.AddDate(0, -1, 0)
		end = firstOfMonth
		periodKey = start.Format("2006-01")
	default:
		return DueCommissionPeriod{}, false
	}

	dueDate := end.AddDate(0, 0, int(graceDays))
	if holidayDefer {
		for !kernel.IsBusinessDay(dueDate, holidayOverrides) {
			dueDate = dueDate.AddDate(0, 0, 1)
		}
	}
	if today.Before(dueDate) {
		return DueCommissionPeriod{}, false
	}
	return DueCommissionPeriod{
		PeriodKey: periodKey,
		StartAt:   start,
		EndAt:     end,
		DueDate:   dueDate,
	}, true
}

// RunDueCommissionStatements 批量扫描启用中的周期返佣方案并自动生成到期结算单。
func (l *RunDueCommissionStatementsLogic) RunDueCommissionStatements(in *pb.RunDueCommissionStatementsReq) (*pb.RunDueCommissionStatementsResp, error) {
	limit := int(in.GetLimit())
	if limit <= 0 {
		limit = 100
	}
	if limit > 500 {
		limit = 500
	}

	asOf := time.Now().UTC()
	if raw := strings.TrimSpace(in.GetAsOfDate()); raw != "" {
		parsed, err := time.Parse("2006-01-02", raw)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, "as_of_date must be YYYY-MM-DD")
		}
		asOf = parsed.UTC()
	}

	var plans []model.TLedgerCommissionPlan
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &plans,
		`SELECT id, plan_code, beneficiary_type, beneficiary_id, currency, settle_cycle, settle_day,
		        settle_time, settle_timezone, holiday_defer, grace_days, min_payout_amount,
		        deduct_refund, deduct_dispute, payout_mode, auto_approve, payout_currency,
		        payout_target_info, status, remark, updated_by, created_at, updated_at
		   FROM t_ledger_commission_plan
		  WHERE status = 1 AND settle_cycle IN (2, 3, 4, 5)
		  ORDER BY id ASC
		  LIMIT ?`, limit,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "query active commission plans failed: %v", err)
	}

	var generated, skipped, failed uint32
	var stmtNos []string
	genLogic := NewGenerateCommissionStatementLogic(l.ctx, l.svcCtx)

	for _, p := range plans {
		var overrides map[string]int64
		if p.HolidayDefer != 0 {
			overrides, _ = loadHolidayOverridesTx(l.ctx, l.svcCtx.DB, currencyDefaultCountry(p.Currency), asOf.AddDate(0, -1, -15), asOf.AddDate(0, 0, 30))
		}
		due, ok := ComputeDueCommissionPeriod(p.SettleCycle, uint32(p.GraceDays), p.HolidayDefer != 0, asOf, overrides)
		if !ok {
			skipped++
			continue
		}

		// 若该受益人该账期已有结算单则幂等跳过
		var exists int64
		if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &exists,
			`SELECT COUNT(*) FROM t_ledger_commission_statement
			  WHERE beneficiary_type = ? AND beneficiary_id = ? AND period_key = ? AND currency = ?`,
			p.BeneficiaryType, p.BeneficiaryId, due.PeriodKey, p.Currency,
		); err != nil {
			failed++
			continue
		}
		if exists > 0 {
			skipped++
			continue
		}

		// 仅有待结算分润或存在上期滚存结余时才出账单，避免生成全零空账单
		var commCnt int64
		_ = l.svcCtx.DB.QueryRowCtx(l.ctx, &commCnt,
			`SELECT COUNT(*) FROM t_ledger_commission
			  WHERE beneficiary_type = ? AND agent_id = ? AND currency = ?
			    AND status = 1 AND created_at >= ? AND created_at < ?`,
			p.BeneficiaryType, p.BeneficiaryId, p.Currency, due.StartAt, due.EndAt,
		)
		var carryCnt int64
		if commCnt == 0 {
			_ = l.svcCtx.DB.QueryRowCtx(l.ctx, &carryCnt,
				`SELECT COUNT(*) FROM t_ledger_commission_statement
				  WHERE beneficiary_type = ? AND beneficiary_id = ? AND currency = ? AND status = 4`,
				p.BeneficiaryType, p.BeneficiaryId, p.Currency,
			)
		}
		if commCnt == 0 && carryCnt == 0 {
			skipped++
			continue
		}

		resp, err := genLogic.GenerateCommissionStatement(&pb.GenerateCommissionStatementReq{
			BeneficiaryType: int32(p.BeneficiaryType),
			BeneficiaryId:   uint64(p.BeneficiaryId),
			Currency:        p.Currency,
			PeriodKey:       due.PeriodKey,
			PeriodStartAt:   due.StartAt.Format(time.RFC3339),
			PeriodEndAt:     due.EndAt.Format(time.RFC3339),
			Remark:          "auto generated by scheduled commission runner",
			OperatorId:      0,
		})
		if err != nil {
			if status.Code(err) == codes.AlreadyExists {
				skipped++
			} else {
				failed++
				l.Errorf("auto generate commission statement plan=%s period=%s failed: %v", p.PlanCode, due.PeriodKey, err)
			}
			continue
		}
		generated++
		if resp != nil && resp.Statement != nil {
			stmtNos = append(stmtNos, resp.Statement.StatementNo)
		}
	}

	return &pb.RunDueCommissionStatementsResp{
		GeneratedCount: generated,
		SkippedCount:   skipped,
		FailedCount:    failed,
		StatementNos:   stmtNos,
	}, nil
}
