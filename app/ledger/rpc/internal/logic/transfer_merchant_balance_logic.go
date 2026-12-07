package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
	"trade_go/pkg/money"
	"trade_go/pkg/outbox"
)

// TransferMerchantBalanceLogic 负责商户间同币种可用余额互转（按账户主键升序加锁防死锁，强幂等落复式分录）。
type TransferMerchantBalanceLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewTransferMerchantBalanceLogic 创建商户余额互转处理器。
func NewTransferMerchantBalanceLogic(ctx context.Context, svcCtx *svc.ServiceContext) *TransferMerchantBalanceLogic {
	return &TransferMerchantBalanceLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// TransferMerchantBalance 在单一本地事务内锁定转出与转入商户账户并完成等额互转与预警检查。
func (l *TransferMerchantBalanceLogic) TransferMerchantBalance(in *pb.TransferMerchantBalanceReq) (*pb.TransferMerchantBalanceResp, error) {
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if in.FromMerchantId == 0 || in.ToMerchantId == 0 || currency == "" {
		return nil, status.Error(codes.InvalidArgument, "from_merchant_id, to_merchant_id and currency are required")
	}
	if in.FromMerchantId == in.ToMerchantId {
		return nil, status.Error(codes.InvalidArgument, kernel.ErrSameAccountTransfer.Error())
	}
	amt, err := parsePositiveDecimal(in.Amount, "amount")
	if err != nil {
		return nil, err
	}
	if in.OperatorId == 0 {
		return nil, status.Error(codes.InvalidArgument, "operator_id is required")
	}

	idemKey := strings.TrimSpace(in.IdempotencyKey)
	if idemKey == "" {
		idemKey = l.svcCtx.IDGen.Next("TR")
	}

	fromKey := accountKey{OwnerType: kernel.OwnerMerchant, OwnerID: int64(in.FromMerchantId), SubType: kernel.SubTypeMain, Currency: currency}
	toKey := accountKey{OwnerType: kernel.OwnerMerchant, OwnerID: int64(in.ToMerchantId), SubType: kernel.SubTypeMain, Currency: currency}

	var journalNo string
	var fromAccID, toAccID uint64
	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		// 同一 ensureAndLockAccountsTx 调用强制按 id ASC 加锁，彻底消除互转并发死锁
		accounts, err := ensureAndLockAccountsTx(ctx, session, []accountKey{fromKey, toKey})
		if err != nil {
			return err
		}
		fromAcc := accounts[fromKey]
		toAcc := accounts[toKey]
		fromAccID = uint64(fromAcc.ID)
		toAccID = uint64(toAcc.ID)

		var duplicate bool
		journalNo, duplicate, err = insertOpsJournalIdempotentTx(
			ctx, session, l.svcCtx.IDGen,
			kernel.BizMerchantTransfer, idemKey, 1,
			in.FromMerchantId, currency, amt,
			2, in.OperatorId, strings.TrimSpace(in.Remark),
		)
		if err != nil {
			return err
		}
		if duplicate {
			return nil
		}

		plan, err := kernel.PlanMerchantTransfer(kernel.MerchantTransferInput{
			TransferNo:  idemKey,
			Amount:      amt,
			FromAccount: fromAcc,
			ToAccount:   toAcc,
		})
		if err != nil {
			return err
		}
		if err := applyAccountDeltasAndEntriesTx(ctx, session, l.svcCtx.IDGen, journalNo, plan.Deltas, plan.Entries); err != nil {
			return err
		}

		policy, err := loadPolicyTx(ctx, session, fromAcc.ID)
		if err != nil {
			return err
		}
		if err := maybeEmitLowBalanceOutboxTx(ctx, session, l.svcCtx.IDGen, plan.AfterPrimary, policy, idemKey); err != nil {
			return err
		}

		return outbox.InsertSessionTx(ctx, session, l.svcCtx.IDGen.Next("EV"), "trade.ledger.merchant_transferred", idemKey, map[string]any{
			"journal_no":       journalNo,
			"transfer_no":      idemKey,
			"from_merchant_id": in.FromMerchantId,
			"to_merchant_id":   in.ToMerchantId,
			"currency":         currency,
			"amount":           amt.StringFixed(money.DBAmountScale),
			"operator_id":      in.OperatorId,
		})
	})
	if txErr != nil {
		return nil, mapKernelErr(txErr)
	}

	freshFrom, err := findLiveAccountByID(l.ctx, l.svcCtx.DB, fromAccID)
	if err != nil {
		return nil, err
	}
	freshTo, err := findLiveAccountByID(l.ctx, l.svcCtx.DB, toAccID)
	if err != nil {
		return nil, err
	}
	_ = l.svcCtx.AccountModel.EvictCache(l.ctx, freshFrom)
	_ = l.svcCtx.AccountModel.EvictCache(l.ctx, freshTo)

	return &pb.TransferMerchantBalanceResp{
		JournalNo:   journalNo,
		FromAccount: toAccountInfoFromModel(freshFrom),
		ToAccount:   toAccountInfoFromModel(freshTo),
	}, nil
}
