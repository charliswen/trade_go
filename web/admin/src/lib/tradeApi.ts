import { http } from '@/lib/api';

// --- 代收订单 (PayIn) ---

export interface PayinOrderInfo {
  id?: number;
  order_no: string;
  merchant_order_no?: string;
  merchant_id?: number;
  merchant_no?: string;
  app_id?: number;
  method_code?: string;
  country_code?: string;
  currency?: string;
  amount?: string;
  actual_paid_amount?: string;
  merchant_fee?: string;
  channel_cost_fee?: string;
  platform_profit?: string;
  settle_amount?: string;
  refunded_amount?: string;
  disputed_amount?: string;
  trade_mode?: number;
  member_id?: string;
  platform_user_no?: string;
  payer_name?: string;
  payer_email?: string;
  client_ip?: string;
  fee_rule_snapshot?: string;
  agent_commission?: string;
  channel_code?: string;
  account_code?: string;
  channel_order_no?: string;
  channel_product_id?: number;
  status?: number;
  ledger_status?: number;
  notify_status?: number;
  pay_url?: string;
  notify_url?: string;
  return_url?: string;
  std_error_code?: string;
  raw_error_code?: string;
  fail_reason?: string;
  risk_score?: number;
  risk_decision?: number;
  risk_eval_no?: string;
  paid_at?: string;
  created_at?: string;
}

export interface PayinCardExtInfo {
  order_no: string;
  card_scheme?: string;
  card_type?: string;
  card_bin?: string;
  card_last4?: string;
  card_fingerprint?: string;
  network_token?: string;
  card_exp_month?: string;
  card_exp_year?: string;
  card_holder_name?: string;
  issuer_country?: string;
  is_commercial?: boolean;
  billing_descriptor?: string;
  auth_code?: string;
  arn?: string;
  rrn?: string;
  three_ds_version?: string;
  three_ds_status?: number;
  eci?: string;
  ds_trans_id?: string;
  acs_trans_id?: string;
  authorized_amount?: string;
  captured_amount?: string;
  capture_status?: number;
  captured_at?: string;
  voided_at?: string;
}

export interface PayinOrderLogInfo {
  id?: number;
  order_no?: string;
  merchant_id?: number;
  event_type?: number;
  from_status?: number;
  to_status?: number;
  channel_code?: string;
  channel_log_id?: number;
  notify_no?: string;
  operator_type?: number;
  operator_id?: number;
  trace_id?: string;
  result_code?: string;
  remark?: string;
  created_at?: string;
}

export interface PayinCreateFailInfo {
  id?: number;
  fail_no?: string;
  merchant_id?: number;
  merchant_no?: string;
  merchant_order_no?: string;
  order_no?: string;
  method_code?: string;
  currency?: string;
  amount?: string;
  channel_code?: string;
  fail_stage?: number;
  std_error_code?: string;
  raw_error_code?: string;
  fail_reason?: string;
  handle_status?: number;
  created_at?: string;
}

// --- 代付订单 (PayOut) ---

export interface PayoutOrderInfo {
  id?: number;
  order_no: string;
  merchant_order_no?: string;
  merchant_id?: number;
  merchant_no?: string;
  app_id?: number;
  method_code?: string;
  country_code?: string;
  currency?: string;
  apply_amount?: string;
  success_amount?: string;
  failed_amount?: string;
  actual_deduct_amount?: string;
  payee_receive_amount?: string;
  refunded_amount?: string;
  pending_refund_amount?: string;
  merchant_fee?: string;
  channel_cost_fee?: string;
  platform_profit?: string;
  channel_code?: string;
  account_code?: string;
  channel_order_no?: string;
  freeze_no?: string;
  ledger_journal_no?: string;
  deduct_mode?: number;
  bank_code?: string;
  payee_account?: string;
  payee_name?: string;
  draw_url?: string;
  draw_token?: string;
  is_unclaimed?: boolean;
  claimed_at?: string;
  batch_no?: string;
  member_id?: string;
  platform_user_no?: string;
  receipt_file_key?: string;
  client_ip?: string;
  notify_url?: string;
  status?: number;
  notify_status?: number;
  partial_refund_mode?: number;
  partial_refund_status?: number;
  std_error_code?: string;
  raw_error_code?: string;
  fail_reason?: string;
  risk_score?: number;
  risk_decision?: number;
  risk_eval_no?: string;
  completed_at?: string;
  created_at?: string;
}

