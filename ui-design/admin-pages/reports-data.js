// 统计报表与财务分析共享演示数据（严格对齐 sql/trade_analytics.sql 与 trade_ledger 返佣结算表）

// 1. 日级多维交易与全链路利润宽表（t_stats_trade_daily）
window.TRADEGO_REPORT_TRADE_DAILY = [
  {
    stat_date: '2026-12-10', biz_type: 1, merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    agent_id: 0, channel_code: 'PAYPLUS_BR', account_code: 'MID_PP_BR_01', method_code: 'PIX', country_code: 'BR', currency: 'BRL',
    total_count: 1420, success_count: 1368, partial_success_count: 0, fail_count: 52, create_fail_count: 18,
    total_amount: '892400.00', success_amount: '864200.00', refund_count: 6, refund_amount: '4200.00',
    pre_dispute_count: 0, pre_dispute_amount: '0.00', dispute_count: 0, dispute_amount: '0.00',
    merchant_income: '19696.40', channel_cost: '11234.60', agent_comm: '0.00', channel_rebate: '864.20', final_profit: '9326.00',
    usd_fx_rate: '0.171821', success_amount_usd: '148487.71', final_profit_usd: '1602.40', avg_latency_ms: 218, p95_latency_ms: 485, recalc_version: 1,
  },
  {
    stat_date: '2026-12-10', biz_type: 1, merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    agent_id: 0, channel_code: 'STRIPE_EU', account_code: 'MID_EU_CARD_03', method_code: 'CARD_VISA', country_code: 'DE', currency: 'EUR',
    total_count: 685, success_count: 612, partial_success_count: 0, fail_count: 73, create_fail_count: 14,
    total_amount: '184200.00', success_amount: '165800.00', refund_count: 9, refund_amount: '2450.00',
    pre_dispute_count: 3, pre_dispute_amount: '820.00', dispute_count: 2, dispute_amount: '610.00',
    merchant_income: '5489.20', channel_cost: '3712.40', agent_comm: '0.00', channel_rebate: '0.00', final_profit: '1776.80',
    usd_fx_rate: '1.058201', success_amount_usd: '175449.73', final_profit_usd: '1880.21', avg_latency_ms: 342, p95_latency_ms: 790, recalc_version: 1,
  },
  {
    stat_date: '2026-12-10', biz_type: 1, merchant_id: 1098, merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail',
    agent_id: 2001, channel_code: 'HAIPAY_MX', account_code: 'MID_HP_MX_01', method_code: 'SPEI', country_code: 'MX', currency: 'MXN',
    total_count: 940, success_count: 896, partial_success_count: 0, fail_count: 44, create_fail_count: 9,
    total_amount: '4120000.00', success_amount: '3945000.00', refund_count: 4, refund_amount: '18500.00',
    pre_dispute_count: 0, pre_dispute_amount: '0.00', dispute_count: 0, dispute_amount: '0.00',
    merchant_income: '102209.00', channel_cost: '61147.50', agent_comm: '23670.00', channel_rebate: '3945.00', final_profit: '21336.50',
    usd_fx_rate: '0.049628', success_amount_usd: '195782.46', final_profit_usd: '1058.89', avg_latency_ms: 265, p95_latency_ms: 560, recalc_version: 1,
  },
  {
    stat_date: '2026-12-10', biz_type: 2, merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    agent_id: 0, channel_code: 'PAYPLUS_BR', account_code: 'MID_PP_BR_01', method_code: 'PIX', country_code: 'BR', currency: 'BRL',
    total_count: 312, success_count: 298, partial_success_count: 2, fail_count: 12, create_fail_count: 4,
    total_amount: '642000.00', success_amount: '615500.00', refund_count: 0, refund_amount: '0.00',
    pre_dispute_count: 0, pre_dispute_amount: '0.00', dispute_count: 0, dispute_amount: '0.00',
    merchant_income: '7347.00', channel_cost: '4185.00', agent_comm: '0.00', channel_rebate: '615.50', final_profit: '3777.50',
    usd_fx_rate: '0.171821', success_amount_usd: '105755.83', final_profit_usd: '649.05', avg_latency_ms: 290, p95_latency_ms: 610, recalc_version: 1,
  },
  {
    stat_date: '2026-12-10', biz_type: 2, merchant_id: 1104, merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH',
    agent_id: 2002, channel_code: 'STRIPE_EU', account_code: 'MID_EU_CARD_03', method_code: 'SEPA', country_code: 'DE', currency: 'EUR',
    total_count: 118, success_count: 114, partial_success_count: 0, fail_count: 4, create_fail_count: 2,
    total_amount: '148500.00', success_amount: '144200.00', refund_count: 0, refund_amount: '0.00',
    pre_dispute_count: 0, pre_dispute_amount: '0.00', dispute_count: 0, dispute_amount: '0.00',
    merchant_income: '1291.00', channel_cost: '612.00', agent_comm: '216.30', channel_rebate: '0.00', final_profit: '462.70',
    usd_fx_rate: '1.058201', success_amount_usd: '152592.58', final_profit_usd: '489.63', avg_latency_ms: 412, p95_latency_ms: 880, recalc_version: 1,
  },
  {
    stat_date: '2026-12-09', biz_type: 1, merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    agent_id: 0, channel_code: 'PAYPLUS_BR', account_code: 'MID_PP_BR_01', method_code: 'PIX', country_code: 'BR', currency: 'BRL',
    total_count: 1310, success_count: 1255, partial_success_count: 0, fail_count: 55, create_fail_count: 12,
    total_amount: '812000.00', success_amount: '785400.00', refund_count: 5, refund_amount: '3100.00',
    pre_dispute_count: 0, pre_dispute_amount: '0.00', dispute_count: 0, dispute_amount: '0.00',
    merchant_income: '17906.30', channel_cost: '10210.20', agent_comm: '0.00', channel_rebate: '785.40', final_profit: '8481.50',
    usd_fx_rate: '0.171500', success_amount_usd: '134696.10', final_profit_usd: '1454.58', avg_latency_ms: 224, p95_latency_ms: 510, recalc_version: 2,
  },
  {
    stat_date: '2026-12-09', biz_type: 1, merchant_id: 1104, merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH',
    agent_id: 2002, channel_code: 'STRIPE_EU', account_code: 'MID_EU_CARD_03', method_code: 'CARD_MC', country_code: 'FR', currency: 'EUR',
    total_count: 420, success_count: 372, partial_success_count: 0, fail_count: 48, create_fail_count: 8,
    total_amount: '112800.00', success_amount: '101200.00', refund_count: 7, refund_amount: '1980.00',
    pre_dispute_count: 4, pre_dispute_amount: '1120.00', dispute_count: 3, dispute_amount: '890.00',
    merchant_income: '3548.60', channel_cost: '2310.80', agent_comm: '303.60', channel_rebate: '0.00', final_profit: '934.20',
    usd_fx_rate: '1.057500', success_amount_usd: '107019.00', final_profit_usd: '987.92', avg_latency_ms: 368, p95_latency_ms: 820, recalc_version: 1,
  },
  {
    stat_date: '2026-12-09', biz_type: 1, merchant_id: 1109, merchant_no: 'M1109', merchant_name: 'NovaEdge Digital Ltd',
    agent_id: 2001, channel_code: 'AIRWALLEX_US', account_code: 'MID_AWX_US_01', method_code: 'CARD_VISA', country_code: 'US', currency: 'USD',
    total_count: 510, success_count: 446, partial_success_count: 0, fail_count: 64, create_fail_count: 15,
    total_amount: '164500.00', success_amount: '142800.00', refund_count: 11, refund_amount: '3820.00',
    pre_dispute_count: 6, pre_dispute_amount: '2150.00', dispute_count: 5, dispute_amount: '1940.00',
    merchant_income: '5328.40', channel_cost: '3427.20', agent_comm: '571.20', channel_rebate: '0.00', final_profit: '1330.00',
    usd_fx_rate: '1.000000', success_amount_usd: '142800.00', final_profit_usd: '1330.00', avg_latency_ms: 390, p95_latency_ms: 910, recalc_version: 1,
  },
];

