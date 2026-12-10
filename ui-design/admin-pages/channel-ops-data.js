// 通道上游交互报文日志（代收/代付分表）与基础字典/运维配置共享演示数据
// 完全对齐 sql/trade_channel.sql 表结构

// 1. 代收上游交互报文留痕（t_channel_payin_log）
window.TRADEGO_CHANNEL_PAYIN_LOGS = [
  {
    id: 9012, trace_id: 'tr_pi_8912_2', order_no: 'PI261210008912', merchant_no: 'M1090', channel_order_no: 'PP_PIX_889201441',
    channel_code: 'PAYPLUS_BR', account_code: 'MID_PP_BR_01', method_code: 'PIX', currency: 'BRL',
    action: 'CREATE', trigger_type: 1, source_ip: '', verify_status: 0, http_status: 200,
    pre_ms: 14, upstream_ms: 186, post_ms: 11, total_ms: 211, is_timeout: 0,
    t1_at: '2026-12-10 16:44:30.102', t2_at: '2026-12-10 16:44:30.116', t3_at: '2026-12-10 16:44:30.302', t4_at: '2026-12-10 16:44:30.313',
    req_headers: '{"Content-Type":"application/json","X-PP-Merchant":"MID_PP_BR_01","X-PP-Sign":"***MASKED***"}',
    req_payload: '{"merchantOrderNo":"PI261210008912","amount":125000,"currency":"BRL","payWay":"PIX_QR","payer":{"name":"Lucas O***","cpf":"382.***.***-90"}}',
    resp_payload: '{"code":"0000","msg":"OK","data":{"channelOrderNo":"PP_PIX_889201441","qrCode":"00020126580014br.gov.bcb.pix..."}}',
    raw_code: '0000', std_code: 'SUCCESS', error_msg: '', created_at: '2026-12-10 16:44:30',
  },
  {
    id: 9011, trace_id: 'tr_pi_8912_3', order_no: 'PI261210008912', merchant_no: 'M1090', channel_order_no: 'PP_PIX_889201441',
    channel_code: 'PAYPLUS_BR', account_code: 'MID_PP_BR_01', method_code: 'PIX', currency: 'BRL',
    action: 'WEBHOOK', trigger_type: 2, source_ip: '54.233.112.19', verify_status: 1, http_status: 200,
    pre_ms: 6, upstream_ms: 0, post_ms: 28, total_ms: 34, is_timeout: 0,
    t1_at: '2026-12-10 16:45:12.010', t2_at: '2026-12-10 16:45:12.016', t3_at: '2026-12-10 16:45:12.016', t4_at: '2026-12-10 16:45:12.044',
    req_headers: '{"X-Forwarded-For":"54.233.112.19","X-PP-Signature":"sha256=***MASKED***"}',
    req_payload: '{"channelOrderNo":"PP_PIX_889201441","orderNo":"PI261210008912","status":"PAID","paidAmount":125000,"e2eId":"E260202612101645"}',
    resp_payload: '{"ack":"SUCCESS"}',
    raw_code: 'PAID', std_code: 'SUCCESS', error_msg: '', created_at: '2026-12-10 16:45:12',
  },
  {
    id: 9008, trace_id: 'tr_pi_8881_1', order_no: 'PI261210008881', merchant_no: 'M1104', channel_order_no: '',
    channel_code: 'STRIPE_EU', account_code: 'MID_EU_CARD_03', method_code: 'CARD_VISA', currency: 'EUR',
    action: 'CREATE', trigger_type: 1, source_ip: '', verify_status: 0, http_status: 504,
    pre_ms: 19, upstream_ms: 15002, post_ms: 9, total_ms: 15030, is_timeout: 1,
    t1_at: '2026-12-10 14:21:48.000', t2_at: '2026-12-10 14:21:48.019', t3_at: '', t4_at: '2026-12-10 14:22:03.030',
    req_headers: '{"Authorization":"Bearer sk_live_***MASKED***","Idempotency-Key":"PI261210008881"}',
    req_payload: '{"amount":32000,"currency":"eur","payment_method_token":"pm_tok_***","3ds_mode":"FORCE"}',
    resp_payload: '',
    raw_code: 'HTTP_504', std_code: 'CHANNEL_TIMEOUT', error_msg: '上游网关 15000ms 超时，触发路由级联切备通道与熔断计数', created_at: '2026-12-10 14:22:03',
  },
  {
    id: 9005, trace_id: 'tr_wh_fake_01', order_no: 'PI261210008905', merchant_no: 'M1090', channel_order_no: 'STR_EU_99812031',
    channel_code: 'STRIPE_EU', account_code: 'MID_EU_CARD_03', method_code: 'CARD_VISA', currency: 'EUR',
    action: 'WEBHOOK', trigger_type: 2, source_ip: '185.220.101.44', verify_status: 2, http_status: 403,
    pre_ms: 2, upstream_ms: 0, post_ms: 1, total_ms: 3, is_timeout: 0,
    t1_at: '2026-12-10 13:18:04.100', t2_at: '2026-12-10 13:18:04.102', t3_at: '', t4_at: '2026-12-10 13:18:04.103',
    req_headers: '{"X-Forwarded-For":"185.220.101.44","Stripe-Signature":"t=173383,v1=invalid"}',
    req_payload: '{"id":"evt_spoof_01","type":"payment_intent.succeeded"}',
    resp_payload: '{"error":"IP_NOT_IN_WHITELIST"}',
    raw_code: 'IP_DENIED', std_code: 'WEBHOOK_IP_REJECTED', error_msg: '来源 IP 185.220.101.44 未命中通道回调白名单，已直接拦截拒绝', created_at: '2026-12-10 13:18:04',
  },
];

