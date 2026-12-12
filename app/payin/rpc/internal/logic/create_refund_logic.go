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
	"github.com/zeromicro/go-zero/core/stores/sqlx"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	chpb "trade_go/app/channel/rpc/pb"
	ledgerpb "trade_go/app/ledger/rpc/pb"
	notifypb "trade_go/app/notify/rpc/pb"
	"trade_go/app/payin/fee"
	"trade_go/app/payin/model"
	"trade_go/app/payin/rpc/internal/svc"
	"trade_go/app/payin/rpc/pb"
	"trade_go/app/payin/statemachine"
	"trade_go/pkg/idgen"
	"trade_go/pkg/money"
)

// CreateRefundLogic 负责强幂等发起代收全额或部分退款：
// 校验原单成功态与剩余可退额防超退 -> 核算退款处理费 -> 落库退款单 -> 派发 channel-rpc.CreateRefund ->
// 成功后 CAS 累加已退金额 + 调 ledger-rpc.DeductForDispute 扣款（不足转待补扣）+ 写时间轴与商户回调。
type CreateRefundLogic struct {
	ctx    context.Context
	svcCtx *svc.ServiceContext
	logx.Logger
}

// NewCreateRefundLogic 创建代收退款处理器。
func NewCreateRefundLogic(ctx context.Context, svcCtx *svc.ServiceContext) *CreateRefundLogic {
	return &CreateRefundLogic{
		ctx:    ctx,
		svcCtx: svcCtx,
		Logger: logx.WithContext(ctx),
	}
}

