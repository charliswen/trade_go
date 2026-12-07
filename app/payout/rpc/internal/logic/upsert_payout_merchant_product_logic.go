package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
)

// UpsertPayoutMerchantProductLogic 配置商户代付开通支付方式与单笔/日限额。
type UpsertPayoutMerchantProductLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertPayoutMerchantProductLogic 创建商户代付产品配置处理器。
func NewUpsertPayoutMerchantProductLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertPayoutMerchantProductLogic {
	return &UpsertPayoutMerchantProductLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertPayoutMerchantProduct 幂等写入或更新 t_payout_merchant_product。
func (l *UpsertPayoutMerchantProductLogic) UpsertPayoutMerchantProduct(in *pb.UpsertPayoutMerchantProductReq) (*pb.UpsertPayoutMerchantProductResp, error) {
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
		return nil, status.Errorf(codes.Internal, "query payout merchant product: %v", err)
	}
	if existing != nil {
		existing.MinAmount = minAmt
		existing.MaxAmount = maxAmt
		existing.DailyLimit = dailyLimit
		existing.Status = st
		existing.Remark = truncateStr(strings.TrimSpace(in.Remark), 250)
		if err := l.svcCtx.MerchantProductModel.Update(l.ctx, existing); err != nil {
			return nil, status.Errorf(codes.Internal, "update payout merchant product: %v", err)
		}
		return &pb.UpsertPayoutMerchantProductResp{Item: productToPB(existing)}, nil
	}
	row := &model.TPayoutMerchantProduct{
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
		return nil, status.Errorf(codes.Internal, "insert payout merchant product: %v", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		row.Id = id
	}
	return &pb.UpsertPayoutMerchantProductResp{Item: productToPB(row)}, nil
}

func productToPB(r *model.TPayoutMerchantProduct) *pb.PayoutMerchantProductInfo {
	return &pb.PayoutMerchantProductInfo{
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
