// Package handler 实现公网 Webhook 边缘服务的路由分发，将上游渠道异步通知与 IM 机器人事件安全转发至内网 RPC。
package handler

import (
	"io"
	"net/http"
	"strings"

	"github.com/zeromicro/go-zero/core/logx"
	"github.com/zeromicro/go-zero/rest"
	"github.com/zeromicro/go-zero/rest/pathvar"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	chpb "trade_go/app/channel/rpc/pb"
	impb "trade_go/app/im/rpc/pb"
	payinpb "trade_go/app/payin/rpc/pb"
	payoutpb "trade_go/app/payout/rpc/pb"
	"trade_go/app/webhook/internal/svc"
	"trade_go/pkg/errx"
	"trade_go/pkg/payutil"
	"trade_go/pkg/trace"
)

// RegisterHandlers 注册上游 PSP 异步回调与 Telegram/Lark/Slack 机器人回调路由。
// 边缘层只做报文转发与回执响应，所有验签、状态机流转和账务变更均委托内网领域 RPC 执行。
func RegisterHandlers(server *rest.Server, svcCtx *svc.ServiceContext) {
	server.AddRoutes([]rest.Route{
		{Method: http.MethodGet, Path: "/livez", Handler: svcCtx.HealthProbe.LivezHandler},
		{Method: http.MethodGet, Path: "/readyz", Handler: svcCtx.HealthProbe.ReadyzHandler},

		// 上游支付渠道统一匿名回调主入口：/webhook/:token（不暴露通道/适配器标识，凭防猜测 Token 自动反查通道与业务方向）
		{Method: http.MethodPost, Path: "/webhook/:token", Handler: trace.Middleware(channelWebhookHandler(svcCtx))},

		// 兼容旧版显式路径回调入口：/webhook/channel/:biz/:channel/:token
		{Method: http.MethodPost, Path: "/webhook/channel/:biz/:channel/:token", Handler: trace.Middleware(channelWebhookHandler(svcCtx))},

		// Telegram / Lark / Slack 机器人入站事件回调：/webhook/im/:platform/:bot_code
		{Method: http.MethodPost, Path: "/webhook/im/:platform/:bot_code", Handler: trace.Middleware(imWebhookHandler(svcCtx))},
	})
}

