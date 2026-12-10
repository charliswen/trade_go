// 事前风控与运营监控预警共享演示数据
// 完全对齐 sql/trade_risk.sql 全部 10 张业务表

// 1. 商户级风控评分阈值与降级策略（t_risk_merchant_policy）
window.TRADEGO_RISK_POLICIES = [
  {
    id: 1, merchant_id: 0, merchant_label: '平台全局默认策略 (Global)', biz_type: 1,
    risk_enabled: 1, third_party_enabled: 1, provider_code: 'ipqs', fallback_action_override: 4,
    low_max_score: 40, medium_max_score: 60, high_max_score: 80,
    medium_action: 2, high_action: 3, critical_action: 4, auto_block_on_dispute: 1,
    status: 1, remark: '平台代收默认事前风控策略（0-40放行 / 41-60强3DS / 61-80复核 / 81-99拦截）',
  },
  {
    id: 2, merchant_id: 0, merchant_label: '平台全局默认策略 (Global)', biz_type: 2,
    risk_enabled: 1, third_party_enabled: 0, provider_code: '', fallback_action_override: 0,
    low_max_score: 40, medium_max_score: 60, high_max_score: 80,
    medium_action: 1, high_action: 3, critical_action: 4, auto_block_on_dispute: 0,
    status: 1, remark: '平台代付默认事前风控策略（61-80 转人工复核 / 81-99 自动拦截）',
  },
  {
    id: 3, merchant_id: 1104, merchant_label: 'M1104 · EuroCraft Direct GmbH', biz_type: 1,
    risk_enabled: 1, third_party_enabled: 1, provider_code: 'maxmind', fallback_action_override: 3,
    low_max_score: 35, medium_max_score: 55, high_max_score: 75,
    medium_action: 2, high_action: 4, critical_action: 4, auto_block_on_dispute: 1,
    status: 1, remark: '欧美卡高客单商户收紧阈值：超过 55 分强制 3DS，超过 75 分直接拦截',
  },
];

// 2. 事前风控评分与决策规则（t_risk_rule + t_risk_rule_version）
window.TRADEGO_RISK_RULES = [
  {
    id: 101, rule_code: 'RK_CARD_DISPUTE_HIST', rule_name: '卡指纹存在历史正式拒付直接拦截',
    biz_type: 1, dimension: 3, scope_type: 1, scope_label: '全局生效', method_code: 'CARD_VISA', country_code: '',
    condition_expr: 'card_profile.dispute_count >= 1 || card_profile.refund_to_dispute_count >= 1',
    score_delta: 95, action: 4, shadow_mode: 0, priority: 10, version: 3, status: 1,
    remark: '曾发生拒付或退款转争议的高危卡直接拦截',
    versions: [
      { version: 3, change_reason: '补充 refund_to_dispute_count >= 1 命中条件', operator: 'risk_lead_wu', created_at: '2026-12-08 14:20:00' },
      { version: 2, change_reason: '由人工复核升级为直接拦截', operator: 'risk_lead_wu', created_at: '2026-11-21 10:15:00' },
    ],
  },
  {
    id: 102, rule_code: 'RK_IP_PROXY_MISMATCH', rule_name: '代理/TOR 出口 IP 且发卡国与下单国不一致',
    biz_type: 1, dimension: 1, scope_type: 1, scope_label: '全局生效', method_code: '', country_code: '',
    condition_expr: 'ip.is_proxy == true && card.issuer_country != order.country_code',
    score_delta: 35, action: 0, shadow_mode: 0, priority: 20, version: 2, status: 1,
    remark: '高危跨境匿名代理加 35 分，叠加其他因子触发 3DS 或拦截',
    versions: [
      { version: 2, change_reason: '加分权重由 +25 调整为 +35', operator: 'risk_ops_li', created_at: '2026-12-04 09:30:00' },
    ],
  },
  {
    id: 103, rule_code: 'RK_PAYOUT_NEW_PAYEE_LARGE', rule_name: '代付首次收款账户大额打款转人工复核',
    biz_type: 2, dimension: 6, scope_type: 1, scope_label: '全局生效', method_code: '', country_code: '',
    condition_expr: 'payee.history_success_cnt == 0 && order.amount_usd >= 5000',
    score_delta: 45, action: 3, shadow_mode: 0, priority: 15, version: 1, status: 1,
    remark: '防盗号后首次向陌生收款账户大额盗刷出款',
    versions: [
      { version: 1, change_reason: '初始化上线', operator: 'risk_lead_wu', created_at: '2026-11-18 16:00:00' },
    ],
  },
  {
    id: 104, rule_code: 'RK_SHADOW_DISPOSABLE_EMAIL', rule_name: '一次性临时邮箱域风险加分（影子灰度验证）',
    biz_type: 1, dimension: 4, scope_type: 2, scope_label: '欧美卡收单标准组', method_code: '', country_code: '',
    condition_expr: 'email.is_disposable == true && order.amount_usd >= 100',
    score_delta: 28, action: 0, shadow_mode: 1, priority: 40, version: 1, status: 1,
    remark: '灰度观察 7 天命中率与误伤率，暂不参与实际拦截决策',
    versions: [
      { version: 1, change_reason: '开启影子模式灰度验证', operator: 'risk_ops_li', created_at: '2026-12-10 11:00:00' },
    ],
  },
];

