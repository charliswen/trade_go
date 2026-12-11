// Package statemachine 定义代收交易域（trade_payin）的纯内存、确定性状态机与常量枚举，
// 严格对齐 sql/trade_payin.sql 中 t_payin_order / t_payin_refund 的状态码语义，严禁非法跨态或回退。
package statemachine

import "strings"

// 代收主订单状态（对应 t_payin_order.status）。
const (
	OrderStatusInit         int32 = 1 // 初始化（已落库，尚未获得上游明确受理）
	OrderStatusPending      int32 = 2 // 支付中 / 待 3DS / 待消费者付款
	OrderStatusAuthorized   int32 = 3 // 预授权成功待请款
	OrderStatusSuccess      int32 = 4 // 交易成功（终态，允许后续退款/拒付）
	OrderStatusFailed       int32 = 5 // 交易失败（终态）
	OrderStatusClosed       int32 = 6 // 已关闭 / 超时关单（终态）
	OrderStatusRiskRejected int32 = 7 // 风控拒绝（终态）
	OrderStatusVoided       int32 = 8 // 预授权已撤销（终态）
)

// 账务入账状态（对应 t_payin_order.ledger_status）。
const (
	LedgerStatusUncredited int32 = 0 // 未入账
	LedgerStatusCredited   int32 = 1 // 已入账
	LedgerStatusReversed   int32 = 2 // 已部分/全额冲销
)

// 商户异步回调状态（对应 t_payin_order.notify_status）。
const (
	NotifyStatusNone      int32 = 0 // 未通知
	NotifyStatusSending   int32 = 1 // 通知中 / 已入队
	NotifyStatusSucceeded int32 = 2 // 通知成功
	NotifyStatusFailed    int32 = 3 // 通知失败（死信）
)

// 订单轨迹事件类型（对应 t_payin_order_log.event_type）。
const (
	EventCreate         int32 = 1 // 下单创建
	EventUpstreamSubmit int32 = 2 // 上游提交响应
	EventUpstreamNotify int32 = 3 // 上游异步回调
	EventCronSync       int32 = 4 // 定时同步上游状态
	EventManualSync     int32 = 5 // 运营手动同步状态
	EventCloseOrder     int32 = 6 // 超时/人工关单
	EventMerchantNotify int32 = 7 // 商户回调结果回写
	EventPreauthAction  int32 = 8 // 预授权请款/撤销
)

// 代收退款单状态（对应 t_payin_refund.status）。
const (
	RefundStatusInit    int32 = 1 // 待处理
	RefundStatusPending int32 = 2 // 退款中
	RefundStatusSuccess int32 = 3 // 退款成功
	RefundStatusFailed  int32 = 4 // 退款失败
)

// 售后扣款状态（对应 t_payin_refund / t_payin_pre_dispute / t_payin_dispute 的 deduct_status）。
const (
	DeductStatusNone          int32 = 0 // 无需扣款
	DeductStatusPending       int32 = 1 // 待扣款
	DeductStatusProcessing    int32 = 2 // 扣款中
	DeductStatusDeducted      int32 = 3 // 已扣款
	DeductStatusFailed        int32 = 4 // 扣款失败
	DeductStatusPendingMakeup int32 = 5 // 余额不足待补扣
	DeductStatusReversed      int32 = 6 // 胜诉已退回
)

// 售后案件类型（对应 t_payin_case_timeline.case_type）。
const (
	CaseTypeRefund     int32 = 1 // 退款
	CaseTypePreDispute int32 = 2 // 预拒付
	CaseTypeDispute    int32 = 3 // 正式拒付
)

// 拒付/预拒付原单匹配状态（对应 match_status）。
const (
	MatchStatusAuto          int32 = 1 // 自动已匹配
	MatchStatusManualPending int32 = 2 // 待人工匹配（未匹配不得自动扣费）
	MatchStatusManualMatched int32 = 3 // 人工已匹配
)

// 预拒付案件状态（对应 t_payin_pre_dispute.status）。
const (
	PreDisputeStatusPending          int32 = 1 // 待处理
	PreDisputeStatusAutoRefunding    int32 = 2 // 自动退款中
	PreDisputeStatusRefundFailed     int32 = 3 // 退款失败待跟进
	PreDisputeStatusResolved         int32 = 4 // 已解决（不计拒付率）
	PreDisputeStatusConvertedDispute int32 = 5 // 已转正式拒付
	PreDisputeStatusClosed           int32 = 6 // 已关闭
)

// 预拒付联动退款状态（对应 t_payin_pre_dispute.refund_status）。
const (
	PreDisputeRefundNone    int32 = 0 // 未发起
	PreDisputeRefundPending int32 = 1 // 退款中
	PreDisputeRefundSuccess int32 = 2 // 退款成功
	PreDisputeRefundFailed  int32 = 3 // 退款失败
)

