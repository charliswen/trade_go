// 代收订单、拉单失败、退款、预拒付、正式拒付与案件时间轴共享演示数据（完全对齐 sql/trade_payin.sql）

window.TRADEGO_PAYIN_STATUS = {
  1: { label: '初始化', cls: 'badge-slate' },
  2: { label: '支付中 / 待3DS', cls: 'badge-warn' },
  3: { label: '预授权待请款', cls: 'badge-indigo' },
  4: { label: '交易成功', cls: 'badge-ok' },
  5: { label: '交易失败', cls: 'badge-err' },
  6: { label: '已关闭 / 超时', cls: 'badge-slate' },
  7: { label: '风控拒绝', cls: 'badge-err' },
  8: { label: '预授权已撤销', cls: 'badge-slate' },
};

window.TRADEGO_NOTIFY_STATUS = {
  0: { label: '未通知', cls: 'badge-slate' },
  1: { label: '通知中', cls: 'badge-warn' },
  2: { label: '通知成功', cls: 'badge-ok' },
  3: { label: '通知失败', cls: 'badge-err' },
};

window.TRADEGO_DEDUCT_STATUS = {
  0: { label: '无需扣款', cls: 'badge-slate' },
  1: { label: '待扣款', cls: 'badge-warn' },
  2: { label: '扣款中', cls: 'badge-indigo' },
  3: { label: '已扣款', cls: 'badge-ok' },
  4: { label: '扣款失败', cls: 'badge-err' },
  5: { label: '余额不足待补扣', cls: 'badge-err' },
  6: { label: '胜诉已退回', cls: 'badge-ok' },
};

window.TRADEGO_FAIL_STAGES = {
  1: '1:请求接收', 2: '2:参数校验', 3: '3:商户权限/配置', 4: '4:风控拦截',
  5: '5:渠道路由', 6: '6:上游请求', 7: '7:上游响应解析', 8: '8:平台落库',
};

