package logic

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/adapter"
	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
	"trade_go/pkg/httpx"
	"trade_go/pkg/money"
	"trade_go/pkg/payutil"
)

// UpsertChannelAccountLogic 处理管理后台新增或更新通道子商户（MID）配置：
// 1. 依据所属通道绑定的适配器 ConfigSchema 自动校验必填字段并按 Secret 拆分敏感/非敏感配置；
// 2. 敏感字段通过 VersionedAEAD（AES-256-GCM）加密落入 credentials_ciphertext，非敏感字段落入 extra_config；
// 3. 写库成功后立即广播热更新淘汰全集群 L1 缓存并留痕脱敏审计日志。
type UpsertChannelAccountLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertChannelAccountLogic 创建通道子商户账号配置写入处理器。
func NewUpsertChannelAccountLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertChannelAccountLogic {
	return &UpsertChannelAccountLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertChannelAccount 新增或更新 t_channel_account 记录。
func (l *UpsertChannelAccountLogic) UpsertChannelAccount(in *pb.UpsertChannelAccountReq) (*pb.UpsertChannelAccountResp, error) {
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

	existing, findErr := l.svcCtx.AccountModel.FindOneByAccountCode(l.ctx, acctCode)
	if findErr != nil && !errors.Is(findErr, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query account %q failed: %v", acctCode, findErr)
	}

	// 解析并按适配器 ConfigSchema 校验与拆分前端提交的配置 JSON
	var (
		cipherText string
		extraJSON  string
	)
	rawCfgStr := strings.TrimSpace(in.ConfigJson)
	if rawCfgStr != "" {
		inputMap, decErr := httpx.DecodeJSONMap([]byte(rawCfgStr))
		if decErr != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid config_json: %v", decErr)
		}
		secretBytes, extraBytes, valErr := adapter.ValidateAndSplitConfig(adp.Metadata().ConfigSchema, inputMap)
		if valErr != nil {
			return nil, status.Errorf(codes.InvalidArgument, "channel config validation failed: %v", valErr)
		}
		extraJSON = string(extraBytes)
		if string(secretBytes) != "{}" {
			if l.svcCtx.AEAD != nil {
				enc, encErr := l.svcCtx.AEAD.Encrypt(secretBytes)
				if encErr != nil {
					return nil, status.Errorf(codes.Internal, "encrypt channel credentials failed: %v", encErr)
				}
				cipherText = enc
			} else if ch.Env == 1 {
				// 仅限沙盒环境未配置 AEAD 密钥环时允许本地开发调试
				cipherText = string(secretBytes)
			} else {
				return nil, status.Error(codes.FailedPrecondition, "credential AEAD master key must be configured for production channel")
			}
		}
	} else if existing != nil {
		// 更新基本信息未重新提交 config_json 时保留原有加密凭据与扩展配置
		cipherText = existing.CredentialsCiphertext.String
		extraJSON = existing.ExtraConfig.String
	} else {
		// 新增账号未传 config_json 时仍执行一次 Schema 必填项校验
		secretBytes, extraBytes, valErr := adapter.ValidateAndSplitConfig(adp.Metadata().ConfigSchema, nil)
		if valErr != nil {
			return nil, status.Errorf(codes.InvalidArgument, "channel config validation failed: %v", valErr)
		}
		extraJSON = string(extraBytes)
		if string(secretBytes) != "{}" && l.svcCtx.AEAD != nil {
			cipherText, _ = l.svcCtx.AEAD.Encrypt(secretBytes)
		}
	}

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
	st := int64(in.Status)
	if st <= 0 {
		st = 1
	}

	var existingOrderEnabled, existingOrderInterval, existingBalEnabled, existingBalInterval int64
	if existing != nil {
		existingOrderEnabled = existing.SyncOrderEnabled
		existingOrderInterval = existing.SyncOrderIntervalSec
		existingBalEnabled = existing.SyncBalanceEnabled
		existingBalInterval = existing.SyncBalanceIntervalSec
	}
	syncOrderEnabled, syncOrderInterval := resolveAccountSyncPolicy(in.SyncOrderEnabled, in.SyncOrderIntervalSec, existingOrderEnabled, existingOrderInterval, existing == nil)
	syncBalEnabled, syncBalInterval := resolveAccountSyncPolicy(in.SyncBalanceEnabled, in.SyncBalanceIntervalSec, existingBalEnabled, existingBalInterval, existing == nil)

	settleCycle := strings.ToUpper(strings.TrimSpace(in.SettleCycle))
	if settleCycle == "" {
		if existing != nil && strings.TrimSpace(existing.SettleCycle) != "" {
			settleCycle = existing.SettleCycle
		} else {
			settleCycle = "T+1"
		}
	}

	row := &model.TChannelAccount{
		AccountCode:            acctCode,
		ChannelId:              ch.Id,
		ChannelCode:            ch.ChannelCode,
		AccountName:            acctName,
		Mid:                    strings.TrimSpace(in.Mid),
		CredentialsCiphertext:  nullString(cipherText),
		ExtraConfig:            nullString(extraJSON),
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
		Status:                 st,
		Remark:                 strings.TrimSpace(in.Remark),
	}

	action := "CREATE"
	if existing == nil {
		res, err := l.svcCtx.AccountModel.Insert(l.ctx, row)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "insert channel account %q failed: %v", acctCode, err)
		}
		if id, err := res.LastInsertId(); err == nil {
			row.Id = id
		}
	} else {
		action = "UPDATE"
		row.Id = existing.Id
		row.MccWhitelist = existing.MccWhitelist
		row.DomainPoolId = existing.DomainPoolId
		// 若本次未传水位或代理池相关字段则允许按新值覆盖（显式设 0 即解除绑定）
		if err := l.svcCtx.AccountModel.Update(l.ctx, row); err != nil {
			return nil, status.Errorf(codes.Internal, "update channel account %q failed: %v", acctCode, err)
		}
	}

	// 立即广播热更新淘汰该账号（及所属通道）的 L1 解密凭据缓存
	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateAccount(l.ctx, acctCode, "upsert_account:"+acctCode)
	}

	// 写入脱敏审计日志（严格剔除 credentials_ciphertext，仅记录安全元信息）
	if l.svcCtx.AuditLogModel != nil {
		afterSafe, _ := json.Marshal(buildChannelAccountInfo(row))
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    2, // 2: t_channel_account
			TargetId:      row.Id,
			ChannelCode:   ch.ChannelCode,
			Action:        action,
			AfterData:     nullString(string(afterSafe)),
			TriggerSource: 2,
			OperatorId:    int64(in.OperatorId),
			Reason:        row.Remark,
		})
	}

	reloaded, err := l.svcCtx.AccountModel.FindOneByAccountCode(l.ctx, acctCode)
	if err == nil && reloaded != nil {
		row = reloaded
	}
	return &pb.UpsertChannelAccountResp{
		Account: buildChannelAccountInfo(row),
	}, nil
}

func parseOptionalDecimal(raw string) (decimal.Decimal, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return decimal.Zero, nil
	}
	return money.Parse(s)
}

func resolveAccountSyncPolicy(inEnabled *bool, inInterval *int32, existingEnabled, existingInterval int64, isCreate bool) (int64, int64) {
	enabled := existingEnabled
	if inEnabled != nil {
		enabled = boolToInt64(*inEnabled)
	} else if isCreate {
		enabled = 1
	}

	interval := existingInterval
	if inInterval != nil {
		if *inInterval > 0 {
			interval = int64(*inInterval)
		} else {
			interval = 0
		}
	} else if isCreate {
		interval = 0
	}
	return enabled, interval
}
