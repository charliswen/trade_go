package logic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	sq "github.com/Masterminds/squirrel"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/adapter"
	"github.com/charliswen/trade_go/app/channel/governor"
	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/router"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
	"github.com/charliswen/trade_go/pkg/conv"
	"github.com/charliswen/trade_go/pkg/httpx"
	"github.com/charliswen/trade_go/pkg/money"
	"github.com/charliswen/trade_go/pkg/payutil"
)

// SaveChannelAccountSetupLogic 处理管理后台「一页式上游商户配置」保存：
//  1. 根据勾选开放的代收/代付方式动态激活 ConfigSchema 业务分组（payin / payout），未开通的分组不强求填凭据；
//  2. 编辑态未重填的敏感密钥自动从已有密文合并保留，避免运营调限额/费率时反复粘贴密钥；
//  3. 全部产品与成本规则前置校验通过后再落库，防止半截脏数据；
//  4. 一次保存同步完成商户账户、勾选产品、默认成功交易成本规则写入，并支持软停用取消勾选的历史产品及全集群热更新。
type SaveChannelAccountSetupLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewSaveChannelAccountSetupLogic 创建一页式商户配置保存处理器。
func NewSaveChannelAccountSetupLogic(ctx context.Context, svcCtx *svc.ServiceContext) *SaveChannelAccountSetupLogic {
	return &SaveChannelAccountSetupLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

type validatedSetupProduct struct {
	productCode       string
	productName       string
	bizType           int64
	methodCode        string
	countryCode       string
	currency          string
	channelMethodCode string
	integrationMode   int64
	minAmt            decimal.Decimal
	maxAmt            decimal.Decimal
	fixedAmounts      string
	support3DS        int64
	supportPreauth    int64
	supportRefund     int64
	settleDays        int64
	priority          int64
	status            int64
	remark            string
	hasCost           bool
	costRuleCode      string
	costSpec          governor.CostRuleSpec
}

// SaveChannelAccountSetup 一次性校验并保存上游商户 API 凭据、开放的代收/代付方式及默认成功交易成本规则。
func (l *SaveChannelAccountSetupLogic) SaveChannelAccountSetup(in *pb.SaveChannelAccountSetupReq) (*pb.SaveChannelAccountSetupResp, error) {
	acctCode := strings.TrimSpace(in.AccountCode)
	chCode := strings.TrimSpace(in.ChannelCode)
	acctName := strings.TrimSpace(in.AccountName)
	if acctCode == "" || chCode == "" || acctName == "" {
		return nil, status.Error(codes.InvalidArgument, "account_code, channel_code and account_name are required")
	}

	ch, err := l.svcCtx.ChannelModel.FindOneByChannelCode(l.ctx, chCode)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Errorf(codes.NotFound, "channel %q not found", chCode)
		}
		return nil, status.Errorf(codes.Internal, "load channel %q failed: %v", chCode, err)
	}
	adp, ok := l.svcCtx.Adapters.Get(ch.AdapterCode)
	if !ok {
		return nil, status.Errorf(codes.FailedPrecondition, "adapter %q not registered", ch.AdapterCode)
	}
	meta := adp.Metadata()

	existingAcc, findErr := l.svcCtx.AccountModel.FindOneByAccountCode(l.ctx, acctCode)
	if findErr != nil && !errors.Is(findErr, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query channel account %q failed: %v", acctCode, findErr)
	}

	// 1. 前置校验账户限额参数与全部勾选的代收/代付产品及成本规则（先全量校验，再写库）
	dailyLimit, err := parseOptionalDecimal(in.DailyLimit)
	if err != nil || dailyLimit.IsNegative() {
		return nil, status.Errorf(codes.InvalidArgument, "invalid daily_limit: %v", err)
	}
	monthlyLimit, err := parseOptionalDecimal(in.MonthlyLimit)
	if err != nil || monthlyLimit.IsNegative() {
		return nil, status.Errorf(codes.InvalidArgument, "invalid monthly_limit: %v", err)
	}
	pollingMin, err := parseOptionalDecimal(in.PollingMin)
	if err != nil || pollingMin.IsNegative() {
		return nil, status.Errorf(codes.InvalidArgument, "invalid polling_min: %v", err)
	}
	pollingMax, err := parseOptionalDecimal(in.PollingMax)
	if err != nil || pollingMax.IsNegative() {
		return nil, status.Errorf(codes.InvalidArgument, "invalid polling_max: %v", err)
	}
	if pollingMax.IsPositive() && pollingMin.GreaterThan(pollingMax) {
		return nil, status.Error(codes.InvalidArgument, "polling_min cannot exceed polling_max")
	}
	pollingRoundLimit, err := parseOptionalDecimal(in.PollingRoundLimit)
	if err != nil || pollingRoundLimit.IsNegative() {
		return nil, status.Errorf(codes.InvalidArgument, "invalid polling_round_limit: %v", err)
	}
	if in.ProxyPoolId > 0 && l.svcCtx.ProxyPoolModel != nil {
		if prx, pErr := l.svcCtx.ProxyPoolModel.FindOne(l.ctx, int64(in.ProxyPoolId)); pErr != nil {
			if errors.Is(pErr, model.ErrNotFound) {
				return nil, status.Errorf(codes.NotFound, "proxy_pool_id %d not found", in.ProxyPoolId)
			}
			return nil, status.Errorf(codes.Internal, "query proxy pool %d failed: %v", in.ProxyPoolId, pErr)
		} else if prx.Status != 1 {
			return nil, status.Errorf(codes.InvalidArgument, "proxy_pool_id %d is disabled", in.ProxyPoolId)
		}
	}

	wayNames := make(map[string]string, len(meta.TradeWays))
	for _, w := range meta.TradeWays {
		key := fmt.Sprintf("%d:%s", int32(w.BizType), strings.ToUpper(strings.TrimSpace(w.MethodCode)))
		name := strings.TrimSpace(w.DisplayName)
		if name == "" {
			name = strings.TrimSpace(w.Name)
		}
		wayNames[key] = name
	}

	activeGroups := make(map[adapter.ConfigGroup]bool, 2)
	seenCodes := make(map[string]struct{}, len(in.Products))
	validated := make([]validatedSetupProduct, 0, len(in.Products))
	effNow := time.Now().UTC().Truncate(time.Second)

	for idx, p := range in.Products {
		if p == nil {
			continue
		}
		vp, vErr := validateSetupProductItem(acctCode, ch, wayNames, p, effNow)
		if vErr != nil {
			return nil, status.Errorf(codes.InvalidArgument, "products[%d]: %v", idx, vErr)
		}
		if _, dup := seenCodes[vp.productCode]; dup {
			return nil, status.Errorf(codes.InvalidArgument, "duplicate product_code %q in setup request", vp.productCode)
		}
		seenCodes[vp.productCode] = struct{}{}
		validated = append(validated, vp)

		// 只要有处于启用/暂停态（非禁用）的产品，即激活对应业务分组的 API 必填校验
		if vp.status != 3 {
			if vp.bizType == 1 {
				activeGroups[adapter.ConfigGroupPayin] = true
			} else if vp.bizType == 2 {
				activeGroups[adapter.ConfigGroupPayout] = true
			}
		}
	}

	// 2. 合并历史密钥与本次提交的 config_json，并按激活分组校验必填项与拆分加密
	var incomingCfg map[string]any
	if rawCfg := strings.TrimSpace(in.ConfigJson); rawCfg != "" {
		parsed, decErr := httpx.DecodeJSONMap([]byte(rawCfg))
		if decErr != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid config_json: %v", decErr)
		}
		incomingCfg = parsed
	}
	var existingSecrets, existingExtra map[string]any
	if existingAcc != nil {
		existingSecrets, _ = decryptAccountSecrets(l.svcCtx, ch, existingAcc)
		if existingAcc.ExtraConfig.Valid && strings.TrimSpace(existingAcc.ExtraConfig.String) != "" {
			existingExtra, _ = httpx.DecodeJSONMap([]byte(existingAcc.ExtraConfig.String))
		}
	}
	mergedCfg := adapter.MergeConfigMaps(existingSecrets, existingExtra, incomingCfg)
	secretBytes, extraBytes, valErr := adapter.ValidateAndSplitConfigForGroups(meta.ConfigSchema, mergedCfg, activeGroups)
	if valErr != nil {
		return nil, status.Errorf(codes.InvalidArgument, "channel config validation failed: %v", valErr)
	}

	var cipherText string
	if string(secretBytes) != "{}" {
		if l.svcCtx.AEAD != nil {
			enc, encErr := l.svcCtx.AEAD.Encrypt(secretBytes)
			if encErr != nil {
				return nil, status.Errorf(codes.Internal, "encrypt channel credentials failed: %v", encErr)
			}
			cipherText = enc
		} else if ch.Env == 1 {
			cipherText = string(secretBytes)
		} else {
			return nil, status.Error(codes.FailedPrecondition, "credential AEAD master key must be configured for production channel")
		}
	}

	// 3. 写入或更新 t_channel_account
	limitCurrency := payutil.NormalizeCurrencyCode(in.LimitCurrency)
	if limitCurrency == "" {
		limitCurrency = "USD"
	}
	limitTZ := strings.TrimSpace(in.LimitTimezone)
	if limitTZ == "" {
		limitTZ = "UTC"
	}
	weight := in.Weight
	if weight <= 0 {
		weight = 100
	}
	accStatus := int64(in.Status)
	if accStatus <= 0 {
		accStatus = 1
	}

	accRow := &model.TChannelAccount{
		AccountCode:           acctCode,
		ChannelId:             ch.Id,
		ChannelCode:           ch.ChannelCode,
		AccountName:           acctName,
		Mid:                   strings.TrimSpace(in.Mid),
		CredentialsCiphertext: nullString(cipherText),
		ExtraConfig:           nullString(string(extraBytes)),
		EgressProxy:           strings.TrimSpace(in.EgressProxy),
		ProxyPoolId:           int64(in.ProxyPoolId),
		SettlementCurrency:    payutil.NormalizeCurrencyCode(in.SettlementCurrency),
		DailyLimit:            dailyLimit,
		MonthlyLimit:          monthlyLimit,
		LimitCurrency:         limitCurrency,
		LimitTimezone:         limitTZ,
		Weight:                weight,
		PollingMin:            pollingMin,
		PollingMax:            pollingMax,
		PollingRoundLimit:     pollingRoundLimit,
		PollingForceDrain:     boolToInt64(in.PollingForceDrain),
		LinkedPayoutAccountId: int64(in.LinkedPayoutAccountId),
		Status:                accStatus,
		Remark:                strings.TrimSpace(in.Remark),
	}

	accAction := "CREATE"
	if existingAcc == nil {
		res, insErr := l.svcCtx.AccountModel.Insert(l.ctx, accRow)
		if insErr != nil {
			return nil, status.Errorf(codes.Internal, "insert channel account %q failed: %v", acctCode, insErr)
		}
		if id, idErr := res.LastInsertId(); idErr == nil {
			accRow.Id = id
		}
	} else {
		accAction = "UPDATE"
		accRow.Id = existingAcc.Id
		accRow.MccWhitelist = existingAcc.MccWhitelist
		accRow.DomainPoolId = existingAcc.DomainPoolId
		if updErr := l.svcCtx.AccountModel.Update(l.ctx, accRow); updErr != nil {
			return nil, status.Errorf(codes.Internal, "update channel account %q failed: %v", acctCode, updErr)
		}
	}

	// 4. 批量写入/更新勾选的产品及对应默认成功交易成本规则
	type prodDim struct {
		biz     int64
		country string
		ccy     string
	}
	dirtyDims := make(map[prodDim]struct{})
	costTouched := false

	for _, vp := range validated {
		existingProd, pErr := l.svcCtx.ProductModel.FindOneByProductCode(l.ctx, vp.productCode)
		if pErr != nil && !errors.Is(pErr, model.ErrNotFound) {
			return nil, status.Errorf(codes.Internal, "query channel product %q failed: %v", vp.productCode, pErr)
		}
		deferPay := int64(2)
		if existingProd != nil && existingProd.DeferPay > 0 {
			deferPay = existingProd.DeferPay
		}
		prodRow := &model.TChannelProduct{
			ProductCode:       vp.productCode,
			ProductName:       vp.productName,
			ChannelId:         ch.Id,
			ChannelCode:       ch.ChannelCode,
			ChannelAccountId:  accRow.Id,
			AccountCode:       accRow.AccountCode,
			BizType:           vp.bizType,
			MethodCode:        vp.methodCode,
			CountryCode:       vp.countryCode,
			Currency:          vp.currency,
			ChannelMethodCode: vp.channelMethodCode,
			IntegrationMode:   vp.integrationMode,
			DeferPay:          deferPay,
			MinAmount:         vp.minAmt,
			MaxAmount:         vp.maxAmt,
			FixedAmounts:      vp.fixedAmounts,
			Support3Ds:        vp.support3DS,
			SupportPreauth:    vp.supportPreauth,
			SupportRefund:     vp.supportRefund,
			SettleDays:        vp.settleDays,
			Priority:          vp.priority,
			Status:            vp.status,
			Remark:            vp.remark,
		}
		if existingProd == nil {
			res, insErr := l.svcCtx.ProductModel.Insert(l.ctx, prodRow)
			if insErr != nil {
				return nil, status.Errorf(codes.Internal, "insert channel product %q failed: %v", vp.productCode, insErr)
			}
			if id, idErr := res.LastInsertId(); idErr == nil {
				prodRow.Id = id
			}
		} else {
			dirtyDims[prodDim{existingProd.BizType, existingProd.CountryCode, existingProd.Currency}] = struct{}{}
			prodRow.Id = existingProd.Id
			if updErr := l.svcCtx.ProductModel.Update(l.ctx, prodRow); updErr != nil {
				return nil, status.Errorf(codes.Internal, "update channel product %q failed: %v", vp.productCode, updErr)
			}
		}
		dirtyDims[prodDim{prodRow.BizType, prodRow.CountryCode, prodRow.Currency}] = struct{}{}

		// 同步落库该产品对应的默认成功交易成本规则（fee_scene=1）
		if vp.hasCost && l.svcCtx.CostRuleModel != nil {
			existingCost, cErr := l.svcCtx.CostRuleModel.FindOneByRuleCode(l.ctx, vp.costRuleCode)
			if cErr != nil && !errors.Is(cErr, model.ErrNotFound) {
				return nil, status.Errorf(codes.Internal, "query cost rule %q failed: %v", vp.costRuleCode, cErr)
			}
			ver := int64(1)
			if existingCost != nil {
				ver = existingCost.Version + 1
			}
			costRow := &model.TChannelCostRule{
				RuleCode:         vp.costRuleCode,
				ChannelProductId: prodRow.Id,
				ChannelId:        ch.Id,
				ChannelCode:      ch.ChannelCode,
				ChannelAccountId: accRow.Id,
				BizType:          vp.bizType,
				FeeScene:         governor.FeeSceneSuccessTx,
				CardScope:        0,
				IsCommercial:     -1,
				TierType:         0,
				TierMinAmount:    decimal.Zero,
				TierMaxAmount:    decimal.Zero,
				CalcMode:         vp.costSpec.CalcMode,
				Rate:             vp.costSpec.Rate,
				FixedFee:         vp.costSpec.FixedFee,
				MinFee:           vp.costSpec.MinFee,
				MaxFee:           vp.costSpec.MaxFee,
				FeeCurrency:      vp.costSpec.FeeCurrency,
				Priority:         100,
				EffectiveAt:      effNow,
				Version:          ver,
				Status:           1,
				Remark:           "account setup default cost",
			}
			if existingCost == nil {
				if _, insErr := l.svcCtx.CostRuleModel.Insert(l.ctx, costRow); insErr != nil {
					return nil, status.Errorf(codes.Internal, "insert cost rule %q failed: %v", vp.costRuleCode, insErr)
				}
			} else {
				costRow.Id = existingCost.Id
				if updErr := l.svcCtx.CostRuleModel.Update(l.ctx, costRow); updErr != nil {
					return nil, status.Errorf(codes.Internal, "update cost rule %q failed: %v", vp.costRuleCode, updErr)
				}
			}
			costTouched = true
		}
	}

	// 5. 若运营勾选了“停用未列出方式”，将本次取消勾选的历史产品软停用（status=3，不物理删除）
	var disabledCount int64
	if in.DisableUnlistedProducts {
		qSQL, qArgs, qErr := sq.Select(
			"`id`", "`product_code`", "`product_name`", "`channel_id`", "`channel_code`",
			"`channel_account_id`", "`account_code`", "`biz_type`", "`method_code`",
			"`country_code`", "`currency`", "`channel_method_code`", "`integration_mode`",
			"`defer_pay`", "`min_amount`", "`max_amount`", "`fixed_amounts`",
			"`support_3ds`", "`support_preauth`", "`support_refund`", "`settle_days`",
			"`priority`", "`status`", "`remark`", "`created_at`", "`updated_at`",
		).From("`t_channel_product`").
			Where(sq.Eq{"channel_account_id": accRow.Id}).
			ToSql()
		if qErr == nil {
			var allProds []model.TChannelProduct
			if err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &allProds, qSQL, qArgs...); err == nil {
				for i := range allProds {
					p := &allProds[i]
					if _, keep := seenCodes[p.ProductCode]; !keep && p.Status != 3 {
						p.Status = 3
						if updErr := l.svcCtx.ProductModel.Update(l.ctx, p); updErr == nil {
							disabledCount++
							dirtyDims[prodDim{p.BizType, p.CountryCode, p.Currency}] = struct{}{}
						}
					}
				}
			}
		}
	}

	// 6. 全集群热更新缓存失效 & 脱敏审计留痕
	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateAccount(l.ctx, acctCode, "save_account_setup:"+acctCode)
		for dim := range dirtyDims {
			_ = l.svcCtx.ConfigCache.InvalidateProducts(l.ctx, dim.biz, dim.country, dim.ccy, "save_account_setup:"+acctCode)
		}
		if costTouched {
			_ = l.svcCtx.ConfigCache.InvalidateCostRules(l.ctx, ch.ChannelCode, "save_account_setup:"+acctCode)
		}
	}
	if l.svcCtx.AuditLogModel != nil {
		summary := map[string]any{
			"account":        buildChannelAccountInfo(accRow),
			"product_count":  len(validated),
			"disabled_count": disabledCount,
		}
		afterSafe, _ := json.Marshal(summary)
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    2, // 2: t_channel_account
			TargetId:      accRow.Id,
			ChannelCode:   ch.ChannelCode,
			Action:        accAction,
			AfterData:     nullString(string(afterSafe)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        firstNonEmptySetup(accRow.Remark, "save channel account setup"),
		})
	}

	if reloaded, err := l.svcCtx.AccountModel.FindOneByAccountCode(l.ctx, acctCode); err == nil && reloaded != nil {
		accRow = reloaded
	}
	secretMap, _ := httpx.DecodeJSONMap(secretBytes)
	items, err := loadAccountSetupProducts(l.ctx, l.svcCtx, accRow.Id)
	if err != nil {
		return nil, err
	}

	return &pb.SaveChannelAccountSetupResp{
		Account:              buildChannelAccountInfo(accRow),
		ConfiguredSecretKeys: sortedMapKeys(secretMap),
		Products:             items,
		DisabledProductCount: disabledCount,
	}, nil
}