// 3. 频次限流与 3DS/SCA 策略规则（t_risk_velocity_rule）
window.TRADEGO_RISK_VELOCITY = [
  {
    id: 201, rule_code: 'VEL_CARD_FAIL_5M', rule_name: '同卡指纹 5 分钟连续失败 3 次拦截（防撞库测卡）',
    biz_type: 1, rule_category: 1, merchant_label: '全局', country_code: '', currency: '',
    dimension_key: 'card_fp', window_seconds: 300, max_count: 0, max_fail_count: 3, max_amount: 0,
    action: 4, score_delta: 0, priority: 10, status: 1, remark: '拦截批量测卡攻击',
  },
  {
    id: 202, rule_code: 'VEL_IP_ORDER_10M', rule_name: '同终端 IP 10 分钟下单超 15 笔加分',
    biz_type: 1, rule_category: 1, merchant_label: '全局', country_code: '', currency: '',
    dimension_key: 'ip', window_seconds: 600, max_count: 15, max_fail_count: 0, max_amount: 0,
    action: 1, score_delta: 30, priority: 20, status: 1, remark: '异常高频请求叠加 30 风险分',
  },
  {
    id: 203, rule_code: 'SCA_EU_FORCE_3DS_100', rule_name: '欧盟区发卡单笔 >= 100 EUR 强制 3DS Challenge',
    biz_type: 1, rule_category: 2, merchant_label: '全局', country_code: 'EU', currency: 'EUR',
    dimension_key: 'card_fp', window_seconds: 86400, max_count: 0, max_fail_count: 0, max_amount: 100,
    action: 2, score_delta: 0, priority: 15, status: 1, remark: '满足 PSD2 SCA 强客户认证合规要求',
  },
  {
    id: 204, rule_code: 'SCA_EU_TRA_EXEMPT_30', rule_name: '低风险老卡小额 <= 30 EUR 豁免 3DS (TRA)',
    biz_type: 1, rule_category: 2, merchant_label: 'M1104', country_code: 'EU', currency: 'EUR',
    dimension_key: 'card_fp', window_seconds: 86400, max_count: 5, max_fail_count: 0, max_amount: 30,
    action: 3, score_delta: 0, priority: 25, status: 1, remark: '在低拒付率通道下提升小额无感支付转化率',
  },
];

// 4. 第三方风控服务商配置与降级策略（t_risk_provider）
window.TRADEGO_RISK_PROVIDERS = [
  {
    id: 1, provider_code: 'ipqs', provider_name: 'IPQualityScore 代理与欺诈情报',
    provider_type: 2, endpoint_url: 'https://ipqualityscore.com/api/json/ip',
    timeout_ms: 600, retry_count: 0, fallback_action: 4, score_weight_pct: 40, priority: 10, status: 1,
    remark: '超时 600ms 立即降级为仅依赖内部规则评分，保障主链路延迟',
  },
  {
    id: 2, provider_code: 'maxmind', provider_name: 'MaxMind minFraud Insights',
    provider_type: 1, endpoint_url: 'https://minfraud.maxmind.com/minfraud/v2.0/insights',
    timeout_ms: 800, retry_count: 1, fallback_action: 4, score_weight_pct: 50, priority: 20, status: 1,
    remark: '服务欧美国际卡高客单交易综合风险评分',
  },
  {
    id: 3, provider_code: 'sift', provider_name: 'Sift Science 实时反欺诈引擎',
    provider_type: 1, endpoint_url: 'https://api.sift.com/v205/events',
    timeout_ms: 900, retry_count: 0, fallback_action: 3, score_weight_pct: 60, priority: 30, status: 2,
    remark: '备用外部风控引擎（当前停用）',
  },
];

