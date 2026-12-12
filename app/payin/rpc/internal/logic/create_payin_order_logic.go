package logic

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	chpb "trade_go/app/channel/rpc/pb"
	merchantpb "trade_go/app/merchant/rpc/pb"
	"trade_go/app/payin/fee"
	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
	"trade_go/app/payin/statemachine"
	riskpb "trade_go/app/risk/rpc/pb"
	"trade_go/pkg/crypto"
	"trade_go/pkg/httpx"
	"trade_go/pkg/idgen"
	"trade_go/pkg/mask"
	"trade_go/pkg/money"
	"trade_go/pkg/outbox"
	"trade_go/pkg/userprofile"
)

// CreatePayinOrderLogic 编排完整代收建单流程：
// 参数与幂等校验 -> 商户准入与产品限额校验 -> 回调地址兜底 -> 智能选路 -> 费率与通道成本预估 ->
// 落库初始化单 -> 级联故障转移调上游下单 -> 推进状态（若同步成功则自动入账与触发商户通知）。
type CreatePayinOrderLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCreatePayinOrderLogic 创建代收建单处理器。
func NewCreatePayinOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreatePayinOrderLogic {
	return &CreatePayinOrderLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreatePayinOrder 执行强幂等代收建单并路由派发上游渠道。
func (l *CreatePayinOrderLogic) CreatePayinOrder(in *pb.CreatePayinOrderReq) (*pb.CreatePayinOrderResp, error) {
	merchantOrderNo := strings.TrimSpace(in.MerchantOrderNo)
	methodCode := strings.ToUpper(strings.TrimSpace(in.MethodCode))
	countryCode := strings.ToUpper(strings.TrimSpace(in.CountryCode))
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))

	if in.MerchantId == 0 && strings.TrimSpace(in.MerchantNo) == "" {
		return nil, status.Error(codes.InvalidArgument, "merchant_id or merchant_no is required")
	}
	if merchantOrderNo == "" || methodCode == "" || currency == "" {
		return nil, status.Error(codes.InvalidArgument, "merchant_order_no, method_code and currency are required")
	}
	memberID := strings.TrimSpace(in.MemberId)
	if memberID == "" {
		recordCreateFail(l.ctx, l.svcCtx, &model.TPayinCreateFail{
			MerchantId:      int64(in.MerchantId),
			MerchantNo:      strings.TrimSpace(in.MerchantNo),
			MerchantOrderNo: merchantOrderNo,
			MethodCode:      methodCode,
			Currency:        currency,
			Amount:          decimal.Zero,
			HasValidAmount:  0,
			FailStage:       int64(statemachine.FailStageParamValidate),
			StdErrorCode:    "MISSING_MEMBER_ID",
			FailReason:      "member_id is required for payin",
		})
		return nil, status.Error(codes.InvalidArgument, "member_id is required")
	}
	if len(memberID) > 128 {
		return nil, status.Error(codes.InvalidArgument, "member_id length exceeds 128")
	}
	amt, err := money.Parse(in.Amount)
	if err != nil || !amt.IsPositive() {
		recordCreateFail(l.ctx, l.svcCtx, &model.TPayinCreateFail{
			MerchantId:      int64(in.MerchantId),
			MerchantNo:      strings.TrimSpace(in.MerchantNo),
			MerchantOrderNo: merchantOrderNo,
			MethodCode:      methodCode,
			Currency:        currency,
			Amount:          decimal.Zero,
			HasValidAmount:  0,
			FailStage:       int64(statemachine.FailStageParamValidate),
			StdErrorCode:    "INVALID_AMOUNT",
			FailReason:      "amount must be a positive decimal",
		})
		return nil, status.Error(codes.InvalidArgument, "amount must be a positive decimal")
	}
	amt = money.RoundAmount(amt)

	// 1. 商户准入校验（同步获取 merchant_id、merchant_no、business_type、group_ids、agent_chain、mcc、billing_descriptor）
	merchantID := in.MerchantId
	merchantNo := strings.TrimSpace(in.MerchantNo)
	businessType := ""
	mcc := ""
	billingDescriptor := ""
	groupIDs := in.GroupIds
	agentChain := in.AgentChain
	if l.svcCtx.MerchantRpc != nil {
		access, err := l.svcCtx.MerchantRpc.VerifyMerchantAccess(l.ctx, &merchantpb.VerifyMerchantAccessReq{
			MerchantId: merchantID,
			MerchantNo: merchantNo,
			AppId:      in.AppId,
			BizType:    1, // 1: 代收
			Currency:   currency,
		})
		if err != nil {
			return nil, status.Errorf(codes.Unavailable, "verify merchant access failed: %v", err)
		}
		if !access.Allowed {
			recordCreateFail(l.ctx, l.svcCtx, &model.TPayinCreateFail{
				MerchantId:      int64(merchantID),
				MerchantNo:      merchantNo,
				MerchantOrderNo: merchantOrderNo,
				MethodCode:      methodCode,
				Currency:        currency,
				Amount:          amt,
				HasValidAmount:  1,
				FailStage:       int64(statemachine.FailStageMerchantCheck),
				StdErrorCode:    "MERCHANT_ACCESS_DENIED",
				FailReason:      firstNonEmpty(access.DenyReason, "merchant payin access denied"),
			})
			return nil, status.Errorf(codes.PermissionDenied, "merchant payin access denied: %s", access.DenyReason)
		}
		if access.Merchant != nil {
			merchantID = access.Merchant.Id
			merchantNo = access.Merchant.MerchantNo
			businessType = access.Merchant.BusinessType
		}
		// 以 merchant_rpc 权威返回覆盖分组与代理链，防止网关短期缓存残留已移出的旧分组
		groupIDs = access.GroupIds
		agentChain = access.AgentChain
		mcc = strings.TrimSpace(access.Mcc)
		billingDescriptor = strings.TrimSpace(access.BillingDescriptor)
	}
	if merchantID == 0 {
		return nil, status.Error(codes.InvalidArgument, "unable to resolve merchant_id")
	}

	// 2. 商户单号唯一幂等检查：相同 (merchant_id, merchant_order_no) 已存在时核对关键要素后幂等返回
	existing, err := l.svcCtx.OrderModel.FindOneByMerchantIdMerchantOrderNo(l.ctx, int64(merchantID), merchantOrderNo)
	if err == nil && existing != nil {
		if !existing.Amount.Equal(amt) || !strings.EqualFold(existing.Currency, currency) || !strings.EqualFold(existing.MethodCode, methodCode) {
			return nil, status.Error(codes.AlreadyExists, "merchant_order_no already exists with different amount/currency/method")
		}
		pbOrder := orderToPB(existing)
		if pNo, pErr := l.svcCtx.OrderModel.FindPlatformUserNoByOrderNo(l.ctx, existing.OrderNo); pErr == nil {
			pbOrder.PlatformUserNo = pNo
		}
		return &pb.CreatePayinOrderResp{Order: pbOrder}, nil
	}
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "check existing payin order: %v", err)
	}

	// 3. 商户代收产品开通与单笔限额校验（若该商户配置了 t_payin_merchant_product，则强制按开通列表与限额校验）
	if err := l.validateMerchantProduct(merchantID, in.AppId, methodCode, countryCode, currency, amt); err != nil {
		recordCreateFail(l.ctx, l.svcCtx, &model.TPayinCreateFail{
			MerchantId:      int64(merchantID),
			MerchantNo:      merchantNo,
			MerchantOrderNo: merchantOrderNo,
			MethodCode:      methodCode,
			Currency:        currency,
			Amount:          amt,
			HasValidAmount:  1,
			FailStage:       int64(statemachine.FailStageMerchantCheck),
			StdErrorCode:    "MERCHANT_PRODUCT_DENIED",
			FailReason:      err.Error(),
		})
		return nil, err
	}

	// 4. 商户默认回调地址兜底（优先订单显式传入，其次查 t_payin_merchant_webhook）
	notifyURL := strings.TrimSpace(in.NotifyUrl)
	returnURL := strings.TrimSpace(in.ReturnUrl)
	if notifyURL == "" || returnURL == "" {
		if wh := l.findMerchantWebhook(merchantID, in.AppId); wh != nil && wh.Status == 1 {
			if notifyURL == "" {
				notifyURL = wh.NotifyUrl
			}
			if returnURL == "" {
				returnURL = wh.ReturnUrl
			}
		}
	}
	if notifyURL != "" {
		if urlErr := httpx.ValidateOutboundURL(notifyURL, httpx.OutboundURLOptionsForMode(l.svcCtx.Config.Mode, true)); urlErr != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid notify_url: %v", urlErr)
		}
	}

	// 4.2 终端用户编号转换与资料合规校验/补全（商户 member_id -> 平台统一编号 platform_user_no）
	platformUserNo, resolvedProfile, err := l.resolvePayinEndUser(merchantID, memberID, countryCode, in)
	if err != nil {
		return nil, err
	}

	// 4.5 事前风控评估（统一枚举 1:放行 2:强3DS 3:人工复核 4:拦截；支持超时降级策略）
	// PCI SSC [P0-4B]：与卡号末 4 位同库流转的卡 BIN 强制截断为最多前 6 位
	cardBin := mask.TruncateCardBIN(in.CardBin)
	orderNo := l.svcCtx.IDGen.Next(idgen.PrefixPayin)
	var (
		riskScore    int64
		riskDecision int64
		force3DS     bool
		exempt3DS    bool
	)
	if l.svcCtx.RiskRpc != nil {
		riskTimeout := time.Duration(l.svcCtx.Config.RiskTimeoutMs) * time.Millisecond
		if riskTimeout <= 0 {
			riskTimeout = 1500 * time.Millisecond
		}
		rCtx, rCancel := context.WithTimeout(l.ctx, riskTimeout)
		rResp, rErr := l.svcCtx.RiskRpc.EvaluateTransaction(rCtx, &riskpb.EvaluateTransactionReq{
			TraceId:         strings.TrimSpace(in.TraceId),
			BizType:         1, // 1: 代收
			OrderNo:         orderNo,
			MerchantId:      merchantID,
			AppId:           in.AppId,
			MerchantOrderNo: merchantOrderNo,
			GroupIds:        groupIDs,
			MethodCode:      methodCode,
			CountryCode:     countryCode,
			Currency:        currency,
			Amount:          amt.String(),
			ClientIp:        strings.TrimSpace(in.ClientIp),
			DeviceId:        strings.TrimSpace(in.DeviceId),
			MemberId:        strings.TrimSpace(in.MemberId),
			CardBin:         cardBin,
			CardFingerprint: strings.TrimSpace(in.CardFingerprint),
			EmailHash:       hashOptionalPII(in.PayerEmail),
			PhoneHash:       hashOptionalPII(in.PayerPhone),
			OrderFrom:       in.OrderFrom,
		})
		rCancel()
		if rErr != nil {
			if strings.EqualFold(strings.TrimSpace(l.svcCtx.Config.RiskDegradeMode), "fail_closed") {
				recordCreateFail(l.ctx, l.svcCtx, &model.TPayinCreateFail{
					MerchantId:      int64(merchantID),
					MerchantNo:      merchantNo,
					MerchantOrderNo: merchantOrderNo,
					OrderNo:         orderNo,
					MethodCode:      methodCode,
					Currency:        currency,
					Amount:          amt,
					HasValidAmount:  1,
					FailStage:       int64(statemachine.FailStageRiskReject),
					StdErrorCode:    "RISK_SERVICE_UNAVAILABLE",
					FailReason:      rErr.Error(),
				})
				return nil, status.Errorf(codes.Unavailable, "risk evaluation unavailable (fail_closed): %v", rErr)
			}
			// fail_open 降级放行，risk_decision 保持 0 并打印告警日志
			l.Errorf("payin risk evaluation failed (degraded fail_open) order_no=%s err=%v", orderNo, rErr)
		} else if rResp != nil {
			riskScore = int64(rResp.FinalScore)
			riskDecision = int64(rResp.Decision)
			if !rResp.ShadowOnly {
				switch rResp.Decision {
				case 4: // 4: REJECT 拦截
					stdErr := firstNonEmpty(rResp.StdErrorCode, "RISK_REJECTED")
					reason := firstNonEmpty(rResp.RejectReason, "payin rejected by risk engine")
					recordCreateFail(l.ctx, l.svcCtx, &model.TPayinCreateFail{
						MerchantId:      int64(merchantID),
						MerchantNo:      merchantNo,
						MerchantOrderNo: merchantOrderNo,
						OrderNo:         orderNo,
						MethodCode:      methodCode,
						Currency:        currency,
						Amount:          amt,
						HasValidAmount:  1,
						FailStage:       int64(statemachine.FailStageRiskReject),
						StdErrorCode:    stdErr,
						FailReason:      reason,
					})
					writePayinOutbox(l.ctx, l.svcCtx, outbox.TopicPayinRiskRejected, orderNo, map[string]any{
						"order_no":          orderNo,
						"merchant_id":       merchantID,
						"merchant_no":       merchantNo,
						"merchant_order_no": merchantOrderNo,
						"method_code":       methodCode,
						"country_code":      countryCode,
						"currency":          currency,
						"amount":            amt.String(),
						"risk_score":        rResp.FinalScore,
						"risk_eval_no":      rResp.EvalNo,
						"std_error_code":    stdErr,
						"reject_reason":     reason,
						"trace_id":          strings.TrimSpace(in.TraceId),
						"occurred_at":       time.Now().UTC().Format(time.RFC3339Nano),
					})
					return nil, status.Errorf(codes.PermissionDenied, "payin risk rejected (%s): %s", stdErr, reason)
				case 2: // 2: CHALLENGE_3DS 强 3DS
					force3DS = true
				}
				if rResp.ScaAction == 1 {
					force3DS = true
				} else if rResp.ScaAction == 2 && !force3DS {
					exempt3DS = true
				}
			}
		}
	}

	// 5. 智能选路：从 channel-rpc 获取按策略、限额、熔断、水位排序后的可用候选通道列表
	routeResp, err := l.svcCtx.ChannelRpc.SelectRoute(l.ctx, &chpb.SelectRouteReq{
		TraceId:      strings.TrimSpace(in.TraceId),
		BizType:      1, // 1: 代收
		MerchantId:   merchantID,
		AppId:        in.AppId,
		BusinessType: businessType,
		MethodCode:   methodCode,
		CountryCode:  countryCode,
		Currency:     currency,
		Amount:       amt.String(),
		CardBin:      cardBin,
		Mcc:          mcc,
		GroupIds:     groupIDs,
		AgentChain:   agentChain,
	})
	if err != nil || routeResp == nil || len(routeResp.Candidates) == 0 {
		reason := "no available payin channel candidate"
		if err != nil {
			reason = err.Error()
		}
		recordCreateFail(l.ctx, l.svcCtx, &model.TPayinCreateFail{
			MerchantId:      int64(merchantID),
			MerchantNo:      merchantNo,
			MerchantOrderNo: merchantOrderNo,
			MethodCode:      methodCode,
			Currency:        currency,
			Amount:          amt,
			HasValidAmount:  1,
			FailStage:       int64(statemachine.FailStageRouteSelect),
			StdErrorCode:    "NO_AVAILABLE_CHANNEL",
			FailReason:      reason,
		})
		return nil, status.Errorf(codes.FailedPrecondition, "no available payin route: %s", reason)
	}

	// 6. 预计算首选通道的商户手续费与通道成本快照
	primary := routeResp.Candidates[0]
	feeRules, _ := loadActiveFeeRules(l.ctx, l.svcCtx, fee.ScenePayinSuccess)
	feeRes := fee.Calculate(fee.CalcInput{
		FeeScene:     fee.ScenePayinSuccess,
		MerchantID:   merchantID,
		AppID:        in.AppId,
		BusinessType: businessType,
		GroupIDs:     groupIDs,
		MethodCode:   methodCode,
		CountryCode:  countryCode,
		Currency:     currency,
		ChannelCode:  primary.ChannelCode,
		Amount:       amt,
	}, feeRules)
	channelCostFee := l.estimateChannelCost(primary.ChannelCode, primary.ChannelAccountId, primary.ProductId, currency, amt)
	settleAmount := money.RoundAmount(amt.Sub(feeRes.FeeAmount))
	platformProfit := money.RoundAmount(feeRes.FeeAmount.Sub(channelCostFee))

	// 7. 先落库初始化订单（status=1 INIT），确保外呼上游前本库已有唯一订单号防掉单
	expireMins := l.svcCtx.Config.OrderExpireMins
	if expireMins <= 0 {
		expireMins = 30
	}
	orderFrom := int64(in.OrderFrom)
	if orderFrom <= 0 {
		orderFrom = 1
	}
	tradeMode := int64(in.TradeMode)
	if tradeMode == 0 {
		tradeMode = 1 // 默认 1: SALE 直接扣款
	}
	if tradeMode != 1 && tradeMode != 2 {
		return nil, status.Errorf(codes.InvalidArgument, "unsupported trade_mode: %d (allowed: 1=SALE, 2=AUTH_ONLY)", tradeMode)
	}
	order := &model.TPayinOrder{
		OrderNo:          orderNo,
		MerchantId:       int64(merchantID),
		MerchantNo:       merchantNo,
		BusinessType:     businessType,
		AppId:            int64(in.AppId),
		MerchantOrderNo:  merchantOrderNo,
		OrderFrom:        orderFrom,
		TradeMode:        tradeMode,
		MethodCode:       methodCode,
		CountryCode:      countryCode,
		Currency:         currency,
		Amount:           amt,
		ActualPaidAmount: decimal.Zero,
		MerchantFee:      feeRes.FeeAmount,
		FeeRuleSnapshot:  feeRes.RuleSnapshot,
		ChannelCostFee:   channelCostFee,
		AgentCommission:  decimal.Zero,
		ChannelRebate:    decimal.Zero,
		PlatformProfit:   platformProfit,
		SettleCurrency:   currency,
		SettleFxRate:     decimal.NewFromInt(1),
		SettleAmount:     settleAmount,
		RefundedAmount:   decimal.Zero,
		DisputedAmount:   decimal.Zero,
		ChannelCode:      primary.ChannelCode,
		AccountCode:      primary.AccountCode,
		ChannelProductId: int64(primary.ProductId),
		IntegrationMode:  1,
		ReturnUrl:        returnURL,
		NotifyUrl:        notifyURL,
		MemberId:         memberID,
		PayerName:        resolvedProfile.FullName,
		PayerEmail:       resolvedProfile.Email,
		PayerPhone:       resolvedProfile.Phone,
		ClientIp:         strings.TrimSpace(in.ClientIp),
		DeviceId:         strings.TrimSpace(in.DeviceId),
		RiskScore:        riskScore,
		RiskDecision:     riskDecision,
		Status:           int64(statemachine.OrderStatusInit),
		LedgerStatus:     int64(statemachine.LedgerStatusUncredited),
		NotifyStatus:     int64(statemachine.NotifyStatusNone),
		Subject:          truncateStr(strings.TrimSpace(in.Subject), 250),
		ExtraParam:       truncateStr(strings.TrimSpace(in.ExtraParam), 500),
		ExpiredAt:        sql.NullTime{Time: time.Now().UTC().Add(time.Duration(expireMins) * time.Minute), Valid: true},
	}

	res, err := l.svcCtx.OrderModel.Insert(l.ctx, order)
	if err != nil {
		// 并发重入兜底：若刚被同单号请求写入，直接回查幂等返回
		if dup, dupErr := l.svcCtx.OrderModel.FindOneByMerchantIdMerchantOrderNo(l.ctx, int64(merchantID), merchantOrderNo); dupErr == nil && dup != nil {
			return &pb.CreatePayinOrderResp{Order: orderToPB(dup)}, nil
		}
		return nil, status.Errorf(codes.Internal, "insert payin order failed: %v", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		order.Id = id
	}
	if uErr := l.svcCtx.OrderModel.UpdatePlatformUserNo(l.ctx, order, platformUserNo); uErr != nil {
		l.Errorf("payin update platform_user_no failed order_no=%s platform_user_no=%s err=%v", order.OrderNo, platformUserNo, uErr)
	}
	appendOrderLog(l.ctx, l.svcCtx, &model.TPayinOrderLog{
		OrderNo:      order.OrderNo,
		MerchantId:   order.MerchantId,
		EventType:    int64(statemachine.EventCreate),
		FromStatus:   0,
		ToStatus:     int64(statemachine.OrderStatusInit),
		ChannelCode:  primary.ChannelCode,
		OperatorType: 4, // 商户 API
		TraceId:      strings.TrimSpace(in.TraceId),
		ResultCode:   "INIT",
		Remark:       fmt.Sprintf("order created, selected primary=%s/%s", primary.ChannelCode, primary.AccountCode),
	})

	// 8. 依次尝试候选通道发起上游代收下单（仅在明确终态失败且 allow_failover=true 时级联切换备通道；UNKNOWN 严禁切通道防双扣）
	var lastResp *chpb.CreatePayinResp
	var lastCand *chpb.RouteCandidate
	var lastErr error
	var routeTrace []map[string]any

	for idx, cand := range routeResp.Candidates {
		if idx > 0 {
			// 切备通道时重新计算对应通道的费率与成本
			altFee := fee.Calculate(fee.CalcInput{
				FeeScene:     fee.ScenePayinSuccess,
				MerchantID:   merchantID,
				AppID:        in.AppId,
				BusinessType: businessType,
				GroupIDs:     groupIDs,
				MethodCode:   methodCode,
				CountryCode:  countryCode,
				Currency:     currency,
				ChannelCode:  cand.ChannelCode,
				Amount:       amt,
			}, feeRules)
			altCost := l.estimateChannelCost(cand.ChannelCode, cand.ChannelAccountId, cand.ProductId, currency, amt)
			order.ChannelCode = cand.ChannelCode
			order.AccountCode = cand.AccountCode
			order.ChannelProductId = int64(cand.ProductId)
			order.MerchantFee = altFee.FeeAmount
			order.FeeRuleSnapshot = altFee.RuleSnapshot
			order.ChannelCostFee = altCost
			order.SettleAmount = money.RoundAmount(amt.Sub(altFee.FeeAmount))
			order.PlatformProfit = money.RoundAmount(altFee.FeeAmount.Sub(altCost))
			_ = l.svcCtx.OrderModel.Update(l.ctx, order)
		}

		// 安全红线：严禁将商户 notifyURL 透传给上游通道，NotifyUrl 留空由 channel-rpc 自动注入平台 https://{callback_domain}/webhook/{token}
		chResp, callErr := l.svcCtx.ChannelRpc.CreatePayin(l.ctx, &chpb.CreatePayinReq{
			TraceId:           strings.TrimSpace(in.TraceId),
			OrderNo:           order.OrderNo,
			MerchantId:        merchantID,
			ChannelCode:       cand.ChannelCode,
			AccountCode:       cand.AccountCode,
			MethodCode:        methodCode,
			CountryCode:       countryCode,
			Currency:          currency,
			MinorUnit:         cand.MinorUnit,
			Amount:            amt.String(),
			ClientIp:          order.ClientIp,
			ReturnUrl:         returnURL,
			NotifyUrl:         "",
			T1UnixMs:          in.T1UnixMs,
			ProductId:         cand.ProductId,
			ProductCode:       cand.ProductCode,
			Force_3Ds:         force3DS,
			Exempt_3Ds:        exempt3DS,
			PayerName:         resolvedProfile.FullName,
			PayerEmail:        resolvedProfile.Email,
			PayerPhone:        resolvedProfile.Phone,
			Subject:           order.Subject,
			BillingDescriptor: billingDescriptor,
			ExtraJson:         order.ExtraParam,
			PlatformUserNo:    platformUserNo,
			MerchantUserId:    memberID,
			PayerFirstName:    resolvedProfile.FirstName,
			PayerLastName:     resolvedProfile.LastName,
			PayerState:        resolvedProfile.State,
			PayerCity:         resolvedProfile.City,
			PayerStreet1:      resolvedProfile.Street1,
			PayerPostalCode:   resolvedProfile.PostalCode,
			PayerBirthday:     resolvedProfile.Birthday,
			Preauth:           tradeMode == 2,
		})
		lastCand = cand
		lastResp = chResp
		lastErr = callErr

		if callErr != nil {
			routeTrace = append(routeTrace, map[string]any{
				"channel_code": cand.ChannelCode,
				"account_code": cand.AccountCode,
				"error":        callErr.Error(),
			})
			// RPC 传输错误属于不确定态，不级联重试防重复扣款
			break
		}

		routeTrace = append(routeTrace, map[string]any{
			"channel_code":    cand.ChannelCode,
			"account_code":    cand.AccountCode,
			"standard_status": chResp.StandardStatus,
			"std_code":        chResp.StdCode,
			"raw_code":        chResp.RawCode,
			"allow_failover":  chResp.AllowFailover,
		})

		std := strings.ToUpper(strings.TrimSpace(chResp.StandardStatus))
		if std == "PENDING" || std == "SUCCESS" || std == "AUTHORIZED" {
			// 上游受理成功，更新收银台链接与渠道单号并退出重试循环
			order.ChannelOrderNo = chResp.ChannelOrderNo
			order.CheckoutUrl = chResp.PayUrl
			_ = l.svcCtx.OrderModel.Update(l.ctx, order)

			if _, _, transErr := applyPayinTransition(l.ctx, l.svcCtx, order, transitionInput{
				TraceID:        strings.TrimSpace(in.TraceId),
				EventType:      statemachine.EventUpstreamSubmit,
				OperatorType:   1,
				ChannelOrderNo: chResp.ChannelOrderNo,
				StandardStatus: chResp.StandardStatus,
				PaidAmount:     amt.String(),
				ChannelLogID:   chResp.ChannelLogId,
				StdErrorCode:   chResp.StdCode,
				RawErrorCode:   chResp.RawCode,
				FailReason:     chResp.RawMessage,
			}); transErr != nil {
				return nil, transErr
			}
			// 国际卡/预授权或上游返回卡元数据时，幂等落库 t_payin_card_ext（PCI Req 3.5.1 强制 6 位 BIN）
			if isCardPayinMethod(methodCode) || tradeMode == 2 || cardBin != "" || strings.TrimSpace(in.CardFingerprint) != "" || chResp.CardMeta != nil {
				patch := cardExtPatch{
					CardBin:           cardBin,
					CardFingerprint:   strings.TrimSpace(in.CardFingerprint),
					BillingDescriptor: billingDescriptor,
					Meta:              chResp.CardMeta,
				}
				if tradeMode == 2 {
					authAmt := amt
					capStatus := CardCaptureStatusPending
					patch.AuthorizedAmount = &authAmt
					patch.CaptureStatus = &capStatus
				}
				upsertPayinCardExt(l.ctx, l.svcCtx, order, patch)
			}
			pbOrder := orderToPB(order)
			pbOrder.PlatformUserNo = platformUserNo
			return &pb.CreatePayinOrderResp{Order: pbOrder}, nil
		}

		// 仅当上游明确终态失败且路由与错误映射都允许级联切换、且未超出策略上限时，才尝试下一个备通道
		if std == "FINAL_FAIL" && chResp.IsFinalFail && chResp.AllowFailover && cand.AllowFailover && idx+1 < len(routeResp.Candidates) {
			if cand.MaxFailoverRetries > 0 && idx >= int(cand.MaxFailoverRetries) {
				break
			}
			continue
		}
		break
	}

	// 9. 处理失败或不确定态（UNKNOWN 保持 PENDING/INIT 等查单，明确 FINAL_FAIL 推进为 FAILED）
	routeJSON, _ := json.Marshal(routeTrace)
	if lastErr != nil {
		appendOrderLog(l.ctx, l.svcCtx, &model.TPayinOrderLog{
			OrderNo:      order.OrderNo,
			MerchantId:   order.MerchantId,
			EventType:    int64(statemachine.EventUpstreamSubmit),
			FromStatus:   order.Status,
			ToStatus:     order.Status,
			ChannelCode:  order.ChannelCode,
			OperatorType: 1,
			TraceId:      strings.TrimSpace(in.TraceId),
			ResultCode:   "UPSTREAM_UNKNOWN",
			Remark:       lastErr.Error(),
		})
		recordCreateFail(l.ctx, l.svcCtx, &model.TPayinCreateFail{
			MerchantId:      order.MerchantId,
			MerchantNo:      order.MerchantNo,
			MerchantOrderNo: order.MerchantOrderNo,
			OrderNo:         order.OrderNo,
			MethodCode:      order.MethodCode,
			Currency:        order.Currency,
			Amount:          order.Amount,
			HasValidAmount:  1,
			ChannelCode:     order.ChannelCode,
			FailStage:       int64(statemachine.FailStageUpstreamCall),
			StdErrorCode:    "UPSTREAM_RPC_ERROR",
			FailReason:      lastErr.Error(),
			RouteSnapshot:   sql.NullString{String: string(routeJSON), Valid: true},
		})
		pbOrder := orderToPB(order)
		pbOrder.PlatformUserNo = platformUserNo
		return &pb.CreatePayinOrderResp{Order: pbOrder}, nil
	}

	if lastResp != nil {
		std := strings.ToUpper(strings.TrimSpace(lastResp.StandardStatus))
		if std == "FINAL_FAIL" {
			_, _, _ = applyPayinTransition(l.ctx, l.svcCtx, order, transitionInput{
				TraceID:        strings.TrimSpace(in.TraceId),
				EventType:      statemachine.EventUpstreamSubmit,
				OperatorType:   1,
				ChannelOrderNo: lastResp.ChannelOrderNo,
				StandardStatus: "FINAL_FAIL",
				ChannelLogID:   lastResp.ChannelLogId,
				StdErrorCode:   lastResp.StdCode,
				RawErrorCode:   lastResp.RawCode,
				FailReason:     lastResp.RawMessage,
			})
			chCode := order.ChannelCode
			if lastCand != nil {
				chCode = lastCand.ChannelCode
			}
			recordCreateFail(l.ctx, l.svcCtx, &model.TPayinCreateFail{
				MerchantId:      order.MerchantId,
				MerchantNo:      order.MerchantNo,
				MerchantOrderNo: order.MerchantOrderNo,
				OrderNo:         order.OrderNo,
				MethodCode:      order.MethodCode,
				Currency:        order.Currency,
				Amount:          order.Amount,
				HasValidAmount:  1,
				ChannelCode:     chCode,
				FailStage:       int64(statemachine.FailStageUpstreamCall),
				StdErrorCode:    firstNonEmpty(lastResp.StdCode, "CHANNEL_REJECTED"),
				RawErrorCode:    lastResp.RawCode,
				FailReason:      firstNonEmpty(lastResp.RawMessage, "upstream rejected payin"),
				RouteSnapshot:   sql.NullString{String: string(routeJSON), Valid: true},
			})
		} else {
			// UNKNOWN 态保留订单待后续查单核实
			appendOrderLog(l.ctx, l.svcCtx, &model.TPayinOrderLog{
				OrderNo:      order.OrderNo,
				MerchantId:   order.MerchantId,
				EventType:    int64(statemachine.EventUpstreamSubmit),
				FromStatus:   order.Status,
				ToStatus:     order.Status,
				ChannelCode:  order.ChannelCode,
				ChannelLogId: int64(lastResp.ChannelLogId),
				OperatorType: 1,
				TraceId:      strings.TrimSpace(in.TraceId),
				ResultCode:   firstNonEmpty(lastResp.StdCode, "UNKNOWN"),
				Remark:       firstNonEmpty(lastResp.RawMessage, "upstream returned UNKNOWN"),
			})
		}
	}

	pbOrder := orderToPB(order)
	pbOrder.PlatformUserNo = platformUserNo
	return &pb.CreatePayinOrderResp{Order: pbOrder}, nil
}

