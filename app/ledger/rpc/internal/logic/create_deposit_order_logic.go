package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
	"trade_go/pkg/idgen"
	"trade_go/pkg/money"
)

// CreateDepositOrderLogic 负责发起商户内充审批单（幂等建户并校验汇率与金额）。
type CreateDepositOrderLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCreateDepositOrderLogic 创建商户内充审批单处理器。
func NewCreateDepositOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateDepositOrderLogic {
	return &CreateDepositOrderLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreateDepositOrder 校验原始币种/目标币种/兑换汇率并创建待财务审核内充单。
func (l *CreateDepositOrderLogic) CreateDepositOrder(in *pb.CreateDepositOrderReq) (*pb.CreateDepositOrderResp, error) {
	if in.MerchantId == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
	}
	originCcy := strings.ToUpper(strings.TrimSpace(in.OriginCurrency))
	targetCcy := strings.ToUpper(strings.TrimSpace(in.TargetCurrency))
	if originCcy == "" {
		originCcy = targetCcy
	}
	if targetCcy == "" {
		targetCcy = originCcy
	}
	if originCcy == "" || targetCcy == "" {
		return nil, status.Error(codes.InvalidArgument, "origin_currency and target_currency are required")
	}

	originAmt, err := parsePositiveDecimal(in.OriginAmount, "origin_amount")
	if err != nil {
		return nil, err
	}
	fxRate := decimal.NewFromInt(1).Round(money.DBRateScale)
	if strings.TrimSpace(in.FxRate) != "" {
		fxRate, err = parsePositiveDecimal(in.FxRate, "fx_rate")
		if err != nil {
			return nil, err
		}
		fxRate = fxRate.Round(money.DBRateScale)
	}
	creditAmt := money.RoundAmount(originAmt.Mul(fxRate))
	if !creditAmt.IsPositive() {
		return nil, status.Error(codes.InvalidArgument, "credit_amount must be positive")
	}

	extReqID := strings.TrimSpace(in.ExtRequestId)
	if extReqID != "" {
		var existing model.TLedgerDepositOrder
		err := l.svcCtx.DB.QueryRowCtx(l.ctx, &existing,
			`SELECT id, deposit_no, account_id, merchant_id, merchant_no, origin_currency, origin_amount,
			        target_currency, fx_rate, credit_amount, merchant_voucher, platform_voucher,
			        status, source_channel, ext_request_id, journal_no, reject_reason,
			        applicant_id, reviewer_id, reviewed_at, completed_at, remark, created_at, updated_at
			   FROM t_ledger_deposit_order
			  WHERE ext_request_id = ?
			  LIMIT 1`, extReqID)
		if err == nil {
			return &pb.CreateDepositOrderResp{Order: toDepositOrderInfo(&existing)}, nil
		}
		if !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, sqlx.ErrNotFound) {
			return nil, status.Errorf(codes.Internal, "check ext_request_id failed: %v", err)
		}
	}

	sourceCh := int64(in.SourceChannel)
	if sourceCh <= 0 {
		sourceCh = 1
	}

	var depositNo string
	txErr := l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		mKey := accountKey{OwnerType: kernel.OwnerMerchant, OwnerID: int64(in.MerchantId), SubType: kernel.SubTypeMain, Currency: targetCcy}
		accounts, err := ensureAndLockAccountsTx(ctx, session, []accountKey{mKey})
		if err != nil {
			return err
		}
		acc := accounts[mKey]
		if acc.Status == kernel.AccountStatusFreezeAll || acc.Status == kernel.AccountStatusClosed {
			return kernel.ErrAccountRestricted
		}

		depositNo = l.svcCtx.IDGen.Next(idgen.PrefixDeposit)
		_, err = l.svcCtx.DepositOrderModel.Insert(ctx, &model.TLedgerDepositOrder{
			DepositNo:       depositNo,
			AccountId:       acc.ID,
			MerchantId:      int64(in.MerchantId),
			MerchantNo:      strings.TrimSpace(in.MerchantNo),
			OriginCurrency:  originCcy,
			OriginAmount:    originAmt,
			TargetCurrency:  targetCcy,
			FxRate:          fxRate,
			CreditAmount:    creditAmt,
			MerchantVoucher: nullStr(in.MerchantVoucher),
			Status:          1,
			SourceChannel:   sourceCh,
			ExtRequestId:    extReqID,
			ApplicantId:     int64(in.ApplicantId),
			Remark:          strings.TrimSpace(in.Remark),
		})
		return err
	})
	if txErr != nil {
		return nil, mapKernelErr(txErr)
	}

	created, err := l.svcCtx.DepositOrderModel.FindOneByDepositNo(l.ctx, depositNo)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload created deposit order: %v", err)
	}
	return &pb.CreateDepositOrderResp{Order: toDepositOrderInfo(created)}, nil
}
