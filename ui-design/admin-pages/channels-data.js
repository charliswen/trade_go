// 共享的上游通道、适配器与 MID 演示数据集（供 channels.html / channel-setup.html / adapters.html 复用）
window.TRADEGO_CHANNEL_FEE_TYPES = [
  { code: 1, name: '成功交易成本', isRebate: false },
  { code: 2, name: '失败交易成本', isRebate: false },
  { code: 3, name: '退款成本', isRebate: false },
  { code: 4, name: '预拒付成本', isRebate: false },
  { code: 5, name: '正式拒付成本', isRebate: false },
  { code: 6, name: '3DS验证成本', isRebate: false },
  { code: 7, name: '预授权/请款成本', isRebate: false },
  { code: 8, name: '渠道返佣', isRebate: true },
];

window.TRADEGO_ADAPTERS = {
  payplus: {
    code: 'payplus', name: 'PayPlus 全球收单', desc: '支持巴西 PIX、欧美信用卡、Apple Pay 与全球本地代付',
    prodBaseUrl: 'https://api.payplus.net', sandboxBaseUrl: 'https://pay-sandbox.payplus.net', defaultTimeout: 8000,
    capabilities: ['代收 PayIn', '代付 PayOut', '原路退款', '电子回单', '上游查余额'],
    countries: ['BR', 'US', 'GB', 'DE', 'FR'], currencies: ['BRL', 'USD', 'EUR', 'GBP'],
    tradeWays: [
      { biz_type: 1, method_code: 'PIX', name: 'PIX 即时扫码', currencies: ['BRL'], countries: ['BR'] },
      { biz_type: 1, method_code: 'CARD_VISA', name: '国际信用卡 (3DS)', currencies: ['USD', 'EUR', 'GBP'], countries: ['US', 'GB', 'DE'] },
      { biz_type: 1, method_code: 'APPLE_PAY', name: 'Apple Pay', currencies: ['USD', 'EUR'], countries: ['US', 'DE'] },
      { biz_type: 2, method_code: 'PIX_PAYOUT', name: 'PIX 即时代付', currencies: ['BRL'], countries: ['BR'] },
      { biz_type: 2, method_code: 'LOCAL_WIRE', name: '本地银行电汇', currencies: ['USD', 'EUR'], countries: ['US', 'DE'] },
    ],
    schema: [
      { key: 'app_id', name: '上游应用编号', group: 'common', required: true, secret: false, type: 'text', desc: 'PayPlus 控制台分配的 AppID' },
      { key: 'sign_type', name: '签名算法', group: 'common', required: true, secret: false, type: 'text', desc: '默认 RSA2' },
      { key: 'payin_private_key', name: '代收商户 RSA 私钥 (PEM)', group: 'payin', required: true, secret: true, type: 'textarea', desc: 'PKCS8 PEM 私钥，用于代收加签' },
      { key: 'payin_platform_pub_key', name: '代收上游平台公钥', group: 'payin', required: true, secret: false, type: 'textarea', desc: '用于验签上游代收回调' },
      { key: 'payout_secret_key', name: '代付接口签名密钥', group: 'payout', required: true, secret: true, type: 'text', desc: '独立代付密钥，支持与代收隔离' },
      { key: 'payout_callback_secret', name: '代付回调验签密钥', group: 'payout', required: true, secret: true, type: 'text', desc: '验证代付终态异步通知' },
    ],
  },
  haipay: {
    code: 'haipay', name: 'HaiPay 拉美本地付', desc: '专注拉美本地钱包、巴西 PIX 与墨西哥 SPEI 收付款',
    prodBaseUrl: 'https://gateway.haipay.lat', sandboxBaseUrl: 'https://sandbox.haipay.lat', defaultTimeout: 10000,
    capabilities: ['代收 PayIn', '代付 PayOut', '代付撤销', 'H5 领款链接'],
    countries: ['BR', 'MX', 'CO', 'CL'], currencies: ['BRL', 'MXN', 'COP'],
    tradeWays: [
      { biz_type: 1, method_code: 'SPEI', name: '墨西哥 SPEI 转账', currencies: ['MXN'], countries: ['MX'] },
      { biz_type: 1, method_code: 'PIX', name: '巴西 PIX 收款', currencies: ['BRL'], countries: ['BR'] },
      { biz_type: 2, method_code: 'SPEI_PAYOUT', name: 'SPEI 即时代付', currencies: ['MXN'], countries: ['MX'] },
      { biz_type: 2, method_code: 'CLAIM_H5', name: 'H5 链接领款', currencies: ['BRL', 'MXN'], countries: ['BR', 'MX'] },
    ],
    schema: [
      { key: 'merchant_code', name: 'HaiPay 商户编码', group: 'common', required: true, secret: false, type: 'text', desc: '如 HP_MX_9001' },
      { key: 'api_secret', name: '全局 API 签名秘钥', group: 'common', required: true, secret: true, type: 'text', desc: 'HMAC-SHA256 密钥' },
      { key: 'payin_notify_salt', name: '代收回调盐值', group: 'payin', required: true, secret: true, type: 'text', desc: '可选独立代收验签盐' },
      { key: 'payout_passphrase', name: '代付出款口令', group: 'payout', required: true, secret: true, type: 'text', desc: '高危出款二次校验口令' },
    ],
  },
  stripe_acq: {
    code: 'stripe_acq', name: 'Stripe 国际卡收单', desc: '欧美 Visa / Mastercard / SEPA 高通过率收单通道',
    prodBaseUrl: 'https://api.stripe.com', sandboxBaseUrl: 'https://api.stripe.com', defaultTimeout: 6000,
    capabilities: ['代收 PayIn', '原路退款', '3DS 2.0 挑战'],
    countries: ['US', 'GB', 'DE', 'FR'], currencies: ['USD', 'EUR', 'GBP'],
    tradeWays: [
      { biz_type: 1, method_code: 'CARD_VISA', name: 'Visa / MC 国际卡', currencies: ['USD', 'EUR', 'GBP'], countries: ['US', 'GB', 'DE'] },
      { biz_type: 1, method_code: 'SEPA_DEBIT', name: 'SEPA 借记', currencies: ['EUR'], countries: ['DE', 'FR'] },
    ],
    schema: [
      { key: 'secret_key', name: 'Stripe Secret Key (sk_live_)', group: 'common', required: true, secret: true, type: 'text', desc: '以 sk_live_ 或 sk_test_ 开头' },
      { key: 'webhook_signing_secret', name: 'Webhook 验签密钥 (whsec_)', group: 'payin', required: true, secret: true, type: 'text', desc: '用于验证 Stripe-Signature 头' },
    ],
  },
};