// 5. 统一风控黑白灰名单（t_risk_name_list）
window.TRADEGO_RISK_NAMELIST = [
  {
    id: 301, list_type: 1, entity_type: 4, entity_value: 'fp_hmac_88a91c02e4b7d910',
    biz_type: 1, merchant_label: '全局', score_delta: 0, source_type: 2, source_ref_no: 'DP2612090012',
    reason: '收到卡组织正式欺诈拒付（Code 10.4），系统自动拉黑合规卡指纹', expire_at: '永久', status: 1, created_at: '2026-12-09 22:10:05',
  },
  {
    id: 302, list_type: 1, entity_type: 1, entity_value: '185.220.101.0/24',
    biz_type: 0, merchant_label: '全局', score_delta: 0, source_type: 5, source_ref_no: 'INTEL_TOR_2612',
    reason: '高危 TOR 匿名出口网段，全业务拦截', expire_at: '2027-06-01', status: 1, created_at: '2026-12-02 10:00:00',
  },
  {
    id: 303, list_type: 1, entity_type: 6, entity_value: 'pix:998.***.***-00',
    biz_type: 2, merchant_label: '全局', score_delta: 0, source_type: 1, source_ref_no: 'CASE_AML_881',
    reason: '涉诈异常收款 PIX 账号，禁止全平台商户向其代付', expire_at: '永久', status: 1, created_at: '2026-12-07 15:40:12',
  },
  {
    id: 304, list_type: 3, entity_type: 3, entity_value: '@tempmail-fast.xyz',
    biz_type: 1, merchant_label: '全局', score_delta: 25, source_type: 4, source_ref_no: 'RK_EMAIL_09',
    reason: '高投诉率临时邮箱域名，命中灰名单加 25 分', expire_at: '2027-01-31', status: 1, created_at: '2026-12-08 09:15:30',
  },
  {
    id: 305, list_type: 2, entity_type: 9, entity_value: 'M1090:VIP_USER_88201',
    biz_type: 1, merchant_label: 'M1090', score_delta: 0, source_type: 1, source_ref_no: 'TICKET_VIP_19',
    reason: '商户实名复核长期优质老客白名单放行', expire_at: '2027-12-31', status: 1, created_at: '2026-12-05 14:22:00',
  },
];

// 6. PCI 合规卡风险画像（t_risk_card_profile）
window.TRADEGO_RISK_CARD_PROFILES = [
  {
    id: 1, card_fingerprint: 'fp_hmac_88a91c02e4b7d910', card_bin: '424242', card_last4: '4242',
    card_brand: 'VISA', issuer_country: 'US', total_tx_count: 9, success_tx_count: 6, fail_tx_count: 3,
    refund_count: 2, pre_dispute_count: 1, dispute_count: 2, refund_to_dispute_count: 1, complaint_count: 2,
    total_dispute_amount_usd: 1640.00, risk_level: 4, last_dispute_at: '2026-12-09 22:09:50', last_tx_at: '2026-12-09 18:11:00',
  },
  {
    id: 2, card_fingerprint: 'fp_hmac_31f409a8b12c774e', card_bin: '520082', card_last4: '9018',
    card_brand: 'MASTERCARD', issuer_country: 'GB', total_tx_count: 14, success_tx_count: 11, fail_tx_count: 3,
    refund_count: 3, pre_dispute_count: 2, dispute_count: 0, refund_to_dispute_count: 0, complaint_count: 1,
    total_dispute_amount_usd: 420.00, risk_level: 3, last_dispute_at: '2026-12-06 11:30:00', last_tx_at: '2026-12-10 14:15:20',
  },
  {
    id: 3, card_fingerprint: 'fp_hmac_77c2019de81055a2', card_bin: '45320188', card_last4: '3310',
    card_brand: 'VISA', issuer_country: 'DE', total_tx_count: 26, success_tx_count: 25, fail_tx_count: 1,
    refund_count: 0, pre_dispute_count: 0, dispute_count: 0, refund_to_dispute_count: 0, complaint_count: 0,
    total_dispute_amount_usd: 0.00, risk_level: 1, last_dispute_at: '', last_tx_at: '2026-12-10 16:40:12',
  },
];

