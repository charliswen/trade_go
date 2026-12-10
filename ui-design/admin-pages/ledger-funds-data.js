// 商户内充、余额互转、人工调账与预支台账共享演示数据（对齐 trade_ledger 核心账务表）

window.TRADEGO_POOL_META = {
  1: { key: 'available', name: '可用余额', cls: 'badge-ok' },
  2: { key: 'pending',   name: '待结算在途', cls: 'badge-indigo' },
  3: { key: 'frozen',    name: '业务冻结', cls: 'badge-err' },
  4: { key: 'rolling',   name: '循环保证金', cls: 'badge-warn' },
  5: { key: 'fixed',     name: '固定保证金', cls: 'badge-slate' },
  6: { key: 'advance',   name: '已预支金额', cls: 'badge-warn' },
};

window.TRADEGO_ADJUST_TYPES = {
  1: '线下打款充值',
  2: '对账差错调账',
  3: '人工定额保证金划转/释放',
  4: '人工预支发放/核销',
  5: '费用补扣/退费',
};

window.TRADEGO_SOURCE_CHANNELS = {
  1: { label: '运营后台', cls: 'badge-indigo' },
  2: { label: 'Telegram 群指令', cls: 'badge-ok' },
  3: { label: 'Lark 群指令', cls: 'badge-warn' },
};

// 参考基准汇率矩阵（用于内充与跨币种换汇自动试算）
window.TRADEGO_FX_RATES = {
  'USDT:USD': 1.0000, 'USD:USDT': 1.0000,
  'USD:BRL': 5.8200,  'BRL:USD': 0.1718,
  'USD:MXN': 20.1500, 'MXN:USD': 0.0496,
  'USD:EUR': 0.9450,  'EUR:USD': 1.0582,
  'EUR:BRL': 6.1580,  'BRL:EUR': 0.1624,
  'USDT:BRL': 5.8200, 'USDT:MXN': 20.1500, 'USDT:EUR': 0.9450,
};

// 1. 商户内充单（对齐 t_ledger_deposit_order）
window.TRADEGO_DEPOSIT_ORDERS = [
  {
    deposit_no: 'DP2612100004', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    origin_currency: 'USDT', origin_amount: '50000.00', target_currency: 'BRL', fx_rate: '5.8200', credit_amount: '291000.00',
    merchant_voucher: 'txid:0x9f2a...8c41 (TRC20 回执)', platform_voucher: '',
    status: 1, // 1:待财务审核 2:已入账 3:已驳回 4:已取消
    source_channel: 2, ext_request_id: 'tg:-100219881:48219', journal_no: '',
    applicant: 'ops_manager', reviewer: '', reviewed_at: '', reject_reason: '',
    remark: '大促代付备付金加急内充，商户已转 USDT 至平台归集地址',
    created_at: '2026-12-10 15:40:12',
  },
  {
    deposit_no: 'DP2612100003', merchant_id: 1098, merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail',
    origin_currency: 'USD', origin_amount: '20000.00', target_currency: 'MXN', fx_rate: '20.1500', credit_amount: '403000.00',
    merchant_voucher: 'SWIFT_MT103_20261210.pdf', platform_voucher: '',
    status: 1,
    source_channel: 1, ext_request_id: '', journal_no: '',
    applicant: 'ops_superadmin', reviewer: '', reviewed_at: '', reject_reason: '',
    remark: '电汇美元内充转比索代付头寸，待财务核对银行流水到账',
    created_at: '2026-12-10 11:25:08',
  },
  {
    deposit_no: 'DP2612090018', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    origin_currency: 'USD', origin_amount: '30000.00', target_currency: 'USD', fx_rate: '1.0000', credit_amount: '30000.00',
    merchant_voucher: 'mercury_wire_1209.png', platform_voucher: 'citibank_credit_1209.pdf',
    status: 2,
    source_channel: 1, ext_request_id: '', journal_no: 'LD26120900812',
    applicant: 'ops_manager', reviewer: 'fin_lead', reviewed_at: '2026-12-09 16:45:10', reject_reason: '',
    remark: '常规美元备付金内充，已核验花旗到账并入可用池',
    created_at: '2026-12-09 16:10:05',
  },
  {
    deposit_no: 'DP2612080009', merchant_id: 1104, merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH',
    origin_currency: 'EUR', origin_amount: '10000.00', target_currency: 'EUR', fx_rate: '1.0000', credit_amount: '10000.00',
    merchant_voucher: 'sepa_slip_1208.png', platform_voucher: '',
    status: 3,
    source_channel: 3, ext_request_id: 'lark:oc_9921:msg_772', journal_no: '',
    applicant: 'ops_sales', reviewer: 'fin_lead', reviewed_at: '2026-12-08 18:02:41', reject_reason: '付款方抬头与 KYB 注册企业不一致（第三方代付），已原路退回',
    remark: 'SEPA 线下转账内充申请',
    created_at: '2026-12-08 17:15:30',
  },
];

