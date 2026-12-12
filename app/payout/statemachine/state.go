// Package statemachine 定义代付交易域（trade_payout）的纯内存、零 float64 状态机与资金分拆计算：
//   - 严格对齐 sql/trade_payout.sql 中 t_payout_order.status（1~9）状态枚举；
//   - 铁律：UNKNOWN / 超时永不推进为失败或触发解冻；
//   - 铁律：部分成功必须满足 0 < success_amount < apply_amount 且 failed_amount = apply_amount - success_amount。
package statemachine

import (
	"errors"
	"fmt"
	"strings"

	"github.com/shopspring/decimal"

	"trade_go/pkg/money"
)

// 代付主订单状态（对应 t_payout_order.status）。
const (
	OrderStatusPendingConfirm int32 = 1 // 待二次确认 / 人工审核（资金已冻结，尚未派发上游）
	OrderStatusQueued         int32 = 2 // 待出款排队（已冻结，即将派发上游）
	OrderStatusProcessing     int32 = 3 // 出款中 / 上游处理中（含不确定态 UNKNOWN）
	OrderStatusSuccess        int32 = 4 // 全额成功（终态）
	OrderStatusPartialSuccess int32 = 5 // 部分成功（终态，允许后续对未成功差额执行人工退回）
	OrderStatusFailed         int32 = 6 // 全额失败（终态，已解冻退回）
	OrderStatusCanceled       int32 = 7 // 已拒绝 / 已取消（终态，已解冻退回）
	OrderStatusUnclaimed      int32 = 8 // 待收款人领取（H5 Claim Link 模式）
	OrderStatusFreezePending  int32 = 9 // 订单已持久化，等待确认账务冻结结果
)

// 扣款方式（对应 t_payout_order.deduct_mode）。
const (
	DeductModeExternal int32 = 1 // 外扣：商户冻结/扣除 apply + fee，收款人实收 apply
	DeductModeInternal int32 = 2 // 内扣：商户冻结/扣除 apply，收款人实收 apply - fee
)

// 二次确认单状态（对应 t_payout_confirm.status）。
const (
	ConfirmStatusPending  int32 = 1 // 待确认
	ConfirmStatusApproved int32 = 2 // 已通过
	ConfirmStatusRejected int32 = 3 // 已拒绝
	ConfirmStatusTimeout  int32 = 4 // 超时自动取消
)

// 部分成功退回方式与状态（对应 t_payout_order.partial_refund_mode / partial_refund_status）。
const (
	PartialRefundModeNone   int32 = 0 // 无
	PartialRefundModeAuto   int32 = 1 // 渠道自动退回
	PartialRefundModeManual int32 = 2 // 运营人工核实退回

	PartialRefundStatusNone       int32 = 0 // 无
	PartialRefundStatusPending    int32 = 1 // 待处理
	PartialRefundStatusProcessing int32 = 2 // 处理中
	PartialRefundStatusRefunded   int32 = 3 // 已退款
	PartialRefundStatusFailed     int32 = 4 // 退款失败
)

// 商户异步回调状态（对应 t_payout_order.notify_status）。
const (
	NotifyStatusNone      int32 = 0
	NotifyStatusSending   int32 = 1
	NotifyStatusSucceeded int32 = 2
	NotifyStatusFailed    int32 = 3
)

// 代付轨迹事件类型（对应 t_payout_order_log.event_type）。
const (
	EventCreate         int32 = 1 // 下单创建
	EventConfirmReview  int32 = 2 // 二次确认审批
	EventUpstreamSubmit int32 = 3 // 提交上游出款
	EventUpstreamNotify int32 = 4 // 上游异步回调
	EventCronSync       int32 = 5 // 定时同步上游状态
	EventManualSync     int32 = 6 // 运营手动同步状态
	EventPartialRefund  int32 = 7 // 部分成功退回
	EventMerchantNotify int32 = 8 // 商户回调结果回写
	EventManualClose    int32 = 9 // 人工关单/取消
)

