// 代付订单、二次确认审单、部分成功退回、拉单失败、提现单及六池复式总账共享演示数据
// 完全对齐 sql/trade_payout.sql 与 sql/trade_ledger.sql 表结构与状态机定义

window.TRADEGO_PAYOUT_STATUS = {
  1: { label: '待二次确认', cls: 'badge-warn' },
  2: { label: '待出款排队', cls: 'badge-indigo' },
  3: { label: '出款中', cls: 'badge-indigo' },
  4: { label: '全额成功', cls: 'badge-ok' },
  5: { label: '部分成功', cls: 'badge-warn' },
  6: { label: '全额失败', cls: 'badge-err' },
  7: { label: '已拒绝 / 取消', cls: 'badge-slate' },
  8: { label: '待收款人领取', cls: 'badge-indigo' },
};

window.TRADEGO_PAYOUT_NOTIFY_STATUS = {
  0: { label: '未通知', cls: 'badge-slate' },
  1: { label: '通知中', cls: 'badge-warn' },
  2: { label: '通知成功', cls: 'badge-ok' },
  3: { label: '通知失败', cls: 'badge-err' },
};

window.TRADEGO_CONFIRM_REASON = {
  1: { label: '单笔金额超阈值', cls: 'badge-warn' },
  2: { label: '短时订单量突发 (Burst)', cls: 'badge-err' },
  3: { label: '风控人工复核', cls: 'badge-indigo' },
};

window.TRADEGO_CONFIRM_STATUS = {
  1: { label: '待确认', cls: 'badge-warn' },
  2: { label: '已通过', cls: 'badge-ok' },
  3: { label: '已拒绝', cls: 'badge-err' },
  4: { label: '超时自动取消', cls: 'badge-slate' },
};

window.TRADEGO_CONFIRM_CHANNEL = {
  0: '未确认',
  1: '运营后台',
  2: 'Telegram 群审批',
  3: 'Lark 群审批',
};

window.TRADEGO_PARTIAL_STATUS = {
  0: { label: '无', cls: 'badge-slate' },
  1: { label: '待处理', cls: 'badge-warn' },
  2: { label: '处理中', cls: 'badge-indigo' },
  3: { label: '已退款入账', cls: 'badge-ok' },
  4: { label: '退款失败', cls: 'badge-err' },
};

window.TRADEGO_UPSTREAM_REFUND_STATUS = {
  0: { label: '未核实', cls: 'badge-slate' },
  1: { label: '等待上游退回', cls: 'badge-warn' },
  2: { label: '上游已确认退回', cls: 'badge-ok' },
  3: { label: '上游异常', cls: 'badge-err' },
};

window.TRADEGO_PAYOUT_FAIL_STAGES = {
  1: '1:请求接收',
  2: '2:参数校验',
  3: '3:商户权限/配置',
  4: '4:余额/冻结校验',
  5: '5:风控/黑名单拦截',
  6: '6:渠道路由',
  7: '7:上游请求',
  8: '8:上游响应解析',
  9: '9:平台落库',
};

window.TRADEGO_WITHDRAW_STATUS = {
  1: { label: '待风控/运营初审', cls: 'badge-warn' },
  2: { label: '已审待财务打款', cls: 'badge-indigo' },
  3: { label: '已完成打款', cls: 'badge-ok' },
  4: { label: '已拒绝并解冻', cls: 'badge-err' },
  5: { label: '已取消', cls: 'badge-slate' },
};

window.TRADEGO_WITHDRAW_SOURCE = {
  1: { label: '商户后台', cls: 'badge-indigo' },
  2: { label: '运营后台', cls: 'badge-slate' },
  3: { label: 'API 网关', cls: 'badge-ok' },
  4: { label: 'Telegram / Lark 群', cls: 'badge-warn' },
};

window.TRADEGO_LEDGER_POOL = {
  1: { key: 'available', name: '可用余额', cls: 'badge-ok' },
  2: { key: 'pending', name: '待结算在途', cls: 'badge-indigo' },
  3: { key: 'frozen', name: '业务冻结', cls: 'badge-err' },
  4: { key: 'rolling', name: '滚动保证金', cls: 'badge-warn' },
  5: { key: 'fixed', name: '定额保证金', cls: 'badge-slate' },
  6: { key: 'advance', name: '已预支金额', cls: 'badge-warn' },
};

window.TRADEGO_OWNER_TYPE = {
  1: { label: '商户', cls: 'badge-indigo' },
  2: { label: '代理', cls: 'badge-ok' },
  3: { label: '平台', cls: 'badge-slate' },
};

window.TRADEGO_BIZ_TYPE_LABEL = {
  PAYIN_SETTLE: '代收入账结算',
  PAYOUT_FREEZE: '代付下单冻结',
  PAYOUT_CONFIRM: '代付成功扣减',
  PAYOUT_UNFREEZE: '代付失败解冻',
  PAYOUT_PARTIAL_REFUND: '代付部分退回',
  WITHDRAW_FREEZE: '提现申请冻结',
  WITHDRAW_CONFIRM: '提现打款扣减',
  WITHDRAW_UNFREEZE: '提现拒绝解冻',
  ROLLING_HOLD: '滚动保证金计提',
  ROLLING_RELEASE: '滚动保证金释放',
  FIXED_HOLD: '定额保证金转入',
  FIXED_RELEASE: '定额保证金释放',
  ADVANCE_GRANT: '人工预支发放',
  ADVANCE_REPAY: '结算自动回冲预支',
  FX_EXCHANGE: '多币种换汇',
  DEPOSIT_CREDIT: '商户内充入账',
  REFUND: '代收退款扣回',
  CHARGEBACK: '正式拒付扣减',
  CHARGEBACK_WIN: '拒付胜诉冲正返还',
  COMMISSION: '代理返佣结算',
  ADJUST: '运营人工调账',
};