// 正式拒付案件状态（对应 t_payin_dispute.status）。
const (
	DisputeStatusPending      int32 = 1 // 待处理
	DisputeStatusRepresenting int32 = 2 // 举证抗辩中
	DisputeStatusWon          int32 = 3 // 胜诉
	DisputeStatusLost         int32 = 4 // 败诉
	DisputeStatusAccepted     int32 = 5 // 商户接受/不抗辩
	DisputeStatusWithdrawn    int32 = 6 // 已撤销
)

// 正式拒付举证状态（对应 t_payin_dispute.evidence_status）。
const (
	EvidenceStatusUnsupported int32 = 0 // 不支持/无需
	EvidenceStatusPending     int32 = 1 // 待提交
	EvidenceStatusSubmitted   int32 = 2 // 已提交
	EvidenceStatusOverdue     int32 = 3 // 已逾期
)

// 下单失败阶段（对应 t_payin_create_fail.fail_stage）。
const (
	FailStageReceive       int32 = 1 // 请求接收
	FailStageParamValidate int32 = 2 // 参数校验
	FailStageMerchantCheck int32 = 3 // 商户权限/配置校验
	FailStageRiskReject    int32 = 4 // 风控拦截
	FailStageRouteSelect   int32 = 5 // 渠道路由
	FailStageUpstreamCall  int32 = 6 // 上游请求
	FailStageUpstreamParse int32 = 7 // 上游响应解析
	FailStagePersist       int32 = 8 // 平台落库
)

// IsOrderTerminal 判断代收主订单是否已处于不可逆终态。
func IsOrderTerminal(status int32) bool {
	switch status {
	case OrderStatusSuccess, OrderStatusFailed, OrderStatusClosed, OrderStatusRiskRejected, OrderStatusVoided:
		return true
	default:
		return false
	}
}

// CanTransition 判断代收订单状态流转 from -> to 是否合法。
// 资金安全铁律：
//   - 已成功/已失败/已关闭/风控拒绝/已撤销均不可逆向变更；
//   - 仅允许从 INIT/PENDING 推进至最终结果，或从 AUTHORIZED 请款成功/撤销。
func CanTransition(from, to int32) bool {
	if from == to {
		return false
	}
	switch from {
	case OrderStatusInit:
		return to == OrderStatusPending ||
			to == OrderStatusAuthorized ||
			to == OrderStatusSuccess ||
			to == OrderStatusFailed ||
			to == OrderStatusClosed ||
			to == OrderStatusRiskRejected
	case OrderStatusPending:
		return to == OrderStatusAuthorized ||
			to == OrderStatusSuccess ||
			to == OrderStatusFailed ||
			to == OrderStatusClosed
	case OrderStatusAuthorized:
		return to == OrderStatusSuccess ||
			to == OrderStatusVoided ||
			to == OrderStatusFailed
	default:
		return false
	}
}

// MapChannelStandardStatus 将上游通道归一化标准状态（PENDING/SUCCESS/FINAL_FAIL/AUTHORIZED/VOIDED/UNKNOWN）
// 映射为代收主订单目标状态。
// 注意：UNKNOWN 绝不映射为 FAILED（返回 0, false 表示保持原状等待后续查单核实）。
func MapChannelStandardStatus(stdStatus string) (target int32, actionable bool) {
	switch strings.ToUpper(strings.TrimSpace(stdStatus)) {
	case "PENDING", "PROCESSING":
		return OrderStatusPending, true
	case "AUTHORIZED", "PREAUTH_SUCCESS":
		return OrderStatusAuthorized, true
	case "SUCCESS", "CAPTURED":
		return OrderStatusSuccess, true
	case "FINAL_FAIL", "FAILED":
		return OrderStatusFailed, true
	case "CLOSED", "EXPIRED", "CANCELED", "CANCELLED":
		return OrderStatusClosed, true
	case "VOIDED":
		return OrderStatusVoided, true
	default:
		// UNKNOWN 或无法识别状态一律不推进终态，防止误判丢单或误关单
		return 0, false
	}
}

// OrderStatusName 返回供商户异步回调报文与日志使用的标准状态名称。
func OrderStatusName(status int32) string {
	switch status {
	case OrderStatusInit:
		return "INIT"
	case OrderStatusPending:
		return "PENDING"
	case OrderStatusAuthorized:
		return "AUTHORIZED"
	case OrderStatusSuccess:
		return "SUCCESS"
	case OrderStatusFailed:
		return "FAILED"
	case OrderStatusClosed:
		return "CLOSED"
	case OrderStatusRiskRejected:
		return "RISK_REJECTED"
	case OrderStatusVoided:
		return "VOIDED"
	default:
		return "UNKNOWN"
	}
}