// 下单失败阶段（对应 t_payout_create_fail.fail_stage）。
const (
	FailStageReceive       int32 = 1 // 请求接收
	FailStageParamValidate int32 = 2 // 参数校验
	FailStageMerchantCheck int32 = 3 // 商户权限/配置校验
	FailStageBalanceFreeze int32 = 4 // 余额/冻结校验
	FailStageRiskReject    int32 = 5 // 风控/防重复拦截
	FailStageRouteSelect   int32 = 6 // 渠道路由
	FailStageUpstreamCall  int32 = 7 // 上游请求
	FailStageUpstreamParse int32 = 8 // 上游响应解析
	FailStagePersist       int32 = 9 // 平台落库
)

// IsOrderTerminal 判断代付主订单是否已进入不可逆终态。
func IsOrderTerminal(status int32) bool {
	switch status {
	case OrderStatusSuccess, OrderStatusPartialSuccess, OrderStatusFailed, OrderStatusCanceled:
		return true
	default:
		return false
	}
}

// CanTransition 判断代付订单状态流转 from -> to 是否合法。
func CanTransition(from, to int32) bool {
	if from == to {
		return false
	}
	switch from {
	case OrderStatusPendingConfirm:
		return to == OrderStatusQueued || to == OrderStatusCanceled
	case OrderStatusQueued:
		return to == OrderStatusProcessing ||
			to == OrderStatusUnclaimed ||
			to == OrderStatusSuccess ||
			to == OrderStatusPartialSuccess ||
			to == OrderStatusFailed ||
			to == OrderStatusCanceled
	case OrderStatusProcessing:
		return to == OrderStatusUnclaimed ||
			to == OrderStatusSuccess ||
			to == OrderStatusPartialSuccess ||
			to == OrderStatusFailed ||
			to == OrderStatusCanceled
	case OrderStatusUnclaimed:
		return to == OrderStatusProcessing ||
			to == OrderStatusSuccess ||
			to == OrderStatusPartialSuccess ||
			to == OrderStatusFailed ||
			to == OrderStatusCanceled
	default:
		return false
	}
}

// MapChannelStandardStatus 将上游通道归一化标准状态映射为代付主订单状态。
// 资金安全铁律：UNKNOWN 绝不映射为 FAILED 或 CANCELED（返回 0, false 保持原状等待查单核实）。
func MapChannelStandardStatus(stdStatus string) (target int32, actionable bool) {
	switch strings.ToUpper(strings.TrimSpace(stdStatus)) {
	case "PENDING", "PROCESSING":
		return OrderStatusProcessing, true
	case "UNCLAIMED":
		return OrderStatusUnclaimed, true
	case "SUCCESS":
		return OrderStatusSuccess, true
	case "PARTIAL_SUCCESS":
		return OrderStatusPartialSuccess, true
	case "FINAL_FAIL", "FAILED":
		return OrderStatusFailed, true
	case "CANCELED", "CANCELLED":
		return OrderStatusCanceled, true
	default:
		return 0, false
	}
}

// OrderStatusName 返回供商户异步回调与审计日志使用的标准化代付状态名。
func OrderStatusName(status int32) string {
	switch status {
	case OrderStatusPendingConfirm:
		return "PENDING_CONFIRM"
	case OrderStatusQueued:
		return "QUEUED"
	case OrderStatusProcessing:
		return "PROCESSING"
	case OrderStatusSuccess:
		return "SUCCESS"
	case OrderStatusPartialSuccess:
		return "PARTIAL_SUCCESS"
	case OrderStatusFailed:
		return "FAILED"
	case OrderStatusCanceled:
		return "CANCELED"
	case OrderStatusUnclaimed:
		return "UNCLAIMED"
	case OrderStatusFreezePending:
		return "FREEZE_PENDING"
	default:
		return "UNKNOWN"
	}
}

// DeductPlan 描述外扣/内扣模式下的商户应冻结扣款总额与收款人应收金额。
type DeductPlan struct {
	ActualDeductAmount decimal.Decimal // 商户需要冻结与最终扣款的总额
	PayeeReceiveAmount decimal.Decimal // 派发给上游/收款人实际应收金额
}

