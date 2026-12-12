package logic

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/adapter"
	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
	"trade_go/pkg/money"
	"trade_go/pkg/userprofile"
)

// CreatePayinLogic 负责路由到对应上游适配器发起代收下单，并完整记录 T1~T4 分段耗时与脱敏报文到 t_channel_payin_log。
type CreatePayinLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCreatePayinLogic 创建上游代收下单逻辑处理器。
func NewCreatePayinLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreatePayinLogic {
	return &CreatePayinLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreatePayin 调用已注册的渠道适配器向 PSP 发起代收下单，自动计算 T1~T4 耗时并落库通道报文日志。
func (l *CreatePayinLogic) CreatePayin(in *pb.CreatePayinReq) (*pb.CreatePayinResp, error) {
	amt, err := money.Parse(in.Amount)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid amount: %v", err)
	}

	targetCode := resolveTargetCode(in.AccountCode, in.ChannelCode)
	if targetCode == "" {
		return nil, status.Error(codes.InvalidArgument, "channel_code or account_code is required")
	}

	// T1: 网关接单时刻（由上游调用方透传）；T2: 发起上游 HTTP 请求前时刻
	t1 := time.Now().UTC()
	if in.T1UnixMs > 0 {
		t1 = time.UnixMilli(in.T1UnixMs).UTC()
	}
	t2 := time.Now().UTC()

	// 查询通道用户绑定复用或补全标准化付款人资料（同平台用户同通道同子商户优先复用已建档上游编号与资料快照）
	chKey := strings.TrimSpace(in.ChannelCode)
	if chKey == "" {
		chKey = targetCode
	}
	resolvedProfile, cachedUpstreamUserID, reusedBinding := resolveChannelUser(
		l.ctx, l.svcCtx, 1, chKey, in.AccountCode, in.PlatformUserNo, in.OrderNo,
		userprofile.Profile{
			FirstName:   in.PayerFirstName,
			LastName:    in.PayerLastName,
			FullName:    in.PayerName,
			Email:       in.PayerEmail,
			Phone:       in.PayerPhone,
			CountryCode: strings.ToUpper(in.CountryCode),
			State:       in.PayerState,
			City:        in.PayerCity,
			Street1:     in.PayerStreet1,
			PostalCode:  in.PayerPostalCode,
			Birthday:    in.PayerBirthday,
		},
	)

	// 仅传入自定义通道/账号编码，由 Dispatcher 自动查库、校验启用状态、解密密钥并路由到对应适配器
	resp, callErr := l.svcCtx.Dispatcher.CreatePayin(l.ctx, targetCode, adapter.PayinRequest{
		OrderNo:     in.OrderNo,
		MethodCode:  in.MethodCode,
		CountryCode: strings.ToUpper(in.CountryCode),
		Currency:    strings.ToUpper(in.Currency),
		MinorUnit:   in.MinorUnit,
		Amount:      amt,
		Preauth:     in.Preauth,
		Subject:     in.Subject,
		ClientIP:    in.ClientIp,
		ReturnURL:   in.ReturnUrl,
		NotifyURL:   in.NotifyUrl,
		Payer: &adapter.PayerInfo{
			UserID:         in.MerchantUserId,
			PlatformUserNo: in.PlatformUserNo,
			UpstreamUserID: cachedUpstreamUserID,
			FirstName:      resolvedProfile.FirstName,
			LastName:       resolvedProfile.LastName,
			FullName:       resolvedProfile.FullName,
			Email:          resolvedProfile.Email,
			Phone:          resolvedProfile.Phone,
			Birthday:       resolvedProfile.Birthday,
			BillingAddress: &adapter.AddressInfo{
				Country:    resolvedProfile.CountryCode,
				State:      resolvedProfile.State,
				City:       resolvedProfile.City,
				Street1:    resolvedProfile.Street1,
				PostalCode: resolvedProfile.PostalCode,
			},
		},
		Extra: parseExtraJSON(in.ExtraJson),
	})
	if grpcErr := mapAdapterErr(targetCode, callErr); grpcErr != nil {
		return nil, grpcErr
	}

	// T3: 收到上游响应时刻；分别统计内部前置耗时 preMs 与上游网络耗时 upstreamMs
	t3 := time.Now().UTC()
	upstreamMs := t3.Sub(t2).Milliseconds()
	preMs := maxInt64(t2.Sub(t1).Milliseconds(), 0)

	stdStatus := adapter.StatusUnknown
	var (
		chOrderNo, payURL, rawCode, rawMsg, reqPayload, respPayload, errMsg string
		upstreamUserID                                                      = cachedUpstreamUserID
		httpStatus                                                          int64
		adapterErr                                                          *adapter.NormalizedError
		cardMeta                                                            *pb.PayinCardMeta
	)
	if callErr != nil {
		// 资金安全铁律：上游网络超时或传输错误一律映射为 UNKNOWN，严禁直接判为 FINAL_FAIL
		errMsg = callErr.Error()
		stdStatus = adapter.StatusUnknown
	} else if resp != nil {
		chOrderNo = resp.ChannelOrderNo
		stdStatus = resp.Status
		if strings.TrimSpace(resp.UpstreamUserID) != "" {
			upstreamUserID = strings.TrimSpace(resp.UpstreamUserID)
			if !reusedBinding || upstreamUserID != cachedUpstreamUserID {
				saveChannelUserBindingSafe(
					l.ctx, l.Logger, l.svcCtx, 1, chKey, in.AccountCode,
					in.PlatformUserNo, in.MerchantId, in.MerchantUserId, upstreamUserID, resolvedProfile,
				)
			}
		}
		if resp.Checkout != nil {
			payURL = resp.Checkout.RedirectURL
			if payURL == "" {
				payURL = resp.Checkout.QRCode
			}
		}
		if resp.Error != nil {
			adapterErr = resp.Error
			rawCode = resp.Error.RawCode
			rawMsg = resp.Error.RawMessage
		}
		reqPayload = resp.Transport.MaskedRequest
		respPayload = resp.Transport.MaskedResponse
		httpStatus = int64(resp.Transport.HTTPStatus)
		cardMeta = cardMetaToPB(resp.CardMeta)
	}

	// 通过 t_channel_error_mapping 归一化上游错误码与容灾控制标记，并同步驱动熔断统计与日/月限额累计
	stdStatus, normErr := normalizeUpstreamError(l.ctx, l.svcCtx, in.ChannelCode, 1, rawCode, stdStatus, adapterErr)
	healthy := isChannelCallHealthy(callErr, stdStatus, normErr)
	recordCircuitOutcome(l.ctx, l.Logger, l.svcCtx, 1, in.ChannelCode, in.AccountCode, in.MethodCode, in.Currency, healthy, upstreamMs)
	recordAcceptedQuotaUsage(l.ctx, l.Logger, l.svcCtx, in.AccountCode, 1, in.MethodCode, in.CountryCode, in.Currency, in.ProductId, in.ProductCode, stdStatus, amt)

	// T4: 响应解析完成时刻；若上游耗时达到阈值则标记 is_timeout=1 供监控告警使用
	t4 := time.Now().UTC()
	postMs := maxInt64(t4.Sub(t3).Milliseconds(), 0)
	totalMs := maxInt64(t4.Sub(t1).Milliseconds(), 0)
	var isTimeout int64
	if l.svcCtx.Config.LatencyTimeoutThresholdMs > 0 && upstreamMs >= l.svcCtx.Config.LatencyTimeoutThresholdMs {
		isTimeout = 1
	}

	logRec := &model.TChannelPayinLog{
		TraceId:        in.TraceId,
		OrderNo:        in.OrderNo,
		MerchantId:     int64(in.MerchantId),
		ChannelOrderNo: chOrderNo,
		ChannelCode:    in.ChannelCode,
		AccountCode:    in.AccountCode,
		MethodCode:     in.MethodCode,
		Currency:       strings.ToUpper(in.Currency),
		Action:         "CREATE",
		TriggerType:    1, // 1: 系统实时触发
		HttpStatus:     httpStatus,
		ConsumeMs:      upstreamMs,
		T1At:           sql.NullTime{Time: t1, Valid: true},
		T2At:           sql.NullTime{Time: t2, Valid: true},
		T3At:           sql.NullTime{Time: t3, Valid: callErr == nil},
		T4At:           sql.NullTime{Time: t4, Valid: true},
		PreMs:          preMs,
		UpstreamMs:     upstreamMs,
		PostMs:         postMs,
		TotalMs:        totalMs,
		IsTimeout:      isTimeout,
		ReqPayload:     sql.NullString{String: reqPayload, Valid: reqPayload != ""},
		RespPayload:    sql.NullString{String: respPayload, Valid: respPayload != ""},
		RawCode:        rawCode,
		StdCode:        normErr.StdCode,
		ErrorMsg:       errMsg,
	}

	// 报文日志落库失败仅记录错误日志，不阻断主交易结果返回
	logID := insertPayinLogSafe(l.ctx, l.Logger, l.svcCtx, logRec)

	return &pb.CreatePayinResp{
		ChannelLogId:   logID,
		ChannelOrderNo: chOrderNo,
		StandardStatus: string(stdStatus),
		PayUrl:         payURL,
		RawCode:        rawCode,
		RawMessage:     rawMsg,
		UpstreamMs:     upstreamMs,
		StdCode:        normErr.StdCode,
		ErrorCategory:  normErr.ErrorCategory,
		IsFinalFail:    normErr.IsFinalFail,
		AllowFailover:  normErr.AllowFailover,
		I18NKey:        normErr.I18nKey,
		UpstreamUserId: upstreamUserID,
		PlatformUserNo: in.PlatformUserNo,
		CardMeta:       cardMeta,
	}, nil
}
