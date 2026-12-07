package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
	"trade_go/pkg/money"
)

// UpsertPayinMerchantProductLogic 配置商户代收开通支付方式与单笔/日限额。
type UpsertPayinMerchantProductLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertPayinMerchantProductLogic 创建商户代收产品配置处理器。
func NewUpsertPayinMerchantProductLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertPayinMerchantProductLogic {
	return &UpsertPayinMerchantProductLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertPayinMerchantProduct 按 (merchant_id, app_id, method_code, country_code, currency) 幂等写入或更新。
func (l *UpsertPayinMerchantProductLogic) UpsertPayinMerchantProduct(in *pb.UpsertPayinMerchantProductReq) (*pb.UpsertPayinMerchantProductResp, error) {
	methodCode := strings.ToUpper(strings.TrimSpace(in.MethodCode))
	countryCode := strings.ToUpper(strings.TrimSpace(in.CountryCode))
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	if in.MerchantId == 0 || methodCode == "" || currency == "" {
		return nil, status.Error(codes.InvalidArgument, "merchant_id, method_code and currency are required")
	}

	minAmt, err := parseOptionalNonNegDecimal(in.MinAmount)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid min_amount: %v", err)
	}
	maxAmt, err := parseOptionalNonNegDecimal(in.MaxAmount)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid max_amount: %v", err)
	}
	if maxAmt.IsPositive() && minAmt.GreaterThan(maxAmt) {
		return nil, status.Error(codes.InvalidArgument, "min_amount cannot exceed max_amount")
	}
	dailyLimit, err := parseOptionalNonNegDecimal(in.DailyLimit)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid daily_limit: %v", err)
	}
	st := int64(in.Status)
	if st != 1 && st != 2 {
		st = 1
	}

	existing, err := l.svcCtx.MerchantProductModel.FindOneByMerchantIdAppIdMethodCodeCountryCodeCurrency(
		l.ctx, int64(in.MerchantId), int64(in.AppId), methodCode, countryCode, currency,
	)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query payin merchant product: %v", err)
	}
	if existing != nil {
		existing.MinAmount = minAmt
		existing.MaxAmount = maxAmt
		existing.DailyLimit = dailyLimit
		existing.Status = st
		existing.Remark = truncateStr(strings.TrimSpace(in.Remark), 250)
		if err := l.svcCtx.MerchantProductModel.Update(l.ctx, existing); err != nil {
			return nil, status.Errorf(codes.Internal, "update payin merchant product: %v", err)
		}
		return &pb.UpsertPayinMerchantProductResp{Item: merchantProductToPB(existing)}, nil
	}

	row := &model.TPayinMerchantProduct{
		MerchantId:  int64(in.MerchantId),
		AppId:       int64(in.AppId),
		MethodCode:  methodCode,
		CountryCode: countryCode,
		Currency:    currency,
		MinAmount:   minAmt,
		MaxAmount:   maxAmt,
		DailyLimit:  dailyLimit,
		Status:      st,
		Remark:      truncateStr(strings.TrimSpace(in.Remark), 250),
	}
	res, err := l.svcCtx.MerchantProductModel.Insert(l.ctx, row)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "insert payin merchant product: %v", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		row.Id = id
	}
	return &pb.UpsertPayinMerchantProductResp{Item: merchantProductToPB(row)}, nil
}

func parseOptionalNonNegDecimal(raw string) (decimal.Decimal, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return decimal.Zero, nil
	}
	d, err := money.Parse(trimmed)
	if err != nil {
		return decimal.Zero, err
	}
	if d.IsNegative() {
		return decimal.Zero, errors.New("must be non-negative")
	}
	return money.RoundAmount(d), nil
}

func merchantProductToPB(r *model.TPayinMerchantProduct) *pb.PayinMerchantProductInfo {
	return &pb.PayinMerchantProductInfo{
		Id:          uint64(r.Id),
		MerchantId:  uint64(r.MerchantId),
		AppId:       uint64(r.AppId),
		MethodCode:  r.MethodCode,
		CountryCode: r.CountryCode,
		Currency:    r.Currency,
		MinAmount:   r.MinAmount.String(),
		MaxAmount:   r.MaxAmount.String(),
		DailyLimit:  r.DailyLimit.String(),
		Status:      int32(r.Status),
		Remark:      r.Remark,
	}
}