func validateSetupProductItem(
	acctCode string,
	ch *model.TChannel,
	wayNames map[string]string,
	p *pb.AccountSetupProductItem,
	effNow time.Time,
) (validatedSetupProduct, error) {
	var out validatedSetupProduct
	bizType := int64(p.BizType)
	if bizType != 1 && bizType != 2 {
		return out, errors.New("biz_type must be 1 (payin) or 2 (payout)")
	}
	methodCode := strings.ToUpper(strings.TrimSpace(p.MethodCode))
	if methodCode == "" {
		return out, errors.New("method_code is required")
	}
	currency := payutil.NormalizeCurrencyCode(p.Currency)
	if currency == "" {
		return out, fmt.Errorf("invalid currency %q", p.Currency)
	}
	countryCode := ""
	if strings.TrimSpace(p.CountryCode) != "" {
		countryCode = payutil.NormalizeCountryCode(p.CountryCode)
		if countryCode == "" {
			return out, fmt.Errorf("invalid country_code %q", p.CountryCode)
		}
	}
	if countryCode != "" && !router.MatchesScopeCSV(ch.SupportedCountries, countryCode) {
		return out, fmt.Errorf("channel %q does not support country %q", ch.ChannelCode, countryCode)
	}
	if !router.MatchesScopeCSV(ch.SupportedCurrencies, currency) {
		return out, fmt.Errorf("channel %q does not support currency %q", ch.ChannelCode, currency)
	}

	minAmt, err := parseOptionalDecimal(p.MinAmount)
	if err != nil || minAmt.IsNegative() {
		return out, fmt.Errorf("invalid min_amount %q", p.MinAmount)
	}
	maxAmt, err := parseOptionalDecimal(p.MaxAmount)
	if err != nil || maxAmt.IsNegative() {
		return out, fmt.Errorf("invalid max_amount %q", p.MaxAmount)
	}
	if maxAmt.IsPositive() && minAmt.GreaterThan(maxAmt) {
		return out, errors.New("min_amount cannot exceed max_amount")
	}

	fixedAmounts := strings.TrimSpace(p.FixedAmounts)
	if fixedAmounts != "" {
		tokens := conv.CSVToSlice(fixedAmounts)
		norm := make([]string, 0, len(tokens))
		for _, tok := range tokens {
			d, parseErr := money.Parse(tok)
			if parseErr != nil || !d.IsPositive() {
				return out, fmt.Errorf("invalid fixed amount %q", tok)
			}
			norm = append(norm, d.String())
		}
		fixedAmounts = conv.SliceToCSV(norm)
	}

	productCode := strings.TrimSpace(p.ProductCode)
	if productCode == "" {
		productCode = buildDefaultProductCode(acctCode, bizType, methodCode, currency, countryCode)
	}
	productName := strings.TrimSpace(p.ProductName)
	if productName == "" {
		wayKey := fmt.Sprintf("%d:%s", bizType, methodCode)
		if wn := wayNames[wayKey]; wn != "" {
			productName = wn + " (" + currency + ")"
		} else {
			productName = productCode
		}
	}

	integrationMode := int64(p.IntegrationMode)
	if integrationMode <= 0 {
		integrationMode = 1
	}
	st := int64(p.Status)
	if st <= 0 {
		st = 1
	}
	settleDays := int64(p.SettleDays)
	if settleDays < 0 {
		settleDays = 0
	}
	priority := int64(p.Priority)
	if priority <= 0 {
		priority = 100
	}

	out = validatedSetupProduct{
		productCode:       productCode,
		productName:       productName,
		bizType:           bizType,
		methodCode:        methodCode,
		countryCode:       countryCode,
		currency:          currency,
		channelMethodCode: strings.TrimSpace(p.ChannelMethodCode),
		integrationMode:   integrationMode,
		minAmt:            minAmt,
		maxAmt:            maxAmt,
		fixedAmounts:      fixedAmounts,
		support3DS:        boolToInt64(p.Support_3Ds),
		supportPreauth:    boolToInt64(p.SupportPreauth),
		supportRefund:     boolToInt64(p.SupportRefund),
		settleDays:        settleDays,
		priority:          priority,
		status:            st,
		remark:            strings.TrimSpace(p.Remark),
	}

	// 可选：一并配置该方式的默认成功交易成本（只要传了计费模式或任一费率/费用字段即生效）
	hasCostInput := p.CostCalcMode > 0 ||
		strings.TrimSpace(p.CostRate) != "" ||
		strings.TrimSpace(p.CostFixedFee) != "" ||
		strings.TrimSpace(p.CostMinFee) != "" ||
		strings.TrimSpace(p.CostMaxFee) != ""
	if hasCostInput {
		rate, rErr := parseOptionalDecimal(p.CostRate)
		if rErr != nil {
			return out, fmt.Errorf("invalid cost_rate %q", p.CostRate)
		}
		fixedFee, fErr := parseOptionalDecimal(p.CostFixedFee)
		if fErr != nil {
			return out, fmt.Errorf("invalid cost_fixed_fee %q", p.CostFixedFee)
		}
		minFee, mnErr := parseOptionalDecimal(p.CostMinFee)
		if mnErr != nil {
			return out, fmt.Errorf("invalid cost_min_fee %q", p.CostMinFee)
		}
		maxFee, mxErr := parseOptionalDecimal(p.CostMaxFee)
		if mxErr != nil {
			return out, fmt.Errorf("invalid cost_max_fee %q", p.CostMaxFee)
		}
		feeCcy := ""
		if s := strings.TrimSpace(p.CostFeeCurrency); s != "" {
			feeCcy = payutil.NormalizeCurrencyCode(s)
			if feeCcy == "" {
				return out, fmt.Errorf("invalid cost_fee_currency %q", s)
			}
		}
		calcMode := int64(p.CostCalcMode)
		if calcMode <= 0 {
			calcMode = governor.CalcModeMixed
		}
		ruleCode := buildDefaultCostRuleCode(productCode)
		spec := governor.CostRuleSpec{
			RuleCode:     ruleCode,
			ChannelCode:  ch.ChannelCode,
			BizType:      bizType,
			FeeScene:     governor.FeeSceneSuccessTx,
			CardScope:    0,
			IsCommercial: -1,
			TierType:     0,
			CalcMode:     calcMode,
			Rate:         rate,
			FixedFee:     fixedFee,
			MinFee:       minFee,
			MaxFee:       maxFee,
			FeeCurrency:  feeCcy,
			Priority:     100,
			EffectiveAt:  effNow,
		}
		if vErr := governor.ValidateCostRuleSpec(spec); vErr != nil {
			return out, fmt.Errorf("invalid default cost rule: %v", vErr)
		}
		out.hasCost = true
		out.costRuleCode = ruleCode
		out.costSpec = spec
	}
	return out, nil
}

func buildDefaultProductCode(acctCode string, bizType int64, methodCode, currency, countryCode string) string {
	biz := "PI"
	if bizType == 2 {
		biz = "PO"
	}
	parts := []string{strings.ToUpper(strings.TrimSpace(acctCode)), biz, methodCode, currency}
	if countryCode != "" {
		parts = append(parts, countryCode)
	}
	code := strings.Join(parts, "_")
	if len(code) > 64 {
		return code[:64]
	}
	return code
}

func buildDefaultCostRuleCode(productCode string) string {
	code := "DEFAULT_" + strings.ToUpper(strings.TrimSpace(productCode))
	if len(code) > 64 {
		return code[:64]
	}
	return code
}

func firstNonEmptySetup(vals ...string) string {
	for _, v := range vals {
		if s := strings.TrimSpace(v); s != "" {
			return s
		}
	}
	return ""
}