// 2. 代付上游交互报文留痕（t_channel_payout_log）
window.TRADEGO_CHANNEL_PAYOUT_LOGS = [
  {
    id: 7021, trace_id: 'tr_po_4812_2', order_no: 'PO261210004812', merchant_no: 'M1090', channel_order_no: 'PP_PO_77218904',
    channel_code: 'PAYPLUS_BR', account_code: 'MID_PP_BR_01', method_code: 'PIX', currency: 'BRL',
    action: 'CREATE', trigger_type: 1, source_ip: '', verify_status: 0, http_status: 200,
    pre_ms: 18, upstream_ms: 245, post_ms: 14, total_ms: 277, is_timeout: 0,
    t1_at: '2026-12-10 16:47:05.810', t2_at: '2026-12-10 16:47:05.828', t3_at: '2026-12-10 16:47:06.073', t4_at: '2026-12-10 16:47:06.087',
    req_headers: '{"Content-Type":"application/json","X-PP-Merchant":"MID_PP_BR_01","X-PP-Sign":"***MASKED***"}',
    req_payload: '{"orderNo":"PO261210004812","amount":1850000,"currency":"BRL","pixKey":"382.***.***-90","payeeName":"Mariana S***"}',
    resp_payload: '{"code":"0000","data":{"channelOrderNo":"PP_PO_77218904","status":"PROCESSING"}}',
    raw_code: '0000', std_code: 'PROCESSING', error_msg: '', created_at: '2026-12-10 16:47:06',
  },
  {
    id: 7018, trace_id: 'tr_po_4798_2', order_no: 'PO261210004798', merchant_no: 'M1090', channel_order_no: 'PP_PO_77211092',
    channel_code: 'PAYPLUS_BR', account_code: 'MID_PP_BR_01', method_code: 'BANK_TRANSFER', currency: 'BRL',
    action: 'WEBHOOK', trigger_type: 2, source_ip: '54.233.112.19', verify_status: 1, http_status: 200,
    pre_ms: 5, upstream_ms: 0, post_ms: 42, total_ms: 47, is_timeout: 0,
    t1_at: '2026-12-10 15:42:11.004', t2_at: '2026-12-10 15:42:11.009', t3_at: '2026-12-10 15:42:11.009', t4_at: '2026-12-10 15:42:11.051',
    req_headers: '{"X-Forwarded-For":"54.233.112.19","X-PP-Signature":"sha256=***MASKED***"}',
    req_payload: '{"channelOrderNo":"PP_PO_77211092","status":"PARTIAL_SUCCESS","successAmount":3500000,"failedAmount":1500000,"rawCode":"BANK_DAILY_CAP"}',
    resp_payload: '{"ack":"SUCCESS"}',
    raw_code: 'BANK_DAILY_CAP', std_code: 'PARTIAL_SETTLED', error_msg: '部分成功 35,000 BRL，已创建人工退回单 PR2612100004', created_at: '2026-12-10 15:42:11',
  },
  {
    id: 7011, trace_id: 'tr_po_4651_2', order_no: 'PO261209004651', merchant_no: 'M1090', channel_order_no: 'PP_PO_77190021',
    channel_code: 'PAYPLUS_BR', account_code: 'MID_PP_BR_01', method_code: 'PIX', currency: 'BRL',
    action: 'WEBHOOK', trigger_type: 2, source_ip: '54.233.112.19', verify_status: 1, http_status: 200,
    pre_ms: 4, upstream_ms: 0, post_ms: 36, total_ms: 40, is_timeout: 0,
    t1_at: '2026-12-09 21:14:03.200', t2_at: '2026-12-09 21:14:03.204', t3_at: '2026-12-09 21:14:03.204', t4_at: '2026-12-09 21:14:03.240',
    req_headers: '{"X-Forwarded-For":"54.233.112.19","X-PP-Signature":"sha256=***MASKED***"}',
    req_payload: '{"channelOrderNo":"PP_PO_77190021","status":"FAILED","rawCode":"DICT_KEY_NOT_FOUND"}',
    resp_payload: '{"ack":"SUCCESS"}',
    raw_code: 'DICT_KEY_NOT_FOUND', std_code: 'INVALID_PAYEE_ACCOUNT', error_msg: '命中明确终态失败映射，已自动解冻退回商户可用余额', created_at: '2026-12-09 21:14:03',
  },
];

