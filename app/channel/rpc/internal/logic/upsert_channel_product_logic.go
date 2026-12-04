package logic

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/router"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
	"github.com/charliswen/trade_go/pkg/conv"
	"github.com/charliswen/trade_go/pkg/money"
	"github.com/charliswen/trade_go/pkg/payutil"
)

// UpsertChannelProductLogic 处理管理后台新增或更新通道开通产品（t_channel_product）：
// 支持同一通道/MID 下针对同一种代收/代付方式配置多个不同限额档位（以 product_code 唯一区分），
// 校验国家/币种处于所属通道配置范围内，落库后广播淘汰产品缓存并写入审计日志。
type UpsertChannelProductLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertChannelProductLogic 创建通道产品写入处理器。
func NewUpsertChannelProductLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertChannelProductLogic {
	return &UpsertChannelProductLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertChannelProduct 新增或更新单个通道产品档位记录。
func (l *UpsertChannelProductLogic) UpsertChannelProduct(in *pb.UpsertChannelProductReq) (*pb.UpsertChannelProductResp, error) {
	productCode := strings.TrimSpace(in.ProductCode)
	acctCode := strings.TrimSpace(in.AccountCode)
	methodCode := strings.ToUpper(strings.TrimSpace(in.MethodCode))
	bizType := int64(in.BizType)
	if productCode == "" || acctCode == "" || methodCode == "" {
		return nil, status.Error(codes.InvalidArgument, "product_code, account_code and method_code are required")
	}
	if bizType != 1 && bizType != 2 {
		return nil, status.Error(codes.InvalidArgument, "biz_type must be 1 (payin) or 2 (payout)")
	}

	currency := payutil.NormalizeCurrencyCode(in.Currency)
	if currency == "" {
		return nil, status.Errorf(codes.InvalidArgument, "invalid currency %q", in.Currency)
	}
	countryCode := ""
	if strings.TrimSpace(in.CountryCode) != "" {
		countryCode = payutil.NormalizeCountryCode(in.CountryCode)
		if countryCode == "" {
			return nil, status.Errorf(codes.InvalidArgument, "invalid country_code %q", in.CountryCode)
		}
	}

	acc, err := l.svcCtx.AccountModel.FindOneByAccountCode(l.ctx, acctCode)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "channel account %q not found", acctCode)
		}
		return nil, status.Errorf(codes.Internal, "load channel account %q failed: %v", acctCode, err)
	}
	ch, err := l.svcCtx.ChannelModel.FindOne(l.ctx, acc.ChannelId)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "channel id %d not found", acc.ChannelId)
		}
		return nil, status.Errorf(codes.Internal, "load channel %d failed: %v", acc.ChannelId, err)
	}

	// 强约束：产品国家与币种必须处于通道主表配置的 supported_countries / supported_currencies 范围内
	if countryCode != "" && !router.MatchesScopeCSV(ch.SupportedCountries, countryCode) {
		return nil, status.Errorf(codes.InvalidArgument, "channel %q does not support country %q (configured: %q)", ch.ChannelCode, countryCode, ch.SupportedCountries)
	}
	if !router.MatchesScopeCSV(ch.SupportedCurrencies, currency) {
		return nil, status.Errorf(codes.InvalidArgument, "channel %q does not support currency %q (configured: %q)", ch.ChannelCode, currency, ch.SupportedCurrencies)
	}

	minAmt, err := parseOptionalDecimal(in.MinAmount)
	if err != nil || minAmt.IsNegative() {
		return nil, status.Errorf(codes.InvalidArgument, "invalid min_amount %q", in.MinAmount)
	}
	maxAmt, err := parseOptionalDecimal(in.MaxAmount)
	if err != nil || maxAmt.IsNegative() {
		return nil, status.Errorf(codes.InvalidArgument, "invalid max_amount %q", in.MaxAmount)
	}
	if maxAmt.IsPositive() && minAmt.GreaterThan(maxAmt) {
		return nil, status.Error(codes.InvalidArgument, "min_amount cannot exceed max_amount")
	}

	fixedAmounts := strings.TrimSpace(in.FixedAmounts)
	if fixedAmounts != "" {
		tokens := conv.CSVToSlice(fixedAmounts)
		normalized := make([]string, 0, len(tokens))
		for _, tok := range tokens {
			d, parseErr := money.Parse(tok)
			if parseErr != nil || !d.IsPositive() {
				return nil, status.Errorf(codes.InvalidArgument, "invalid fixed amount token %q", tok)
			}
			normalized = append(normalized, d.String())
		}
		fixedAmounts = conv.SliceToCSV(normalized)
	}

	integrationMode := int64(in.IntegrationMode)
	if integrationMode <= 0 {
		integrationMode = 1
	}
	st := int64(in.Status)
	if st <= 0 {
		st = 1
	}
	settleDays := int64(in.SettleDays)
	if settleDays < 0 {
		settleDays = 0
	}
	priority := int64(in.Priority)
	if priority <= 0 {
		priority = 100
	}
	productName := strings.TrimSpace(in.ProductName)
	if productName == "" {
		productName = productCode
	}

	existing, findErr := l.svcCtx.ProductModel.FindOneByProductCode(l.ctx, productCode)
	if findErr != nil && !errors.Is(findErr, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query channel product %q failed: %v", productCode, findErr)
	}

	deferPay := int64(2) // 默认下单即拉单
	if existing != nil && existing.DeferPay > 0 {
		deferPay = existing.DeferPay
	}

	row := &model.TChannelProduct{
		ProductCode:       productCode,
		ProductName:       productName,
		ChannelId:         ch.Id,
		ChannelCode:       ch.ChannelCode,
		ChannelAccountId:  acc.Id,
		AccountCode:       acc.AccountCode,
		BizType:           bizType,
		MethodCode:        methodCode,
		CountryCode:       countryCode,
		Currency:          currency,
		ChannelMethodCode: strings.TrimSpace(in.ChannelMethodCode),
		IntegrationMode:   integrationMode,
		DeferPay:          deferPay,
		MinAmount:         minAmt,
		MaxAmount:         maxAmt,
		FixedAmounts:      fixedAmounts,
		Support3Ds:        boolToInt64(in.Support_3Ds),
		SupportPreauth:    boolToInt64(in.SupportPreauth),
		SupportRefund:     boolToInt64(in.SupportRefund),
		SettleDays:        settleDays,
		Priority:          priority,
		Status:            st,
		Remark:            strings.TrimSpace(in.Remark),
	}

	action := "CREATE"
	var beforeSnap string
	if existing == nil {
		res, insErr := l.svcCtx.ProductModel.Insert(l.ctx, row)
		if insErr != nil {
			return nil, status.Errorf(codes.Internal, "insert channel product %q failed: %v", productCode, insErr)
		}
		if id, idErr := res.LastInsertId(); idErr == nil {
			row.Id = id
		}
	} else {
		action = "UPDATE"
		if b, mErr := json.Marshal(existing); mErr == nil {
			beforeSnap = string(b)
		}
		row.Id = existing.Id
		if updErr := l.svcCtx.ProductModel.Update(l.ctx, row); updErr != nil {
			return nil, status.Errorf(codes.Internal, "update channel product %q failed: %v", productCode, updErr)
		}
	}

	// 广播热更新淘汰对应业务/国家/币种维度的产品二级缓存
	if l.svcCtx.ConfigCache != nil {
		if existing != nil && (existing.BizType != row.BizType || existing.CountryCode != row.CountryCode || existing.Currency != row.Currency) {
			_ = l.svcCtx.ConfigCache.InvalidateProducts(l.ctx, existing.BizType, existing.CountryCode, existing.Currency, "upsert_product_old:"+productCode)
		}
		_ = l.svcCtx.ConfigCache.InvalidateProducts(l.ctx, row.BizType, row.CountryCode, row.Currency, "upsert_product:"+productCode)
	}

	if l.svcCtx.AuditLogModel != nil {
		afterBytes, _ := json.Marshal(row)
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    3, // 3: t_channel_product
			TargetId:      row.Id,
			ChannelCode:   ch.ChannelCode,
			Action:        action,
			BeforeData:    nullString(beforeSnap),
			AfterData:     nullString(string(afterBytes)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        row.Remark,
		})
	}

	if reloaded, err := l.svcCtx.ProductModel.FindOneByProductCode(l.ctx, productCode); err == nil && reloaded != nil {
		row = reloaded
	}
	return &pb.UpsertChannelProductResp{
		Id:          uint64(row.Id),
		ProductCode: row.ProductCode,
		Product:     buildChannelProductInfo(row),
	}, nil
}

