// 日终三方对账、代理/介绍人返佣规则与结算方案、商户-介绍人绑定及清结算节假日日历共享演示数据
// 完全对齐 sql/trade_ledger.sql 与 sql/trade_merchant.sql 表结构

// 1. 日终三方对账批次（t_ledger_reconcile_batch）
window.TRADEGO_RECONCILE_BATCHES = [
  {
    batch_no: 'RC261209001', channel_code: 'PAYPLUS_BR', reconcile_date: '2026-12-09', biz_type: 'PAYIN', currency: 'BRL',
    local_count: 1255, local_amount: '785400.00', channel_count: 1256, channel_amount: '786650.00', channel_fee_amount: '10226.45',
    diff_count: 1, status: 3, bill_file_key: 'bills/payplus/20261209_payin_brl.csv', error_msg: '', created_at: '2026-12-10 03:10:05',
  },
  {
    batch_no: 'RC261209002', channel_code: 'STRIPE_EU', reconcile_date: '2026-12-09', biz_type: 'PAYIN', currency: 'EUR',
    local_count: 372, local_amount: '101200.00', channel_count: 372, channel_amount: '101200.00', channel_fee_amount: '2325.80',
    diff_count: 1, status: 3, bill_file_key: 'bills/stripe/20261209_payin_eur.csv', error_msg: '', created_at: '2026-12-10 03:12:40',
  },
  {
    batch_no: 'RC261209003', channel_code: 'HAIPAY_MX', reconcile_date: '2026-12-09', biz_type: 'PAYOUT', currency: 'MXN',
    local_count: 142, local_amount: '1280000.00', channel_count: 142, channel_amount: '1280000.00', channel_fee_amount: '6400.00',
    diff_count: 0, status: 2, bill_file_key: 'bills/haipay/20261209_payout_mxn.csv', error_msg: '', created_at: '2026-12-10 03:15:12',
  },
  {
    batch_no: 'RC261208004', channel_code: 'AIRWALLEX_US', reconcile_date: '2026-12-08', biz_type: 'PAYIN', currency: 'USD',
    local_count: 446, local_amount: '142800.00', channel_count: 446, channel_amount: '142800.00', channel_fee_amount: '3427.20',
    diff_count: 1, status: 4, bill_file_key: 'bills/airwallex/20261208_payin_usd.csv', error_msg: '', created_at: '2026-12-09 03:08:22',
  },
  {
    batch_no: 'RC261209005', channel_code: 'PAYPLUS_BR', reconcile_date: '2026-12-09', biz_type: 'PAYOUT', currency: 'BRL',
    local_count: 298, local_amount: '615500.00', channel_count: 0, channel_amount: '0.00', channel_fee_amount: '0.00',
    diff_count: 0, status: 5, bill_file_key: '', error_msg: '拉取 PayPlus SFTP 对账单超时（504），请点击重新对账或手动上传账单', created_at: '2026-12-10 03:20:00',
  },
];

// 2. 对账差错明细（t_ledger_reconcile_diff）
window.TRADEGO_RECONCILE_DIFFS = [
  {
    diff_no: 'DF261210001', batch_no: 'RC261209001', channel_code: 'PAYPLUS_BR', reconcile_date: '2026-12-09',
    biz_type: 'PAYIN', currency: 'BRL', order_no: 'PI261209008114', channel_order_no: 'PP_PIX_889012771',
    diff_type: 1, local_amount: '0.00', channel_amount: '1250.00', local_status: 'CLOSED', channel_status: 'PAID',
    handle_status: 1, adjust_no: '', handler: '', handled_at: '',
    remark: '通道回调超时导致本地订单已关单，但上游账单显示买家延迟支付成功，需核实后补单入账',
  },
  {
    diff_no: 'DF261210002', batch_no: 'RC261209002', channel_code: 'STRIPE_EU', reconcile_date: '2026-12-09',
    biz_type: 'PAYIN', currency: 'EUR', order_no: 'PI261209007402', channel_order_no: 'STR_EU_99781209',
    diff_type: 5, local_amount: '2310.80', channel_amount: '2325.80', local_status: 'SUCCESS', channel_status: 'SUCCESS',
    handle_status: 1, adjust_no: '', handler: '', handled_at: '',
    remark: '上游实扣 15.00 EUR 3DS 验证附加费未计入本地通道成本快照，存在 15.00 EUR 手续费差',
  },
  {
    diff_no: 'DF261209003', batch_no: 'RC261208004', channel_code: 'AIRWALLEX_US', reconcile_date: '2026-12-08',
    biz_type: 'PAYIN', currency: 'USD', order_no: 'PI261208005921', channel_order_no: 'AWX_US_7710291',
    diff_type: 6, local_amount: '820.00', channel_amount: '820.00', local_status: 'SUCCESS', channel_status: 'SUCCESS',
    handle_status: 3, adjust_no: 'AD2612090014', handler: 'fin_lead', handled_at: '2026-12-09 10:42:18',
    remark: '已通过调账单 AD2612090014 补记总账分录并恢复日终试算平衡',
  },
];

