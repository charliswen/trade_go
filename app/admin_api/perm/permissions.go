// Package perm 是收单管理端权限码的唯一代码真相源（Single Source of Truth）。
// 路由声明、单元测试防漏检与 platform_admin 权限目录同步均直接引用本包常量与 Catalog。
package perm

import "trade_go/pkg/platformclient"

// 权限码常量与 docs/architecture/收单运营权限码清单.md 一一对应。
// 所有权限码必须以 "acquiring." 开头，并同步登记在下方 Catalog 中。
const (
	// 2.1 数据看板与财务导出
	DashboardView   = "acquiring.dashboard.view"
	DashboardExport = "acquiring.dashboard.export"

	// 2.2 商户与模板管理
	MerchantView           = "acquiring.merchant.view"
	MerchantCreate         = "acquiring.merchant.create"
	MerchantEdit           = "acquiring.merchant.edit"
	MerchantStatus         = "acquiring.merchant.status"
	MerchantKYBReview      = "acquiring.merchant.kyb_review"
	MerchantTemplateManage = "acquiring.merchant.template_manage"
	MerchantBatchEdit      = "acquiring.merchant.batch_edit"

	// 2.3 接入安全配置
	AccessView           = "acquiring.access.view"
	AccessPayinManage    = "acquiring.access.payin_manage"
	AccessPayoutManage   = "acquiring.access.payout_manage"
	AccessPortalIPManage = "acquiring.access.portal_ip_manage"

	// 2.4 财务与账务清结算
	FinanceView              = "acquiring.finance.view"
	FinancePolicyEdit        = "acquiring.finance.policy_edit"
	FinanceWithdrawApprove   = "acquiring.finance.withdraw_approve"
	FinanceDepositApprove    = "acquiring.finance.deposit_approve"
	FinanceReserveManage     = "acquiring.finance.reserve_manage"
	FinanceAdjustCreate      = "acquiring.finance.adjust_create"
	FinanceAdjustApprove     = "acquiring.finance.adjust_approve"
	FinanceReconcileHandle   = "acquiring.finance.reconcile_handle"
	FinanceCommissionManage  = "acquiring.finance.commission_manage"
	FinanceCommissionApprove = "acquiring.finance.commission_approve"

	// 2.5 交易管理
	TradePayinView           = "acquiring.trade.payin_view"
	TradePayinSync           = "acquiring.trade.payin_sync"
	TradePayoutView          = "acquiring.trade.payout_view"
	TradePayoutConfirm       = "acquiring.trade.payout_confirm"
	TradePayoutPartialRefund = "acquiring.trade.payout_partial_refund"
	TradePayoutSync          = "acquiring.trade.payout_sync"

	// 2.6 售后、退款与拒付管理
	DisputeView          = "acquiring.dispute.view"
	DisputeRefundOperate = "acquiring.dispute.refund_operate"
	DisputeCaseOperate   = "acquiring.dispute.case_operate"

	// 2.7 渠道、路由与代理池管理
	ChannelView           = "acquiring.channel.view"
	ChannelManage         = "acquiring.channel.manage"
	ChannelPoolManage     = "acquiring.channel.pool_manage"
	ChannelRouteManage    = "acquiring.channel.route_manage"
	ChannelBalanceRefresh = "acquiring.channel.balance_refresh"

	// 2.8 风控与监控预警
	RiskView        = "acquiring.risk.view"
	RiskRuleManage  = "acquiring.risk.rule_manage"
	RiskListManage  = "acquiring.risk.list_manage"
	RiskAlertManage = "acquiring.risk.alert_manage"

	// 2.9 商户回调与模拟回调
	NotifyView         = "acquiring.notify.view"
	NotifyResend       = "acquiring.notify.resend"
	NotifyMockCallback = "acquiring.notify.mock_callback"

	// 2.10 IM 群机器人与告警管理
	IMView           = "acquiring.im.view"
	IMBotManage      = "acquiring.im.bot_manage"
	IMGroupManage    = "acquiring.im.group_manage"
	IMTemplateManage = "acquiring.im.template_manage"

	// 2.11 平台运维与全局配置（域名池 / 全局参数 / 运维审计）
	OpsView         = "acquiring.ops.view"
	OpsDomainManage = "acquiring.ops.domain_manage"
	OpsConfigManage = "acquiring.ops.config_manage"
)

