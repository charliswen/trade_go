// 商户 Webhook 通知、授权测试模拟回调、9 微服务容灾探活与 IM 群机器人治理共享演示数据
// 完全对齐 sql/trade_notify.sql 与 sql/trade_im.sql 表结构

// 1. 商户正式 Webhook 通知任务（t_notify_webhook_task + t_notify_webhook_log）
window.TRADEGO_NOTIFY_TASKS = [
  {
    notify_no: 'NT26121000912', trace_id: 'tr_nt_912', biz_type: 1, event_type: 'PAYIN_SUCCESS',
    order_no: 'PI261210008912', merchant_order_no: 'RC_BR_20261210_9912', merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    notify_url: 'https://api.rapidcama.com/webhooks/payin', sign_type: 'RSA2',
    payload_json: '{"event":"PAYIN_SUCCESS","order_no":"PI261210008912","merchant_order_no":"RC_BR_20261210_9912","amount":"1250.00","currency":"BRL","status":"SUCCESS"}',
    status: 3, retry_count: 0, max_retry_count: 8, manual_resend_count: 0, next_retry_at: '',
    last_http_status: 200, last_response_body: '{"code":0,"msg":"SUCCESS"}', last_error: '',
    succeeded_at: '2026-12-10 16:45:13', created_at: '2026-12-10 16:45:12',
    logs: [
      { attempt_no: 1, trigger: '首次自动', http_status: 200, cost_ms: 142, ok: 1, resp: '{"code":0,"msg":"SUCCESS"}', err: '', time: '2026-12-10 16:45:13' },
    ],
  },
  {
    notify_no: 'NT26121000884', trace_id: 'tr_nt_884', biz_type: 1, event_type: 'PAYIN_SUCCESS',
    order_no: 'PI261210008894', merchant_order_no: 'NP_MX_7748201', merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail',
    notify_url: 'https://pay.novapay.mx/cb/payin', sign_type: 'RSA2',
    payload_json: '{"event":"PAYIN_SUCCESS","order_no":"PI261210008894","merchant_order_no":"NP_MX_7748201","amount":"18500.00","currency":"MXN","status":"SUCCESS"}',
    status: 4, retry_count: 4, max_retry_count: 8, manual_resend_count: 0, next_retry_at: '2026-12-10 21:05:00',
    last_http_status: 503, last_response_body: 'Service Temporarily Unavailable', last_error: 'HTTP 503，已按阶梯退避(15m)排队重试',
    succeeded_at: '', created_at: '2026-12-10 14:15:41',
    logs: [
      { attempt_no: 1, trigger: '首次自动', http_status: 503, cost_ms: 810, ok: 0, resp: 'Service Unavailable', err: 'HTTP 503', time: '2026-12-10 14:15:42' },
      { attempt_no: 2, trigger: '阶梯重试(15s)', http_status: 503, cost_ms: 620, ok: 0, resp: 'Service Unavailable', err: 'HTTP 503', time: '2026-12-10 14:15:57' },
      { attempt_no: 3, trigger: '阶梯重试(30s)', http_status: 504, cost_ms: 5002, ok: 0, resp: '', err: 'context deadline exceeded (5s)', time: '2026-12-10 14:16:32' },
      { attempt_no: 4, trigger: '阶梯重试(5m)', http_status: 503, cost_ms: 490, ok: 0, resp: 'Service Temporarily Unavailable', err: 'HTTP 503', time: '2026-12-10 14:21:33' },
    ],
  },
  {
    notify_no: 'NT26120900651', trace_id: 'tr_nt_651', biz_type: 2, event_type: 'PAYOUT_FAIL',
    order_no: 'PO261209004651', merchant_order_no: 'RC_PO_BR_98110', merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    notify_url: 'https://api.rapidcama.com/webhooks/payout', sign_type: 'RSA2',
    payload_json: '{"event":"PAYOUT_FAIL","order_no":"PO261209004651","merchant_order_no":"RC_PO_BR_98110","amount":"4200.00","currency":"BRL","error_code":"INVALID_PAYEE_ACCOUNT"}',
    status: 5, retry_count: 8, max_retry_count: 8, manual_resend_count: 1, next_retry_at: '',
    last_http_status: 502, last_response_body: 'Bad Gateway (nginx)', last_error: '达最大自动重试 8 次进入死信队列，待商户恢复网关后人工补发',
    succeeded_at: '', created_at: '2026-12-09 21:14:05',
    logs: [
      { attempt_no: 8, trigger: '阶梯重试(2h)', http_status: 502, cost_ms: 310, ok: 0, resp: '502 Bad Gateway', err: 'HTTP 502', time: '2026-12-10 01:02:18' },
      { attempt_no: 9, trigger: '运营人工补发', http_status: 502, cost_ms: 285, ok: 0, resp: '502 Bad Gateway', err: 'HTTP 502', time: '2026-12-10 10:15:00' },
    ],
  },
  {
    notify_no: 'NT26121000740', trace_id: 'tr_nt_740', biz_type: 3, event_type: 'REFUND_SUCCESS',
    order_no: 'RF2612100008', merchant_order_no: 'RC_EU_20261210_4410', merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    notify_url: 'https://api.rapidcama.com/webhooks/payin', sign_type: 'RSA2',
    payload_json: '{"event":"REFUND_SUCCESS","refund_no":"RF2612100008","order_no":"PI261210008905","refund_amount":"120.00","currency":"EUR"}',
    status: 3, retry_count: 0, max_retry_count: 8, manual_resend_count: 0, next_retry_at: '',
    last_http_status: 200, last_response_body: 'ok', last_error: '',
    succeeded_at: '2026-12-10 16:05:02', created_at: '2026-12-10 16:05:01',
    logs: [
      { attempt_no: 1, trigger: '首次自动', http_status: 200, cost_ms: 98, ok: 1, resp: 'ok', err: '', time: '2026-12-10 16:05:02' },
    ],
  },
];