// 2. 小时级多维交易与通道质量趋势表（t_stats_trade_hourly）
window.TRADEGO_REPORT_TRADE_HOURLY = [
  { stat_hour: '2026-12-10 10:00', biz_type: 1, channel_code: 'PAYPLUS_BR', method_code: 'PIX', currency: 'BRL', total_count: 192, success_count: 186, fail_count: 6, create_fail_count: 2, pending_count: 0, success_amount: '118400.00', avg_latency_ms: 205, p95_latency_ms: 420, timeout_count: 0, circuit_open_count: 0 },
  { stat_hour: '2026-12-10 11:00', biz_type: 1, channel_code: 'PAYPLUS_BR', method_code: 'PIX', currency: 'BRL', total_count: 228, success_count: 221, fail_count: 7, create_fail_count: 3, pending_count: 0, success_amount: '141200.00', avg_latency_ms: 212, p95_latency_ms: 455, timeout_count: 1, circuit_open_count: 0 },
  { stat_hour: '2026-12-10 12:00', biz_type: 1, channel_code: 'PAYPLUS_BR', method_code: 'PIX', currency: 'BRL', total_count: 264, success_count: 254, fail_count: 10, create_fail_count: 4, pending_count: 0, success_amount: '162800.00', avg_latency_ms: 235, p95_latency_ms: 520, timeout_count: 2, circuit_open_count: 0 },
  { stat_hour: '2026-12-10 13:00', biz_type: 1, channel_code: 'STRIPE_EU', method_code: 'CARD_VISA', currency: 'EUR', total_count: 148, success_count: 132, fail_count: 16, create_fail_count: 3, pending_count: 1, success_amount: '36400.00', avg_latency_ms: 330, p95_latency_ms: 740, timeout_count: 2, circuit_open_count: 0 },
  { stat_hour: '2026-12-10 14:00', biz_type: 1, channel_code: 'STRIPE_EU', method_code: 'CARD_VISA', currency: 'EUR', total_count: 175, success_count: 142, fail_count: 33, create_fail_count: 6, pending_count: 2, success_amount: '39800.00', avg_latency_ms: 580, p95_latency_ms: 1480, timeout_count: 11, circuit_open_count: 1 },
  { stat_hour: '2026-12-10 15:00', biz_type: 1, channel_code: 'HAIPAY_MX', method_code: 'SPEI', currency: 'MXN', total_count: 215, success_count: 207, fail_count: 8, create_fail_count: 2, pending_count: 1, success_amount: '912000.00', avg_latency_ms: 258, p95_latency_ms: 540, timeout_count: 1, circuit_open_count: 0 },
  { stat_hour: '2026-12-10 16:00', biz_type: 2, channel_code: 'PAYPLUS_BR', method_code: 'PIX', currency: 'BRL', total_count: 96, success_count: 91, fail_count: 5, create_fail_count: 1, pending_count: 4, success_amount: '188500.00', avg_latency_ms: 284, p95_latency_ms: 605, timeout_count: 1, circuit_open_count: 0 },
];