// CreateRefund 执行幂等代收退款与账务扣减闭环。
func (l *CreateRefundLogic) CreateRefund(in *pb.CreateRefundReq) (*pb.CreateRefundResp, error) {
	orderNo := strings.TrimSpace(in.OrderNo)
	idemKey := strings.TrimSpace(in.IdempotentKey)
	if orderNo == "" || idemKey == "" {
		return nil, status.Error(codes.InvalidArgument, "order_no and idempotent_key are required")
	}
	refundAmt, err := money.Parse(in.RefundAmount)
	if err != nil || !refundAmt.IsPositive() {
		return nil, status.Error(codes.InvalidArgument, "refund_amount must be a positive decimal")
	}
	refundAmt = money.RoundAmount(refundAmt)

	// 1. 幂等校验：相同 idempotent_key 已创建过退款单时直接返回原状态
	if existing, err := l.svcCtx.RefundModel.FindOneByIdempotentKey(l.ctx, idemKey); err == nil && existing != nil {
		return &pb.CreateRefundResp{
			RefundNo:        existing.RefundNo,
			Status:          int32(existing.Status),
			DeductStatus:    int32(existing.DeductStatus),
			RefundFee:       existing.RefundFee.String(),
			LedgerJournalNo: existing.LedgerJournalNo,
			PendingDeductNo: existing.PendingDeductNo,
		}, nil
	} else if err != nil && !errors.Is(err, model.ErrNotFound) {
		return nil, status.Errorf(codes.Internal, "check existing refund: %v", err)
	}

	// 2. 校验原代收订单存在、已成功且剩余可退余额充足（防超退）
	order, err := l.svcCtx.OrderModel.FindOneByOrderNo(l.ctx, orderNo)
	if err != nil {
		if errors.Is(err, model.ErrNotFound) {
			return nil, status.Error(codes.NotFound, "original payin order not found")
		}
		return nil, status.Errorf(codes.Internal, "query original payin order: %v", err)
	}
	if int32(order.Status) != statemachine.OrderStatusSuccess {
		return nil, status.Errorf(codes.FailedPrecondition, "cannot refund payin order in status %d", order.Status)
	}
	paidBase := order.ActualPaidAmount
	if !paidBase.IsPositive() {
		paidBase = order.Amount
	}
	remaining := money.RoundAmount(paidBase.Sub(order.RefundedAmount))
	if refundAmt.GreaterThan(remaining) {
		return nil, status.Errorf(codes.FailedPrecondition, "refund_amount %s exceeds remaining refundable %s", refundAmt.String(), remaining.String())
	}

	// 3. 核算退款处理费（fee_scene = 3）
	refundFee := decimal.Zero
	if rules, err := loadActiveFeeRules(l.ctx, l.svcCtx, fee.SceneRefundFee); err == nil {
		res := fee.Calculate(fee.CalcInput{
			FeeScene:     fee.SceneRefundFee,
			MerchantID:   uint64(order.MerchantId),
			AppID:        uint64(order.AppId),
			BusinessType: order.BusinessType,
			MethodCode:   order.MethodCode,
			CountryCode:  order.CountryCode,
			Currency:     order.Currency,
			ChannelCode:  order.ChannelCode,
			Amount:       refundAmt,
		}, rules)
		if res.Matched {
			refundFee = res.FeeAmount
		}
	}
	deductTotal := money.RoundAmount(refundAmt.Add(refundFee))

	// 4. 在原订单行锁（SELECT ... FOR UPDATE）事务保护下复核幂等与在途+已完成累计退款额，同事务落库退款单杜绝并发超退（TOCTOU）
	refundNo := l.svcCtx.IDGen.Next(idgen.PrefixRefund)
	reasonCode := int64(in.ReasonType)
	if reasonCode <= 0 {
		reasonCode = 3 // 默认：商户与消费者协商退款
	}
	opType := int64(in.OperatorType)
	if opType <= 0 {
		opType = 2 // 运营人工
	}

	ref := &model.TPayinRefund{
		RefundNo:             refundNo,
		IdempotentKey:        idemKey,
		OrderNo:              order.OrderNo,
		MerchantId:           order.MerchantId,
		MerchantNo:           order.MerchantNo,
		MerchantOrderNo:      order.MerchantOrderNo,
		MerchantRefundNo:     strings.TrimSpace(in.MerchantRefundNo),
		ChannelCode:          order.ChannelCode,
		MethodCode:           order.MethodCode,
		Currency:             order.Currency,
		OrderAmount:          paidBase,
		RefundAmount:         refundAmt,
		RefundFee:            refundFee,
		ChannelRefundCost:    decimal.Zero,
		MerchantDeductAmount: deductTotal,
		ReasonCode:           reasonCode,
		ReasonDetail:         truncateStr(strings.TrimSpace(in.ReasonDetail), 500),
		SourcePreDisputeNo:   truncateStr(strings.TrimSpace(in.SourcePreDisputeNo), 64),
		Status:               int64(statemachine.RefundStatusPending),
		DeductStatus:         int64(statemachine.DeductStatusPending),
		OperatorType:         opType,
		OperatorId:           int64(in.OperatorId),
	}

	var dupRefundID int64
	err = l.svcCtx.DB.TransactCtx(l.ctx, func(ctx context.Context, session sqlx.Session) error {
		// 锁住原代收订单行，使同一笔订单的并发部分退款在数据库层串行化校验剩余额度
		var locked struct {
			Status           int64           `db:"status"`
			Amount           decimal.Decimal `db:"amount"`
			ActualPaidAmount decimal.Decimal `db:"actual_paid_amount"`
			RefundedAmount   decimal.Decimal `db:"refunded_amount"`
		}
		if qErr := session.QueryRowCtx(ctx, &locked,
			"SELECT `status`, `amount`, `actual_paid_amount`, `refunded_amount` FROM `t_payin_order` WHERE `order_no` = ? FOR UPDATE",
			order.OrderNo,
		); qErr != nil {
			if errors.Is(qErr, sqlx.ErrNotFound) {
				return status.Error(codes.NotFound, "original payin order not found")
			}
			return status.Errorf(codes.Internal, "lock original payin order: %v", qErr)
		}
		if int32(locked.Status) != statemachine.OrderStatusSuccess {
			return status.Errorf(codes.FailedPrecondition, "cannot refund payin order in status %d", locked.Status)
		}

		// 事务内复查幂等键，防止等待行锁期间相同 idempotent_key 已被另一并发请求落库
		var existingID int64
		if idErr := session.QueryRowCtx(ctx, &existingID,
			"SELECT `id` FROM `t_payin_refund` WHERE `idempotent_key` = ? LIMIT 1",
			idemKey,
		); idErr == nil && existingID > 0 {
			dupRefundID = existingID
			return nil
		} else if idErr != nil && !errors.Is(idErr, sqlx.ErrNotFound) {
			return status.Errorf(codes.Internal, "recheck refund idempotent key: %v", idErr)
		}

		// 汇总该订单全部未失败退款单（status IN (1:待处理, 2:退款中, 3:退款成功)）以计入在途冻结额度
		var sumRow struct {
			Total decimal.Decimal `db:"total"`
		}
		if sErr := session.QueryRowCtx(ctx, &sumRow,
			"SELECT COALESCE(SUM(`refund_amount`), 0) AS `total` FROM `t_payin_refund` WHERE `order_no` = ? AND `status` IN (1, 2, 3)",
			order.OrderNo,
		); sErr != nil {
			return status.Errorf(codes.Internal, "sum reserved payin refunds: %v", sErr)
		}
		reservedSum := sumRow.Total
		lockedPaidBase := locked.ActualPaidAmount
		if !lockedPaidBase.IsPositive() {
			lockedPaidBase = locked.Amount
		}
		effectiveReserved := reservedSum
		if locked.RefundedAmount.GreaterThan(effectiveReserved) {
			effectiveReserved = locked.RefundedAmount
		}
		lockedRemaining := money.RoundAmount(lockedPaidBase.Sub(effectiveReserved))
		if refundAmt.GreaterThan(lockedRemaining) {
			return status.Errorf(codes.FailedPrecondition, "refund_amount %s exceeds remaining refundable %s (including in-flight refunds)", refundAmt.String(), lockedRemaining.String())
		}

		ref.OrderAmount = lockedPaidBase
		res, insErr := l.svcCtx.RefundModel.InsertTx(ctx, session, ref)
		if insErr != nil {
			return status.Errorf(codes.Internal, "insert payin refund: %v", insErr)
		}
		if id, idErr := res.LastInsertId(); idErr == nil {
			ref.Id = id
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	if dupRefundID > 0 {
		existing, fErr := l.svcCtx.RefundModel.FindOne(l.ctx, dupRefundID)
		if fErr != nil {
			return nil, status.Errorf(codes.Internal, "load existing concurrent refund: %v", fErr)
		}
		return &pb.CreateRefundResp{
			RefundNo:        existing.RefundNo,
			Status:          int32(existing.Status),
			DeductStatus:    int32(existing.DeductStatus),
			RefundFee:       existing.RefundFee.String(),
			LedgerJournalNo: existing.LedgerJournalNo,
			PendingDeductNo: existing.PendingDeductNo,
		}, nil
	}
	// 事务提交后主动淘汰负缓存，避免后续按 idempotent_key/refund_no 查询命中旧 ErrNotFound 缓存
	_ = l.svcCtx.RefundModel.EvictCache(l.ctx, ref.Id, ref.IdempotentKey, ref.RefundNo)
	l.appendTimeline(ref, "CREATE", "INIT", "PENDING", opType, int64(in.OperatorId), "refund created and dispatched to channel")

	// 5. 派发上游退款（channel-rpc.CreateRefund）
	chResp, chErr := l.svcCtx.ChannelRpc.CreateRefund(l.ctx, &chpb.CreateRefundReq{
		TraceId:        strings.TrimSpace(in.TraceId),
		RefundNo:       refundNo,
		OrderNo:        order.OrderNo,
		ChannelOrderNo: order.ChannelOrderNo,
		ChannelCode:    order.ChannelCode,
		AccountCode:    order.AccountCode,
		Currency:       order.Currency,
		MinorUnit:      0, // 传 0 交由 channel-rpc 按 t_currency 解析真实精度（兼容 JPY=0 / KWD=3）
		Amount:         refundAmt.String(),
		Reason:         ref.ReasonDetail,
	})
	if chErr != nil {
		// 上游调用异常保持 PENDING 等待后续查单，绝不直接判失败
		ref.FailReason = truncateStr(chErr.Error(), 500)
		_ = l.svcCtx.RefundModel.Update(l.ctx, ref)
		return &pb.CreateRefundResp{
			RefundNo:     refundNo,
			Status:       int32(ref.Status),
			DeductStatus: int32(ref.DeductStatus),
			RefundFee:    ref.RefundFee.String(),
		}, nil
	}

	_, err = finalizeRefundOutcome(l.ctx, l.svcCtx, ref, order, chResp.StandardStatus, chResp.ChannelRefundNo,
		firstNonEmpty(chResp.RawMessage, chResp.RawCode), strings.TrimSpace(in.TraceId), int64(in.OperatorId))
	if err != nil {
		return nil, err
	}

	return &pb.CreateRefundResp{
		RefundNo:        ref.RefundNo,
		Status:          int32(ref.Status),
		DeductStatus:    int32(ref.DeductStatus),
		RefundFee:       ref.RefundFee.String(),
		LedgerJournalNo: ref.LedgerJournalNo,
		PendingDeductNo: ref.PendingDeductNo,
	}, nil
}

// finalizeRefundOutcome 统一处理代收退款同步返回或异步回调终态推进（原子防超退 + ledger 扣款 + 时间轴 + Outbox + 商户回调）。
func finalizeRefundOutcome(ctx context.Context, svcCtx *svc.ServiceContext, ref *model.TPayinRefund, order *model.TPayinOrder, stdStatus, chRefundNo, failReason, traceID string, operatorID int64) (bool, error) {
	if chRefundNo != "" {
		ref.ChannelRefundNo = chRefundNo
	}
	std := strings.ToUpper(strings.TrimSpace(stdStatus))

	// 若已成功且已扣款则幂等返回
	if int32(ref.Status) == statemachine.RefundStatusSuccess &&
		(int32(ref.DeductStatus) == statemachine.DeductStatusDeducted || int32(ref.DeductStatus) == statemachine.DeductStatusPendingMakeup) {
		return false, nil
	}
	if int32(ref.Status) == statemachine.RefundStatusFailed {
		return false, nil
	}

	switch std {
	case "SUCCESS":
		transitioned := false
		if int32(ref.Status) != statemachine.RefundStatusSuccess {
			// 先通过数据库 CAS（status IN (1,2) -> 3）原子抢占退款单终态，防止并发回调重复累加原单 refunded_amount
			claimRef := *ref
			claimRef.Status = int64(statemachine.RefundStatusSuccess)
			claimRef.CompletedAt = sql.NullTime{Time: time.Now().UTC(), Valid: true}
			claimed, claimErr := svcCtx.RefundModel.ClaimTerminalCAS(ctx, &claimRef, int64(statemachine.RefundStatusSuccess))
			if claimErr != nil {
				return false, status.Errorf(codes.Internal, "claim refund terminal status cas: %v", claimErr)
			}
			if claimed {
				ok, casErr := svcCtx.OrderModel.IncrementRefundedAmountCAS(ctx, order, ref.RefundAmount)
				if casErr != nil || !ok {
					// 极端并发下原单已退金额超限：回退该退款单为失败终态并报错
					claimRef.Status = int64(statemachine.RefundStatusFailed)
					claimRef.FailReason = "concurrent refund exceeded refundable amount"
					_ = svcCtx.RefundModel.Update(ctx, &claimRef)
					*ref = claimRef
					return false, status.Error(codes.FailedPrecondition, claimRef.FailReason)
				}
				*ref = claimRef
				transitioned = true
			} else {
				// 并发下已被其他协程推进：重载最新状态，避免重复累加原单已退金额
				if latest, fErr := svcCtx.RefundModel.FindOne(ctx, ref.Id); fErr == nil && latest != nil {
					*ref = *latest
				}
				if int32(ref.Status) != statemachine.RefundStatusSuccess {
					return false, nil
				}
			}
		}

		// 调用 ledger-rpc.DeductForDispute 扣减商户退款本金 + 处理费（余额不足自动转入待补扣队列）
		if svcCtx.LedgerRpc != nil &&
			int32(ref.DeductStatus) != statemachine.DeductStatusDeducted &&
			int32(ref.DeductStatus) != statemachine.DeductStatusPendingMakeup {
			deductResp, dErr := svcCtx.LedgerRpc.DeductForDispute(ctx, &ledgerpb.DeductForDisputeReq{
				IdempotencyKey:     "REFUND_DEDUCT:" + ref.RefundNo,
				SourceType:         1, // 1: 退款本金（含 fee_amount）
				BizNo:              ref.RefundNo,
				MerchantId:         uint64(order.MerchantId),
				Currency:           order.Currency,
				Amount:             ref.RefundAmount.String(),
				FeeAmount:          ref.RefundFee.String(),
				AllowPendingDeduct: true,
				TraceId:            traceID,
			})
			if dErr != nil {
				ref.DeductStatus = int64(statemachine.DeductStatusFailed)
				ref.FailReason = truncateStr("ledger deduct failed: "+dErr.Error(), 500)
				_ = svcCtx.RefundModel.Update(ctx, ref)
				return transitioned, status.Errorf(codes.Unavailable, "ledger DeductForDispute failed (retry required): %v", dErr)
			}
			ref.LedgerJournalNo = deductResp.JournalNo
			ref.PendingDeductNo = deductResp.PendingDeductNo
			if deductResp.PendingDeductNo != "" {
				ref.DeductStatus = int64(statemachine.DeductStatusPendingMakeup)
			} else {
				ref.DeductStatus = int64(statemachine.DeductStatusDeducted)
			}
		}
		_ = svcCtx.RefundModel.Update(ctx, ref)
		insertRefundTimeline(ctx, svcCtx, ref, "REFUND", "PENDING", "SUCCESS", 3, operatorID,
			fmt.Sprintf("channel_refund_no=%s journal=%s pending_deduct=%s", ref.ChannelRefundNo, ref.LedgerJournalNo, ref.PendingDeductNo))
		// 若由预拒付触发，退款异步成功后自动回写预拒付案件为已解决（止损闭环）
		syncPreDisputeOnRefundOutcome(ctx, svcCtx, ref, true, "", operatorID)

		if transitioned {
			writePayinOutbox(ctx, svcCtx, "trade.payin.refund_succeeded", ref.RefundNo, map[string]any{
				"refund_no":         ref.RefundNo,
				"order_no":          order.OrderNo,
				"merchant_id":       order.MerchantId,
				"merchant_no":       order.MerchantNo,
				"channel_code":      order.ChannelCode,
				"account_code":      order.AccountCode,
				"method_code":       order.MethodCode,
				"country_code":      order.CountryCode,
				"currency":          order.Currency,
				"refund_amount":     ref.RefundAmount.String(),
				"refund_fee":        ref.RefundFee.String(),
				"ledger_journal":    ref.LedgerJournalNo,
				"ledger_journal_no": ref.LedgerJournalNo,
				"pending_deduct":    ref.PendingDeductNo,
				"pending_deduct_no": ref.PendingDeductNo,
				"trace_id":          traceID,
				"occurred_at":       time.Now().UTC().Format(time.RFC3339Nano),
			})
		}
		if svcCtx.NotifyRpc != nil && strings.TrimSpace(order.NotifyUrl) != "" {
			payload, _ := json.Marshal(map[string]any{
				"event_type":         "REFUND_SUCCESS",
				"refund_no":          ref.RefundNo,
				"order_no":           order.OrderNo,
				"merchant_order_no":  order.MerchantOrderNo,
				"merchant_refund_no": ref.MerchantRefundNo,
				"currency":           order.Currency,
				"refund_amount":      ref.RefundAmount.String(),
				"refund_fee":         ref.RefundFee.String(),
				"status":             "SUCCESS",
			})
			_, _ = svcCtx.NotifyRpc.EnqueueWebhook(ctx, &notifypb.EnqueueWebhookReq{
				TraceId:         traceID,
				BizType:         3, // 3: 退款
				EventType:       "REFUND_SUCCESS",
				OrderNo:         ref.RefundNo,
				MerchantOrderNo: order.MerchantOrderNo,
				MerchantId:      uint64(order.MerchantId),
				AppId:           uint64(order.AppId),
				NotifyUrl:       order.NotifyUrl,
				SignType:        "HMAC-SHA256",
				PayloadJson:     string(payload),
			})
		}
		return transitioned, nil
	case "FINAL_FAIL", "FAILED":
		claimRef := *ref
		claimRef.Status = int64(statemachine.RefundStatusFailed)
		claimRef.DeductStatus = int64(statemachine.DeductStatusNone)
		claimRef.FailReason = truncateStr(firstNonEmpty(failReason, "channel rejected refund"), 500)
		claimed, claimErr := svcCtx.RefundModel.ClaimTerminalCAS(ctx, &claimRef, int64(statemachine.RefundStatusFailed))
		if claimErr != nil {
			return false, status.Errorf(codes.Internal, "claim refund failed status cas: %v", claimErr)
		}
		if !claimed {
			return false, nil
		}
		*ref = claimRef
		insertRefundTimeline(ctx, svcCtx, ref, "STATUS_CHANGE", "PENDING", "FAILED", 3, operatorID, ref.FailReason)
		// 若由预拒付触发，退款异步失败后自动回写预拒付案件为 REFUND_FAILED 提醒运营人工介入
		syncPreDisputeOnRefundOutcome(ctx, svcCtx, ref, false, ref.FailReason, operatorID)
		// 退款失败同样向商户入队异步通知（REFUND_FAIL）
		if svcCtx.NotifyRpc != nil && order != nil && strings.TrimSpace(order.NotifyUrl) != "" {
			payload, _ := json.Marshal(map[string]any{
				"event_type":         "REFUND_FAIL",
				"refund_no":          ref.RefundNo,
				"order_no":           order.OrderNo,
				"merchant_order_no":  order.MerchantOrderNo,
				"merchant_refund_no": ref.MerchantRefundNo,
				"currency":           order.Currency,
				"refund_amount":      ref.RefundAmount.String(),
				"fail_reason":        ref.FailReason,
				"status":             "FAILED",
			})
			_, _ = svcCtx.NotifyRpc.EnqueueWebhook(ctx, &notifypb.EnqueueWebhookReq{
				TraceId:         traceID,
				BizType:         3, // 3: 退款
				EventType:       "REFUND_FAIL",
				OrderNo:         ref.RefundNo,
				MerchantOrderNo: order.MerchantOrderNo,
				MerchantId:      uint64(order.MerchantId),
				AppId:           uint64(order.AppId),
				NotifyUrl:       order.NotifyUrl,
				SignType:        "HMAC-SHA256",
				PayloadJson:     string(payload),
			})
		}
		return true, nil
	default:
		// PENDING / REFUNDING 保持退款中等待查单或回调
		if (std == "PENDING" || std == "REFUNDING" || std == "PROCESSING") && int32(ref.Status) == statemachine.RefundStatusInit {
			ref.Status = int64(statemachine.RefundStatusPending)
		}
		_ = svcCtx.RefundModel.Update(ctx, ref)
		return false, nil
	}
}

// syncPreDisputeOnRefundOutcome 当退款异步推进至终态（成功或失败）时，自动回写关联预拒付单的状态与时间轴，
// 避免预拒付案件长期滞留在「自动退款中(AUTO_REFUNDING)」。
func syncPreDisputeOnRefundOutcome(ctx context.Context, svcCtx *svc.ServiceContext, ref *model.TPayinRefund, succeeded bool, failReason string, operatorID int64) {
	if svcCtx == nil || svcCtx.PreDisputeModel == nil || ref == nil {
		return
	}
	preNo := strings.TrimSpace(ref.SourcePreDisputeNo)
	if preNo == "" {
		return
	}
	rec, err := svcCtx.PreDisputeModel.FindOneByPreDisputeNo(ctx, preNo)
	if err != nil || rec == nil {
		return
	}
	// 仅对尚未进入已解决/已转正式拒付/已关闭的预拒付案件执行回写
	curStatus := int32(rec.Status)
	if curStatus == statemachine.PreDisputeStatusResolved ||
		curStatus == statemachine.PreDisputeStatusConvertedDispute ||
		curStatus == statemachine.PreDisputeStatusClosed {
		return
	}
	before := preDisputeStatusName(rec.Status)
	rec.RefundNo = ref.RefundNo
	rec.RefundAmount = ref.RefundAmount
	if succeeded {
		rec.RefundStatus = int64(statemachine.PreDisputeRefundSuccess)
		rec.RefundFailReason = ""
		rec.Status = int64(statemachine.PreDisputeStatusResolved)
		rec.ResolvedAt = sql.NullTime{Time: time.Now().UTC(), Valid: true}
	} else {
		rec.RefundStatus = int64(statemachine.PreDisputeRefundFailed)
		rec.RefundFailReason = truncateStr(firstNonEmpty(failReason, "async refund failed"), 500)
		rec.Status = int64(statemachine.PreDisputeStatusRefundFailed)
	}
	if uErr := svcCtx.PreDisputeModel.Update(ctx, rec); uErr != nil {
		logx.WithContext(ctx).Errorf("sync pre-dispute %s on refund %s failed: %v", preNo, ref.RefundNo, uErr)
		return
	}
	detail := fmt.Sprintf("async refund %s succeeded (amount=%s)", ref.RefundNo, ref.RefundAmount.String())
	if !succeeded {
		detail = fmt.Sprintf("async refund %s failed: %s", ref.RefundNo, rec.RefundFailReason)
	}
	insertCaseTimeline(ctx, svcCtx, statemachine.CaseTypePreDispute, rec.PreDisputeNo, rec.OrderNo, rec.MerchantId,
		"REFUND", before, preDisputeStatusName(rec.Status), 3, operatorID, detail)
}

func (l *CreateRefundLogic) appendTimeline(ref *model.TPayinRefund, action, before, after string, triggerSource, operatorID int64, detail string) {
	insertRefundTimeline(l.ctx, l.svcCtx, ref, action, before, after, triggerSource, operatorID, detail)
}

func insertRefundTimeline(ctx context.Context, svcCtx *svc.ServiceContext, ref *model.TPayinRefund, action, before, after string, triggerSource, operatorID int64, detail string) {
	_, _ = svcCtx.CaseTimelineModel.Insert(ctx, &model.TPayinCaseTimeline{
		CaseType:      1, // 1: 退款
		CaseNo:        ref.RefundNo,
		OrderNo:       ref.OrderNo,
		MerchantId:    ref.MerchantId,
		Action:        action,
		BeforeStatus:  before,
		AfterStatus:   after,
		TriggerSource: triggerSource,
		OperatorId:    operatorID,
		Detail:        truncateStr(detail, 1000),
	})
}