// ComputeDeductPlan 按外扣（1）或内扣（2）计算商户冻结总额与收款人实收金额（全链路零 float64）。
func ComputeDeductPlan(deductMode int32, applyAmt, feeAmt decimal.Decimal) (DeductPlan, error) {
	if !applyAmt.IsPositive() {
		return DeductPlan{}, errors.New("apply_amount must be positive")
	}
	if feeAmt.IsNegative() {
		return DeductPlan{}, errors.New("merchant_fee cannot be negative")
	}
	applyAmt = money.RoundAmount(applyAmt)
	feeAmt = money.RoundAmount(feeAmt)

	if deductMode == DeductModeInternal {
		payeeAmt := money.RoundAmount(applyAmt.Sub(feeAmt))
		if !payeeAmt.IsPositive() {
			return DeductPlan{}, fmt.Errorf("internal deduct requires apply_amount (%s) > merchant_fee (%s)", applyAmt.String(), feeAmt.String())
		}
		return DeductPlan{
			ActualDeductAmount: applyAmt,
			PayeeReceiveAmount: payeeAmt,
		}, nil
	}
	// 默认外扣：商户冻 apply + fee，收款人足额收到 apply
	return DeductPlan{
		ActualDeductAmount: money.RoundAmount(applyAmt.Add(feeAmt)),
		PayeeReceiveAmount: applyAmt,
	}, nil
}

// PartialSplit 描述代付部分成功时的金额守恒拆分与账务实扣/待退金额。
type PartialSplit struct {
	SuccessAmount  decimal.Decimal // 上游实际出款成功金额
	FailedAmount   decimal.Decimal // 未成功差额（严格满足 payee_receive - success）
	DeductAmount   decimal.Decimal // 本次向 ledger 实扣金额（严格等于 success + fee，确保清算户足额回笼 success、手续费户入账 fee）
	RemainingToRef decimal.Decimal // 冻结池中剩余可退还给商户的差额（= actual_deduct - deduct_amount = failed_amount）
}

// ComputePartialSplit 校验部分成功金额守恒（0 < success < payee_receive）并计算账务实扣与剩余待退金额。
// 无论外扣（actual_deduct=apply+fee, payee_receive=apply）还是内扣（actual_deduct=apply, payee_receive=apply-fee）：
//   - failed_amount = payee_receive - success_amount
//   - deduct_amount = success_amount + fee_amount（ledger 按 principal=deduct-fee=success 入清算户、fee 入平台手续费户）
//   - remaining_to_ref = actual_deduct - deduct_amount = failed_amount（杜绝内扣部分成功每笔净亏手续费的资损）
func ComputePartialSplit(deductMode int32, applyAmt, feeAmt, actualDeduct, successAmt decimal.Decimal) (PartialSplit, error) {
	if !applyAmt.IsPositive() || feeAmt.IsNegative() {
		return PartialSplit{}, fmt.Errorf("invalid partial payout base amounts: apply=%s fee=%s", applyAmt.String(), feeAmt.String())
	}
	applyAmt = money.RoundAmount(applyAmt)
	successAmt = money.RoundAmount(successAmt)
	feeAmt = money.RoundAmount(feeAmt)
	actualDeduct = money.RoundAmount(actualDeduct)

	payeeReceive := applyAmt
	if deductMode == DeductModeInternal {
		payeeReceive = money.RoundAmount(applyAmt.Sub(feeAmt))
	}
	if !payeeReceive.IsPositive() {
		return PartialSplit{}, fmt.Errorf("partial payout requires positive payee_receive_amount (apply=%s fee=%s)", applyAmt.String(), feeAmt.String())
	}
	if !successAmt.IsPositive() || !successAmt.LessThan(payeeReceive) {
		return PartialSplit{}, fmt.Errorf("partial payout requires 0 < success_amount (%s) < payee_receive_amount (%s)", successAmt.String(), payeeReceive.String())
	}

	failedAmt := money.RoundAmount(payeeReceive.Sub(successAmt))
	deductAmt := money.RoundAmount(successAmt.Add(feeAmt))
	if deductAmt.GreaterThan(actualDeduct) {
		deductAmt = actualDeduct
	}
	remain := money.RoundAmount(actualDeduct.Sub(deductAmt))
	if remain.IsNegative() {
		remain = decimal.Zero
	}
	return PartialSplit{
		SuccessAmount:  successAmt,
		FailedAmount:   failedAmt,
		DeductAmount:   deductAmt,
		RemainingToRef: remain,
	}, nil
}