func buildChannelProductInfo(row *model.TChannelProduct) *pb.ChannelProductInfo {
	if row == nil {
		return nil
	}
	return &pb.ChannelProductInfo{
		Id:                uint64(row.Id),
		ProductCode:       row.ProductCode,
		ProductName:       row.ProductName,
		ChannelId:         uint64(row.ChannelId),
		ChannelCode:       row.ChannelCode,
		ChannelAccountId:  uint64(row.ChannelAccountId),
		AccountCode:       row.AccountCode,
		BizType:           int32(row.BizType),
		MethodCode:        row.MethodCode,
		CountryCode:       row.CountryCode,
		Currency:          row.Currency,
		ChannelMethodCode: row.ChannelMethodCode,
		IntegrationMode:   int32(row.IntegrationMode),
		MinAmount:         row.MinAmount.StringFixed(6),
		MaxAmount:         row.MaxAmount.StringFixed(6),
		FixedAmounts:      row.FixedAmounts,
		Support_3Ds:       row.Support3Ds == 1,
		SupportPreauth:    row.SupportPreauth == 1,
		SupportRefund:     row.SupportRefund == 1,
		SettleDays:        int32(row.SettleDays),
		Priority:          int32(row.Priority),
		Status:            int32(row.Status),
		Remark:            row.Remark,
		CreatedAt:         row.CreatedAt.UTC().Format(time.RFC3339),
	}
}
