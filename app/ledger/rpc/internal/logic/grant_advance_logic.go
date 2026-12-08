package logic

import (
	"context"
	"database/sql"
	"strings"
	"time"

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

// GrantAdvanceLogic 负责按账户预支额度策略人工发放预支垫资，生成待归还台账并联动 PLATFORM_ADVANCE 账户记账。
type GrantAdvanceLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGrantAdvanceLogic 创建人工预支发放处理器。
func NewGrantAdvanceLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GrantAdvanceLogic {
	return &GrantAdvanceLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GrantAdvance 校验账户预支开关与额度上限，发放可用余额并登记预支负债池与台账（后续入账 FIFO 自动冲抵）。
func (l *GrantAdvanceLogic) GrantAdvance(in *pb.GrantAdvanceReq) (*pb.GrantAdvanceResp, error) {
	if in.AccountId == 0 {
		return nil, status.Error(codes.InvalidArgument, "account_id is required")
	}
	amt, err := parsePositiveDecimal(in.Amount, "amount")
	if err != nil {
		return nil, err
	}
	if in.OperatorId == 0 {
		return nil, status.Error(codes.InvalidArgument, "operator_id is required")
	}

	var dueAt sql.NullTime
	if rawDue := strings.TrimSpace(in.DueAt); rawDue != "" {
		parsed, err := time.Parse(time.RFC3339, rawDue)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid due_at (RFC3339 expected): %v", err)
		}
		dueAt = sql.NullTime{Time: parsed.UTC(), Valid: true}
	}

	idemKey := strings.TrimSpace(in.IdempotencyKey)
	if idemKey == "" {
		idemKey = l.svcCtx.IDGen.Next("AV")
	}

	var journalNo, advanceNo string
	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		mKey, err := findAccountKeyTx(ctx, session, in.AccountId)
		if err != nil {
			return err
		}
		aKey := accountKey{OwnerType: kernel.OwnerPlatform, OwnerID: 0, SubType: kernel.SubTypePlatformAdvance, Currency: mKey.Currency}
		accounts, err := ensureAndLockAccountsTx(ctx, session, []accountKey{mKey, aKey})
		if err != nil {
			return err
		}
		merchantAcc := accounts[mKey]
		advanceAcc := accounts[aKey]

		policy, err := loadPolicyTx(ctx, session, merchantAcc.ID)
		if err != nil {
			return err
		}

		var duplicate bool
		journalNo, duplicate, err = insertOpsJournalIdempotentTx(
			ctx, session, l.svcCtx.IDGen,
			kernel.BizAdvanceGrant, idemKey, 1,
			uint64(merchantAcc.OwnerID), merchantAcc.Currency, amt,
			2, in.OperatorId, "人工预支发放:"+strings.TrimSpace(in.Remark),
		)
		if err != nil {
			return err
		}
		if duplicate {
			_ = session.QueryRowCtx(ctx, &advanceNo,
				`SELECT advance_no FROM t_ledger_advance_record WHERE grant_journal_no = ? LIMIT 1`, journalNo,
			)
			return nil
		}

		advanceNo = l.svcCtx.IDGen.Next("AV")
		plan, err := kernel.PlanAdvanceGrant(kernel.AdvanceGrantInput{
			AdvanceNo:       advanceNo,
			Amount:          amt,
			Policy:          policy,
			MerchantAccount: merchantAcc,
			AdvanceAccount:  advanceAcc,
		})
		if err != nil {
			return err
		}
		if err := applyAccountDeltasAndEntriesTx(ctx, session, l.svcCtx.IDGen, journalNo, plan.Deltas, plan.Entries); err != nil {
			return err
		}

		if _, err := session.ExecCtx(ctx,
			`INSERT INTO t_ledger_advance_record
				(advance_no, account_id, owner_type, owner_id, currency, advance_type, biz_no,
				 principal_amount, fee_amount, repaid_amount, remain_amount, due_at, status, grant_journal_no, operator_id, remark)
			 VALUES (?, ?, ?, ?, ?, 1, ?, ?, 0, 0, ?, ?, 1, ?, ?, ?)`,
			advanceNo, merchantAcc.ID, merchantAcc.OwnerType, merchantAcc.OwnerID, merchantAcc.Currency,
			idemKey, amt.StringFixed(money.DBAmountScale), amt.StringFixed(money.DBAmountScale),
			dueAt, journalNo, in.OperatorId, strings.TrimSpace(in.Remark),
		); err != nil {
			return err
		}

		return outbox.InsertSessionTx(ctx, session, l.svcCtx.IDGen.Next("EV"), "trade.ledger.advance_granted", advanceNo, map[string]any{
			"journal_no":  journalNo,
			"advance_no":  advanceNo,
			"account_id":  merchantAcc.ID,
			"owner_id":    merchantAcc.OwnerID,
			"currency":    merchantAcc.Currency,
			"amount":      amt.StringFixed(money.DBAmountScale),
			"operator_id": in.OperatorId,
		})
	})
	if txErr != nil {
		return nil, mapKernelErr(txErr)
	}

	freshAcc, err := findLiveAccountByID(l.ctx, l.svcCtx.DB, in.AccountId)
	if err != nil {
		return nil, err
	}
	_ = l.svcCtx.AccountModel.EvictCache(l.ctx, freshAcc)

	return &pb.GrantAdvanceResp{
		JournalNo: journalNo,
		AdvanceNo: advanceNo,
		Account:   toAccountInfoFromModel(freshAcc),
	}, nil
}