// resolvePayinEndUser 调用 merchant_rpc.ResolveEndUser 完成商户用户编号到平台统一编号（EU）的转换，
// 并返回校验与按国家自动补全后的合规付款人资料；离线/单测未配置 MerchantRpc 时自动退化为本地确定性转换。
func (l *CreatePayinOrderLogic) resolvePayinEndUser(
	merchantID uint64,
	memberID, countryCode string,
	in *pb.CreatePayinOrderReq,
) (string, userprofile.Profile, error) {
	incoming := userprofile.Profile{
		FirstName:   in.PayerFirstName,
		LastName:    in.PayerLastName,
		FullName:    in.PayerName,
		Email:       in.PayerEmail,
		Phone:       in.PayerPhone,
		CountryCode: countryCode,
		State:       in.PayerState,
		City:        in.PayerCity,
		Street1:     in.PayerStreet1,
		PostalCode:  in.PayerPostalCode,
		Birthday:    in.PayerBirthday,
	}
	if l.svcCtx.MerchantRpc != nil {
		resp, err := l.svcCtx.MerchantRpc.ResolveEndUser(l.ctx, &merchantpb.ResolveEndUserReq{
			MerchantId:     merchantID,
			MerchantUserId: memberID,
			UserSource:     1,
			CountryCode:    countryCode,
			FirstName:      in.PayerFirstName,
			LastName:       in.PayerLastName,
			FullName:       in.PayerName,
			Email:          in.PayerEmail,
			Phone:          in.PayerPhone,
			State:          in.PayerState,
			City:           in.PayerCity,
			Street1:        in.PayerStreet1,
			PostalCode:     in.PayerPostalCode,
			Birthday:       in.PayerBirthday,
		})
		if err != nil {
			return "", userprofile.Profile{}, status.Errorf(codes.Unavailable, "resolve merchant end user failed: %v", err)
		}
		if resp != nil && resp.User != nil && strings.TrimSpace(resp.User.PlatformUserNo) != "" {
			u := resp.User
			return u.PlatformUserNo, userprofile.Profile{
				FirstName:   u.FirstName,
				LastName:    u.LastName,
				FullName:    u.FullName,
				Email:       u.Email,
				Phone:       u.Phone,
				CountryCode: u.CountryCode,
				State:       u.State,
				City:        u.City,
				Street1:     u.Street1,
				PostalCode:  u.PostalCode,
				Birthday:    u.Birthday,
			}, nil
		}
	}
	platformNo := userprofile.FallbackPlatformUserNo(merchantID, memberID)
	norm := userprofile.Normalize(platformNo, incoming)
	return platformNo, norm.Profile, nil
}

