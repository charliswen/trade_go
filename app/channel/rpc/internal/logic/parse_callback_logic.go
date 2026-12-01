package logic

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/charliswen/trade_go/app/channel/adapter"
	"github.com/charliswen/trade_go/app/channel/model"
	"github.com/charliswen/trade_go/app/channel/rpc/internal/svc"
	"github.com/charliswen/trade_go/app/channel/rpc/pb"
	"github.com/charliswen/trade_go/pkg/mask"
)

// ParseCallbackLogic 负责上游 Webhook 回调的验签、标准化解析及脱敏审计日志落库。
type ParseCallbackLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewParseCallbackLogic 创建上游回调解析逻辑处理器。
func NewParseCallbackLogic(ctx context.Context, svcCtx *svc.ServiceContext) *ParseCallbackLogic {
	return &ParseCallbackLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// ParseCallback 调用对应渠道适配器解析回调内容，无论验签成功或失败均先写入脱敏后的通道回调日志。
func (l *ParseCallbackLogic) ParseCallback(in *pb.ParseCallbackReq) (*pb.ParseCallbackResp, error) {
	adp, ok := l.svcCtx.Adapters.Get(in.ChannelCode)
	if !ok {
		return nil, status.Errorf(codes.NotFound, "channel adapter %q not registered", in.ChannelCode)
	}

	// 对回调请求头做敏感字段脱敏后再序列化落库
	headers := make(http.Header, len(in.Headers))
	sanitizedMap := make(map[string]any, len(in.Headers))
	for k, v := range in.Headers {
		headers.Set(k, v)
		sanitizedMap[k] = v
	}
	maskedHeaderBytes, _ := json.Marshal(mask.SanitizeMap(sanitizedMap))

	res, parseErr := adp.ParseCallback(l.ctx, adapter.AccountCredentials{
		ChannelCode: in.ChannelCode,
		AccountCode: in.AccountCode,
	}, headers, in.RawBody)

	var (
		verifyStatus   int64 = 1 // 1: 验签与白名单通过
		orderNo        string
		channelOrderNo string
		stdStatus      string
		rawCode        string
		errMsg         string
		amountStr      string
		successAmtStr  string
		currency       string
		ackBody        = "SUCCESS"
		ackContentType = "text/plain; charset=utf-8"
	)
	if parseErr != nil {
		verifyStatus = 3 // 3: 验签或报文解析失败
		errMsg = parseErr.Error()
	} else if res != nil {
		orderNo = res.OrderNo
		channelOrderNo = res.ChannelOrderNo
		stdStatus = string(res.Status)
		rawCode = res.RawCode
		amountStr = res.Amount.String()
		successAmtStr = res.SuccessAmount.String()
		currency = res.Currency
		if res.AckBody != "" {
			ackBody = res.AckBody
		}
		if res.AckContentType != "" {
			ackContentType = res.AckContentType
		}
	}

	// 按业务类型分表落库（biz_type=2 写入代付日志表，其余写入代收日志表），保障回调可追溯
	var logID uint64
	if in.BizType == 2 {
		if r, err := l.svcCtx.PayoutLogModel.Insert(l.ctx, &model.TChannelPayoutLog{
			TraceId:        in.TraceId,
			OrderNo:        orderNo,
			ChannelOrderNo: channelOrderNo,
			ChannelCode:    in.ChannelCode,
			AccountCode:    in.AccountCode,
			Currency:       currency,
			Action:         "WEBHOOK",
			TriggerType:    2, // 2: 上游异步回调触发
			SourceIp:       in.SourceIp,
			VerifyStatus:   verifyStatus,
			ReqHeaders:     sql.NullString{String: string(maskedHeaderBytes), Valid: true},
			ReqPayload:     sql.NullString{String: string(in.RawBody), Valid: len(in.RawBody) > 0},
			RawCode:        rawCode,
			StdCode:        stdStatus,
			ErrorMsg:       errMsg,
		}); err == nil {
			if id, err := r.LastInsertId(); err == nil {
				logID = uint64(id)
			}
		}
	} else {
		if r, err := l.svcCtx.PayinLogModel.Insert(l.ctx, &model.TChannelPayinLog{
			TraceId:        in.TraceId,
			OrderNo:        orderNo,
			ChannelOrderNo: channelOrderNo,
			ChannelCode:    in.ChannelCode,
			AccountCode:    in.AccountCode,
			Currency:       currency,
			Action:         "WEBHOOK",
			TriggerType:    2, // 2: 上游异步回调触发
			SourceIp:       in.SourceIp,
			VerifyStatus:   verifyStatus,
			ReqHeaders:     sql.NullString{String: string(maskedHeaderBytes), Valid: true},
			ReqPayload:     sql.NullString{String: string(in.RawBody), Valid: len(in.RawBody) > 0},
			RawCode:        rawCode,
			StdCode:        stdStatus,
			ErrorMsg:       errMsg,
		}); err == nil {
			if id, err := r.LastInsertId(); err == nil {
				logID = uint64(id)
			}
		}
	}

	if parseErr != nil {
		return nil, status.Errorf(codes.InvalidArgument, "parse callback failed: %v", parseErr)
	}

	return &pb.ParseCallbackResp{
		ChannelLogId:   logID,
		OrderNo:        orderNo,
		ChannelOrderNo: channelOrderNo,
		StandardStatus: stdStatus,
		Amount:         amountStr,
		SuccessAmount:  successAmtStr,
		Currency:       currency,
		AckBody:        ackBody,
		AckContentType: ackContentType,
		VerifyStatus:   int32(verifyStatus),
	}, nil
}
