// 商户列表、商户收付产品配置与商户全景工作台共享演示数据（完全对齐 trade_go 真实商户/代理/六池/KYB/API应用模型）

// 标准国家 / 地区下拉字典
window.TRADEGO_COUNTRIES = [
  { code: 'BR', name: '巴西' },
  { code: 'MX', name: '墨西哥' },
  { code: 'US', name: '美国' },
  { code: 'DE', name: '德国' },
  { code: 'GB', name: '英国' },
  { code: 'FR', name: '法国' },
  { code: 'HK', name: '中国香港' },
  { code: 'SG', name: '新加坡' },
  { code: 'CO', name: '哥伦比亚' },
  { code: 'CL', name: '智利' },
  { code: 'AR', name: '阿根廷' },
  { code: 'JP', name: '日本' },
];

// 标准商户行业类型下拉字典
window.TRADEGO_INDUSTRIES = [
  { code: 'E-Commerce / SaaS', label: '跨境电商 / SaaS 软件 (E-Commerce / SaaS)' },
  { code: 'Digital Goods', label: '数字商品 / 虚拟充值 (Digital Goods)' },
  { code: 'Cross-border Retail', label: '跨境零售独立站 (Cross-border Retail)' },
  { code: 'Gaming / Top-up', label: '游戏发行与点卡充值 (Gaming / Top-up)' },
  { code: 'ISO / Payment Agent', label: '支付代理 / 渠道合作方 (ISO / Payment Agent)' },
  { code: 'Entertainment / Live', label: '泛娱乐 / 音视频直播 (Entertainment / Live)' },
  { code: 'Travel & Ticketing', label: '航旅机酒与票务 (Travel & Ticketing)' },
  { code: 'Education / Course', label: '在线教育与知识付费 (Education / Course)' },
  { code: 'B2B Trade / Logistics', label: 'B2B 外贸与跨境物流 (B2B Trade / Logistics)' },
];

// 标准开通币种下拉字典
window.TRADEGO_CURRENCIES = [
  { code: 'USD', name: '美元' },
  { code: 'BRL', name: '巴西雷亚尔' },
  { code: 'MXN', name: '墨西哥比索' },
  { code: 'EUR', name: '欧元' },
  { code: 'GBP', name: '英镑' },
  { code: 'ARS', name: '阿根廷比索' },
  { code: 'COP', name: '哥伦比亚比索' },
  { code: 'CLP', name: '智利比索' },
  { code: 'HKD', name: '港币' },
  { code: 'SGD', name: '新加坡元' },
];

// 商户侧动态费用类型字典（编号 1~7 与通道侧成本编码一一对应，便于实时核算毛利）
window.TRADEGO_MERCHANT_FEE_TYPES = [
  { code: 1, name: '成功交易手续费' },
  { code: 2, name: '失败交易手续费' },
  { code: 3, name: '退款手续费' },
  { code: 4, name: '预拒付手续费' },
  { code: 5, name: '正式拒付手续费' },
  { code: 6, name: '3DS验证手续费' },
  { code: 7, name: '预授权/请款手续费' },
];

// 商户可开放的代收 / 代付标准产品目录
window.TRADEGO_MERCHANT_PRODUCTS = [
  { biz_type: 1, method_code: 'PIX', name: 'PIX 即时扫码', currencies: ['BRL'], countries: ['BR'] },
  { biz_type: 1, method_code: 'SPEI', name: '墨西哥 SPEI 转账', currencies: ['MXN'], countries: ['MX'] },
  { biz_type: 1, method_code: 'CARD_VISA', name: '国际信用卡 (Visa / MC 3DS)', currencies: ['USD', 'EUR', 'GBP', 'BRL'], countries: ['US', 'GB', 'DE', 'BR'] },
  { biz_type: 1, method_code: 'APPLE_PAY', name: 'Apple Pay', currencies: ['USD', 'EUR', 'BRL'], countries: ['US', 'DE', 'BR'] },
  { biz_type: 1, method_code: 'SEPA_DEBIT', name: 'SEPA 银行借记', currencies: ['EUR'], countries: ['DE', 'FR'] },
  { biz_type: 2, method_code: 'PIX_PAYOUT', name: 'PIX 即时代付', currencies: ['BRL'], countries: ['BR'] },
  { biz_type: 2, method_code: 'SPEI_PAYOUT', name: 'SPEI 即时代付', currencies: ['MXN'], countries: ['MX'] },
  { biz_type: 2, method_code: 'LOCAL_WIRE', name: '本地银行电汇', currencies: ['USD', 'EUR'], countries: ['US', 'DE'] },
  { biz_type: 2, method_code: 'CLAIM_H5', name: 'H5 链接领款', currencies: ['BRL', 'MXN'], countries: ['BR', 'MX'] },
];

