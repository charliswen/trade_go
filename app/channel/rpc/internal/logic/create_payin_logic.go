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

	adp, ok := l.svcCtx.Adapters.Get(in.ChannelCode)
	if !ok {
		return nil, status.Errorf(codes.NotFound, "channel adapter %q not registered", in.ChannelCode)
	}

	// T1: 网关接单时刻（由上游调用方透传）；T2: 发起上游 HTTP 请求前时刻
	t1 := time.Now().UTC()
	if in.T1UnixMs > 0 {
		t1 = time.UnixMilli(in.T1UnixMs).UTC()
	}
	t2 := time.Now().UTC()

	resp, callErr := adp.CreatePayin(l.ctx, adapter.AccountCredentials{
		ChannelCode: in.ChannelCode,
		AccountCode: in.AccountCode,
		CallbackURL: in.NotifyUrl,
		ReturnURL:   in.ReturnUrl,
	}, adapter.PayinRequest{
		OrderNo:     in.OrderNo,
		MethodCode:  in.MethodCode,
		CountryCode: strings.ToUpper(in.CountryCode),
		Currency:    strings.ToUpper(in.Currency),
		MinorUnit:   in.MinorUnit,
		Amount:      amt,
		ClientIP:    in.ClientIp,
		ReturnURL:   in.ReturnUrl,
		NotifyURL:   in.NotifyUrl,
	})

	// T3: 收到上游响应时刻；分别统计内部前置耗时 preMs 与上游网络耗时 upstreamMs
	t3 := time.Now().UTC()
	upstreamMs := t3.Sub(t2).Milliseconds()
	preMs := maxInt64(t2.Sub(t1).Milliseconds(), 0)

	stdStatus := adapter.StatusUnknown
	var (
		chOrderNo, payURL, rawCode, rawMsg, reqPayload, respPayload, errMsg string
		httpStatus                                                          int64
	)
	if callErr != nil {
		// 资金安全铁律：上游网络超时或传输错误一律映射为 UNKNOWN，严禁直接判为 FINAL_FAIL
		errMsg = callErr.Error()
		stdStatus = adapter.StatusUnknown
	} else if resp != nil {
		chOrderNo = resp.ChannelOrderNo
		stdStatus = resp.Status
		payURL = resp.PayURL
		rawCode = resp.RawCode
		rawMsg = resp.RawMessage
		reqPayload = resp.RawRequest
		respPayload = resp.RawResponse
		httpStatus = int64(resp.HTTPStatus)
	}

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
		StdCode:        string(stdStatus),
		ErrorMsg:       errMsg,
	}

	// 报文日志落库失败仅记录错误日志，不阻断主交易结果返回
	var logID uint64
	if res, insertErr := l.svcCtx.PayinLogModel.Insert(l.ctx, logRec); insertErr == nil {
		if id, err := res.LastInsertId(); err == nil {
			logID = uint64(id)
		}
	} else {
		l.Errorf("insert t_channel_payin_log failed for order=%s: %v", in.OrderNo, insertErr)
	}

	return &pb.CreatePayinResp{
		ChannelLogId:   logID,
		ChannelOrderNo: chOrderNo,
		StandardStatus: string(stdStatus),
		PayUrl:         payURL,
		RawCode:        rawCode,
		RawMessage:     rawMsg,
		UpstreamMs:     upstreamMs,
	}, nil
}

// maxInt64 返回两个 int64 中的较大值，用于防止时钟误差产生负耗时。
func maxInt64(a, b int64) int64 {
	if a > b {
		return a
	}
	return b
}
