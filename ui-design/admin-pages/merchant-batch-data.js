// 商户配置模板、批量修改任务及批量代付批次共享演示数据
// 对齐 sql/trade_merchant.sql (t_merchant_config_template / t_merchant_batch_task / t_merchant_batch_task_item)
// 与 sql/trade_payout.sql (t_payout_batch)

// 1. 商户配置模板（t_merchant_config_template）
window.TRADEGO_MERCHANT_TEMPLATES = [
  {
    id: 1,
    template_no: 'TPL_LATAM_VIP_01',
    template_name: '拉美巴西 PIX 高频收付标准模板',
    description: '适用于巴西跨境电商/游戏类头部商户，默认开通 BRL 币种 D0 结算、PIX 代收/代付与拉美 VIP 商户组。',
    version: 3,
    used_count: 14,
    status: 1,
    updated_by: 'admin_ops_chen',
    updated_at: '2026-12-09 18:20:11',
    config_payload: {
      merchant_type: '普通商户',
      business_type: 'GAME',
      currencies: ['BRL', 'USD'],
      route_group: '拉美 VIP 大客组',
      payin_enabled: 1,
      payout_enabled: 1,
      withdraw_enabled: 1,
      settlement: {
        BRL: { cycle: 'D0', rolling_rate_pct: 5, rolling_days: 90, rolling_cap: 50000, fixed_reserve: 0 },
        USD: { cycle: 'T+2', rolling_rate_pct: 10, rolling_days: 180, rolling_cap: 50000, fixed_reserve: 5000 },
      },
      payin_products: [
        { method: 'PIX', currency: 'BRL', rate_pct: 2.8, fixed_fee: 0.5 },
      ],
      payout_products: [
        { method: 'PIX', currency: 'BRL', rate_pct: 0.8, fixed_fee: 1.5, deduct_mode: '外扣' },
      ],
    },
  },
  {
    id: 2,
    template_no: 'TPL_EU_CARD_STD',
    template_name: '欧美双币国际卡收单标准模板',
    description: '面向欧美独立站商户，默认启用 EUR/USD Visa & Mastercard 代收，强制 3DS 与 10% 180 天滚动保证金。',
    version: 2,
    used_count: 9,
    status: 1,
    updated_by: 'admin_risk_li',
    updated_at: '2026-12-06 11:05:42',
    config_payload: {
      merchant_type: '普通商户',
      business_type: 'ECOMMERCE',
      currencies: ['EUR', 'USD'],
      route_group: '欧美卡收单标准组',
      payin_enabled: 1,
      payout_enabled: 0,
      withdraw_enabled: 1,
      settlement: {
        EUR: { cycle: 'T+1', rolling_rate_pct: 10, rolling_days: 180, rolling_cap: 80000, fixed_reserve: 3000 },
        USD: { cycle: 'T+2', rolling_rate_pct: 10, rolling_days: 180, rolling_cap: 80000, fixed_reserve: 3000 },
      },
      payin_products: [
        { method: 'CARD_VISA', currency: 'EUR', rate_pct: 3.4, fixed_fee: 0.35 },
        { method: 'CARD_MC', currency: 'EUR', rate_pct: 3.4, fixed_fee: 0.35 },
      ],
      payout_products: [],
    },
  },
  {
    id: 3,
    template_no: 'TPL_NEW_TRIAL_00',
    template_name: '新入驻观察期低限额试用模板（草稿）',
    description: '仅供新商户 KYC/KYB 审核期间测试使用，未绑定正式通道组，尚未被任何商户引用。',
    version: 1,
    used_count: 0,
    status: 2,
    updated_by: 'admin_ops_chen',
    updated_at: '2026-12-10 09:40:00',
    config_payload: {
      merchant_type: '普通商户',
      business_type: 'TEST',
      currencies: ['USD'],
      route_group: '新入驻观察组',
      payin_enabled: 1,
      payout_enabled: 0,
      withdraw_enabled: 0,
      settlement: {
        USD: { cycle: 'T+3', rolling_rate_pct: 15, rolling_days: 180, rolling_cap: 20000, fixed_reserve: 2000 },
      },
      payin_products: [
        { method: 'CARD_VISA', currency: 'USD', rate_pct: 4.2, fixed_fee: 0.5 },
      ],
      payout_products: [],
    },
  },
];

