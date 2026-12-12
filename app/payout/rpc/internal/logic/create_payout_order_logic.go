package logic

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/shopspring/decimal"
	"github.com/zeromicro/go-zero/core/logx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	chpb "trade_go/app/channel/rpc/pb"
	ledgerpb "trade_go/app/ledger/rpc/pb"
	merchantpb "trade_go/app/merchant/rpc/pb"
	"trade_go/app/payout/fee"
	"trade_go/app/payout/model"
	"trade_go/app/payout/rpc/internal/svc"
	"trade_go/app/payout/rpc/pb"
	"trade_go/app/payout/statemachine"
	riskpb "trade_go/app/risk/rpc/pb"
	"trade_go/pkg/crypto"
	"trade_go/pkg/httpx"
	"trade_go/pkg/idgen"
	"trade_go/pkg/mask"
	"trade_go/pkg/money"
	"trade_go/pkg/outbox"
	"trade_go/pkg/userprofile"
)

// CreatePayoutOrderLogic 编排完整代付建单与先冻结后出款流程：
// 参数与幂等校验 -> 商户准入与产品限额校验 -> 业务策略（外扣/内扣/防重/大额二次确认）-> 智能选路 ->
// 落库单据 -> ledger.FreezeForPayout 强一致预冻结 -> 需二次确认则挂起，否则派发 channel.CreatePayout。
type CreatePayoutOrderLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCreatePayoutOrderLogic 创建代付建单处理器。
func NewCreatePayoutOrderLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreatePayoutOrderLogic {
	return &CreatePayoutOrderLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreatePayoutOrder 执行代付强幂等建单与先冻结后出款资金安全链路。
func (l *CreatePayoutOrderLogic) CreatePayoutOrder(in *pb.CreatePayoutOrderReq) (*pb.CreatePayoutOrderResp, error) {
	merchantOrderNo := strings.TrimSpace(in.MerchantOrderNo)
	methodCode := strings.ToUpper(strings.TrimSpace(in.MethodCode))
	countryCode := strings.ToUpper(strings.TrimSpace(in.CountryCode))
	currency := strings.ToUpper(strings.TrimSpace(in.Currency))
	accountNo := strings.TrimSpace(in.AccountNo)
	accountName := strings.TrimSpace(in.AccountName)
	rawExtraParam := strings.TrimSpace(in.ExtraParam)

	if in.MerchantId == 0 && strings.TrimSpace(in.MerchantNo) == "" {
		return nil, status.Error(codes.InvalidArgument, "merchant_id or merchant_no is required")
	}
	if merchantOrderNo == "" || methodCode == "" || currency == "" || accountNo == "" {
		return nil, status.Error(codes.InvalidArgument, "merchant_order_no, method_code, currency and account_no are required")
	}
	// PCI DSS Req 3.5.1：识别卡出款或 Luhn 合法卡号，明文仅保留在本次请求的局部内存中用于直传上游，
	// 落库、防重索引、日志与 Outbox 严禁持久化任何明文 PAN 或 card_valid。
	isCard := isCardPayout(methodCode, in.PayeeType, accountNo)
	accountHash := hashPayeeAccount(accountNo, isCard)
	storedPayeeAccount := maskPayeeAccountForStorage(accountNo, isCard)
	storedExtraParam := sanitizeExtraParamForStorage(rawExtraParam)
	applyAmt, err := money.Parse(in.ApplyAmount)
	if err != nil || !applyAmt.IsPositive() {
		recordCreateFail(l.ctx, l.svcCtx, &model.TPayoutCreateFail{
			MerchantId:      int64(in.MerchantId),
			MerchantNo:      strings.TrimSpace(in.MerchantNo),
			MerchantOrderNo: merchantOrderNo,
			MethodCode:      methodCode,
			Currency:        currency,
			Amount:          decimal.Zero,
			HasValidAmount:  0,
			FailStage:       int64(statemachine.FailStageParamValidate),
			StdErrorCode:    "INVALID_AMOUNT",
			FailReason:      "apply_amount must be a positive decimal",
		})
		return nil, status.Error(codes.InvalidArgument, "apply_amount must be a positive decimal")
	}
	applyAmt = money.RoundAmount(applyAmt)

	// 1. 商户准入校验（biz_type = 2 代付开关与分币种权限）
	merchantID := in.MerchantId
	merchantNo := strings.TrimSpace(in.MerchantNo)
	businessType := ""
	mcc := ""
	groupIDs := in.GroupIds
	agentChain := in.AgentChain
	if l.svcCtx.MerchantRpc != nil {
		access, err := l.svcCtx.MerchantRpc.VerifyMerchantAccess(l.ctx, &merchantpb.VerifyMerchantAccessReq{
			MerchantId: merchantID,
			MerchantNo: merchantNo,
			AppId:      in.AppId,
			BizType:    2, // 2: 代付
			Currency:   currency,
		})
		if err != nil {
			return nil, status.Errorf(codes.Unavailable, "verify merchant payout access failed: %v", err)
		}
		if !access.Allowed {
			recordCreateFail(l.ctx, l.svcCtx, &model.TPayoutCreateFail{
				MerchantId:      int64(merchantID),
				MerchantNo:      merchantNo,
				MerchantOrderNo: merchantOrderNo,
				MethodCode:      methodCode,
				Currency:        currency,
				Amount:          applyAmt,
				HasValidAmount:  1,
				FailStage:       int64(statemachine.FailStageMerchantCheck),
				StdErrorCode:    "MERCHANT_PAYOUT_DENIED",
				FailReason:      firstNonEmpty(access.DenyReason, "merchant payout access denied"),
			})
			return nil, status.Errorf(codes.PermissionDenied, "merchant payout access denied: %s", access.DenyReason)
		}
		if access.Merchant != nil {
			merchantID = access.Merchant.Id
			merchantNo = access.Merchant.MerchantNo
			businessType = access.Merchant.BusinessType
		}
		// 以 merchant_rpc 权威结果覆盖分组与代理链，避免网关缓存残留
		groupIDs = access.GroupIds
		agentChain = access.AgentChain
		mcc = strings.TrimSpace(access.Mcc)
	}
	if merchantID == 0 {
		return nil, status.Error(codes.InvalidArgument, "unable to resolve merchant_id")
	}

	// 2. 商户单号唯一幂等校验
	existing, err := l.svcCtx.OrderModel.FindOneByMerchantIdMerchantOrderNo(l.ctx, int64(merchantID), merchantOrderNo)
	if err == nil && existing != nil {
		if !existing.ApplyAmount.Equal(applyAmt) || !strings.EqualFold(existing.Currency, currency) || !strings.EqualFold(existing.MethodCode, methodCode) {
			return nil, status.Error(codes.AlreadyExists, "merchant_order_no already exists with different amount/currency/method")
		}
		pbOrder := orderToPB(existing)
		if mID, pNo, idErr := l.svcCtx.OrderModel.FindUserIdentityByOrderNo(l.ctx, existing.OrderNo); idErr == nil {
			pbOrder.MemberId = mID
			pbOrder.PlatformUserNo = pNo
		}
		return &pb.CreatePayoutOrderResp{
			Order:          pbOrder,
			RequireConfirm: int32(existing.Status) == statemachine.OrderStatusPendingConfirm,
		}, nil
	}
	if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "check existing payout order: %v", err)
	}

	// 3. 商户代付产品开通与限额校验
	if err := l.validateMerchantProduct(merchantID, in.AppId, methodCode, countryCode, currency, applyAmt); err != nil {
		recordCreateFail(l.ctx, l.svcCtx, &model.TPayoutCreateFail{
			MerchantId:      int64(merchantID),
			MerchantNo:      merchantNo,
			MerchantOrderNo: merchantOrderNo,
			MethodCode:      methodCode,
			Currency:        currency,
			Amount:          applyAmt,
			HasValidAmount:  1,
			FailStage:       int64(statemachine.FailStageMerchantCheck),
			StdErrorCode:    "MERCHANT_PRODUCT_DENIED",
			FailReason:      err.Error(),
		})
		return nil, err
	}

	// 4. 加载商户代付策略（外扣/内扣、防短时同户重复代付、单笔大额二次确认阈值、突发挂起）
	policy := l.findMerchantPolicy(merchantID, in.AppId, currency)
	deductMode := statemachine.DeductModeExternal
	var confirmThreshold decimal.Decimal
	var confirmApprovers string
	var confirmTimeoutMin int64 = 30
	var confirmReason int64
	requireConfirm := false

	if policy != nil {
		if in.IsUnclaimed && policy.UnclaimedEnabled != 1 {
			reason := "unclaimed payout link mode is disabled by merchant payout policy"
			recordCreateFail(l.ctx, l.svcCtx, &model.TPayoutCreateFail{
				MerchantId:      int64(merchantID),
				MerchantNo:      merchantNo,
				MerchantOrderNo: merchantOrderNo,
				MethodCode:      methodCode,
				Currency:        currency,
				Amount:          applyAmt,
				HasValidAmount:  1,
				FailStage:       int64(statemachine.FailStageMerchantCheck),
				StdErrorCode:    "UNCLAIMED_PAYOUT_DISABLED",
				FailReason:      reason,
			})
			return nil, status.Error(codes.PermissionDenied, reason)
		}
		if policy.DeductMode == int64(statemachine.DeductModeInternal) {
			deductMode = statemachine.DeductModeInternal
		}
		if policy.DupCheckIntervalSec > 0 {
			if dupErr := l.checkDuplicatePayee(merchantID, accountNo, accountHash, isCard, applyAmt, currency, policy.DupCheckIntervalSec); dupErr != nil {
				recordCreateFail(l.ctx, l.svcCtx, &model.TPayoutCreateFail{
					MerchantId:      int64(merchantID),
					MerchantNo:      merchantNo,
					MerchantOrderNo: merchantOrderNo,
					MethodCode:      methodCode,
					Currency:        currency,
					Amount:          applyAmt,
					HasValidAmount:  1,
					FailStage:       int64(statemachine.FailStageRiskReject),
					StdErrorCode:    "DUPLICATE_PAYEE_PAYOUT",
					FailReason:      dupErr.Error(),
				})
				return nil, dupErr
			}
		}
		confirmThreshold = policy.ConfirmAmountThreshold
		confirmApprovers = policy.ConfirmApprovers
		if policy.ConfirmTimeoutMin > 0 {
			confirmTimeoutMin = policy.ConfirmTimeoutMin
		}
		// 短时突发订单量检测：窗口内代付笔数达到阈值时，自动置位 burst_hold_active=1 挂起后续订单待二次确认
		burstTriggered := policy.BurstHoldActive == 1
		if !burstTriggered && policy.BurstWindowSec > 0 && policy.BurstCountThreshold > 0 {
			if l.detectAndActivateBurstHold(policy, merchantID) {
				burstTriggered = true
			}
		}
		if confirmThreshold.IsPositive() && applyAmt.GreaterThanOrEqual(confirmThreshold) {
			requireConfirm = true
			confirmReason = 1 // 1: 单笔金额超阈值
		} else if burstTriggered {
			requireConfirm = true
			confirmReason = 2 // 2: 短时订单量突发挂起
		}
	} else if in.IsUnclaimed {
		return nil, status.Error(codes.PermissionDenied, "unclaimed payout link mode requires merchant payout policy enabled")
	}

	// 4.5 终端用户编号校验与转换（默认必填；老商户策略显式开启 allow_empty_member_id 时按收款账号生成脱敏兜底号）
	memberID := strings.TrimSpace(in.MemberId)
	userSource := int32(1)
	if memberID == "" {
		allowEmptyMemberID := false
		if policy != nil {
			if allowed, pErr := l.svcCtx.MerchantPolicyModel.GetAllowEmptyMemberID(l.ctx, policy.Id); pErr == nil {
				allowEmptyMemberID = allowed
			}
		}
		if !allowEmptyMemberID {
			recordCreateFail(l.ctx, l.svcCtx, &model.TPayoutCreateFail{
				MerchantId:      int64(merchantID),
				MerchantNo:      merchantNo,
				MerchantOrderNo: merchantOrderNo,
				MethodCode:      methodCode,
				Currency:        currency,
				Amount:          applyAmt,
				HasValidAmount:  1,
				FailStage:       int64(statemachine.FailStageParamValidate),
				StdErrorCode:    "MISSING_MEMBER_ID",
				FailReason:      "member_id is required for payout",
			})
			return nil, status.Error(codes.InvalidArgument, "member_id is required")
		}
		memberID = userprofile.FallbackMerchantUserIDByAccount(accountNo)
		userSource = 2
	} else if len(memberID) > 128 {
		return nil, status.Error(codes.InvalidArgument, "member_id length exceeds 128")
	}

	platformUserNo, resolvedProfile, err := l.resolvePayoutEndUser(merchantID, memberID, userSource, countryCode, accountName, in)
	if err != nil {
		return nil, err
	}
	if accountName == "" {
		accountName = resolvedProfile.FullName
	}

	// 5. 商户回调地址兜底与 SSRF 校验
	notifyURL := strings.TrimSpace(in.NotifyUrl)
	if notifyURL == "" {
		if wh := l.findMerchantWebhook(merchantID, in.AppId); wh != nil && wh.Status == 1 {
			notifyURL = wh.NotifyUrl
		}
	}
	if notifyURL != "" {
		if urlErr := httpx.ValidateOutboundURL(notifyURL, httpx.OutboundURLOptionsForMode(l.svcCtx.Config.Mode, true)); urlErr != nil {
			return nil, status.Errorf(codes.InvalidArgument, "invalid notify_url: %v", urlErr)
		}
	}

	// 5.5 事前风控评估（必须在账务 FreezeForPayout 之前执行：REJECT 直接拒单不冻资；MANUAL_REVIEW 置 confirm_reason=3 后冻资挂起）
	orderNo := l.svcCtx.IDGen.Next(idgen.PrefixPayout)
	var (
		riskScore    int32
		riskDecision int32
		riskEvalNo   string
	)
	if l.svcCtx.RiskRpc != nil {
		riskTimeout := time.Duration(l.svcCtx.Config.RiskTimeoutMs) * time.Millisecond
		if riskTimeout <= 0 {
			riskTimeout = 1500 * time.Millisecond
		}
		rCtx, rCancel := context.WithTimeout(l.ctx, riskTimeout)
		rResp, rErr := l.svcCtx.RiskRpc.EvaluateTransaction(rCtx, &riskpb.EvaluateTransactionReq{
			TraceId:         strings.TrimSpace(in.TraceId),
			BizType:         2, // 2: 代付
			OrderNo:         orderNo,
			MerchantId:      merchantID,
			AppId:           in.AppId,
			MerchantOrderNo: merchantOrderNo,
			GroupIds:        groupIDs,
			MethodCode:      methodCode,
			CountryCode:     countryCode,
			Currency:        currency,
			Amount:          applyAmt.String(),
			ClientIp:        strings.TrimSpace(in.ClientIp),
			DeviceId:        strings.TrimSpace(in.DeviceId),
			MemberId:        memberID,
			BankCode:        strings.TrimSpace(in.BankCode),
			BankAccountHash: accountHash,
			PayeeNameHash:   hashOptionalPII(accountName),
			EmailHash:       hashOptionalPII(in.PayeeEmail),
			PhoneHash:       hashOptionalPII(in.PayeePhone),
			OrderFrom:       in.OrderFrom,
		})
		rCancel()
		if rErr != nil {
			degradeMode := strings.ToLower(strings.TrimSpace(l.svcCtx.Config.RiskDegradeMode))
			switch degradeMode {
			case "fail_closed":
				recordCreateFail(l.ctx, l.svcCtx, &model.TPayoutCreateFail{
					MerchantId:      int64(merchantID),
					MerchantNo:      merchantNo,
					MerchantOrderNo: merchantOrderNo,
					OrderNo:         orderNo,
					MethodCode:      methodCode,
					Currency:        currency,
					Amount:          applyAmt,
					HasValidAmount:  1,
					FailStage:       int64(statemachine.FailStageRiskReject),
					StdErrorCode:    "RISK_SERVICE_UNAVAILABLE",
					FailReason:      rErr.Error(),
				})
				return nil, status.Errorf(codes.Unavailable, "payout risk evaluation unavailable (fail_closed): %v", rErr)
			case "fail_open":
				l.Errorf("payout risk evaluation failed (degraded fail_open) order_no=%s err=%v", orderNo, rErr)
			default:
				// 代付出款默认降级为人工二次确认（confirm_reason=3），兼顾可用性与资金安全
				l.Errorf("payout risk evaluation failed (degraded manual_confirm) order_no=%s err=%v", orderNo, rErr)
				requireConfirm = true
				if confirmReason == 0 {
					confirmReason = 3
				}
			}
		} else if rResp != nil {
			riskScore = rResp.FinalScore
			riskDecision = rResp.Decision
			riskEvalNo = rResp.EvalNo
			if !rResp.ShadowOnly {
				switch rResp.Decision {
				case 4: // 4: REJECT 直接拦截且不触碰账务冻结
					stdErr := firstNonEmpty(rResp.StdErrorCode, "RISK_REJECTED")
					reason := firstNonEmpty(rResp.RejectReason, "payout rejected by risk engine")
					recordCreateFail(l.ctx, l.svcCtx, &model.TPayoutCreateFail{
						MerchantId:      int64(merchantID),
						MerchantNo:      merchantNo,
						MerchantOrderNo: merchantOrderNo,
						OrderNo:         orderNo,
						MethodCode:      methodCode,
						Currency:        currency,
						Amount:          applyAmt,
						HasValidAmount:  1,
						FailStage:       int64(statemachine.FailStageRiskReject),
						StdErrorCode:    stdErr,
						FailReason:      reason,
					})
					writePayoutOutbox(l.ctx, l.svcCtx, outbox.TopicPayoutRiskRejected, orderNo, map[string]any{
						"order_no":          orderNo,
						"merchant_id":       merchantID,
						"merchant_no":       merchantNo,
						"merchant_order_no": merchantOrderNo,
						"method_code":       methodCode,
						"country_code":      countryCode,
						"currency":          currency,
						"apply_amount":      applyAmt.String(),
						"risk_score":        rResp.FinalScore,
						"risk_eval_no":      rResp.EvalNo,
						"std_error_code":    stdErr,
						"reject_reason":     reason,
						"trace_id":          strings.TrimSpace(in.TraceId),
						"occurred_at":       time.Now().UTC().Format(time.RFC3339Nano),
					})
					return nil, status.Errorf(codes.PermissionDenied, "payout risk rejected (%s): %s", stdErr, reason)
				case 3: // 3: MANUAL_REVIEW 强制挂起人工复核（confirm_reason=3）
					requireConfirm = true
					confirmReason = 3
					if rResp.ConfirmReason > 0 {
						confirmReason = int64(rResp.ConfirmReason)
					}
				}
			}
		}
	}

	// PCI DSS 零明文 PAN 持久化护栏：卡出款严禁将明文 PAN 持久化以等待异步人工审批，
	// 若命中大额/突发/风控挂起条件，在冻结资金前即快速拒绝，杜绝资金挂起与合规违规。
	if isCard && requireConfirm {
		reason := "card payout cannot be held for delayed manual confirmation under PCI DSS zero-PAN persistence policy"
		recordCreateFail(l.ctx, l.svcCtx, &model.TPayoutCreateFail{
			MerchantId:      int64(merchantID),
			MerchantNo:      merchantNo,
			MerchantOrderNo: merchantOrderNo,
			OrderNo:         orderNo,
			MethodCode:      methodCode,
			Currency:        currency,
			Amount:          applyAmt,
			HasValidAmount:  1,
			FailStage:       int64(statemachine.FailStageRiskReject),
			StdErrorCode:    "CARD_CONFIRM_UNSUPPORTED",
			FailReason:      reason,
		})
		return nil, status.Error(codes.FailedPrecondition, reason)
	}

	// 6. 智能选路（含代付高水位消水优先）：提前确认有可用代付通道再执行账务冻结
	routeResp, err := l.svcCtx.ChannelRpc.SelectRoute(l.ctx, &chpb.SelectRouteReq{
		TraceId:      strings.TrimSpace(in.TraceId),
		BizType:      2, // 2: 代付
		MerchantId:   merchantID,
		AppId:        in.AppId,
		BusinessType: businessType,
		MethodCode:   methodCode,
		CountryCode:  countryCode,
		Currency:     currency,
		Amount:       applyAmt.String(),
		Mcc:          mcc,
		GroupIds:     groupIDs,
		AgentChain:   agentChain,
	})
	if err != nil || routeResp == nil || len(routeResp.Candidates) == 0 {
		reason := "no available payout channel candidate"
		if err != nil {
			reason = err.Error()
		}
		recordCreateFail(l.ctx, l.svcCtx, &model.TPayoutCreateFail{
			MerchantId:      int64(merchantID),
			MerchantNo:      merchantNo,
			MerchantOrderNo: merchantOrderNo,
			MethodCode:      methodCode,
			Currency:        currency,
			Amount:          applyAmt,
			HasValidAmount:  1,
			FailStage:       int64(statemachine.FailStageRouteSelect),
			StdErrorCode:    "NO_AVAILABLE_CHANNEL",
			FailReason:      reason,
		})
		return nil, status.Errorf(codes.FailedPrecondition, "no available payout route: %s", reason)
	}

	// 7. 核算商户代付手续费（含日/月累计量阶梯）、外扣/内扣分拆与通道成本快照
	primary := routeResp.Candidates[0]
	dailyVol, monthlyVol := l.queryMerchantPayoutVolumes(merchantID, currency)
	feeRules, _ := loadActiveFeeRules(l.ctx, l.svcCtx, fee.ScenePayoutSuccess)
	feeRes := fee.Calculate(fee.CalcInput{
		FeeScene:      fee.ScenePayoutSuccess,
		MerchantID:    merchantID,
		AppID:         in.AppId,
		BusinessType:  businessType,
		GroupIDs:      groupIDs,
		MethodCode:    methodCode,
		CountryCode:   countryCode,
		Currency:      currency,
		ChannelCode:   primary.ChannelCode,
		Amount:        applyAmt,
		DailyVolume:   dailyVol.Add(applyAmt),
		MonthlyVolume: monthlyVol.Add(applyAmt),
	}, feeRules)

	deductPlan, err := statemachine.ComputeDeductPlan(deductMode, applyAmt, feeRes.FeeAmount)
	if err != nil {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	channelCostFee := l.estimateChannelCost(primary.ChannelCode, primary.ChannelAccountId, primary.ProductId, currency, deductPlan.PayeeReceiveAmount)
	platformProfit := money.RoundAmount(feeRes.FeeAmount.Sub(channelCostFee))

	// 7.5 可用余额比例上限风控校验（policy.balance_ratio_limit < 1 时限制单笔实扣不得超过可用余额指定比例，防盗刷掏空账户）
	if policy != nil && policy.BalanceRatioLimit.IsPositive() && policy.BalanceRatioLimit.LessThan(decimal.NewFromInt(1)) && l.svcCtx.LedgerRpc != nil {
		accResp, accErr := l.svcCtx.LedgerRpc.GetAccount(l.ctx, &ledgerpb.GetAccountReq{
			OwnerType:      1, // 1: 商户
			OwnerId:        merchantID,
			Currency:       currency,
			AccountSubType: "MAIN",
		})
		if accErr == nil && accResp != nil && accResp.Account != nil {
			if avail, pErr := money.Parse(accResp.Account.AvailableBalance); pErr == nil && avail.IsPositive() {
				maxAllowed := money.RoundAmount(avail.Mul(policy.BalanceRatioLimit))
				if deductPlan.ActualDeductAmount.GreaterThan(maxAllowed) {
					reason := fmt.Sprintf("payout deduct amount %s exceeds balance_ratio_limit (%s of available %s = %s)",
						deductPlan.ActualDeductAmount.String(), policy.BalanceRatioLimit.String(), avail.String(), maxAllowed.String())
					recordCreateFail(l.ctx, l.svcCtx, &model.TPayoutCreateFail{
						MerchantId:      int64(merchantID),
						MerchantNo:      merchantNo,
						MerchantOrderNo: merchantOrderNo,
						OrderNo:         orderNo,
						MethodCode:      methodCode,
						Currency:        currency,
						Amount:          applyAmt,
						HasValidAmount:  1,
						FailStage:       int64(statemachine.FailStageRiskReject),
						StdErrorCode:    "BALANCE_RATIO_LIMIT_EXCEEDED",
						FailReason:      reason,
					})
					return nil, status.Error(codes.FailedPrecondition, reason)
				}
			}
		}
	}

	// 8. 资金安全铁律：先在账务域强一致预冻结（available -> frozen），冻结失败绝不派发上游！
	freezeResp, err := l.svcCtx.LedgerRpc.FreezeForPayout(l.ctx, &ledgerpb.FreezeForPayoutReq{
		IdempotencyKey: "PAYOUT_FREEZE:" + orderNo,
		OrderNo:        orderNo,
		MerchantId:     merchantID,
		Currency:       currency,
		FreezeAmount:   deductPlan.ActualDeductAmount.String(),
		TraceId:        strings.TrimSpace(in.TraceId),
	})
	if err != nil {
		recordCreateFail(l.ctx, l.svcCtx, &model.TPayoutCreateFail{
			MerchantId:      int64(merchantID),
			MerchantNo:      merchantNo,
			MerchantOrderNo: merchantOrderNo,
			OrderNo:         orderNo,
			MethodCode:      methodCode,
			Currency:        currency,
			Amount:          applyAmt,
			HasValidAmount:  1,
			FailStage:       int64(statemachine.FailStageBalanceFreeze),
			StdErrorCode:    "INSUFFICIENT_BALANCE",
			FailReason:      err.Error(),
		})
		if st, ok := status.FromError(err); ok {
			return nil, status.Error(st.Code(), st.Message())
		}
		return nil, status.Errorf(codes.FailedPrecondition, "freeze balance for payout failed: %v", err)
	}

	// 9. 落库代付主订单
	initStatus := statemachine.OrderStatusQueued
	if requireConfirm {
		initStatus = statemachine.OrderStatusPendingConfirm
	}
	partialMode := statemachine.PartialRefundModeManual
	if primary.SupportPartialAutoRefund {
		partialMode = statemachine.PartialRefundModeAuto
	}
	orderFrom := int64(in.OrderFrom)
	if orderFrom <= 0 {
		orderFrom = 1
	}
	payeeType := strings.ToUpper(strings.TrimSpace(in.PayeeType))
	if payeeType == "" {
		payeeType = "BANK"
	}

	order := &model.TPayoutOrder{
		OrderNo:             orderNo,
		MerchantId:          int64(merchantID),
		MerchantNo:          merchantNo,
		BusinessType:        businessType,
		AppId:               int64(in.AppId),
		MerchantOrderNo:     merchantOrderNo,
		BatchNo:             truncateStr(strings.TrimSpace(in.BatchNo), 64),
		OrderFrom:           orderFrom,
		MethodCode:          methodCode,
		CountryCode:         countryCode,
		Currency:            currency,
		DeductMode:          int64(deductMode),
		ApplyAmount:         applyAmt,
		SuccessAmount:       decimal.Zero,
		FailedAmount:        decimal.Zero,
		RefundedAmount:      decimal.Zero,
		PendingRefundAmount: decimal.Zero,
		MerchantFee:         feeRes.FeeAmount,
		FeeRuleSnapshot:     feeRes.RuleSnapshot,
		ActualDeductAmount:  deductPlan.ActualDeductAmount,
		PayeeReceiveAmount:  deductPlan.PayeeReceiveAmount,
		ChannelCostFee:      channelCostFee,
		AgentCommission:     decimal.Zero,
		ChannelRebate:       decimal.Zero,
		PlatformProfit:      platformProfit,
		PayeeType:           payeeType,
		BankCode:            strings.TrimSpace(in.BankCode),
		BankName:            strings.TrimSpace(in.BankName),
		BankBranch:          strings.TrimSpace(in.BankBranch),
		SwiftBic:            strings.TrimSpace(in.SwiftBic),
		RoutingNo:           strings.TrimSpace(in.RoutingNo),
		PayeeAccount:        storedPayeeAccount,
		PayeeName:           accountName,
		PayeePhone:          resolvedProfile.Phone,
		PayeeEmail:          resolvedProfile.Email,
		IsUnclaimed:         boolToInt64(in.IsUnclaimed),
		ChannelCode:         primary.ChannelCode,
		AccountCode:         primary.AccountCode,
		ChannelProductId:    int64(primary.ProductId),
		FreezeNo:            freezeResp.FreezeNo,
		NotifyUrl:           notifyURL,
		ClientIp:            strings.TrimSpace(in.ClientIp),
		Status:              int64(initStatus),
		PartialRefundMode:   int64(partialMode),
		PartialRefundStatus: int64(statemachine.PartialRefundStatusNone),
		NotifyStatus:        int64(statemachine.NotifyStatusNone),
		ExtraParam:          storedExtraParam,
		Remark:              truncateStr(strings.TrimSpace(in.Remark), 500),
	}

	res, err := l.svcCtx.OrderModel.Insert(l.ctx, order)
	if err != nil {
		// 极低概率并发写库失败时立即解冻刚冻结的资金；若解冻 RPC 恰好抖动失败，落本地 Outbox 补偿事件由后台自愈重试，杜绝资金挂账
		if _, rbErr := l.svcCtx.LedgerRpc.SettlePayout(l.ctx, &ledgerpb.SettlePayoutReq{
			IdempotencyKey: "PAYOUT_ROLLBACK:" + orderNo,
			OrderNo:        orderNo,
			MerchantId:     merchantID,
			Currency:       currency,
			Outcome:        "FINAL_FAIL",
			UnfreezeAmount: deductPlan.ActualDeductAmount.String(),
			SubSeq:         1,
			TraceId:        strings.TrimSpace(in.TraceId),
		}); rbErr != nil {
			l.Errorf("payout insert rollback SettlePayout failed order_no=%s freeze_no=%s (enqueuing outbox compensation): %v", orderNo, freezeResp.FreezeNo, rbErr)
			writePayoutOutbox(l.ctx, l.svcCtx, TopicPayoutFreezeRollback, orderNo, map[string]any{
				"order_no":        orderNo,
				"freeze_no":       freezeResp.FreezeNo,
				"merchant_id":     merchantID,
				"currency":        currency,
				"unfreeze_amount": deductPlan.ActualDeductAmount.String(),
				"trace_id":        strings.TrimSpace(in.TraceId),
			})
		}
		if dup, dupErr := l.svcCtx.OrderModel.FindOneByMerchantIdMerchantOrderNo(l.ctx, int64(merchantID), merchantOrderNo); dupErr == nil && dup != nil {
			return &pb.CreatePayoutOrderResp{Order: orderToPB(dup)}, nil
		}
		return nil, status.Errorf(codes.Internal, "insert payout order failed: %v", err)
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		order.Id = id
	}
	if uErr := l.svcCtx.OrderModel.UpdateUserIdentity(l.ctx, order, memberID, platformUserNo); uErr != nil {
		l.Errorf("payout update user identity failed order_no=%s platform_user_no=%s err=%v", order.OrderNo, platformUserNo, uErr)
	}
	if hErr := l.svcCtx.OrderModel.UpdatePayeeAccountHash(l.ctx, order, accountHash); hErr != nil {
		l.Errorf("payout update payee_account_hash failed order_no=%s err=%v", order.OrderNo, hErr)
	}

	appendOrderLog(l.ctx, l.svcCtx, &model.TPayoutOrderLog{
		OrderNo:      order.OrderNo,
		MerchantId:   order.MerchantId,
		EventType:    int64(statemachine.EventCreate),
		FromStatus:   0,
		ToStatus:     order.Status,
		ChannelCode:  primary.ChannelCode,
		OperatorType: 4, // 商户 API
		TraceId:      strings.TrimSpace(in.TraceId),
		ResultCode:   statemachine.OrderStatusName(initStatus),
		Remark:       fmt.Sprintf("frozen %s (freeze_no=%s), primary=%s/%s", deductPlan.ActualDeductAmount.String(), freezeResp.FreezeNo, primary.ChannelCode, primary.AccountCode),
	})

	// 10. 命中二次确认阈值：落库 t_payout_confirm + 写 Outbox 告警并挂起，暂不派发上游
	if requireConfirm {
		confirmNo := l.svcCtx.IDGen.Next("CF")
		expAt := time.Now().UTC().Add(time.Duration(confirmTimeoutMin) * time.Minute)
		_, cErr := l.svcCtx.ConfirmModel.Insert(l.ctx, &model.TPayoutConfirm{
			ConfirmNo:        confirmNo,
			OrderNo:          order.OrderNo,
			MerchantId:       order.MerchantId,
			MerchantNo:       order.MerchantNo,
			Currency:         order.Currency,
			Amount:           order.ApplyAmount,
			ConfirmReason:    confirmReason,
			AllowedApprovers: confirmApprovers,
			Status:           int64(statemachine.ConfirmStatusPending),
			ExpireAt:         sql.NullTime{Time: expAt, Valid: true},
		})
		if cErr != nil {
			return nil, status.Errorf(codes.Internal, "insert payout confirm record: %v", cErr)
		}
		writePayoutOutbox(l.ctx, l.svcCtx, outbox.TopicPayoutConfirmRequired, order.OrderNo, map[string]any{
			"confirm_no":           confirmNo,
			"order_no":             order.OrderNo,
			"merchant_id":          order.MerchantId,
			"merchant_no":          order.MerchantNo,
			"currency":             order.Currency,
			"apply_amount":         order.ApplyAmount.String(),
			"confirm_reason":       confirmReason,
			"allowed_approvers":    confirmApprovers,
			"expire_at":            expAt.UTC().Format(time.RFC3339),
			"payee_name":           order.PayeeName,
			"payee_account_masked": mask.Secret(order.PayeeAccount),
			"risk_score":           riskScore,
			"risk_eval_no":         riskEvalNo,
			"trace_id":             strings.TrimSpace(in.TraceId),
			"occurred_at":          time.Now().UTC().Format(time.RFC3339Nano),
		})
		pbOrder := orderToPB(order)
		pbOrder.MemberId = memberID
		pbOrder.PlatformUserNo = platformUserNo
		pbOrder.RiskScore = riskScore
		pbOrder.RiskDecision = riskDecision
		pbOrder.RiskEvalNo = riskEvalNo
		return &pb.CreatePayoutOrderResp{
			Order:          pbOrder,
			RequireConfirm: true,
			ConfirmNo:      confirmNo,
		}, nil
	}

	// 11. 正常派发上游代付（支持明确终态失败时安全级联切换备通道，并仅在内存态透传卡号与扩展参数，绝不落库明文 PAN）
	userCtx := &payoutUserContext{
		MemberID:       memberID,
		PlatformUserNo: platformUserNo,
		Profile:        resolvedProfile,
		RawAccountNo:   accountNo,
		RawExtraJSON:   rawExtraParam,
	}
	if err := dispatchPayoutToChannel(l.ctx, l.svcCtx, order, routeResp.Candidates, strings.TrimSpace(in.TraceId), in.T1UnixMs, userCtx); err != nil {
		return nil, err
	}
	pbOrder := orderToPB(order)
	pbOrder.MemberId = memberID
	pbOrder.PlatformUserNo = platformUserNo
	pbOrder.RiskScore = riskScore
	pbOrder.RiskDecision = riskDecision
	pbOrder.RiskEvalNo = riskEvalNo
	return &pb.CreatePayoutOrderResp{
		Order:          pbOrder,
		RequireConfirm: false,
	}, nil
}