window.TRADEGO_CHANNELS = [
  { channel_code: 'PAYPLUS_BR_PROD', channel_name: 'PayPlus 巴西生产通道', adapter_code: 'payplus', env: 2, api_base_url: 'https://api.payplus.net', callback_domain: 'https://cb.tradego.io', checkout_domain: 'https://pay.tradego.io', callback_token: 'cbtk_pp_br_9f4a2e81c0d74b3a', timeout_ms: 8000, supported_currencies: ['BRL', 'USD'], supported_countries: ['BR', 'US'], webhook_ip_whitelist: '54.232.118.42, 18.229.61.109', status: 1 },
  { channel_code: 'HAIPAY_LATAM_01', channel_name: 'HaiPay 拉美生产通道', adapter_code: 'haipay', env: 2, api_base_url: 'https://gateway.haipay.lat', callback_domain: 'https://cb.tradego.io', checkout_domain: 'https://pay.tradego.io', callback_token: 'cbtk_hp_latam_7e1b6c30a9f2', timeout_ms: 10000, supported_currencies: ['MXN', 'BRL'], supported_countries: ['MX', 'BR'], webhook_ip_whitelist: '34.95.188.12', status: 1 },
  { channel_code: 'ACQ_BACKUP_EU', channel_name: 'Stripe 欧洲卡收单通道', adapter_code: 'stripe_acq', env: 2, api_base_url: 'https://api.stripe.com', callback_domain: 'https://cb.tradego.io', checkout_domain: 'https://pay.tradego.io', callback_token: 'cbtk_st_eu_3d8c41b5e920a1f7', timeout_ms: 6000, supported_currencies: ['EUR', 'GBP', 'USD'], supported_countries: ['DE', 'FR', 'GB'], webhook_ip_whitelist: '3.18.12.63/32', status: 2 },
  { channel_code: 'PAYPLUS_SANDBOX', channel_name: 'PayPlus 沙盒联调通道', adapter_code: 'payplus', env: 1, api_base_url: 'https://pay-sandbox.payplus.net', callback_domain: 'https://cb-sbx.tradego.io', checkout_domain: 'https://pay-sbx.tradego.io', callback_token: 'cbtk_pp_sbx_5a02d91f44c8', timeout_ms: 12000, supported_currencies: ['BRL', 'USD'], supported_countries: ['BR', 'US'], webhook_ip_whitelist: '不限（沙盒）', status: 1 },
];