// 2. 授权测试模拟回调审计记录（t_notify_mock_log）
window.TRADEGO_NOTIFY_MOCK_LOGS = [
  {
    mock_no: 'MK2612100003', merchant_no: 'M1090', merchant_name: '1090_rapidcama', biz_type: 1,
    mock_order_no: 'MOCK_PI_20261210_01', mock_status: 'SUCCESS',
    target_url: 'https://sandbox.rapidcama.com/webhooks/payin',
    http_status: 200, response_body: '{"received":true,"mock":true}', is_success: 1, error_msg: '', cost_ms: 168,
    operator: 'ops_superadmin', operator_source: 1, reason: '协助商户联调新 RSA2 公钥验签', created_at: '2026-12-10 15:30:10',
  },
  {
    mock_no: 'MK2612100002', merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail', biz_type: 2,
    mock_order_no: 'MOCK_PO_PARTIAL_09', mock_status: 'PARTIAL_SUCCESS',
    target_url: 'https://staging.novapay.mx/cb/payout',
    http_status: 200, response_body: 'SUCCESS', is_success: 1, error_msg: '', cost_ms: 214,
    operator: 'merchant_dev (M1098)', operator_source: 2, reason: '测试部分成功代付异步通知字段解析', created_at: '2026-12-10 11:18:45',
  },
];

// 3. 9 项核心微服务 /readyz 与 Outbox 健康状态
window.TRADEGO_SERVICE_HEALTH = [
  { name: 'gateway', label: '商户 OpenAPI 网关', port: 8001, status: 'UP', p95_ms: 28, outbox_pending: 0, outbox_dead: 0, version: 'v2.4.1' },
  { name: 'admin_api', label: '运营管理后端 API', port: 8002, status: 'UP', p95_ms: 42, outbox_pending: 0, outbox_dead: 0, version: 'v2.4.1' },
  { name: 'merchant', label: '商户与认证服务', port: 9001, status: 'UP', p95_ms: 19, outbox_pending: 0, outbox_dead: 0, version: 'v2.4.0' },
  { name: 'channel', label: '上游通道与路由服务', port: 9002, status: 'UP', p95_ms: 65, outbox_pending: 2, outbox_dead: 0, version: 'v2.4.2' },
  { name: 'ledger', label: '六池复式账务内核', port: 9003, status: 'UP', p95_ms: 34, outbox_pending: 0, outbox_dead: 0, version: 'v2.4.1' },
  { name: 'payin', label: '代收与国际卡收单服务', port: 9004, status: 'UP', p95_ms: 51, outbox_pending: 1, outbox_dead: 0, version: 'v2.4.1' },
  { name: 'payout', label: '代付防盗刷与出款服务', port: 9005, status: 'UP', p95_ms: 48, outbox_pending: 0, outbox_dead: 0, version: 'v2.4.0' },
  { name: 'notify', label: '商户异步回调引擎', port: 9006, status: 'WARN', p95_ms: 112, outbox_pending: 5, outbox_dead: 1, version: 'v2.4.0' },
  { name: 'im', label: 'IM 群机器人与指令服务', port: 9007, status: 'UP', p95_ms: 88, outbox_pending: 0, outbox_dead: 0, version: 'v2.4.0' },
];

