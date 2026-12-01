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
	"github.com/charliswen/trade_go/pkg/money"
)

// CreatePayoutLogic 负责调用上游适配器发起代付出款，并记录 T1~T4 分段耗时与脱敏报文到 t_channel_payout_log。
type CreatePayoutLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCreatePayoutLogic 创建上游代付出款逻辑处理器。
func NewCreatePayoutLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreatePayoutLogic {
	return &CreatePayoutLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreatePayout 向指定上游渠道发起代付请求，并在网络异常或超时时严格返回 UNKNOWN，避免误触发余额退回。
func (l *CreatePayoutLogic) CreatePayout(in *pb.CreatePayoutReq) (*pb.CreatePayoutResp, error) {
	amt, err := money.Parse(in.Amount)
	if err != nil {
		return nil, status.Errorf(codes.InvalidArgument, "invalid amount: %v", err)
	}

	adp, ok := l.svcCtx.Adapters.Get(in.ChannelCode)
	if !ok {
		return nil, status.Errorf(codes.NotFound, "channel adapter %q not registered", in.ChannelCode)
	}

	// 记录分段耗时锚点：T1 接单时刻，T2 发起上游请求时刻
	t1 := time.Now().UTC()
	if in.T1UnixMs > 0 {
		t1 = time.UnixMilli(in.T1UnixMs).UTC()
	}
	t2 := time.Now().UTC()

	resp, callErr := adp.CreatePayout(l.ctx, adapter.AccountCredentials{
		ChannelCode: in.ChannelCode,
		AccountCode: in.AccountCode,
		CallbackURL: in.NotifyUrl,
	}, adapter.PayoutRequest{
		OrderNo:     in.OrderNo,
		MethodCode:  in.MethodCode,
		CountryCode: strings.ToUpper(in.CountryCode),
		Currency:    strings.ToUpper(in.Currency),
		MinorUnit:   in.MinorUnit,
		Amount:      amt,
		BankCode:    in.BankCode,
		AccountNo:   in.AccountNo,
		AccountName: in.AccountName,
		NotifyURL:   in.NotifyUrl,
	})

	t3 := time.Now().UTC()
	upstreamMs := t3.Sub(t2).Milliseconds()
	preMs := maxInt64(t2.Sub(t1).Milliseconds(), 0)

	stdStatus := adapter.StatusUnknown
	var (
		chOrderNo, rawCode, rawMsg, reqPayload, respPayload, errMsg string
		httpStatus                                                  int64
	)
	if callErr != nil {
		// 资金安全铁律：代付传输失败/超时绝不可触发自动解冻退回，必须保留 UNKNOWN 由查单任务核实终态
		errMsg = callErr.Error()
		stdStatus = adapter.StatusUnknown
	} else if resp != nil {
		chOrderNo = resp.ChannelOrderNo
		stdStatus = resp.Status
		rawCode = resp.RawCode
		rawMsg = resp.RawMessage
		reqPayload = resp.RawRequest
		respPayload = resp.RawResponse
		httpStatus = int64(resp.HTTPStatus)
	}

	t4 := time.Now().UTC()
	postMs := maxInt64(t4.Sub(t3).Milliseconds(), 0)
	totalMs := maxInt64(t4.Sub(t1).Milliseconds(), 0)
	var isTimeout int64
	if l.svcCtx.Config.LatencyTimeoutThresholdMs > 0 && upstreamMs >= l.svcCtx.Config.LatencyTimeoutThresholdMs {
		isTimeout = 1
	}

	logRec := &model.TChannelPayoutLog{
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
		StdCode:        string(stdStatus),
		ErrorMsg:       errMsg,
	}

	var logID uint64
	if res, insertErr := l.svcCtx.PayoutLogModel.Insert(l.ctx, logRec); insertErr == nil {
		if id, err := res.LastInsertId(); err == nil {
			logID = uint64(id)
		}
	} else {
		l.Errorf("insert t_channel_payout_log failed for order=%s: %v", in.OrderNo, insertErr)
	}

	return &pb.CreatePayoutResp{
		ChannelLogId:   logID,
		ChannelOrderNo: chOrderNo,
		StandardStatus: string(stdStatus),
		RawCode:        rawCode,
		RawMessage:     rawMsg,
		UpstreamMs:     upstreamMs,
	}, nil
}
