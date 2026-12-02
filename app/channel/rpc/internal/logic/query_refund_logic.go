package logic

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/adapter"
	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
)

// QueryRefundLogic 负责通过 Dispatcher 自动加载通道配置并查询代收退款单最终状态。
type QueryRefundLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewQueryRefundLogic 创建上游退款主动查单处理器。
func NewQueryRefundLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryRefundLogic {
	return &QueryRefundLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// QueryRefund 按自定义通道/账号编码自动加载配置并查询退款状态与渠道参考号（如 UTR）。
func (l *QueryRefundLogic) QueryRefund(in *pb.QueryRefundReq) (*pb.QueryRefundResp, error) {
	targetCode := resolveTargetCode(in.AccountCode, in.ChannelCode)
	if targetCode == "" {
		return nil, status.Error(codes.InvalidArgument, "channel_code or account_code is required")
	}

	t2 := time.Now().UTC()
	resp, callErr := l.svcCtx.Dispatcher.QueryRefund(l.ctx, targetCode, adapter.QueryRefundRequest{
		RefundNo:        in.RefundNo,
		ChannelRefundNo: in.ChannelRefundNo,
		OrderNo:         in.OrderNo,
		ChannelOrderNo:  in.ChannelOrderNo,
		Currency:        strings.ToUpper(strings.TrimSpace(in.Currency)),
	})
	if grpcErr := mapAdapterErr(targetCode, callErr); grpcErr != nil {
		return nil, grpcErr
	}
	t3 := time.Now().UTC()
	upstreamMs := maxInt64(t3.Sub(t2).Milliseconds(), 0)

	stdStatus := adapter.StatusUnknown
	var (
		chRefundNo = in.ChannelRefundNo
		refundAmt  string
		currency   = strings.ToUpper(strings.TrimSpace(in.Currency))
		payRef     string
		rawCode    string
		rawMsg     string
		reqPayload string
		respBody   string
		errMsg     string
		httpStatus int64
	)
	if callErr != nil {
		errMsg = callErr.Error()
	} else if resp != nil {
		if resp.ChannelRefundNo != "" {
			chRefundNo = resp.ChannelRefundNo
		}
		stdStatus = resp.Status
		refundAmt = resp.RefundAmount.String()
		if resp.Currency != "" {
			currency = resp.Currency
		}
		payRef = resp.PaymentReference
		if resp.Error != nil {
			rawCode = resp.Error.RawCode
			rawMsg = resp.Error.RawMessage
		}
		reqPayload = resp.Transport.MaskedRequest
		respBody = resp.Transport.MaskedResponse
		httpStatus = int64(resp.Transport.HTTPStatus)
	}

	logID := insertPayinLogSafe(l.ctx, l.Logger, l.svcCtx, &model.TChannelPayinLog{
		TraceId:        in.TraceId,
		OrderNo:        in.OrderNo,
		ChannelOrderNo: chRefundNo,
		ChannelCode:    in.ChannelCode,
		AccountCode:    in.AccountCode,
		Currency:       currency,
		Action:         "REFUND_QUERY",
		TriggerType:    1,
		HttpStatus:     httpStatus,
		ConsumeMs:      upstreamMs,
		T2At:           sql.NullTime{Time: t2, Valid: true},
		T3At:           sql.NullTime{Time: t3, Valid: callErr == nil},
		UpstreamMs:     upstreamMs,
		ReqPayload:     nullString(reqPayload),
		RespPayload:    nullString(respBody),
		RawCode:        rawCode,
		StdCode:        string(stdStatus),
		ErrorMsg:       errMsg,
	})

	return &pb.QueryRefundResp{
		ChannelLogId:     logID,
		ChannelRefundNo:  chRefundNo,
		StandardStatus:   string(stdStatus),
		RefundAmount:     refundAmt,
		Currency:         currency,
		PaymentReference: payRef,
		RawCode:          rawCode,
		RawMessage:       rawMsg,
	}, nil
}