// 4. IM 机器人应用凭证（t_im_bot）
window.TRADEGO_IM_BOTS = [
  { bot_code: 'TG_OPS_BOT', bot_name: 'TradeGo 运营与商户服务 Bot', im_platform: 1, bot_username: '@TradeGoOpsBot', webhook_url: 'https://cb.tradego.io/im/tg/ops', proxy_url: 'socks5://egress-sg-01:1080', status: 1, remark: '负责 Telegram 商户群指令交互与代付二次确认审批' },
  { bot_code: 'LARK_ALERT_BOT', bot_name: '飞书核心技术与风控告警机器人', im_platform: 2, bot_username: 'cli_a6f902e19c38', webhook_url: 'https://open.feishu.cn/open-apis/bot/v2/hook/9f2a***', proxy_url: '', status: 1, remark: '负责内部熔断、卡组织拒付红线、对账不平严重告警' },
  { bot_code: 'SLACK_FIN_BOT', bot_name: 'Slack 财务清算播报机器人', im_platform: 3, bot_username: 'tradego-finance', webhook_url: 'https://hooks.slack.com/services/T04***/B08***', proxy_url: '', status: 2, remark: '欧洲财务团队备用通道（当前停用）' },
];

// 5. IM 群配置与精细开关（t_im_group）
window.TRADEGO_IM_GROUPS = [
  {
    group_code: 'OPS_RISK_ALERT', group_name: '内部 · 风控与拒付熔断一级告警群', group_type: 1, im_platform: 2,
    bot_code: 'LARK_ALERT_BOT', external_chat_id: 'oc_9921f8a0c21b', merchant_no: '', channel_code: '', locale: 'zh-CN',
    subscribed_scenes: 'CREATE_FAIL,LATENCY,CIRCUIT_OPEN,DISPUTE_RATE,REFUND_TO_DISPUTE,BALANCE_DIFF',
    enable_balance_query: 1, enable_order_query: 1, enable_success_rate: 1, enable_fail_reason: 1, enable_payout_confirm: 1, enable_deposit_cmd: 0,
    authorized_users: ['@ops_superadmin', '@risk_lead', '@fin_lead'], status: 1, remark: '24×7 值班告警与高危风控处警群',
  },
  {
    group_code: 'MCH_1090_TG', group_name: '商户群 · 1090_rapidcama 专属VIP对接群', group_type: 2, im_platform: 1,
    bot_code: 'TG_OPS_BOT', external_chat_id: '-1002198810421', merchant_no: 'M1090', channel_code: '', locale: 'zh-CN',
    subscribed_scenes: 'BALANCE_LOW,PAYOUT_DOUBLE_CONFIRM,SUCCESS_RATE_HOURLY',
    enable_balance_query: 1, enable_order_query: 1, enable_success_rate: 1, enable_fail_reason: 0, enable_payout_confirm: 1, enable_deposit_cmd: 1,
    authorized_users: ['@fin_director_tg', '@rapidcama_cfo', '@ops_manager'], status: 1, remark: '允许群内查余额、查单、审批大额代付及提交内充单',
  },
  {
    group_code: 'CH_PAYPLUS_BR_TG', group_name: '通道群 · PayPlus 巴西技术排错群', group_type: 3, im_platform: 1,
    bot_code: 'TG_OPS_BOT', external_chat_id: '-1002904418820', merchant_no: '', channel_code: 'PAYPLUS_BR', locale: 'en-US',
    subscribed_scenes: 'CREATE_FAIL,LATENCY,CIRCUIT_OPEN',
    enable_balance_query: 0, enable_order_query: 1, enable_success_rate: 1, enable_fail_reason: 1, enable_payout_confirm: 0, enable_deposit_cmd: 0,
    authorized_users: ['@ops_channel_lead', '@payplus_noc'], status: 1, remark: '仅开放英文告警与通道查单，禁止任何资金指令',
  },
];

// 6. 多语言 IM 消息与卡片模板（t_im_template）
window.TRADEGO_IM_TEMPLATES = [
  { scene_code: 'ALERT_CREATE_FAIL', im_platform: 0, locale: 'zh-CN', version: 1, status: 1, title_tpl: '[严重] 通道连续创建失败预警 - {{.ChannelCode}}', body_tpl: '业务:{{.BizType}} | 通道:{{.ChannelCode}} | 窗口:{{.WindowMinutes}}分钟 | 失败:{{.FailCount}}/{{.TotalCount}} | 告警单号:{{.AlertNo}}' },
  { scene_code: 'ALERT_CHANNEL_LATENCY', im_platform: 0, locale: 'zh-CN', version: 1, status: 1, title_tpl: '[警告] 通道拉单 T1-T4 超时预警 - {{.ChannelCode}}', body_tpl: '通道:{{.ChannelCode}} | 超时阈值:{{.ThresholdMs}}ms | P95耗时:{{.P95Ms}}ms | 告警单号:{{.AlertNo}}' },
  { scene_code: 'ALERT_REFUND_TO_DISPUTE', im_platform: 2, locale: 'zh-CN', version: 2, status: 1, title_tpl: '[严重] 退款后转正式争议提醒 - {{.OrderNo}}', body_tpl: '商户:{{.MerchantNo}} | 原单:{{.OrderNo}} | 拒付单:{{.DisputeNo}} | 金额:{{.Amount}} {{.Currency}} | 已自动防重扣本金，请追扣争议费' },
  { scene_code: 'PAYOUT_DOUBLE_CONFIRM', im_platform: 1, locale: 'zh-CN', version: 3, status: 1, title_tpl: '[待确认] 大额/突发代付二次确认 - {{.OrderNo}}', body_tpl: '商户:{{.MerchantNo}} | 代付单:{{.OrderNo}} | 金额:{{.Amount}} {{.Currency}} | 原因:{{.TriggerReason}} | 请点击下方按钮审批（超时自动取消）' },
];

