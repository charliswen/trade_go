package kernel

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"trade_go/pkg/money"
)

// ValidateHolidayEntry 校验并规范化节假日日历入参（countryCode 允许为空表示国际通用日历，或 2 位 ISO 国家码）。
func ValidateHolidayEntry(countryCode, dateStr string, dayType int64, name string) (*HolidayEntry, error) {
	cc := strings.ToUpper(strings.TrimSpace(countryCode))
	if cc != "" {
		if len(cc) != 2 || cc[0] < 'A' || cc[0] > 'Z' || cc[1] < 'A' || cc[1] > 'Z' {
			return nil, fmt.Errorf("%w: country_code must be empty or 2 ASCII letters", ErrInvalidHoliday)
		}
	}
	ds := strings.TrimSpace(dateStr)
	dt, err := time.Parse("2006-01-02", ds)
	if err != nil {
		return nil, fmt.Errorf("%w: calendar_date must be YYYY-MM-DD", ErrInvalidHoliday)
	}
	if dayType != HolidayTypeOff && dayType != HolidayTypeWorkday {
		return nil, fmt.Errorf("%w: day_type must be 1(off) or 2(workday)", ErrInvalidHoliday)
	}
	cleanName := strings.TrimSpace(name)
	if len([]rune(cleanName)) > 64 {
		return nil, fmt.Errorf("%w: holiday name exceeds 64 characters", ErrInvalidHoliday)
	}
	return &HolidayEntry{
		CountryCode: cc,
		Date:        time.Date(dt.Year(), dt.Month(), dt.Day(), 0, 0, 0, 0, time.UTC),
		DayType:     dayType,
		Name:        cleanName,
	}, nil
}

// IsBusinessDay 判断指定日期在节假日日历覆盖下是否为结算工作日（调休工作日优先，休市次之，否则周一至周五）。
func IsBusinessDay(date time.Time, overrides map[string]int64) bool {
	utcDate := date.UTC()
	if overrides != nil {
		if dayType, ok := overrides[utcDate.Format("2006-01-02")]; ok {
			if dayType == HolidayTypeOff {
				return false
			}
			if dayType == HolidayTypeWorkday {
				return true
			}
		}
	}
	wd := utcDate.Weekday()
	return wd != time.Saturday && wd != time.Sunday
}

// AddBusinessDays 从 start（UTC 日期）起顺延 days 个工作日；若 days <= 0 则原样返回。
func AddBusinessDays(start time.Time, days int, overrides map[string]int64) time.Time {
	cur := start.UTC()
	if days <= 0 {
		return cur
	}
	added := 0
	for added < days {
		cur = cur.AddDate(0, 0, 1)
		if IsBusinessDay(cur, overrides) {
			added++
		}
	}
	return cur
}

// ValidateCommissionRule 校验代理/介绍人按交易方式返佣费率规则参数合法性。
func ValidateCommissionRule(beneficiaryType, bizType, calcMode int64, currency string, rule CommissionRuleInput) error {
	if beneficiaryType != BeneficiaryAgent && beneficiaryType != BeneficiaryReferrer {
		return fmt.Errorf("%w: beneficiary_type must be 1(agent) or 2(referrer)", ErrInvalidCommissionRule)
	}
	if bizType != 1 && bizType != 2 {
		return fmt.Errorf("%w: biz_type must be 1(payin) or 2(payout)", ErrInvalidCommissionRule)
	}
	ccy := strings.TrimSpace(currency)
	if len(ccy) < 2 || len(ccy) > 16 {
		return fmt.Errorf("%w: currency must be 2-16 chars", ErrInvalidCommissionRule)
	}
	if calcMode < CommissionCalcSpread || calcMode > CommissionCalcProfitShare {
		return fmt.Errorf("%w: calc_mode must be 1(spread), 2(rate+fixed), or 3(profit_share)", ErrInvalidCommissionRule)
	}
	one := decimal.NewFromInt(1)
	if rule.BaseFeeRate.IsNegative() || rule.BaseFeeRate.GreaterThanOrEqual(one) {
		return fmt.Errorf("%w: base_fee_rate must be in [0, 1)", ErrInvalidCommissionRule)
	}
	if rule.CommRate.IsNegative() || rule.CommRate.GreaterThanOrEqual(one) {
		return fmt.Errorf("%w: comm_rate must be in [0, 1)", ErrInvalidCommissionRule)
	}
	if rule.BaseFixedFee.IsNegative() || rule.CommFixedAmount.IsNegative() {
		return fmt.Errorf("%w: fixed fee/commission amounts must be non-negative", ErrInvalidCommissionRule)
	}
	if rule.MinCommAmount.IsNegative() || rule.MaxCommAmount.IsNegative() {
		return fmt.Errorf("%w: min/max commission amounts must be non-negative", ErrInvalidCommissionRule)
	}
	if rule.MaxCommAmount.GreaterThan(decimal.Zero) && rule.MinCommAmount.GreaterThan(rule.MaxCommAmount) {
		return fmt.Errorf("%w: min_comm_amount cannot exceed max_comm_amount", ErrInvalidCommissionRule)
	}
	return nil
}