// resolvePayoutEndUser 调用 merchant_rpc.ResolveEndUser 将商户用户编号（或收款账号兜底号）映射为平台统一编号（EU），
// 并返回按目标国家校验与补全后的收款人基础资料；离线/单测未配置 MerchantRpc 时退化为本地确定性计算。
func (l *CreatePayoutOrderLogic) resolvePayoutEndUser(
	merchantID uint64,
	memberID string,
	userSource int32,
	countryCode, accountName string,
	in *pb.CreatePayoutOrderReq,
) (string, userprofile.Profile, error) {
	incoming := userprofile.Profile{
		FirstName:   in.PayeeFirstName,
		LastName:    in.PayeeLastName,
		FullName:    accountName,
		Email:       in.PayeeEmail,
		Phone:       in.PayeePhone,
		CountryCode: countryCode,
		State:       in.PayeeState,
		City:        in.PayeeCity,
		Street1:     in.PayeeStreet1,
		PostalCode:  in.PayeePostalCode,
		Birthday:    in.PayeeBirthday,
	}
	if l.svcCtx.MerchantRpc != nil {
		resp, err := l.svcCtx.MerchantRpc.ResolveEndUser(l.ctx, &merchantpb.ResolveEndUserReq{
			MerchantId:     merchantID,
			MerchantUserId: memberID,
			UserSource:     userSource,
			CountryCode:    countryCode,
			FirstName:      in.PayeeFirstName,
			LastName:       in.PayeeLastName,
			FullName:       accountName,
			Email:          in.PayeeEmail,
			Phone:          in.PayeePhone,
			State:          in.PayeeState,
			City:           in.PayeeCity,
			Street1:        in.PayeeStreet1,
			PostalCode:     in.PayeePostalCode,
			Birthday:       in.PayeeBirthday,
		})
		if err != nil {
			return "", userprofile.Profile{}, status.Errorf(codes.Unavailable, "resolve payout end user failed: %v", err)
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

func (l *CreatePayoutOrderLogic) validateMerchantProduct(merchantID, appID uint64, methodCode, countryCode, currency string, amt decimal.Decimal) error {
	var rows []model.TPayoutMerchantProduct
	err := l.svcCtx.DB.QueryRowsCtx(l.ctx, &rows,
		"SELECT `id`,`merchant_id`,`app_id`,`method_code`,`country_code`,`currency`,`min_amount`,`max_amount`,`daily_limit`,`status`,`remark`,`created_at`,`updated_at` FROM `t_payout_merchant_product` WHERE `merchant_id` = ?",
		merchantID,
	)
	if err != nil {
		return status.Errorf(codes.Internal, "query merchant payout products failed: %v", err)
	}
	if len(rows) == 0 {
		return nil
	}
	var best *model.TPayoutMerchantProduct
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
		return status.Errorf(codes.PermissionDenied, "merchant payout product not enabled for %s/%s/%s", methodCode, countryCode, currency)
	}
	if best.Status != 1 {
		return status.Errorf(codes.PermissionDenied, "merchant payout product disabled for %s/%s", methodCode, currency)
	}
	if best.MinAmount.IsPositive() && amt.LessThan(best.MinAmount) {
		return status.Errorf(codes.InvalidArgument, "apply_amount %s below merchant min_amount %s", amt.String(), best.MinAmount.String())
	}
	if best.MaxAmount.IsPositive() && amt.GreaterThan(best.MaxAmount) {
		return status.Errorf(codes.InvalidArgument, "apply_amount %s exceeds merchant max_amount %s", amt.String(), best.MaxAmount.String())
	}
	// 商户日代付总额上限校验（UTC 自然日累计，排除已失败与已取消订单）
	if best.DailyLimit.IsPositive() {
		dayStart := time.Now().UTC().Truncate(24 * time.Hour)
		var usedRaw sql.NullString
		qErr := l.svcCtx.DB.QueryRowCtx(l.ctx, &usedRaw,
			"SELECT COALESCE(SUM(`apply_amount`), 0) FROM `t_payout_order` WHERE `merchant_id` = ? AND `method_code` = ? AND `currency` = ? AND `status` NOT IN (6, 7) AND `created_at` >= ?",
			merchantID, methodCode, currency, dayStart,
		)
		if qErr == nil && usedRaw.Valid {
			if usedAmt, pErr := money.Parse(usedRaw.String); pErr == nil {
				if usedAmt.Add(amt).GreaterThan(best.DailyLimit) {
					return status.Errorf(codes.FailedPrecondition,
						"merchant daily payout limit exceeded: used=%s + current=%s > daily_limit=%s (%s)",
						usedAmt.String(), amt.String(), best.DailyLimit.String(), currency)
				}
			}
		}
	}
	return nil
}

// detectAndActivateBurstHold 检测商户在 burst_window_sec 秒窗口内的代付笔数是否触及短时突发阈值；
// 若命中则自动置位 burst_hold_active=1 并写 Outbox 告警事件，持续拦截后续订单进入二次确认直至人工解除。
func (l *CreatePayoutOrderLogic) detectAndActivateBurstHold(policy *model.TPayoutMerchantPolicy, merchantID uint64) bool {
	if policy == nil || policy.BurstWindowSec <= 0 || policy.BurstCountThreshold <= 0 {
		return false
	}
	since := time.Now().UTC().Add(-time.Duration(policy.BurstWindowSec) * time.Second)
	var cnt int64
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &cnt,
		"SELECT COUNT(1) FROM `t_payout_order` WHERE `merchant_id` = ? AND `status` NOT IN (6, 7) AND `created_at` >= ?",
		merchantID, since,
	); err != nil {
		return false
	}
	// 当前正在创建的这笔加上窗口内已有笔数达到阈值即触发突发挂起
	if cnt+1 < policy.BurstCountThreshold {
		return false
	}
	policy.BurstHoldActive = 1
	_ = l.svcCtx.MerchantPolicyModel.Update(l.ctx, policy)
	writePayoutOutbox(l.ctx, l.svcCtx, "trade.payout.burst_hold_triggered", fmt.Sprintf("M%d", merchantID), map[string]any{
		"policy_id":             policy.Id,
		"merchant_id":           merchantID,
		"currency":              policy.Currency,
		"burst_window_sec":      policy.BurstWindowSec,
		"burst_count_threshold": policy.BurstCountThreshold,
		"observed_count":        cnt + 1,
		"occurred_at":           time.Now().UTC().Format(time.RFC3339Nano),
	})
	return true
}

// queryMerchantPayoutVolumes 查询商户当日（UTC）与当月（UTC）同币种有效代付累计金额，供阶梯计费（TierType=2/3）匹配。
func (l *CreatePayoutOrderLogic) queryMerchantPayoutVolumes(merchantID uint64, currency string) (daily, monthly decimal.Decimal) {
	now := time.Now().UTC()
	dayStart := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	var dayRaw, monthRaw sql.NullString
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &dayRaw,
		"SELECT COALESCE(SUM(`apply_amount`), 0) FROM `t_payout_order` WHERE `merchant_id` = ? AND `currency` = ? AND `status` NOT IN (6, 7) AND `created_at` >= ?",
		merchantID, currency, dayStart,
	); err == nil && dayRaw.Valid {
		if v, pErr := money.Parse(dayRaw.String); pErr == nil {
			daily = v
		}
	}
	if err := l.svcCtx.DB.QueryRowCtx(l.ctx, &monthRaw,
		"SELECT COALESCE(SUM(`apply_amount`), 0) FROM `t_payout_order` WHERE `merchant_id` = ? AND `currency` = ? AND `status` NOT IN (6, 7) AND `created_at` >= ?",
		merchantID, currency, monthStart,
	); err == nil && monthRaw.Valid {
		if v, pErr := money.Parse(monthRaw.String); pErr == nil {
			monthly = v
		}
	}
	return daily, monthly
}

