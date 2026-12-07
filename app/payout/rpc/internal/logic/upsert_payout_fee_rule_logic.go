package logic

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/payout/domain"
	"github.com/charliswen/trade_go/app/payout/model"
	"github.com/charliswen/trade_go/app/payout/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/payout/rpc/pb"
)

// UpsertPayoutFeeRuleLogic 负责新增或修订代付及部分成功退回阶梯收费规则（修订自动递增版本号）。
type UpsertPayoutFeeRuleLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertPayoutFeeRuleLogic 创建代付收费规则保存处理器。
func NewUpsertPayoutFeeRuleLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertPayoutFeeRuleLogic {
	return &UpsertPayoutFeeRuleLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertPayoutFeeRule 校验规则维度、场景、阶梯区间与十进制费率边界后，
// 按 id>0 或既有 rule_code 更新（version+1），否则新增（version=1）。
func (l *UpsertPayoutFeeRuleLogic) UpsertPayoutFeeRule(in *pb.UpsertPayoutFeeRuleReq) (*pb.UpsertPayoutFeeRuleResp, error) {
	targetType, targetValue, err := domain.NormalizeFeeRuleTarget(in.TargetType, in.TargetValue)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if err := domain.ValidatePayoutFeeScene(in.FeeScene); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	methodCode, err := domain.NormalizeMethodCode(in.MethodCode, false)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	countryCode, err := domain.NormalizeCountryCode(in.CountryCode)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	currency, err := domain.NormalizeCurrency(in.Currency, false)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	feeCurrency, err := domain.NormalizeCurrency(in.FeeCurrency, false)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	channelCode := strings.ToUpper(strings.TrimSpace(in.ChannelCode))
	if len(channelCode) > 64 {
		return nil, status.Error(codes.InvalidArgument, "channel_code exceeds 64 characters")
	}

	rawTierMin, err := domain.ParseNonNegativeDecimal(in.TierMinAmount, "tier_min_amount")
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	rawTierMax, err := domain.ParseNonNegativeDecimal(in.TierMaxAmount, "tier_max_amount")
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	tierMin, tierMax, err := domain.ValidateTierRange(in.TierType, rawTierMin, rawTierMax)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	rate, err := domain.ParseNonNegativeDecimal(in.Rate, "rate")
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	fixedFee, err := domain.ParseNonNegativeDecimal(in.FixedFee, "fixed_fee")
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	minFee, err := domain.ParseNonNegativeDecimal(in.MinFee, "min_fee")
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	maxFee, err := domain.ParseNonNegativeDecimal(in.MaxFee, "max_fee")
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if err := domain.ValidatePayoutFeeValues(in.CalcMode, rate, fixedFee, minFee, maxFee); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	priority := in.Priority
	if priority <= 0 {
		priority = 100
	}
	st := in.Status
	if st == 0 {
		st = 1
	}
	if st != 1 && st != 2 {
		return nil, status.Error(codes.InvalidArgument, "status must be 1 (enabled) or 2 (disabled)")
	}
	remark := strings.TrimSpace(in.Remark)
	if len(remark) > 512 {
		return nil, status.Error(codes.InvalidArgument, "remark exceeds 512 characters")
	}

	effectiveAt := time.Now().UTC()
	if strings.TrimSpace(in.EffectiveAt) != "" {
		effNull, err := domain.ParseOptionalRFC3339(in.EffectiveAt)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
		effectiveAt = effNull.Time
	}
	expiredAt, err := domain.ParseOptionalRFC3339(in.ExpiredAt)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if err := domain.ValidateEffectiveWindow(effectiveAt, expiredAt); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	rawRuleCode := strings.TrimSpace(in.RuleCode)
	if rawRuleCode != "" {
		rawRuleCode, err = domain.ValidateRuleCode(rawRuleCode)
		if err != nil {
			return nil, status.Error(codes.InvalidArgument, err.Error())
		}
	}

	var current *model.TPayoutFeeRule
	if in.Id > 0 {
		current, err = l.svcCtx.FeeRuleModel.FindOne(l.ctx, int64(in.Id))
		if err != nil {
			if errors.Is(err, model.ErrNotFound) {
				return nil, status.Error(codes.NotFound, "payout fee rule not found")
			}
			return nil, status.Errorf(codes.Internal, "query payout fee rule failed: %v", err)
		}
	} else if rawRuleCode != "" {
		existing, err := l.svcCtx.FeeRuleModel.FindOneByRuleCode(l.ctx, rawRuleCode)
		if err != nil && !errors.Is(err, model.ErrNotFound) {
			return nil, status.Errorf(codes.Internal, "query payout fee rule by rule_code failed: %v", err)
		}
		current = existing
	}

	if current == nil {
		ruleCode := rawRuleCode
		if ruleCode == "" {
			ruleCode, err = domain.GenerateFeeRuleCode()
			if err != nil {
				return nil, status.Errorf(codes.Internal, "generate payout rule_code failed: %v", err)
			}
		}
		res, err := l.svcCtx.FeeRuleModel.Insert(l.ctx, &model.TPayoutFeeRule{
			RuleCode:      ruleCode,
			TargetType:    int64(targetType),
			TargetValue:   targetValue,
			FeeScene:      int64(in.FeeScene),
			MethodCode:    methodCode,
			CountryCode:   countryCode,
			Currency:      currency,
			ChannelCode:   channelCode,
			TierType:      int64(in.TierType),
			TierMinAmount: tierMin,
			TierMaxAmount: tierMax,
			CalcMode:      int64(in.CalcMode),
			Rate:          rate,
			FixedFee:      fixedFee,
			MinFee:        minFee,
			MaxFee:        maxFee,
			FeeCurrency:   feeCurrency,
			Priority:      int64(priority),
			EffectiveAt:   effectiveAt,
			ExpiredAt:     expiredAt,
			Version:       1,
			Status:        int64(st),
			Remark:        remark,
		})
		if err != nil {
			if isDuplicateEntryErr(err) {
				return nil, status.Error(codes.AlreadyExists, "payout fee rule_code already exists")
			}
			return nil, status.Errorf(codes.Internal, "insert payout fee rule failed: %v", err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return nil, status.Errorf(codes.Internal, "read inserted payout fee rule id failed: %v", err)
		}
		created, err := l.svcCtx.FeeRuleModel.FindOne(l.ctx, id)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "load created payout fee rule failed: %v", err)
		}
		return &pb.UpsertPayoutFeeRuleResp{Item: toPayoutFeeRuleInfo(created)}, nil
	}

	oldRuleCode := current.RuleCode
	if rawRuleCode != "" && rawRuleCode != oldRuleCode {
		if dup, err := l.svcCtx.FeeRuleModel.FindOneByRuleCode(l.ctx, rawRuleCode); err == nil && dup != nil && dup.Id != current.Id {
			return nil, status.Error(codes.AlreadyExists, "payout fee rule_code already exists")
		} else if err != nil && !errors.Is(err, model.ErrNotFound) {
			return nil, status.Errorf(codes.Internal, "check duplicate rule_code failed: %v", err)
		}
		current.RuleCode = rawRuleCode
	}

	current.TargetType = int64(targetType)
	current.TargetValue = targetValue
	current.FeeScene = int64(in.FeeScene)
	current.MethodCode = methodCode
	current.CountryCode = countryCode
	current.Currency = currency
	current.ChannelCode = channelCode
	current.TierType = int64(in.TierType)
	current.TierMinAmount = tierMin
	current.TierMaxAmount = tierMax
	current.CalcMode = int64(in.CalcMode)
	current.Rate = rate
	current.FixedFee = fixedFee
	current.MinFee = minFee
	current.MaxFee = maxFee
	current.FeeCurrency = feeCurrency
	current.Priority = int64(priority)
	current.EffectiveAt = effectiveAt
	current.ExpiredAt = expiredAt
	current.Version++
	current.Status = int64(st)
	current.Remark = remark

	if err := l.svcCtx.FeeRuleModel.Update(l.ctx, current); err != nil {
		if isDuplicateEntryErr(err) {
			return nil, status.Error(codes.AlreadyExists, "payout fee rule_code already exists")
		}
		return nil, status.Errorf(codes.Internal, "update payout fee rule failed: %v", err)
	}
	_ = l.svcCtx.FeeRuleModel.EvictCache(l.ctx, current.Id, oldRuleCode)
	_ = l.svcCtx.FeeRuleModel.EvictCache(l.ctx, current.Id, current.RuleCode)

	updated, err := l.svcCtx.FeeRuleModel.FindOne(l.ctx, current.Id)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload payout fee rule failed: %v", err)
	}
	return &pb.UpsertPayoutFeeRuleResp{Item: toPayoutFeeRuleInfo(updated)}, nil
}
