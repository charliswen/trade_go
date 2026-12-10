// 商户列表与商户全景工作台共享演示数据（完全对齐 trade_go 真实商户/代理/六池/KYB/API应用模型）

window.TRADEGO_MERCHANT_GROUPS = [
  {
    id: 1,
    group_name: '拉美 VIP 大客组',
    priority: 100,
    status: 1, // 1:启用 2:停用
    risk_level: 'LOW', // LOW | NORMAL | STRICT
    payin_policy: 'BRL · 巴西主力代收策略模板',
    payout_policy: 'BRL · 巴西 PIX 极速代付模板',
    product_routes: [
      {
        id: 'pr_101',
        biz_type: 1, // 1:代收 2:代付
        method_code: 'PIX',
        currency: 'BRL',
        dispatch_mode: 'WEIGHT', // WEIGHT | FAILOVER | SUCCESS_RATE
        enabled: true,
        targets: [
          { strategy_code: 'RT_PP_BR_PIX', label: 'PayPlus 巴西主力 PIX 策略 (MID_PP_BR_01)', weight: 70 },
          { strategy_code: 'RT_HP_BR_PIX', label: 'HaiPay 巴西备选 PIX 策略 (HAIPAY_LATAM_01)', weight: 30 },
        ],
      },
      {
        id: 'pr_102',
        biz_type: 2,
        method_code: 'PIX_PAYOUT',
        currency: 'BRL',
        dispatch_mode: 'FAILOVER',
        enabled: true,
        targets: [
          { strategy_code: 'RT_PP_BR_PO', label: 'PayPlus 巴西 D0 极速代付 (MID_PP_BR_01)', weight: 100 },
        ],
      },
      {
        id: 'pr_103',
        biz_type: 1,
        method_code: 'SPEI',
        currency: 'MXN',
        dispatch_mode: 'WEIGHT',
        enabled: true,
        targets: [
          { strategy_code: 'RT_HP_MX_SPEI', label: 'HaiPay 墨西哥 SPEI 主通道 (MID_HP_MX_01)', weight: 100 },
        ],
      },
    ],
    login_domain: 'mch.latambridge.io',
    gateway_domain: 'api-latam.tradego.io',
    checkout_domains: ['pay.tradego.io', 'checkout.latampay.cc'],
    callback_domain: '', // 空表示跟随平台默认主域
    desc: '面向巴西/墨西哥头部商户与一级代理，绑定拉美专线网关与多收银台防封域',
    updated_at: '2026-12-09 16:20',
  },
  {
    id: 2,
    group_name: '欧美卡收单标准组',
    priority: 80,
    status: 1,
    risk_level: 'NORMAL',
    payin_policy: 'EUR · 欧洲卡与 SEPA 代收模板',
    payout_policy: '按币种默认代付模板',
    product_routes: [
      {
        id: 'pr_201',
        biz_type: 1,
        method_code: 'CARD_VISA',
        currency: 'USD',
        dispatch_mode: 'FAILOVER',
        enabled: true,
        targets: [
          { strategy_code: 'RT_PP_US_CARD', label: 'PayPlus 北美 3DS 国际卡 (MID_PP_US_02)', weight: 80 },
          { strategy_code: 'RT_ST_EU_CARD', label: 'Stripe 欧洲卡容灾策略 (MID_EU_CARD_03)', weight: 20 },
        ],
      },
    ],
    login_domain: '',
    gateway_domain: '',
    checkout_domains: ['checkout.latampay.cc'],
    callback_domain: 'cb-eu.tradego.io',
    desc: '欧美区国际卡收单标准商户组，回调定向走欧洲直连回源域',
    updated_at: '2026-12-08 14:05',
  },
  {
    id: 3,
    group_name: '新入驻观察组',
    priority: 50,
    status: 1,
    risk_level: 'STRICT',
    payin_policy: 'BRL · 低配额试跑代收模板',
    payout_policy: '按币种默认代付模板',
    product_routes: [],
    login_domain: '',
    gateway_domain: '',
    checkout_domains: [],
    callback_domain: '',
    desc: '新开户未完成全量放量前的观察分组，未配置专属产品路由时默认走兜底策略模板',
    updated_at: '2026-12-07 11:30',
  },
];

