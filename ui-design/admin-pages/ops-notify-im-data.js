// 商户 Webhook 通知、白名单连通性探测、8 核心微服务 /readyz 与 7 类安全控制心跳（PCI DSS v4.0.1 L1）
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

// 2. 商户白名单回调连通性探测记录（生产仅限已报备白名单 HTTPS 探活，严格隔离非生产沙盒）
window.TRADEGO_NOTIFY_MOCK_LOGS = [
  {
    mock_no: 'MK2612100003', merchant_no: 'M1090', merchant_name: '1090_rapidcama', biz_type: 1,
    mock_order_no: 'PING_PI_20261210_01', mock_status: 'WEBHOOK_VERIFY',
    target_url: 'https://api.rapidcama.com/webhooks/payin',
    http_status: 200, response_body: '{"received":true,"verify":true}', is_success: 1, error_msg: '', cost_ms: 168,
    operator: 'ops_superadmin', operator_source: 1, reason: '验证商户生产代收回调白名单与新 RSA2 公钥验签', created_at: '2026-12-10 15:30:10',
  },
  {
    mock_no: 'MK2612100002', merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail', biz_type: 2,
    mock_order_no: 'PING_PO_20261210_02', mock_status: 'WEBHOOK_VERIFY',
    target_url: 'https://pay.novapay.mx/cb/payout',
    http_status: 200, response_body: 'SUCCESS', is_success: 1, error_msg: '', cost_ms: 214,
    operator: 'ops_superadmin', operator_source: 1, reason: '验证商户生产代付回调地址 TLS 1.3 连通性', created_at: '2026-12-10 11:18:45',
  },
];

// 3. 8 项生产核心服务 /readyz 与 Outbox 健康状态（PCI P0-0：生产集群已移除 im-rpc）
window.TRADEGO_SERVICE_HEALTH = [
  { name: 'gateway', label: '商户 OpenAPI 网关', port: 18091, status: 'UP', p95_ms: 28, outbox_pending: 0, outbox_dead: 0, version: 'v2.4.1' },
  { name: 'admin_api', label: '运营管理后端 BFF', port: 18090, status: 'UP', p95_ms: 42, outbox_pending: 0, outbox_dead: 0, version: 'v2.4.1' },
  { name: 'merchant', label: '商户与认证服务', port: 19001, status: 'UP', p95_ms: 19, outbox_pending: 0, outbox_dead: 0, version: 'v2.4.0' },
  { name: 'channel', label: '上游通道与路由服务', port: 19002, status: 'UP', p95_ms: 65, outbox_pending: 2, outbox_dead: 0, version: 'v2.4.2' },
  { name: 'ledger', label: '六池复式账务内核（零出站）', port: 19003, status: 'UP', p95_ms: 34, outbox_pending: 0, outbox_dead: 0, version: 'v2.4.1' },
  { name: 'payin', label: '代收与国际卡收单服务', port: 19004, status: 'UP', p95_ms: 51, outbox_pending: 1, outbox_dead: 0, version: 'v2.4.1' },
  { name: 'payout', label: '代付防盗刷与出款服务', port: 19005, status: 'UP', p95_ms: 48, outbox_pending: 0, outbox_dead: 0, version: 'v2.4.0' },
  { name: 'notify', label: '商户异步回调引擎', port: 19007, status: 'WARN', p95_ms: 112, outbox_pending: 5, outbox_dead: 1, version: 'v2.4.0' },
];

// 4. PCI DSS v4.0.1 Level 1 Service Provider 专属 7 类安全控制心跳（Req 10.7.1 & 10.7.2）
window.TRADEGO_SECURITY_CONTROLS = [
  { code: 'SC-01', name: 'AWS WAF (Block) & Network Firewall', status: 'HEALTHY', heartbeat: '2026-12-10 21:34:55', detail: '全部公网入口处于主动 Block 模式，出站白名单与 DNS 威胁情报正常' },
  { code: 'SC-02', name: 'Amazon GuardDuty & EKS Runtime', status: 'HEALTHY', heartbeat: '2026-12-10 21:34:50', detail: '运行时威胁与 Malware Protection 探针全节点在线' },
  { code: 'SC-03', name: 'SIEM / CloudTrail / S3 Object Lock', status: 'HEALTHY', heartbeat: '2026-12-10 21:34:58', detail: '日志采集延迟 1.8s（<5m 告警线），WORM 合规留存 365 天生效' },
  { code: 'SC-04', name: '自托管 HashiCorp Vault (Raft 3-of-5)', status: 'HEALTHY', heartbeat: '2026-12-10 21:34:57', detail: '3 节点 Raft 已解封，VersionedAEAD 密钥环通过 tmpfs 内存注入正常' },
  { code: 'SC-05', name: 'EKS 节点 FIM 文件完整性监控', status: 'HEALTHY', heartbeat: '2026-12-10 21:34:44', detail: '全部 Worker 节点 FIM 心跳正常，无未授权核心文件变更' },
  { code: 'SC-06', name: 'NetworkPolicy / SG 分段漂移检测', status: 'HEALTHY', heartbeat: '2026-12-10 21:34:20', detail: 'NSC-01~NSC-06 规则与基线哈希 100% 一致，零漂移' },
  { code: 'SC-07', name: 'web/checkout 支付页篡改 Canary 探针', status: 'HEALTHY', heartbeat: '2026-12-10 21:30:00', detail: 'CSP/HSTS 响应头与 SRI SHA-384 清单比对通过（Req 6.4.3 / 11.6.1）' },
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