export interface PayoutOrderLogInfo {
  id?: number;
  order_no?: string;
  event_type?: number;
  from_status?: number;
  to_status?: number;
  channel_code?: string;
  operator_type?: number;
  operator_id?: number;
  trace_id?: string;
  result_code?: string;
  remark?: string;
  created_at?: string;
}

export interface PayoutConfirmInfo {
  id?: number;
  confirm_no: string;
  order_no: string;
  merchant_id?: number;
  merchant_no?: string;
  currency?: string;
  amount?: string;
  confirm_reason?: number;
  status?: number;
  confirmed_by?: string;
  reject_reason?: string;
  expire_at?: string;
  created_at?: string;
  remind_count?: number;
  last_reminded_at?: string;
}

export interface PayoutPartialRefundInfo {
  id?: number;
  refund_no: string;
  order_no: string;
  merchant_id?: number;
  channel_code?: string;
  currency?: string;
  apply_amount?: string;
  success_amount?: string;
  failed_amount?: string;
  refund_amount?: string;
  handle_mode?: number;
  status?: number;
  ledger_journal_no?: string;
  upstream_verify_note?: string;
  created_at?: string;
  operator_id?: number;
  reviewer_id?: number;
}

export interface PayoutCreateFailInfo {
  id?: number;
  fail_no?: string;
  merchant_id?: number;
  merchant_no?: string;
  merchant_order_no?: string;
  order_no?: string;
  method_code?: string;
  currency?: string;
  amount?: string;
  channel_code?: string;
  fail_stage?: number;
  std_error_code?: string;
  raw_error_code?: string;
  fail_reason?: string;
  created_at?: string;
  handle_status?: number;
  handle_remark?: string;
  handler_id?: number;
  handled_at?: string;
}

export interface PayoutBatchInfo {
  id?: number;
  batch_no: string;
  merchant_id?: number;
  merchant_no?: string;
  currency?: string;
  total_count?: number;
  total_amount?: string;
  success_count?: number;
  success_amount?: string;
  failed_count?: number;
  status?: number;
  file_key?: string;
  operator_id?: number;
  remark?: string;
  created_at?: string;
  updated_at?: string;
}

export interface PayoutBatchItemInput {
  merchant_order_no?: string;
  method_code: string;
  country_code?: string;
  apply_amount: string;
  payee_type?: string;
  bank_code?: string;
  bank_name?: string;
  account_no: string;
  account_name: string;
  routing_no?: string;
  swift_bic?: string;
  member_id?: string;
  payee_phone?: string;
  payee_email?: string;
  remark?: string;
}

export interface PayoutBatchItemResult {
  index: number;
  merchant_order_no?: string;
  order_no?: string;
  accepted?: boolean;
  require_confirm?: boolean;
  error_msg?: string;
}

// --- 退款 / 预拒付 / 正式拒付 / 时间轴 ---

export interface PayinRefundInfo {
  id?: number;
  refund_no: string;
  idempotent_key?: string;
  order_no: string;
  merchant_id?: number;
  merchant_order_no?: string;
  merchant_refund_no?: string;
  channel_code?: string;
  channel_refund_no?: string;
  currency?: string;
  order_amount?: string;
  refund_amount?: string;
  refund_fee?: string;
  merchant_deduct_amount?: string;
  reason_code?: number;
  reason_detail?: string;
  status?: number;
  deduct_status?: number;
  ledger_journal_no?: string;
  pending_deduct_no?: string;
  fail_reason?: string;
  source_pre_dispute_no?: string;
  completed_at?: string;
  created_at?: string;
}

export interface PayoutReceiptInfo {
  order_no?: string;
  channel_order_no?: string;
  bank_reference_no?: string;
  receipt_type?: string;
  content_type?: string;
  file_name?: string;
  receipt_url?: string;
  url_expires_at?: string;
  content_base64?: string;
  html_content?: string;
  structured_json?: string;
  issued_at?: string;
  raw_code?: string;
  raw_message?: string;
}