// 7. IM 消息投递记录（t_im_message_task）
window.TRADEGO_IM_MESSAGES = [
  { msg_no: 'IM2612100412', scene_code: 'PAYOUT_DOUBLE_CONFIRM', severity: 2, group_code: 'MCH_1090_TG', im_platform: 1, biz_ref_no: 'PO261210004809', title: '[待确认] 大额代付二次确认 - PO261210004809', status: 2, retry_count: 0, external_msg_id: 'tg_msg_99142', last_error: '', sent_at: '2026-12-10 16:32:19' },
  { msg_no: 'IM2612100398', scene_code: 'ALERT_CHANNEL_LATENCY', severity: 3, group_code: 'OPS_RISK_ALERT', im_platform: 2, biz_ref_no: 'AL261210008', title: '[严重] STRIPE_EU 14:00 P95 耗时 1480ms 触发熔断', status: 2, retry_count: 0, external_msg_id: 'om_7710248', last_error: '', sent_at: '2026-12-10 14:22:05' },
  { msg_no: 'IM2612100370', scene_code: 'ALERT_CREATE_FAIL', severity: 3, group_code: 'CH_PAYPLUS_BR_TG', im_platform: 1, biz_ref_no: 'AL261210004', title: '[CRITICAL] PAYPLUS_BR Payout Create Timeout Spike', status: 4, retry_count: 3, external_msg_id: '', last_error: 'socks5 proxy connection reset by peer', sent_at: '' },
];

// 8. IM 群双向指令与审批回调审计日志（t_im_command_log）
window.TRADEGO_IM_COMMANDS = [
  { cmd_no: 'IC2612100089', im_platform: 1, group_code: 'MCH_1090_TG', sender_username: '@fin_director_tg', command_type: 'PAYOUT_APPROVE', merchant_no: 'M1090', biz_ref_no: 'PO261210004812', raw_text: '/approve PO261210004812', exec_status: 1, reply_summary: '二次确认审批通过，卡片已原地更新为「已放行」，订单进入出款中', created_at: '2026-12-10 16:47:06' },
  { cmd_no: 'IC2612100074', im_platform: 1, group_code: 'MCH_1090_TG', sender_username: '@rapidcama_cfo', command_type: 'DEPOSIT_REQ', merchant_no: 'M1090', biz_ref_no: 'DP2612100004', raw_text: '/deposit 50000 USDT -> BRL tx:0x9f2a...8c41', exec_status: 1, reply_summary: '已幂等建单 DP2612100004（50,000 USDT → 291,000 BRL），待财务复核入账', created_at: '2026-12-10 15:40:12' },
  { cmd_no: 'IC2612100051', im_platform: 1, group_code: 'MCH_1090_TG', sender_username: '@unknown_guest99', command_type: 'BALANCE_QUERY', merchant_no: 'M1090', biz_ref_no: '', raw_text: '/balance', exec_status: 2, reply_summary: '鉴权拒绝：发送人不在本群 authorized_users 白名单内', created_at: '2026-12-10 13:12:40' },
  { cmd_no: 'IC2612100042', im_platform: 1, group_code: 'CH_PAYPLUS_BR_TG', sender_username: '@payplus_noc', command_type: 'ORDER_QUERY', merchant_no: '-', biz_ref_no: 'PP_PIX_889201441', raw_text: '/order PP_PIX_889201441', exec_status: 1, reply_summary: '返回脱敏状态：PI261210008912 (PAID, 1,250.00 BRL)', created_at: '2026-12-10 12:05:18' },
];

// 公共持久化工具
window.tradegoOpsStore = {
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
  esc(s) {
    return String(s == null ? '' : s).replace(/[&<>"']/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;', "'": '&#39;' }[c]));
  },
};