// 1. 代付主订单（t_payout_order + t_payout_order_log）
window.TRADEGO_PAYOUT_ORDERS = [
  {
    order_no: 'PO261210004812', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', app_id: 'APP_1090_PROD_01',
    merchant_order_no: 'RC_PO_BR_99012', batch_no: '', channel_order_no: 'PP_PO_77218904', order_from: 1,
    method_code: 'PIX', country_code: 'BR', currency: 'BRL', deduct_mode: 1,
    apply_amount: '18500.00', success_amount: '18500.00', failed_amount: '0.00', refunded_amount: '0.00', pending_refund_amount: '0.00',
    merchant_fee: '189.00', fee_rule_snapshot: '1.0% + 4.00 BRL (外扣)', actual_deduct_amount: '18689.00', payee_receive_amount: '18500.00',
    channel_cost_fee: '112.50', agent_commission: '0.00', channel_rebate: '18.50', platform_profit: '95.00',
    payee_type: 'PIX', bank_code: 'NU_PAGAMENTOS', bank_name: 'Nu Pagamentos S.A.', swift_bic: '', routing_no: '260',
    payee_account: 'cpf:382.***.***-90', payee_name: 'Mariana Souza', payee_phone: '+55 11 98211-4420', payee_email: 'mariana.s@gmail.com',
    cert_type: 1, cert_no: '382.***.***-90', is_unclaimed: 0, draw_url: '',
    channel_code: 'PAYPLUS_BR', account_code: 'MID_PP_BR_01', freeze_no: 'FZ2612100041', ledger_journal_no: 'LD26121000841',
    notify_url: 'https://api.rapidcama.com/webhooks/payout', client_ip: '54.233.112.84',
    status: 4, partial_refund_mode: 0, partial_refund_status: 0, notify_status: 2,
    std_error_code: '', raw_error_code: '', fail_reason: '',
    receipt_file_key: 'receipts/20261210/PO261210004812_PIX_E2E.png',
    remark: '供应商货款实时 PIX 结汇出款', completed_at: '2026-12-10 16:48:19', created_at: '2026-12-10 16:47:05',
    logs: [
      { time: '2026-12-10 16:47:05', event: '下单创建', from: '-', to: '待出款排队', actor: '商户API', trace: 'tr_po_4812_1', remark: '外扣冻结 18,689.00 BRL (冻结单 FZ2612100041)' },
      { time: '2026-12-10 16:47:06', event: '提交上游出款', from: '待出款排队', to: '出款中', actor: '系统', trace: 'tr_po_4812_2', remark: '路由命中 PAYPLUS_BR / MID_PP_BR_01，上游单号 PP_PO_77218904' },
      { time: '2026-12-10 16:48:19', event: '上游异步回调', from: '出款中', to: '全额成功', actor: '上游回调', trace: 'tr_po_4812_3', remark: 'PIX E2E 回单已落库，正式扣减冻结池生成凭证 LD26121000841' },
      { time: '2026-12-10 16:48:20', event: '商户回调回写', from: '全额成功', to: '全额成功', actor: '系统', trace: 'tr_po_4812_4', remark: 'POST webhook 返回 HTTP 200 OK' },
    ],
  },
  {
    order_no: 'PO261210004809', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', app_id: 'APP_1090_PROD_01',
    merchant_order_no: 'RC_PO_USD_45000', batch_no: '', channel_order_no: '', order_from: 2,
    method_code: 'BANK_TRANSFER', country_code: 'US', currency: 'USD', deduct_mode: 1,
    apply_amount: '45000.00', success_amount: '0.00', failed_amount: '0.00', refunded_amount: '0.00', pending_refund_amount: '0.00',
    merchant_fee: '245.00', fee_rule_snapshot: '0.5% + 20.00 USD (外扣)', actual_deduct_amount: '45245.00', payee_receive_amount: '45000.00',
    channel_cost_fee: '135.00', agent_commission: '0.00', channel_rebate: '0.00', platform_profit: '110.00',
    payee_type: 'BANK', bank_code: 'CHASUS33', bank_name: 'JPMorgan Chase Bank, N.A.', swift_bic: 'CHASUS33XXX', routing_no: '021000021',
    payee_account: '882019448102', payee_name: 'CloudScale Logistics LLC', payee_phone: '+1 415-820-9912', payee_email: 'ap@cloudscale.io',
    cert_type: 0, cert_no: '', is_unclaimed: 0, draw_url: '',
    channel_code: 'AIRWALLEX_US', account_code: 'MID_AWX_US_01', freeze_no: 'FZ2612100072', ledger_journal_no: '',
    notify_url: 'https://api.rapidcama.com/webhooks/payout', client_ip: '34.201.90.15',
    status: 1, partial_refund_mode: 0, partial_refund_status: 0, notify_status: 0,
    std_error_code: '', raw_error_code: '', fail_reason: '',
    receipt_file_key: '',
    remark: '单笔超 20,000 USD 阈值，已冻结资金并挂起等待二次确认', completed_at: '', created_at: '2026-12-10 16:32:18',
    logs: [
      { time: '2026-12-10 16:32:18', event: '下单创建', from: '-', to: '待二次确认', actor: '商户后台', trace: 'tr_po_4809_1', remark: '命中单笔大额二次确认阈值 (>20,000 USD)，冻结 45,245.00 USD (FZ2612100072)，已推送 Telegram 审单群' },
    ],
  },
  {
    order_no: 'PO261210004806', merchant_id: 1098, merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail', app_id: 'APP_1098_MX_01',
    merchant_order_no: 'NP_SPEI_BURST_09', batch_no: 'PB2612100012', channel_order_no: '', order_from: 3,
    method_code: 'SPEI', country_code: 'MX', currency: 'MXN', deduct_mode: 2,
    apply_amount: '128000.00', success_amount: '0.00', failed_amount: '0.00', refunded_amount: '0.00', pending_refund_amount: '0.00',
    merchant_fee: '1040.00', fee_rule_snapshot: '0.8% + 16.00 MXN (内扣)', actual_deduct_amount: '128000.00', payee_receive_amount: '126960.00',
    channel_cost_fee: '640.00', agent_commission: '128.00', channel_rebate: '0.00', platform_profit: '272.00',
    payee_type: 'BANK', bank_code: 'BBVA_MX', bank_name: 'BBVA México', swift_bic: 'BCMRMXMM', routing_no: '012',
    payee_account: '012180015488291034', payee_name: 'Distribuidora Azteca SA', payee_phone: '+52 55 4120 8832', payee_email: 'tesoreria@azteca.mx',
    cert_type: 3, cert_no: 'DAZ980112HM8', is_unclaimed: 0, draw_url: '',
    channel_code: 'HAIPAY_MX', account_code: 'MID_HP_MX_01', freeze_no: 'FZ2612100069', ledger_journal_no: '',
    notify_url: 'https://pay.novapay.mx/cb/payout', client_ip: '189.203.88.14',
    status: 1, partial_refund_mode: 0, partial_refund_status: 0, notify_status: 0,
    std_error_code: '', raw_error_code: '', fail_reason: '',
    receipt_file_key: '',
    remark: '5 秒内并发提交 12 笔批量代付，触发 Burst 突发挂起待人工核验', completed_at: '', created_at: '2026-12-10 16:18:40',
    logs: [
      { time: '2026-12-10 16:18:40', event: '下单创建', from: '-', to: '待二次确认', actor: '商户后台批量', trace: 'tr_po_4806_1', remark: '触发短时突发阈值 (12笔/5s > 10笔)，内扣冻结 128,000.00 MXN，收款人实收 126,960.00 MXN' },
    ],
  },
  {
    order_no: 'PO261210004798', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', app_id: 'APP_1090_PROD_01',
    merchant_order_no: 'RC_PO_BR_98871', batch_no: '', channel_order_no: 'PP_PO_77211092', order_from: 1,
    method_code: 'BANK_TRANSFER', country_code: 'BR', currency: 'BRL', deduct_mode: 1,
    apply_amount: '50000.00', success_amount: '35000.00', failed_amount: '15000.00', refunded_amount: '0.00', pending_refund_amount: '15000.00',
    merchant_fee: '355.00', fee_rule_snapshot: '1.0% + 5.00 BRL (按成功额)', actual_deduct_amount: '50355.00', payee_receive_amount: '35000.00',
    channel_cost_fee: '210.00', agent_commission: '0.00', channel_rebate: '35.00', platform_profit: '180.00',
    payee_type: 'BANK', bank_code: 'ITAU_BR', bank_name: 'Itaú Unibanco S.A.', swift_bic: 'ITAUBRSP', routing_no: '341',
    payee_account: 'Ag 0912 / CC 44821-7', payee_name: 'Brasil Imports Ltda', payee_phone: '+55 11 97412-0019', payee_email: 'fin@brasilimports.com.br',
    cert_type: 3, cert_no: '14.882.910/0001-42', is_unclaimed: 0, draw_url: '',
    channel_code: 'PAYPLUS_BR', account_code: 'MID_PP_BR_01', freeze_no: 'FZ2612100055', ledger_journal_no: 'LD26121000790',
    notify_url: 'https://api.rapidcama.com/webhooks/payout', client_ip: '54.233.112.84',
    status: 5, partial_refund_mode: 2, partial_refund_status: 1, notify_status: 2,
    std_error_code: 'PARTIAL_SETTLED', raw_error_code: 'BANK_DAILY_CAP', fail_reason: '收款行单日入账限额触顶，拆单出款成功 35,000 BRL，余 15,000 BRL 待人工核实上游退回后退还商户',
    receipt_file_key: 'receipts/20261210/PO261210004798_PARTIAL.pdf',
    remark: '已生成部分成功退回任务 PR2612100004', completed_at: '2026-12-10 15:42:11', created_at: '2026-12-10 15:10:02',
    logs: [
      { time: '2026-12-10 15:10:02', event: '下单创建', from: '-', to: '出款中', actor: '商户API', trace: 'tr_po_4798_1', remark: '冻结 50,355.00 BRL 并提交 PAYPLUS_BR' },
      { time: '2026-12-10 15:42:11', event: '上游异步回调', from: '出款中', to: '部分成功', actor: '上游回调', trace: 'tr_po_4798_2', remark: '上游确认成功 35,000.00 BRL，未成功 15,000.00 BRL；该渠道不支持自动退回，已创建人工退回单 PR2612100004' },
    ],
  },
  {
    order_no: 'PO261210004790', merchant_id: 1104, merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH', app_id: 'APP_1104_EU_01',
    merchant_order_no: 'EC_SEPA_20261210_11', batch_no: '', channel_order_no: 'SEPA_OUT_339104', order_from: 1,
    method_code: 'SEPA', country_code: 'DE', currency: 'EUR', deduct_mode: 2,
    apply_amount: '8200.00', success_amount: '0.00', failed_amount: '0.00', refunded_amount: '0.00', pending_refund_amount: '0.00',
    merchant_fee: '46.00', fee_rule_snapshot: '0.5% + 5.00 EUR (内扣)', actual_deduct_amount: '8200.00', payee_receive_amount: '8154.00',
    channel_cost_fee: '22.00', agent_commission: '0.00', channel_rebate: '0.00', platform_profit: '24.00',
    payee_type: 'IBAN', bank_code: 'DEUTDEFF', bank_name: 'Deutsche Bank AG', swift_bic: 'DEUTDEFFXXX', routing_no: '',
    payee_account: 'DE89 3704 0044 0532 0130 00', payee_name: 'Rheinland Supply GmbH', payee_phone: '+49 30 901820', payee_email: 'finance@rheinland.de',
    cert_type: 0, cert_no: '', is_unclaimed: 0, draw_url: '',
    channel_code: 'STRIPE_EU', account_code: 'MID_EU_CARD_03', freeze_no: 'FZ2612100048', ledger_journal_no: '',
    notify_url: 'https://erp.eurocraft.de/hooks/payout', client_ip: '18.194.22.51',
    status: 3, partial_refund_mode: 0, partial_refund_status: 0, notify_status: 0,
    std_error_code: '', raw_error_code: '', fail_reason: '',
    receipt_file_key: '',
    remark: 'SEPA Instant 清算通道处理中，支持手动查单同步或向上游发起撤单', completed_at: '', created_at: '2026-12-10 14:55:20',
    logs: [
      { time: '2026-12-10 14:55:20', event: '下单创建', from: '-', to: '待出款排队', actor: '商户API', trace: 'tr_po_4790_1', remark: '内扣冻结 8,200.00 EUR，收款人实收 8,154.00 EUR' },
      { time: '2026-12-10 14:55:22', event: '提交上游出款', from: '待出款排队', to: '出款中', actor: '系统', trace: 'tr_po_4790_2', remark: '已送往 STRIPE_EU，上游单号 SEPA_OUT_339104' },
    ],
  },
  {
    order_no: 'PO261210004782', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', app_id: 'APP_1090_SANDBOX',
    merchant_order_no: 'SBX_PO_TEST_08', batch_no: '', channel_order_no: 'SANDBOX_PO_88201', order_from: 5,
    method_code: 'BANK_TRANSFER', country_code: 'US', currency: 'USD', deduct_mode: 1,
    apply_amount: '1000.00', success_amount: '0.00', failed_amount: '0.00', refunded_amount: '0.00', pending_refund_amount: '0.00',
    merchant_fee: '10.00', fee_rule_snapshot: 'Sandbox 1.0% (外扣)', actual_deduct_amount: '1010.00', payee_receive_amount: '1000.00',
    channel_cost_fee: '0.00', agent_commission: '0.00', channel_rebate: '0.00', platform_profit: '10.00',
    payee_type: 'BANK', bank_code: 'SANDBOX_BANK', bank_name: 'Sandbox Test Bank', swift_bic: 'SBXUS33', routing_no: '000000001',
    payee_account: 'SBX-ACCT-990011', payee_name: 'Sandbox Payee', payee_phone: '+1 555-0101', payee_email: 'sandbox@rapidcama.com',
    cert_type: 0, cert_no: '', is_unclaimed: 0, draw_url: '',
    channel_code: 'SANDBOX', account_code: 'MID_SANDBOX_01', freeze_no: 'FZ2612100043', ledger_journal_no: '',
    notify_url: 'https://sandbox.rapidcama.com/webhooks/payout', client_ip: '127.0.0.1',
    status: 3, partial_refund_mode: 0, partial_refund_status: 0, notify_status: 0,
    std_error_code: '', raw_error_code: '', fail_reason: '',
    receipt_file_key: '',
    remark: '沙盒测试代付单，可在详情抽屉一键模拟「全额成功 / 部分成功 / 全额失败」回调', completed_at: '', created_at: '2026-12-10 14:22:09',
    logs: [
      { time: '2026-12-10 14:22:09', event: '下单创建', from: '-', to: '出款中', actor: '测试网关', trace: 'tr_po_4782_1', remark: '沙盒代付已进入等待人工模拟回调状态' },
    ],
  },
  {
    order_no: 'PO261210004775', merchant_id: 1098, merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail', app_id: 'APP_1098_MX_01',
    merchant_order_no: 'NP_CLAIM_LINK_04', batch_no: '', channel_order_no: '', order_from: 1,
    method_code: 'WALLET', country_code: 'US', currency: 'USD', deduct_mode: 2,
    apply_amount: '650.00', success_amount: '0.00', failed_amount: '0.00', refunded_amount: '0.00', pending_refund_amount: '0.00',
    merchant_fee: '6.50', fee_rule_snapshot: '1.0% (内扣)', actual_deduct_amount: '650.00', payee_receive_amount: '643.50',
    channel_cost_fee: '3.25', agent_commission: '0.65', channel_rebate: '0.00', platform_profit: '2.60',
    payee_type: 'WALLET', bank_code: '', bank_name: '待收款人自助填写', swift_bic: '', routing_no: '',
    payee_account: '待领取', payee_name: 'Carlos Mendez', payee_phone: '+52 55 8812 9011', payee_email: 'carlos.m@gmail.com',
    cert_type: 0, cert_no: '', is_unclaimed: 1, draw_url: 'https://pay.novapay.mx/claim/tk_9a8f2c11b4e7',
    channel_code: 'AIRWALLEX_US', account_code: 'MID_AWX_US_01', freeze_no: 'FZ2612100038', ledger_journal_no: '',
    notify_url: 'https://pay.novapay.mx/cb/payout', client_ip: '189.203.88.14',
    status: 8, partial_refund_mode: 0, partial_refund_status: 0, notify_status: 0,
    std_error_code: '', raw_error_code: '', fail_reason: '',
    receipt_file_key: '',
    remark: '待领取链接代付模式，资金已冻结，等待收款人打开链接绑定收款账户', completed_at: '', created_at: '2026-12-10 13:40:15',
    logs: [
      { time: '2026-12-10 13:40:15', event: '下单创建', from: '-', to: '待收款人领取', actor: '商户API', trace: 'tr_po_4775_1', remark: '生成唯一领取链接并冻结 650.00 USD' },
    ],
  },
  {
    order_no: 'PO261209004651', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', app_id: 'APP_1090_PROD_01',
    merchant_order_no: 'RC_PO_BR_98110', batch_no: '', channel_order_no: 'PP_PO_77190021', order_from: 1,
    method_code: 'PIX', country_code: 'BR', currency: 'BRL', deduct_mode: 1,
    apply_amount: '4200.00', success_amount: '0.00', failed_amount: '4200.00', refunded_amount: '0.00', pending_refund_amount: '0.00',
    merchant_fee: '46.00', fee_rule_snapshot: '1.0% + 4.00 BRL (失败不收费)', actual_deduct_amount: '0.00', payee_receive_amount: '0.00',
    channel_cost_fee: '0.00', agent_commission: '0.00', channel_rebate: '0.00', platform_profit: '0.00',
    payee_type: 'PIX', bank_code: 'BRADESCO', bank_name: 'Banco Bradesco S.A.', swift_bic: '', routing_no: '237',
    payee_account: 'email:invalid_key@uol.com.br', payee_name: 'Pedro Alves', payee_phone: '', payee_email: 'invalid_key@uol.com.br',
    cert_type: 1, cert_no: '119.***.***-04', is_unclaimed: 0, draw_url: '',
    channel_code: 'PAYPLUS_BR', account_code: 'MID_PP_BR_01', freeze_no: 'FZ2612090098', ledger_journal_no: 'LD26120900912',
    notify_url: 'https://api.rapidcama.com/webhooks/payout', client_ip: '54.233.112.84',
    status: 6, partial_refund_mode: 0, partial_refund_status: 0, notify_status: 3,
    std_error_code: 'INVALID_PAYEE_ACCOUNT', raw_error_code: 'DICT_KEY_NOT_FOUND', fail_reason: '巴西央行 DICT 校验 PIX Key 不存在，原冻结额 4,246.00 BRL 已全额解冻退回可用池',
    receipt_file_key: '',
    remark: '商户侧 webhook 502 超时，待补发失败通知', completed_at: '2026-12-09 21:14:03', created_at: '2026-12-09 21:13:18',
    logs: [
      { time: '2026-12-09 21:13:18', event: '下单创建', from: '-', to: '出款中', actor: '商户API', trace: 'tr_po_4651_1', remark: '外扣冻结 4,246.00 BRL 并提交 PAYPLUS_BR' },
      { time: '2026-12-09 21:14:03', event: '上游异步回调', from: '出款中', to: '全额失败', actor: '上游回调', trace: 'tr_po_4651_2', remark: 'DICT_KEY_NOT_FOUND，已解冻退回可用余额 (LD26120900912)' },
      { time: '2026-12-09 21:15:30', event: '商户回调回写', from: '全额失败', to: '全额失败', actor: '系统', trace: 'tr_po_4651_3', remark: '重试 3 次均返回 HTTP 502，进入待补发队列' },
    ],
  },
];

