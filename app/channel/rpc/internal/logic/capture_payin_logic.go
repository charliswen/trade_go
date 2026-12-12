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
	"trade_go/pkg/mask"
	"trade_go/pkg/money"
)

// CapturePayinLogic 负责调用支持预授权能力的通道适配器发起请款（Capture），并完整落库通道审计日志。
type CapturePayinLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCapturePayinLogic 创建上游预授权请款处理器。
func NewCapturePayinLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CapturePayinLogic {
	return &CapturePayinLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CapturePayin 调用 Dispatcher.CapturePayin 对已预授权订单执行全额或部分请款，并将脱敏报文写入 t_channel_payin_log。
func (l *CapturePayinLogic) CapturePayin(in *pb.CapturePayinReq) (*pb.CapturePayinResp, error) {
	targetCode := resolveTargetCode(in.AccountCode, in.ChannelCode)
	if targetCode == "" {
		return nil, status.Error(codes.InvalidArgument, "channel_code or account_code is required")
	}
	amt, err := money.Parse(in.Amount)
	if err != nil || !amt.IsPositive() {
		return nil, status.Errorf(codes.InvalidArgument, "positive capture amount is required: %v", err)
	}

	ccy := strings.ToUpper(strings.TrimSpace(in.Currency))
	t2 := time.Now().UTC()
	resp, callErr := l.svcCtx.Dispatcher.CapturePayin(l.ctx, targetCode, adapter.CaptureRequest{
		OrderNo:        strings.TrimSpace(in.OrderNo),
		ChannelOrderNo: strings.TrimSpace(in.ChannelOrderNo),
		CaptureNo:      strings.TrimSpace(in.CaptureNo),
		Currency:       ccy,
		MinorUnit:      in.MinorUnit,
		Amount:         amt,
	})
	if grpcErr := mapAdapterErr(targetCode, callErr); grpcErr != nil {
		return nil, grpcErr
	}
	t3 := time.Now().UTC()
	upstreamMs := maxInt64(t3.Sub(t2).Milliseconds(), 0)

	stdStatus := adapter.StatusUnknown
	var (
		chOrderNo   = strings.TrimSpace(in.ChannelOrderNo)
		capturedAmt = amt.String()
		rawCode     string
		rawMsg      string
		reqPayload  string
		respPayload string
		errMsg      string
		httpStatus  int64
		adapterErr  *adapter.NormalizedError
		cardMeta    *pb.PayinCardMeta
	)
	if callErr != nil {
		errMsg = callErr.Error()
	} else if resp != nil {
		if strings.TrimSpace(resp.ChannelOrderNo) != "" {
			chOrderNo = strings.TrimSpace(resp.ChannelOrderNo)
		}
		stdStatus = resp.Status
		if resp.ActualAmount.IsPositive() {
			capturedAmt = resp.ActualAmount.String()
		} else if resp.Amount.IsPositive() {
			capturedAmt = resp.Amount.String()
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

	stdStatus, normErr := normalizeUpstreamError(l.ctx, l.svcCtx, in.ChannelCode, 1, rawCode, stdStatus, adapterErr)

	triggerType := int64(in.TriggerType)
	if triggerType <= 0 {
		triggerType = 3
	}
	logID := insertPayinLogSafe(l.ctx, l.Logger, l.svcCtx, &model.TChannelPayinLog{
		TraceId:        strings.TrimSpace(in.TraceId),
		OrderNo:        strings.TrimSpace(in.OrderNo),
		MerchantId:     int64(in.MerchantId),
		ChannelOrderNo: chOrderNo,
		ChannelCode:    strings.TrimSpace(in.ChannelCode),
		AccountCode:    strings.TrimSpace(in.AccountCode),
		Currency:       ccy,
		Action:         "CAPTURE",
		TriggerType:    triggerType,
		HttpStatus:     httpStatus,
		ConsumeMs:      upstreamMs,
		T2At:           sql.NullTime{Time: t2, Valid: true},
		T3At:           sql.NullTime{Time: t3, Valid: callErr == nil},
		UpstreamMs:     upstreamMs,
		ReqPayload:     nullString(reqPayload),
		RespPayload:    nullString(respPayload),
		RawCode:        rawCode,
		StdCode:        normErr.StdCode,
		ErrorMsg:       errMsg,
	})

	return &pb.CapturePayinResp{
		ChannelLogId:   logID,
		ChannelOrderNo: chOrderNo,
		StandardStatus: string(stdStatus),
		CapturedAmount: capturedAmt,
		RawCode:        rawCode,
		RawMessage:     rawMsg,
		StdCode:        normErr.StdCode,
		CardMeta:       cardMeta,
	}, nil
}

// cardMetaToPB 将适配器返回的卡元数据转换为 Proto，并强制对 CardBin 执行 6 位 PCI 截断（Req 3.5.1）。
func cardMetaToPB(m *adapter.CardMeta) *pb.PayinCardMeta {
	if m == nil {
		return nil
	}
	return &pb.PayinCardMeta{
		CardScheme:        strings.ToUpper(strings.TrimSpace(m.CardScheme)),
		CardType:          strings.ToUpper(strings.TrimSpace(m.CardType)),
		CardBin:           mask.TruncateCardBIN(m.CardBin),
		CardLast4:         strings.TrimSpace(m.CardLast4),
		CardFingerprint:   strings.TrimSpace(m.CardFingerprint),
		NetworkToken:      strings.TrimSpace(m.NetworkToken),
		CardExpMonth:      strings.TrimSpace(m.CardExpMonth),
		CardExpYear:       strings.TrimSpace(m.CardExpYear),
		CardHolderName:    strings.TrimSpace(m.CardHolderName),
		IssuerCountry:     strings.ToUpper(strings.TrimSpace(m.IssuerCountry)),
		IsCommercial:      m.IsCommercial,
		BillingDescriptor: strings.TrimSpace(m.BillingDescriptor),
		AuthCode:          strings.TrimSpace(m.AuthCode),
		Arn:               strings.TrimSpace(m.ARN),
		Rrn:               strings.TrimSpace(m.RRN),
		ThreeDsVersion:    strings.TrimSpace(m.ThreeDSVersion),
		ThreeDsStatus:     m.ThreeDSStatus,
		Eci:               strings.TrimSpace(m.ECI),
		Cavv:              strings.TrimSpace(m.CAVV),
		DsTransId:         strings.TrimSpace(m.DSTransID),
		AcsTransId:        strings.TrimSpace(m.ACSTransID),
	}
}