// 1. 代收主订单（t_payin_order + t_payin_order_log）
window.TRADEGO_PAYIN_ORDERS = [
  {
    order_no: 'PI261210008912', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', app_id: 'APP_1090_PROD_01',
    merchant_order_no: 'RC_BR_20261210_9912', channel_order_no: 'PP_PIX_889201441', order_from: 1, trade_mode: 1,
    method_code: 'PIX', country_code: 'BR', currency: 'BRL', amount: '1250.00', actual_paid_amount: '1250.00',
    merchant_fee: '28.00', fee_rule_snapshot: '2.2% + 0.50 BRL', channel_cost_fee: '16.55', agent_commission: '0.00', channel_rebate: '1.25', platform_profit: '12.70',
    settle_currency: 'BRL', settle_amount: '1222.00', refunded_amount: '0.00', disputed_amount: '0.00',
    channel_code: 'PAYPLUS_BR', account_code: 'MID_PP_BR_01', integration_mode: 4,
    member_id: 'uid_br_90412', payer_name: 'Lucas Oliveira', payer_email: 'lucas.o@uol.com.br', client_ip: '177.84.12.91', risk_score: 12, risk_decision: 1,
    status: 4, ledger_status: 1, notify_status: 2, subject: 'SaaS Annual Pro Plan',
    paid_at: '2026-12-10 16:45:12', created_at: '2026-12-10 16:44:30',
    logs: [
      { time: '2026-12-10 16:44:30', event: '下单创建', from: '-', to: '初始化', actor: '商户API', trace: 'tr_pi_8912_1', remark: '命中商户全局 PIX (BRL) 路由 → MID_PP_BR_01' },
      { time: '2026-12-10 16:44:31', event: '上游提交响应', from: '初始化', to: '支付中', actor: '系统', trace: 'tr_pi_8912_2', remark: 'PayPlus 返回 PIX QRCode 与上游单号 PP_PIX_889201441' },
      { time: '2026-12-10 16:45:12', event: '上游异步回调', from: '支付中', to: '交易成功', actor: '上游回调', trace: 'tr_pi_8912_3', remark: '验签通过，实付 1,250.00 BRL，已入账 D0 可用池' },
      { time: '2026-12-10 16:45:13', event: '商户回调回写', from: '交易成功', to: '交易成功', actor: '系统', trace: 'tr_pi_8912_4', remark: 'POST https://api.rapidcama.com/webhooks/payin 返回 HTTP 200' },
    ],
  },
  {
    order_no: 'PI261210008905', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', app_id: 'APP_1090_EU_02',
    merchant_order_no: 'RC_EU_20261210_4410', channel_order_no: 'STR_EU_99812031', order_from: 1, trade_mode: 1,
    method_code: 'CARD_VISA', country_code: 'DE', currency: 'EUR', amount: '480.00', actual_paid_amount: '480.00',
    merchant_fee: '15.66', fee_rule_snapshot: 'APP_1090_EU_02 覆盖: 3.2% + 0.30 EUR', channel_cost_fee: '10.90', agent_commission: '0.00', channel_rebate: '0.00', platform_profit: '4.76',
    settle_currency: 'EUR', settle_amount: '464.34', refunded_amount: '120.00', disputed_amount: '0.00',
    channel_code: 'STRIPE_EU', account_code: 'MID_EU_CARD_03', integration_mode: 1,
    member_id: 'uid_de_3301', payer_name: 'Hannah Becker', payer_email: 'hannah.b@web.de', client_ip: '18.194.22.51', risk_score: 26, risk_decision: 1,
    status: 4, ledger_status: 2, notify_status: 2, subject: 'Digital License Bundle',
    paid_at: '2026-12-10 15:22:08', created_at: '2026-12-10 15:20:44',
    logs: [
      { time: '2026-12-10 15:20:44', event: '下单创建', from: '-', to: '支付中', actor: '商户API', trace: 'tr_pi_8905_1', remark: '命中应用覆盖 APP_1090_EU_02 → MID_EU_CARD_03' },
      { time: '2026-12-10 15:22:08', event: '上游异步回调', from: '支付中', to: '交易成功', actor: '上游回调', trace: 'tr_pi_8905_2', remark: '3DSv2 认证通过并完成扣款，计入 T+1 待结算池' },
      { time: '2026-12-10 16:05:00', event: '部分退款联动', from: '交易成功', to: '交易成功', actor: '运营人员', trace: 'tr_pi_8905_3', remark: '退款单 RF2612100008 部分退款 120.00 EUR 成功' },
    ],
  },
  {
    order_no: 'PI261210008894', merchant_id: 1098, merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail', app_id: 'APP_1098_MX_01',
    merchant_order_no: 'NP_MX_7748201', channel_order_no: 'HP_SPEI_6629104', order_from: 1, trade_mode: 1,
    method_code: 'SPEI', country_code: 'MX', currency: 'MXN', amount: '18500.00', actual_paid_amount: '18500.00',
    merchant_fee: '466.50', fee_rule_snapshot: '2.5% + 4.00 MXN', channel_cost_fee: '281.50', agent_commission: '111.00', channel_rebate: '0.00', platform_profit: '74.00',
    settle_currency: 'MXN', settle_amount: '18033.50', refunded_amount: '0.00', disputed_amount: '0.00',
    channel_code: 'HAIPAY_MX', account_code: 'MID_HP_MX_01', integration_mode: 4,
    member_id: 'mx_user_8812', payer_name: 'Diego Ramírez', payer_email: 'diego.r@novapay.mx', client_ip: '189.203.88.14', risk_score: 18, risk_decision: 1,
    status: 4, ledger_status: 1, notify_status: 3, subject: 'Wholesale Electronics Top-up',
    paid_at: '2026-12-10 14:15:40', created_at: '2026-12-10 14:10:02',
    logs: [
      { time: '2026-12-10 14:10:02', event: '下单创建', from: '-', to: '支付中', actor: '商户API', trace: 'tr_pi_8894_1', remark: '生成 CLABE 虚拟收款账号' },
      { time: '2026-12-10 14:15:40', event: '上游异步回调', from: '支付中', to: '交易成功', actor: '上游回调', trace: 'tr_pi_8894_2', remark: 'SPEI 到账确认，代理 AG1001 分润 111.00 MXN' },
      { time: '2026-12-10 14:16:12', event: '商户回调失败', from: '交易成功', to: '交易成功', actor: '系统', trace: 'tr_pi_8894_3', remark: '目标 URL 返回 HTTP 502 Bad Gateway，已进入阶梯重试队列' },
    ],
  },
  {
    order_no: 'PI261210008870', merchant_id: 1104, merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH', app_id: 'APP_1104_EU_01',
    merchant_order_no: 'EC_ORD_20261210_08', channel_order_no: 'STR_AUTH_551290', order_from: 1, trade_mode: 2,
    method_code: 'CARD_VISA', country_code: 'DE', currency: 'EUR', amount: '1200.00', actual_paid_amount: '1200.00',
    merchant_fee: '43.55', fee_rule_snapshot: '3.6% + 0.35 EUR (AUTH_ONLY)', channel_cost_fee: '26.80', agent_commission: '0.00', channel_rebate: '0.00', platform_profit: '16.75',
    settle_currency: 'EUR', settle_amount: '1156.45', refunded_amount: '0.00', disputed_amount: '0.00',
    channel_code: 'STRIPE_EU', account_code: 'MID_EU_CARD_03', integration_mode: 2,
    member_id: 'ec_vip_019', payer_name: 'Maximilian Braun', payer_email: 'm.braun@eurocraft.de', client_ip: '18.194.22.101', risk_score: 21, risk_decision: 1,
    status: 3, ledger_status: 0, notify_status: 2, subject: 'Custom Furniture Deposit (Pre-Auth)',
    paid_at: '', created_at: '2026-12-10 12:30:11',
    logs: [
      { time: '2026-12-10 12:30:11', event: '下单创建', from: '-', to: '支付中', actor: '商户API', trace: 'tr_pi_8870_1', remark: '预授权模式 AUTH_ONLY，冻结持卡人额度 1,200.00 EUR' },
      { time: '2026-12-10 12:30:48', event: '上游异步回调', from: '支付中', to: '预授权待请款', actor: '上游回调', trace: 'tr_pi_8870_2', remark: '预授权锁定成功，需在 7 日内发起请款或撤销' },
    ],
  },
  {
    order_no: 'PI261210008851', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', app_id: 'APP_1090_PROD_01',
    merchant_order_no: 'RC_SB_TEST_1210_01', channel_order_no: 'SB_MOCK_908851', order_from: 4, trade_mode: 1,
    method_code: 'CARD_VISA', country_code: 'US', currency: 'USD', amount: '99.00', actual_paid_amount: '0.00',
    merchant_fee: '4.16', fee_rule_snapshot: '沙盒测试费率 3.8% + 0.40 USD', channel_cost_fee: '0.00', agent_commission: '0.00', channel_rebate: '0.00', platform_profit: '0.00',
    settle_currency: 'USD', settle_amount: '94.84', refunded_amount: '0.00', disputed_amount: '0.00',
    channel_code: 'SANDBOX', account_code: 'MID_SANDBOX_01', integration_mode: 1,
    member_id: 'qa_tester_01', payer_name: 'Sandbox Tester', payer_email: 'qa@rapidcama.com', client_ip: '54.232.118.42', risk_score: 0, risk_decision: 1,
    status: 2, ledger_status: 0, notify_status: 0, subject: 'Sandbox Checkout Integration Test',
    paid_at: '', created_at: '2026-12-10 16:58:02',
    logs: [
      { time: '2026-12-10 16:58:02', event: '下单创建', from: '-', to: '支付中', actor: '测试网关', trace: 'tr_pi_8851_1', remark: '沙盒收银台已就绪，可通过收银台或后台按钮模拟成功/失败回调' },
    ],
  },
  {
    order_no: 'PI261209007420', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', app_id: 'APP_1090_PROD_01',
    merchant_order_no: 'RC_US_20261209_7420', channel_order_no: 'PP_US_77120412', order_from: 1, trade_mode: 1,
    method_code: 'CARD_VISA', country_code: 'US', currency: 'USD', amount: '650.00', actual_paid_amount: '650.00',
    merchant_fee: '25.10', fee_rule_snapshot: '3.8% + 0.40 USD', channel_cost_fee: '16.50', agent_commission: '0.00', channel_rebate: '0.00', platform_profit: '8.60',
    settle_currency: 'USD', settle_amount: '624.90', refunded_amount: '0.00', disputed_amount: '650.00',
    channel_code: 'PAYPLUS_US', account_code: 'MID_PP_US_02', integration_mode: 1,
    member_id: 'uid_us_41209', payer_name: 'Ethan Brooks', payer_email: 'ebrooks@mail.com', client_ip: '104.28.19.44', risk_score: 54, risk_decision: 1,
    status: 4, ledger_status: 2, notify_status: 2, subject: 'Cloud Credits Pack',
    paid_at: '2026-12-09 18:14:20', created_at: '2026-12-09 18:13:02',
    logs: [
      { time: '2026-12-09 18:14:20', event: '上游异步回调', from: '支付中', to: '交易成功', actor: '上游回调', trace: 'tr_pi_7420_1', remark: '扣款成功' },
      { time: '2026-12-10 10:05:11', event: '正式拒付关联', from: '交易成功', to: '交易成功', actor: '上游回调', trace: 'tr_pi_7420_2', remark: '收到 Visa 10.4 正式拒付 CB2612100001，已生成待抗辩案件' },
    ],
  },
  {
    order_no: 'PI261209007311', merchant_id: 1112, merchant_no: 'M1112', merchant_name: 'FlashGaming Studio HK', app_id: 'APP_1112_HK_01',
    merchant_order_no: 'FG_HK_992011', channel_order_no: '', order_from: 1, trade_mode: 1,
    method_code: 'CARD_VISA', country_code: 'HK', currency: 'USD', amount: '2400.00', actual_paid_amount: '0.00',
    merchant_fee: '0.00', fee_rule_snapshot: '-', channel_cost_fee: '0.00', agent_commission: '0.00', channel_rebate: '0.00', platform_profit: '0.00',
    settle_currency: 'USD', settle_amount: '0.00', refunded_amount: '0.00', disputed_amount: '0.00',
    channel_code: '', account_code: '', integration_mode: 2,
    member_id: 'fg_u_8120', payer_name: 'Guest User', payer_email: 'anon@temp-mail.io', client_ip: '45.142.212.88', risk_score: 92, risk_decision: 2,
    status: 7, ledger_status: 0, notify_status: 2, fail_reason: '风控规则命中：高危黑名单 IP 段 + 临时邮箱 + 单卡 10 分钟高频试探',
    subject: 'Game Diamonds 100k',
    paid_at: '', created_at: '2026-12-09 09:42:18',
    logs: [
      { time: '2026-12-09 09:42:18', event: '风控拒绝', from: '初始化', to: '风控拒绝', actor: '系统', trace: 'tr_pi_7311_1', remark: '风控评分 92 >= 拒绝阈值 80，未向上游发单直接拦截' },
    ],
  },
];

