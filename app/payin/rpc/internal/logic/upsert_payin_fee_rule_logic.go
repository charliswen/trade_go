package logic

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
	"trade_go/pkg/money"
)

// UpsertPayinFeeRuleLogic 新增或更新商户代收及争议收费规则（纯 decimal 精确费率，支持版本递增）。
type UpsertPayinFeeRuleLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertPayinFeeRuleLogic 创建商户收费规则维护处理器。
func NewUpsertPayinFeeRuleLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertPayinFeeRuleLogic {
	return &UpsertPayinFeeRuleLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertPayinFeeRule 按 rule_code 新增或更新 t_payin_fee_rule。
func (l *UpsertPayinFeeRuleLogic) UpsertPayinFeeRule(in *pb.UpsertPayinFeeRuleReq) (*pb.UpsertPayinFeeRuleResp, error) {
	ruleCode := strings.TrimSpace(in.RuleCode)
	if ruleCode == "" {
		ruleCode = l.svcCtx.IDGen.Next("FR")
	}
	if in.TargetType < 1 || in.TargetType > 5 || in.FeeScene < 1 || in.FeeScene > 6 {
		return nil, status.Error(codes.InvalidArgument, "valid target_type (1..5) and fee_scene (1..6) are required")
	}
	calcMode := in.CalcMode
	if calcMode < 1 || calcMode > 4 {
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
		return nil, status.Errorf(codes.Internal, "query payin fee rule: %v", err)
	}
	if existing != nil {
		existing.TargetType = int64(in.TargetType)
		existing.TargetValue = strings.TrimSpace(in.TargetValue)
		existing.FeeScene = int64(in.FeeScene)
		existing.MethodCode = strings.ToUpper(strings.TrimSpace(in.MethodCode))
		existing.CountryCode = strings.ToUpper(strings.TrimSpace(in.CountryCode))
		existing.Currency = strings.ToUpper(strings.TrimSpace(in.Currency))
		existing.ChannelCode = strings.TrimSpace(in.ChannelCode)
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
			return nil, status.Errorf(codes.Internal, "update payin fee rule: %v", err)
		}
		return &pb.UpsertPayinFeeRuleResp{Item: feeRuleToPB(existing)}, nil
	}

	row := &model.TPayinFeeRule{
		RuleCode:    ruleCode,
		TargetType:  int64(in.TargetType),
		TargetValue: strings.TrimSpace(in.TargetValue),
		FeeScene:    int64(in.FeeScene),
		MethodCode:  strings.ToUpper(strings.TrimSpace(in.MethodCode)),
		CountryCode: strings.ToUpper(strings.TrimSpace(in.CountryCode)),
		Currency:    strings.ToUpper(strings.TrimSpace(in.Currency)),
		ChannelCode: strings.TrimSpace(in.ChannelCode),
		CalcMode:    int64(calcMode),
		Rate:        rate,
		FixedFee:    fixedFee,
		MinFee:      minFee,
		MaxFee:      maxFee,
		FeeCurrency: strings.ToUpper(strings.TrimSpace(in.FeeCurrency)),
		Priority:    prio,
		EffectiveAt: time.Now().UTC().Truncate(time.Second),
		Version:     1,
		Status:      st,
		Remark:      truncateStr(strings.TrimSpace(in.Remark), 500),
	}
	res, err := l.svcCtx.FeeRuleModel.Insert(l.ctx, row)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert payin fee rule: %v", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		row.Id = id
	}
	return &pb.UpsertPayinFeeRuleResp{Item: feeRuleToPB(row)}, nil
}

func parseOptionalRate(raw string) (decimal.Decimal, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return decimal.Zero, nil
	}
	d, err := money.Parse(trimmed)
	if err != nil {
		return decimal.Zero, err
	}
	if d.IsNegative() || d.GreaterThan(decimal.NewFromInt(1)) {
		return decimal.Zero, errors.New("rate must be in [0, 1]")
	}
	return d, nil
}

func feeRuleToPB(r *model.TPayinFeeRule) *pb.PayinFeeRuleInfo {
	return &pb.PayinFeeRuleInfo{
		Id:          uint64(r.Id),
		RuleCode:    r.RuleCode,
		TargetType:  int32(r.TargetType),
		TargetValue: r.TargetValue,
		FeeScene:    int32(r.FeeScene),
		MethodCode:  r.MethodCode,
		CountryCode: r.CountryCode,
		Currency:    r.Currency,
		ChannelCode: r.ChannelCode,
		CalcMode:    int32(r.CalcMode),
		Rate:        r.Rate.String(),
		FixedFee:    r.FixedFee.String(),
		MinFee:      r.MinFee.String(),
		MaxFee:      r.MaxFee.String(),
		FeeCurrency: r.FeeCurrency,
		Priority:    r.Priority,
		Version:     uint64(r.Version),
		Status:      int32(r.Status),
		Remark:      r.Remark,
	}
}