window.TRADEGO_MERCHANTS = [
  {
    id: 1090,
    merchant_no: 'M1090',
    merchant_name: '1090_rapidcama',
    email: 'finance@rapidcama.com',
    merchant_type: 2, // 1: 代理, 2: 商户
    country_code: 'BR',
    business_type: 'E-Commerce / SaaS',
    agent_no: '',
    agent_name: '',
    group_ids: [1],
    currencies: ['USD', 'BRL', 'EUR'],
    payin_enabled: true,
    payout_enabled: true,
    withdraw_enabled: true,
    settle_cycle: 'T+1',
    rolling_reserve_rate: '0.10', // 10%
    rolling_reserve_days: 180,
    rolling_reserve_cap: '50000.00',
    fixed_reserve_amount: '5000.00',
    status: 1, // 1:正常 2:禁用 3:冻结 4:注销 5:观察 6:限流
    kyb_status: 2, // 0:未提交 1:审核中 2:已通过 3:已驳回
    created_at: '2026-08-15 10:22:08',
    balances: [
      { currency: 'USD', available: '184,250.80', advance: '15,000.00', pending: '12,400.00', frozen: '3,200.00', rolling: '9,500.00', fixed: '5,000.00' },
      { currency: 'BRL', available: '426,890.50', advance: '0.00', pending: '38,120.00', frozen: '0.00', rolling: '21,000.00', fixed: '0.00' },
      { currency: 'EUR', available: '62,310.25', advance: '2,500.00', pending: '4,150.00', frozen: '1,200.00', rolling: '3,000.00', fixed: '0.00' },
    ],
    rates: [
      { biz_type: 1, method_code: 'PIX', currency: 'BRL', enabled: true, rate: '0.022', fixed_fee: '0.50', fail_fee: '0.00', min_amount: '10', max_amount: '50,000', daily_limit: '500,000', route_mode: 'SMART', bind_channel: '智能路由 (自动优选)' },
      { biz_type: 1, method_code: 'CARD_VISA', currency: 'USD', enabled: true, rate: '0.038', fixed_fee: '0.40', fail_fee: '0.20', min_amount: '5', max_amount: '10,000', daily_limit: '200,000', route_mode: 'FIXED', bind_channel: 'MID_PP_US_02 (指定通道)' },
      { biz_type: 2, method_code: 'PIX_PAYOUT', currency: 'BRL', enabled: true, rate: '0.010', fixed_fee: '2.00', fail_fee: '0.50', min_amount: '20', max_amount: '100,000', daily_limit: '800,000', route_mode: 'SMART', bind_channel: '智能路由 (自动优选)' },
    ],
    apps: [
      { app_id: 'APP_1090_PROD_01', app_name: 'RapidCama 生产收单网关', sign_type: 'RSA-2048', status: 1, ip_whitelist: '54.232.118.42, 18.229.61.109', notify_url: 'https://api.rapidcama.com/webhooks/tradego', updated_at: '2026-12-01 11:10' },
      { app_id: 'APP_1090_PAYOUT_02', app_name: 'RapidCama 自动出款应用', sign_type: 'RSA-2048', status: 1, ip_whitelist: '54.232.118.42', notify_url: 'https://api.rapidcama.com/webhooks/payout', updated_at: '2026-12-05 16:40' },
    ],
    users: [
      { user_name: '1090admin', role: '商户主管理员', is_master: true, mfa_bound: true, must_change_pwd: false, status: 1, last_login: '2026-12-09 14:20' },
      { user_name: '1090finance', role: '财务对账员', is_master: false, mfa_bound: true, must_change_pwd: false, status: 1, last_login: '2026-12-09 09:45' },
    ],
    portal_ip_whitelist: '54.232.118.42, 201.18.44.0/24',
    kyb: { company_name: 'RapidCama Tecnologia Ltda', reg_no: 'CNPJ 42.881.902/0001-33', legal_person: 'Carlos Eduardo Silva', submitted_at: '2026-08-16 09:10', reviewer: 'risk_lead', note: '主体营业执照与 UBO 穿透核验全部通过' },
  },
  {
    id: 1001,
    merchant_no: 'AG1001',
    merchant_name: 'LatamBridge Partners (一级代理)',
    email: 'ops@latambridge.io',
    merchant_type: 1, // 代理
    country_code: 'MX',
    business_type: 'ISO / Payment Agent',
    agent_no: '',
    agent_name: '',
    group_ids: [1],
    currencies: ['USD', 'MXN', 'BRL'],
    payin_enabled: false,
    payout_enabled: false,
    withdraw_enabled: true,
    settle_cycle: 'D0',
    rolling_reserve_rate: '0',
    rolling_reserve_days: 0,
    rolling_reserve_cap: '0.00',
    fixed_reserve_amount: '0.00',
    status: 1,
    kyb_status: 2,
    created_at: '2026-06-03 15:08:40',
    balances: [
      { currency: 'USD', available: '42,680.15', advance: '0.00', pending: '3,120.00', frozen: '0.00', rolling: '0.00', fixed: '0.00' },
      { currency: 'MXN', available: '198,400.00', advance: '0.00', pending: '15,200.00', frozen: '0.00', rolling: '0.00', fixed: '0.00' },
    ],
    rates: [
      { biz_type: 1, method_code: 'SPEI', currency: 'MXN', enabled: true, rate: '0.018', fixed_fee: '3.50', fail_fee: '0.00', min_amount: '100', max_amount: '200,000', daily_limit: '1,000,000', route_mode: 'SMART', bind_channel: '代理底价分润线' },
    ],
    apps: [],
    users: [
      { user_name: 'ag1001_owner', role: '代理主账号', is_master: true, mfa_bound: true, must_change_pwd: false, status: 1, last_login: '2026-12-08 21:05' },
    ],
    portal_ip_whitelist: '',
    kyb: { company_name: 'LatamBridge Financial S.A. de C.V.', reg_no: 'RFC LBF2406038A1', legal_person: 'Mateo Hernández', submitted_at: '2026-06-04 11:00', reviewer: 'risk_lead', note: '一级渠道代理资质已备案' },
  },
  {
    id: 1098,
    merchant_no: 'M1098',
    merchant_name: 'NovaPay Latam Retail',
    email: 'pay@novapay-latam.com',
    merchant_type: 2,
    country_code: 'MX',
    business_type: 'Digital Goods',
    agent_no: 'AG1001',
    agent_name: 'LatamBridge Partners',
    group_ids: [1, 2],
    currencies: ['MXN', 'USD'],
    payin_enabled: true,
    payout_enabled: true,
    withdraw_enabled: true,
    settle_cycle: 'D0',
    rolling_reserve_rate: '0.05',
    rolling_reserve_days: 90,
    rolling_reserve_cap: '30000.00',
    fixed_reserve_amount: '2000.00',
    status: 1,
    kyb_status: 2,
    created_at: '2026-09-21 18:14:19',
    balances: [
      { currency: 'MXN', available: '518,920.00', advance: '80,000.00', pending: '42,000.00', frozen: '0.00', rolling: '25,000.00', fixed: '0.00' },
      { currency: 'USD', available: '29,400.00', advance: '0.00', pending: '1,800.00', frozen: '0.00', rolling: '1,500.00', fixed: '2,000.00' },
    ],
    rates: [
      { biz_type: 1, method_code: 'SPEI', currency: 'MXN', enabled: true, rate: '0.025', fixed_fee: '4.00', fail_fee: '0.00', min_amount: '100', max_amount: '150,000', daily_limit: '800,000', route_mode: 'FIXED', bind_channel: 'MID_HP_MX_01 (指定通道)' },
      { biz_type: 2, method_code: 'SPEI_PAYOUT', currency: 'MXN', enabled: true, rate: '0.012', fixed_fee: '6.00', fail_fee: '2.00', min_amount: '100', max_amount: '100,000', daily_limit: '500,000', route_mode: 'SMART', bind_channel: '智能路由 (自动优选)' },
    ],
    apps: [
      { app_id: 'APP_1098_MX_01', app_name: 'NovaPay 墨西哥收银台', sign_type: 'HMAC-SHA256', status: 1, ip_whitelist: '34.95.188.12', notify_url: 'https://hook.novapay-latam.com/cb', updated_at: '2026-11-28 09:30' },
    ],
    users: [
      { user_name: 'novapay_admin', role: '商户主管理员', is_master: true, mfa_bound: false, must_change_pwd: false, status: 1, last_login: '2026-12-09 11:12' },
    ],
    portal_ip_whitelist: '',
    kyb: { company_name: 'NovaPay Comercio Digital S.A.', reg_no: 'RFC NCD2509219K2', legal_person: 'Sofia Morales', submitted_at: '2026-09-22 10:20', reviewer: 'risk_ops', note: '已核验通过' },
  },
  {
    id: 1104,
    merchant_no: 'M1104',
    merchant_name: 'EuroCraft Direct GmbH',
    email: 'billing@eurocraft.de',
    merchant_type: 2,
    country_code: 'DE',
    business_type: 'Cross-border Retail',
    agent_no: '',
    agent_name: '',
    group_ids: [2],
    currencies: ['EUR', 'USD'],
    payin_enabled: true,
    payout_enabled: false,
    withdraw_enabled: true,
    settle_cycle: 'T+2',
    rolling_reserve_rate: '0.15',
    rolling_reserve_days: 180,
    rolling_reserve_cap: '100000.00',
    fixed_reserve_amount: '10000.00',
    status: 5, // 观察
    kyb_status: 1, // 审核中
    created_at: '2026-11-29 08:40:12',
    balances: [
      { currency: 'EUR', available: '18,950.40', advance: '0.00', pending: '6,200.00', frozen: '4,800.00', rolling: '2,800.00', fixed: '10,000.00' },
    ],
    rates: [
      { biz_type: 1, method_code: 'CARD_VISA', currency: 'EUR', enabled: true, rate: '0.036', fixed_fee: '0.35', fail_fee: '0.25', min_amount: '5', max_amount: '5,000', daily_limit: '50,000', route_mode: 'SMART', bind_channel: '智能路由 (自动优选)' },
    ],
    apps: [
      { app_id: 'APP_1104_EU_01', app_name: 'EuroCraft Shopify Bridge', sign_type: 'RSA-2048', status: 1, ip_whitelist: '18.194.22.101', notify_url: 'https://pay.eurocraft.de/tradego/hook', updated_at: '2026-12-02 14:00' },
    ],
    users: [
      { user_name: 'eurocraft_ops', role: '商户主管理员', is_master: true, mfa_bound: false, must_change_pwd: true, status: 1, last_login: '从未登录' },
    ],
    portal_ip_whitelist: '',
    kyb: { company_name: 'EuroCraft Direct GmbH', reg_no: 'HRB 219844 B', legal_person: 'Lukas Weber', submitted_at: '2026-12-07 17:15', reviewer: '待复核', note: '待复核董事护照与近 3 个月对公流水' },
  },
  {
    id: 1112,
    merchant_no: 'M1112',
    merchant_name: 'FlashGaming Studio HK',
    email: 'risk@flashgaming.hk',
    merchant_type: 2,
    country_code: 'HK',
    business_type: 'Gaming / Top-up',
    agent_no: 'AG1001',
    agent_name: 'LatamBridge Partners',
    group_ids: [3],
    currencies: ['USD'],
    payin_enabled: true,
    payout_enabled: false,
    withdraw_enabled: false,
    settle_cycle: 'T+3',
    rolling_reserve_rate: '0.20',
    rolling_reserve_days: 180,
    rolling_reserve_cap: '0.00', // 0 表示不封顶
    fixed_reserve_amount: '20000.00',
    status: 3, // 冻结
    kyb_status: 3, // 已驳回
    created_at: '2026-12-04 19:55:02',
    balances: [
      { currency: 'USD', available: '0.00', advance: '12,000.00', pending: '0.00', frozen: '31,420.00', rolling: '6,200.00', fixed: '20,000.00' },
    ],
    rates: [],
    apps: [
      { app_id: 'APP_1112_HK_01', app_name: 'FlashGaming API', sign_type: 'HMAC-SHA256', status: 2, ip_whitelist: '', notify_url: 'https://api.flashgaming.hk/cb', updated_at: '2026-12-06 10:12' },
    ],
    users: [
      { user_name: 'flash_admin', role: '商户主管理员', is_master: true, mfa_bound: false, must_change_pwd: true, status: 2, last_login: '2026-12-05 18:22' },
    ],
    portal_ip_whitelist: '',
    kyb: { company_name: 'FlashGaming Interactive Limited', reg_no: 'CR 3098214', legal_person: 'Wong Ka Fai', submitted_at: '2026-12-05 11:40', reviewer: 'risk_lead', note: '拒付率触发预警，已暂停提现并要求补充业务合规证明' },
  },
];

window.TRADEGO_MERCHANT_LOGS = [
  { time: '2026-12-09 15:10:22', merchant_no: 'M1090', operator: 'ops_superadmin', action: '更新收付费率', detail: 'PIX 代收费率调整为 2.2% + 0.50 BRL', ip: '10.24.0.18' },
  { time: '2026-12-09 13:42:05', merchant_no: 'M1112', operator: 'risk_lead', action: '状态变更：正常 → 冻结', detail: '近 24h 拒付率超 1.8%，临时冻结资金与出款能力', ip: '10.24.0.21' },
  { time: '2026-12-08 17:30:11', merchant_no: 'M1104', operator: 'ops_manager', action: '开户入驻', detail: '创建商户 M1104 并分配至「欧美卡收单标准组」', ip: '10.24.0.15' },
  { time: '2026-12-07 11:08:44', merchant_no: 'M1098', operator: 'ops_superadmin', action: '更新 API IP 白名单', detail: '追加出款白名单 34.95.188.12', ip: '10.24.0.18' },
];