// 3. 上游错误码标准化映射（t_channel_error_mapping）
window.TRADEGO_CHANNEL_ERROR_MAPS = [
  { id: 1, channel_code: 'PAYPLUS_BR', biz_type: 2, raw_code: 'DICT_KEY_NOT_FOUND', std_code: 'INVALID_PAYEE_ACCOUNT', error_category: 1, is_final_fail: 1, allow_failover: 0, remark: '巴西央行 DICT 查无此 PIX Key，属明确终态失败，允许安全解冻' },
  { id: 2, channel_code: 'PAYPLUS_BR', biz_type: 2, raw_code: '504_GATEWAY_TIMEOUT', std_code: 'CHANNEL_TIMEOUT', error_category: 3, is_final_fail: 0, allow_failover: 0, remark: '上游超时状态未知！严禁直接退代付资金，必须主动查单核实' },
  { id: 3, channel_code: 'STRIPE_EU', biz_type: 1, raw_code: 'insufficient_funds', std_code: 'INSUFFICIENT_FUNDS', error_category: 1, is_final_fail: 1, allow_failover: 0, remark: '持卡人余额不足，无需切换备通道' },
  { id: 4, channel_code: 'STRIPE_EU', biz_type: 1, raw_code: 'acquirer_unavailable', std_code: 'CHANNEL_UNAVAILABLE', error_category: 3, is_final_fail: 1, allow_failover: 1, remark: '收单行临时不可用，允许路由级联自动切换备用通道' },
  { id: 5, channel_code: 'HAIPAY_MX', biz_type: 2, raw_code: 'CLABE_BLOCKED', std_code: 'PAYEE_ACCOUNT_FROZEN', error_category: 1, is_final_fail: 1, allow_failover: 0, remark: '收款人墨西哥 CLABE 账户已冻结，明确终态失败' },
];

// 4. 银行编码映射（t_channel_bank）
window.TRADEGO_CHANNEL_BANKS = [
  { id: 1, country_code: 'BR', bank_code: 'BR_ITAU', bank_name: 'Itaú Unibanco S.A.', bank_short_name: 'ITAU', swift_bic: 'ITAUBRSP', channel_code: 'PAYPLUS_BR', channel_bank_code: '341', support_payin: 1, support_payout: 1, status: 1 },
  { id: 2, country_code: 'BR', bank_code: 'BR_NU', bank_name: 'Nu Pagamentos S.A.', bank_short_name: 'Nubank', swift_bic: 'NUPABRSP', channel_code: 'PAYPLUS_BR', channel_bank_code: '260', support_payin: 1, support_payout: 1, status: 1 },
  { id: 3, country_code: 'MX', bank_code: 'MX_BBVA', bank_name: 'BBVA México', bank_short_name: 'BBVA', swift_bic: 'BCMRMXMM', channel_code: 'HAIPAY_MX', channel_bank_code: '40012', support_payin: 1, support_payout: 1, status: 1 },
  { id: 4, country_code: 'DE', bank_code: 'DE_DB', bank_name: 'Deutsche Bank AG', bank_short_name: 'DB', swift_bic: 'DEUTDEFFXXX', channel_code: 'STRIPE_EU', channel_bank_code: 'DEUTDEFF', support_payin: 0, support_payout: 1, status: 1 },
  { id: 5, country_code: 'US', bank_code: 'US_CHASE', bank_name: 'JPMorgan Chase Bank, N.A.', bank_short_name: 'Chase', swift_bic: 'CHASUS33XXX', channel_code: 'AIRWALLEX_US', channel_bank_code: '021000021', support_payin: 0, support_payout: 1, status: 1 },
];

// 5. 分时段维护与切量计划（t_channel_schedule）
window.TRADEGO_CHANNEL_SCHEDULES = [
  { schedule_code: 'SCH_PP_BR_NIGHT', schedule_name: 'PayPlus 巴西银行清算凌晨例行维护', scope_type: 1, scope_label: '通道: PAYPLUS_BR', action_type: 1, target_weight: 0, schedule_type: 1, weekdays: '', start_time: '02:00', end_time: '02:45', status: 1, remark: '每日凌晨窗口内自动跳过该通道，切流至备用通道' },
  { schedule_code: 'SCH_EU_PEAK_DOWN', schedule_name: '欧洲卡通道晚高峰限流降权', scope_type: 2, scope_label: 'MID: MID_EU_CARD_03', action_type: 2, target_weight: 30, schedule_type: 2, weekdays: '5,6,7', start_time: '20:00', end_time: '23:30', status: 1, remark: '周五至周日晚高峰将权重降至 30，避免触发日限额' },
  { schedule_code: 'SCH_MX_UPGRADE', schedule_name: 'HaiPay 墨西哥 SPEI 一次性割接窗口', scope_type: 1, scope_label: '通道: HAIPAY_MX', action_type: 1, target_weight: 0, schedule_type: 3, weekdays: '', start_time: '2026-12-14 01:00', end_time: '2026-12-14 03:00', status: 1, remark: '上游通知系统升级 2 小时' },
];