// 2. 余额互转单（支持「跨商户同币种互转」与「同商户跨币种换汇 t_ledger_fx_order」）
window.TRADEGO_TRANSFER_ORDERS = [
  {
    transfer_no: 'TR2612100002', mode: 'INTER_MERCHANT', // INTER_MERCHANT | FX_SWAP
    from_merchant_id: 1001, from_merchant_no: 'AG1001', from_merchant_name: 'LatamBridge Partners (一级代理)', from_currency: 'USD', from_amount: '8000.00',
    to_merchant_id: 1098, to_merchant_no: 'M1098', to_merchant_name: 'NovaPay Latam Retail', to_currency: 'USD', to_amount: '8000.00',
    base_rate: '1.0000', markup_rate: '0', exec_rate: '1.0000', fee_amount: '0.00', fx_spread_income: '0.00',
    status: 1, // 1:待审核 2:已完成入账 3:已驳回
    journal_no: '', applicant: 'ops_manager', reviewer: '', reviewed_at: '',
    remark: '一级代理 AG1001 向名下直属商户 M1098 划转 USD 运营资金',
    created_at: '2026-12-10 15:18:40',
  },
  {
    transfer_no: 'FX2612100005', mode: 'FX_SWAP',
    from_merchant_id: 1090, from_merchant_no: 'M1090', from_merchant_name: '1090_rapidcama', from_currency: 'USD', from_amount: '20000.00',
    to_merchant_id: 1090, to_merchant_no: 'M1090', to_merchant_name: '1090_rapidcama', to_currency: 'BRL', to_amount: '115818.00',
    base_rate: '5.8200', markup_rate: '0.0050', exec_rate: '5.7909', fee_amount: '0.00', fx_spread_income: '582.00',
    status: 1,
    journal_no: '', applicant: 'ops_superadmin', reviewer: '', reviewed_at: '',
    remark: '商户可用 USD 换汇为 BRL 补充 PIX 代付头寸（加点 0.50%）',
    created_at: '2026-12-10 14:05:22',
  },
  {
    transfer_no: 'FX2612090014', mode: 'FX_SWAP',
    from_merchant_id: 1090, from_merchant_no: 'M1090', from_merchant_name: '1090_rapidcama', from_currency: 'EUR', from_amount: '15000.00',
    to_merchant_id: 1090, to_merchant_no: 'M1090', to_merchant_name: '1090_rapidcama', to_currency: 'USD', to_amount: '15809.51',
    base_rate: '1.0582', markup_rate: '0.0040', exec_rate: '1.0540', fee_amount: '0.00', fx_spread_income: '63.49',
    status: 2,
    journal_no: 'LD26120900765', applicant: 'ops_superadmin', reviewer: 'fin_lead', reviewed_at: '2026-12-09 19:20:03',
    remark: '欧洲站 EUR 归集换汇为 USD 统一提现',
    created_at: '2026-12-09 19:10:15',
  },
  {
    transfer_no: 'TR2612070008', mode: 'INTER_MERCHANT',
    from_merchant_id: 1090, from_merchant_no: 'M1090', from_merchant_name: '1090_rapidcama', from_currency: 'BRL', from_amount: '25000.00',
    to_merchant_id: 1001, to_merchant_no: 'AG1001', to_merchant_name: 'LatamBridge Partners (一级代理)', to_currency: 'BRL', to_amount: '25000.00',
    base_rate: '1.0000', markup_rate: '0', exec_rate: '1.0000', fee_amount: '0.00', fx_spread_income: '0.00',
    status: 2,
    journal_no: 'LD26120700391', applicant: 'fin_ops', reviewer: 'fin_lead', reviewed_at: '2026-12-07 15:11:09',
    remark: '双方签字授权同主体关联户 BRL 内部结算划转',
    created_at: '2026-12-07 14:48:00',
  },
];

