package logic

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/ledger/kernel"
	"trade_go/app/ledger/model"
	"trade_go/app/ledger/rpc/internal/svc"
	"trade_go/app/ledger/rpc/pb"
	"trade_go/pkg/idgen"
)

// CreateAdjustOrderLogic 负责发起需要 Maker-Checker 双人复核的人工调账审批单。
type CreateAdjustOrderLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCreateAdjustOrderLogic 创建人工调账申请处理器。
func NewCreateAdjustOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateAdjustOrderLogic {
	return &CreateAdjustOrderLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreateAdjustOrder 校验目标账户、资金池、调账方向与金额后创建待审核调账单（status=1）。
func (l *CreateAdjustOrderLogic) CreateAdjustOrder(in *pb.CreateAdjustOrderReq) (*pb.CreateAdjustOrderResp, error) {
	if in.AccountId == 0 {
		return nil, status.Error(codes.InvalidArgument, "account_id is required")
	}
	if int64(in.PoolType) < kernel.PoolAvailable || int64(in.PoolType) > kernel.PoolAdvance {
		return nil, status.Error(codes.InvalidArgument, "pool_type must be in [1, 6]")
	}
	if int64(in.Direction) != kernel.DirCredit && int64(in.Direction) != kernel.DirDebit {
		return nil, status.Error(codes.InvalidArgument, "direction must be 1(credit) or 2(debit)")
	}
	if in.AdjustType < 1 || in.AdjustType > 5 {
		return nil, status.Error(codes.InvalidArgument, "adjust_type must be in [1, 5]")
	}
	amt, err := parsePositiveDecimal(in.Amount, "amount")
	if err != nil {
		return nil, err
	}
	reason := strings.TrimSpace(in.Reason)
	if reason == "" {
		return nil, status.Error(codes.InvalidArgument, "reason is required")
	}
	if in.ApplicantId == 0 {
		return nil, status.Error(codes.InvalidArgument, "applicant_id is required")
	}

	extReqID := strings.TrimSpace(in.ExtRequestId)
	if extReqID != "" {
		var existing model.TLedgerAdjustOrder
		err := l.svcCtx.DB.QueryRowCtx(l.ctx, &existing,
			`SELECT id, adjust_no, account_id, owner_type, owner_id, currency, pool_type, direction,
			        adjust_type, amount, status, source_channel, ext_request_id, journal_no, reason,
			        attachments, applicant_id, reviewer_id, reviewed_at, reject_reason, created_at, updated_at
			   FROM t_ledger_adjust_order
			  WHERE ext_request_id = ?
			  LIMIT 1`, extReqID)
		if err == nil {
			return &pb.CreateAdjustOrderResp{Order: toAdjustOrderInfo(&existing)}, nil
		}
		if !errors.Is(err, sql.ErrNoRows) && !errors.Is(err, sqlx.ErrNotFound) {
			return nil, status.Errorf(codes.Internal, "check ext_request_id failed: %v", err)
		}
	}

	acc, err := findLiveAccountByID(l.ctx, l.svcCtx.DB, in.AccountId)
	if err != nil {
		return nil, err
	}
	if acc.Status == kernel.AccountStatusClosed {
		return nil, status.Error(codes.FailedPrecondition, "closed account cannot create adjust order")
	}

	sourceCh := int64(in.SourceChannel)
	if sourceCh <= 0 {
		sourceCh = 1
	}

	adjustNo := l.svcCtx.IDGen.Next(idgen.PrefixAdjust)
	if _, err := l.svcCtx.AdjustOrderModel.Insert(l.ctx, &model.TLedgerAdjustOrder{
		AdjustNo:      adjustNo,
		AccountId:     acc.Id,
		OwnerType:     acc.OwnerType,
		OwnerId:       acc.OwnerId,
		Currency:      acc.Currency,
		PoolType:      int64(in.PoolType),
		Direction:     int64(in.Direction),
		AdjustType:    int64(in.AdjustType),
		Amount:        amt,
		Status:        1,
		SourceChannel: sourceCh,
		ExtRequestId:  extReqID,
		Reason:        reason,
		Attachments:   nullStr(in.Attachments),
		ApplicantId:   int64(in.ApplicantId),
	}); err != nil {
		return nil, status.Errorf(codes.Internal, "insert adjust order failed: %v", err)
	}

	created, err := l.svcCtx.AdjustOrderModel.FindOneByAdjustNo(l.ctx, adjustNo)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload adjust order failed: %v", err)
	}
	return &pb.CreateAdjustOrderResp{Order: toAdjustOrderInfo(created)}, nil
}
