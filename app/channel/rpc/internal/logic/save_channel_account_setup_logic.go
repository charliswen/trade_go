package logic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	sq "github.com/Masterminds/squirrel"
	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/adapter"
	"trade_go/app/channel/governor"
	"trade_go/app/channel/model"
	"trade_go/app/channel/router"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
	"trade_go/pkg/conv"
	"trade_go/pkg/httpx"
	"trade_go/pkg/money"
	"trade_go/pkg/payutil"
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

type validatedSetupCostRule struct {
	ruleCode string
	spec     governor.CostRuleSpec
	remark   string
}

var setupCostRulePrefixByScene = map[int64]string{
	governor.FeeSceneSuccessTx:  "DEFAULT_",
	governor.FeeSceneFailedTx:   "FAIL_",
	governor.FeeSceneRefund:     "REFUND_",
	governor.FeeScenePreDispute: "PREDISPUTE_",
	governor.FeeSceneDispute:    "DISPUTE_",
	governor.FeeScene3DS:        "3DS_",
	governor.FeeScenePreauth:    "PREAUTH_",
	governor.FeeSceneRebate:     "REBATE_",
}

var setupCostSceneRemarkByScene = map[int64]string{
	governor.FeeSceneSuccessTx:  "account setup default cost",
	governor.FeeSceneFailedTx:   "account setup failed tx fee",
	governor.FeeSceneRefund:     "account setup refund cost",
	governor.FeeScenePreDispute: "account setup pre-dispute cost",
	governor.FeeSceneDispute:    "account setup dispute cost",
	governor.FeeScene3DS:        "account setup 3ds fee",
	governor.FeeScenePreauth:    "account setup preauth fee",
	governor.FeeSceneRebate:     "account setup upstream rebate",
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
	dailyLimit        decimal.Decimal
	fixedAmounts      string
	support3DS        int64
	supportPreauth    int64
	supportRefund     int64
	settleDays        int64
	priority          int64
	weight            int64
	status            int64
	remark            string
	syncAllCostScenes bool
	costRules         map[int64]validatedSetupCostRule
	hasCost           bool
	costRuleCode      string
	costSpec          governor.CostRuleSpec
	hasFailCost       bool
	failRuleCode      string
	failCostSpec      governor.CostRuleSpec
	hasRebate         bool
	rebateRuleCode    string
	rebateSpec        governor.CostRuleSpec
	hasSchedule       bool
	schedCode         string
	schedStartTime    string
	schedEndTime      string
	schedTimezone     string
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
			// 支持一页式新建：当 t_channel 尚未建档且传入了 adapter_code 时，自动先创建通道主档案再继续保存商户与产品
			if strings.TrimSpace(in.AdapterCode) == "" {
				return nil, status.Errorf(codes.NotFound, "channel %q not found", chCode)
			}
			chName := strings.TrimSpace(in.ChannelName)
			if chName == "" {
				chName = acctName
			}
			upLogic := NewUpsertChannelLogic(l.ctx, l.svcCtx)
			if _, upErr := upLogic.UpsertChannel(&pb.UpsertChannelReq{
				ChannelCode:         chCode,
				ChannelName:         chName,
				ChannelType:         in.ChannelType,
				AdapterCode:         in.AdapterCode,
				SupportedCountries:  in.SupportedCountries,
				SupportedCurrencies: in.SupportedCurrencies,
				Env:                 in.Env,
				ApiBaseUrl:          in.ApiBaseUrl,
				CallbackDomain:      in.CallbackDomain,
				ReturnDomain:        in.ReturnDomain,
				CheckoutDomain:      in.CheckoutDomain,
				WebhookIpWhitelist:  in.WebhookIpWhitelist,
				Status:              1,
				OperatorId:          in.OperatorId,
			}); upErr != nil {
				return nil, upErr
			}
			ch, err = l.svcCtx.ChannelModel.FindOneByChannelCode(l.ctx, chCode)
			if err != nil {
				return nil, status.Errorf(codes.Internal, "reload newly created channel %q failed: %v", chCode, err)
			}
		} else {
			return nil, status.Errorf(codes.Internal, "load channel %q failed: %v", chCode, err)
		}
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
		vp, vErr := validateSetupProductItem(acctCode, ch, &meta, wayNames, p, effNow)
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
		limitTZ = "Local" // 统一默认按服务器时间切日
	}
	weight := in.Weight
	if weight <= 0 {
		weight = 100
	}
	accStatus := int64(in.Status)
	if accStatus <= 0 {
		accStatus = 1
	}

	var existingOrderEnabled, existingOrderInterval, existingBalEnabled, existingBalInterval int64
	if existingAcc != nil {
		existingOrderEnabled = existingAcc.SyncOrderEnabled
		existingOrderInterval = existingAcc.SyncOrderIntervalSec
		existingBalEnabled = existingAcc.SyncBalanceEnabled
		existingBalInterval = existingAcc.SyncBalanceIntervalSec
	}
	syncOrderEnabled, syncOrderInterval := resolveAccountSyncPolicy(in.SyncOrderEnabled, in.SyncOrderIntervalSec, existingOrderEnabled, existingOrderInterval, existingAcc == nil)
	syncBalEnabled, syncBalInterval := resolveAccountSyncPolicy(in.SyncBalanceEnabled, in.SyncBalanceIntervalSec, existingBalEnabled, existingBalInterval, existingAcc == nil)

	settleCycle := strings.ToUpper(strings.TrimSpace(in.SettleCycle))
	if settleCycle == "" {
		if existingAcc != nil && strings.TrimSpace(existingAcc.SettleCycle) != "" {
			settleCycle = existingAcc.SettleCycle
		} else {
			settleCycle = "T+1"
		}
	}

	accRow := &model.TChannelAccount{
		AccountCode:            acctCode,
		ChannelId:              ch.Id,
		ChannelCode:            ch.ChannelCode,
		AccountName:            acctName,
		Mid:                    strings.TrimSpace(in.Mid),
		CredentialsCiphertext:  nullString(cipherText),
		ExtraConfig:            nullString(string(extraBytes)),
		EgressProxy:            strings.TrimSpace(in.EgressProxy),
		ProxyPoolId:            int64(in.ProxyPoolId),
		SettlementCurrency:     payutil.NormalizeCurrencyCode(in.SettlementCurrency),
		SettleCycle:            settleCycle,
		DailyLimit:             dailyLimit,
		MonthlyLimit:           monthlyLimit,
		LimitCurrency:          limitCurrency,
		LimitTimezone:          limitTZ,
		Weight:                 weight,
		PollingMin:             pollingMin,
		PollingMax:             pollingMax,
		PollingRoundLimit:      pollingRoundLimit,
		PollingForceDrain:      boolToInt64(in.PollingForceDrain),
		LinkedPayoutAccountId:  int64(in.LinkedPayoutAccountId),
		SyncOrderEnabled:       syncOrderEnabled,
		SyncOrderIntervalSec:   syncOrderInterval,
		SyncBalanceEnabled:     syncBalEnabled,
		SyncBalanceIntervalSec: syncBalInterval,
		Status:                 accStatus,
		Remark:                 strings.TrimSpace(in.Remark),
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
	scheduleTouched := false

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
			DailyLimit:        vp.dailyLimit,
			FixedAmounts:      vp.fixedAmounts,
			Support3Ds:        vp.support3DS,
			SupportPreauth:    vp.supportPreauth,
			SupportRefund:     vp.supportRefund,
			SettleDays:        vp.settleDays,
			Priority:          vp.priority,
			Weight:            vp.weight,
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

		changeReason := strings.TrimSpace(in.ChangeReason)
		resolveCostReason := func(fallback string) string {
			if changeReason != "" {
				return changeReason
			}
			return fallback
		}

		// 同步落库 1~8 类动态通道成本/返佣规则（若启用 syncAllCostScenes 则按全量列表增/改/软停用）
		if vp.syncAllCostScenes {
			for scene := governor.FeeSceneSuccessTx; scene <= governor.FeeSceneRebate; scene++ {
				cr, ok := vp.costRules[scene]
				if ok {
					touched, rErr := syncProductCostRule(l.ctx, l.svcCtx, ch, accRow.Id, prodRow.Id, vp.bizType, cr.ruleCode, true, cr.spec, effNow, int64(in.OperatorId), resolveCostReason(cr.remark))
					if rErr != nil {
						return nil, rErr
					}
					if touched {
						costTouched = true
					}
				} else {
					prefix := setupCostRulePrefixByScene[scene]
					ruleCode := buildPrefixedProductCode(prefix, vp.productCode)
					rmk := setupCostSceneRemarkByScene[scene]
					touched, rErr := syncProductCostRule(l.ctx, l.svcCtx, ch, accRow.Id, prodRow.Id, vp.bizType, ruleCode, false, governor.CostRuleSpec{}, effNow, int64(in.OperatorId), resolveCostReason(rmk))
					if rErr != nil {
						return nil, rErr
					}
					if touched {
						costTouched = true
					}
				}
			}
		} else {
			if vp.hasCost {
				touched, rErr := syncProductCostRule(l.ctx, l.svcCtx, ch, accRow.Id, prodRow.Id, vp.bizType, vp.costRuleCode, true, vp.costSpec, effNow, int64(in.OperatorId), resolveCostReason("account setup default cost"))
				if rErr != nil {
					return nil, rErr
				}
				if touched {
					costTouched = true
				}
			}
			if touched, rErr := syncProductCostRule(l.ctx, l.svcCtx, ch, accRow.Id, prodRow.Id, vp.bizType, vp.failRuleCode, vp.hasFailCost, vp.failCostSpec, effNow, int64(in.OperatorId), resolveCostReason("account setup failed tx fee")); rErr != nil {
				return nil, rErr
			} else if touched {
				costTouched = true
			}
			if touched, rErr := syncProductCostRule(l.ctx, l.svcCtx, ch, accRow.Id, prodRow.Id, vp.bizType, vp.rebateRuleCode, vp.hasRebate, vp.rebateSpec, effNow, int64(in.OperatorId), resolveCostReason("account setup upstream rebate")); rErr != nil {
				return nil, rErr
			} else if touched {
				costTouched = true
			}
		}
		if touched, sErr := syncProductSchedule(l.ctx, l.svcCtx, prodRow.Id, vp); sErr != nil {
			return nil, sErr
		} else if touched {
			scheduleTouched = true
		}
	}

	// 5. 若运营勾选了“停用未列出方式”，按业务方向隔离将本次取消勾选的历史产品软停用（status=3，不物理删除），
	// 防止仅保存代收 Tab 时误停用代付方向已配置产品（反之亦然）。
	var disabledCount int64
	if in.DisableUnlistedProducts {
		// 确定本次软停用的业务方向边界：显式指定 > 仅提交单一方向时自动锁定该方向 > 全部方向
		scopedBiz := int64(in.DisableUnlistedBizType)
		if scopedBiz == 0 && len(validated) > 0 {
			hasPayin, hasPayout := false, false
			for _, vp := range validated {
				if vp.bizType == 1 {
					hasPayin = true
				} else if vp.bizType == 2 {
					hasPayout = true
				}
			}
			if hasPayin && !hasPayout {
				scopedBiz = 1
			} else if hasPayout && !hasPayin {
				scopedBiz = 2
			}
		}
		qWhere := sq.And{sq.Eq{"channel_account_id": accRow.Id}}
		if scopedBiz == 1 || scopedBiz == 2 {
			qWhere = append(qWhere, sq.Eq{"biz_type": scopedBiz})
		}

		qSQL, qArgs, qErr := sq.Select(
			"`id`", "`product_code`", "`product_name`", "`channel_id`", "`channel_code`",
			"`channel_account_id`", "`account_code`", "`biz_type`", "`method_code`",
			"`country_code`", "`currency`", "`channel_method_code`", "`integration_mode`",
			"`defer_pay`", "`min_amount`", "`max_amount`", "`daily_limit`", "`fixed_amounts`",
			"`support_3ds`", "`support_preauth`", "`support_refund`", "`settle_days`",
			"`priority`", "`weight`", "`status`", "`remark`", "`created_at`", "`updated_at`",
		).From("`t_channel_product`").
			Where(qWhere).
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
		if scheduleTouched {
			_ = l.svcCtx.ConfigCache.InvalidateSchedules(l.ctx, "save_account_setup:"+acctCode)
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
	meta *adapter.ChannelMetadata,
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
	if scopeErr := router.ValidateProductScope(
		buildProductScopeConstraints(ch, meta, bizType, methodCode),
		countryCode,
		currency,
	); scopeErr != nil {
		return out, scopeErr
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
	dailyLimit, err := parseOptionalDecimal(p.DailyLimit)
	if err != nil || dailyLimit.IsNegative() {
		return out, fmt.Errorf("invalid daily_limit %q", p.DailyLimit)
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
	prodWeight := p.Weight
	if prodWeight <= 0 {
		prodWeight = 100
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
		dailyLimit:        dailyLimit,
		fixedAmounts:      fixedAmounts,
		support3DS:        boolToInt64(p.Support_3Ds),
		supportPreauth:    boolToInt64(p.SupportPreauth),
		supportRefund:     boolToInt64(p.SupportRefund),
		settleDays:        settleDays,
		priority:          priority,
		weight:            prodWeight,
		status:            st,
		remark:            strings.TrimSpace(p.Remark),
	}

	if p.SyncCostRules || len(p.CostRules) > 0 {
		out.syncAllCostScenes = true
		out.costRules = make(map[int64]validatedSetupCostRule, len(p.CostRules))
		for i, cr := range p.CostRules {
			if cr == nil {
				continue
			}
			scene := int64(cr.FeeScene)
			prefix, validScene := setupCostRulePrefixByScene[scene]
			if !validScene {
				return out, fmt.Errorf("cost_rules[%d]: invalid fee_scene %d", i, cr.FeeScene)
			}
			if _, dup := out.costRules[scene]; dup {
				return out, fmt.Errorf("cost_rules[%d]: duplicate fee_scene %d", i, cr.FeeScene)
			}
			rate, rErr := parseOptionalDecimal(cr.Rate)
			if rErr != nil {
				return out, fmt.Errorf("cost_rules[%d]: invalid rate %q", i, cr.Rate)
			}
			fixedFee, fErr := parseOptionalDecimal(cr.FixedFee)
			if fErr != nil {
				return out, fmt.Errorf("cost_rules[%d]: invalid fixed_fee %q", i, cr.FixedFee)
			}
			minFee, mnErr := parseOptionalDecimal(cr.MinFee)
			if mnErr != nil {
				return out, fmt.Errorf("cost_rules[%d]: invalid min_fee %q", i, cr.MinFee)
			}
			maxFee, mxErr := parseOptionalDecimal(cr.MaxFee)
			if mxErr != nil {
				return out, fmt.Errorf("cost_rules[%d]: invalid max_fee %q", i, cr.MaxFee)
			}
			feeCcy := ""
			if s := strings.TrimSpace(cr.FeeCurrency); s != "" {
				feeCcy = payutil.NormalizeCurrencyCode(s)
				if feeCcy == "" {
					return out, fmt.Errorf("cost_rules[%d]: invalid fee_currency %q", i, s)
				}
			}
			calcMode := int64(cr.CalcMode)
			if calcMode <= 0 {
				if rate.IsPositive() && fixedFee.IsZero() {
					calcMode = governor.CalcModeRateOnly
				} else if rate.IsZero() && fixedFee.IsPositive() {
					calcMode = governor.CalcModeFixedOnly
				} else {
					calcMode = governor.CalcModeMixed
				}
			}
			ruleCode := buildPrefixedProductCode(prefix, productCode)
			spec := governor.CostRuleSpec{
				RuleCode:     ruleCode,
				ChannelCode:  ch.ChannelCode,
				BizType:      bizType,
				FeeScene:     scene,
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
				return out, fmt.Errorf("cost_rules[%d]: invalid cost rule: %v", i, vErr)
			}
			out.costRules[scene] = validatedSetupCostRule{
				ruleCode: ruleCode,
				spec:     spec,
				remark:   setupCostSceneRemarkByScene[scene],
			}
		}
	} else {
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

		// 可选：单笔失败手续费（fee_scene=2，规则编码 FAIL_<product_code>）
		out.failRuleCode = buildPrefixedProductCode("FAIL_", productCode)
		failFee, ffErr := parseOptionalDecimal(p.FailFixedFee)
		if ffErr != nil || failFee.IsNegative() {
			return out, fmt.Errorf("invalid fail_fixed_fee %q", p.FailFixedFee)
		}
		if failFee.IsPositive() {
			spec := governor.CostRuleSpec{
				RuleCode:     out.failRuleCode,
				ChannelCode:  ch.ChannelCode,
				BizType:      bizType,
				FeeScene:     governor.FeeSceneFailedTx,
				CardScope:    0,
				IsCommercial: -1,
				TierType:     0,
				CalcMode:     governor.CalcModeFixedOnly,
				Rate:         decimal.Zero,
				FixedFee:     failFee,
				MinFee:       decimal.Zero,
				MaxFee:       decimal.Zero,
				Priority:     100,
				EffectiveAt:  effNow,
			}
			if vErr := governor.ValidateCostRuleSpec(spec); vErr != nil {
				return out, fmt.Errorf("invalid fail cost rule: %v", vErr)
			}
			out.hasFailCost = true
			out.failCostSpec = spec
		}

		// 可选：返上游费率 & 返上游固定费（fee_scene=8，规则编码 REBATE_<product_code>）
		out.rebateRuleCode = buildPrefixedProductCode("REBATE_", productCode)
		rebateRate, rrErr := parseOptionalDecimal(p.RebateRate)
		if rrErr != nil {
			return out, fmt.Errorf("invalid rebate_rate %q", p.RebateRate)
		}
		rebateFixed, rfErr := parseOptionalDecimal(p.RebateFixedFee)
		if rfErr != nil {
			return out, fmt.Errorf("invalid rebate_fixed_fee %q", p.RebateFixedFee)
		}
		if rebateRate.IsPositive() || rebateFixed.IsPositive() {
			spec := governor.CostRuleSpec{
				RuleCode:     out.rebateRuleCode,
				ChannelCode:  ch.ChannelCode,
				BizType:      bizType,
				FeeScene:     governor.FeeSceneRebate,
				CardScope:    0,
				IsCommercial: -1,
				TierType:     0,
				CalcMode:     governor.CalcModeMixed,
				Rate:         rebateRate,
				FixedFee:     rebateFixed,
				MinFee:       decimal.Zero,
				MaxFee:       decimal.Zero,
				Priority:     100,
				EffectiveAt:  effNow,
			}
			if vErr := governor.ValidateCostRuleSpec(spec); vErr != nil {
				return out, fmt.Errorf("invalid rebate rule: %v", vErr)
			}
			out.hasRebate = true
			out.rebateSpec = spec
		}
	}

	// 可选：每日启用时间（t_channel_schedule: scope_type=3, action_type=3, schedule_type=1）
	out.schedCode = buildPrefixedProductCode("SCHED_", productCode)
	startT := strings.TrimSpace(p.ScheduleStartTime)
	endT := strings.TrimSpace(p.ScheduleEndTime)
	tz := strings.TrimSpace(p.ScheduleTimezone)
	if tz == "" {
		tz = "Local"
	}
	if (startT == "") != (endT == "") {
		return out, errors.New("schedule_start_time and schedule_end_time must be set together")
	}
	if startT == "00:00" && endT == "23:59" {
		// 00:00~23:59 视为全天 24 小时无时段限制，关闭自定义时段拦截
		return out, nil
	}
	if startT != "" && endT != "" {
		if vErr := governor.ValidateScheduleSpec(governor.ScheduleSpec{
			ScheduleCode: out.schedCode,
			ScheduleName: out.schedCode,
			ScopeType:    governor.ScheduleScopeProduct,
			ScopeID:      1, // 预校验占位，落库时填实际产品 ID
			ActionType:   governor.ScheduleActionOnlyInWindow,
			ScheduleType: governor.ScheduleTypeDaily,
			Timezone:     tz,
			StartTime:    startT,
			EndTime:      endT,
		}); vErr != nil {
			return out, fmt.Errorf("invalid product daily schedule: %v", vErr)
		}
		out.hasSchedule = true
		out.schedStartTime = startT
		out.schedEndTime = endT
		out.schedTimezone = tz
	}
	return out, nil
}

func costRuleUnchanged(existing *model.TChannelCostRule, row *model.TChannelCostRule) bool {
	if existing == nil || row == nil {
		return false
	}
	return existing.Status == row.Status &&
		existing.BizType == row.BizType &&
		existing.FeeScene == row.FeeScene &&
		existing.CalcMode == row.CalcMode &&
		existing.Rate.Equal(row.Rate) &&
		existing.FixedFee.Equal(row.FixedFee) &&
		existing.MinFee.Equal(row.MinFee) &&
		existing.MaxFee.Equal(row.MaxFee) &&
		existing.FeeCurrency == row.FeeCurrency
}

func syncProductCostRule(
	ctx context.Context,
	svcCtx *svc.ServiceContext,
	ch *model.TChannel,
	accID, prodID, bizType int64,
	ruleCode string,
	active bool,
	spec governor.CostRuleSpec,
	effNow time.Time,
	operatorID int64,
	remark string,
) (bool, error) {
	if svcCtx == nil || svcCtx.CostRuleModel == nil || strings.TrimSpace(ruleCode) == "" {
		return false, nil
	}
	existing, err := svcCtx.CostRuleModel.FindOneByRuleCode(ctx, ruleCode)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return false, status.Errorf(codes.Internal, "query cost rule %q failed: %v", ruleCode, err)
	}
	if !active {
		if existing != nil && existing.Status == 1 {
			beforeBytes, _ := json.Marshal(existing)
			existing.Status = 2
			if updErr := svcCtx.CostRuleModel.Update(ctx, existing); updErr != nil {
				return false, status.Errorf(codes.Internal, "disable cost rule %q failed: %v", ruleCode, updErr)
			}
			if svcCtx.AuditLogModel != nil {
				afterBytes, _ := json.Marshal(existing)
				_, _ = svcCtx.AuditLogModel.Insert(ctx, &model.TChannelAuditLog{
					TargetType:    4, // 4: t_channel_cost_rule
					TargetId:      existing.Id,
					ChannelCode:   ch.ChannelCode,
					Action:        "DELETE",
					BeforeData:    nullString(string(beforeBytes)),
					AfterData:     nullString(string(afterBytes)),
					TriggerSource: 2,
					OperatorId:    operatorID,
					Reason:        remark,
				})
			}
			return true, nil
		}
		return false, nil
	}
	ver := int64(1)
	if existing != nil {
		ver = existing.Version + 1
	}
	row := &model.TChannelCostRule{
		RuleCode:         ruleCode,
		ChannelProductId: prodID,
		ChannelId:        ch.Id,
		ChannelCode:      ch.ChannelCode,
		ChannelAccountId: accID,
		BizType:          bizType,
		FeeScene:         spec.FeeScene,
		CardScope:        0,
		IsCommercial:     -1,
		TierType:         0,
		TierMinAmount:    decimal.Zero,
		TierMaxAmount:    decimal.Zero,
		CalcMode:         spec.CalcMode,
		Rate:             spec.Rate,
		FixedFee:         spec.FixedFee,
		MinFee:           spec.MinFee,
		MaxFee:           spec.MaxFee,
		FeeCurrency:      spec.FeeCurrency,
		Priority:         100,
		EffectiveAt:      effNow,
		Version:          ver,
		Status:           1,
		Remark:           remark,
	}
	action := "CREATE"
	var beforeSnap string
	if existing == nil {
		res, insErr := svcCtx.CostRuleModel.Insert(ctx, row)
		if insErr != nil {
			return false, status.Errorf(codes.Internal, "insert cost rule %q failed: %v", ruleCode, insErr)
		}
		if id, idErr := res.LastInsertId(); idErr == nil {
			row.Id = id
		}
	} else {
		if costRuleUnchanged(existing, row) {
			return false, nil
		}
		action = "UPDATE"
		if b, mErr := json.Marshal(existing); mErr == nil {
			beforeSnap = string(b)
		}
		row.Id = existing.Id
		if updErr := svcCtx.CostRuleModel.Update(ctx, row); updErr != nil {
			return false, status.Errorf(codes.Internal, "update cost rule %q failed: %v", ruleCode, updErr)
		}
	}
	if svcCtx.AuditLogModel != nil {
		afterBytes, _ := json.Marshal(row)
		_, _ = svcCtx.AuditLogModel.Insert(ctx, &model.TChannelAuditLog{
			TargetType:    4, // 4: t_channel_cost_rule
			TargetId:      row.Id,
			ChannelCode:   ch.ChannelCode,
			Action:        action,
			BeforeData:    nullString(beforeSnap),
			AfterData:     nullString(string(afterBytes)),
			TriggerSource: 2,
			OperatorId:    operatorID,
			Reason:        remark,
		})
	}
	return true, nil
}

func syncProductSchedule(ctx context.Context, svcCtx *svc.ServiceContext, prodID int64, vp validatedSetupProduct) (bool, error) {
	if svcCtx == nil || svcCtx.ScheduleModel == nil || strings.TrimSpace(vp.schedCode) == "" {
		return false, nil
	}
	existing, err := svcCtx.ScheduleModel.FindOneByScheduleCode(ctx, vp.schedCode)
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return false, status.Errorf(codes.Internal, "query schedule %q failed: %v", vp.schedCode, err)
	}
	if !vp.hasSchedule {
		if existing != nil && existing.Status == 1 {
			existing.Status = 2
			if updErr := svcCtx.ScheduleModel.Update(ctx, existing); updErr != nil {
				return false, status.Errorf(codes.Internal, "disable schedule %q failed: %v", vp.schedCode, updErr)
			}
			return true, nil
		}
		return false, nil
	}
	row := &model.TChannelSchedule{
		ScheduleCode: vp.schedCode,
		ScheduleName: vp.productCode + " 每日启用时间",
		ScopeType:    governor.ScheduleScopeProduct,
		ScopeId:      prodID,
		ActionType:   governor.ScheduleActionOnlyInWindow,
		TargetWeight: 0,
		ScheduleType: governor.ScheduleTypeDaily,
		Timezone:     vp.schedTimezone,
		Weekdays:     "",
		StartTime:    vp.schedStartTime,
		EndTime:      vp.schedEndTime,
		Status:       1,
		Remark:       "account setup product daily schedule",
	}
	if existing == nil {
		if _, insErr := svcCtx.ScheduleModel.Insert(ctx, row); insErr != nil {
			return false, status.Errorf(codes.Internal, "insert schedule %q failed: %v", vp.schedCode, insErr)
		}
	} else {
		row.Id = existing.Id
		if updErr := svcCtx.ScheduleModel.Update(ctx, row); updErr != nil {
			return false, status.Errorf(codes.Internal, "update schedule %q failed: %v", vp.schedCode, updErr)
		}
	}
	return true, nil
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
	return buildPrefixedProductCode("DEFAULT_", productCode)
}

func buildPrefixedProductCode(prefix, productCode string) string {
	code := prefix + strings.ToUpper(strings.TrimSpace(productCode))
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