// 3. 人工调账单（对齐 t_ledger_adjust_order）
window.TRADEGO_ADJUST_ORDERS = [
  {
    adjust_no: 'AD2612100006', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    currency: 'USD', pool_type: 1, direction: 2, adjust_type: 5, amount: '350.00',
    status: 1, // 1:待审核 2:已通过并入账 3:已驳回 4:已撤回
    source_channel: 1, journal_no: '',
    reason: '补扣 11 月国际卡 3DS 通道账单差异费用（附通道对账单）',
    applicant: 'fin_ops', reviewer: '', reviewed_at: '', reject_reason: '',
    created_at: '2026-12-10 15:02:14',
  },
  {
    adjust_no: 'AD2612100003', merchant_id: 1104, merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH',
    currency: 'EUR', pool_type: 5, direction: 1, adjust_type: 3, amount: '5000.00',
    status: 1,
    source_channel: 1, journal_no: '',
    reason: '观察期商户加收定额保证金 5,000 EUR（风控委员会决议 #RC-1210）',
    applicant: 'risk_lead', reviewer: '', reviewed_at: '', reject_reason: '',
    created_at: '2026-12-10 10:15:39',
  },
  {
    adjust_no: 'AD2612090011', merchant_id: 1098, merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail',
    currency: 'MXN', pool_type: 1, direction: 1, adjust_type: 2, amount: '4280.50',
    status: 2,
    source_channel: 2, journal_no: 'LD26120900690',
    reason: 'SPEI 上游通道长款核销补账（批次 REC261208-MX）',
    applicant: 'ops_manager', reviewer: 'fin_lead', reviewed_at: '2026-12-09 14:30:22', reject_reason: '',
    created_at: '2026-12-09 14:05:11',
  },
  {
    adjust_no: 'AD2612080004', merchant_id: 1112, merchant_no: 'M1112', merchant_name: 'FlashGaming Studio HK',
    currency: 'USD', pool_type: 3, direction: 1, adjust_type: 2, amount: '8500.00',
    status: 2,
    source_channel: 1, journal_no: 'LD26120800215',
    reason: '拒付预估风险敞口人工追加业务冻结',
    applicant: 'risk_lead', reviewer: 'ops_superadmin', reviewed_at: '2026-12-08 11:18:04', reject_reason: '',
    created_at: '2026-12-08 11:02:19',
  },
];

// 4. 预支台账（对齐 t_ledger_advance_record）
window.TRADEGO_ADVANCE_RECORDS = [
  {
    advance_no: 'AV2612080002', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    currency: 'USD', advance_type: 1, biz_no: 'AD2612080001',
    principal_amount: '25000.00', fee_amount: '125.00', repaid_amount: '10000.00', remain_amount: '15000.00',
    due_at: '2026-12-15 23:59', repaid_at: '', status: 2, // 1:待归还 2:部分归还 3:已结清 4:已核销
    grant_journal_no: 'LD26120800102', operator: 'fin_lead',
    remark: '大促周末临时授信预支 25,000 USD，已抵扣归还 10,000 USD',
    created_at: '2026-12-08 09:30:00',
  },
  {
    advance_no: 'AV2612090005', merchant_id: 1098, merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail',
    currency: 'MXN', advance_type: 2, biz_no: 'PO261209003110',
    principal_amount: '80000.00', fee_amount: '0.00', repaid_amount: '0.00', remain_amount: '80000.00',
    due_at: '2026-12-12 18:00', repaid_at: '', status: 1,
    grant_journal_no: 'LD26120900514', operator: 'SYSTEM_AUTO',
    remark: 'VIP 商户 SPEI 代付高峰期自动触发额度内透支预支，待 T+0 清算回款抵扣',
    created_at: '2026-12-09 20:14:33',
  },
  {
    advance_no: 'AV2612050001', merchant_id: 1112, merchant_no: 'M1112', merchant_name: 'FlashGaming Studio HK',
    currency: 'USD', advance_type: 1, biz_no: 'AD2612050009',
    principal_amount: '12000.00', fee_amount: '240.00', repaid_amount: '0.00', remain_amount: '12000.00',
    due_at: '2026-12-09 23:59', repaid_at: '', status: 1,
    grant_journal_no: 'LD26120500048', operator: 'ops_manager',
    remark: '已逾期！商户账户已冻结，待从冻结/保证金池清算抵扣',
    created_at: '2026-12-05 14:20:00',
  },
  {
    advance_no: 'AV2611280004', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    currency: 'EUR', advance_type: 1, biz_no: 'AD2611280007',
    principal_amount: '10000.00', fee_amount: '50.00', repaid_amount: '10000.00', remain_amount: '0.00',
    due_at: '2026-12-05 23:59', repaid_at: '2026-12-04 16:22:10', status: 3,
    grant_journal_no: 'LD26112800419', operator: 'fin_lead',
    remark: '黑五欧洲站短期垫资，已提前全额结清',
    created_at: '2026-11-28 11:00:00',
  },
];