// 3. 代理/介绍人返佣费率规则（t_ledger_commission_rule）
window.TRADEGO_COMMISSION_RULES = [
  {
    rule_code: 'CR_A2001_MXN_SPEI_PI', beneficiary_type: 1, beneficiary_no: 'A2001', beneficiary_name: 'LatamBridge Partners',
    merchant_no: 'ALL', merchant_name: '名下全部绑定商户通用', biz_type: 1, method_code: 'SPEI', country_code: 'MX', currency: 'MXN',
    calc_mode: 1, base_fee_rate_pct: '1.90', base_fixed_fee: '3.00', comm_rate_pct: '0.00', comm_fixed_amount: '0.00',
    min_comm_amount: '0.00', max_comm_amount: '0.00', priority: 100, effective_at: '2026-01-01', expire_at: '',
    status: 1, remark: '模式1底价差价：平台给代理底价 1.9% + 3 MXN，代理赚取商户费率差价',
  },
  {
    rule_code: 'CR_A2001_M1098_PO', beneficiary_type: 1, beneficiary_no: 'A2001', beneficiary_name: 'LatamBridge Partners',
    merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail', biz_type: 2, method_code: 'SPEI', country_code: 'MX', currency: 'MXN',
    calc_mode: 2, base_fee_rate_pct: '0.00', base_fixed_fee: '0.00', comm_rate_pct: '0.30', comm_fixed_amount: '2.00',
    min_comm_amount: '5.00', max_comm_amount: '500.00', priority: 50, effective_at: '2026-06-01', expire_at: '',
    status: 1, remark: '指定商户覆盖：按代付交易额抽佣 0.30% + 2.00 MXN（保底 5 / 封顶 500）',
  },
  {
    rule_code: 'CR_A2002_EUR_CARD_PI', beneficiary_type: 2, beneficiary_no: 'A2002', beneficiary_name: 'EuroPay Referrals',
    merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH', biz_type: 1, method_code: 'CARD_VISA', country_code: '', currency: 'EUR',
    calc_mode: 2, base_fee_rate_pct: '0.00', base_fixed_fee: '0.00', comm_rate_pct: '0.30', comm_fixed_amount: '0.05',
    min_comm_amount: '0.10', max_comm_amount: '50.00', priority: 60, effective_at: '2026-03-01', expire_at: '2027-02-28',
    status: 1, remark: '介绍人按欧元国际卡交易额固定抽佣 0.30% + 0.05 EUR',
  },
  {
    rule_code: 'CR_A2002_EUR_SEPA_PO', beneficiary_type: 2, beneficiary_no: 'A2002', beneficiary_name: 'EuroPay Referrals',
    merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH', biz_type: 2, method_code: 'SEPA', country_code: 'DE', currency: 'EUR',
    calc_mode: 2, base_fee_rate_pct: '0.00', base_fixed_fee: '0.00', comm_rate_pct: '0.15', comm_fixed_amount: '0.00',
    min_comm_amount: '0.00', max_comm_amount: '0.00', priority: 80, effective_at: '2026-03-01', expire_at: '',
    status: 1, remark: 'SEPA 代付交易额抽佣 0.15%',
  },
];