// 2. 商户批量修改任务（t_merchant_batch_task + t_merchant_batch_task_item）
window.TRADEGO_MERCHANT_BATCH_TASKS = [
  {
    id: 501,
    batch_no: 'MBT2612100005',
    biz_type: 1, // 1:代收; 2:代付
    currency: 'BRL',
    change_fields: ['rate', 'payment_method'],
    method_op_type: 1, // 0:不改 1:增加 2:移除 3:替换
    new_config_payload: {
      currency: 'BRL',
      rate_pct: 2.6,
      fixed_fee: 0.4,
      method_op: '增加支付方式',
      methods: ['PIX'],
    },
    total_count: 3,
    success_count: 0,
    failed_count: 0,
    skipped_count: 0,
    status: 1, // 待审批
    reason: 'Q4 拉美大促阶梯降费：对巴西核心商户统一将 BRL PIX 代收费率下调至 2.6% + 0.40 BRL',
    operator: 'ops_chen',
    reviewer: '',
    reviewed_at: '',
    finished_at: '',
    created_at: '2026-12-10 17:12:08',
    items: [
      {
        merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', has_biz: true,
        before_config: '{"currency":"BRL","method":"PIX","rate_pct":2.8,"fixed_fee":0.5}',
        after_config: '{"currency":"BRL","method":"PIX","rate_pct":2.6,"fixed_fee":0.4}',
        status: 1, fail_reason: '', executed_at: '',
      },
      {
        merchant_id: 1098, merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail', has_biz: true,
        before_config: '{"currency":"BRL","method":"PIX","rate_pct":3.0,"fixed_fee":0.5}',
        after_config: '{"currency":"BRL","method":"PIX","rate_pct":2.6,"fixed_fee":0.4}',
        status: 1, fail_reason: '', executed_at: '',
      },
      {
        merchant_id: 1104, merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH', has_biz: false,
        before_config: '{"currency":"EUR","method":"CARD_VISA","note":"未开通BRL币种"}',
        after_config: '',
        status: 1, fail_reason: '', executed_at: '',
      },
    ],
  },
  {
    id: 498,
    batch_no: 'MBT2612090012',
    biz_type: 2, // 2:代付
    currency: 'BRL',
    change_fields: ['rate', 'confirm_threshold'],
    method_op_type: 0,
    new_config_payload: {
      currency: 'BRL',
      rate_pct: 0.75,
      fixed_fee: 1.2,
      confirm_amount_threshold: 25000,
    },
    total_count: 3,
    success_count: 2,
    failed_count: 0,
    skipped_count: 1,
    status: 4, // 部分成功（含跳过）
    reason: '统一下调巴西代付外扣费率并收紧单笔大额二次确认阈值至 25,000 BRL',
    operator: 'ops_lin',
    reviewer: 'risk_lead_wu',
    reviewed_at: '2026-12-09 15:30:02',
    finished_at: '2026-12-09 15:30:05',
    created_at: '2026-12-09 15:18:40',
    items: [
      {
        merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', has_biz: true,
        before_config: '{"currency":"BRL","rate_pct":0.8,"fixed_fee":1.5,"confirm_threshold":50000}',
        after_config: '{"currency":"BRL","rate_pct":0.75,"fixed_fee":1.2,"confirm_threshold":25000}',
        status: 2, fail_reason: '', executed_at: '2026-12-09 15:30:03',
      },
      {
        merchant_id: 1098, merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail', has_biz: true,
        before_config: '{"currency":"BRL","rate_pct":0.9,"fixed_fee":1.5,"confirm_threshold":30000}',
        after_config: '{"currency":"BRL","rate_pct":0.75,"fixed_fee":1.2,"confirm_threshold":25000}',
        status: 2, fail_reason: '', executed_at: '2026-12-09 15:30:04',
      },
      {
        merchant_id: 1104, merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH', has_biz: false,
        before_config: '{"payout_enabled":0}',
        after_config: '',
        status: 4, fail_reason: '商户未开通 BRL 代付业务，系统按规则自动跳过', executed_at: '2026-12-09 15:30:05',
      },
    ],
  },
  {
    id: 492,
    batch_no: 'MBT2612080003',
    biz_type: 1,
    currency: 'EUR',
    change_fields: ['settle_cycle', 'reserve_rule'],
    method_op_type: 0,
    new_config_payload: {
      currency: 'EUR',
      settle_cycle: 'T+1',
      rolling_rate_pct: 8,
      rolling_days: 120,
    },
    total_count: 2,
    success_count: 2,
    failed_count: 0,
    skipped_count: 0,
    status: 3, // 全部成功
    reason: '欧洲优质商户拒付率连续 3 月低于 0.35%，调优 EUR 滚动保证金比例至 8% / 120 天',
    operator: 'ops_chen',
    reviewer: 'fin_lead_zhou',
    reviewed_at: '2026-12-08 10:12:18',
    finished_at: '2026-12-08 10:12:20',
    created_at: '2026-12-08 09:50:11',
    items: [
      {
        merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', has_biz: true,
        before_config: '{"currency":"EUR","settle_cycle":"T+1","rolling_rate_pct":10,"rolling_days":180}',
        after_config: '{"currency":"EUR","settle_cycle":"T+1","rolling_rate_pct":8,"rolling_days":120}',
        status: 2, fail_reason: '', executed_at: '2026-12-08 10:12:19',
      },
      {
        merchant_id: 1104, merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH', has_biz: true,
        before_config: '{"currency":"EUR","settle_cycle":"T+2","rolling_rate_pct":10,"rolling_days":180}',
        after_config: '{"currency":"EUR","settle_cycle":"T+1","rolling_rate_pct":8,"rolling_days":120}',
        status: 2, fail_reason: '', executed_at: '2026-12-08 10:12:20',
      },
    ],
  },
];

