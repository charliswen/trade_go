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

// QueryPayinLogic 负责通过 Dispatcher 自动加载通道配置并主动向上游查询代收订单状态。
type QueryPayinLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewQueryPayinLogic 创建上游代收主动查单处理器。
func NewQueryPayinLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryPayinLogic {
	return &QueryPayinLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// QueryPayin 按自定义通道/账号编码自动加载配置并查询代收终态，同步记录脱敏查询日志。
func (l *QueryPayinLogic) QueryPayin(in *pb.QueryPayinReq) (*pb.QueryPayinResp, error) {
	targetCode := resolveTargetCode(in.AccountCode, in.ChannelCode)
	if targetCode == "" {
		return nil, status.Error(codes.InvalidArgument, "channel_code or account_code is required")
	}

	t2 := time.Now().UTC()
	resp, callErr := l.svcCtx.Dispatcher.QueryPayin(l.ctx, targetCode, adapter.QueryPayinRequest{
		OrderNo:        in.OrderNo,
		ChannelOrderNo: in.ChannelOrderNo,
		Currency:       strings.ToUpper(strings.TrimSpace(in.Currency)),
	})
	if grpcErr := mapAdapterErr(targetCode, callErr); grpcErr != nil {
		return nil, grpcErr
	}
	t3 := time.Now().UTC()
	upstreamMs := maxInt64(t3.Sub(t2).Milliseconds(), 0)

	stdStatus := adapter.StatusUnknown
	var (
		chOrderNo   = in.ChannelOrderNo
		rawCode     string
		rawMsg      string
		paidAmtStr  string
		respCcy     = strings.ToUpper(strings.TrimSpace(in.Currency))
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
		if resp.ChannelOrderNo != "" {
			chOrderNo = resp.ChannelOrderNo
		}
		stdStatus = resp.Status
		if resp.ActualAmount.IsPositive() {
			paidAmtStr = resp.ActualAmount.String()
		} else if resp.Amount.IsPositive() {
			paidAmtStr = resp.Amount.String()
		}
		if strings.TrimSpace(resp.Currency) != "" {
			respCcy = strings.ToUpper(strings.TrimSpace(resp.Currency))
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
		triggerType = 1
	}
	logID := insertPayinLogSafe(l.ctx, l.Logger, l.svcCtx, &model.TChannelPayinLog{
		TraceId:        in.TraceId,
		OrderNo:        in.OrderNo,
		ChannelOrderNo: chOrderNo,
		ChannelCode:    in.ChannelCode,
		AccountCode:    in.AccountCode,
		Currency:       strings.ToUpper(strings.TrimSpace(in.Currency)),
		Action:         "QUERY",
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

	return &pb.QueryPayinResp{
		ChannelLogId:   logID,
		ChannelOrderNo: chOrderNo,
		StandardStatus: string(stdStatus),
		RawCode:        rawCode,
		RawMessage:     rawMsg,
		StdCode:        normErr.StdCode,
		ErrorCategory:  normErr.ErrorCategory,
		IsFinalFail:    normErr.IsFinalFail,
		AllowFailover:  normErr.AllowFailover,
		I18NKey:        normErr.I18nKey,
		PaidAmount:     paidAmtStr,
		Currency:       respCcy,
		CardMeta:       cardMeta,
	}, nil
}
