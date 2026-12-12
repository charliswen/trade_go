package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
	"trade_go/pkg/money"
)

// GetLedgerJournalLogic 查询单张复式记账凭证主信息及其全部明细分录，并实时核算借贷平衡守恒状态。
type GetLedgerJournalLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetLedgerJournalLogic 创建复式凭证核验处理器。
func NewGetLedgerJournalLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetLedgerJournalLogic {
	return &GetLedgerJournalLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetLedgerJournal 按 journal_no 返回主凭证、关联全量复式分录以及借贷平衡核验摘要。
func (l *GetLedgerJournalLogic) GetLedgerJournal(in *pb.GetLedgerJournalReq) (*pb.GetLedgerJournalResp, error) {
	journalNo := strings.TrimSpace(in.JournalNo)
	if journalNo == "" {
		return nil, status.Error(codes.InvalidArgument, "journal_no is required")
	}

	var jRow struct {
		ID           int64           `db:"id"`
		JournalNo    string          `db:"journal_no"`
		BizType      string          `db:"biz_type"`
		BizNo        string          `db:"biz_no"`
		SubSeq       uint32          `db:"sub_seq"`
		MerchantID   int64           `db:"merchant_id"`
		Currency     string          `db:"currency"`
		TotalAmount  decimal.Decimal `db:"total_amount"`
		Status       int64           `db:"status"`
		OperatorType int64           `db:"operator_type"`
		OperatorID   int64           `db:"operator_id"`
		Remark       string          `db:"remark"`
		PostedAt     sql.NullTime    `db:"posted_at"`
		CreatedAt    time.Time       `db:"created_at"`
	}
	err := l.svcCtx.DB.QueryRowCtx(l.ctx, &jRow,
		`SELECT id, journal_no, biz_type, biz_no, sub_seq, merchant_id, currency,
		        total_amount, status, operator_type, operator_id, remark, posted_at, created_at
		   FROM t_ledger_journal
		  WHERE journal_no = ?`, journalNo,
	)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) || errors.Is(err, sqlx.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "ledger journal %s not found", journalNo)
		}
		return nil, status.Errorf(codes.Internal, "query ledger journal failed: %v", err)
	}

	var eRows []struct {
		ID            int64           `db:"id"`
		EntryNo       string          `db:"entry_no"`
		JournalNo     string          `db:"journal_no"`
		AccountID     int64           `db:"account_id"`
		OwnerType     int64           `db:"owner_type"`
		OwnerID       int64           `db:"owner_id"`
		Currency      string          `db:"currency"`
		PoolType      int64           `db:"pool_type"`
		Direction     int64           `db:"direction"`
		BizType       string          `db:"biz_type"`
		BizNo         string          `db:"biz_no"`
		Amount        decimal.Decimal `db:"amount"`
		BalanceBefore decimal.Decimal `db:"balance_before"`
		BalanceAfter  decimal.Decimal `db:"balance_after"`
		Remark        string          `db:"remark"`
		CreatedAt     time.Time       `db:"created_at"`
	}
	if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &eRows,
		`SELECT id, entry_no, journal_no, account_id, owner_type, owner_id, currency,
		        pool_type, direction, biz_type, biz_no, amount, balance_before, balance_after,
		        remark, created_at
		   FROM t_ledger_entry
		  WHERE journal_no = ?
		  ORDER BY id ASC`, journalNo,
	); err != nil {
		return nil, status.Errorf(codes.Internal, "query ledger entries for journal failed: %v", err)
	}

	entries := make([]*pb.LedgerEntryInfo, 0, len(eRows))
	legs := make([]kernel.EntryLeg, 0, len(eRows))
	creditTotal := decimal.Zero
	debitTotal := decimal.Zero
	netCustody := decimal.Zero

	for _, r := range eRows {
		entries = append(entries, &pb.LedgerEntryInfo{
			Id:            uint64(r.ID),
			EntryNo:       r.EntryNo,
			JournalNo:     r.JournalNo,
			AccountId:     uint64(r.AccountID),
			OwnerType:     int32(r.OwnerType),
			OwnerId:       uint64(r.OwnerID),
			Currency:      r.Currency,
			PoolType:      int32(r.PoolType),
			Direction:     int32(r.Direction),
			BizType:       r.BizType,
			BizNo:         r.BizNo,
			Amount:        r.Amount.StringFixed(money.DBAmountScale),
			BalanceBefore: r.BalanceBefore.StringFixed(money.DBAmountScale),
			BalanceAfter:  r.BalanceAfter.StringFixed(money.DBAmountScale),
			Remark:        r.Remark,
			CreatedAt:     formatTime(r.CreatedAt),
		})
		legs = append(legs, kernel.EntryLeg{
			AccountID:     r.AccountID,
			OwnerType:     r.OwnerType,
			OwnerID:       r.OwnerID,
			Currency:      r.Currency,
			PoolType:      r.PoolType,
			Direction:     r.Direction,
			BizType:       r.BizType,
			BizNo:         r.BizNo,
			Amount:        r.Amount,
			BalanceBefore: r.BalanceBefore,
			BalanceAfter:  r.BalanceAfter,
			Remark:        r.Remark,
		})
		if r.PoolType != kernel.PoolAdvance {
			if r.Direction == kernel.DirCredit {
				creditTotal = money.RoundAmount(creditTotal.Add(r.Amount))
				netCustody = money.RoundAmount(netCustody.Add(r.Amount))
			} else if r.Direction == kernel.DirDebit {
				debitTotal = money.RoundAmount(debitTotal.Add(r.Amount))
				netCustody = money.RoundAmount(netCustody.Sub(r.Amount))
			}
		}
	}

	balanced := len(legs) > 0 && kernel.VerifyBalanced(legs) == nil && netCustody.IsZero()
	return &pb.GetLedgerJournalResp{
		Journal: &pb.LedgerJournalInfo{
			Id:           uint64(jRow.ID),
			JournalNo:    jRow.JournalNo,
			BizType:      jRow.BizType,
			BizNo:        jRow.BizNo,
			SubSeq:       jRow.SubSeq,
			MerchantId:   uint64(jRow.MerchantID),
			Currency:     jRow.Currency,
			TotalAmount:  jRow.TotalAmount.StringFixed(money.DBAmountScale),
			Status:       int32(jRow.Status),
			OperatorType: int32(jRow.OperatorType),
			OperatorId:   uint64(jRow.OperatorID),
			Remark:       jRow.Remark,
			PostedAt:     formatNullTime(jRow.PostedAt),
			CreatedAt:    formatTime(jRow.CreatedAt),
		},
		Entries:       entries,
		Balanced:      balanced,
		CreditTotal:   creditTotal.StringFixed(money.DBAmountScale),
		DebitTotal:    debitTotal.StringFixed(money.DBAmountScale),
		NetCustodySum: netCustody.StringFixed(money.DBAmountScale),
	}, nil
}