export interface PayinPreDisputeInfo {
  id?: number;
  pre_dispute_no: string;
  channel_code?: string;
  upstream_case_no?: string;
  upstream_event_id?: string;
  match_status?: number;
  order_no?: string;
  merchant_id?: number;
  merchant_no?: string;
  merchant_order_no?: string;
  card_scheme?: string;
  method_code?: string;
  currency?: string;
  order_amount?: string;
  pre_dispute_amount?: string;
  reason_code?: string;
  reason_desc?: string;
  notified_at?: string;
  handle_mode?: number;
  refund_no?: string;
  refund_amount?: string;
  refund_status?: number;
  refund_fail_reason?: string;
  pre_dispute_fee?: string;
  channel_cost_fee?: string;
  merchant_deduct_amount?: string;
  deduct_status?: number;
  ledger_journal_no?: string;
  pending_deduct_no?: string;
  status?: number;
  converted_dispute_no?: string;
  operator_id?: number;
  resolved_at?: string;
  created_at?: string;
}

export interface PayinDisputeInfo {
  id?: number;
  dispute_no: string;
  channel_code?: string;
  upstream_case_no?: string;
  upstream_event_id?: string;
  match_status?: number;
  order_no?: string;
  merchant_id?: number;
  merchant_no?: string;
  merchant_order_no?: string;
  member_id?: string;
  card_scheme?: string;
  method_code?: string;
  currency?: string;
  order_amount?: string;
  dispute_amount?: string;
  reason_code?: string;
  reason_desc?: string;
  notified_at?: string;
  source_pre_dispute_no?: string;
  is_after_refund?: boolean;
  related_refund_no?: string;
  refunded_amount_snapshot?: string;
  support_evidence?: boolean;
  evidence_due_at?: string;
  evidence_status?: number;
  evidence_files?: string;
  evidence_submitted_at?: string;
  dispute_principal_deduct?: string;
  dispute_fee?: string;
  channel_cost_fee?: string;
  merchant_deduct_amount?: string;
  deduct_status?: number;
  ledger_journal_no?: string;
  pending_deduct_no?: string;
  reverse_journal_no?: string;
  status?: number;
  count_in_cb_rate?: boolean;
  operator_id?: number;
  closed_at?: string;
  created_at?: string;
}

export interface PayinCaseTimelineInfo {
  id?: number;
  case_type?: number;
  case_no?: string;
  order_no?: string;
  merchant_id?: number;
  action?: string;
  before_status?: string;
  after_status?: string;
  trigger_source?: number;
  operator_id?: number;
  detail?: string;
  created_at?: string;
}

export interface BatchImportRowResult {
  row_no: number;
  order_no: string;
  case_no?: string;
  deduplicated?: boolean;
  ok: boolean;
  error?: string;
}

export interface BatchImportResp {
  total: number;
  succeeded: number;
  failed: number;
  results: BatchImportRowResult[];
}

export interface CreateRefundPayload {
  idempotent_key: string;
  order_no: string;
  refund_amount: string;
  reason_type: number;
  reason_detail?: string;
  merchant_refund_no?: string;
}

export interface CreatePreDisputePayload {
  channel_code?: string;
  upstream_case_no?: string;
  upstream_event_id?: string;
  order_no?: string;
  merchant_order_no?: string;
  channel_order_no?: string;
  card_scheme?: string;
  currency?: string;
  pre_dispute_amount?: string;
  reason_code?: string;
  reason_desc?: string;
  channel_cost_fee?: string;
  notified_at?: string;
  auto_refund?: boolean;
}

export interface CreateDisputePayload {
  channel_code?: string;
  upstream_case_no?: string;
  upstream_event_id?: string;
  order_no?: string;
  merchant_order_no?: string;
  channel_order_no?: string;
  card_scheme?: string;
  currency?: string;
  dispute_amount?: string;
  reason_code?: string;
  reason_desc?: string;
  channel_cost_fee?: string;
  notified_at?: string;
  support_evidence?: boolean;
  evidence_due_at?: string;
  source_pre_dispute_no?: string;
}

