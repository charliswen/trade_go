package logic

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"trade_go/app/channel/adapter"
	"trade_go/app/channel/model"
	"trade_go/app/channel/rpc/internal/svc"
	"trade_go/app/channel/rpc/pb"
	"trade_go/pkg/httpx"
	"trade_go/pkg/mask"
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
	targetCode := resolveTargetCode(in.AccountCode, in.ChannelCode)
	if targetCode == "" {
		return nil, status.Error(codes.InvalidArgument, "channel_code or account_code is required")
	}

	// 对回调请求头做敏感字段脱敏后再序列化落库
	headers := make(http.Header, len(in.Headers))
	sanitizedMap := make(map[string]any, len(in.Headers))
	for k, v := range in.Headers {
		headers.Set(k, v)
		sanitizedMap[k] = v
	}
	maskedHeaderBytes, _ := json.Marshal(mask.SanitizeMap(sanitizedMap))

	// 自动按自定义编码加载白名单、回调防猜测 Token 与验签密钥（回调场景不拦截已停用通道）
	res, parseErr := l.svcCtx.Dispatcher.ParseCallback(l.ctx, targetCode, adapter.CallbackRequest{
		BizType:       adapter.BizType(in.BizType),
		SourceIP:      in.SourceIp,
		CallbackToken: in.CallbackToken,
		Headers:       headers,
		RawBody:       in.RawBody,
	})
	if errors.Is(parseErr, adapter.ErrOrderNotFound) || errors.Is(parseErr, adapter.ErrAdapterNotFound) {
		return nil, status.Errorf(codes.NotFound, "channel %q unavailable: %v", targetCode, parseErr)
	}

	var (
		verifyStatus   int64 = int64(adapter.VerifyPassed) // 1: 验签与白名单通过
		orderNo        string
		channelOrderNo string
		stdStatus      string
		rawCode        string
		errMsg         string
		amountStr      string
		successAmtStr  string
		currency       string
		isConfirm      bool
		claimToken     string
		bankRefNo      string
		ackBody        = "SUCCESS"
		ackContentType = "text/plain; charset=utf-8"
	)
	if parseErr != nil {
		verifyStatus = int64(adapter.VerifySignFailed) // 默认 3: 验签或报文解析失败
		if res != nil && res.VerifyStatus != 0 {
			verifyStatus = int64(res.VerifyStatus)
		}
		errMsg = parseErr.Error()
	} else if res != nil {
		if res.VerifyStatus != 0 {
			verifyStatus = int64(res.VerifyStatus)
		}
		orderNo = res.OrderNo
		channelOrderNo = res.ChannelOrderNo
		if in.BizType == 3 {
			if res.RefundNo != "" {
				orderNo = res.RefundNo
			}
			if res.ChannelRefundNo != "" {
				channelOrderNo = res.ChannelRefundNo
			}
		}
		stdStatus = string(res.Status)
		rawCode = res.RawCode
		amountStr = res.Amount.String()
		successAmtStr = res.SuccessAmount.String()
		currency = res.Currency
		isConfirm = res.IsConfirm
		claimToken = res.ClaimToken
		bankRefNo = res.BankReferenceNo
		if res.AckBody != "" {
			ackBody = res.AckBody
		}
		if res.AckContentType != "" {
			ackContentType = res.AckContentType
		}
	}

	// 落库报文脱敏保护（防止回调体包含敏感字段直接明文入库）
	maskedBody := httpx.MaskJSONBytes(in.RawBody)
	if res != nil && res.MaskedRawPayload != "" {
		maskedBody = res.MaskedRawPayload
	}

	// 按业务类型分表落库（biz_type=2 写入代付日志表，其余写入代收日志表），保障回调可追溯
	var logID uint64
	if in.BizType == 2 {
		logID = insertPayoutLogSafe(l.ctx, l.Logger, l.svcCtx, &model.TChannelPayoutLog{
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
			ReqPayload:     sql.NullString{String: maskedBody, Valid: maskedBody != ""},
			RawCode:        rawCode,
			StdCode:        stdStatus,
			ErrorMsg:       errMsg,
		})
	} else {
		logID = insertPayinLogSafe(l.ctx, l.Logger, l.svcCtx, &model.TChannelPayinLog{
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
			ReqPayload:     sql.NullString{String: maskedBody, Valid: maskedBody != ""},
			RawCode:        rawCode,
			StdCode:        stdStatus,
			ErrorMsg:       errMsg,
		})
	}

	if parseErr != nil {
		if errors.Is(parseErr, adapter.ErrWebhookIPDenied) {
			return nil, status.Errorf(codes.PermissionDenied, "webhook source ip denied: %v", parseErr)
		}
		return nil, status.Errorf(codes.InvalidArgument, "parse callback failed: %v", parseErr)
	}

	return &pb.ParseCallbackResp{
		ChannelLogId:    logID,
		OrderNo:         orderNo,
		ChannelOrderNo:  channelOrderNo,
		StandardStatus:  stdStatus,
		Amount:          amountStr,
		SuccessAmount:   successAmtStr,
		Currency:        currency,
		AckBody:         ackBody,
		AckContentType:  ackContentType,
		VerifyStatus:    int32(verifyStatus),
		IsConfirm:       isConfirm,
		ClaimToken:      claimToken,
		BankReferenceNo: bankRefNo,
	}, nil
}