// 2. 代收拉单失败记录（t_payin_create_fail）
window.TRADEGO_PAYIN_CREATE_FAILS = [
  {
    fail_no: 'PF2612100021', merchant_no: 'M1090', merchant_name: '1090_rapidcama', merchant_order_no: 'RC_BR_ERR_0912',
    method_code: 'PIX', currency: 'BRL', amount: '85000.00', channel_code: '', fail_stage: 3,
    std_error_code: 'MERCHANT_SINGLE_LIMIT_EXCEEDED', raw_error_code: '',
    fail_reason: '下单金额 85,000.00 BRL 超过商户 PIX 单笔最大限额 50,000.00 BRL',
    handle_status: 0, created_at: '2026-12-10 16:22:08',
  },
  {
    fail_no: 'PF2612100018', merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail', merchant_order_no: 'NP_MX_ERR_4401',
    method_code: 'SPEI', currency: 'MXN', amount: '12000.00', channel_code: 'HAIPAY_MX', fail_stage: 6,
    std_error_code: 'UPSTREAM_TIMEOUT', raw_error_code: 'HTTP_504_GATEWAY_TIMEOUT',
    fail_reason: '上游通道 MID_HP_MX_01 响应超时 (>5000ms)，已计入熔断器失败计数',
    handle_status: 1, created_at: '2026-12-10 13:51:44',
  },
  {
    fail_no: 'PF2612100011', merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH', merchant_order_no: 'EC_ERR_USD_02',
    method_code: 'CARD_VISA', currency: 'USD', amount: '320.00', channel_code: '', fail_stage: 3,
    std_error_code: 'APP_CURRENCY_NOT_ALLOWED', raw_error_code: '',
    fail_reason: '应用 APP_1104_EU_01 仅允许交易币种 [EUR]，拒绝 USD 下单请求',
    handle_status: 2, created_at: '2026-12-10 09:14:29',
  },
  {
    fail_no: 'PF2612090089', merchant_no: 'M1112', merchant_name: 'FlashGaming Studio HK', merchant_order_no: 'FG_HK_991990',
    method_code: 'CARD_VISA', currency: 'USD', amount: '500.00', channel_code: '', fail_stage: 3,
    std_error_code: 'MERCHANT_STATUS_FROZEN', raw_error_code: '',
    fail_reason: '商户当前处于「冻结」状态，API 网关已拒绝建单',
    handle_status: 2, created_at: '2026-12-09 19:03:12',
  },
];