// 2. 代付二次确认记录（t_payout_confirm）
window.TRADEGO_PAYOUT_CONFIRMS = [
  {
    confirm_no: 'CF2612100018', order_no: 'PO261210004809', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    currency: 'USD', amount: '45000.00', confirm_reason: 1,
    allowed_approvers: 'ops_superadmin, @fin_director_tg, risk_lead',
    status: 1, remind_count: 1, last_reminded_at: '2026-12-10 16:42:18', expire_at: '2026-12-10 17:02:18',
    confirm_channel: 0, confirmed_by: '', confirmed_at: '', reject_reason: '',
    created_at: '2026-12-10 16:32:18',
  },
  {
    confirm_no: 'CF2612100017', order_no: 'PO261210004806', merchant_id: 1098, merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail',
    currency: 'MXN', amount: '128000.00', confirm_reason: 2,
    allowed_approvers: 'ops_superadmin, @ops_latam_tg',
    status: 1, remind_count: 2, last_reminded_at: '2026-12-10 16:38:40', expire_at: '2026-12-10 16:48:40',
    confirm_channel: 0, confirmed_by: '', confirmed_at: '', reject_reason: '',
    created_at: '2026-12-10 16:18:40',
  },
  {
    confirm_no: 'CF2612100014', order_no: 'PO261210004812', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    currency: 'BRL', amount: '18500.00', confirm_reason: 3,
    allowed_approvers: 'ops_superadmin, @fin_director_tg',
    status: 2, remind_count: 0, last_reminded_at: '', expire_at: '2026-12-10 17:17:05',
    confirm_channel: 2, confirmed_by: '@fin_director_tg', confirmed_at: '2026-12-10 16:47:06', reject_reason: '',
    created_at: '2026-12-10 16:47:05',
  },
];

