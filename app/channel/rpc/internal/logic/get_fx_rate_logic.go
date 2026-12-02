package logic

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/router"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
	"github.com/charliswen/trade_go/pkg/payutil"
)

// GetFxRateLogic 查询平台基准汇率（全链路使用 decimal，禁止 float64），
// 按「直查 -> 倒数换算 -> USD 锚定交叉汇率」三级回退返回 8 位高精度汇率。
type GetFxRateLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewGetFxRateLogic 创建基准汇率查询处理器。
func NewGetFxRateLogic(ctx context.Context, svcCtx *svc.ServiceContext) *GetFxRateLogic {
	return &GetFxRateLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// GetFxRate 查询 1 base_currency = rate quote_currency 的当前有效基准汇率。
func (l *GetFxRateLogic) GetFxRate(in *pb.GetFxRateReq) (*pb.GetFxRateResp, error) {
	base := payutil.NormalizeCurrencyCode(in.BaseCurrency)
	quote := payutil.NormalizeCurrencyCode(in.QuoteCurrency)
	if base == "" || quote == "" {
		return nil, status.Error(codes.InvalidArgument, "valid ISO 4217 base_currency and quote_currency are required")
	}

	if base == quote {
		return &pb.GetFxRateResp{
			BaseCurrency:  base,
			QuoteCurrency: quote,
			Rate:          "1.00000000",
			Source:        "IDENTITY",
			EffectiveAt:   time.Now().UTC().Format(time.RFC3339),
		}, nil
	}

	// 1. 直接查询 base -> quote
	direct, err := l.loadFxPair(base, quote)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "query fx rate %s/%s failed: %v", base, quote, err)
	}
	if direct != nil && direct.Rate.IsPositive() {
		return &pb.GetFxRateResp{
			BaseCurrency:  base,
			QuoteCurrency: quote,
			Rate:          direct.Rate.StringFixed(8),
			Source:        direct.Source,
			EffectiveAt:   direct.EffectiveAt.UTC().Format(time.RFC3339),
		}, nil
	}

	// 2. 反向倒数换算 quote -> base
	invRow, err := l.loadFxPair(quote, base)
	if err != nil {
		return nil, status.Errorf(codes.Internal, "query inverse fx rate %s/%s failed: %v", quote, base, err)
	}
	if invRow != nil && invRow.Rate.IsPositive() {
		invRate, calcErr := router.ComputeInverseRate(invRow.Rate)
		if calcErr == nil {
			return &pb.GetFxRateResp{
				BaseCurrency:  base,
				QuoteCurrency: quote,
				Rate:          invRate.StringFixed(8),
				Source:        invRow.Source + "_INV",
				EffectiveAt:   invRow.EffectiveAt.UTC().Format(time.RFC3339),
			}, nil
		}
	}

	// 3. 通过 USD 锚定币种计算交叉汇率
	if base != "USD" && quote != "USD" {
		basePerUSD, effBase, okBase, err := l.loadRatePerUSD(base)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "query pivot fx USD/%s failed: %v", base, err)
		}
		quotePerUSD, effQuote, okQuote, err := l.loadRatePerUSD(quote)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "query pivot fx USD/%s failed: %v", quote, err)
		}
		if okBase && okQuote {
			crossRate, calcErr := router.ComputeCrossRateViaPivot(basePerUSD, quotePerUSD)
			if calcErr == nil {
				eff := effBase
				if effQuote.Before(eff) {
					eff = effQuote
				}
				return &pb.GetFxRateResp{
					BaseCurrency:  base,
					QuoteCurrency: quote,
					Rate:          crossRate.StringFixed(8),
					Source:        "USD_CROSS",
					EffectiveAt:   eff.UTC().Format(time.RFC3339),
				}, nil
			}
		}
	}

	return nil, status.Errorf(codes.NotFound, "fx rate for %s/%s not found", base, quote)
}

func (l *GetFxRateLogic) loadFxPair(base, quote string) (*model.TFxRate, error) {
	if l.svcCtx.ConfigCache == nil {
		return nil, nil
	}
	row, err := l.svcCtx.ConfigCache.GetFxRate(l.ctx, base, quote)
	if err != nil {
		if errors.Is(err, sqlx.ErrNotFound) || errors.Is(err, sql.ErrNoRows) || errors.Is(err, model.ErrNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return row, nil
}

// loadRatePerUSD 获取 1 USD 折合多少单位 targetCurrency（优先直查 USD->target，否则取 target->USD 的倒数）。
func (l *GetFxRateLogic) loadRatePerUSD(target string) (decimal.Decimal, time.Time, bool, error) {
	direct, err := l.loadFxPair("USD", target)
	if err != nil {
		return decimal.Zero, time.Time{}, false, err
	}
	if direct != nil && direct.Rate.IsPositive() {
		return direct.Rate, direct.EffectiveAt, true, nil
	}
	rev, err := l.loadFxPair(target, "USD")
	if err != nil {
		return decimal.Zero, time.Time{}, false, err
	}
	if rev != nil && rev.Rate.IsPositive() {
		inv, calcErr := router.ComputeInverseRate(rev.Rate)
		if calcErr == nil {
			return inv, rev.EffectiveAt, true, nil
		}
	}
	return decimal.Zero, time.Time{}, false, nil
}