// 7. 事前风控评估流水（t_risk_eval_log）
window.TRADEGO_RISK_EVAL_LOGS = [
  {
    id: 8012, eval_no: 'RK261210008012', trace_id: 'tr_pi_8915_1', biz_type: 1,
    order_no: 'PI261210008915', merchant_no: 'M1104', method_code: 'CARD_VISA', country_code: 'DE', currency: 'EUR', amount: 860.00,
    client_ip: '185.220.101.44', card_fingerprint: 'fp_hmac_88a91c02e4b7d910',
    internal_score: 95, third_party_code: 'ipqs', third_party_score: 92, is_degraded: 0, degrade_reason: '',
    final_score: 94, risk_level: 4, decision: 4, cost_ms: 42, created_at: '2026-12-10 16:52:10',
    hit_rules_json: '{"official":["RK_CARD_DISPUTE_HIST (+95, BLOCK)","BLACKLIST_IP_CIDR"],"shadow":[]}',
  },
  {
    id: 8009, eval_no: 'RK261210008009', trace_id: 'tr_pi_8910_1', biz_type: 1,
    order_no: 'PI261210008910', merchant_no: 'M1104', method_code: 'CARD_MC', country_code: 'FR', currency: 'EUR', amount: 245.00,
    client_ip: '91.168.42.19', card_fingerprint: 'fp_hmac_31f409a8b12c774e',
    internal_score: 52, third_party_code: 'maxmind', third_party_score: -1, is_degraded: 1, degrade_reason: 'timeout_800ms_fallback_internal',
    final_score: 52, risk_level: 2, decision: 2, cost_ms: 814, created_at: '2026-12-10 16:20:04',
    hit_rules_json: '{"official":["SCA_EU_FORCE_3DS_100 (FORCE_3DS)","GREY_EMAIL_DOMAIN (+25)"],"shadow":["RK_SHADOW_DISPOSABLE_EMAIL (+28, 未拦单)"]}',
  },
  {
    id: 8004, eval_no: 'RK261210008004', trace_id: 'tr_po_5101_1', biz_type: 2,
    order_no: 'PO261210005101', merchant_no: 'M1090', method_code: 'PIX', country_code: 'BR', currency: 'BRL', amount: 31000.00,
    client_ip: '200.147.88.12', card_fingerprint: '',
    internal_score: 68, third_party_code: '', third_party_score: -1, is_degraded: 0, degrade_reason: '',
    final_score: 68, risk_level: 3, decision: 3, cost_ms: 11, created_at: '2026-12-10 17:05:22',
    hit_rules_json: '{"official":["RK_PAYOUT_NEW_PAYEE_LARGE (+45, MANUAL_REVIEW)"],"shadow":[]}',
  },
  {
    id: 8001, eval_no: 'RK261210008001', trace_id: 'tr_pi_8912_1', biz_type: 1,
    order_no: 'PI261210008912', merchant_no: 'M1090', method_code: 'PIX', country_code: 'BR', currency: 'BRL', amount: 1250.00,
    client_ip: '177.82.14.90', card_fingerprint: '',
    internal_score: 12, third_party_code: 'ipqs', third_party_score: 8, is_degraded: 0, degrade_reason: '',
    final_score: 10, risk_level: 1, decision: 1, cost_ms: 29, created_at: '2026-12-10 16:44:30',
    hit_rules_json: '{"official":[],"shadow":[]}',
  },
];

