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

// CancelPayoutLogic 负责通过 Dispatcher 自动加载通道配置并请求上游取消尚未出款的代付订单。
// 资金安全铁律：超时或传输异常一律返回 Cancelled=false 且 StandardStatus=UNKNOWN，绝不误释放商户资金。
type CancelPayoutLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCancelPayoutLogic 创建上游代付取消订单处理器。
func NewCancelPayoutLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CancelPayoutLogic {
	return &CancelPayoutLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CancelPayout 按自定义通道/账号编码自动加载配置并向 PSP 发起代付撤销请求，同步留痕脱敏日志。
func (l *CancelPayoutLogic) CancelPayout(in *pb.CancelPayoutReq) (*pb.CancelPayoutResp, error) {
	targetCode := resolveTargetCode(in.AccountCode, in.ChannelCode)
	if targetCode == "" {
		return nil, status.Error(codes.InvalidArgument, "channel_code or account_code is required")
	}

	var extra map[string]any
	if tok := strings.TrimSpace(in.ClaimToken); tok != "" {
		extra = map[string]any{"claim_token": tok}
	}
	t2 := time.Now().UTC()
	resp, callErr := l.svcCtx.Dispatcher.CancelPayout(l.ctx, targetCode, adapter.CancelPayoutRequest{
		OrderNo:        in.OrderNo,
		ChannelOrderNo: in.ChannelOrderNo,
		Currency:       strings.ToUpper(strings.TrimSpace(in.Currency)),
		Reason:         in.Reason,
		Extra:          extra,
	})
	if grpcErr := mapAdapterErr(targetCode, callErr); grpcErr != nil {
		return nil, grpcErr
	}
	t3 := time.Now().UTC()
	upstreamMs := maxInt64(t3.Sub(t2).Milliseconds(), 0)

	stdStatus := adapter.StatusUnknown
	var (
		chOrderNo   = in.ChannelOrderNo
		cancelled   bool
		rawCode     string
		rawMsg      string
		reqPayload  string
		respPayload string
		errMsg      string
		httpStatus  int64
	)
	if callErr != nil {
		// 资金安全铁律：通信异常严禁判取消成功
		errMsg = callErr.Error()
		cancelled = false
		stdStatus = adapter.StatusUnknown
	} else if resp != nil {
		if resp.ChannelOrderNo != "" {
			chOrderNo = resp.ChannelOrderNo
		}
		stdStatus = resp.Status
		cancelled = resp.Cancelled
		if resp.Error != nil {
			rawCode = resp.Error.RawCode
			rawMsg = resp.Error.RawMessage
		}
		reqPayload = resp.Transport.MaskedRequest
		respPayload = resp.Transport.MaskedResponse
		httpStatus = int64(resp.Transport.HTTPStatus)
	}

	triggerType := int64(1)
	if in.OperatorId > 0 {
		triggerType = 3 // 3: 人工操作触发
	}
	logID := insertPayoutLogSafe(l.ctx, l.Logger, l.svcCtx, &model.TChannelPayoutLog{
		TraceId:        in.TraceId,
		OrderNo:        in.OrderNo,
		ChannelOrderNo: chOrderNo,
		ChannelCode:    in.ChannelCode,
		AccountCode:    in.AccountCode,
		Currency:       strings.ToUpper(strings.TrimSpace(in.Currency)),
		Action:         "CANCEL",
		TriggerType:    triggerType,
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

	return &pb.CancelPayoutResp{
		ChannelLogId:   logID,
		ChannelOrderNo: chOrderNo,
		StandardStatus: string(stdStatus),
		Cancelled:      cancelled,
		RawCode:        rawCode,
		RawMessage:     rawMsg,
	}, nil
}
