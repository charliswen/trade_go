package logic

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http"
	"strings"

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

// ParseCallback 调用对应渠道适配器解析回调内容，支持显式编码或仅凭 /webhook/{token} 防猜测 Token 反查通道，
// 无论验签成功或失败均先写入脱敏后的通道回调日志。
func (l *ParseCallbackLogic) ParseCallback(in *pb.ParseCallbackReq) (*pb.ParseCallbackResp, error) {
	targetCode := resolveTargetCode(in.AccountCode, in.ChannelCode)
	callbackToken := strings.TrimSpace(in.CallbackToken)
	if targetCode == "" && callbackToken == "" {
		return nil, status.Error(codes.InvalidArgument, "channel_code, account_code, or callback_token is required")
	}

	// 对回调请求头做敏感字段脱敏后再序列化落库
	headers := make(http.Header, len(in.Headers))
	sanitizedMap := make(map[string]any, len(in.Headers))
	for k, v := range in.Headers {
		headers.Set(k, v)
		sanitizedMap[k] = v
	}
	maskedHeaderBytes, _ := json.Marshal(mask.SanitizeMap(sanitizedMap))

	// 自动按自定义编码或 callback_token 加载白名单、回调防猜测 Token 与验签密钥（回调场景不拦截已停用通道）
	res, parseErr := l.svcCtx.Dispatcher.ParseCallback(l.ctx, targetCode, adapter.CallbackRequest{
		BizType:       adapter.BizType(in.BizType),
		SourceIP:      in.SourceIp,
		CallbackToken: callbackToken,
		Headers:       headers,
		RawBody:       in.RawBody,
	})
	if errors.Is(parseErr, adapter.ErrOrderNotFound) || errors.Is(parseErr, adapter.ErrAdapterNotFound) {
		return nil, status.Errorf(codes.NotFound, "channel %q unavailable: %v", targetCode, parseErr)
	}

	resolvedChannelCode := strings.TrimSpace(in.ChannelCode)
	resolvedAccountCode := strings.TrimSpace(in.AccountCode)
	if res != nil {
		if resolvedChannelCode == "" {
			resolvedChannelCode = res.ChannelCode
		}
		if resolvedAccountCode == "" {
			resolvedAccountCode = res.AccountCode
		}
	}

	resolvedBiz := in.BizType
	if resolvedBiz <= 0 && res != nil && res.BizType > 0 {
		resolvedBiz = int32(res.BizType)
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
		// 统一 /webhook/{token} 场景若适配器未返回 BizType，按平台单号前缀兜底推断（PO->代付; RF->退款; 其余->代收）
		if resolvedBiz <= 0 {
			switch {
			case strings.HasPrefix(strings.ToUpper(orderNo), "PO"):
				resolvedBiz = int32(adapter.BizPayout)
			case res.RefundNo != "" || strings.HasPrefix(strings.ToUpper(orderNo), "RF"):
				resolvedBiz = int32(adapter.BizRefund)
			default:
				resolvedBiz = int32(adapter.BizPayin)
			}
		}
		if resolvedBiz == int32(adapter.BizRefund) {
			if res.RefundNo != "" {
				orderNo = res.RefundNo
			}
			if res.ChannelRefundNo != "" {
				channelOrderNo = res.ChannelRefundNo
			}
		}
		stdStatus = string(res.Status)
		rawCode = res.RawCode
		if res.RawMessage != "" {
			errMsg = res.RawMessage
		}
		amountStr = res.Amount.String()
		if res.ActualAmount.IsPositive() {
			amountStr = res.ActualAmount.String()
		}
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

	// 对回调携带的上游错误码执行标准化映射，确保下游 payin/payout 获取准确的 std_code 与 is_final_fail
	normStatus, normErr := normalizeUpstreamError(l.ctx, l.svcCtx, resolvedChannelCode, int64(resolvedBiz), rawCode, adapter.StandardStatus(stdStatus), nil)
	if parseErr == nil && res != nil && res.Status != "" {
		stdStatus = string(normStatus)
	}

	// 落库报文脱敏保护（防止回调体包含敏感字段或明文 PAN 直接入库）
	maskedBody := httpx.MaskJSONBytes(in.RawBody)
	if res != nil && res.MaskedRawPayload != "" {
		maskedBody = res.MaskedRawPayload
	}

	// 按识别后的业务类型分表落库（biz_type=2 写入代付日志表，其余写入代收日志表），保障回调可追溯
	var logID uint64
	if resolvedBiz == int32(adapter.BizPayout) {
		logID = insertPayoutLogSafe(l.ctx, l.Logger, l.svcCtx, &model.TChannelPayoutLog{
			TraceId:        in.TraceId,
			OrderNo:        orderNo,
			ChannelOrderNo: channelOrderNo,
			ChannelCode:    resolvedChannelCode,
			AccountCode:    resolvedAccountCode,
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
			ChannelCode:    resolvedChannelCode,
			AccountCode:    resolvedAccountCode,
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
		if res != nil && res.AckHTTPStatus == http.StatusForbidden {
			return nil, status.Errorf(codes.PermissionDenied, "webhook token rejected: %v", parseErr)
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
		BizType:         resolvedBiz,
		ChannelCode:     resolvedChannelCode,
		AccountCode:     resolvedAccountCode,
		RawCode:         rawCode,
		StdCode:         normErr.StdCode,
		FailReason:      errMsg,
		ErrorCategory:   normErr.ErrorCategory,
		IsFinalFail:     normErr.IsFinalFail,
	}, nil
}