// 3. 代收退款单（t_payin_refund）
window.TRADEGO_PAYIN_REFUNDS = [
  {
    refund_no: 'RF2612100009', order_no: 'PI261210008912', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    merchant_order_no: 'RC_BR_20261210_9912', merchant_refund_no: 'MREF_BR_009', channel_code: 'PAYPLUS_BR', channel_refund_no: 'PP_RF_992014',
    method_code: 'PIX', currency: 'BRL', order_amount: '1250.00', refund_amount: '250.00', refund_fee: '1.00', channel_refund_cost: '0.50', merchant_deduct_amount: '251.00',
    reason_code: 3, reason_detail: '消费者申请部分差价退回（商户后台发起）', source_pre_dispute_no: '',
    status: 2, deduct_status: 2, ledger_journal_no: '', pending_deduct_no: '', fail_reason: '', operator_type: 3,
    completed_at: '', created_at: '2026-12-10 17:02:11',
  },
  {
    refund_no: 'RF2612100008', order_no: 'PI261210008905', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    merchant_order_no: 'RC_EU_20261210_4410', merchant_refund_no: 'MREF_EU_008', channel_code: 'STRIPE_EU', channel_refund_no: 're_3Q8812EU',
    method_code: 'CARD_VISA', currency: 'EUR', order_amount: '480.00', refund_amount: '120.00', refund_fee: '1.50', channel_refund_cost: '0.80', merchant_deduct_amount: '121.50',
    reason_code: 3, reason_detail: '商户与消费者协商部分退款 120 EUR', source_pre_dispute_no: '',
    status: 3, deduct_status: 3, ledger_journal_no: 'LD26121000411', pending_deduct_no: '', fail_reason: '', operator_type: 2,
    completed_at: '2026-12-10 16:05:00', created_at: '2026-12-10 16:02:18',
  },
  {
    refund_no: 'RF2612100005', order_no: 'PI261208006102', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    merchant_order_no: 'RC_US_20261208_6102', merchant_refund_no: 'AUTO_PD_002', channel_code: 'PAYPLUS_US', channel_refund_no: 'PP_RF_774102',
    method_code: 'CARD_VISA', currency: 'USD', order_amount: '180.00', refund_amount: '180.00', refund_fee: '2.00', channel_refund_cost: '1.00', merchant_deduct_amount: '182.00',
    reason_code: 4, reason_detail: '预拒付 PD2612100002 (Ethoca) 触发自动全额退款止损', source_pre_dispute_no: 'PD2612100002',
    status: 3, deduct_status: 3, ledger_journal_no: 'LD26121000192', pending_deduct_no: '', fail_reason: '', operator_type: 1,
    completed_at: '2026-12-10 11:18:40', created_at: '2026-12-10 11:15:02',
  },
  {
    refund_no: 'RF2612090014', order_no: 'PI261207005201', merchant_id: 1112, merchant_no: 'M1112', merchant_name: 'FlashGaming Studio HK',
    merchant_order_no: 'FG_HK_882019', merchant_refund_no: 'AUTO_PD_003', channel_code: 'PAYPLUS_US', channel_refund_no: '',
    method_code: 'CARD_VISA', currency: 'USD', order_amount: '320.00', refund_amount: '320.00', refund_fee: '2.00', channel_refund_cost: '1.00', merchant_deduct_amount: '322.00',
    reason_code: 4, reason_detail: '预拒付 PD2612090003 联动退款：上游返回失败且商户可用余额不足', source_pre_dispute_no: 'PD2612090003',
    status: 4, deduct_status: 5, ledger_journal_no: '', pending_deduct_no: 'PDED261209004', fail_reason: 'UPSTREAM_REFUND_WINDOW_CLOSED: 原单已进入发卡行拒付锁定期，且商户可用余额为 0', operator_type: 1,
    completed_at: '', created_at: '2026-12-09 20:41:09',
  },
];

