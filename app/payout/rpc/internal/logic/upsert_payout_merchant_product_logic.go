package logic

import (
	"context"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/payout/domain"
	"github.com/charliswen/trade_go/app/payout/model"
	"github.com/charliswen/trade_go/app/payout/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/payout/rpc/pb"
)

// UpsertPayoutMerchantProductLogic 负责开通或修改代付商户产品与交易限额。
type UpsertPayoutMerchantProductLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertPayoutMerchantProductLogic 创建代付商户产品保存处理器。
func NewUpsertPayoutMerchantProductLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertPayoutMerchantProductLogic {
	return &UpsertPayoutMerchantProductLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertPayoutMerchantProduct 校验方式/国家/币种/十进制限额区间后：
// id=0 时按五元组 (merchant_id, app_id, method_code, country_code, currency) 幂等新增或更新；
// id>0 时更新指定记录并同时清理新旧索引缓存。
func (l *UpsertPayoutMerchantProductLogic) UpsertPayoutMerchantProduct(in *pb.UpsertPayoutMerchantProductReq) (*pb.UpsertPayoutMerchantProductResp, error) {
	methodCode, err := domain.NormalizeMethodCode(in.MethodCode, true)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	countryCode, err := domain.NormalizeCountryCode(in.CountryCode)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	currency, err := domain.NormalizeCurrency(in.Currency, true)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	minAmt, err := domain.ParseNonNegativeDecimal(in.MinAmount, "min_amount")
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	maxAmt, err := domain.ParseNonNegativeDecimal(in.MaxAmount, "max_amount")
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	dailyLimit, err := domain.ParseNonNegativeDecimal(in.DailyLimit, "daily_limit")
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if err := domain.ValidateAmountLimits(minAmt, maxAmt, dailyLimit); err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}

	st := in.Status
	if st == 0 {
		st = 1
	}
	if st != 1 && st != 2 {
		return nil, status.Error(codes.InvalidArgument, "status must be 1 (enabled) or 2 (disabled)")
	}
	remark := strings.TrimSpace(in.Remark)
	if len(remark) > 255 {
		return nil, status.Error(codes.InvalidArgument, "remark exceeds 255 characters")
	}

	if in.Id == 0 {
		if in.MerchantId == 0 {
			return nil, status.Error(codes.InvalidArgument, "merchant_id is required")
		}
		existing, err := l.svcCtx.MerchantProductModel.FindOneByMerchantIdAppIdMethodCodeCountryCodeCurrency(
			l.ctx, int64(in.MerchantId), int64(in.AppId), methodCode, countryCode, currency,
		)
		if err != nil && !errors.Is(err, model.ErrNotFound) {
			return nil, status.Errorf(codes.Internal, "query payout merchant product failed: %v", err)
		}
		if existing != nil {
			existing.MinAmount = minAmt
			existing.MaxAmount = maxAmt
			existing.DailyLimit = dailyLimit
			existing.Status = int64(st)
			existing.Remark = remark
			if err := l.svcCtx.MerchantProductModel.Update(l.ctx, existing); err != nil {
				return nil, status.Errorf(codes.Internal, "update payout merchant product failed: %v", err)
			}
			_ = l.svcCtx.MerchantProductModel.EvictCache(l.ctx, existing.Id, existing.MerchantId, existing.AppId, existing.MethodCode, existing.CountryCode, existing.Currency)
			updated, err := l.svcCtx.MerchantProductModel.FindOne(l.ctx, existing.Id)
			if err != nil {
				return nil, status.Errorf(codes.Internal, "reload payout merchant product failed: %v", err)
			}
			return &pb.UpsertPayoutMerchantProductResp{Item: toPayoutMerchantProductInfo(updated)}, nil
		}

		res, err := l.svcCtx.MerchantProductModel.Insert(l.ctx, &model.TPayoutMerchantProduct{
			MerchantId:  int64(in.MerchantId),
			AppId:       int64(in.AppId),
			MethodCode:  methodCode,
			CountryCode: countryCode,
			Currency:    currency,
			MinAmount:   minAmt,
			MaxAmount:   maxAmt,
			DailyLimit:  dailyLimit,
			Status:      int64(st),
			Remark:      remark,
		})
		if err != nil {
			if isDuplicateEntryErr(err) {
				return nil, status.Error(codes.AlreadyExists, "payout merchant product already exists")
			}
			return nil, status.Errorf(codes.Internal, "insert payout merchant product failed: %v", err)
		}
		id, err := res.LastInsertId()
		if err != nil {
			return nil, status.Errorf(codes.Internal, "read inserted payout merchant product id failed: %v", err)
		}
		created, err := l.svcCtx.MerchantProductModel.FindOne(l.ctx, id)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "load created payout merchant product failed: %v", err)
		}
		return &pb.UpsertPayoutMerchantProductResp{Item: toPayoutMerchantProductInfo(created)}, nil
	}

	current, err := l.svcCtx.MerchantProductModel.FindOne(l.ctx, int64(in.Id))
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "payout merchant product not found")
		}
		return nil, status.Errorf(codes.Internal, "query payout merchant product failed: %v", err)
	}
	if in.MerchantId > 0 && int64(in.MerchantId) != current.MerchantId {
		return nil, status.Error(codes.InvalidArgument, "cannot change merchant_id of existing product")
	}

	oldAppID := current.AppId
	oldMethod := current.MethodCode
	oldCountry := current.CountryCode
	oldCurrency := current.Currency
	newAppID := int64(in.AppId)

	if newAppID != oldAppID || methodCode != oldMethod || countryCode != oldCountry || currency != oldCurrency {
		if dup, err := l.svcCtx.MerchantProductModel.FindOneByMerchantIdAppIdMethodCodeCountryCodeCurrency(
			l.ctx, current.MerchantId, newAppID, methodCode, countryCode, currency,
		); err == nil && dup != nil && dup.Id != current.Id {
			return nil, status.Error(codes.AlreadyExists, "payout merchant product with same key already exists")
		} else if err != nil && !errors.Is(err, model.ErrNotFound) {
			return nil, status.Errorf(codes.Internal, "check duplicate payout merchant product failed: %v", err)
		}
	}

	current.AppId = newAppID
	current.MethodCode = methodCode
	current.CountryCode = countryCode
	current.Currency = currency
	current.MinAmount = minAmt
	current.MaxAmount = maxAmt
	current.DailyLimit = dailyLimit
	current.Status = int64(st)
	current.Remark = remark
	if err := l.svcCtx.MerchantProductModel.Update(l.ctx, current); err != nil {
		if isDuplicateEntryErr(err) {
			return nil, status.Error(codes.AlreadyExists, "payout merchant product already exists")
		}
		return nil, status.Errorf(codes.Internal, "update payout merchant product failed: %v", err)
	}
	_ = l.svcCtx.MerchantProductModel.EvictCache(l.ctx, current.Id, current.MerchantId, oldAppID, oldMethod, oldCountry, oldCurrency)
	_ = l.svcCtx.MerchantProductModel.EvictCache(l.ctx, current.Id, current.MerchantId, current.AppId, current.MethodCode, current.CountryCode, current.Currency)

	updated, err := l.svcCtx.MerchantProductModel.FindOne(l.ctx, current.Id)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "reload payout merchant product failed: %v", err)
	}
	return &pb.UpsertPayoutMerchantProductResp{Item: toPayoutMerchantProductInfo(updated)}, nil
}
