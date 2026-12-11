package logic

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/model"
	"trade_go/app/channel/router"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
	"trade_go/pkg/crypto"
	"trade_go/pkg/payutil"
)

// UpsertChannelLogic 处理管理后台新增或更新上游通道主配置（含支持的国家与币种归一化），
// 写库后自动记录审计日志并广播全集群热更新淘汰通道缓存。
type UpsertChannelLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewUpsertChannelLogic 创建通道主配置写入处理器。
func NewUpsertChannelLogic(ctx context.Context, svcCtx *svc.ServiceContext) *UpsertChannelLogic {
	return &UpsertChannelLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// UpsertChannel 新增或更新 t_channel 记录，自动校验 adapter_code 已注册并归一化支持的国家/币种列表。
func (l *UpsertChannelLogic) UpsertChannel(in *pb.UpsertChannelReq) (*pb.UpsertChannelResp, error) {
	chCode := strings.TrimSpace(in.ChannelCode)
	chName := strings.TrimSpace(in.ChannelName)
	adapterCode := strings.ToLower(strings.TrimSpace(in.AdapterCode))
	if chCode == "" || chName == "" || adapterCode == "" {
		return nil, status.Error(codes.InvalidArgument, "channel_code, channel_name and adapter_code are required")
	}

	adp, ok := l.svcCtx.Adapters.Get(adapterCode)
	if !ok {
		return nil, status.Errorf(codes.InvalidArgument, "adapter_code %q is not registered", adapterCode)
	}
	meta := adp.Metadata()

	// 若未显式传入国家/币种范围，自动继承适配器元数据声明的默认值
	rawCountries := in.SupportedCountries
	if len(rawCountries) == 0 {
		rawCountries = meta.SupportedCountries
	}
	countriesCSV, _, err := router.NormalizeCountryList(rawCountries)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid supported_countries: %v", err)
	}

	rawCurrencies := in.SupportedCurrencies
	if len(rawCurrencies) == 0 {
		rawCurrencies = meta.SupportedCurrencies
	}
	currenciesCSV, _, err := router.NormalizeCurrencyList(rawCurrencies)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid supported_currencies: %v", err)
	}

	whitelistCSV, err := payutil.NormalizeIPWhitelist(in.WebhookIpWhitelist)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid webhook_ip_whitelist: %v", err)
	}

	chType := int64(in.ChannelType)
	if chType <= 0 {
		chType = 4 // 默认综合 PSP
	}
	envVal := int64(in.Env)
	if envVal != 1 && envVal != 2 {
		envVal = 2 // 默认生产环境
	}
	timeoutMs := in.TimeoutMs
	if timeoutMs <= 0 {
		timeoutMs = 15000
	}
	st := int64(in.Status)
	if st <= 0 {
		st = 3 // 新增默认关闭，需确认配置后再开启
	}
	checkBillTime := strings.TrimSpace(in.CheckBillTime)
	if checkBillTime == "" {
		checkBillTime = "00:00"
	}

	existing, findErr := l.svcCtx.ChannelModel.FindOneByChannelCode(l.ctx, chCode)
	if findErr != nil && !errors.Is(findErr, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "query channel %q failed: %v", chCode, findErr)
	}

	cbToken := strings.TrimSpace(in.CallbackToken)
	if cbToken == "" {
		if existing != nil && existing.CallbackToken != "" {
			cbToken = existing.CallbackToken
		} else {
			cbToken, _ = crypto.RandomHex(16)
		}
	}
	// 强校验回调防猜测 Token 全平台唯一，确保 /webhook/{token} 可确定性反查唯一通道
	if cbToken != "" {
		conflict, tokErr := l.svcCtx.ChannelModel.FindOneByCallbackToken(l.ctx, cbToken)
		if tokErr != nil && !errors.Is(tokErr, model.ErrNotFound) {
			return nil, status.Errorf(codes.Internal, "check callback_token uniqueness failed: %v", tokErr)
		}
		if conflict != nil && (existing == nil || conflict.Id != existing.Id) {
			return nil, status.Errorf(codes.AlreadyExists, "callback_token is already bound to channel %q", conflict.ChannelCode)
		}
	}

	row := &model.TChannel{
		ChannelCode:              chCode,
		ChannelName:              chName,
		ChannelType:              chType,
		AdapterCode:              adapterCode,
		SupportedCountries:       countriesCSV,
		SupportedCurrencies:      currenciesCSV,
		Env:                      envVal,
		ApiBaseUrl:               strings.TrimSpace(in.ApiBaseUrl),
		CallbackDomain:           strings.TrimSpace(in.CallbackDomain),
		CallbackToken:            cbToken,
		ReturnDomain:             strings.TrimSpace(in.ReturnDomain),
		CheckoutDomain:           strings.TrimSpace(in.CheckoutDomain),
		WebhookIpWhitelist:       nullString(whitelistCSV),
		TimeoutMs:                timeoutMs,
		SupportPartialAutoRefund: boolToInt64(in.SupportPartialAutoRefund),
		SyncOrder:                boolToInt64(in.SyncOrder),
		CheckBill:                boolToInt64(in.CheckBill),
		CheckBillTime:            checkBillTime,
		Status:                   st,
		Remark:                   strings.TrimSpace(in.Remark),
	}

	action := "CREATE"
	var beforeSnap string
	if existing == nil {
		res, err := l.svcCtx.ChannelModel.Insert(l.ctx, row)
		if err != nil {
			return nil, status.Errorf(codes.Internal, "insert channel %q failed: %v", chCode, err)
		}
		if id, err := res.LastInsertId(); err == nil {
			row.Id = id
		}
	} else {
		action = "UPDATE"
		if b, err := json.Marshal(existing); err == nil {
			beforeSnap = string(b)
		}
		row.Id = existing.Id
		if err := l.svcCtx.ChannelModel.Update(l.ctx, row); err != nil {
			return nil, status.Errorf(codes.Internal, "update channel %q failed: %v", chCode, err)
		}
	}

	// 广播热更新淘汰全集群通道与账号 L1 缓存
	if l.svcCtx.ConfigCache != nil {
		_ = l.svcCtx.ConfigCache.InvalidateChannel(l.ctx, "upsert_channel:"+chCode)
	}

	// 写入通道配置审计日志（不含密钥）
	if l.svcCtx.AuditLogModel != nil {
		afterBytes, _ := json.Marshal(row)
		_, _ = l.svcCtx.AuditLogModel.Insert(l.ctx, &model.TChannelAuditLog{
			TargetType:    1, // 1: t_channel
			TargetId:      row.Id,
			ChannelCode:   chCode,
			Action:        action,
			BeforeData:    nullString(beforeSnap),
			AfterData:     nullString(string(afterBytes)),
			TriggerSource: 2, // 2: 运营人工
			OperatorId:    int64(in.OperatorId),
			Reason:        row.Remark,
		})
	}

	reloaded, err := l.svcCtx.ChannelModel.FindOneByChannelCode(l.ctx, chCode)
	if err == nil && reloaded != nil {
		row = reloaded
	}
	return &pb.UpsertChannelResp{
		Channel: buildChannelInfo(l.svcCtx, row),
	}, nil
}

func boolToInt64(b bool) int64 {
	if b {
		return 1
	}
	return 0
}