// 4. 预拒付管理（t_payin_pre_dispute）
window.TRADEGO_PAYIN_PRE_DISPUTES = [
  {
    pre_dispute_no: 'PD2612100004', channel_code: 'PAYPLUS_US', upstream_case_no: 'ETH_20261210_9918', match_status: 1,
    order_no: 'PI261210008905', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', merchant_order_no: 'RC_EU_20261210_4410',
    card_scheme: 'VISA', method_code: 'CARD_VISA', currency: 'EUR', order_amount: '480.00', pre_dispute_amount: '360.00',
    reason_code: 'ETHOCA-FRAUD', reason_desc: 'Ethoca 预警：持卡人向发卡行申报未授权交易，24h 内退款可避免升级正式拒付',
    notified_at: '2026-12-10 16:30:00', sla_due: '2026-12-11 16:30:00', handle_mode: 2,
    refund_no: '', refund_amount: '0.00', refund_status: 0, refund_fail_reason: '',
    pre_dispute_fee: '15.00', channel_cost_fee: '10.00', merchant_deduct_amount: '15.00', deduct_status: 1, ledger_journal_no: '',
    status: 1, // 1:待处理 2:自动退款中 3:退款失败待跟进 4:已解决/不计拒付率 5:已转正式拒付 6:已关闭
    converted_dispute_no: '', created_at: '2026-12-10 16:30:05',
  },
  {
    pre_dispute_no: 'PD2612100003', channel_code: 'STRIPE_EU', upstream_case_no: 'RDR_20261210_4402', match_status: 2,
    order_no: '', merchant_id: 0, merchant_no: '-', merchant_name: '待人工匹配原单', merchant_order_no: '',
    card_scheme: 'MASTERCARD', method_code: 'CARD_VISA', currency: 'EUR', order_amount: '0.00', pre_dispute_amount: '215.00',
    reason_code: 'VERIFI-RDR-4853', reason_desc: 'Verifi RDR 预警：上游仅推送 ARN 与卡号后四位 *4242，系统自动匹配失败，需人工关联原单（未匹配禁止自动扣费）',
    notified_at: '2026-12-10 14:18:22', sla_due: '2026-12-11 14:18:22', handle_mode: 2,
    refund_no: '', refund_amount: '0.00', refund_status: 0, refund_fail_reason: '',
    pre_dispute_fee: '15.00', channel_cost_fee: '10.00', merchant_deduct_amount: '0.00', deduct_status: 0, ledger_journal_no: '',
    status: 1, converted_dispute_no: '', created_at: '2026-12-10 14:18:25',
  },
  {
    pre_dispute_no: 'PD2612100002', channel_code: 'PAYPLUS_US', upstream_case_no: 'ETH_20261210_1102', match_status: 1,
    order_no: 'PI261208006102', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', merchant_order_no: 'RC_US_20261208_6102',
    card_scheme: 'VISA', method_code: 'CARD_VISA', currency: 'USD', order_amount: '180.00', pre_dispute_amount: '180.00',
    reason_code: 'ETHOCA-13.1', reason_desc: '持卡人称未收到服务，已触发自动全额退款并通知卡组拦截正式拒付',
    notified_at: '2026-12-10 11:14:50', sla_due: '2026-12-11 11:14:50', handle_mode: 1,
    refund_no: 'RF2612100005', refund_amount: '180.00', refund_status: 2, refund_fail_reason: '',
    pre_dispute_fee: '15.00', channel_cost_fee: '10.00', merchant_deduct_amount: '197.00', deduct_status: 3, ledger_journal_no: 'LD26121000192',
    status: 4, converted_dispute_no: '', created_at: '2026-12-10 11:14:55',
  },
  {
    pre_dispute_no: 'PD2612090003', channel_code: 'PAYPLUS_US', upstream_case_no: 'ETH_20261209_8812', match_status: 1,
    order_no: 'PI261207005201', merchant_id: 1112, merchant_no: 'M1112', merchant_name: 'FlashGaming Studio HK', merchant_order_no: 'FG_HK_882019',
    card_scheme: 'VISA', method_code: 'CARD_VISA', currency: 'USD', order_amount: '320.00', pre_dispute_amount: '320.00',
    reason_code: 'ETHOCA-10.4', reason_desc: '自动退款失败（发卡行已锁单），不得直接关单，需人工跟进或转正式拒付',
    notified_at: '2026-12-09 20:40:00', sla_due: '2026-12-10 20:40:00', handle_mode: 1,
    refund_no: 'RF2612090014', refund_amount: '0.00', refund_status: 3, refund_fail_reason: '原单已进入发卡行拒付锁定期，且商户余额不足',
    pre_dispute_fee: '15.00', channel_cost_fee: '10.00', merchant_deduct_amount: '15.00', deduct_status: 5, ledger_journal_no: '',
    status: 3, converted_dispute_no: '', created_at: '2026-12-09 20:40:05',
  },
];