window.TRADEGO_ACCOUNTS = [
  {
    account_code: 'MID_PP_BR_01', channel_code: 'PAYPLUS_BR_PROD', account_name: 'PayPlus 巴西主力 PIX 户', mid: 'PP-BR-88201',
    has_credentials: true, savedSecrets: ['payin_private_key', 'payout_secret_key', 'payout_callback_secret'],
    balance_available: '1,248,560.40', balance_frozen: '32,000.00', balance_currency: 'BRL', balance_synced_at: '16:02', supports_balance: true,
    sync_order_enabled: true, sync_order_interval_sec: 0, sync_balance_enabled: true, sync_balance_interval_sec: 300,
    daily_limit: '1000000.00', daily_used_pct: 62, monthly_limit: '25000000.00', limit_currency: 'BRL', settle_cycle: 'D0',
    weight: 70, status: 1, egress_proxy: '', remark: '巴西主力 PIX 收付一体户，T+0 回款',
    products: [
      {
        biz_type: 1, method_code: 'PIX', currency: 'BRL', country_code: 'BR', enabled: true, weight: 90,
        min_amount: '10', max_amount: '50,000', fixed_amounts: '', daily_limit: '500,000',
        daily_start_time: '00:00', daily_end_time: '23:59',
        fees: [
          { fee_type: 1, rate: '0.012', fixed_fee: '0.20', min_fee: '0.50', max_fee: '200.00' },
          { fee_type: 2, rate: '0', fixed_fee: '0.10', min_fee: '0', max_fee: '0' },
          { fee_type: 3, rate: '0', fixed_fee: '0.50', min_fee: '0', max_fee: '0' },
          { fee_type: 8, rate: '0.003', fixed_fee: '0.00', min_fee: '0', max_fee: '0' },
        ],
      },
      {
        biz_type: 1, method_code: 'APPLE_PAY', currency: 'BRL', country_code: 'BR', enabled: true, weight: 30,
        min_amount: '50', max_amount: '1,000', fixed_amounts: '50,100,200,500,1000', daily_limit: '100,000',
        daily_start_time: '08:00', daily_end_time: '22:00',
        fees: [
          { fee_type: 1, rate: '0.025', fixed_fee: '0.30', min_fee: '1.00', max_fee: '0' },
          { fee_type: 6, rate: '0', fixed_fee: '0.15', min_fee: '0', max_fee: '0' },
          { fee_type: 8, rate: '0.005', fixed_fee: '0.00', min_fee: '0', max_fee: '0' },
        ],
      },
      {
        biz_type: 1, method_code: 'CARD_VISA', currency: 'BRL', country_code: 'BR', enabled: false, weight: 20,
        min_amount: '20', max_amount: '10,000', fixed_amounts: '', daily_limit: '200,000',
        daily_start_time: '00:00', daily_end_time: '23:59',
        fees: [
          { fee_type: 1, rate: '0.028', fixed_fee: '0.30', min_fee: '0', max_fee: '0' },
          { fee_type: 5, rate: '0', fixed_fee: '80.00', min_fee: '0', max_fee: '0' },
        ],
      },
      {
        biz_type: 2, method_code: 'PIX_PAYOUT', currency: 'BRL', country_code: 'BR', enabled: true, weight: 100,
        min_amount: '20', max_amount: '100,000', fixed_amounts: '', daily_limit: '800,000',
        daily_start_time: '06:00', daily_end_time: '23:30',
        fees: [
          { fee_type: 1, rate: '0.005', fixed_fee: '1.50', min_fee: '2.00', max_fee: '150.00' },
          { fee_type: 2, rate: '0', fixed_fee: '0.50', min_fee: '0', max_fee: '0' },
          { fee_type: 8, rate: '0.002', fixed_fee: '0.20', min_fee: '0', max_fee: '0' },
        ],
      },
    ],
  },
  {
    account_code: 'MID_PP_US_02', channel_code: 'PAYPLUS_BR_PROD', account_name: 'PayPlus 北美国际卡户', mid: 'PP-US-44109',
    has_credentials: true, savedSecrets: ['payin_private_key'],
    balance_available: '286,410.85', balance_frozen: '14,500.00', balance_currency: 'USD', balance_synced_at: '16:01', supports_balance: true,
    sync_order_enabled: true, sync_order_interval_sec: 45, sync_balance_enabled: true, sync_balance_interval_sec: 0,
    daily_limit: '300000.00', daily_used_pct: 89, monthly_limit: '6000000.00', limit_currency: 'USD', settle_cycle: 'T+1',
    weight: 85, status: 1, egress_proxy: 'socks5://egress-us-01:1080', remark: '高转化 3DS2 通道，注意日限额即将触顶',
    products: [
      {
        biz_type: 1, method_code: 'CARD_VISA', currency: 'USD', country_code: 'US', enabled: true, weight: 85, min_amount: '5', max_amount: '10,000', daily_limit: '200,000',
        fees: [
          { fee_type: 1, rate: '0.028', fixed_fee: '0.30', min_fee: '0.50', max_fee: '0' },
          { fee_type: 4, rate: '0', fixed_fee: '10.00', min_fee: '0', max_fee: '0' },
          { fee_type: 5, rate: '0', fixed_fee: '25.00', min_fee: '0', max_fee: '0' },
          { fee_type: 6, rate: '0', fixed_fee: '0.08', min_fee: '0', max_fee: '0' },
          { fee_type: 7, rate: '0', fixed_fee: '0.10', min_fee: '0', max_fee: '0' },
        ],
      },
      {
        biz_type: 1, method_code: 'APPLE_PAY', currency: 'USD', country_code: 'US', enabled: true, weight: 70, min_amount: '5', max_amount: '5,000', daily_limit: '100,000',
        fees: [
          { fee_type: 1, rate: '0.026', fixed_fee: '0.30', min_fee: '0', max_fee: '0' },
        ],
      },
    ],
  },
  {
    account_code: 'MID_HP_MX_01', channel_code: 'HAIPAY_LATAM_01', account_name: 'HaiPay 墨西哥 SPEI 主户', mid: 'HP-MX-9012',
    has_credentials: true, savedSecrets: ['api_secret', 'payin_notify_salt', 'payout_passphrase'],
    balance_available: '942,180.00', balance_frozen: '0.00', balance_currency: 'MXN', balance_synced_at: '15:59', supports_balance: true,
    daily_limit: '500000.00', daily_used_pct: 38, monthly_limit: '12000000.00', limit_currency: 'MXN', settle_cycle: 'D0',
    weight: 100, status: 1, egress_proxy: '', remark: '支持 SPEI 实时到账与 H5 领款',
    products: [
      {
        biz_type: 1, method_code: 'SPEI', currency: 'MXN', country_code: 'MX', enabled: true, weight: 100, min_amount: '100', max_amount: '200,000', daily_limit: '500,000',
        fees: [
          { fee_type: 1, rate: '0.015', fixed_fee: '3.00', min_fee: '5.00', max_fee: '500.00' },
          { fee_type: 2, rate: '0', fixed_fee: '1.00', min_fee: '0', max_fee: '0' },
        ],
      },
      {
        biz_type: 2, method_code: 'SPEI_PAYOUT', currency: 'MXN', country_code: 'MX', enabled: true, weight: 95, min_amount: '100', max_amount: '150,000', daily_limit: '400,000',
        fees: [
          { fee_type: 1, rate: '0.008', fixed_fee: '5.00', min_fee: '5.00', max_fee: '300.00' },
          { fee_type: 2, rate: '0', fixed_fee: '2.00', min_fee: '0', max_fee: '0' },
        ],
      },
      {
        biz_type: 2, method_code: 'CLAIM_H5', currency: 'MXN', country_code: 'MX', enabled: false, weight: 60, min_amount: '100', max_amount: '50,000', daily_limit: '150,000',
        fees: [
          { fee_type: 1, rate: '0.010', fixed_fee: '4.00', min_fee: '0', max_fee: '0' },
        ],
      },
    ],
  },
  {
    account_code: 'MID_EU_CARD_03', channel_code: 'ACQ_BACKUP_EU', account_name: 'Stripe 欧洲备选卡户', mid: 'acct_1Q9x2EU',
    has_credentials: true, savedSecrets: ['secret_key', 'webhook_signing_secret'],
    balance_available: '84,210.00', balance_frozen: '1,200.00', balance_currency: 'EUR', balance_synced_at: '账本估算', supports_balance: false,
    sync_order_enabled: true, sync_order_interval_sec: 0, sync_balance_enabled: false, sync_balance_interval_sec: 0,
    daily_limit: '200000.00', daily_used_pct: 11, monthly_limit: '4000000.00', limit_currency: 'EUR', settle_cycle: 'T+2',
    weight: 30, status: 2, egress_proxy: '', remark: '近 5 分钟成功率低于阈值，自动熔断半开探测中',
    products: [
      {
        biz_type: 1, method_code: 'CARD_VISA', currency: 'EUR', country_code: 'DE', enabled: true, weight: 30, min_amount: '1', max_amount: '5,000', daily_limit: '200,000',
        fees: [
          { fee_type: 1, rate: '0.025', fixed_fee: '0.25', min_fee: '0', max_fee: '0' },
          { fee_type: 5, rate: '0', fixed_fee: '15.00', min_fee: '0', max_fee: '0' },
          { fee_type: 6, rate: '0', fixed_fee: '0.05', min_fee: '0', max_fee: '0' },
        ],
      },
    ],
  },
  {
    account_code: 'MID_PP_SBX_01', channel_code: 'PAYPLUS_SANDBOX', account_name: 'PayPlus 沙盒测试户', mid: 'PP-SBX-001',
    has_credentials: false, savedSecrets: [],
    balance_available: '0.00', balance_frozen: '0.00', balance_currency: 'USD', balance_synced_at: '未同步', supports_balance: true,
    daily_limit: '0', daily_used_pct: 0, monthly_limit: '0', limit_currency: 'USD', settle_cycle: 'T+1',
    weight: 100, status: 1, egress_proxy: '', remark: '待补全测试私钥后供商户联调使用',
    products: [],
  },
];

