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

// QueryPayoutLogic 负责通过 Dispatcher 自动加载通道配置并主动向上游查询代付订单终态（核实 UNKNOWN/PENDING）。
type QueryPayoutLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewQueryPayoutLogic 创建上游代付主动查单处理器。
func NewQueryPayoutLogic(ctx context.Context, svcCtx *svc.ServiceContext) *QueryPayoutLogic {
	return &QueryPayoutLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// QueryPayout 按自定义通道/账号编码自动加载配置并查询代付状态、部分成功金额、银行参考号与待领取/可取消标记。
func (l *QueryPayoutLogic) QueryPayout(in *pb.QueryPayoutReq) (*pb.QueryPayoutResp, error) {
	targetCode := resolveTargetCode(in.AccountCode, in.ChannelCode)
	if targetCode == "" {
		return nil, status.Error(codes.InvalidArgument, "channel_code or account_code is required")
	}

	var extra map[string]any
	if tok := strings.TrimSpace(in.ClaimToken); tok != "" {
		extra = map[string]any{"claim_token": tok}
	}
	t2 := time.Now().UTC()
	resp, callErr := l.svcCtx.Dispatcher.QueryPayout(l.ctx, targetCode, adapter.QueryPayoutRequest{
		OrderNo:        in.OrderNo,
		ChannelOrderNo: in.ChannelOrderNo,
		Currency:       strings.ToUpper(strings.TrimSpace(in.Currency)),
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
		successAmt  string
		failedAmt   string
		bankRefNo   string
		claimURL    string
		claimToken  string
		unclaimed   bool
		cancelable  bool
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
		if resp.ChannelOrderNo != "" {
			chOrderNo = resp.ChannelOrderNo
		}
		stdStatus = resp.Status
		successAmt = resp.SuccessAmount.String()
		failedAmt = resp.FailedAmount.String()
		bankRefNo = resp.BankReferenceNo
		claimURL = resp.ClaimURL
		claimToken = resp.ClaimToken
		unclaimed = resp.Unclaimed
		cancelable = resp.Cancelable
		if resp.Error != nil {
			adapterErr = resp.Error
			rawCode = resp.Error.RawCode
			rawMsg = resp.Error.RawMessage
		}
		reqPayload = resp.Transport.MaskedRequest
		respPayload = resp.Transport.MaskedResponse
		httpStatus = int64(resp.Transport.HTTPStatus)
	}

	stdStatus, normErr := normalizeUpstreamError(l.ctx, l.svcCtx, in.ChannelCode, 2, rawCode, stdStatus, adapterErr)

	triggerType := int64(in.TriggerType)
	if triggerType <= 0 {
		triggerType = 1
	}
	logID := insertPayoutLogSafe(l.ctx, l.Logger, l.svcCtx, &model.TChannelPayoutLog{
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

	return &pb.QueryPayoutResp{
		ChannelLogId:    logID,
		ChannelOrderNo:  chOrderNo,
		StandardStatus:  string(stdStatus),
		SuccessAmount:   successAmt,
		FailedAmount:    failedAmt,
		RawCode:         rawCode,
		RawMessage:      rawMsg,
		BankReferenceNo: bankRefNo,
		ClaimUrl:        claimURL,
		ClaimToken:      claimToken,
		Unclaimed:       unclaimed,
		Cancelable:      cancelable,
		StdCode:         normErr.StdCode,
		ErrorCategory:   normErr.ErrorCategory,
		IsFinalFail:     normErr.IsFinalFail,
		AllowFailover:   normErr.AllowFailover,
		I18NKey:         normErr.I18nKey,
	}, nil
}