// 3. 商户六池日终余额快照与试算平衡表（t_stats_merchant_balance_daily）
window.TRADEGO_REPORT_BALANCE_DAILY = [
  {
    stat_date: '2026-12-10', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', owner_type: 1, currency: 'USD',
    opening_total_balance: '214150.80', opening_advance_balance: '15000.00',
    payin_net_in_amount: '42500.00', payout_deduct_amount: '12400.00', withdraw_amount: '50000.00',
    deposit_amount: '30000.00', fx_in_amount: '0.00', fx_out_amount: '0.00', fx_spread_income: '50.00',
    refund_deduct_amount: '0.00', dispute_deduct_amount: '0.00', comm_in_amount: '0.00', adjust_net_amount: '0.00',
    closing_available_balance: '184250.80', closing_pending_balance: '12400.00', closing_frozen_balance: '13100.00',
    closing_rolling_reserve: '9500.00', closing_fixed_reserve: '5000.00', closing_advance_balance: '15000.00',
    closing_total_balance: '224250.80', is_balanced: 1, diff_amount: '0.00',
  },
  {
    stat_date: '2026-12-10', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', owner_type: 1, currency: 'BRL',
    opening_total_balance: '362490.50', opening_advance_balance: '0.00',
    payin_net_in_amount: '844503.60', payout_deduct_amount: '622847.00', withdraw_amount: '116400.00',
    deposit_amount: '0.00', fx_in_amount: '22463.40', fx_out_amount: '0.00', fx_spread_income: '232.80',
    refund_deduct_amount: '4200.00', dispute_deduct_amount: '0.00', comm_in_amount: '0.00', adjust_net_amount: '0.00',
    closing_available_balance: '426890.50', closing_pending_balance: '38120.00', closing_frozen_balance: '0.00',
    closing_rolling_reserve: '21000.00', closing_fixed_reserve: '0.00', closing_advance_balance: '0.00',
    closing_total_balance: '486010.50', is_balanced: 1, diff_amount: '0.00',
  },
  {
    stat_date: '2026-12-10', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', owner_type: 1, currency: 'EUR',
    opening_total_balance: '52110.25', opening_advance_balance: '2500.00',
    payin_net_in_amount: '21680.00', payout_deduct_amount: '0.00', withdraw_amount: '0.00',
    deposit_amount: '0.00', fx_in_amount: '0.00', fx_out_amount: '0.00', fx_spread_income: '0.00',
    refund_deduct_amount: '2450.00', dispute_deduct_amount: '680.00', comm_in_amount: '0.00', adjust_net_amount: '0.00',
    closing_available_balance: '62310.25', closing_pending_balance: '4150.00', closing_frozen_balance: '1200.00',
    closing_rolling_reserve: '3000.00', closing_fixed_reserve: '0.00', closing_advance_balance: '2500.00',
    closing_total_balance: '70660.25', is_balanced: 1, diff_amount: '0.00',
  },
  {
    stat_date: '2026-12-10', merchant_id: 1098, merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail', owner_type: 1, currency: 'MXN',
    opening_total_balance: '1285400.00', opening_advance_balance: '0.00',
    payin_net_in_amount: '3842791.00', payout_deduct_amount: '2912400.00', withdraw_amount: '201500.00',
    deposit_amount: '0.00', fx_in_amount: '0.00', fx_out_amount: '0.00', fx_spread_income: '1007.50',
    refund_deduct_amount: '18500.00', dispute_deduct_amount: '0.00', comm_in_amount: '0.00', adjust_net_amount: '0.00',
    closing_available_balance: '1624191.00', closing_pending_balance: '192400.00', closing_frozen_balance: '128000.00',
    closing_rolling_reserve: '51200.00', closing_fixed_reserve: '0.00', closing_advance_balance: '0.00',
    closing_total_balance: '1995791.00', is_balanced: 1, diff_amount: '0.00',
  },
  {
    stat_date: '2026-12-09', merchant_id: 1104, merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH', owner_type: 1, currency: 'EUR',
    opening_total_balance: '112400.00', opening_advance_balance: '0.00',
    payin_net_in_amount: '97651.40', payout_deduct_amount: '145491.00', withdraw_amount: '0.00',
    deposit_amount: '10000.00', fx_in_amount: '0.00', fx_out_amount: '0.00', fx_spread_income: '0.00',
    refund_deduct_amount: '1980.00', dispute_deduct_amount: '915.00', comm_in_amount: '0.00', adjust_net_amount: '310.00',
    closing_available_balance: '54200.40', closing_pending_balance: '8150.00', closing_frozen_balance: '640.00',
    closing_rolling_reserve: '8970.00', closing_fixed_reserve: '0.00', closing_advance_balance: '0.00',
    closing_total_balance: '71960.40', is_balanced: 0, diff_amount: '-15.00',
  },
];