// Catalog 为同步至 platform_admin（POST /internal/v1/permissions/sync）的权威权限清单。
var Catalog = []platformclient.PermissionItem{
	// 数据看板与财务导出
	{Code: DashboardView, Name: "查看5维趋势看板", Module: "收单-数据看板"},
	{Code: DashboardExport, Name: "导出多维统计与财务报表", Module: "收单-数据看板"},

	// 商户与模板管理
	{Code: MerchantView, Name: "查看商户档案与详情", Module: "收单-商户管理"},
	{Code: MerchantCreate, Name: "新增商户/代理/介绍人", Module: "收单-商户管理"},
	{Code: MerchantEdit, Name: "编辑商户基础资料/排序/开关", Module: "收单-商户管理"},
	{Code: MerchantStatus, Name: "冻结/解冻/变更商户及子账号状态", Module: "收单-商户管理"},
	{Code: MerchantKYBReview, Name: "审核商户KYB合规资质", Module: "收单-商户管理"},
	{Code: MerchantTemplateManage, Name: "维护商户配置模板", Module: "收单-商户管理"},
	{Code: MerchantBatchEdit, Name: "发起与审批商户批量修改任务", Module: "收单-商户管理"},

	// 接入安全配置
	{Code: AccessView, Name: "查看商户接入安全配置", Module: "收单-接入安全"},
	{Code: AccessPayinManage, Name: "管理代收公钥/IP白名单/回调/收费规则", Module: "收单-接入安全"},
	{Code: AccessPayoutManage, Name: "管理代付公钥/IP白名单/回调/策略/收费规则", Module: "收单-接入安全"},
	{Code: AccessPortalIPManage, Name: "管理商户后台登录IP白名单", Module: "收单-接入安全"},

	// 财务与账务清结算
	{Code: FinanceView, Name: "查看托管账户/分录/结算/对账", Module: "收单-财务账务"},
	{Code: FinancePolicyEdit, Name: "修改结算/保证金/预支/预警策略", Module: "收单-财务账务"},
	{Code: FinanceWithdrawApprove, Name: "审核商户提现单与上传打款凭证", Module: "收单-财务账务"},
	{Code: FinanceDepositApprove, Name: "审核商户内充单", Module: "收单-财务账务"},
	{Code: FinanceReserveManage, Name: "定额保证金划转/释放与预支发放", Module: "收单-财务账务"},
	{Code: FinanceAdjustCreate, Name: "发起人工调账/余额冻结解冻", Module: "收单-财务账务"},
	{Code: FinanceAdjustApprove, Name: "复核审批人工调账", Module: "收单-财务账务"},
	{Code: FinanceReconcileHandle, Name: "处理日终三方对账差错", Module: "收单-财务账务"},
	{Code: FinanceCommissionManage, Name: "配置代理/介绍人返佣规则与定时结算方案", Module: "收单-财务账务"},
	{Code: FinanceCommissionApprove, Name: "审核返佣周期结算单与确认打款", Module: "收单-财务账务"},

	// 交易管理
	{Code: TradePayinView, Name: "查看代收订单与创建失败记录", Module: "收单-交易管理"},
	{Code: TradePayinSync, Name: "代收主动查单/补单/人工关单", Module: "收单-交易管理"},
	{Code: TradePayoutView, Name: "查看代付订单/批量代付/创建失败记录", Module: "收单-交易管理"},
	{Code: TradePayoutConfirm, Name: "审批代付大额/短时突发二次确认", Module: "收单-交易管理"},
	{Code: TradePayoutPartialRefund, Name: "发起/审批代付部分成功人工退回", Module: "收单-交易管理"},
	{Code: TradePayoutSync, Name: "代付主动查单/人工终态核实", Module: "收单-交易管理"},

	// 售后、退款与拒付管理
	{Code: DisputeView, Name: "查看退款/预拒付/正式拒付及时间轴", Module: "收单-售后拒付"},
	{Code: DisputeRefundOperate, Name: "发起/审核代收退款", Module: "收单-售后拒付"},
	{Code: DisputeCaseOperate, Name: "处理预拒付/正式拒付/退款转争议追扣", Module: "收单-售后拒付"},

	// 渠道、路由与代理池管理
	{Code: ChannelView, Name: "查看通道/MID/余额/银行/报文与耗时", Module: "收单-渠道路由"},
	{Code: ChannelManage, Name: "维护通道/MID/能力/成本/模板/银行/错误码", Module: "收单-渠道路由"},
	{Code: ChannelPoolManage, Name: "管理通道网络出口代理池", Module: "收单-渠道路由"},
	{Code: ChannelRouteManage, Name: "管理智能路由/熔断/分时段/商户锁通道", Module: "收单-渠道路由"},
	{Code: ChannelBalanceRefresh, Name: "手动刷新上游渠道余额", Module: "收单-渠道路由"},

	// 风控与监控预警
	{Code: RiskView, Name: "查看风控规则/评估日志/预警事件", Module: "收单-风控预警"},
	{Code: RiskRuleManage, Name: "维护事前风控评分规则与三方降级策略", Module: "收单-风控预警"},
	{Code: RiskListManage, Name: "管理统一风控黑白灰名单", Module: "收单-风控预警"},
	{Code: RiskAlertManage, Name: "维护监控预警规则与处警确认", Module: "收单-风控预警"},

	// 商户回调与模拟回调
	{Code: NotifyView, Name: "查看商户回调记录/死信与模拟回调审计", Module: "收单-回调通知"},
	{Code: NotifyResend, Name: "手动补发商户正式Webhook回调", Module: "收单-回调通知"},
	{Code: NotifyMockCallback, Name: "发起授权测试模拟回调", Module: "收单-回调通知"},

	// IM 群机器人与告警管理
	{Code: IMView, Name: "查看IM机器人/群配置/推送与指令日志", Module: "收单-IM群管理"},
	{Code: IMBotManage, Name: "管理Telegram/Lark机器人凭证与代理", Module: "收单-IM群管理"},
	{Code: IMGroupManage, Name: "管理运营告警群/商户群开关与白名单", Module: "收单-IM群管理"},
	{Code: IMTemplateManage, Name: "管理多语言IM消息与交互卡片模板", Module: "收单-IM群管理"},

	// 平台运维与全局配置
	{Code: OpsView, Name: "查看平台域名池/全局参数/运维审计日志", Module: "收单-平台运维"},
	{Code: OpsDomainManage, Name: "管理平台五类域名池/主域切换与批量探活", Module: "收单-平台运维"},
	{Code: OpsConfigManage, Name: "管理平台全局KV参数与功能开关", Module: "收单-平台运维"},
}

var catalogIndex = func() map[string]struct{} {
	m := make(map[string]struct{}, len(Catalog))
	for _, item := range Catalog {
		m[item.Code] = struct{}{}
	}
	return m
}()

// IsRegistered 判断指定权限码是否已登记在权威 Catalog 中，用于路由启动期 fail-fast 校验。
func IsRegistered(code string) bool {
	_, ok := catalogIndex[code]
	return ok
}
