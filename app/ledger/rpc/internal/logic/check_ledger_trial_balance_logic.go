package logic

import (
	"context"
	"sort"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
	"trade_go/pkg/money"
)

// CheckLedgerTrialBalanceLogic 按币种聚合全平台账户六池余额，实时核验复式总账全局净守恒（非预支池总和恒等于 0）。
type CheckLedgerTrialBalanceLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCheckLedgerTrialBalanceLogic 创建总账试算平衡核验处理器。
func NewCheckLedgerTrialBalanceLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CheckLedgerTrialBalanceLogic {
	return &CheckLedgerTrialBalanceLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CheckLedgerTrialBalance 汇总商户/代理/介绍人及平台各科目户余额，校验单币种及全局总账是否严格平衡。
func (l *CheckLedgerTrialBalanceLogic) CheckLedgerTrialBalance(in *pb.CheckLedgerTrialBalanceReq) (*pb.CheckLedgerTrialBalanceResp, error) {
	ccyFilter := strings.ToUpper(strings.TrimSpace(in.GetCurrency()))
	var rows []struct {
		OwnerType             int64           `db:"owner_type"`
		AccountSubType        string          `db:"account_sub_type"`
		Currency              string          `db:"currency"`
		Cnt                   uint64          `db:"cnt"`
		AvailableBalance      decimal.Decimal `db:"available_balance"`
		PendingBalance        decimal.Decimal `db:"pending_balance"`
		FrozenBalance         decimal.Decimal `db:"frozen_balance"`
		RollingReserveBalance decimal.Decimal `db:"rolling_reserve_balance"`
		FixedReserveBalance   decimal.Decimal `db:"fixed_reserve_balance"`
		AdvanceBalance        decimal.Decimal `db:"advance_balance"`
	}

	var err error
	if ccyFilter != "" {
		err = l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows,
			`SELECT owner_type, account_sub_type, currency, COUNT(*) AS cnt,
			        COALESCE(SUM(available_balance), 0)       AS available_balance,
			        COALESCE(SUM(pending_balance), 0)         AS pending_balance,
			        COALESCE(SUM(frozen_balance), 0)          AS frozen_balance,
			        COALESCE(SUM(rolling_reserve_balance), 0) AS rolling_reserve_balance,
			        COALESCE(SUM(fixed_reserve_balance), 0)   AS fixed_reserve_balance,
			        COALESCE(SUM(advance_balance), 0)         AS advance_balance
			   FROM t_account
			  WHERE currency = ?
			  GROUP BY owner_type, account_sub_type, currency`, ccyFilter,
		)
	} else {
		err = l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows,
			`SELECT owner_type, account_sub_type, currency, COUNT(*) AS cnt,
			        COALESCE(SUM(available_balance), 0)       AS available_balance,
			        COALESCE(SUM(pending_balance), 0)         AS pending_balance,
			        COALESCE(SUM(frozen_balance), 0)          AS frozen_balance,
			        COALESCE(SUM(rolling_reserve_balance), 0) AS rolling_reserve_balance,
			        COALESCE(SUM(fixed_reserve_balance), 0)   AS fixed_reserve_balance,
			        COALESCE(SUM(advance_balance), 0)         AS advance_balance
			   FROM t_account
			  GROUP BY owner_type, account_sub_type, currency`,
		)
	}
	if err != nil {
		return nil, status.Errorf(codes.Internal, "query trial balance failed: %v", err)
	}

	type accAgg struct {
		count               uint64
		merchantAvailable   decimal.Decimal
		merchantPending     decimal.Decimal
		merchantFrozen      decimal.Decimal
		merchantRolling     decimal.Decimal
		merchantFixed       decimal.Decimal
		merchantAdvance     decimal.Decimal
		platformClearing    decimal.Decimal
		platformFee         decimal.Decimal
		platformAdvance     decimal.Decimal
		platformCommPayable decimal.Decimal
		netCustody          decimal.Decimal
	}

	byCurrency := make(map[string]*accAgg)
	for _, r := range rows {
		ccy := strings.ToUpper(strings.TrimSpace(r.Currency))
		agg, ok := byCurrency[ccy]
		if !ok {
			agg = &accAgg{}
			byCurrency[ccy] = agg
		}
		agg.count += r.Cnt
		// 复式守恒：所有账户的非预支 5 池合计必须严格为 0
		rowCustody := r.AvailableBalance.
			Add(r.PendingBalance).
			Add(r.FrozenBalance).
			Add(r.RollingReserveBalance).
			Add(r.FixedReserveBalance)
		agg.netCustody = money.RoundAmount(agg.netCustody.Add(rowCustody))

		if r.OwnerType == kernel.OwnerPlatform {
			switch r.AccountSubType {
			case kernel.SubTypePlatformClearing:
				agg.platformClearing = money.RoundAmount(agg.platformClearing.Add(r.AvailableBalance))
			case kernel.SubTypePlatformFee:
				agg.platformFee = money.RoundAmount(agg.platformFee.Add(r.AvailableBalance))
			case kernel.SubTypePlatformAdvance:
				agg.platformAdvance = money.RoundAmount(agg.platformAdvance.Add(r.AvailableBalance))
			case kernel.SubTypePlatformCommPayable:
				agg.platformCommPayable = money.RoundAmount(agg.platformCommPayable.Add(r.AvailableBalance))
			}
		} else {
			agg.merchantAvailable = money.RoundAmount(agg.merchantAvailable.Add(r.AvailableBalance))
			agg.merchantPending = money.RoundAmount(agg.merchantPending.Add(r.PendingBalance))
			agg.merchantFrozen = money.RoundAmount(agg.merchantFrozen.Add(r.FrozenBalance))
			agg.merchantRolling = money.RoundAmount(agg.merchantRolling.Add(r.RollingReserveBalance))
			agg.merchantFixed = money.RoundAmount(agg.merchantFixed.Add(r.FixedReserveBalance))
			agg.merchantAdvance = money.RoundAmount(agg.merchantAdvance.Add(r.AdvanceBalance))
		}
	}

	ccys := make([]string, 0, len(byCurrency))
	for ccy := range byCurrency {
		ccys = append(ccys, ccy)
	}
	sort.Strings(ccys)

	allBalanced := true
	items := make([]*pb.CurrencyTrialBalanceItem, 0, len(ccys))
	for _, ccy := range ccys {
		agg := byCurrency[ccy]
		bal := agg.netCustody.IsZero()
		if !bal {
			allBalanced = false
		}
		items = append(items, &pb.CurrencyTrialBalanceItem{
			Currency:               ccy,
			AccountCount:           agg.count,
			MerchantAvailable:      agg.merchantAvailable.StringFixed(money.DBAmountScale),
			MerchantPending:        agg.merchantPending.StringFixed(money.DBAmountScale),
			MerchantFrozen:         agg.merchantFrozen.StringFixed(money.DBAmountScale),
			MerchantRollingReserve: agg.merchantRolling.StringFixed(money.DBAmountScale),
			MerchantFixedReserve:   agg.merchantFixed.StringFixed(money.DBAmountScale),
			MerchantAdvance:        agg.merchantAdvance.StringFixed(money.DBAmountScale),
			PlatformClearing:       agg.platformClearing.StringFixed(money.DBAmountScale),
			PlatformFee:            agg.platformFee.StringFixed(money.DBAmountScale),
			PlatformAdvance:        agg.platformAdvance.StringFixed(money.DBAmountScale),
			PlatformCommPayable:    agg.platformCommPayable.StringFixed(money.DBAmountScale),
			NetCustodySum:          agg.netCustody.StringFixed(money.DBAmountScale),
			Balanced:               bal,
		})
	}

	return &pb.CheckLedgerTrialBalanceResp{
		CheckedAt:   time.Now().UTC().Format(time.RFC3339),
		AllBalanced: allBalanced,
		Items:       items,
	}, nil
}