// 4. 代理商分润日报（t_stats_agent_daily）
window.TRADEGO_REPORT_AGENT_DAILY = [
  { stat_date: '2026-12-10', agent_id: 2001, agent_no: 'A2001', agent_name: 'LatamBridge Partners (一级代理)', merchant_id: 1098, merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail', biz_type: 1, currency: 'MXN', order_count: 896, success_amount: '3945000.00', comm_amount: '23670.00', usd_fx_rate: '0.049628', comm_amount_usd: '1174.69' },
  { stat_date: '2026-12-10', agent_id: 2001, agent_no: 'A2001', agent_name: 'LatamBridge Partners (一级代理)', merchant_id: 1098, merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail', biz_type: 2, currency: 'MXN', order_count: 142, success_amount: '1280000.00', comm_amount: '3840.00', usd_fx_rate: '0.049628', comm_amount_usd: '190.57' },
  { stat_date: '2026-12-10', agent_id: 2002, agent_no: 'A2002', agent_name: 'EuroPay Referrals (介绍人)', merchant_id: 1104, merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH', biz_type: 2, currency: 'EUR', order_count: 114, success_amount: '144200.00', comm_amount: '216.30', usd_fx_rate: '1.058201', comm_amount_usd: '228.89' },
  { stat_date: '2026-12-09', agent_id: 2001, agent_no: 'A2001', agent_name: 'LatamBridge Partners (一级代理)', merchant_id: 1109, merchant_no: 'M1109', merchant_name: 'NovaEdge Digital Ltd', biz_type: 1, currency: 'USD', order_count: 446, success_amount: '142800.00', comm_amount: '571.20', usd_fx_rate: '1.000000', comm_amount_usd: '571.20' },
  { stat_date: '2026-12-09', agent_id: 2002, agent_no: 'A2002', agent_name: 'EuroPay Referrals (介绍人)', merchant_id: 1104, merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH', biz_type: 1, currency: 'EUR', order_count: 372, success_amount: '101200.00', comm_amount: '303.60', usd_fx_rate: '1.057500', comm_amount_usd: '321.06' },
];

// 5. 代理/介绍人周期返佣结算单（t_ledger_commission_statement）
window.TRADEGO_COMMISSION_STATEMENTS = [
  {
    statement_no: 'CS2612100003', beneficiary_type: 1, beneficiary_no: 'A2001', beneficiary_name: 'LatamBridge Partners',
    settle_cycle: 3, period_key: '2026-W49', currency: 'MXN', trade_count: 5840, clawback_count: 14,
    carry_over_in_amount: '0.00', gross_comm_amount: '148920.00', clawback_amount: '1420.00', manual_adjust_amount: '0.00',
    net_payable_amount: '147500.00', min_payout_threshold: '2000.00', carry_over_out_amount: '0.00',
    payout_mode: 1, payout_currency: 'MXN', fx_rate: '1.000000', payout_amount: '147500.00',
    voucher_url: '', journal_no: '', status: 1, reviewer: '', paid_by: '', remark: 'W49 周度返佣结算单，待财务复核入托管余额',
  },
  {
    statement_no: 'CS2612080002', beneficiary_type: 2, beneficiary_no: 'A2002', beneficiary_name: 'EuroPay Referrals',
    settle_cycle: 5, period_key: '2026-11', currency: 'EUR', trade_count: 2910, clawback_count: 19,
    carry_over_in_amount: '85.50', gross_comm_amount: '2480.00', clawback_amount: '165.50', manual_adjust_amount: '0.00',
    net_payable_amount: '2400.00', min_payout_threshold: '500.00', carry_over_out_amount: '0.00',
    payout_mode: 2, payout_currency: 'USDT', fx_rate: '1.058000', payout_amount: '2539.20',
    voucher_url: '', journal_no: '', status: 2, reviewer: 'fin_lead', paid_by: '', remark: '11 月月结已通过财务复核，待 USDT TRC20 线下打款',
  },
  {
    statement_no: 'CS2612010001', beneficiary_type: 1, beneficiary_no: 'A2001', beneficiary_name: 'LatamBridge Partners',
    settle_cycle: 3, period_key: '2026-W48', currency: 'USD', trade_count: 1980, clawback_count: 6,
    carry_over_in_amount: '0.00', gross_comm_amount: '3420.00', clawback_amount: '110.00', manual_adjust_amount: '0.00',
    net_payable_amount: '3310.00', min_payout_threshold: '100.00', carry_over_out_amount: '0.00',
    payout_mode: 1, payout_currency: 'USD', fx_rate: '1.000000', payout_amount: '3310.00',
    voucher_url: '', journal_no: 'LD26120100612', status: 3, reviewer: 'fin_lead', paid_by: 'fin_lead', remark: '已入代理商 USD 可用托管余额',
  },
  {
    statement_no: 'CS2612010004', beneficiary_type: 2, beneficiary_no: 'A2003', beneficiary_name: 'APAC Growth Scout',
    settle_cycle: 5, period_key: '2026-11', currency: 'USD', trade_count: 42, clawback_count: 1,
    carry_over_in_amount: '12.00', gross_comm_amount: '64.00', clawback_amount: '8.00', manual_adjust_amount: '0.00',
    net_payable_amount: '68.00', min_payout_threshold: '100.00', carry_over_out_amount: '68.00',
    payout_mode: 1, payout_currency: 'USD', fx_rate: '1.000000', payout_amount: '0.00',
    voucher_url: '', journal_no: '', status: 4, reviewer: 'system', paid_by: '', remark: '净应付 68.00 USD 未达 100.00 USD 起付门槛，已自动滚存下期',
  },
];

// 6. 月度拒付率与退款转争议合规报表（t_stats_dispute_monthly）
window.TRADEGO_REPORT_DISPUTE_MONTHLY = [
  {
    stat_month: '2026-12', merchant_id: 1109, merchant_no: 'M1109', merchant_name: 'NovaEdge Digital Ltd',
    account_code: 'MID_AWX_US_01', card_brand: 'VISA', currency: 'USD',
    payin_success_count: 1420, payin_success_amount: '448000.00', refund_count: 42, refund_amount: '14200.00',
    pre_dispute_count: 18, pre_dispute_amount: '5840.00', dispute_count: 16, dispute_amount: '6120.00',
    dispute_won_count: 2, dispute_lost_count: 8, refund_to_dispute_count: 3, unrecovered_dispute_fee: '125.00',
    dispute_rate_by_count: 0.011268, dispute_rate_by_amount: 0.013661, pre_dispute_deflect_rate: 0.529412, risk_flag: 3,
  },
  {
    stat_month: '2026-12', merchant_id: 1104, merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH',
    account_code: 'MID_EU_CARD_03', card_brand: 'MASTERCARD', currency: 'EUR',
    payin_success_count: 1180, payin_success_amount: '312000.00', refund_count: 28, refund_amount: '7450.00',
    pre_dispute_count: 14, pre_dispute_amount: '3920.00', dispute_count: 11, dispute_amount: '3480.00',
    dispute_won_count: 3, dispute_lost_count: 4, refund_to_dispute_count: 2, unrecovered_dispute_fee: '0.00',
    dispute_rate_by_count: 0.009322, dispute_rate_by_amount: 0.011154, pre_dispute_deflect_rate: 0.560000, risk_flag: 2,
  },
  {
    stat_month: '2026-12', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    account_code: 'MID_EU_CARD_03', card_brand: 'VISA', currency: 'EUR',
    payin_success_count: 2150, payin_success_amount: '584000.00', refund_count: 31, refund_amount: '8200.00',
    pre_dispute_count: 22, pre_dispute_amount: '6100.00', dispute_count: 15, dispute_amount: '4120.00',
    dispute_won_count: 6, dispute_lost_count: 4, refund_to_dispute_count: 1, unrecovered_dispute_fee: '0.00',
    dispute_rate_by_count: 0.006977, dispute_rate_by_amount: 0.007055, pre_dispute_deflect_rate: 0.594595, risk_flag: 1,
  },
  {
    stat_month: '2026-12', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    account_code: 'MID_PP_BR_01', card_brand: 'ALL', currency: 'BRL',
    payin_success_count: 9840, payin_success_amount: '6120000.00', refund_count: 45, refund_amount: '28400.00',
    pre_dispute_count: 4, pre_dispute_amount: '2400.00', dispute_count: 12, dispute_amount: '7800.00',
    dispute_won_count: 4, dispute_lost_count: 5, refund_to_dispute_count: 0, unrecovered_dispute_fee: '0.00',
    dispute_rate_by_count: 0.001220, dispute_rate_by_amount: 0.001275, pre_dispute_deflect_rate: 0.250000, risk_flag: 0,
  },
  {
    stat_month: '2026-11', merchant_id: 1109, merchant_no: 'M1109', merchant_name: 'NovaEdge Digital Ltd',
    account_code: 'MID_AWX_US_01', card_brand: 'VISA', currency: 'USD',
    payin_success_count: 1680, payin_success_amount: '512000.00', refund_count: 35, refund_amount: '11200.00',
    pre_dispute_count: 15, pre_dispute_amount: '4600.00', dispute_count: 12, dispute_amount: '4180.00',
    dispute_won_count: 4, dispute_lost_count: 8, refund_to_dispute_count: 1, unrecovered_dispute_fee: '25.00',
    dispute_rate_by_count: 0.007143, dispute_rate_by_amount: 0.008164, pre_dispute_deflect_rate: 0.555556, risk_flag: 1,
  },
];

// 7. 异步大报表导出任务（t_report_export_task）
window.TRADEGO_REPORT_EXPORTS = [
  {
    export_no: 'EX2612100018', requester_type: 1, requester_name: 'ops_superadmin', merchant_no: 'ALL',
    report_type: 'FINANCE_PROFIT_DAILY', report_label: '交易与全链路毛利日报', file_format: 'xlsx',
    filter_params: '{"date_range":"2026-12-01~2026-12-10","biz_type":"ALL","currency":"ALL"}',
    status: 3, row_count: 12480, file_size_bytes: 2486120, storage_path: 'exports/20261210/EX2612100018.xlsx',
    file_sha256: 'a8f4c19e22b07d31e4a6f9c8810b72d9c3f1a6e04d7c1b22a91e8f0043b2c91a', is_masked: 1, error_msg: '',
    expire_at: '2026-12-17 16:40:00', finished_at: '2026-12-10 16:40:18', created_at: '2026-12-10 16:40:02',
  },
  {
    export_no: 'EX2612100017', requester_type: 1, requester_name: 'fin_lead', merchant_no: 'M1090',
    report_type: 'MERCHANT_BALANCE_DAILY', report_label: '商户六池日终余额快照', file_format: 'csv',
    filter_params: '{"date_range":"2026-12-01~2026-12-10","merchant":"M1090"}',
    status: 2, row_count: 0, file_size_bytes: 0, storage_path: '',
    file_sha256: '', is_masked: 1, error_msg: '',
    expire_at: '', finished_at: '', created_at: '2026-12-10 16:52:10',
  },
  {
    export_no: 'EX2612100015', requester_type: 2, requester_name: 'merchant_cfo (M1090)', merchant_no: 'M1090',
    report_type: 'PAYIN_ORDER_DETAIL', report_label: '代收交易明细全量导出', file_format: 'csv',
    filter_params: '{"date_range":"2026-11-01~2026-11-30","merchant":"M1090","currency":"BRL"}',
    status: 3, row_count: 84210, file_size_bytes: 18420990, storage_path: 'exports/20261210/EX2612100015.csv',
    file_sha256: '4b91e07f11c8a2d5e03f91b7742a81c0f5e6d9a12b4c77e8910a3b5c7d9e1f22', is_masked: 1, error_msg: '',
    expire_at: '2026-12-17 14:15:00', finished_at: '2026-12-10 14:15:44', created_at: '2026-12-10 14:15:00',
  },
  {
    export_no: 'EX2612090009', requester_type: 1, requester_name: 'risk_lead', merchant_no: 'ALL',
    report_type: 'DISPUTE_MONTHLY', report_label: '月度拒付率合规报表', file_format: 'xlsx',
    filter_params: '{"stat_month":"2026-12","risk_flag":"ALL"}',
    status: 4, row_count: 0, file_size_bytes: 0, storage_path: '',
    file_sha256: '', is_masked: 1, error_msg: '对象存储临时写入超时，请点击重新生成',
    expire_at: '', finished_at: '', created_at: '2026-12-09 21:10:05',
  },
];

// 公共持久化与异步导出创建工具
window.tradegoReportStore = {
  load(key, fallback) {
    try {
      const raw = sessionStorage.getItem(key);
      if (raw) {
        const parsed = JSON.parse(raw);
        if (Array.isArray(parsed)) return parsed;
      }
    } catch (_) {}
    return JSON.parse(JSON.stringify(fallback));
  },
  save(key, data) {
    try { sessionStorage.setItem(key, JSON.stringify(data)); } catch (_) {}
  },
  nowStr() {
    const d = new Date();
    const p = (n) => String(n).padStart(2, '0');
    return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(d.getHours())}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
  },
  fmtNum(v) {
    return (Number(v) || 0).toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  },
  fmtPct(v) {
    return ((Number(v) || 0) * 100).toFixed(2) + '%';
  },
  fmtSize(bytes) {
    const b = Number(bytes || 0);
    if (!b) return '-';
    if (b < 1024) return b + ' B';
    if (b < 1024 * 1024) return (b / 1024).toFixed(1) + ' KB';
    return (b / (1024 * 1024)).toFixed(2) + ' MB';
  },
  esc(s) {
    return String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  },
  // 从任意报表页一键创建异步导出任务并写入共享导出中心
  createExportTask(reportType, reportLabel, filterObj, rowCount, format = 'xlsx') {
    const list = this.load('tradego_report_exports', window.TRADEGO_REPORT_EXPORTS);
    const no = 'EX261210' + String(Math.floor(1000 + Math.random() * 8999));
    const now = this.nowStr();
    list.unshift({
      export_no: no, requester_type: 1, requester_name: 'ops_superadmin',
      merchant_no: filterObj.merchant || 'ALL',
      report_type: reportType, report_label: reportLabel, file_format: format,
      filter_params: JSON.stringify(filterObj),
      status: 2, row_count: rowCount || 0, file_size_bytes: 0, storage_path: '',
      file_sha256: '', is_masked: 1, error_msg: '', expire_at: '', finished_at: '', created_at: now,
    });
    this.save('tradego_report_exports', list);
    return no;
  },
};