func boolToInt64(b bool) int64 {
	if b {
		return 1
	}
	return 0
}

func (l *CreatePayoutOrderLogic) findMerchantPolicy(merchantID, appID uint64, currency string) *model.TPayoutMerchantPolicy {
	// 按精准度降级查找：(app, currency) -> (app, "") -> (0, currency) -> (0, "")
	lookups := []struct {
		a int64
		c string
	}{
		{int64(appID), currency},
		{int64(appID), ""},
		{0, currency},
		{0, ""},
	}
	for _, lk := range lookups {
		if lk.a > 0 && appID == 0 {
			continue
		}
		if p, err := l.svcCtx.MerchantPolicyModel.FindOneByMerchantIdAppIdCurrency(l.ctx, int64(merchantID), lk.a, lk.c); err == nil && p != nil {
			return p
		}
	}
	return nil
}

func (l *CreatePayoutOrderLogic) checkDuplicatePayee(merchantID uint64, accountNo, accountHash string, isCard bool, amt decimal.Decimal, currency string, intervalSec int64) error {
	since := time.Now().UTC().Add(-time.Duration(intervalSec) * time.Second)
	var cnt int64
	var err error
	if isCard {
		// 卡出款严禁按明文卡号查库，仅使用 SHA-256 摘要索引防重
		err = l.svcCtx.DB.QueryRowCtx(l.ctx, &cnt,
			"SELECT COUNT(1) FROM `t_payout_order` WHERE `merchant_id` = ? AND `payee_account_hash` = ? AND `currency` = ? AND `apply_amount` = ? AND `status` NOT IN (6, 7) AND `created_at` >= ?",
			merchantID, accountHash, currency, amt, since,
		)
	} else {
		// 非卡出款优先走摘要索引，并兼容未回填摘要的历史行
		err = l.svcCtx.DB.QueryRowCtx(l.ctx, &cnt,
			"SELECT COUNT(1) FROM `t_payout_order` WHERE `merchant_id` = ? AND (`payee_account_hash` = ? OR (`payee_account_hash` = '' AND `payee_account` = ?)) AND `currency` = ? AND `apply_amount` = ? AND `status` NOT IN (6, 7) AND `created_at` >= ?",
			merchantID, accountHash, accountNo, currency, amt, since,
		)
	}
	if err == nil && cnt > 0 {
		return status.Errorf(codes.FailedPrecondition, "duplicate payout to same payee %s within %ds", maskPayeeAccountForLog(accountNo, isCard), intervalSec)
	}
	return nil
}

func (l *CreatePayoutOrderLogic) findMerchantWebhook(merchantID, appID uint64) *model.TPayoutMerchantWebhook {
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

func (l *CreatePayoutOrderLogic) estimateChannelCost(channelCode string, accountID, productID uint64, currency string, amt decimal.Decimal) decimal.Decimal {
	resp, err := l.svcCtx.ChannelRpc.EstimateChannelCost(l.ctx, &chpb.EstimateChannelCostReq{
		ChannelCode:      channelCode,
		ChannelAccountId: accountID,
		ChannelProductId: productID,
		BizType:          2,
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