// 8. 运营监控预警规则（t_risk_alert_rule，完全对齐 sql/trade_risk.sql 种子数据）
window.TRADEGO_RISK_ALERT_RULES = [
  { id: 1, rule_code: 'ALERT_PAYIN_CREATE_FAIL_5M', rule_name: '代收 5 分钟连续创建失败预警', alert_scene: 1, biz_type: 1, window_minutes: 5, min_requests: 10, threshold_count: 5, threshold_rate_pct: 50, threshold_ms: 0, severity: 3, cooldown_seconds: 300, notify_group_code: 'OPS_TECH_ALERT', status: 1, remark: '5分钟内样本>=10且连续失败>=5或失败率>=50%' },
  { id: 2, rule_code: 'ALERT_PAYOUT_CREATE_FAIL_5M', rule_name: '代付 5 分钟连续创建失败预警', alert_scene: 1, biz_type: 2, window_minutes: 5, min_requests: 5, threshold_count: 3, threshold_rate_pct: 50, threshold_ms: 0, severity: 3, cooldown_seconds: 300, notify_group_code: 'OPS_TECH_ALERT', status: 1, remark: '5分钟内样本>=5且连续失败>=3或失败率>=50%' },
  { id: 3, rule_code: 'ALERT_CHANNEL_LATENCY_P95', rule_name: '上游通道拉单 T1-T4 超时预警', alert_scene: 2, biz_type: 0, window_minutes: 5, min_requests: 10, threshold_count: 5, threshold_rate_pct: 30, threshold_ms: 5000, severity: 2, cooldown_seconds: 300, notify_group_code: 'OPS_TECH_ALERT', status: 1, remark: '单次拉单超 5000ms 达阈值触发预警' },
  { id: 4, rule_code: 'ALERT_DISPUTE_RATE_WARN', rule_name: '商户月度拒付率红线预警 (0.9%)', alert_scene: 4, biz_type: 1, window_minutes: 60, min_requests: 50, threshold_count: 0, threshold_rate_pct: 0.9, threshold_ms: 0, severity: 3, cooldown_seconds: 3600, notify_group_code: 'OPS_RISK_ALERT', status: 1, remark: '逼近卡组织 1% 高危红线立即预警' },
  { id: 5, rule_code: 'ALERT_REFUND_TO_DISPUTE', rule_name: '退款后转正式争议即时提醒', alert_scene: 5, biz_type: 1, window_minutes: 1, min_requests: 1, threshold_count: 1, threshold_rate_pct: 0, threshold_ms: 0, severity: 3, cooldown_seconds: 60, notify_group_code: 'OPS_DISPUTE_ALERT', status: 1, remark: '任意一笔退款转争议即时触发提醒并跟进追扣' },
];

// 9. 运营预警事件与处警闭环（t_risk_alert_event）
window.TRADEGO_RISK_ALERT_EVENTS = [
  {
    id: 901, alert_no: 'AL26121000901', rule_code: 'ALERT_DISPUTE_RATE_WARN', alert_scene: 4, severity: 3,
    biz_type: 1, channel_code: 'STRIPE_EU', merchant_label: 'M1104 · EuroCraft Direct GmbH',
    dedup_key: 'dispute_rate:M1104:202612', title: '商户 M1104 当月拒付率升至 0.94%，逼近 Visa 1.0% 红线',
    metric_snapshot: '{"month":"2026-12","merchant_no":"M1104","paid_cnt":638,"dispute_cnt":6,"dispute_rate":"0.94%","threshold":"0.90%","sample_disputes":["DP2612090012","DP2612080009"]}',
    status: 1, handler: '', handle_remark: '', handled_at: '', triggered_at: '2026-12-10 16:58:00',
  },
  {
    id: 899, alert_no: 'AL26121000899', rule_code: 'ALERT_CHANNEL_LATENCY_P95', alert_scene: 2, severity: 2,
    biz_type: 1, channel_code: 'STRIPE_EU', merchant_label: '全部商户',
    dedup_key: 'latency:STRIPE_EU:5m', title: 'STRIPE_EU 5 分钟内 6 笔拉单 T2→T3 超时 (>5000ms)，已触发级联切备',
    metric_snapshot: '{"channel":"STRIPE_EU","window":"5m","total":18,"timeout_cnt":6,"p95_ms":15030,"sample_orders":["PI261210008881"]}',
    status: 2, handler: 'ops_oncall_chen', handle_remark: '已切流 70% 至备用通道，等待上游回执确认', handled_at: '', triggered_at: '2026-12-10 14:22:10',
  },
  {
    id: 894, alert_no: 'AL26120900894', rule_code: 'ALERT_REFUND_TO_DISPUTE', alert_scene: 5, severity: 3,
    biz_type: 1, channel_code: 'STRIPE_EU', merchant_label: 'M1104 · EuroCraft Direct GmbH',
    dedup_key: 'r2d:PI261201001122', title: '退款后转正式拒付即时告警（is_after_refund=1，防双扣核查）',
    metric_snapshot: '{"order_no":"PI261201001122","dispute_no":"DP2612090012","refunded_amount":320.00,"dispute_fee":25.00,"action":"仅扣拒付处理费，未重复扣本金"}',
    status: 3, handler: 'risk_lead_wu', handle_remark: '已核对系统仅扣 25 EUR 拒付处理费未双扣本金，卡指纹已自动入黑名单', handled_at: '2026-12-09 22:35:00', triggered_at: '2026-12-09 22:10:08',
  },
];

// 公共持久化与格式化工具
window.tradegoRiskStore = {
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
  esc(s) {
    return String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  },
  fmtAmt(n) {
    return Number(n || 0).toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  },
};