// 3. 代付部分成功退回任务（t_payout_partial_refund）
window.TRADEGO_PAYOUT_PARTIAL_REFUNDS = [
  {
    refund_no: 'PR2612100004', order_no: 'PO261210004798', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    merchant_order_no: 'RC_PO_BR_98871', channel_code: 'PAYPLUS_BR', currency: 'BRL',
    apply_amount: '50000.00', success_amount: '35000.00', failed_amount: '15000.00', refund_amount: '15000.00',
    handle_mode: 2, channel_auto_refund_supported: 0, upstream_refund_status: 1,
    upstream_verify_note: '已联系 PayPlus 巴西运营确认 15,000 BRL 退回通道头寸，等待对账回执',
    status: 1, ledger_journal_no: '', operator: '系统自动建单', reviewer: '', completed_at: '',
    created_at: '2026-12-10 15:42:12',
  },
  {
    refund_no: 'PR2612090011', order_no: 'PO261209004510', merchant_id: 1098, merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail',
    merchant_order_no: 'NP_SPEI_88201', channel_code: 'HAIPAY_MX', currency: 'MXN',
    apply_amount: '80000.00', success_amount: '60000.00', failed_amount: '20000.00', refund_amount: '20000.00',
    handle_mode: 1, channel_auto_refund_supported: 1, upstream_refund_status: 2,
    upstream_verify_note: 'HaiPay 渠道支持自动退回，上游单据 HP_RET_99210 已实退 20,000 MXN',
    status: 3, ledger_journal_no: 'LD26120900733', operator: '系统自动执行', reviewer: 'system', completed_at: '2026-12-09 19:20:08',
    created_at: '2026-12-09 19:18:45',
  },
];