// 4. 代理/介绍人定时返佣结算方案（t_ledger_commission_plan）
window.TRADEGO_COMMISSION_PLANS = [
  {
    plan_code: 'CP_A2001_MXN', beneficiary_type: 1, beneficiary_no: 'A2001', beneficiary_name: 'LatamBridge Partners',
    currency: 'MXN', settle_cycle: 3, settle_day: 1, settle_time: '02:00', holiday_defer: 1,
    grace_days: 3, min_payout_amount: '2000.00', deduct_refund: 1, deduct_dispute: 1,
    payout_mode: 1, auto_approve: 0, payout_currency: 'MXN', payout_target_info: '托管可用余额账户 (A2001-MXN)',
    status: 1, remark: '每周一 02:00 统计满 3 天冷却订单出周结单，需财务复核后入托管可用池',
  },
  {
    plan_code: 'CP_A2001_USD', beneficiary_type: 1, beneficiary_no: 'A2001', beneficiary_name: 'LatamBridge Partners',
    currency: 'USD', settle_cycle: 3, settle_day: 1, settle_time: '02:00', holiday_defer: 1,
    grace_days: 7, min_payout_amount: '100.00', deduct_refund: 1, deduct_dispute: 1,
    payout_mode: 1, auto_approve: 1, payout_currency: 'USD', payout_target_info: '托管可用余额账户 (A2001-USD)',
    status: 1, remark: '满 7 天冷却后自动入账代理商 USD 可用池',
  },
  {
    plan_code: 'CP_A2002_EUR', beneficiary_type: 2, beneficiary_no: 'A2002', beneficiary_name: 'EuroPay Referrals',
    currency: 'EUR', settle_cycle: 5, settle_day: 5, settle_time: '03:00', holiday_defer: 1,
    grace_days: 14, min_payout_amount: '500.00', deduct_refund: 1, deduct_dispute: 1,
    payout_mode: 2, auto_approve: 0, payout_currency: 'USDT', payout_target_info: 'TRC20: TJ8xQ...9mK2 (EuroPay Treasury)',
    status: 1, remark: '每月 5 号 03:00 出上月月结单，遇节假日顺延，财务审核后按汇率打款 USDT',
  },
];

// 5. 商户与介绍人绑定关系（t_merchant_referrer）
window.TRADEGO_MERCHANT_REFERRERS = [
  {
    id: 1, merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH',
    referrer_no: 'A2002', referrer_name: 'EuroPay Referrals (介绍人)', coop_mode: 2,
    effective_at: '2026-03-01 00:00:00', expire_at: '2027-02-28 23:59:59', status: 1,
    remark: '欧洲区 BD 引荐，首年按交易额固定比例返佣，到期后自动停止新订单计佣',
  },
  {
    id: 2, merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail',
    referrer_no: 'A2001', referrer_name: 'LatamBridge Partners (一级代理)', coop_mode: 1,
    effective_at: '2026-01-01 00:00:00', expire_at: '', status: 1,
    remark: '拉美一级代理直签商户，长期有效（底价差价为主）',
  },
  {
    id: 3, merchant_no: 'M1109', merchant_name: 'NovaEdge Digital Ltd',
    referrer_no: 'A2003', referrer_name: 'APAC Growth Scout (介绍人)', coop_mode: 2,
    effective_at: '2026-05-01 00:00:00', expire_at: '2026-11-30 23:59:59', status: 2,
    remark: '半年期引荐合作已届满，自动停用计佣',
  },
];

// 6. 清结算节假日日历（t_holiday_calendar）
window.TRADEGO_HOLIDAY_CALENDAR = [
  { id: 1, country_code: '', calendar_date: '2026-12-25', day_type: 1, name: 'Christmas Day (国际通用银行休市)' },
  { id: 2, country_code: '', calendar_date: '2027-01-01', day_type: 1, name: 'New Year\'s Day (元旦休市)' },
  { id: 3, country_code: 'US', calendar_date: '2026-11-26', day_type: 1, name: 'Thanksgiving Day (美联储 Fedwire 休市)' },
  { id: 4, country_code: 'US', calendar_date: '2026-12-25', day_type: 1, name: 'Christmas Day (US Federal Holiday)' },
  { id: 5, country_code: 'BR', calendar_date: '2026-11-20', day_type: 1, name: 'Dia da Consciência Negra (巴西银行休市)' },
  { id: 6, country_code: 'BR', calendar_date: '2026-12-25', day_type: 1, name: 'Natal (巴西法定节假日)' },
  { id: 7, country_code: 'DE', calendar_date: '2026-12-25', day_type: 1, name: '1. Weihnachtstag (TARGET2 SEPA 休市)' },
  { id: 8, country_code: 'DE', calendar_date: '2026-12-26', day_type: 1, name: '2. Weihnachtstag (TARGET2 SEPA 休市)' },
  { id: 9, country_code: 'MX', calendar_date: '2026-12-12', day_type: 1, name: 'Día del Empleado Bancario (墨西哥银行日休市)' },
  { id: 10, country_code: 'CN', calendar_date: '2026-12-27', day_type: 2, name: '元旦调休工作日（正常执行 T+N 结算）' },
];

// 公共持久化工具
window.tradegoFinanceCfgStore = {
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
  esc(s) {
    return String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  },
};