// 3. 批量代付批次（t_payout_batch）
window.TRADEGO_PAYOUT_BATCHES = [
  {
    id: 301,
    batch_no: 'PB2612100009',
    merchant_id: 1090,
    merchant_no: 'M1090',
    merchant_name: '1090_rapidcama',
    currency: 'BRL',
    method_code: 'PIX',
    total_count: 5,
    total_amount: 82500.00,
    success_count: 0,
    success_amount: 0.00,
    failed_count: 0,
    processing_count: 0,
    status: 2, // 2:待确认（触发大额复核）
    file_key: 'payout-batch/M1090/20261210/br_suppliers_dec10.xlsx',
    operator: 'm1090_fin_maria',
    remark: '含 2 笔超 25,000 BRL 大额打款，已冻结总额 83,167.50 BRL，等待运营二次复核放行',
    created_at: '2026-12-10 17:05:22',
    updated_at: '2026-12-10 17:05:26',
    items: [
      { order_no: 'PO261210005101', merchant_order_no: 'SUP_BR_901', payee_name: 'Carlos Eduardo Silva', payee_account: '382.***.***-90 (PIX CPF)', apply_amount: 31000.00, fee: 249.50, status: 1, fail_reason: '超单笔二次确认阈值 25,000 BRL' },
      { order_no: 'PO261210005102', merchant_order_no: 'SUP_BR_902', payee_name: 'TechLatam Servicos LTDA', payee_account: '41.298.***/0001-12 (CNPJ)', apply_amount: 28000.00, fee: 225.50, status: 1, fail_reason: '超单笔二次确认阈值 25,000 BRL' },
      { order_no: 'PO261210005103', merchant_order_no: 'SUP_BR_903', payee_name: 'Ana Paula Oliveira', payee_account: 'ana.o***@mail.br', apply_amount: 10500.00, fee: 85.50, status: 1, fail_reason: '随批次等待确认' },
      { order_no: 'PO261210005104', merchant_order_no: 'SUP_BR_904', payee_name: 'Rafael Mendes', payee_account: '+5511988***210', apply_amount: 7500.00, fee: 61.50, status: 1, fail_reason: '随批次等待确认' },
      { order_no: 'PO261210005105', merchant_order_no: 'SUP_BR_905', payee_name: 'Juliana Costa', payee_account: '201.***.***-45 (PIX CPF)', apply_amount: 5500.00, fee: 45.50, status: 1, fail_reason: '随批次等待确认' },
    ],
  },
  {
    id: 298,
    batch_no: 'PB2612100004',
    merchant_id: 1098,
    merchant_no: 'M1098',
    merchant_name: 'NovaPay Latam Retail',
    currency: 'MXN',
    method_code: 'SPEI',
    total_count: 4,
    total_amount: 146000.00,
    success_count: 2,
    success_amount: 78000.00,
    failed_count: 0,
    processing_count: 2,
    status: 3, // 3:处理中
    file_key: 'payout-batch/M1098/20261210/mx_payroll_batch4.csv',
    operator: 'm1098_ops_diego',
    remark: '已下发至 HAIPAY_MX SPEI 队列，2 笔已完成，2 笔上游处理中',
    created_at: '2026-12-10 15:28:10',
    updated_at: '2026-12-10 16:40:09',
    items: [
      { order_no: 'PO261210004711', merchant_order_no: 'MX_PAY_01', payee_name: 'Luis Alberto Perez', payee_account: '012180015***892104 (CLABE)', apply_amount: 42000.00, fee: 336.00, status: 4, fail_reason: '' },
      { order_no: 'PO261210004712', merchant_order_no: 'MX_PAY_02', payee_name: 'Sofia Morales Cruz', payee_account: '014180002***441092 (CLABE)', apply_amount: 36000.00, fee: 288.00, status: 4, fail_reason: '' },
      { order_no: 'PO261210004713', merchant_order_no: 'MX_PAY_03', payee_name: 'Jorge Ramirez', payee_account: '072180009***338122 (CLABE)', apply_amount: 38000.00, fee: 304.00, status: 3, fail_reason: '上游 SPEI 清算处理中' },
      { order_no: 'PO261210004714', merchant_order_no: 'MX_PAY_04', payee_name: 'Elena Vargas', payee_account: '002180011***774501 (CLABE)', apply_amount: 30000.00, fee: 240.00, status: 3, fail_reason: '上游 SPEI 清算处理中' },
    ],
  },
  {
    id: 291,
    batch_no: 'PB2612090018',
    merchant_id: 1090,
    merchant_no: 'M1090',
    merchant_name: '1090_rapidcama',
    currency: 'BRL',
    method_code: 'PIX',
    total_count: 4,
    total_amount: 45000.00,
    success_count: 3,
    success_amount: 36500.00,
    failed_count: 1,
    processing_count: 0,
    status: 4, // 4:已完成
    file_key: 'payout-batch/M1090/20261209/br_affiliates_09.xlsx',
    operator: 'm1090_fin_maria',
    remark: '批次已终态收口：3 笔成功出款，1 笔因 DICT 查无 PIX Key 自动解冻退回可用余额',
    created_at: '2026-12-09 20:40:15',
    updated_at: '2026-12-09 21:14:06',
    items: [
      { order_no: 'PO261209004648', merchant_order_no: 'AFF_9901', payee_name: 'Pedro Henrique', payee_account: '119.***.***-01 (PIX CPF)', apply_amount: 14000.00, fee: 113.50, status: 4, fail_reason: '' },
      { order_no: 'PO261209004649', merchant_order_no: 'AFF_9902', payee_name: 'Camila Ferreira', payee_account: 'camila***@pix.br', apply_amount: 12500.00, fee: 101.50, status: 4, fail_reason: '' },
      { order_no: 'PO261209004650', merchant_order_no: 'AFF_9903', payee_name: 'Bruno Santos', payee_account: '+5521977***409', apply_amount: 10000.00, fee: 81.50, status: 4, fail_reason: '' },
      { order_no: 'PO261209004651', merchant_order_no: 'AFF_9904', payee_name: 'Thiago Alves', payee_account: '998.***.***-00 (PIX CPF)', apply_amount: 8500.00, fee: 69.50, status: 6, fail_reason: 'DICT_KEY_NOT_FOUND · 明确终态失败，已自动退回商户余额' },
    ],
  },
];

// 公共持久化与格式化工具
window.tradegoMerchantBatchStore = {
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