// 4. 代付拉单失败记录（t_payout_create_fail）
window.TRADEGO_PAYOUT_CREATE_FAILS = [
  {
    fail_no: 'POF2612100021', merchant_id: 1104, merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH',
    merchant_order_no: 'EC_PO_OVER_01', method_code: 'SEPA', currency: 'EUR', amount: '95000.00',
    channel_code: '', fail_stage: 4, std_error_code: 'INSUFFICIENT_BALANCE', raw_error_code: '',
    fail_reason: '商户 EUR 可用余额 62,310.25 不足覆盖本次代付冻结额 95,480.00 EUR',
    handle_status: 0, handle_remark: '', created_at: '2026-12-10 15:52:14',
  },
  {
    fail_no: 'POF2612100019', merchant_id: 1098, merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail',
    merchant_order_no: 'NP_PO_BLK_03', method_code: 'SPEI', currency: 'MXN', amount: '12000.00',
    channel_code: '', fail_stage: 5, std_error_code: 'RISK_PAYEE_BLACKLIST', raw_error_code: '',
    fail_reason: '收款人 CLABE 012180015999000112 命中平台反洗钱黑名单库，已拦截',
    handle_status: 1, handle_remark: '已通知合规团队复核该商户下游收款人来源', created_at: '2026-12-10 13:20:41',
  },
  {
    fail_no: 'POF2612100014', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    merchant_order_no: 'RC_PO_TIMEOUT_7', method_code: 'PIX', currency: 'BRL', amount: '9800.00',
    channel_code: 'PAYPLUS_BR', fail_stage: 7, std_error_code: 'UPSTREAM_TIMEOUT', raw_error_code: '504_GATEWAY_TIMEOUT',
    fail_reason: '调用 PAYPLUS_BR 代付网关 15s 超时，未落单且原预检已回滚',
    handle_status: 2, handle_remark: '商户已凭新幂等单号重试成功', created_at: '2026-12-10 10:14:09',
  },
];

// 5. 商户提现单（t_ledger_withdraw_order — 独立提现管理页）
window.TRADEGO_WITHDRAW_ORDERS = [
  {
    withdraw_no: 'WD2612100007', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    currency: 'USD', apply_amount: '50000.00', fee_amount: '50.00',
    payout_currency: 'USDT', base_fx_rate: '1.000000', fx_markup_rate: '0.0010', fx_rate: '0.999000', payout_amount: '49900.05',
    wallet_address: 'TY9kP7mX2nQ8vL4rW6sD1cH5jF3bG9aE2K', wallet_network: 'TRC20',
    is_first_test: 0, source_channel: 1, status: 1,
    freeze_no: 'FZ2612100081', journal_no: '', transfer_voucher: '', tx_hash: '', reject_reason: '',
    applicant: 'merchant_cfo (M1090)', reviewer: '', reviewed_at: '', payer: '', completed_at: '',
    remark: '常规周度利润提现至白名单冷钱包', created_at: '2026-12-10 16:35:00',
  },
  {
    withdraw_no: 'WD2612100006', merchant_id: 1109, merchant_no: 'M1109', merchant_name: 'NovaEdge Digital Ltd',
    currency: 'USD', apply_amount: '500.00', fee_amount: '5.00',
    payout_currency: 'USDT', base_fx_rate: '1.000000', fx_markup_rate: '0.0000', fx_rate: '1.000000', payout_amount: '495.00',
    wallet_address: '0x71C7656EC7ab88b098defB751B7401B5f6d8976F', wallet_network: 'ERC20',
    is_first_test: 1, source_channel: 1, status: 1,
    freeze_no: 'FZ2612100079', journal_no: '', transfer_voucher: '', tx_hash: '', reject_reason: '',
    applicant: 'admin@novaedge.io', reviewer: '', reviewed_at: '', payer: '', completed_at: '',
    remark: '首次提现小额链路测试（请核验钱包归属签名后放行）', created_at: '2026-12-10 15:58:22',
  },
  {
    withdraw_no: 'WD2612100005', merchant_id: 1098, merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail',
    currency: 'MXN', apply_amount: '201500.00', fee_amount: '500.00',
    payout_currency: 'USDT', base_fx_rate: '0.049628', fx_markup_rate: '0.0050', fx_rate: '0.049380', payout_amount: '9925.38',
    wallet_address: 'TJ4wR9vM3xK2pL8nQ5cY1bH7gF6dS2aZ8M', wallet_network: 'TRC20',
    is_first_test: 0, source_channel: 4, status: 2,
    freeze_no: 'FZ2612100061', journal_no: '', transfer_voucher: '', tx_hash: '', reject_reason: '',
    applicant: 'tg:@novapay_treasury', reviewer: 'ops_manager', reviewed_at: '2026-12-10 14:40:12', payer: '', completed_at: '',
    remark: '比索结算款折算 USDT 提现，运营已审通过，待财务链上打款回填 TxHash', created_at: '2026-12-10 14:12:05',
  },
  {
    withdraw_no: 'WD2612090024', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama',
    currency: 'BRL', apply_amount: '116400.00', fee_amount: '200.00',
    payout_currency: 'USDT', base_fx_rate: '0.171821', fx_markup_rate: '0.0020', fx_rate: '0.171478', payout_amount: '19925.74',
    wallet_address: 'TY9kP7mX2nQ8vL4rW6sD1cH5jF3bG9aE2K', wallet_network: 'TRC20',
    is_first_test: 0, source_channel: 1, status: 3,
    freeze_no: 'FZ2612090044', journal_no: 'LD26120900941', transfer_voucher: 'tronscan_receipt_1209.png',
    tx_hash: '0x7c12a8e40b91f3d56c2a18f40e9b71c3e4b9081a', reject_reason: '',
    applicant: 'merchant_cfo (M1090)', reviewer: 'ops_manager', reviewed_at: '2026-12-09 18:10:00',
    payer: 'fin_lead', completed_at: '2026-12-09 18:35:40',
    remark: '已完成 TRC20 出金并正式核销冻结池', created_at: '2026-12-09 17:45:10',
  },
  {
    withdraw_no: 'WD2612080015', merchant_id: 1104, merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH',
    currency: 'EUR', apply_amount: '15000.00', fee_amount: '25.00',
    payout_currency: 'EUR', base_fx_rate: '1.000000', fx_markup_rate: '0.0000', fx_rate: '1.000000', payout_amount: '14975.00',
    wallet_address: 'DE44 5001 0517 5407 3249 31 (SWIFT: INGDDEFF)', wallet_network: 'SWIFT',
    is_first_test: 0, source_channel: 1, status: 4,
    freeze_no: 'FZ2612080031', journal_no: 'LD26120800419', transfer_voucher: '', tx_hash: '',
    reject_reason: '收款银行户名与 KYB 备案主体不符，已驳回并全额解冻 15,000.00 EUR',
    applicant: 'fin@eurocraft.de', reviewer: 'risk_lead', reviewed_at: '2026-12-08 16:22:18', payer: '', completed_at: '',
    remark: '银行电汇提现申请', created_at: '2026-12-08 15:50:12',
  },
];

