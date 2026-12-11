package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
	merchantpb "trade_go/app/merchant/rpc/pb"
	"trade_go/pkg/idgen"
	"trade_go/pkg/money"
	"trade_go/pkg/outbox"
)

// CreateWithdrawOrderLogic 负责发起商户提现申请：在同一事务内按策略精算手续费与汇率上浮，并立即预冻结可用余额。
type CreateWithdrawOrderLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCreateWithdrawOrderLogic 创建商户提现申请处理器。
func NewCreateWithdrawOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateWithdrawOrderLogic {
	return &CreateWithdrawOrderLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreateWithdrawOrder 校验账户状态与可用余额充足性，写入冻结台账、提现待审核单、复式分录与低水位预警。
func (l *CreateWithdrawOrderLogic) CreateWithdrawOrder(in *pb.CreateWithdrawOrderReq) (*pb.CreateWithdrawOrderResp, error) {
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	payoutCcy := strings.ToUpper(strings.TrimSpace(in.PayoutCurrency))
	if payoutCcy == "" {
		payoutCcy = currency
	}
	walletAddr := strings.TrimSpace(in.WalletAddress)
	if in.MerchantId == 0 || currency == "" || walletAddr == "" {
		return nil, status.Error(codes.InvalidArgument, "merchant_id, currency and wallet_address are required")
	}
	// 提现准入前置校验：若已配置 MerchantRpc，校验商户主体状态、提现权限（biz_type=3）与分币种开通状态
	if l.svcCtx.MerchantRpc != nil {
		access, mErr := l.svcCtx.MerchantRpc.VerifyMerchantAccess(l.ctx, &merchantpb.VerifyMerchantAccessReq{
			MerchantId: in.MerchantId,
			BizType:    3, // 3: 提现
			Currency:   currency,
		})
		if mErr != nil {
			return nil, status.Errorf(codes.Unavailable, "verify merchant withdraw access failed: %v", mErr)
		}
		if !access.Allowed {
			return nil, status.Errorf(codes.PermissionDenied, "merchant withdraw access denied: %s", access.DenyReason)
		}
	}
	applyAmt, err := parsePositiveDecimal(in.ApplyAmount, "apply_amount")
	if err != nil {
		return nil, err
	}
	baseFxRate, hasBaseFx, err := parseOptionalNonNegDecimal(in.BaseFxRate, "base_fx_rate", money.DBRateScale)
	if err != nil {
		return nil, err
	}
	fxMarkup, hasMarkup, err := parseOptionalNonNegDecimal(in.FxMarkupRate, "fx_markup_rate", money.DBRateScale)
	if err != nil {
		return nil, err
	}
	overrideFx, hasOverrideFx, err := parseOptionalNonNegDecimal(in.FxRate, "fx_rate", money.DBRateScale)
	if err != nil {
		return nil, err
	}
	overrideFee, hasOverrideFee, err := parseOptionalNonNegDecimal(in.FeeAmount, "fee_amount", money.DBAmountScale)
	if err != nil {
		return nil, err
	}
	if hasOverrideFx && !overrideFx.IsPositive() {
		return nil, status.Error(codes.InvalidArgument, "fx_rate must be positive when specified")
	}

	sourceCh := int64(in.SourceChannel)
	if sourceCh <= 0 {
		sourceCh = 2 // 2: 运营后台（支持传入 1/2/3/4）
	}

	var withdrawNo string
	var lockedAccID uint64
	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		mKey := accountKey{OwnerType: kernel.OwnerMerchant, OwnerID: int64(in.MerchantId), SubType: kernel.SubTypeMain, Currency: currency}
		accounts, err := ensureAndLockAccountsTx(ctx, session, []accountKey{mKey})
		if err != nil {
			return err
		}
		merchantAcc := accounts[mKey]
		lockedAccID = uint64(merchantAcc.ID)

		policy, err := loadPolicyTx(ctx, session, merchantAcc.ID)
		if err != nil {
			return err
		}
		usedMarkup := policy.WithdrawFxMarkup
		if hasMarkup {
			usedMarkup = fxMarkup
		}
		quoteIn := kernel.WithdrawQuoteInput{
			Currency:       currency,
			PayoutCurrency: payoutCcy,
			ApplyAmount:    applyAmt,
			FxMarkupRate:   usedMarkup,
			FeeType:        policy.WithdrawFeeType,
			FeeRate:        policy.WithdrawFeeRate,
			FeeFixed:       policy.WithdrawFeeFixed,
			OverrideFee:    overrideFee,
			HasOverrideFee: hasOverrideFee,
		}
		if hasBaseFx {
			quoteIn.BaseFxRate = baseFxRate
		}
		if hasOverrideFx {
			quoteIn.OverrideFxRate = overrideFx
		}
		quote, err := kernel.CalcWithdrawQuote(quoteIn)
		if err != nil {
			return err
		}

		withdrawNo = l.svcCtx.IDGen.Next(idgen.PrefixWithdraw)
		freezeNo := l.svcCtx.IDGen.Next("FZ")

		journalNo, _, err := insertOpsJournalIdempotentTx(
			ctx, session, l.svcCtx.IDGen,
			kernel.BizWithdrawFreeze, withdrawNo, 1,
			in.MerchantId, currency, applyAmt, 2, in.ApplicantId, "商户提现申请预冻结",
		)
		if err != nil {
			return err
		}

		plan, err := kernel.PlanWithdrawFreeze(kernel.WithdrawFreezeInput{
			WithdrawNo:      withdrawNo,
			ApplyAmount:     applyAmt,
			MerchantAccount: merchantAcc,
		})
		if err != nil {
			return err
		}
		if err := applyAccountDeltasAndEntriesTx(ctx, session, l.svcCtx.IDGen, journalNo, plan.Deltas, plan.Entries); err != nil {
			return err
		}

		if _, err := session.ExecCtx(ctx,
			`INSERT INTO t_ledger_freeze_record
				(freeze_no, account_id, owner_type, owner_id, currency, freeze_type, biz_no,
				 freeze_amount, unfrozen_amount, deducted_amount, remain_amount, status, freeze_journal_no, reason, operator_type, operator_id)
			 VALUES (?, ?, ?, ?, ?, 4, ?, ?, 0, 0, ?, 1, ?, '商户提现申请预冻结', 2, ?)`,
			freezeNo, merchantAcc.ID, merchantAcc.OwnerType, merchantAcc.OwnerID, currency,
			withdrawNo, applyAmt.StringFixed(money.DBAmountScale), applyAmt.StringFixed(money.DBAmountScale),
			journalNo, in.ApplicantId,
		); err != nil {
			return err
		}

		if _, err := l.svcCtx.WithdrawOrderModel.Insert(ctx, &model.TLedgerWithdrawOrder{
			WithdrawNo:     withdrawNo,
			AccountId:      merchantAcc.ID,
			MerchantId:     int64(in.MerchantId),
			MerchantNo:     strings.TrimSpace(in.MerchantNo),
			Currency:       currency,
			ApplyAmount:    applyAmt,
			FeeAmount:      quote.FeeAmount,
			PayoutCurrency: payoutCcy,
			BaseFxRate:     quote.BaseFxRate,
			FxMarkupRate:   quote.FxMarkupRate,
			FxRate:         quote.ExecRate,
			PayoutAmount:   quote.PayoutAmount,
			WalletAddress:  walletAddr,
			WalletNetwork:  strings.ToUpper(strings.TrimSpace(in.WalletNetwork)),
			IsFirstTest:    boolToInt64(in.IsFirstTest),
			SourceChannel:  sourceCh,
			Status:         1,
			FreezeNo:       freezeNo,
			ApplicantId:    int64(in.ApplicantId),
			Remark:         strings.TrimSpace(in.Remark),
		}); err != nil {
			return err
		}

		if err := maybeEmitLowBalanceOutboxTx(ctx, session, l.svcCtx.IDGen, plan.AfterPrimary, policy, withdrawNo); err != nil {
			return err
		}
		return outbox.InsertSessionTx(ctx, session, l.svcCtx.IDGen.Next("EV"), "trade.ledger.withdraw_created", withdrawNo, map[string]any{
			"withdraw_no":     withdrawNo,
			"freeze_no":       freezeNo,
			"journal_no":      journalNo,
			"merchant_id":     in.MerchantId,
			"currency":        currency,
			"apply_amount":    applyAmt.StringFixed(money.DBAmountScale),
			"payout_currency": payoutCcy,
			"payout_amount":   quote.PayoutAmount.StringFixed(money.DBAmountScale),
		})
	})
	if txErr != nil {
		return nil, mapKernelErr(txErr)
	}

	if lockedAccID > 0 {
		if acc, err := findLiveAccountByID(l.ctx, l.svcCtx.DB, lockedAccID); err == nil {
			_ = l.svcCtx.AccountModel.EvictCache(l.ctx, acc)
		}
	}

	created, err := l.svcCtx.WithdrawOrderModel.FindOneByWithdrawNo(l.ctx, withdrawNo)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload created withdraw order: %v", err)
	}
	return &pb.CreateWithdrawOrderResp{Order: toWithdrawOrderInfo(created)}, nil
}
