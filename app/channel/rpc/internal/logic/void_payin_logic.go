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
)

// VoidPayinLogic 负责调用支持预授权能力的通道适配器发起预授权撤销（Void），并完整落库通道审计日志。
type VoidPayinLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewVoidPayinLogic 创建上游预授权撤销处理器。
func NewVoidPayinLogic(ctx context.Context, svcCtx *svc.ServiceContext) *VoidPayinLogic {
	return &VoidPayinLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// VoidPayin 调用 Dispatcher.VoidPayin 撤销未请款的预授权订单，并将脱敏报文写入 t_channel_payin_log。
func (l *VoidPayinLogic) VoidPayin(in *pb.VoidPayinReq) (*pb.VoidPayinResp, error) {
	targetCode := resolveTargetCode(in.AccountCode, in.ChannelCode)
	if targetCode == "" {
		return nil, status.Error(codes.InvalidArgument, "channel_code or account_code is required")
	}

	ccy := strings.ToUpper(strings.TrimSpace(in.Currency))
	t2 := time.Now().UTC()
	resp, callErr := l.svcCtx.Dispatcher.VoidPayin(l.ctx, targetCode, adapter.VoidRequest{
		OrderNo:        strings.TrimSpace(in.OrderNo),
		ChannelOrderNo: strings.TrimSpace(in.ChannelOrderNo),
		Reason:         strings.TrimSpace(in.Reason),
	})
	if grpcErr := mapAdapterErr(targetCode, callErr); grpcErr != nil {
		return nil, grpcErr
	}
	t3 := time.Now().UTC()
	upstreamMs := maxInt64(t3.Sub(t2).Milliseconds(), 0)

	stdStatus := adapter.StatusUnknown
	var (
		chOrderNo   = strings.TrimSpace(in.ChannelOrderNo)
		rawCode     string
		rawMsg      string
		reqPayload  string
		respPayload string
		errMsg      string
		httpStatus  int64
		adapterErr  *adapter.NormalizedError
	)
	if callErr != nil {
		errMsg = callErr.Error()
	} else if resp != nil {
		if strings.TrimSpace(resp.ChannelOrderNo) != "" {
			chOrderNo = strings.TrimSpace(resp.ChannelOrderNo)
		}
		stdStatus = resp.Status
		if resp.Error != nil {
			adapterErr = resp.Error
			rawCode = resp.Error.RawCode
			rawMsg = resp.Error.RawMessage
		}
		reqPayload = resp.Transport.MaskedRequest
		respPayload = resp.Transport.MaskedResponse
		httpStatus = int64(resp.Transport.HTTPStatus)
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
		Action:         "VOID",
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

	return &pb.VoidPayinResp{
		ChannelLogId:   logID,
		ChannelOrderNo: chOrderNo,
		StandardStatus: string(stdStatus),
		RawCode:        rawCode,
		RawMessage:     rawMsg,
		StdCode:        normErr.StdCode,
	}, nil
}