export const tradeApi = {
  // 代收订单（所有查询条件均独立传参，严格服务端分页过滤）
  listPayinOrders: (params?: {
    page?: number;
    page_size?: number;
    merchant_id?: number;
    channel_code?: string;
    account_code?: string;
    currency?: string;
    status?: number;
    statuses?: string;
    notify_status?: number;
    ledger_status?: number;
    trade_mode?: number;
    country_code?: string;
    order_no?: string;
    merchant_order_no?: string;
    channel_order_no?: string;
    method_code?: string;
    member_id?: string;
    platform_user_no?: string;
    client_ip?: string;
    payer_name?: string;
    payer_email?: string;
    start_time?: string;
    end_time?: string;
  }) => http<{ total?: number; items?: PayinOrderInfo[] }>('/v1/payin/orders', { query: params }),
  getPayinOrder: (orderNo: string) =>
    http<{ order?: PayinOrderInfo; card_ext?: PayinCardExtInfo }>(
      `/v1/payin/orders/${encodeURIComponent(orderNo)}`,
    ),
  listPayinOrderLogs: (orderNo: string, page = 1, pageSize = 50) =>
    http<{ total?: number; items?: PayinOrderLogInfo[] }>(
      `/v1/payin/orders/${encodeURIComponent(orderNo)}/logs`,
      { query: { page, page_size: pageSize } },
    ),
  syncPayinOrder: (orderNo: string) =>
    http<{ transitioned?: boolean; order?: PayinOrderInfo }>(
      `/v1/payin/orders/${encodeURIComponent(orderNo)}/sync`,
      { method: 'POST' },
    ),
  closePayinOrder: (orderNo: string, reason: string) =>
    http<{ closed?: boolean; current_status?: number }>(
      `/v1/payin/orders/${encodeURIComponent(orderNo)}/close`,
      { method: 'POST', body: { reason } },
    ),
  capturePayinOrder: (
    orderNo: string,
    body: { capture_amount?: string; idempotent_key?: string; remark?: string },
  ) =>
    http<{
      captured?: boolean;
      captured_amount?: string;
      order?: PayinOrderInfo;
      card_ext?: PayinCardExtInfo;
    }>(`/v1/payin/orders/${encodeURIComponent(orderNo)}/capture`, { method: 'POST', body }),
  voidPayinOrder: (orderNo: string, reason: string) =>
    http<{
      voided?: boolean;
      order?: PayinOrderInfo;
      card_ext?: PayinCardExtInfo;
    }>(`/v1/payin/orders/${encodeURIComponent(orderNo)}/void`, {
      method: 'POST',
      body: { reason },
    }),
  listPayinCreateFails: (params?: {
    page?: number;
    page_size?: number;
    fail_no?: string;
    merchant_id?: number;
    merchant_order_no?: string;
    channel_code?: string;
    fail_stage?: number;
    std_error_code?: string;
    handle_status?: number;
    start_time?: string;
    end_time?: string;
  }) =>
    http<{ total?: number; items?: PayinCreateFailInfo[] }>('/v1/payin/create-fails', {
      query: params,
    }),

  // 代付订单
  listPayoutOrders: (params?: {
    page?: number;
    page_size?: number;
    merchant_id?: number;
    channel_code?: string;
    account_code?: string;
    currency?: string;
    status?: number;
    statuses?: string;
    order_no?: string;
    merchant_order_no?: string;
    channel_order_no?: string;
    batch_no?: string;
    method_code?: string;
    deduct_mode?: number;
    notify_status?: number;
    member_id?: string;
    platform_user_no?: string;
    payee_name?: string;
    payee_account?: string;
    start_time?: string;
    end_time?: string;
  }) => http<{ total?: number; items?: PayoutOrderInfo[] }>('/v1/payout/orders', { query: params }),
  getPayoutOrder: (orderNo: string) =>
    http<{ order?: PayoutOrderInfo }>(`/v1/payout/orders/${encodeURIComponent(orderNo)}`),
  listPayoutOrderLogs: (orderNo: string, page = 1, pageSize = 50) =>
    http<{ total?: number; items?: PayoutOrderLogInfo[] }>(
      `/v1/payout/orders/${encodeURIComponent(orderNo)}/logs`,
      { query: { page, page_size: pageSize } },
    ),
  getPayoutReceipt: (orderNo: string, params?: { format?: string; lang?: string }) =>
    http<PayoutReceiptInfo>(`/v1/payout/orders/${encodeURIComponent(orderNo)}/receipt`, {
      query: params,
    }),
  syncPayoutOrder: (orderNo: string) =>
    http<{ transitioned?: boolean; order?: PayoutOrderInfo }>(
      `/v1/payout/orders/${encodeURIComponent(orderNo)}/sync`,
      { method: 'POST' },
    ),
  cancelPayoutOrder: (orderNo: string, reason: string) =>
    http<{ canceled?: boolean; current_status?: number; ledger_journal_no?: string }>(
      `/v1/payout/orders/${encodeURIComponent(orderNo)}/cancel`,
      { method: 'POST', body: { reason } },
    ),
  listPayoutConfirms: (params?: {
    page?: number;
    page_size?: number;
    merchant_id?: number;
    order_no?: string;
    status?: number;
  }) =>
    http<{ total?: number; items?: PayoutConfirmInfo[] }>('/v1/payout/confirms', { query: params }),
  approvePayoutConfirm: (body: {
    confirm_no: string;
    order_no: string;
    approved: boolean;
    remark?: string;
  }) =>
    http<{ confirm_status?: number; order_status?: number }>('/v1/payout/confirms/approve', {
      method: 'POST',
      body,
    }),
  listPayoutPartialRefunds: (params?: {
    page?: number;
    page_size?: number;
    merchant_id?: number;
    order_no?: string;
    status?: number;
  }) =>
    http<{ total?: number; items?: PayoutPartialRefundInfo[] }>('/v1/payout/partial-refunds', {
      query: params,
    }),
  processPayoutPartialRefund: (body: {
    order_no: string;
    refund_no?: string;
    refund_amount?: string;
    upstream_verify_note?: string;
    remark?: string;
    action?: 'submit' | 'approve' | 'reject';
  }) =>
    http<{ refund_no?: string; status?: number; refunded_amount?: string; ledger_journal_no?: string }>(
      '/v1/payout/partial-refunds/process',
      { method: 'POST', body },
    ),
  listPayoutCreateFails: (params?: {
    page?: number;
    page_size?: number;
    merchant_id?: number;
    merchant_order_no?: string;
    fail_stage?: number;
  }) =>
    http<{ total?: number; items?: PayoutCreateFailInfo[] }>('/v1/payout/create-fails', {
      query: params,
    }),
  updatePayoutCreateFail: (
    failNo: string,
    body: { handle_status: number; handle_remark?: string },
  ) =>
    http<{ item?: PayoutCreateFailInfo }>(
      `/v1/payout/create-fails/${encodeURIComponent(failNo)}`,
      { method: 'PUT', body },
    ),
  remindPayoutConfirm: (confirmNo: string, note?: string) =>
    http<{ confirm?: PayoutConfirmInfo }>(
      `/v1/payout/confirms/${encodeURIComponent(confirmNo)}/remind`,
      { method: 'POST', body: { note } },
    ),
  releasePayoutBurstHold: (policyId: number, reason?: string) =>
    http<{ policy?: Record<string, unknown> }>(
      `/v1/payout/policies/${encodeURIComponent(String(policyId))}/release-burst`,
      { method: 'POST', body: { reason } },
    ),
  listPayoutBatches: (params?: {
    page?: number;
    page_size?: number;
    merchant_id?: number;
    batch_no?: string;
    currency?: string;
    status?: number;
    start_time?: string;
    end_time?: string;
  }) => http<{ total?: number; items?: PayoutBatchInfo[] }>('/v1/payout/batches', { query: params }),
  createPayoutBatch: (body: {
    merchant_id?: number;
    merchant_no?: string;
    currency: string;
    file_key?: string;
    remark?: string;
    auto_execute?: boolean;
    items: PayoutBatchItemInput[];
  }) =>
    http<{
      batch?: PayoutBatchInfo;
      accepted_count?: number;
      rejected_count?: number;
      results?: PayoutBatchItemResult[];
    }>('/v1/payout/batches', { method: 'POST', body }),
  getPayoutBatch: (batchNo: string, page = 1, pageSize = 50) =>
    http<{
      batch?: PayoutBatchInfo;
      orders_total?: number;
      orders?: PayoutOrderInfo[];
    }>(`/v1/payout/batches/${encodeURIComponent(batchNo)}`, {
      query: { page, page_size: pageSize },
    }),
  operatePayoutBatch: (
    batchNo: string,
    body: { action: 'approve' | 'reject' | 'refresh_stats'; reason?: string },
  ) =>
    http<{ batch?: PayoutBatchInfo }>(
      `/v1/payout/batches/${encodeURIComponent(batchNo)}/operate`,
      { method: 'POST', body },
    ),

  // 退款
  listPayinRefunds: (params?: {
    page?: number;
    page_size?: number;
    merchant_id?: number;
    order_no?: string;
    refund_no?: string;
    status?: number;
  }) => http<{ total?: number; items?: PayinRefundInfo[] }>('/v1/payin/refunds', { query: params }),
  createPayinRefund: (body: CreateRefundPayload) =>
    http<{
      refund_no?: string;
      status?: number;
      deduct_status?: number;
      refund_fee?: string;
      ledger_journal_no?: string;
      pending_deduct_no?: string;
    }>('/v1/payin/refunds', { method: 'POST', body }),
  syncPayinRefund: (refundNo: string) =>
    http<{ transitioned?: boolean; refund?: PayinRefundInfo }>(
      `/v1/payin/refunds/${encodeURIComponent(refundNo)}/sync`,
      { method: 'POST' },
    ),
  resendOrderWebhook: (body: { notify_no?: string; order_no?: string; biz_domain?: 'payin' | 'payout' }) =>
    http<{ accepted?: boolean; notify_no?: string }>('/v1/notify/resend', {
      method: 'POST',
      body,
    }),
  batchImportPayinRefunds: (items: Partial<CreateRefundPayload>[]) =>
    http<BatchImportResp>('/v1/payin/refunds/batch-import', {
      method: 'POST',
      body: { items },
    }),

  // 预拒付
  listPayinPreDisputes: (params?: {
    page?: number;
    page_size?: number;
    merchant_id?: number;
    order_no?: string;
    pre_dispute_no?: string;
    channel_code?: string;
    status?: number;
    deduct_status?: number;
  }) =>
    http<{ total?: number; items?: PayinPreDisputeInfo[] }>('/v1/payin/pre-disputes', {
      query: params,
    }),
  createPayinPreDispute: (body: CreatePreDisputePayload) =>
    http<{ item?: PayinPreDisputeInfo; deduplicated?: boolean }>('/v1/payin/pre-disputes', {
      method: 'POST',
      body,
    }),
  handlePayinPreDispute: (
    preDisputeNo: string,
    body: { action: string; order_no?: string; remark?: string },
  ) =>
    http<{ item?: PayinPreDisputeInfo; converted_dispute_no?: string }>(
      `/v1/payin/pre-disputes/${encodeURIComponent(preDisputeNo)}/handle`,
      { method: 'POST', body },
    ),
  batchImportPayinPreDisputes: (items: CreatePreDisputePayload[]) =>
    http<BatchImportResp>('/v1/payin/pre-disputes/batch-import', {
      method: 'POST',
      body: { items },
    }),

  // 正式拒付
  listPayinDisputes: (params?: {
    page?: number;
    page_size?: number;
    merchant_id?: number;
    order_no?: string;
    dispute_no?: string;
    channel_code?: string;
    status?: number;
    deduct_status?: number;
    is_after_refund?: number;
  }) =>
    http<{ total?: number; items?: PayinDisputeInfo[] }>('/v1/payin/disputes', { query: params }),
  createPayinDispute: (body: CreateDisputePayload) =>
    http<{ item?: PayinDisputeInfo; deduplicated?: boolean }>('/v1/payin/disputes', {
      method: 'POST',
      body,
    }),
  handlePayinDispute: (
    disputeNo: string,
    body: { action: string; order_no?: string; evidence_files?: string; remark?: string },
  ) =>
    http<{ item?: PayinDisputeInfo }>(
      `/v1/payin/disputes/${encodeURIComponent(disputeNo)}/handle`,
      { method: 'POST', body },
    ),
  batchImportPayinDisputes: (items: CreateDisputePayload[]) =>
    http<BatchImportResp>('/v1/payin/disputes/batch-import', {
      method: 'POST',
      body: { items },
    }),

  // 售后时间轴
  listPayinCaseTimelines: (params: {
    case_type?: number;
    case_no?: string;
    order_no?: string;
    page?: number;
    page_size?: number;
  }) =>
    http<{ total?: number; items?: PayinCaseTimelineInfo[] }>('/v1/payin/case-timelines', {
      query: params,
    }),
};
