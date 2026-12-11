package outbox

// 跨条线（开发 A -> 开发 B）冻结的标准 Outbox Topic 常量与消费组标识。
// 所有业务服务统一写入 `<DefaultStreamPrefix><Topic>`（即 `trade:outbox:<topic>`）。
const (
	// 下游标准消费组（Redis Stream XGROUP）
	ConsumerGroupAnalytics = "cg:analytics" // 统计报表域消费组
	ConsumerGroupIM        = "cg:im"        // IM 群告警推送消费组
	ConsumerGroupRisk      = "cg:risk"      // 风控滑窗统计与卡片画像消费组

	// 1. 代收域（payin_rpc）
	TopicPayinSucceeded       = "trade.payin.succeeded"
	TopicPayinFailed          = "trade.payin.failed"
	TopicPayinClosed          = "trade.payin.closed"
	TopicPayinCreateFailed    = "trade.payin.create_failed"
	TopicPayinRiskRejected    = "trade.payin.risk_rejected"
	TopicPayinRefundSucceeded = "trade.payin.refund_succeeded"
	TopicPayinPreDispute      = "trade.payin.pre_dispute_created"
	TopicPayinDisputeCreated  = "trade.payin.dispute_created"
	TopicPayinDisputeResolved = "trade.payin.dispute_resolved"
	TopicPayinRefundToDispute = "trade.payin.refund_to_dispute"

	// 2. 代付域（payout_rpc）
	TopicPayoutSucceeded       = "trade.payout.succeeded"
	TopicPayoutPartial         = "trade.payout.partial"
	TopicPayoutFailed          = "trade.payout.failed"
	TopicPayoutCreateFailed    = "trade.payout.create_failed"
	TopicPayoutRiskRejected    = "trade.payout.risk_rejected"
	TopicPayoutConfirmRequired = "trade.payout.confirm_required"
	TopicPayoutPartialRefunded = "trade.payout.partial_refunded"

	// 3. 账务域（ledger_rpc）
	TopicLedgerPayinCredited   = "trade.ledger.payin_credited"
	TopicLedgerPayoutFrozen    = "trade.ledger.payout_frozen"
	TopicLedgerPayoutSettled   = "trade.ledger.payout_settled"
	TopicLedgerDisputeDeducted = "trade.ledger.dispute_deducted"
	TopicLedgerBalanceLow      = "trade.ledger.balance_low"
	TopicLedgerWithdrawCreated = "trade.ledger.withdraw_created"
	TopicLedgerWithdrawDone    = "trade.ledger.withdraw_completed"
	TopicLedgerDepositDone     = "trade.ledger.deposit_completed"
	TopicLedgerAdjustApproved  = "trade.ledger.adjust_approved"

	// 4. 回调通知域（notify_rpc）
	TopicNotifyWebhookDeadLetter = "trade.notify.webhook_dead_letter"

	// 5. 渠道域（channel_rpc / channel_job）
	TopicChannelBalanceLow     = "trade.channel.balance_low"
	TopicChannelCircuitChanged = "trade.channel.circuit_changed"

	// 6. 风控域（risk_rpc）
	TopicRiskEvaluated      = "trade.risk.evaluated"
	TopicRiskAlertTriggered = "trade.risk.alert_triggered"
)