// 6. 网络出口代理池（t_channel_proxy_pool）
window.TRADEGO_CHANNEL_PROXIES = [
  { id: 1, proxy_name: 'egress-sg-primary', proxy_type: 'socks5', endpoint: '10.88.12.10:1080', egress_ip: '13.212.88.104', status: 1, remark: '新加坡固定公网出口，已向 PayPlus / Airwallex 报备加白' },
  { id: 2, proxy_name: 'egress-eu-frankfurt', proxy_type: 'https', endpoint: '10.88.24.15:8443', egress_ip: '18.194.22.51', status: 1, remark: '法兰克福专线上游出口，服务 Stripe EU 与 SEPA 直连' },
  { id: 3, proxy_name: 'egress-us-backup', proxy_type: 'http', endpoint: '10.88.30.8:3128', egress_ip: '34.201.90.15', status: 2, remark: '美东灾备出口代理节点（当前待命停用）' },
];

// 7. 公共基础字典：币种 / 支付方式 / 卡 BIN
window.TRADEGO_CURRENCIES = [
  { code: 'USD', numeric_code: '840', name: 'US Dollar', symbol: '$', minor_unit: 2, status: 1 },
  { code: 'EUR', numeric_code: '978', name: 'Euro', symbol: '€', minor_unit: 2, status: 1 },
  { code: 'BRL', numeric_code: '986', name: 'Brazilian Real', symbol: 'R$', minor_unit: 2, status: 1 },
  { code: 'MXN', numeric_code: '484', name: 'Mexican Peso', symbol: 'MX$', minor_unit: 2, status: 1 },
  { code: 'JPY', numeric_code: '392', name: 'Japanese Yen', symbol: '¥', minor_unit: 0, status: 1 },
  { code: 'KWD', numeric_code: '414', name: 'Kuwaiti Dinar', symbol: 'KD', minor_unit: 3, status: 1 },
];

window.TRADEGO_PAYMENT_METHODS = [
  { code: 'PIX', name: 'Brazil PIX Instant', category: '本地实时支付', support_payin: 1, support_payout: 1, status: 1 },
  { code: 'SPEI', name: 'Mexico SPEI Transfer', category: '本地银行转账', support_payin: 1, support_payout: 1, status: 1 },
  { code: 'CARD_VISA', name: 'Visa International Card', category: '国际信用卡', support_payin: 1, support_payout: 0, status: 1 },
  { code: 'CARD_MC', name: 'Mastercard International', category: '国际信用卡', support_payin: 1, support_payout: 0, status: 1 },
  { code: 'SEPA', name: 'SEPA Credit / Instant', category: '欧元区银行清算', support_payin: 1, support_payout: 1, status: 1 },
  { code: 'BANK_TRANSFER', name: 'Global Wire / Local Bank', category: '银行转账', support_payin: 1, support_payout: 1, status: 1 },
];

window.TRADEGO_CARD_BINS = [
  { bin: '424242', bin_len: 6, card_scheme: 'VISA', card_type: 'CREDIT', card_tier: 'PLATINUM', issuer_name: 'JPMorgan Chase Bank', issuer_country: 'US', currency: 'USD', is_commercial: 0, status: 1 },
  { bin: '45320188', bin_len: 8, card_scheme: 'VISA', card_type: 'DEBIT', card_tier: 'CLASSIC', issuer_name: 'Deutsche Bank AG', issuer_country: 'DE', currency: 'EUR', is_commercial: 0, status: 1 },
  { bin: '520082', bin_len: 6, card_scheme: 'MASTERCARD', card_type: 'CREDIT', card_tier: 'CORPORATE', issuer_name: 'Barclays Commercial', issuer_country: 'GB', currency: 'GBP', is_commercial: 1, status: 1 },
  { bin: '516292', bin_len: 6, card_scheme: 'MASTERCARD', card_type: 'PREPAID', card_tier: 'STANDARD', issuer_name: 'Nu Pagamentos S.A.', issuer_country: 'BR', currency: 'BRL', is_commercial: 0, status: 1 },
];

// 公共持久化工具
window.tradegoChannelOpsStore = {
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
};