// 通道成本变更审计记录（支持 1~8 类动态费用项：百分比 / 固定值 / 最小值 / 最大值完整前后快照）
window.TRADEGO_CHANNEL_COST_LOGS = [
  {
    id: 'cl_1001',
    time: '2026-12-09 16:40:18',
    account_code: 'MID_PP_BR_01',
    account_name: 'PayPlus 巴西主力 PIX 户',
    adapter_code: 'payplus',
    biz_type: 1,
    method_code: 'PIX',
    currency: 'BRL',
    changes: [
      { fee_type: 1, kind: 'MODIFIED', before: { rate: '0.015', fixed_fee: '0.25', min_fee: '0.50', max_fee: '300.00' }, after: { rate: '0.012', fixed_fee: '0.20', min_fee: '0.50', max_fee: '200.00' } },
      { fee_type: 8, kind: 'MODIFIED', before: { rate: '0.002', fixed_fee: '0.00', min_fee: '0', max_fee: '0' }, after: { rate: '0.003', fixed_fee: '0.00', min_fee: '0', max_fee: '0' } },
    ],
    direction: 'DOWN',
    operator: 'ops_superadmin',
    reason: '月交易额破 2000 万 BRL，上游阶梯降价（封顶下调至 200 BRL）并提高渠道返佣',
  },
  {
    id: 'cl_1002',
    time: '2026-12-09 11:15:42',
    account_code: 'MID_PP_US_02',
    account_name: 'PayPlus 北美国际卡户',
    adapter_code: 'payplus',
    biz_type: 1,
    method_code: 'CARD_VISA',
    currency: 'USD',
    changes: [
      { fee_type: 1, kind: 'MODIFIED', before: { rate: '0.025', fixed_fee: '0.30', min_fee: '0.50', max_fee: '0' }, after: { rate: '0.028', fixed_fee: '0.30', min_fee: '0.50', max_fee: '0' } },
      { fee_type: 5, kind: 'MODIFIED', before: { rate: '0', fixed_fee: '20.00', min_fee: '0', max_fee: '0' }, after: { rate: '0', fixed_fee: '25.00', min_fee: '0', max_fee: '0' } },
      { fee_type: 6, kind: 'ADDED', before: null, after: { rate: '0', fixed_fee: '0.08', min_fee: '0', max_fee: '0' } },
    ],
    direction: 'UP',
    operator: 'finance_lead',
    reason: '卡组织跨境交换费与正式拒付成本上调，并新增 3DS 验证单笔成本',
  },
  {
    id: 'cl_1003',
    time: '2026-12-08 19:22:09',
    account_code: 'MID_PP_BR_01',
    account_name: 'PayPlus 巴西主力 PIX 户',
    adapter_code: 'payplus',
    biz_type: 2,
    method_code: 'PIX_PAYOUT',
    currency: 'BRL',
    changes: [
      { fee_type: 1, kind: 'MODIFIED', before: { rate: '0.006', fixed_fee: '1.80', min_fee: '2.00', max_fee: '200.00' }, after: { rate: '0.005', fixed_fee: '1.50', min_fee: '2.00', max_fee: '150.00' } },
      { fee_type: 2, kind: 'MODIFIED', before: { rate: '0', fixed_fee: '0.80', min_fee: '0', max_fee: '0' }, after: { rate: '0', fixed_fee: '0.50', min_fee: '0', max_fee: '0' } },
    ],
    direction: 'DOWN',
    operator: 'ops_superadmin',
    reason: '新签巴西 D0 代付协议，全面下调成功出款成本与失败退票成本',
  },
  {
    id: 'cl_1004',
    time: '2026-12-07 14:05:33',
    account_code: 'MID_HP_MX_01',
    account_name: 'HaiPay 墨西哥 SPEI 主户',
    adapter_code: 'haipay',
    biz_type: 1,
    method_code: 'SPEI',
    currency: 'MXN',
    changes: [
      { fee_type: 2, kind: 'ADDED', before: null, after: { rate: '0', fixed_fee: '1.00', min_fee: '0', max_fee: '0' } },
      { fee_type: 3, kind: 'REMOVED', before: { rate: '0', fixed_fee: '2.00', min_fee: '0', max_fee: '0' }, after: null },
    ],
    direction: 'ADJUST',
    operator: 'finance_lead',
    reason: '上游免除 SPEI 退款成本，补充录入失败交易单笔成本',
  },
];
