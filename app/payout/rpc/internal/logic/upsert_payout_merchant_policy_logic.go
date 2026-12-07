package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
)

// UpsertPayoutMerchantPolicyLogic 维护商户代付扣款模式（外扣/内扣）、防同户重复间隔与大额/突发二次确认策略。
type UpsertPayoutMerchantPolicyLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertPayoutMerchantPolicyLogic 创建代付策略维护处理器。
func NewUpsertPayoutMerchantPolicyLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertPayoutMerchantPolicyLogic {
	return &UpsertPayoutMerchantPolicyLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertPayoutMerchantPolicy 按 (merchant_id, app_id, currency) 写入或更新 t_payout_merchant_policy。
func (l *UpsertPayoutMerchantPolicyLogic) UpsertPayoutMerchantPolicy(in *pb.UpsertPayoutMerchantPolicyReq) (*pb.UpsertPayoutMerchantPolicyResp, error) {
	if in.MerchantId == 0 {
		return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
	}
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	deductMode := int64(in.DeductMode)
	if deductMode != 1 && deductMode != 2 {
		deductMode = 1
	}
	ratioLimit := decimal.NewFromInt(1)
	if strings.TrimSpace(in.BalanceRatioLimit) != "" {
		r, err := parseOptionalRate(in.BalanceRatioLimit)
		if err != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid balance_ratio_limit: %v", err)
		}
		if r.IsPositive() {
			ratioLimit = r
		}
	}
	confirmThreshold, err := parseOptionalNonNegDecimal(in.ConfirmAmountThreshold)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid confirm_amount_threshold: %v", err)
	}
	burstWin := int64(in.BurstWindowSec)
	if burstWin <= 0 {
		burstWin = 5
	}
	timeoutMin := int64(in.ConfirmTimeoutMin)
	if timeoutMin <= 0 {
		timeoutMin = 30
	}
	var unclaimed int64
	if in.UnclaimedEnabled {
		unclaimed = 1
	}

	existing, err := l.svcCtx.MerchantPolicyModel.FindOneByMerchantIdAppIdCurrency(l.ctx, int64(in.MerchantId), int64(in.AppId), currency)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query payout merchant policy: %v", err)
	}
	if existing != nil {
		existing.DeductMode = deductMode
		existing.BalanceRatioLimit = ratioLimit
		existing.DupCheckIntervalSec = int64(in.DupCheckIntervalSec)
		existing.ConfirmAmountThreshold = confirmThreshold
		existing.BurstWindowSec = burstWin
		existing.BurstCountThreshold = int64(in.BurstCountThreshold)
		existing.ConfirmApprovers = strings.TrimSpace(in.ConfirmApprovers)
		existing.ConfirmTimeoutMin = timeoutMin
		existing.UnclaimedEnabled = unclaimed
		existing.Remark = truncateStr(strings.TrimSpace(in.Remark), 500)
		if err := l.svcCtx.MerchantPolicyModel.Update(l.ctx, existing); err != nil {
			return nil, status.Errorf(codes.Internal, "update payout merchant policy: %v", err)
		}
		return &pb.UpsertPayoutMerchantPolicyResp{Item: policyToPB(existing)}, nil
	}

	row := &model.TPayoutMerchantPolicy{
		MerchantId:             int64(in.MerchantId),
		AppId:                  int64(in.AppId),
		Currency:               currency,
		DeductMode:             deductMode,
		BalanceRatioLimit:      ratioLimit,
		DupCheckIntervalSec:    int64(in.DupCheckIntervalSec),
		ConfirmAmountThreshold: confirmThreshold,
		BurstWindowSec:         burstWin,
		BurstCountThreshold:    int64(in.BurstCountThreshold),
		ConfirmApprovers:       strings.TrimSpace(in.ConfirmApprovers),
		ConfirmRemind1Min:      10,
		ConfirmRemind2Min:      20,
		ConfirmTimeoutMin:      timeoutMin,
		UnclaimedEnabled:       unclaimed,
		Remark:                 truncateStr(strings.TrimSpace(in.Remark), 500),
	}
	res, err := l.svcCtx.MerchantPolicyModel.Insert(l.ctx, row)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert payout merchant policy: %v", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		row.Id = id
	}
	return &pb.UpsertPayoutMerchantPolicyResp{Item: policyToPB(row)}, nil
}

func policyToPB(r *model.TPayoutMerchantPolicy) *pb.PayoutMerchantPolicyInfo {
	return &pb.PayoutMerchantPolicyInfo{
		Id:                     uint64(r.Id),
		MerchantId:             uint64(r.MerchantId),
		AppId:                  uint64(r.AppId),
		Currency:               r.Currency,
		DeductMode:             int32(r.DeductMode),
		BalanceRatioLimit:      r.BalanceRatioLimit.String(),
		DupCheckIntervalSec:    uint32(r.DupCheckIntervalSec),
		ConfirmAmountThreshold: r.ConfirmAmountThreshold.String(),
		BurstWindowSec:         uint32(r.BurstWindowSec),
		BurstCountThreshold:    uint32(r.BurstCountThreshold),
		BurstHoldActive:        r.BurstHoldActive == 1,
		ConfirmApprovers:       r.ConfirmApprovers,
		ConfirmTimeoutMin:      uint32(r.ConfirmTimeoutMin),
		UnclaimedEnabled:       r.UnclaimedEnabled == 1,
		Remark:                 r.Remark,
	}
}
