package logic

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/payin/domain"
	"github.com/charliswen/trade_go/app/payin/model"
	"github.com/charliswen/trade_go/app/payin/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/payin/rpc/pb"
)

// UpsertPayinFeeRuleLogic 负责新增或修订代收及默认/退款/拒付处理费规则（修订自动递增版本号）。
type UpsertPayinFeeRuleLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertPayinFeeRuleLogic 创建代收收费规则保存处理器。
func NewUpsertPayinFeeRuleLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertPayinFeeRuleLogic {
	return &UpsertPayinFeeRuleLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertPayinFeeRule 校验规则维度、场景与十进制费率边界后，按 id>0 或既有 rule_code 更新（version+1），否则新增（version=1）。
func (l *UpsertPayinFeeRuleLogic) UpsertPayinFeeRule(in *pb.UpsertPayinFeeRuleReq) (*pb.UpsertPayinFeeRuleResp, error) {
	targetType, targetValue, err := domain.NormalizeFeeRuleTarget(in.TargetType, in.TargetValue)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if err := domain.ValidatePayinFeeScene(in.FeeScene); err != nil {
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
	if err := domain.ValidatePayinFeeValues(in.CalcMode, rate, fixedFee, minFee, maxFee); err != nil {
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

	var current *model.TPayinFeeRule
	if in.Id > 0 {
		current, err = l.svcCtx.FeeRuleModel.FindOne(l.ctx, int64(in.Id))
		if err != nil {
			if errors.Is(err, model.ErrNotFound) {
				return nil, status.Error(codes.NotFound, "payin fee rule not found")
			}
			return nil, status.Errorf(codes.Internal, "query payin fee rule failed: %v", err)
		}
	} else if rawRuleCode != "" {
		existing, err := l.svcCtx.FeeRuleModel.FindOneByRuleCode(l.ctx, rawRuleCode)
		if err != nil && !errors.Is(err, model.ErrNotFound) {
			return nil, status.Errorf(codes.Internal, "query payin fee rule by rule_code failed: %v", err)
		}
		current = existing
	}

	if current == nil {
		ruleCode := rawRuleCode
		if ruleCode == "" {
			ruleCode, err = domain.GenerateFeeRuleCode()
			if err != nil {
				return nil, status.Errorf(codes.Internal, "generate payin rule_code failed: %v", err)
			}
		}
		res, err := l.svcCtx.FeeRuleModel.Insert(l.ctx, &model.TPayinFeeRule{
			RuleCode:    ruleCode,
			TargetType:  int64(targetType),
			TargetValue: targetValue,
			FeeScene:    int64(in.FeeScene),
			MethodCode:  methodCode,
			CountryCode: countryCode,
			Currency:    currency,
			ChannelCode: channelCode,
			CalcMode:    int64(in.CalcMode),
			Rate:        rate,
			FixedFee:    fixedFee,
			MinFee:      minFee,
			MaxFee:      maxFee,
			FeeCurrency: feeCurrency,
			Priority:    int64(priority),
			EffectiveAt: effectiveAt,
			ExpiredAt:   expiredAt,
			Version:     1,
			Status:      int64(st),
			Remark:      remark,
		})
		if err != nil {
			if isDuplicateEntryErr(err) {
				return nil, status.Error(codes.AlreadyExists, "payin fee rule_code already exists")
			}
			return nil, status.Errorf(codes.Internal, "insert payin fee rule failed: %v", err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return nil, status.Errorf(codes.Internal, "read inserted payin fee rule id failed: %v", err)
		}
		created, err := l.svcCtx.FeeRuleModel.FindOne(l.ctx, id)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "load created payin fee rule failed: %v", err)
		}
		return &pb.UpsertPayinFeeRuleResp{Item: toPayinFeeRuleInfo(created)}, nil
	}

	oldRuleCode := current.RuleCode
	if rawRuleCode != "" && rawRuleCode != oldRuleCode {
		if dup, err := l.svcCtx.FeeRuleModel.FindOneByRuleCode(l.ctx, rawRuleCode); err == nil && dup != nil && dup.Id != current.Id {
			return nil, status.Error(codes.AlreadyExists, "payin fee rule_code already exists")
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
			return nil, status.Error(codes.AlreadyExists, "payin fee rule_code already exists")
		}
		return nil, status.Errorf(codes.Internal, "update payin fee rule failed: %v", err)
	}
	_ = l.svcCtx.FeeRuleModel.EvictCache(l.ctx, current.Id, oldRuleCode)
	_ = l.svcCtx.FeeRuleModel.EvictCache(l.ctx, current.Id, current.RuleCode)

	updated, err := l.svcCtx.FeeRuleModel.FindOne(l.ctx, current.Id)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload payin fee rule failed: %v", err)
	}
	return &pb.UpsertPayinFeeRuleResp{Item: toPayinFeeRuleInfo(updated)}, nil
}
