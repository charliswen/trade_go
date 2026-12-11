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
)

// CreateRefundLogic 负责通过 Dispatcher 自动加载通道配置并向上游发起代收退款申请。
type CreateRefundLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCreateRefundLogic 创建上游代收退款派发处理器。
func NewCreateRefundLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateRefundLogic {
	return &CreateRefundLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreateRefund 按自定义通道/账号编码自动加载配置并发起退款，超时或传输异常统一返回 UNKNOWN。
func (l *CreateRefundLogic) CreateRefund(in *pb.CreateRefundReq) (*pb.CreateRefundResp, error) {
	amt, err := money.Parse(in.Amount)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid refund amount: %v", err)
	}
	targetCode := resolveTargetCode(in.AccountCode, in.ChannelCode)
	if targetCode == "" {
		return nil, status.Error(codes.InvalidArgument, "channel_code or account_code is required")
	}

	ccy := strings.ToUpper(strings.TrimSpace(in.Currency))
	minorUnit := in.MinorUnit
	// 若调用方未显式传入精度（<=0），从 t_currency 按币种解析真实精度（兼容 JPY=0 / KWD=3），防止写死 2 导致退款差 100 倍
	if minorUnit <= 0 && ccy != "" && l.svcCtx.CurrencyModel != nil {
		if cur, cErr := l.svcCtx.CurrencyModel.FindOneByCode(l.ctx, ccy); cErr == nil && cur != nil && cur.MinorUnit >= 0 {
			minorUnit = int32(cur.MinorUnit)
		}
	}

	t2 := time.Now().UTC()
	resp, callErr := l.svcCtx.Dispatcher.CreateRefund(l.ctx, targetCode, adapter.RefundRequest{
		RefundNo:       in.RefundNo,
		OrderNo:        in.OrderNo,
		ChannelOrderNo: in.ChannelOrderNo,
		Currency:       ccy,
		MinorUnit:      minorUnit,
		Amount:         amt,
		Reason:         in.Reason,
	})
	if grpcErr := mapAdapterErr(targetCode, callErr); grpcErr != nil {
		return nil, grpcErr
	}
	t3 := time.Now().UTC()
	upstreamMs := maxInt64(t3.Sub(t2).Milliseconds(), 0)

	stdStatus := adapter.StatusUnknown
	var (
		chRefundNo, rawCode, rawMsg, reqPayload, respPayload, errMsg string
		httpStatus                                                   int64
	)
	if callErr != nil {
		errMsg = callErr.Error()
	} else if resp != nil {
		chRefundNo = resp.ChannelRefundNo
		stdStatus = resp.Status
		if resp.Error != nil {
			rawCode = resp.Error.RawCode
			rawMsg = resp.Error.RawMessage
		}
		reqPayload = resp.Transport.MaskedRequest
		respPayload = resp.Transport.MaskedResponse
		httpStatus = int64(resp.Transport.HTTPStatus)
	}

	logID := insertPayinLogSafe(l.ctx, l.Logger, l.svcCtx, &model.TChannelPayinLog{
		TraceId:        in.TraceId,
		OrderNo:        in.OrderNo,
		ChannelOrderNo: chRefundNo,
		ChannelCode:    in.ChannelCode,
		AccountCode:    in.AccountCode,
		Currency:       strings.ToUpper(strings.TrimSpace(in.Currency)),
		Action:         "REFUND",
		TriggerType:    1,
		HttpStatus:     httpStatus,
		ConsumeMs:      upstreamMs,
		T2At:           sql.NullTime{Time: t2, Valid: true},
		T3At:           sql.NullTime{Time: t3, Valid: callErr == nil},
		UpstreamMs:     upstreamMs,
		ReqPayload:     nullString(reqPayload),
		RespPayload:    nullString(respPayload),
		RawCode:        rawCode,
		StdCode:        string(stdStatus),
		ErrorMsg:       errMsg,
	})

	return &pb.CreateRefundResp{
		ChannelLogId:    logID,
		ChannelRefundNo: chRefundNo,
		StandardStatus:  string(stdStatus),
		RawCode:         rawCode,
		RawMessage:      rawMsg,
	}, nil
}
