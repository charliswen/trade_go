package logic

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
)

// UpsertPayoutFeeRuleLogic 新增或更新商户代付收费规则（支持阶梯金额、纯 decimal 费率与版本号递增）。
type UpsertPayoutFeeRuleLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertPayoutFeeRuleLogic 创建代付收费规则维护处理器。
func NewUpsertPayoutFeeRuleLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertPayoutFeeRuleLogic {
	return &UpsertPayoutFeeRuleLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertPayoutFeeRule 按 rule_code 新增或更新 t_payout_fee_rule。
func (l *UpsertPayoutFeeRuleLogic) UpsertPayoutFeeRule(in *pb.UpsertPayoutFeeRuleReq) (*pb.UpsertPayoutFeeRuleResp, error) {
	ruleCode := strings.TrimSpace(in.RuleCode)
	if ruleCode == "" {
		ruleCode = l.svcCtx.IDGen.Next("OF")
	}
	if in.TargetType < 1 || in.TargetType > 5 || in.FeeScene < 1 || in.FeeScene > 3 {
		return nil, status.Error(codes.InvalidArgument, "valid target_type (1..5) and fee_scene (1..3) are required")
	}
	calcMode := in.CalcMode
	if calcMode < 1 || calcMode > 3 {
		calcMode = 3
	}
	rate, err := parseOptionalRate(in.Rate)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid rate: %v", err)
	}
	fixedFee, err := parseOptionalNonNegDecimal(in.FixedFee)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid fixed_fee: %v", err)
	}
	minFee, err := parseOptionalNonNegDecimal(in.MinFee)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid min_fee: %v", err)
	}
	maxFee, err := parseOptionalNonNegDecimal(in.MaxFee)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid max_fee: %v", err)
	}
	if maxFee.IsPositive() && minFee.GreaterThan(maxFee) {
		return nil, status.Error(codes.InvalidArgument, "min_fee cannot exceed max_fee")
	}
	tierMin, err := parseOptionalNonNegDecimal(in.TierMinAmount)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid tier_min_amount: %v", err)
	}
	tierMax, err := parseOptionalNonNegDecimal(in.TierMaxAmount)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid tier_max_amount: %v", err)
	}
	prio := in.Priority
	if prio <= 0 {
		prio = 100
	}
	st := int64(in.Status)
	if st != 1 && st != 2 {
		st = 1
	}

	existing, err := l.svcCtx.FeeRuleModel.FindOneByRuleCode(l.ctx, ruleCode)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query payout fee rule: %v", err)
	}
	if existing != nil {
		existing.TargetType = int64(in.TargetType)
		existing.TargetValue = strings.TrimSpace(in.TargetValue)
		existing.FeeScene = int64(in.FeeScene)
		existing.MethodCode = strings.ToUpper(strings.TrimSpace(in.MethodCode))
		existing.CountryCode = strings.ToUpper(strings.TrimSpace(in.CountryCode))
		existing.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))
		existing.ChannelCode = strings.TrimSpace(in.ChannelCode)
		existing.TierType = int64(in.TierType)
		existing.TierMinAmount = tierMin
		existing.TierMaxAmount = tierMax
		existing.CalcMode = int64(calcMode)
		existing.Rate = rate
		existing.FixedFee = fixedFee
		existing.MinFee = minFee
		existing.MaxFee = maxFee
		existing.FeeCurrency = strings.ToUpper(strings.TrimSpace(in.FeeCurrency))
		existing.Priority = prio
		existing.Version++
		existing.Status = st
		existing.Remark = truncateStr(strings.TrimSpace(in.Remark), 500)
		if err := l.svcCtx.FeeRuleModel.Update(l.ctx, existing); err != nil {
			return nil, status.Errorf(codes.Internal, "update payout fee rule: %v", err)
		}
		return &pb.UpsertPayoutFeeRuleResp{Item: feeRuleToPB(existing)}, nil
	}

	row := &model.TPayoutFeeRule{
		RuleCode:      ruleCode,
		TargetType:    int64(in.TargetType),
		TargetValue:   strings.TrimSpace(in.TargetValue),
		FeeScene:      int64(in.FeeScene),
		MethodCode:    strings.ToUpper(strings.TrimSpace(in.MethodCode)),
		CountryCode:   strings.ToUpper(strings.TrimSpace(in.CountryCode)),
		Currency:      strings.ToUpper(strings.TrimSpace(in.Currency)),
		ChannelCode:   strings.TrimSpace(in.ChannelCode),
		TierType:      int64(in.TierType),
		TierMinAmount: tierMin,
		TierMaxAmount: tierMax,
		CalcMode:      int64(calcMode),
		Rate:          rate,
		FixedFee:      fixedFee,
		MinFee:        minFee,
		MaxFee:        maxFee,
		FeeCurrency:   strings.ToUpper(strings.TrimSpace(in.FeeCurrency)),
		Priority:      prio,
		EffectiveAt:   time.Now().UTC().Truncate(time.Second),
		Version:       1,
		Status:        st,
		Remark:        truncateStr(strings.TrimSpace(in.Remark), 500),
	}
	res, err := l.svcCtx.FeeRuleModel.Insert(l.ctx, row)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert payout fee rule: %v", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		row.Id = id
	}
	return &pb.UpsertPayoutFeeRuleResp{Item: feeRuleToPB(row)}, nil
}

func feeRuleToPB(r *model.TPayoutFeeRule) *pb.PayoutFeeRuleInfo {
	return &pb.PayoutFeeRuleInfo{
		Id:            uint64(r.Id),
		RuleCode:      r.RuleCode,
		TargetType:    int32(r.TargetType),
		TargetValue:   r.TargetValue,
		FeeScene:      int32(r.FeeScene),
		MethodCode:    r.MethodCode,
		CountryCode:   r.CountryCode,
		Currency:      r.Currency,
		ChannelCode:   r.ChannelCode,
		TierType:      int32(r.TierType),
		TierMinAmount: r.TierMinAmount.String(),
		TierMaxAmount: r.TierMaxAmount.String(),
		CalcMode:      int32(r.CalcMode),
		Rate:          r.Rate.String(),
		FixedFee:      r.FixedFee.String(),
		MinFee:        r.MinFee.String(),
		MaxFee:        r.MaxFee.String(),
		FeeCurrency:   r.FeeCurrency,
		Priority:      r.Priority,
		Version:       uint64(r.Version),
		Status:        int32(r.Status),
		Remark:        r.Remark,
	}
}