// channelWebhookHandler 接收上游 PSP 回调（同时支持 /webhook/:token 统一入口与旧版 /webhook/channel/:biz/:channel/:token）：
// 先交由 channel-rpc 按 Token 或编码验签并标准化，再按识别出的业务类型自动分发给 payin-rpc 或 payout-rpc，
// 最终按上游渠道要求的 Content-Type 与回执报文返回 HTTP 200。
func channelWebhookHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		vars := pathvar.Vars(r)
		bizStr := strings.ToLower(strings.TrimSpace(vars["biz"]))
		channelCode := strings.TrimSpace(vars["channel"])
		callbackToken := strings.TrimSpace(vars["token"])
		if callbackToken == "" {
			errx.WriteError(w, r, errx.BadRequest("missing callback token"))
			return
		}
		if bizStr != "" && channelCode == "" {
			errx.WriteError(w, r, errx.BadRequest("missing channel code"))
			return
		}
		// 统一入口 /webhook/:token 时 bizType=0，由 channel-rpc 按通道适配器与报文自动识别业务方向
		var bizType int32
		switch bizStr {
		case "payin":
			bizType = 1
		case "payout":
			bizType = 2
		case "refund":
			bizType = 3
		case "":
			bizType = 0
		default:
			bizType = 1
		}

		// 限制单次回调请求体最大 2MB，防止恶意大包攻击
		body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
		if err != nil {
			errx.WriteError(w, r, errx.BadRequest("failed to read callback body"))
			return
		}
		hdrs := make(map[string]string, len(r.Header))
		for k, vals := range r.Header {
			hdrs[k] = strings.Join(vals, ",")
		}
		traceID := trace.FromContext(r.Context())
		// 提取抗伪造的真实上游回调来源 IP（穿透 Nginx / Cloudflare 代理链）
		sourceIP := payutil.ExtractTrustedClientIP(r)

		// 第一步：由 channel-rpc 统一校验回调 Token、IP 白名单、验签、脱敏落库并解析出标准状态
		parsed, err := svcCtx.ChannelRpc.ParseCallback(r.Context(), &chpb.ParseCallbackReq{
			TraceId:       traceID,
			BizType:       bizType,
			ChannelCode:   channelCode,
			SourceIp:      sourceIP,
			CallbackToken: callbackToken,
			Headers:       hdrs,
			RawBody:       body,
		})
		if err != nil {
			switch status.Code(err) {
			case codes.PermissionDenied:
				errx.WriteError(w, r, errx.Forbidden("upstream webhook ip or token denied"))
			case codes.NotFound:
				errx.WriteError(w, r, errx.NotFound("channel not found"))
			case codes.InvalidArgument:
				errx.WriteError(w, r, errx.BadRequest("invalid upstream callback"))
			default:
				errx.WriteError(w, r, errx.Internal("parse upstream callback failed", err))
			}
			return
		}

		// 第二步：按显式或自动识别的业务类型通知对应交易域推进订单状态机与后续清结算；
		// 严禁吞掉下游处理错误：失败时必须返回 HTTP 5xx，促使上游 PSP 按退避策略重推回调，防止丢单。
		effectiveBiz := bizType
		if effectiveBiz == 0 {
			effectiveBiz = parsed.BizType
		}
		switch effectiveBiz {
		case 2: // 代付回调
			_, err = svcCtx.PayoutRpc.HandleChannelCallback(r.Context(), &payoutpb.HandleChannelCallbackReq{
				TraceId:         traceID,
				OrderNo:         parsed.OrderNo,
				ChannelOrderNo:  parsed.ChannelOrderNo,
				StandardStatus:  parsed.StandardStatus,
				SuccessAmount:   parsed.SuccessAmount,
				ChannelLogId:    parsed.ChannelLogId,
				StdErrorCode:    parsed.StdCode,
				RawErrorCode:    parsed.RawCode,
				FailReason:      parsed.FailReason,
				ClaimToken:      parsed.ClaimToken,
				ClaimUrl:        parsed.ClaimUrl,
				Unclaimed:       parsed.Unclaimed,
				BankReferenceNo: parsed.BankReferenceNo,
				IsConfirm:       parsed.IsConfirm,
				Currency:        parsed.Currency,
			})
		case 3: // 退款回调
			_, err = svcCtx.PayinRpc.HandleRefundCallback(r.Context(), &payinpb.HandleRefundCallbackReq{
				TraceId:         traceID,
				RefundNo:        parsed.OrderNo,
				ChannelRefundNo: parsed.ChannelOrderNo,
				StandardStatus:  parsed.StandardStatus,
				ChannelLogId:    parsed.ChannelLogId,
				FailReason:      parsed.FailReason,
			})
		case 4: // 拒付/争议回调（严禁误落入代收回调分支，待拒付处理 RPC 接入后对接）
			logx.WithContext(r.Context()).Infof("webhook received dispute callback (pending dispute handler): channel=%s order_no=%s ch_order_no=%s status=%s log_id=%d",
				parsed.ChannelCode, parsed.OrderNo, parsed.ChannelOrderNo, parsed.StandardStatus, parsed.ChannelLogId)
		default: // 代收回调
			_, err = svcCtx.PayinRpc.HandleChannelCallback(r.Context(), &payinpb.HandleChannelCallbackReq{
				TraceId:        traceID,
				OrderNo:        parsed.OrderNo,
				ChannelOrderNo: parsed.ChannelOrderNo,
				StandardStatus: parsed.StandardStatus,
				PaidAmount:     parsed.Amount,
				ChannelLogId:   parsed.ChannelLogId,
				StdErrorCode:   parsed.StdCode,
				RawErrorCode:   parsed.RawCode,
				FailReason:     parsed.FailReason,
			})
		}
		if err != nil {
			errx.WriteError(w, r, errx.Internal("downstream callback processing failed, retry required", err))
			return
		}

		if parsed.AckContentType != "" {
			w.Header().Set("Content-Type", parsed.AckContentType)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(parsed.AckBody))
	}
}

// imWebhookHandler 接收 Telegram / Lark / Slack / Custom 机器人群指令与交互按钮回调，透传全部签名头交由 im-rpc 强制验签并解析执行。
func imWebhookHandler(svcCtx *svc.ServiceContext) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		vars := pathvar.Vars(r)
		botCode := strings.TrimSpace(vars["bot_code"])
		if botCode == "" {
			errx.WriteError(w, r, errx.BadRequest("missing bot_code"))
			return
		}
		var platform int32
		switch strings.ToLower(strings.TrimSpace(vars["platform"])) {
		case "telegram", "tg":
			platform = 1
		case "lark", "feishu":
			platform = 2
		case "slack":
			platform = 3
		case "custom", "webhook":
			platform = 4
		default:
			errx.WriteError(w, r, errx.BadRequest("unsupported im platform"))
			return
		}
		body, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
		if err != nil || len(body) == 0 {
			errx.WriteError(w, r, errx.BadRequest("failed to read im webhook body"))
			return
		}
		hdrs := make(map[string]string, len(r.Header))
		for k, vals := range r.Header {
			hdrs[k] = strings.Join(vals, ",")
		}

		_, err = svcCtx.ImRpc.HandleInboundEvent(r.Context(), &impb.HandleInboundEventReq{
			TraceId:    trace.FromContext(r.Context()),
			ImPlatform: platform,
			BotCode:    botCode,
			RawPayload: body,
			Headers:    hdrs,
		})
		if err != nil {
			switch status.Code(err) {
			case codes.PermissionDenied:
				errx.WriteError(w, r, errx.Forbidden("im webhook signature verification failed"))
			case codes.InvalidArgument:
				errx.WriteError(w, r, errx.BadRequest("invalid im webhook payload"))
			case codes.NotFound:
				errx.WriteError(w, r, errx.NotFound("im bot not found"))
			default:
				errx.WriteError(w, r, errx.Internal("handle im event failed", err))
			}
			return
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}
}