// 6. 复式记账凭证主表（t_ledger_journal）
window.TRADEGO_LEDGER_JOURNALS = [
  {
    journal_no: 'LD26121000841', biz_type: 'PAYOUT_CONFIRM', biz_no: 'PO261210004812', sub_seq: 0,
    merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', currency: 'BRL',
    total_amount: '18689.00', status: 1, reversed_journal_no: '', operator: '系统自动',
    remark: '代付全额成功核销冻结池，计收商户手续费 189.00 BRL、通道成本 112.50 BRL', posted_at: '2026-12-10 16:48:19',
  },
  {
    journal_no: 'LD26121000836', biz_type: 'PAYIN_SETTLE', biz_no: 'PI261210008912', sub_seq: 0,
    merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', currency: 'BRL',
    total_amount: '1250.00', status: 1, reversed_journal_no: '', operator: '系统自动',
    remark: 'PIX D0 代收成功即时入可用池 1,222.00 BRL，计收平台手续费 28.00 BRL', posted_at: '2026-12-10 16:45:12',
  },
  {
    journal_no: 'LD26121000829', biz_type: 'WITHDRAW_FREEZE', biz_no: 'WD2612100007', sub_seq: 0,
    merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', currency: 'USD',
    total_amount: '50000.00', status: 1, reversed_journal_no: '', operator: '商户后台',
    remark: '商户提现申请冻结 50,000.00 USD（可用池 → 业务冻结池）', posted_at: '2026-12-10 16:35:00',
  },
  {
    journal_no: 'LD26121000815', biz_type: 'REFUND', biz_no: 'RF2612100008', sub_seq: 0,
    merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', currency: 'EUR',
    total_amount: '121.50', status: 1, reversed_journal_no: '', operator: 'ops_superadmin',
    remark: '部分退款本金 120.00 EUR + 退款处理费 1.50 EUR 扣减商户可用池', posted_at: '2026-12-10 16:05:00',
  },
  {
    journal_no: 'LD26121000780', biz_type: 'ROLLING_HOLD', biz_no: 'PI261210008905', sub_seq: 0,
    merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', currency: 'EUR',
    total_amount: '48.00', status: 1, reversed_journal_no: '', operator: '系统自动',
    remark: '国际卡收单按 10% 计提 180 天滚动保证金 48.00 EUR', posted_at: '2026-12-10 15:22:08',
  },
  {
    journal_no: 'LD26120900941', biz_type: 'WITHDRAW_CONFIRM', biz_no: 'WD2612090024', sub_seq: 0,
    merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', currency: 'BRL',
    total_amount: '116400.00', status: 1, reversed_journal_no: '', operator: 'fin_lead',
    remark: 'TRC20 提现打款完成核销冻结池 116,400.00 BRL（含提现费 200.00 BRL）', posted_at: '2026-12-09 18:35:40',
  },
  {
    journal_no: 'LD26120900812', biz_type: 'DEPOSIT_CREDIT', biz_no: 'DP2612090018', sub_seq: 0,
    merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', currency: 'USD',
    total_amount: '30000.00', status: 1, reversed_journal_no: '', operator: 'fin_lead',
    remark: '商户电汇备付金内充审核通过入可用池 30,000.00 USD', posted_at: '2026-12-09 16:45:10',
  },
  {
    journal_no: 'LD26120800511', biz_type: 'CHARGEBACK_WIN', biz_no: 'DP2612040002', sub_seq: 1,
    merchant_id: 1104, merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH', currency: 'EUR',
    total_amount: '310.00', status: 1, reversed_journal_no: 'LD26120400209', operator: 'risk_lead',
    remark: '正式拒付抗辩胜诉冲正返还商户本金 310.00 EUR（原凭证 LD26120400209 保留不删）', posted_at: '2026-12-08 14:10:00',
  },
];