// validateMerchantProduct 当商户配置了代收开通产品（t_payin_merchant_product）时，校验方式开通状态及单笔限额。
// 若商户尚未配置任何产品记录，为兼容早期联调与全局策略，默认放行交由路由层校验。
func (l *CreatePayinOrderLogic) validateMerchantProduct(merchantID, appID uint64, methodCode, countryCode, currency string, amt decimal.Decimal) error {
	var rows []model.TPayinMerchantProduct
	err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows,
		"SELECT `id`,`merchant_id`,`app_id`,`method_code`,`country_code`,`currency`,`min_amount`,`max_amount`,`daily_limit`,`pay_info_enabled`,`api_version`,`status`,`remark`,`created_at`,`updated_at` FROM `t_payin_merchant_product` WHERE `merchant_id` = ?",
		merchantID,
	)
	if err != nil {
		return status.Errorf(codes.Internal, "query merchant payin products failed: %v", err)
	}
	if len(rows) == 0 {
		return nil
	}

	// 优先匹配指定 app_id + 精确国家，其次 app_id=0 / 空国家通配
	var best *model.TPayinMerchantProduct
	bestScore := -1
	for i := range rows {
		r := &rows[i]
		if !strings.EqualFold(r.MethodCode, methodCode) || !strings.EqualFold(r.Currency, currency) {
			continue
		}
		if r.AppId != 0 && r.AppId != int64(appID) {
			continue
		}
		if r.CountryCode != "" && !strings.EqualFold(r.CountryCode, countryCode) {
			continue
		}
		score := 0
		if r.AppId == int64(appID) && appID > 0 {
			score += 2
		}
		if r.CountryCode != "" {
			score += 1
		}
		if score > bestScore {
			bestScore = score
			best = r
		}
	}
	if best == nil {
		return status.Errorf(codes.PermissionDenied, "merchant payin product not enabled for %s/%s/%s", methodCode, countryCode, currency)
	}
	if best.Status != 1 {
		return status.Errorf(codes.PermissionDenied, "merchant payin product disabled for %s/%s", methodCode, currency)
	}
	if best.MinAmount.IsPositive() && amt.LessThan(best.MinAmount) {
		return status.Errorf(codes.InvalidArgument, "amount %s below merchant min_amount %s", amt.String(), best.MinAmount.String())
	}
	if best.MaxAmount.IsPositive() && amt.GreaterThan(best.MaxAmount) {
		return status.Errorf(codes.InvalidArgument, "amount %s exceeds merchant max_amount %s", amt.String(), best.MaxAmount.String())
	}
	return nil
}