// 5. 正式拒付管理（t_payin_dispute + t_payin_case_timeline）
window.TRADEGO_PAYIN_DISPUTES = [
  {
    dispute_no: 'CB2612100001', channel_code: 'PAYPLUS_US', upstream_case_no: 'V_CB_88920144', match_status: 1,
    order_no: 'PI261209007420', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', merchant_order_no: 'RC_US_20261209_7420',
    member_id: 'uid_us_41209', card_scheme: 'VISA', method_code: 'CARD_VISA', currency: 'USD',
    order_amount: '650.00', dispute_amount: '650.00', reason_code: 'Visa 10.4', reason_desc: 'Other Fraud – Card-Absent Environment（无卡欺诈争议）',
    notified_at: '2026-12-10 10:05:11', source_pre_dispute_no: '', is_after_refund: 0, related_refund_no: '', refunded_amount_snapshot: '0.00',
    support_evidence: 1, evidence_due_at: '2026-12-17 23:59', evidence_status: 1, evidence_files: [],
    dispute_principal_deduct: '650.00', dispute_fee: '25.00', channel_cost_fee: '18.00', merchant_deduct_amount: '675.00',
    deduct_status: 3, ledger_journal_no: 'LD26121000108', reverse_journal_no: '',
    status: 1, // 1:待处理 2:举证抗辩中 3:胜诉 4:败诉 5:商户接受不抗辩 6:已撤销
    count_in_cb_rate: 1,
    timeline: [
      { time: '2026-12-10 10:05:11', action: 'CREATE', source: '上游通知', detail: '收到 PayPlus 正式拒付通知（Visa 10.4），自动匹配原单 PI261209007420' },
      { time: '2026-12-10 10:05:13', action: 'DEDUCT', source: '系统自动', detail: '已扣减商户本金 650.00 USD + 拒付处理费 25.00 USD（凭证 LD26121000108）' },
    ],
  },
  {
    dispute_no: 'CB2612100002', channel_code: 'STRIPE_EU', upstream_case_no: 'dp_1Q9920EU', match_status: 1,
    order_no: 'PI261208006102', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', merchant_order_no: 'RC_US_20261208_6102',
    member_id: 'uid_us_1102', card_scheme: 'VISA', method_code: 'CARD_VISA', currency: 'USD',
    order_amount: '180.00', dispute_amount: '180.00', reason_code: 'Visa 13.1', reason_desc: 'Merchandise/Services Not Received — ⚠️ 退款转争议：原单已通过 RF2612100005 全额退款，本金应扣 0（防重复扣本金）',
    notified_at: '2026-12-10 15:10:00', source_pre_dispute_no: 'PD2612100002', is_after_refund: 1, related_refund_no: 'RF2612100005', refunded_amount_snapshot: '180.00',
    support_evidence: 1, evidence_due_at: '2026-12-18 23:59', evidence_status: 1, evidence_files: ['RF2612100005_ARN_proof.pdf'],
    dispute_principal_deduct: '0.00', dispute_fee: '25.00', channel_cost_fee: '15.00', merchant_deduct_amount: '25.00',
    deduct_status: 3, ledger_journal_no: 'LD26121000388', reverse_journal_no: '',
    status: 2, count_in_cb_rate: 1,
    timeline: [
      { time: '2026-12-10 15:10:00', action: 'ALERT', source: '系统自动', detail: '检测到原单已全额退款 180.00 USD，触发「退款转争议」提醒，拒付本金自动置 0 防重复扣款' },
      { time: '2026-12-10 15:25:19', action: 'SUBMIT_EVIDENCE', source: '运营人工', detail: '已上传退款凭证 RF2612100005_ARN_proof.pdf 提交抗辩' },
    ],
  },
  {
    dispute_no: 'CB2612060008', channel_code: 'STRIPE_EU', upstream_case_no: 'dp_1Q7740DE', match_status: 1,
    order_no: 'PI261201003011', merchant_id: 1104, merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH', merchant_order_no: 'EC_ORD_20261201_88',
    member_id: 'ec_u_88', card_scheme: 'MASTERCARD', method_code: 'CARD_VISA', currency: 'EUR',
    order_amount: '390.00', dispute_amount: '390.00', reason_code: 'MC 4837', reason_desc: 'No Cardholder Authorization — 3DSv2 ECI=05 责任转移抗辩胜诉',
    notified_at: '2026-12-06 09:00:00', source_pre_dispute_no: '', is_after_refund: 0, related_refund_no: '', refunded_amount_snapshot: '0.00',
    support_evidence: 1, evidence_due_at: '2026-12-13 23:59', evidence_status: 2, evidence_files: ['3ds_cavv_log.json', 'delivery_sign_dhl.pdf'],
    dispute_principal_deduct: '390.00', dispute_fee: '25.00', channel_cost_fee: '15.00', merchant_deduct_amount: '415.00',
    deduct_status: 6, ledger_journal_no: 'LD26120600044', reverse_journal_no: 'LD26120900599',
    status: 3, count_in_cb_rate: 0,
    timeline: [
      { time: '2026-12-06 09:00:00', action: 'CREATE', source: '上游通知', detail: '收到 Mastercard 4837 拒付并扣款 415.00 EUR' },
      { time: '2026-12-07 11:20:00', action: 'SUBMIT_EVIDENCE', source: '运营人工', detail: '提交 3DSv2 CAVV 认证日志与 DHL 签收单' },
      { time: '2026-12-09 18:40:00', action: 'STATUS_CHANGE', source: '上游通知', detail: '发卡行裁决胜诉！已通过反向凭证 LD26120900599 退还商户 390.00 EUR 本金' },
    ],
  },
  {
    dispute_no: 'CB2612050003', channel_code: 'PAYPLUS_US', upstream_case_no: 'V_CB_7710021', match_status: 1,
    order_no: 'PI261202001904', merchant_id: 1112, merchant_no: 'M1112', merchant_name: 'FlashGaming Studio HK', merchant_order_no: 'FG_HK_771002',
    member_id: 'fg_u_441', card_scheme: 'VISA', method_code: 'CARD_VISA', currency: 'USD',
    order_amount: '450.00', dispute_amount: '450.00', reason_code: 'Visa 10.4', reason_desc: '虚拟充值订单无有效交付签收证明，发卡行裁决败诉',
    notified_at: '2026-12-05 14:20:00', source_pre_dispute_no: '', is_after_refund: 0, related_refund_no: '', refunded_amount_snapshot: '0.00',
    support_evidence: 1, evidence_due_at: '2026-12-12 23:59', evidence_status: 2, evidence_files: ['ip_device_log.txt'],
    dispute_principal_deduct: '450.00', dispute_fee: '30.00', channel_cost_fee: '20.00', merchant_deduct_amount: '480.00',
    deduct_status: 5, ledger_journal_no: '', pending_deduct_no: 'PDED261205009', reverse_journal_no: '',
    status: 4, count_in_cb_rate: 1,
    timeline: [
      { time: '2026-12-05 14:20:00', action: 'CREATE', source: '上游通知', detail: '商户余额不足，生成待补扣单 PDED261205009 (480.00 USD)' },
      { time: '2026-12-08 16:00:00', action: 'STATUS_CHANGE', source: '上游通知', detail: '抗辩败诉，正式计入商户拒付率' },
    ],
  },
];