// 商户专属指定多通道调度策略字典（与智能路由策略页完全对齐）
window.TRADEGO_MERCHANT_DISPATCH_MODES = [
  { code: 'WEIGHT', label: '权重轮询 (WEIGHT)', needWeight: true, desc: '按设定权重比例分配流量' },
  { code: 'FAILOVER', label: '顺序故障转移 (FAILOVER)', needWeight: false, desc: '按排序依次命中，主通道失败/熔断自动切换备通道' },
  { code: 'ROUND_ROBIN', label: '均匀轮询 (ROUND_ROBIN)', needWeight: false, desc: '在多个指定通道间严格轮流分发' },
  { code: 'SUCCESS_RATE', label: '成功率优先 (SUCCESS_RATE)', needWeight: false, desc: '实时优先路由至近 5 分钟成功率最高的指定通道' },
  { code: 'LOWEST_COST', label: '成本最低优先 (LOWEST_COST)', needWeight: false, desc: '优先命中上游综合成本最低的指定通道' },
  { code: 'LOWEST_LATENCY', label: '延迟最低优先 (LOWEST_LATENCY)', needWeight: false, desc: '优先命中平均耗时最低的指定通道' },
  { code: 'CONSEC_FAIL_SWITCH', label: '连续失败切换 (CONSEC_FAIL_SWITCH)', needWeight: false, desc: '当前主通道连续失败达到阈值后自动切换至下一通道' },
];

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
    currency_settlements: {
      USD: { payin_enabled: true,  payout_enabled: true,  withdraw_enabled: true,  settle_cycle: 'T+2', rolling_reserve_rate: '0.10', rolling_reserve_days: 180, rolling_reserve_cap: '50000.00',  fixed_reserve_amount: '5000.00' },
      BRL: { payin_enabled: true,  payout_enabled: true,  withdraw_enabled: true,  settle_cycle: 'D0',  rolling_reserve_rate: '0.05', rolling_reserve_days: 30,  rolling_reserve_cap: '100000.00', fixed_reserve_amount: '0.00' },
      EUR: { payin_enabled: true,  payout_enabled: false, withdraw_enabled: true,  settle_cycle: 'T+1', rolling_reserve_rate: '0.08', rolling_reserve_days: 90,  rolling_reserve_cap: '30000.00',  fixed_reserve_amount: '2000.00' },
    },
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
      {
        id: 'mr_1090_1', biz_type: 1, method_code: 'PIX', currency: 'BRL', enabled: true,
        min_amount: '10', max_amount: '50,000', fixed_amounts: '', daily_limit: '500,000',
        daily_start_time: '00:00', daily_end_time: '23:59',
        fees: [
          { fee_type: 1, rate: '0.022', fixed_fee: '0.50', min_fee: '1.00', max_fee: '300.00' },
          { fee_type: 3, rate: '0', fixed_fee: '1.00', min_fee: '0', max_fee: '0' },
        ],
        route_mode: 'INHERIT', dispatch_mode: 'WEIGHT', consec_switch_cnt: 3, targets: [],
      },
      {
        id: 'mr_1090_2', biz_type: 1, method_code: 'CARD_VISA', currency: 'USD', enabled: true,
        min_amount: '5', max_amount: '10,000', fixed_amounts: '', daily_limit: '200,000',
        daily_start_time: '00:00', daily_end_time: '23:59',
        fees: [
          { fee_type: 1, rate: '0.038', fixed_fee: '0.40', min_fee: '0.50', max_fee: '0' },
          { fee_type: 2, rate: '0', fixed_fee: '0.20', min_fee: '0', max_fee: '0' },
          { fee_type: 5, rate: '0', fixed_fee: '25.00', min_fee: '0', max_fee: '0' },
          { fee_type: 6, rate: '0', fixed_fee: '0.10', min_fee: '0', max_fee: '0' },
        ],
        route_mode: 'FIXED', dispatch_mode: 'FAILOVER', consec_switch_cnt: 3,
        targets: [
          { account_code: 'MID_PP_US_02', label: 'PayPlus 北美国际卡户 (MID_PP_US_02)', weight: 80 },
          { account_code: 'MID_EU_CARD_03', label: 'Stripe 欧洲备选卡户 (MID_EU_CARD_03)', weight: 20 },
        ],
      },
      {
        id: 'mr_1090_3', biz_type: 2, method_code: 'PIX_PAYOUT', currency: 'BRL', enabled: true,
        min_amount: '20', max_amount: '100,000', fixed_amounts: '', daily_limit: '800,000',
        daily_start_time: '06:00', daily_end_time: '23:30',
        fees: [
          { fee_type: 1, rate: '0.010', fixed_fee: '2.00', min_fee: '3.00', max_fee: '200.00' },
          { fee_type: 2, rate: '0', fixed_fee: '0.50', min_fee: '0', max_fee: '0' },
        ],
        route_mode: 'INHERIT', dispatch_mode: 'WEIGHT', consec_switch_cnt: 3, targets: [],
      },
      {
        id: 'mr_1090_eu_1', app_id: 'APP_1090_EU_02', biz_type: 1, method_code: 'CARD_VISA', currency: 'EUR', enabled: true,
        min_amount: '5', max_amount: '8,000', fixed_amounts: '', daily_limit: '150,000',
        daily_start_time: '00:00', daily_end_time: '23:59',
        fees: [
          { fee_type: 1, rate: '0.032', fixed_fee: '0.30', min_fee: '0.50', max_fee: '0' },
          { fee_type: 6, rate: '0', fixed_fee: '0.06', min_fee: '0', max_fee: '0' },
        ],
        route_mode: 'FIXED', dispatch_mode: 'FAILOVER', consec_switch_cnt: 3,
        targets: [
          { account_code: 'MID_EU_CARD_03', label: 'Stripe 欧洲备选卡户 (MID_EU_CARD_03)', weight: 100 },
        ],
      },
    ],
    payout_policy: {
      auto_approve_enabled: true,
      single_auto_limit: '20000.00',
      daily_auto_limit: '200000.00',
      auto_failover_enabled: true,
      max_retry_count: 2,
    },
    app_payout_policies: {},
    global_payin_cred: {
      keys: [
        { key_no: 'PK_IN_1090_GLOBAL', env: 2, key_name: '商户全局默认代收公钥 (app_id=0)', sign_alg: 'RSA2', key_bits: 2048, public_key: '-----BEGIN PUBLIC KEY-----\nMIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEA1090GLOBALIN...\n-----END PUBLIC KEY-----', platform_key_ver: 'PLAT_IN_V2026Q4', status: 1, updated_at: '2026-12-01 10:00' },
      ],
      ip_whitelist: '54.232.118.42, 18.229.61.109',
      webhook: { notify_url: 'https://api.rapidcama.com/webhooks/payin', return_url: 'https://checkout.rapidcama.com/result', subscribe_events: ['PAYIN_SUCCESS', 'PAYIN_FAIL', 'REFUND', 'DISPUTE'], status: 1, verify_status: 1, last_verified_at: '2026-12-08 14:22' },
    },
    global_payout_cred: {
      keys: [
        { key_no: 'PK_OUT_1090_GLOBAL', env: 2, key_name: '商户全局默认代付公钥 (app_id=0)', sign_alg: 'RSA2', key_bits: 2048, public_key: '-----BEGIN PUBLIC KEY-----\nMIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEA1090GLOBALOUT...\n-----END PUBLIC KEY-----', platform_key_ver: 'PLAT_OUT_V2026Q4', status: 1, updated_at: '2026-12-05 16:40' },
      ],
      ip_whitelist: '54.232.118.42',
      webhook: { notify_url: 'https://api.rapidcama.com/webhooks/payout', subscribe_events: ['PAYOUT_SUCCESS', 'PAYOUT_PARTIAL', 'PAYOUT_FAIL'], status: 1, verify_status: 1, last_verified_at: '2026-12-07 18:05' },
    },
    apps: [
      {
        app_id: 'APP_1090_PROD_01', app_name: 'RapidCama 巴西主站网关', status: 1, billing_descriptor: 'RAPIDCAMA*BR', allowed_currencies: ['USD', 'BRL'], updated_at: '2026-12-05 16:40',
        payin_cred: {
          keys: [
            { key_no: 'PK_IN_1090_01', env: 2, key_name: '生产代收主公钥', sign_alg: 'RSA2', key_bits: 2048, public_key: '-----BEGIN PUBLIC KEY-----\nMIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEA1090PAYIN...\n-----END PUBLIC KEY-----', platform_key_ver: 'PLAT_IN_V2026Q4', status: 1, updated_at: '2026-12-01 11:10' },
            { key_no: 'PK_IN_1090_SB', env: 1, key_name: '沙盒联调代收密钥', sign_alg: 'HMAC-SHA256', key_bits: 256, public_key: '', platform_key_ver: 'PLAT_IN_SB_V1', status: 1, updated_at: '2026-11-20 09:00' },
          ],
          ip_whitelist: '54.232.118.42, 18.229.61.109',
          webhook: { notify_url: 'https://api.rapidcama.com/webhooks/payin', return_url: 'https://checkout.rapidcama.com/result', subscribe_events: ['PAYIN_SUCCESS', 'PAYIN_FAIL', 'REFUND', 'DISPUTE'], status: 1, verify_status: 1, last_verified_at: '2026-12-08 14:22' },
        },
        payout_cred: {
          keys: [
            { key_no: 'PK_OUT_1090_01', env: 2, key_name: '生产代付独立公钥', sign_alg: 'RSA2', key_bits: 2048, public_key: '-----BEGIN PUBLIC KEY-----\nMIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEA1090PAYOUT...\n-----END PUBLIC KEY-----', platform_key_ver: 'PLAT_OUT_V2026Q4', status: 1, updated_at: '2026-12-05 16:40' },
          ],
          ip_whitelist: '54.232.118.42',
          webhook: { notify_url: 'https://api.rapidcama.com/webhooks/payout', subscribe_events: ['PAYOUT_SUCCESS', 'PAYOUT_PARTIAL', 'PAYOUT_FAIL'], status: 1, verify_status: 1, last_verified_at: '2026-12-07 18:05' },
        },
      },
      {
        app_id: 'APP_1090_EU_02', app_name: 'RapidCama 欧洲独立站', status: 1, billing_descriptor: 'RAPIDCAMA*EU', allowed_currencies: ['EUR'], updated_at: '2026-12-03 10:15',
        payin_cred: {
          keys: [
            { key_no: 'PK_IN_1090_EU1', env: 2, key_name: '欧洲站代收 Ed25519 公钥', sign_alg: 'ED25519', key_bits: 256, public_key: '-----BEGIN PUBLIC KEY-----\nMCowBQYDK2VwAyEA1090EUPAYINKEY...\n-----END PUBLIC KEY-----', platform_key_ver: 'PLAT_IN_V2026Q4', status: 1, updated_at: '2026-12-03 10:15' },
          ],
          ip_whitelist: '18.194.88.12',
          webhook: { notify_url: 'https://eu.rapidcama.com/hooks/payin', return_url: 'https://eu.rapidcama.com/done', subscribe_events: ['PAYIN_SUCCESS', 'PAYIN_FAIL', 'REFUND'], status: 1, verify_status: 0, last_verified_at: '' },
        },
        payout_cred: {
          keys: [],
          ip_whitelist: '',
          webhook: { notify_url: '', subscribe_events: ['PAYOUT_SUCCESS', 'PAYOUT_FAIL'], status: 2, verify_status: 0, last_verified_at: '' },
        },
      },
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
    currency_settlements: {
      USD: { payin_enabled: false, payout_enabled: false, withdraw_enabled: true,  settle_cycle: 'D0', rolling_reserve_rate: '0', rolling_reserve_days: 0, rolling_reserve_cap: '0.00', fixed_reserve_amount: '0.00' },
      MXN: { payin_enabled: false, payout_enabled: false, withdraw_enabled: true,  settle_cycle: 'D0', rolling_reserve_rate: '0', rolling_reserve_days: 0, rolling_reserve_cap: '0.00', fixed_reserve_amount: '0.00' },
      BRL: { payin_enabled: false, payout_enabled: false, withdraw_enabled: true,  settle_cycle: 'D0', rolling_reserve_rate: '0', rolling_reserve_days: 0, rolling_reserve_cap: '0.00', fixed_reserve_amount: '0.00' },
    },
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
      {
        id: 'mr_1001_1', biz_type: 1, method_code: 'SPEI', currency: 'MXN', enabled: true,
        min_amount: '100', max_amount: '200,000', fixed_amounts: '', daily_limit: '1,000,000',
        daily_start_time: '00:00', daily_end_time: '23:59',
        fees: [
          { fee_type: 1, rate: '0.018', fixed_fee: '3.50', min_fee: '0', max_fee: '0' },
        ],
        route_mode: 'FIXED', dispatch_mode: 'WEIGHT', consec_switch_cnt: 3,
        targets: [
          { account_code: 'MID_HP_MX_01', label: 'HaiPay 墨西哥 SPEI 主户 (MID_HP_MX_01)', weight: 100 },
        ],
      },
      {
        id: 'mr_1001_2', biz_type: 2, method_code: 'SPEI_PAYOUT', currency: 'MXN', enabled: true,
        min_amount: '100', max_amount: '100,000', fixed_amounts: '', daily_limit: '800,000',
        daily_start_time: '00:00', daily_end_time: '23:59',
        fees: [
          { fee_type: 1, rate: '0.008', fixed_fee: '4.50', min_fee: '0', max_fee: '0' },
        ],
        route_mode: 'FIXED', dispatch_mode: 'FAILOVER', consec_switch_cnt: 3,
        targets: [
          { account_code: 'MID_HP_MX_01', label: 'HaiPay 墨西哥 SPEI 主户 (MID_HP_MX_01)', weight: 100 },
        ],
      },
    ],
    payout_policy: {
      auto_approve_enabled: false,
      single_auto_limit: '0.00',
      daily_auto_limit: '0.00',
      auto_failover_enabled: true,
      max_retry_count: 1,
    },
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
    currency_settlements: {
      MXN: { payin_enabled: true,  payout_enabled: true,  withdraw_enabled: true,  settle_cycle: 'D0',  rolling_reserve_rate: '0.05', rolling_reserve_days: 60,  rolling_reserve_cap: '200000.00', fixed_reserve_amount: '0.00' },
      USD: { payin_enabled: true,  payout_enabled: false, withdraw_enabled: true,  settle_cycle: 'T+1', rolling_reserve_rate: '0.08', rolling_reserve_days: 90,  rolling_reserve_cap: '30000.00',  fixed_reserve_amount: '2000.00' },
    },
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
      {
        id: 'mr_1098_1', biz_type: 1, method_code: 'SPEI', currency: 'MXN', enabled: true,
        min_amount: '100', max_amount: '150,000', fixed_amounts: '100,500,1000,5000', daily_limit: '800,000',
        daily_start_time: '00:00', daily_end_time: '23:59',
        fees: [
          { fee_type: 1, rate: '0.025', fixed_fee: '4.00', min_fee: '5.00', max_fee: '0' },
        ],
        route_mode: 'FIXED', dispatch_mode: 'WEIGHT', consec_switch_cnt: 3,
        targets: [
          { account_code: 'MID_HP_MX_01', label: 'HaiPay 墨西哥 SPEI 主户 (MID_HP_MX_01)', weight: 100 },
        ],
      },
      {
        id: 'mr_1098_2', biz_type: 2, method_code: 'SPEI_PAYOUT', currency: 'MXN', enabled: true,
        min_amount: '100', max_amount: '100,000', fixed_amounts: '', daily_limit: '500,000',
        daily_start_time: '00:00', daily_end_time: '23:59',
        fees: [
          { fee_type: 1, rate: '0.012', fixed_fee: '6.00', min_fee: '8.00', max_fee: '0' },
          { fee_type: 2, rate: '0', fixed_fee: '2.00', min_fee: '0', max_fee: '0' },
        ],
        route_mode: 'INHERIT', dispatch_mode: 'WEIGHT', consec_switch_cnt: 3, targets: [],
      },
    ],
    payout_policy: {
      auto_approve_enabled: true,
      single_auto_limit: '50000.00',
      daily_auto_limit: '300000.00',
      auto_failover_enabled: true,
      max_retry_count: 2,
    },
    apps: [
      {
        app_id: 'APP_1098_MX_01', app_name: 'NovaPay 墨西哥收银台', status: 1, billing_descriptor: 'NOVAPAY*MX', allowed_currencies: ['MXN', 'USD'], updated_at: '2026-11-28 09:30',
        payin_cred: {
          keys: [
            { key_no: 'PK_IN_1098_01', env: 2, key_name: '墨西哥代收 HMAC 密钥', sign_alg: 'HMAC-SHA256', key_bits: 256, public_key: '', platform_key_ver: 'PLAT_IN_V2026Q4', status: 1, updated_at: '2026-11-28 09:30' },
          ],
          ip_whitelist: '34.95.188.12',
          webhook: { notify_url: 'https://hook.novapay-latam.com/cb/payin', return_url: 'https://novapay-latam.com/pay/done', subscribe_events: ['PAYIN_SUCCESS', 'PAYIN_FAIL'], status: 1, verify_status: 1, last_verified_at: '2026-12-06 10:11' },
        },
        payout_cred: {
          keys: [
            { key_no: 'PK_OUT_1098_01', env: 2, key_name: '墨西哥代付 RSA 公钥', sign_alg: 'RSA2', key_bits: 2048, public_key: '-----BEGIN PUBLIC KEY-----\nMIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEA1098PAYOUT...\n-----END PUBLIC KEY-----', platform_key_ver: 'PLAT_OUT_V2026Q4', status: 1, updated_at: '2026-12-02 15:40' },
          ],
          ip_whitelist: '34.95.188.12',
          webhook: { notify_url: 'https://hook.novapay-latam.com/cb/payout', subscribe_events: ['PAYOUT_SUCCESS', 'PAYOUT_PARTIAL', 'PAYOUT_FAIL'], status: 1, verify_status: 1, last_verified_at: '2026-12-06 10:15' },
        },
      },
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
    currency_settlements: {
      EUR: { payin_enabled: true,  payout_enabled: false, withdraw_enabled: true,  settle_cycle: 'T+2', rolling_reserve_rate: '0.15', rolling_reserve_days: 180, rolling_reserve_cap: '100000.00', fixed_reserve_amount: '10000.00' },
      USD: { payin_enabled: true,  payout_enabled: false, withdraw_enabled: false, settle_cycle: 'T+3', rolling_reserve_rate: '0.15', rolling_reserve_days: 180, rolling_reserve_cap: '80000.00',  fixed_reserve_amount: '5000.00' },
    },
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
      {
        id: 'mr_1104_1', biz_type: 1, method_code: 'CARD_VISA', currency: 'EUR', enabled: true,
        min_amount: '5', max_amount: '5,000', fixed_amounts: '', daily_limit: '50,000',
        daily_start_time: '00:00', daily_end_time: '23:59',
        fees: [
          { fee_type: 1, rate: '0.036', fixed_fee: '0.35', min_fee: '0.50', max_fee: '0' },
          { fee_type: 2, rate: '0', fixed_fee: '0.25', min_fee: '0', max_fee: '0' },
          { fee_type: 6, rate: '0', fixed_fee: '0.08', min_fee: '0', max_fee: '0' },
        ],
        route_mode: 'INHERIT', dispatch_mode: 'FAILOVER', consec_switch_cnt: 3, targets: [],
      },
    ],
    payout_policy: {
      auto_approve_enabled: false,
      single_auto_limit: '5000.00',
      daily_auto_limit: '20000.00',
      auto_failover_enabled: true,
      max_retry_count: 1,
    },
    apps: [
      {
        app_id: 'APP_1104_EU_01', app_name: 'EuroCraft Shopify Bridge', status: 1, billing_descriptor: 'EUROCRAFT*DE', allowed_currencies: ['EUR'], updated_at: '2026-12-02 14:00',
        payin_cred: {
          keys: [
            { key_no: 'PK_IN_1104_01', env: 2, key_name: '欧洲收单 RSA2 公钥', sign_alg: 'RSA2', key_bits: 2048, public_key: '-----BEGIN PUBLIC KEY-----\nMIIBIjANBgkqhkiG9w0BAQEFAAOCAQ8AMIIBCgKCAQEA1104PAYIN...\n-----END PUBLIC KEY-----', platform_key_ver: 'PLAT_IN_V2026Q4', status: 1, updated_at: '2026-12-02 14:00' },
          ],
          ip_whitelist: '18.194.22.101',
          webhook: { notify_url: 'https://pay.eurocraft.de/tradego/payin', return_url: 'https://shop.eurocraft.de/thanks', subscribe_events: ['PAYIN_SUCCESS', 'PAYIN_FAIL', 'REFUND', 'DISPUTE'], status: 1, verify_status: 0, last_verified_at: '' },
        },
        payout_cred: {
          keys: [],
          ip_whitelist: '',
          webhook: { notify_url: '', subscribe_events: ['PAYOUT_SUCCESS', 'PAYOUT_FAIL'], status: 2, verify_status: 0, last_verified_at: '' },
        },
      },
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
    currency_settlements: {
      USD: { payin_enabled: true,  payout_enabled: false, withdraw_enabled: false, settle_cycle: 'T+3', rolling_reserve_rate: '0.20', rolling_reserve_days: 180, rolling_reserve_cap: '0.00', fixed_reserve_amount: '20000.00' },
    },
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
    payout_policy: {
      auto_approve_enabled: false,
      single_auto_limit: '0.00',
      daily_auto_limit: '0.00',
      auto_failover_enabled: false,
      max_retry_count: 0,
    },
    apps: [
      {
        app_id: 'APP_1112_HK_01', app_name: 'FlashGaming API', status: 2, billing_descriptor: 'FLASHGAME*HK', allowed_currencies: [], updated_at: '2026-12-06 10:12',
        payin_cred: {
          keys: [
            { key_no: 'PK_IN_1112_01', env: 2, key_name: '代收 HMAC 密钥', sign_alg: 'HMAC-SHA256', key_bits: 256, public_key: '', platform_key_ver: 'PLAT_IN_V2026Q4', status: 3, updated_at: '2026-12-06 10:12' },
          ],
          ip_whitelist: '',
          webhook: { notify_url: 'https://api.flashgaming.hk/cb/payin', return_url: '', subscribe_events: ['PAYIN_SUCCESS', 'PAYIN_FAIL'], status: 2, verify_status: 2, last_verified_at: '' },
        },
        payout_cred: {
          keys: [],
          ip_whitelist: '',
          webhook: { notify_url: '', subscribe_events: ['PAYOUT_SUCCESS', 'PAYOUT_FAIL'], status: 2, verify_status: 0, last_verified_at: '' },
        },
      },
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

// 商户门户登录日志演示数据（对齐 trade_merchant.t_log_merchant_login）
window.TRADEGO_MERCHANT_LOGIN_LOGS = [
  {
    id: 901012, merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    merchant_user_id: 5001, user_name: '1090admin', auth_type: 'ga', domain: 'portal.rapidcama.com',
    ip: '54.232.118.42', location: 'São Paulo, BR',
    headers: { 'User-Agent': 'Mozilla/5.0 (Macintosh; Intel Mac OS X 14_6) Chrome/131.0', 'X-Forwarded-For': '54.232.118.42', 'X-Trace-Id': 'tr_lg_901012' },
    code: '200', response: '登录成功（密码校验 + TOTP 双重认证通过）', created_at: '2026-12-10 15:48:19',
  },
  {
    id: 901011, merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    merchant_user_id: 5002, user_name: '1090finance', auth_type: 'password', domain: 'portal.rapidcama.com',
    ip: '201.18.44.87', location: 'Rio de Janeiro, BR',
    headers: { 'User-Agent': 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) Edge/131.0', 'X-Forwarded-For': '201.18.44.87', 'X-Trace-Id': 'tr_lg_901011' },
    code: '200', response: '密码校验通过，已进入 MFA 二次验证环节', created_at: '2026-12-10 14:12:04',
  },
  {
    id: 901010, merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    merchant_user_id: 5001, user_name: '1090admin', auth_type: 'password', domain: 'portal.rapidcama.com',
    ip: '177.84.210.19', location: 'Curitiba, BR',
    headers: { 'User-Agent': 'Mozilla/5.0 (Linux; Android 14) Chrome/130.0', 'X-Forwarded-For': '177.84.210.19', 'X-Trace-Id': 'tr_lg_901010' },
    code: '40301', response: '登录拦截：来源 IP 177.84.210.19 不在商户门户白名单内', created_at: '2026-12-10 11:36:52',
  },
  {
    id: 901009, merchant_id: 1112, merchant_no: 'M1112', merchant_name: 'FlashGaming Studio HK',
    merchant_user_id: 5018, user_name: 'flash_admin', auth_type: 'password', domain: 'portal.tradego.io',
    ip: '119.28.45.201', location: 'Hong Kong, HK',
    headers: { 'User-Agent': 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/131.0', 'X-Forwarded-For': '119.28.45.201', 'X-Trace-Id': 'tr_lg_901009' },
    code: '40102', response: '连续 5 次密码错误，账号已触发自动冻结（需管理员人工解冻）', created_at: '2026-12-10 09:20:33',
  },
  {
    id: 901008, merchant_id: 1112, merchant_no: 'M1112', merchant_name: 'FlashGaming Studio HK',
    merchant_user_id: 5018, user_name: 'flash_admin', auth_type: 'password', domain: 'portal.tradego.io',
    ip: '119.28.45.201', location: 'Hong Kong, HK',
    headers: { 'User-Agent': 'Mozilla/5.0 (Windows NT 10.0; Win64; x64) Chrome/131.0', 'X-Forwarded-For': '119.28.45.201', 'X-Trace-Id': 'tr_lg_901008' },
    code: '40101', response: '登录密码错误（当前已连续失败 4/5 次）', created_at: '2026-12-10 09:19:48',
  },
  {
    id: 901007, merchant_id: 1098, merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail',
    merchant_user_id: 5009, user_name: 'novapay_admin', auth_type: 'password', domain: 'portal.latambridge.io',
    ip: '34.95.188.12', location: 'Mexico City, MX',
    headers: { 'User-Agent': 'Mozilla/5.0 (Macintosh; Intel Mac OS X 14_5) Safari/17.6', 'X-Forwarded-For': '34.95.188.12', 'X-Trace-Id': 'tr_lg_901007' },
    code: '200', response: '登录成功（未绑定 MFA，已下发引导绑定提示）', created_at: '2026-12-09 21:14:07',
  },
  {
    id: 901006, merchant_id: 1001, merchant_no: 'AG1001', merchant_name: 'LatamBridge Partners (一级代理)',
    merchant_user_id: 5004, user_name: 'ag1001_owner', auth_type: 'ga', domain: 'portal.latambridge.io',
    ip: '189.203.112.64', location: 'Monterrey, MX',
    headers: { 'User-Agent': 'Mozilla/5.0 (Macintosh; Intel Mac OS X 15_1) Chrome/131.0', 'X-Forwarded-For': '189.203.112.64', 'X-Trace-Id': 'tr_lg_901006' },
    code: '40103', response: '谷歌验证器 TOTP 动态口令校验失败（请检查设备时间同步）', created_at: '2026-12-09 18:05:11',
  },
  {
    id: 901005, merchant_id: 1001, merchant_no: 'AG1001', merchant_name: 'LatamBridge Partners (一级代理)',
    merchant_user_id: 5004, user_name: 'ag1001_owner', auth_type: 'ga', domain: 'portal.latambridge.io',
    ip: '189.203.112.64', location: 'Monterrey, MX',
    headers: { 'User-Agent': 'Mozilla/5.0 (Macintosh; Intel Mac OS X 15_1) Chrome/131.0', 'X-Forwarded-For': '189.203.112.64', 'X-Trace-Id': 'tr_lg_901005' },
    code: '200', response: '登录成功（代理商专属门户域名 + TOTP 通过）', created_at: '2026-12-09 18:06:02',
  },
  {
    id: 901004, merchant_id: 1104, merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH',
    merchant_user_id: 5012, user_name: 'eurocraft_ops', auth_type: 'password', domain: 'portal.tradego.io',
    ip: '18.194.22.101', location: 'Frankfurt, DE',
    headers: { 'User-Agent': 'Mozilla/5.0 (X11; Ubuntu; Linux x86_64) Firefox/132.0', 'X-Forwarded-For': '18.194.22.101', 'X-Trace-Id': 'tr_lg_901004' },
    code: '200', response: '首次登录校验通过，已跳转强制修改初始密码页', created_at: '2026-12-07 16:40:25',
  },
  {
    id: 901003, merchant_id: 0, merchant_no: '-', merchant_name: '未知账号探测',
    merchant_user_id: 0, user_name: 'admin_test01', auth_type: 'password', domain: 'portal.tradego.io',
    ip: '45.142.212.88', location: 'Amsterdam, NL',
    headers: { 'User-Agent': 'python-requests/2.32.3', 'X-Forwarded-For': '45.142.212.88', 'X-Trace-Id': 'tr_lg_901003' },
    code: '40101', response: '账号或密码错误（账号不存在，已计入 IP 频控）', created_at: '2026-12-05 03:11:40',
  },
];

// 商户门户操作日志演示数据（对齐 trade_merchant.t_log_merchant_operate）
window.TRADEGO_MERCHANT_OPERATE_LOGS = [
  {
    id: 702011, merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    operator_id: 5002, operator_name: '1090finance', permission_code: 'portal:payout:create', permission_name: '门户发起代付', module: 'payout',
    method: 'POST', route: '/api/v1/portal/payout/orders', consume: 142, code: '200', message: '创建 PIX 代付单成功（已进入自动免审队列）',
    ip: '201.18.44.87',
    headers: { 'X-Request-Id': 'req_op_702011', 'Origin': 'https://portal.rapidcama.com', 'User-Agent': 'Edge/131.0' },
    arguments: { app_id: 'APP_1090_PROD_01', currency: 'BRL', method_code: 'PIX_PAYOUT', amount: '12500.00', payee_account: '***9821', funds_password: '******' },
    response: { code: '200', order_no: 'PO261210000841', status: 'PROCESSING' },
    created_at: '2026-12-10 15:52:10',
  },
  {
    id: 702010, merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    operator_id: 5001, operator_name: '1090admin', permission_code: 'portal:webhook:update', permission_name: '修改代收回调地址', module: 'security',
    method: 'PUT', route: '/api/v1/portal/payin/webhook', consume: 68, code: '200', message: '已更新代收异步回调 URL 并重置连通性测试状态',
    ip: '54.232.118.42',
    headers: { 'X-Request-Id': 'req_op_702010', 'Origin': 'https://portal.rapidcama.com', 'User-Agent': 'Chrome/131.0' },
    arguments: { app_id: 'APP_1090_PROD_01', notify_url: 'https://api.rapidcama.com/webhooks/payin', subscribe_events: ['PAYIN_SUCCESS', 'PAYIN_FAIL', 'REFUND', 'DISPUTE'] },
    response: { code: '200', verify_status: 0, updated_at: '2026-12-10 15:10:04' },
    created_at: '2026-12-10 15:10:04',
  },
  {
    id: 702009, merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    operator_id: 5001, operator_name: '1090admin', permission_code: 'portal:withdraw:apply', permission_name: '申请可用余额提现', module: 'withdraw',
    method: 'POST', route: '/api/v1/portal/withdraw/apply', consume: 385, code: '200', message: '提交 USD 提现申请成功，已冻结提现金额待财务复核',
    ip: '54.232.118.42',
    headers: { 'X-Request-Id': 'req_op_702009', 'Origin': 'https://portal.rapidcama.com', 'User-Agent': 'Chrome/131.0' },
    arguments: { currency: 'USD', amount: '50000.00', bank_account: 'US88****4419', mfa_code: '******', funds_password: '******' },
    response: { code: '200', withdraw_no: 'WD26121000019', frozen_amount: '50000.00' },
    created_at: '2026-12-10 13:25:41',
  },
  {
    id: 702008, merchant_id: 1098, merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail',
    operator_id: 5009, operator_name: 'novapay_admin', permission_code: 'portal:refund:create', permission_name: '发起代收部分退款', module: 'payin',
    method: 'POST', route: '/api/v1/portal/payin/refunds', consume: 215, code: '200', message: '部分退款请求已受理并推送上游通道',
    ip: '34.95.188.12',
    headers: { 'X-Request-Id': 'req_op_702008', 'Origin': 'https://portal.latambridge.io', 'User-Agent': 'Safari/17.6' },
    arguments: { order_no: 'PI261209004912', refund_amount: '450.00', currency: 'MXN', reason: '客户取消部分商品' },
    response: { code: '200', refund_no: 'RF26121000077', status: 'SUBMITTED' },
    created_at: '2026-12-10 10:42:18',
  },
  {
    id: 702007, merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    operator_id: 5002, operator_name: '1090finance', permission_code: 'portal:key:upload', permission_name: '上传/轮换代付公钥', module: 'security',
    method: 'POST', route: '/api/v1/portal/payout/keys', consume: 24, code: '40302', message: '权限不足：角色「财务对账员」无权修改 API 验签公钥',
    ip: '201.18.44.87',
    headers: { 'X-Request-Id': 'req_op_702007', 'Origin': 'https://portal.rapidcama.com', 'User-Agent': 'Edge/131.0' },
    arguments: { app_id: 'APP_1090_PROD_01', sign_alg: 'RSA2', public_key: '[REDACTED_PEM]' },
    response: { code: '40302', error: 'FORBIDDEN_PERMISSION_DENIED' },
    created_at: '2026-12-09 19:18:55',
  },
  {
    id: 702006, merchant_id: 1001, merchant_no: 'AG1001', merchant_name: 'LatamBridge Partners (一级代理)',
    operator_id: 5004, operator_name: 'ag1001_owner', permission_code: 'portal:withdraw:apply', permission_name: '代理佣金提现申请', module: 'withdraw',
    method: 'POST', route: '/api/v1/portal/withdraw/apply', consume: 188, code: '200', message: '代理返佣 USD 提现申请提交成功',
    ip: '189.203.112.64',
    headers: { 'X-Request-Id': 'req_op_702006', 'Origin': 'https://portal.latambridge.io', 'User-Agent': 'Chrome/131.0' },
    arguments: { currency: 'USD', amount: '12000.00', wallet_addr: 'TRx9****7kP2', funds_password: '******' },
    response: { code: '200', withdraw_no: 'WD26120900011', status: 'PENDING_AUDIT' },
    created_at: '2026-12-09 18:15:30',
  },
  {
    id: 702005, merchant_id: 1098, merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail',
    operator_id: 5009, operator_name: 'novapay_admin', permission_code: 'portal:payout:create', permission_name: '门户批量导入代付', module: 'payout',
    method: 'POST', route: '/api/v1/portal/payout/batch', consume: 490, code: '40001', message: '参数校验失败：第 14 行收款账号 CLABE 长度不为 18 位',
    ip: '34.95.188.12',
    headers: { 'X-Request-Id': 'req_op_702005', 'Origin': 'https://portal.latambridge.io', 'User-Agent': 'Safari/17.6' },
    arguments: { currency: 'MXN', file_name: 'payout_dec09.csv', total_rows: 36 },
    response: { code: '40001', error: 'INVALID_CLABE_AT_ROW_14' },
    created_at: '2026-12-09 16:04:12',
  },
  {
    id: 702004, merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    operator_id: 5001, operator_name: '1090admin', permission_code: 'portal:user:create', permission_name: '新增门户子账号', module: 'account',
    method: 'POST', route: '/api/v1/portal/users', consume: 76, code: '200', message: '创建财务对账员子账号 1090finance 成功',
    ip: '54.232.118.42',
    headers: { 'X-Request-Id': 'req_op_702004', 'Origin': 'https://portal.rapidcama.com', 'User-Agent': 'Chrome/131.0' },
    arguments: { user_name: '1090finance', role_id: 3, email: 'fin@rapidcama.com', init_password: '******' },
    response: { code: '200', user_id: 5002 },
    created_at: '2026-12-08 11:20:09',
  },
  {
    id: 702003, merchant_id: 1104, merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH',
    operator_id: 5012, operator_name: 'eurocraft_ops', permission_code: 'portal:security:password', permission_name: '首次登录修改密码', module: 'account',
    method: 'PUT', route: '/api/v1/portal/security/password', consume: 54, code: '200', message: '登录密码更新成功，已清除强制改密标记',
    ip: '18.194.22.101',
    headers: { 'X-Request-Id': 'req_op_702003', 'Origin': 'https://portal.tradego.io', 'User-Agent': 'Firefox/132.0' },
    arguments: { old_password: '******', new_password: '******' },
    response: { code: '200', must_change_pwd: false },
    created_at: '2026-12-07 16:43:18',
  },
  {
    id: 702002, merchant_id: 1112, merchant_no: 'M1112', merchant_name: 'FlashGaming Studio HK',
    operator_id: 5018, operator_name: 'flash_admin', permission_code: 'portal:withdraw:apply', permission_name: '申请可用余额提现', module: 'withdraw',
    method: 'POST', route: '/api/v1/portal/withdraw/apply', consume: 19, code: '40305', message: '业务拦截：商户当前处于「冻结」状态，禁止发起提现',
    ip: '119.28.45.201',
    headers: { 'X-Request-Id': 'req_op_702002', 'Origin': 'https://portal.tradego.io', 'User-Agent': 'Chrome/131.0' },
    arguments: { currency: 'USD', amount: '10000.00', funds_password: '******' },
    response: { code: '40305', error: 'MERCHANT_STATUS_FROZEN' },
    created_at: '2026-12-05 18:24:50',
  },
];