func (l *CreatePayinOrderLogic) findMerchantWebhook(merchantID, appID uint64) *model.TPayinMerchantWebhook {
	if appID > 0 {
		if wh, err := l.svcCtx.MerchantWebhookModel.FindOneByMerchantIdAppId(l.ctx, int64(merchantID), int64(appID)); err == nil && wh != nil {
			return wh
		}
	}
	if wh, err := l.svcCtx.MerchantWebhookModel.FindOneByMerchantIdAppId(l.ctx, int64(merchantID), 0); err == nil && wh != nil {
		return wh
	}
	return nil
}

func (l *CreatePayinOrderLogic) estimateChannelCost(channelCode string, accountID, productID uint64, currency string, amt decimal.Decimal) decimal.Decimal {
	resp, err := l.svcCtx.ChannelRpc.EstimateChannelCost(l.ctx, &chpb.EstimateChannelCostReq{
		ChannelCode:      channelCode,
		ChannelAccountId: accountID,
		ChannelProductId: productID,
		BizType:          1,
		FeeScene:         1,
		IsCommercial:     -1,
		Currency:         currency,
		Amount:           amt.String(),
	})
	if err != nil || resp == nil || !resp.Matched {
		return decimal.Zero
	}
	if parsed, err := money.Parse(resp.FeeAmount); err == nil {
		return money.RoundAmount(parsed)
	}
	return decimal.Zero
}

func hashOptionalPII(raw string) string {
	s := strings.ToLower(strings.TrimSpace(raw))
	if s == "" {
		return ""
	}
	return crypto.SHA256Hex([]byte(s))
}