// CalcCommissionAmount 根据合作计佣模式（底价差价 / 比例+固定 / 毛利分成）计算单笔交易佣金并应用保底封顶。
func CalcCommissionAmount(in CommissionCalcInput) (*CommissionCalcResult, error) {
	orderAmt := money.RoundAmount(in.OrderAmount)
	if orderAmt.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: order_amount=%s", ErrInvalidAmount, in.OrderAmount)
	}
	merchantFee := money.RoundAmount(in.MerchantFee)
	if merchantFee.IsNegative() {
		return nil, fmt.Errorf("%w: merchant_fee=%s", ErrInvalidAmount, in.MerchantFee)
	}

	var baseFeeAmt decimal.Decimal
	var commAmt decimal.Decimal
	switch in.Rule.CalcMode {
	case CommissionCalcSpread:
		// 模式1：底价差价 = 商户实收手续费 - (交易额 * 底价比例 + 底价固定费)，倒挂时最低为 0
		baseFeeAmt = money.RoundAmount(orderAmt.Mul(in.Rule.BaseFeeRate).Add(in.Rule.BaseFixedFee))
		commAmt = money.RoundAmount(merchantFee.Sub(baseFeeAmt))
		if commAmt.LessThanOrEqual(decimal.Zero) {
			return &CommissionCalcResult{
				CommissionAmount: decimal.Zero.Round(money.DBAmountScale),
				BaseFeeAmount:    baseFeeAmt,
			}, nil
		}
	case CommissionCalcRateFixed:
		// 模式2：交易额比例 + 单笔固定额
		commAmt = money.RoundAmount(orderAmt.Mul(in.Rule.CommRate).Add(in.Rule.CommFixedAmount))
	case CommissionCalcProfitShare:
		// 模式3：平台毛利分成，毛利为负时佣金为 0
		if in.GrossProfit.LessThanOrEqual(decimal.Zero) {
			return &CommissionCalcResult{
				CommissionAmount: decimal.Zero.Round(money.DBAmountScale),
				BaseFeeAmount:    decimal.Zero.Round(money.DBAmountScale),
			}, nil
		}
		commAmt = money.RoundAmount(in.GrossProfit.Mul(in.Rule.CommRate))
	default:
		return nil, fmt.Errorf("%w: unknown calc_mode=%d", ErrInvalidCommissionRule, in.Rule.CalcMode)
	}

	if in.Rule.MinCommAmount.GreaterThan(decimal.Zero) && commAmt.LessThan(in.Rule.MinCommAmount) {
		commAmt = money.RoundAmount(in.Rule.MinCommAmount)
	}
	if in.Rule.MaxCommAmount.GreaterThan(decimal.Zero) && commAmt.GreaterThan(in.Rule.MaxCommAmount) {
		commAmt = money.RoundAmount(in.Rule.MaxCommAmount)
	}
	if commAmt.IsNegative() {
		commAmt = decimal.Zero.Round(money.DBAmountScale)
	}

	return &CommissionCalcResult{
		CommissionAmount: commAmt,
		BaseFeeAmount:    baseFeeAmt.Round(money.DBAmountScale),
	}, nil
}