// 7. 复式分录明细流水（t_ledger_entry，严格与上方凭证平衡对应）
window.TRADEGO_LEDGER_ENTRIES = [
  // LD26121000841 - PAYOUT_CONFIRM
  { entry_no: 'LE26121004201', journal_no: 'LD26121000841', owner_type: 1, owner_id: 1090, owner_label: 'M1090 · 1090_rapidcama', currency: 'BRL', pool_type: 3, direction: 2, biz_type: 'PAYOUT_CONFIRM', biz_no: 'PO261210004812', amount: '18689.00', balance_before: '33689.00', balance_after: '15000.00', remark: '代付成功核销冻结本金+手续费', created_at: '2026-12-10 16:48:19' },
  { entry_no: 'LE26121004202', journal_no: 'LD26121000841', owner_type: 3, owner_id: 0, owner_label: 'PLATFORM · 通道清算专户', currency: 'BRL', pool_type: 1, direction: 1, biz_type: 'PAYOUT_CONFIRM', biz_no: 'PO261210004812', amount: '18500.00', balance_before: '820400.00', balance_after: '838900.00', remark: 'PAYPLUS_BR 应付通道出款本金', created_at: '2026-12-10 16:48:19' },
  { entry_no: 'LE26121004203', journal_no: 'LD26121000841', owner_type: 3, owner_id: 0, owner_label: 'PLATFORM · 平台手续费收入户', currency: 'BRL', pool_type: 1, direction: 1, biz_type: 'PAYOUT_CONFIRM', biz_no: 'PO261210004812', amount: '189.00', balance_before: '94210.50', balance_after: '94399.50', remark: '代付商户手续费收入', created_at: '2026-12-10 16:48:19' },
  // LD26121000836 - PAYIN_SETTLE
  { entry_no: 'LE26121004188', journal_no: 'LD26121000836', owner_type: 3, owner_id: 0, owner_label: 'PLATFORM · 通道待清算应收户', currency: 'BRL', pool_type: 1, direction: 2, biz_type: 'PAYIN_SETTLE', biz_no: 'PI261210008912', amount: '1250.00', balance_before: '512000.00', balance_after: '510750.00', remark: 'PAYPLUS_BR PIX 收款应收结算', created_at: '2026-12-10 16:45:12' },
  { entry_no: 'LE26121004189', journal_no: 'LD26121000836', owner_type: 1, owner_id: 1090, owner_label: 'M1090 · 1090_rapidcama', currency: 'BRL', pool_type: 1, direction: 1, biz_type: 'PAYIN_SETTLE', biz_no: 'PI261210008912', amount: '1222.00', balance_before: '425668.50', balance_after: '426890.50', remark: 'D0 代收净额实时入可用余额', created_at: '2026-12-10 16:45:12' },
  { entry_no: 'LE26121004190', journal_no: 'LD26121000836', owner_type: 3, owner_id: 0, owner_label: 'PLATFORM · 平台手续费收入户', currency: 'BRL', pool_type: 1, direction: 1, biz_type: 'PAYIN_SETTLE', biz_no: 'PI261210008912', amount: '28.00', balance_before: '94182.50', balance_after: '94210.50', remark: '代收商户手续费收入', created_at: '2026-12-10 16:45:12' },
  // LD26121000829 - WITHDRAW_FREEZE
  { entry_no: 'LE26121004170', journal_no: 'LD26121000829', owner_type: 1, owner_id: 1090, owner_label: 'M1090 · 1090_rapidcama', currency: 'USD', pool_type: 1, direction: 2, biz_type: 'WITHDRAW_FREEZE', biz_no: 'WD2612100007', amount: '50000.00', balance_before: '234250.80', balance_after: '184250.80', remark: '提现申请扣减可用余额', created_at: '2026-12-10 16:35:00' },
  { entry_no: 'LE26121004171', journal_no: 'LD26121000829', owner_type: 1, owner_id: 1090, owner_label: 'M1090 · 1090_rapidcama', currency: 'USD', pool_type: 3, direction: 1, biz_type: 'WITHDRAW_FREEZE', biz_no: 'WD2612100007', amount: '50000.00', balance_before: '3200.00', balance_after: '53200.00', remark: '提现申请转入业务冻结池', created_at: '2026-12-10 16:35:00' },
  // LD26121000815 - REFUND
  { entry_no: 'LE26121004152', journal_no: 'LD26121000815', owner_type: 1, owner_id: 1090, owner_label: 'M1090 · 1090_rapidcama', currency: 'EUR', pool_type: 1, direction: 2, biz_type: 'REFUND', biz_no: 'RF2612100008', amount: '121.50', balance_before: '62431.75', balance_after: '62310.25', remark: '部分退款本金 120 + 处理费 1.50 EUR', created_at: '2026-12-10 16:05:00' },
  { entry_no: 'LE26121004153', journal_no: 'LD26121000815', owner_type: 3, owner_id: 0, owner_label: 'PLATFORM · 通道退款清算户', currency: 'EUR', pool_type: 1, direction: 1, biz_type: 'REFUND', biz_no: 'RF2612100008', amount: '120.00', balance_before: '14000.00', balance_after: '14120.00', remark: '应付 STRIPE_EU 持卡人退款本金', created_at: '2026-12-10 16:05:00' },
  { entry_no: 'LE26121004154', journal_no: 'LD26121000815', owner_type: 3, owner_id: 0, owner_label: 'PLATFORM · 平台手续费收入户', currency: 'EUR', pool_type: 1, direction: 1, biz_type: 'REFUND', biz_no: 'RF2612100008', amount: '1.50', balance_before: '18420.00', balance_after: '18421.50', remark: '退款单笔处理费收入', created_at: '2026-12-10 16:05:00' },
  // LD26121000780 - ROLLING_HOLD
  { entry_no: 'LE26121004120', journal_no: 'LD26121000780', owner_type: 1, owner_id: 1090, owner_label: 'M1090 · 1090_rapidcama', currency: 'EUR', pool_type: 2, direction: 2, biz_type: 'ROLLING_HOLD', biz_no: 'PI261210008905', amount: '48.00', balance_before: '4198.00', balance_after: '4150.00', remark: '从待结算池计提 10% 滚动保证金', created_at: '2026-12-10 15:22:08' },
  { entry_no: 'LE26121004121', journal_no: 'LD26121000780', owner_type: 1, owner_id: 1090, owner_label: 'M1090 · 1090_rapidcama', currency: 'EUR', pool_type: 4, direction: 1, biz_type: 'ROLLING_HOLD', biz_no: 'PI261210008905', amount: '48.00', balance_before: '2952.00', balance_after: '3000.00', remark: '入 180 天滚动保证金池', created_at: '2026-12-10 15:22:08' },
  // LD26120900941 - WITHDRAW_CONFIRM
  { entry_no: 'LE26120909812', journal_no: 'LD26120900941', owner_type: 1, owner_id: 1090, owner_label: 'M1090 · 1090_rapidcama', currency: 'BRL', pool_type: 3, direction: 2, biz_type: 'WITHDRAW_CONFIRM', biz_no: 'WD2612090024', amount: '116400.00', balance_before: '150089.00', balance_after: '33689.00', remark: 'TRC20 提现打款核销冻结池', created_at: '2026-12-09 18:35:40' },
  { entry_no: 'LE26120909813', journal_no: 'LD26120900941', owner_type: 3, owner_id: 0, owner_label: 'PLATFORM · 平台出金备付金户', currency: 'BRL', pool_type: 1, direction: 1, biz_type: 'WITHDRAW_CONFIRM', biz_no: 'WD2612090024', amount: '116200.00', balance_before: '1240000.00', balance_after: '1356200.00', remark: '出金本金结转备付金户', created_at: '2026-12-09 18:35:40' },
  { entry_no: 'LE26120909814', journal_no: 'LD26120900941', owner_type: 3, owner_id: 0, owner_label: 'PLATFORM · 平台手续费收入户', currency: 'BRL', pool_type: 1, direction: 1, biz_type: 'WITHDRAW_CONFIRM', biz_no: 'WD2612090024', amount: '200.00', balance_before: '93982.50', balance_after: '94182.50', remark: '提现手续费收入', created_at: '2026-12-09 18:35:40' },
  // LD26120900812 - DEPOSIT_CREDIT
  { entry_no: 'LE26120908801', journal_no: 'LD26120900812', owner_type: 3, owner_id: 0, owner_label: 'PLATFORM · 平台银行收款户', currency: 'USD', pool_type: 1, direction: 2, biz_type: 'DEPOSIT_CREDIT', biz_no: 'DP2612090018', amount: '30000.00', balance_before: '950000.00', balance_after: '920000.00', remark: '花旗银行收到商户内充备付金', created_at: '2026-12-09 16:45:10' },
  { entry_no: 'LE26120908802', journal_no: 'LD26120900812', owner_type: 1, owner_id: 1090, owner_label: 'M1090 · 1090_rapidcama', currency: 'USD', pool_type: 1, direction: 1, biz_type: 'DEPOSIT_CREDIT', biz_no: 'DP2612090018', amount: '30000.00', balance_before: '204250.80', balance_after: '234250.80', remark: '商户内充审核通过入可用池', created_at: '2026-12-09 16:45:10' },
  // LD26120800511 - CHARGEBACK_WIN
  { entry_no: 'LE26120805110', journal_no: 'LD26120800511', owner_type: 3, owner_id: 0, owner_label: 'PLATFORM · 通道拒付清算户', currency: 'EUR', pool_type: 1, direction: 2, biz_type: 'CHARGEBACK_WIN', biz_no: 'DP2612040002', amount: '310.00', balance_before: '21500.00', balance_after: '21190.00', remark: '收单行抗辩胜诉退回本金', created_at: '2026-12-08 14:10:00' },
  { entry_no: 'LE26120805111', journal_no: 'LD26120800511', owner_type: 1, owner_id: 1104, owner_label: 'M1104 · EuroCraft Direct GmbH', currency: 'EUR', pool_type: 1, direction: 1, biz_type: 'CHARGEBACK_WIN', biz_no: 'DP2612040002', amount: '310.00', balance_before: '48200.00', balance_after: '48510.00', remark: '拒付胜诉冲正返还商户可用池', created_at: '2026-12-08 14:10:00' },
];

