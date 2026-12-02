package logic

import (
	"context"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/ledger/kernel"
	"github.com/charliswen/trade_go/app/ledger/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/ledger/rpc/pb"
	"github.com/charliswen/trade_go/pkg/money"
	"github.com/charliswen/trade_go/pkg/outbox"
)

// FreezeForPayoutLogic 负责代付下单前的强一致可用余额预冻结（available -> frozen），防并发超扣并强幂等。
type FreezeForPayoutLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewFreezeForPayoutLogic 创建代付预冻结处理器。
func NewFreezeForPayoutLogic(ctx context.Context, svcCtx *svc.ServiceContext) *FreezeForPayoutLogic {
	return &FreezeForPayoutLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// FreezeForPayout 在单一本地事务内校验可用余额充足性、CAS 扣减可用并转入冻结池、落盘冻结台账与 Outbox 事件。
func (l *FreezeForPayoutLogic) FreezeForPayout(in *pb.FreezeForPayoutReq) (*pb.FreezeForPayoutResp, error) {
	orderNo := strings.TrimSpace(in.OrderNo)
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if orderNo == "" || in.MerchantId == 0 || currency == "" {
		return nil, status.Error(codes.InvalidArgument, "order_no, merchant_id and currency are required")
	}
	freezeAmt, err := money.Parse(in.FreezeAmount)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid freeze_amount: %v", err)
	}

	var resp pb.FreezeForPayoutResp
	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		mKey := accountKey{OwnerType: kernel.OwnerMerchant, OwnerID: int64(in.MerchantId), SubType: kernel.SubTypeMain, Currency: currency}

		// 1. 锁商户主账户行（若账户未建则会以 0 余额创建并在下方余额校验中被安全拒绝）
		accounts, err := ensureAndLockAccountsTx(ctx, session, []accountKey{mKey})
		if err != nil {
			return err
		}
		merchantAcc := accounts[mKey]

		// 2. 先校验幂等凭证（PAYOUT_FREEZE, order_no, 1）；重复调用直接回查并返回原冻结单号与凭证号
		journalNo, duplicate, err := insertJournalIdempotentTx(
			ctx, session, l.svcCtx.IDGen,
			kernel.BizPayoutFreeze, orderNo, 1,
			in.MerchantId, currency, freezeAmt, "代付下单预冻结资金",
		)
		if err != nil {
			return err
		}
		if duplicate {
			var freezeNo string
			_ = session.QueryRowCtx(ctx, &freezeNo,
				`SELECT freeze_no FROM t_ledger_freeze_record WHERE freeze_type = 1 AND biz_no = ? LIMIT 1`, orderNo)
			resp = pb.FreezeForPayoutResp{
				FreezeNo:  freezeNo,
				JournalNo: journalNo,
			}
			return nil
		}

		// 3. 调用纯精算引擎校验状态与余额，生成内部转池分录计划
		plan, err := kernel.PlanPayoutFreeze(kernel.PayoutFreezeInput{
			OrderNo:         orderNo,
			Currency:        currency,
			FreezeAmount:    freezeAmt,
			MerchantAccount: merchantAcc,
		})
		if err != nil {
			return err
		}

		// 4. 条件更新余额（WHERE available_balance >= ?）并写复式分录
		if err := applyAccountDeltasAndEntriesTx(ctx, session, l.svcCtx.IDGen, journalNo, plan.Deltas, plan.Entries); err != nil {
			return err
		}

		// 5. 写入业务冻结台账（freeze_type=1 代表代付冻结）
		freezeNo := l.svcCtx.IDGen.Next("FZ")
		if _, err := session.ExecCtx(ctx,
			`INSERT INTO t_ledger_freeze_record
				(freeze_no, account_id, owner_type, owner_id, currency, freeze_type, biz_no,
				 freeze_amount, unfrozen_amount, deducted_amount, remain_amount, status, freeze_journal_no, reason, operator_type, operator_id)
			 VALUES (?, ?, ?, ?, ?, 1, ?, ?, 0, 0, ?, 1, ?, '代付下单预冻结', 1, 0)`,
			freezeNo, merchantAcc.ID, merchantAcc.OwnerType, merchantAcc.OwnerID, currency,
			orderNo, freezeAmt.StringFixed(6), freezeAmt.StringFixed(6), journalNo,
		); err != nil {
			return err
		}

		// 6. 检查余额低水位预警并落盘 Outbox
		policy, err := loadPolicyTx(ctx, session, merchantAcc.ID)
		if err != nil {
			return err
		}
		if err := maybeEmitLowBalanceOutboxTx(ctx, session, l.svcCtx.IDGen, plan.AfterMerchant, policy, orderNo); err != nil {
			return err
		}

		eventID := l.svcCtx.IDGen.Next("EV")
		if err := outbox.InsertSessionTx(ctx, session, eventID, "trade.ledger.payout_frozen", orderNo, map[string]any{
			"journal_no":    journalNo,
			"freeze_no":     freezeNo,
			"order_no":      orderNo,
			"merchant_id":   in.MerchantId,
			"currency":      currency,
			"freeze_amount": freezeAmt.StringFixed(6),
			"trace_id":      in.TraceId,
		}); err != nil {
			return err
		}

		resp = pb.FreezeForPayoutResp{
			FreezeNo:  freezeNo,
			JournalNo: journalNo,
		}
		return nil
	})
	if txErr != nil {
		return nil, mapKernelErr(txErr)
	}
	return &resp, nil
}