// ValidateCommissionPlan 校验代理/介绍人定时返佣结算方案的周期、执行日、时区及门槛合规性。
func ValidateCommissionPlan(spec CommissionPlanSpec, currency string) error {
	if spec.BeneficiaryType != BeneficiaryAgent && spec.BeneficiaryType != BeneficiaryReferrer {
		return fmt.Errorf("%w: beneficiary_type must be 1(agent) or 2(referrer)", ErrInvalidCommissionPlan)
	}
	ccy := strings.TrimSpace(currency)
	if len(ccy) < 2 || len(ccy) > 16 {
		return fmt.Errorf("%w: currency must be 2-16 chars", ErrInvalidCommissionPlan)
	}
	if spec.SettleCycle < 1 || spec.SettleCycle > 5 {
		return fmt.Errorf("%w: settle_cycle must be in [1, 5]", ErrInvalidCommissionPlan)
	}
	switch spec.SettleCycle {
	case 1, 2:
		if spec.SettleDay != 0 {
			return fmt.Errorf("%w: settle_day must be 0 for realtime or daily settle_cycle", ErrInvalidCommissionPlan)
		}
	case 3, 4:
		if spec.SettleDay < 1 || spec.SettleDay > 7 {
			return fmt.Errorf("%w: settle_day must be in [1, 7] for weekly/biweekly cycle", ErrInvalidCommissionPlan)
		}
	case 5:
		if spec.SettleDay < 1 || spec.SettleDay > 28 {
			return fmt.Errorf("%w: settle_day must be in [1, 28] for monthly cycle", ErrInvalidCommissionPlan)
		}
	}

	st := strings.TrimSpace(spec.SettleTime)
	if !hhmmPattern.MatchString(st) {
		return fmt.Errorf("%w: settle_time must match HH:mm", ErrInvalidCommissionPlan)
	}
	tz := strings.TrimSpace(spec.SettleTimezone)
	if tz == "" {
		return fmt.Errorf("%w: settle_timezone is required", ErrInvalidCommissionPlan)
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return fmt.Errorf("%w: invalid timezone %q: %v", ErrInvalidCommissionPlan, tz, err)
	}
	if spec.MinPayoutAmount.IsNegative() {
		return fmt.Errorf("%w: min_payout_amount must be non-negative", ErrInvalidCommissionPlan)
	}
	if spec.PayoutMode != 1 && spec.PayoutMode != 2 {
		return fmt.Errorf("%w: payout_mode must be 1(balance) or 2(offline/USDT)", ErrInvalidCommissionPlan)
	}
	if spec.AutoApprove && spec.PayoutMode != 1 {
		return fmt.Errorf("%w: auto_approve is only allowed when payout_mode=1", ErrInvalidCommissionPlan)
	}
	return nil
}

// CalcStatementNetPayable 计算周期返佣结算单净应付额并判定是否因未达起付门槛/净额为负而滚存下期。
func CalcStatementNetPayable(in StatementSummaryInput) (*StatementSummaryResult, error) {
	if in.MinPayoutThreshold.IsNegative() {
		return nil, fmt.Errorf("%w: min_payout_threshold=%s", ErrInvalidAmount, in.MinPayoutThreshold)
	}
	if in.Clawback.IsNegative() {
		return nil, fmt.Errorf("%w: clawback=%s must be non-negative", ErrInvalidAmount, in.Clawback)
	}
	net := money.RoundAmount(in.CarryOverIn.Add(in.GrossComm).Sub(in.Clawback).Add(in.ManualAdjust))
	threshold := money.RoundAmount(in.MinPayoutThreshold)

	if net.LessThanOrEqual(decimal.Zero) || (threshold.GreaterThan(decimal.Zero) && net.LessThan(threshold)) {
		return &StatementSummaryResult{
			NetPayable:      net,
			CarryOverOut:    net,
			PayoutAmount:    decimal.Zero.Round(money.DBAmountScale),
			ShouldCarryOver: true,
			InitialStatus:   StatementStatusCarryOver,
		}, nil
	}
	return &StatementSummaryResult{
		NetPayable:      net,
		CarryOverOut:    decimal.Zero.Round(money.DBAmountScale),
		PayoutAmount:    net,
		ShouldCarryOver: false,
		InitialStatus:   StatementStatusPending,
	}, nil
}