// 8. 在途待结算台账（t_ledger_pending_item）
window.TRADEGO_LEDGER_PENDING_ITEMS = [
  { item_no: 'PI_SET_261210_01', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', currency: 'EUR', biz_type: 'PAYIN', biz_no: 'PI261210008905', amount: '416.34', settled_amount: '0.00', settle_at: '2026-12-11 00:00:00', settled_at: '', hold_journal_no: 'LD26121000779', settle_journal_no: '', status: 1, remark: 'T+1 国际卡交易待结算（已扣 10% 滚动保证金）' },
  { item_no: 'PI_SET_261209_88', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', currency: 'USD', biz_type: 'PAYIN', biz_no: 'PI261208007120', amount: '6420.00', settled_amount: '0.00', settle_at: '2026-12-10 18:00:00', settled_at: '', hold_journal_no: 'LD26120800880', settle_journal_no: '', status: 1, remark: 'T+2 即将到期，结算时若存在已预支敞口将优先自动回冲' },
  { item_no: 'PI_SET_261209_41', merchant_id: 1098, merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail', currency: 'MXN', biz_type: 'PAYIN', biz_no: 'PI261209006541', amount: '32800.00', settled_amount: '32800.00', settle_at: '2026-12-10 00:00:00', settled_at: '2026-12-10 00:01:12', hold_journal_no: 'LD26120900310', settle_journal_no: 'LD26121000018', status: 2, remark: '定时任务已完成 T+1 结算转入可用余额' },
  { item_no: 'PI_SET_261208_19', merchant_id: 1104, merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH', currency: 'EUR', biz_type: 'PAYIN', biz_no: 'PI261208006012', amount: '2150.00', settled_amount: '0.00', settle_at: '2026-12-10 12:00:00', settled_at: '', hold_journal_no: 'LD26120800105', settle_journal_no: '', status: 4, remark: '因关联预拒付调查，风控已人工暂停本笔结算' },
];

// 9. 业务冻结台账（t_ledger_freeze_record）
window.TRADEGO_LEDGER_FREEZES = [
  { freeze_no: 'FZ2612100081', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', currency: 'USD', freeze_type: 5, biz_no: 'WD2612100007', freeze_amount: '50000.00', unfrozen_amount: '0.00', deducted_amount: '0.00', remain_amount: '50000.00', status: 1, freeze_journal_no: 'LD26121000829', reason: '商户提现单 WD2612100007 待审核打款冻结', created_at: '2026-12-10 16:35:00' },
  { freeze_no: 'FZ2612100072', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', currency: 'USD', freeze_type: 1, biz_no: 'PO261210004809', freeze_amount: '45245.00', unfrozen_amount: '0.00', deducted_amount: '0.00', remain_amount: '45245.00', status: 1, freeze_journal_no: 'LD26121000822', reason: '大额代付 PO261210004809 待二次确认冻结', created_at: '2026-12-10 16:32:18' },
  { freeze_no: 'FZ2612100055', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', currency: 'BRL', freeze_type: 1, biz_no: 'PO261210004798', freeze_amount: '50355.00', unfrozen_amount: '0.00', deducted_amount: '35355.00', remain_amount: '15000.00', status: 2, freeze_journal_no: 'LD26121000712', reason: '部分成功代付，35,355 BRL 已扣减，余 15,000 BRL 待上游核实退回', created_at: '2026-12-10 15:10:02' },
  { freeze_no: 'FZ2612090080', merchant_id: 1104, merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH', currency: 'EUR', freeze_type: 2, biz_no: 'DP2612090005', freeze_amount: '640.00', unfrozen_amount: '0.00', deducted_amount: '0.00', remain_amount: '640.00', status: 1, freeze_journal_no: 'LD26120900895', reason: '正式拒付抗辩期专项冻结', created_at: '2026-12-09 19:02:11' },
  { freeze_no: 'FZ2612090032', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', currency: 'USD', freeze_type: 4, biz_no: 'RISK261209001', freeze_amount: '3200.00', unfrozen_amount: '0.00', deducted_amount: '0.00', remain_amount: '3200.00', status: 1, freeze_journal_no: 'LD26120900410', reason: '风控巡检大促大额交易临时人工冻结，核验无异常可按时间批量解冻', created_at: '2026-12-09 11:20:00' },
  { freeze_no: 'FZ2612080018', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', currency: 'BRL', freeze_type: 4, biz_no: 'RISK261208004', freeze_amount: '8600.00', unfrozen_amount: '0.00', deducted_amount: '0.00', remain_amount: '8600.00', status: 1, freeze_journal_no: 'LD26120800288', reason: '历史协查批次人工冻结，协查已结案待批量解冻', created_at: '2026-12-08 14:05:30' },
];

// 10. 保证金台账（t_ledger_reserve_record）
window.TRADEGO_LEDGER_RESERVES = [
  { reserve_no: 'RS2612100041', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', currency: 'EUR', reserve_type: 1, source_type: 1, biz_no: 'PI261210008905', amount: '48.00', released_amount: '0.00', deducted_amount: '0.00', remain_amount: '48.00', release_at: '2027-06-08 15:22:08', status: 1, hold_journal_no: 'LD26121000780', remark: '180 天滚动保证金 10% 计提' },
  { reserve_no: 'RS2606120009', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', currency: 'USD', reserve_type: 1, source_type: 1, biz_no: 'PI260612004102', amount: '1850.00', released_amount: '0.00', deducted_amount: '0.00', remain_amount: '1850.00', release_at: '2026-12-10 00:00:00', status: 1, hold_journal_no: 'LD26061200311', remark: '已届满 180 天，可执行到期释放回可用余额' },
  { reserve_no: 'RS2610010001', merchant_id: 1090, merchant_no: 'M1090', merchant_name: '1090_rapidcama', currency: 'USD', reserve_type: 2, source_type: 2, biz_no: 'ADJ2610010001', amount: '5000.00', released_amount: '0.00', deducted_amount: '0.00', remain_amount: '5000.00', release_at: '', status: 1, hold_journal_no: 'LD26100100009', remark: '开户约定人工定额风险保证金（长期锁定）' },
  { reserve_no: 'RS2609150022', merchant_id: 1098, merchant_no: 'M1098', merchant_name: 'NovaPay Latam Retail', currency: 'MXN', reserve_type: 1, source_type: 1, biz_no: 'PI260915003319', amount: '4200.00', released_amount: '2200.00', deducted_amount: '2000.00', remain_amount: '0.00', release_at: '2026-12-09 00:00:00', status: 4, hold_journal_no: 'LD26091500210', remark: '2,000 MXN 抵扣拒付违约损失，余 2,200 MXN 已释放' },
];

// 11. 余额不足待补扣队列（t_ledger_pending_deduct）
window.TRADEGO_LEDGER_PENDING_DEDUCTS = [
  { deduct_no: 'PD2612100002', merchant_id: 1109, merchant_no: 'M1109', merchant_name: 'NovaEdge Digital Ltd', currency: 'USD', source_type: 5, biz_no: 'DP2612100003', total_amount: '25.00', deducted_amount: '0.00', remain_amount: '25.00', status: 1, last_fail_reason: '商户 USD 可用池余额为 0，待下次代收入账或内充时自动补扣', created_at: '2026-12-10 11:45:00' },
  { deduct_no: 'PD2612090005', merchant_id: 1104, merchant_no: 'M1104', merchant_name: 'EuroCraft Direct GmbH', currency: 'EUR', source_type: 3, biz_no: 'PR2612090018', total_amount: '15.00', deducted_amount: '15.00', remain_amount: '0.00', status: 4, last_fail_reason: '', created_at: '2026-12-09 14:20:00' },
];

// 公共持久化工具函数
window.tradegoPayoutLedgerStore = {
  load(key, fallback) {
    try {
      const raw = sessionStorage.getItem(key);
      if (raw) {
        const parsed = JSON.parse(raw);
        if (Array.isArray(parsed) && parsed.length >= 0) return parsed;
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
  fmtNum(v) {
    const n = Number(v || 0);
    return n.toLocaleString('en-US', { minimumFractionDigits: 2, maximumFractionDigits: 2 });
  },
  genJournalNo() {
    return 'LD261210' + String(Math.floor(10000 + Math.random() * 89999));
  },
  // 写入一条新的复式凭证与平衡分录，供代付/提现/总账跨页即时可见
  appendJournal(journal, entries) {
    const js = this.load('tradego_ledger_journals', window.TRADEGO_LEDGER_JOURNALS);
    const es = this.load('tradego_ledger_entries', window.TRADEGO_LEDGER_ENTRIES);
    js.unshift(journal);
    entries.slice().reverse().forEach((e) => es.unshift(e));
    this.save('tradego_ledger_journals', js);
    this.save('tradego_ledger_entries', es);
  },
};