// PlanCommissionPayout 生成返佣结算单发放至代理/介绍人托管可用余额的双边复式记账计划。
func PlanCommissionPayout(in CommissionPayoutInput) (*OpsPlan, error) {
	amt := money.RoundAmount(in.PayoutAmount)
	if amt.LessThanOrEqual(decimal.Zero) {
		return nil, fmt.Errorf("%w: payout_amount=%s", ErrInvalidAmount, in.PayoutAmount)
	}
	if in.BeneficiaryAccount.Status == AccountStatusFreezeAll || in.BeneficiaryAccount.Status == AccountStatusClosed {
		return nil, fmt.Errorf("%w: beneficiary account status=%d", ErrAccountRestricted, in.BeneficiaryAccount.Status)
	}
	if !strings.EqualFold(strings.TrimSpace(in.BeneficiaryAccount.Currency), strings.TrimSpace(in.CommPayableAccount.Currency)) {
		return nil, fmt.Errorf("%w: beneficiary=%s payable=%s", ErrCurrencyMismatch, in.BeneficiaryAccount.Currency, in.CommPayableAccount.Currency)
	}

	book := newLedgerBook(in.BeneficiaryAccount, in.CommPayableAccount)
	if err := book.post(in.CommPayableAccount.ID, PoolAvailable, DirDebit, BizCommissionPayout, in.StatementNo, amt, "平台应付返佣科目出账发放"); err != nil {
		return nil, err
	}
	if err := book.post(in.BeneficiaryAccount.ID, PoolAvailable, DirCredit, BizCommissionPayout, in.StatementNo, amt, "返佣周期结算单发放至托管可用余额"); err != nil {
		return nil, err
	}
	if err := VerifyBalanced(book.entries); err != nil {
		return nil, err
	}
	return &OpsPlan{
		BizType:      BizCommissionPayout,
		Deltas:       book.deltas,
		Entries:      book.entries,
		AfterPrimary: *book.accounts[in.BeneficiaryAccount.ID],
		AfterCounter: *book.accounts[in.CommPayableAccount.ID],
	}, nil
}

// NormalizeNagerHolidays 将 Nager.Date 返回的原始节假日列表清洗、过滤地方假日、同日合并去重并按 64 字符安全截断，
// 返回按日期升序排列、可直接写入 t_holiday_calendar 的标准节假日条目。
func NormalizeNagerHolidays(countryCode string, year int, items []NagerHolidayItem, includeRegional bool) ([]*HolidayEntry, error) {
	cc := strings.ToUpper(strings.TrimSpace(countryCode))
	if len(cc) != 2 || cc[0] < 'A' || cc[0] > 'Z' || cc[1] < 'A' || cc[1] > 'Z' {
		return nil, fmt.Errorf("%w: country_code must be 2 ASCII letters for Nager.Date sync", ErrInvalidHoliday)
	}
	if year < 2000 || year > 2100 {
		return nil, fmt.Errorf("%w: year %d must be in [2000, 2100]", ErrInvalidHoliday, year)
	}

	type dayAgg struct {
		date  time.Time
		names []string
		seen  map[string]struct{}
	}
	byDate := make(map[string]*dayAgg)

	for _, item := range items {
		if !includeRegional && !item.Global {
			continue
		}
		ds := strings.TrimSpace(item.Date)
		dt, err := time.Parse("2006-01-02", ds)
		if err != nil || dt.Year() != year {
			continue
		}
		label := strings.TrimSpace(item.Name)
		if label == "" {
			label = strings.TrimSpace(item.LocalName)
		}
		agg, ok := byDate[ds]
		if !ok {
			agg = &dayAgg{
				date: time.Date(dt.Year(), dt.Month(), dt.Day(), 0, 0, 0, 0, time.UTC),
				seen: make(map[string]struct{}),
			}
			byDate[ds] = agg
		}
		if label != "" {
			if _, dup := agg.seen[label]; !dup {
				agg.seen[label] = struct{}{}
				agg.names = append(agg.names, label)
			}
		}
	}

	keys := make([]string, 0, len(byDate))
	for k := range byDate {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	out := make([]*HolidayEntry, 0, len(keys))
	for _, k := range keys {
		agg := byDate[k]
		merged := strings.Join(agg.names, " / ")
		runes := []rune(merged)
		if len(runes) > 64 {
			merged = string(runes[:64])
		}
		out = append(out, &HolidayEntry{
			CountryCode: cc,
			Date:        agg.date,
			DayType:     HolidayTypeOff,
			Name:        merged,
		})
	}
	return out, nil
}
