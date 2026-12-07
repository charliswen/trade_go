import { createHttpClient } from '@trade/shared';

const BASE_URL = import.meta.env.VITE_API_BASE || '/admin-api/acquisition-api';
export const http = createHttpClient(BASE_URL);

// --- 公共身份与字典 ---

export interface AdminProfile {
  biz_domain: string;
  account_id: number;
  login_name: string;
  display_name: string;
  is_super: boolean;
  permissions: string[];
  client_ip: string;
  trace_id: string;
}

// --- 适配器元数据 ---

export interface ConfigFieldSpec {
  key: string;
  name: string;
  field_type: string;
  required?: boolean;
  secret?: boolean;
  display?: boolean;
  default_value?: string;
  description?: string;
  group?: 'common' | 'payin' | 'payout' | string;
}

export interface TradeWaySpec {
  biz_type: number; // 1:代收; 2:代付
  method_code: string;
  name: string;
  display_name?: string;
  requires_claim_link?: boolean;
  supported_countries?: string[];
  supported_currencies?: string[];
}

export interface AdapterMetadata {
  code: string;
  name: string;
  channel_type: string;
  description?: string;
  supported_methods?: string[];
  supported_currencies?: string[];
  supported_countries?: string[];
  config_schema?: ConfigFieldSpec[];
  trade_ways?: TradeWaySpec[];
  capabilities?: {
    supports_payin?: boolean;
    supports_payout?: boolean;
    supports_payout_cancel?: boolean;
    supports_payout_receipt?: boolean;
    supports_refund?: boolean;
    supports_balance?: boolean;
  };
}

// --- 通道与商户账户 ---

export interface ChannelInfo {
  id: number;
  channel_code: string;
  channel_name: string;
  channel_type: number;
  adapter_code: string;
  supported_countries?: string[];
  supported_currencies?: string[];
  env: number; // 1:Sandbox; 2:Production
  api_base_url?: string;
  callback_domain?: string;
  return_domain?: string;
  checkout_domain?: string;
  webhook_ip_whitelist?: string;
  timeout_ms?: number;
  status: number; // 1:启用; 2:维护中; 3:禁用
  remark?: string;
  created_at?: string;
}

export interface ChannelAccountInfo {
  id: number;
  account_code: string;
  channel_id: number;
  channel_code: string;
  account_name: string;
  mid?: string;
  has_credentials?: boolean;
  extra_config_json?: string;
  egress_proxy?: string;
  settlement_currency?: string;
  daily_limit?: string;
  monthly_limit?: string;
  limit_currency?: string;
  limit_timezone?: string;
  weight?: number;
  status: number; // 1:启用; 2:熔断降级; 3:禁用
  remark?: string;
  created_at?: string;
}

export interface AccountSetupProductItem {
  product_id?: number;
  product_code?: string;
  product_name?: string;
  biz_type: number; // 1:代收; 2:代付
  method_code: string;
  country_code?: string;
  currency: string;
  channel_method_code?: string;
  integration_mode?: number;
  min_amount?: string;
  max_amount?: string;
  fixed_amounts?: string;
  support_3ds?: boolean;
  support_preauth?: boolean;
  support_refund?: boolean;
  settle_days?: number;
  priority?: number;
  status?: number;
  cost_calc_mode?: number; // 1:纯比例; 2:固定; 3:比例+固定
  cost_rate?: string;
  cost_fixed_fee?: string;
  cost_min_fee?: string;
  cost_max_fee?: string;
  cost_fee_currency?: string;
  cost_rule_code?: string;
  remark?: string;
}

export interface ChannelAccountSetupResp {
  channel?: ChannelInfo;
  adapter?: AdapterMetadata;
  account?: ChannelAccountInfo;
  configured_secret_keys?: string[];
  products?: AccountSetupProductItem[];
}

export interface SaveChannelAccountSetupReq {
  account_code: string;
  channel_code: string;
  account_name: string;
  mid?: string;
  config?: Record<string, unknown>;
  egress_proxy?: string;
  settlement_currency?: string;
  daily_limit?: string;
  monthly_limit?: string;
  limit_currency?: string;
  limit_timezone?: string;
  weight?: number;
  status?: number;
  remark?: string;
  disable_unlisted_products?: boolean;
  products: AccountSetupProductItem[];
}

export interface CurrencyInfo {
  id?: number;
  code: string;
  numeric_code?: string;
  name?: string;
  symbol?: string;
  minor_unit?: number;
  status?: number;
}

export interface MerchantGroupBrief {
  id: number;
  group_code: string;
  group_name: string;
}

export interface MerchantGroupInfo {
  id: number;
  group_code: string;
  group_name: string;
  status?: number;
  remark?: string;
  merchant_count?: number;
  created_at?: string;
  updated_at?: string;
}

export interface MerchantInfo {
  id: number;
  merchant_no: string;
  merchant_name: string;
  merchant_type?: number; // 1:代理; 2:商户; 3:介绍人
  business_type?: string;
  country_code?: string;
  timezone?: string;
  locale?: string;
  email?: string;
  phone_code?: string;
  phone?: string;
  agent_id?: number;
  agent_ids?: string;
  status?: number; // 1:正常; 2:禁用; 3:冻结; 4:注销; 5:观察; 6:限流
  payin_enabled?: boolean;
  payout_enabled?: boolean;
  withdraw_enabled?: boolean;
  risk_level?: number;
  remark?: string;
  created_at?: string;
  updated_at?: string;
  enable_ip_whitelist?: boolean;
  ip_whitelist?: string;
  create_ip?: string;
  agent_no?: string;
  agent_name?: string;
  currencies?: string[];
  groups?: MerchantGroupBrief[];
}

export interface InitialUserCredential {
  user_id?: number;
  user_name?: string;
  login_password?: string;
  funds_password?: string;
}

export interface ReferrerBindingInfo {
  id: number;
  merchant_id: number;
  referrer_id: number;
  coop_mode?: number; // 1:底价差价; 2:交易额固定比例+固定金额
  status?: number;
  effective_at?: string;
  expire_at?: string;
}

export interface MerchantUserInfo {
  id: number;
  merchant_id: number;
  user_name: string;
  email?: string;
  role_id?: number;
  role_name?: string;
  is_master?: boolean;
  must_change_pwd?: boolean;
  ga_enabled?: boolean;
  pwd_failed?: number;
  funds_pwd_failed?: number;
  ga_failed?: number;
  status?: number; // 1:正常; 2:禁用; 3:冻结
  frozen_reason?: string;
  remark?: string;
  locale?: string;
  timezone?: string;
  login_at?: string;
  login_ip?: string;
  create_ip?: string;
  created_at?: string;
  updated_at?: string;
}

export interface MerchantAppInfo {
  id: number;
  merchant_id: number;
  app_no: string;
  app_name: string;
  app_type?: number; // 1:Web独立站; 2:iOS; 3:Android; 4:API直连
  domain?: string;
  mcc?: string;
  billing_descriptor?: string;
  status?: number; // 1:正常; 2:禁用; 3:审核中
  remark?: string;
  created_at?: string;
  updated_at?: string;
}

export interface ListMerchantsParams {
  page?: number;
  page_size?: number;
  merchant_type?: number;
  business_type?: string;
  country_code?: string;
  status?: number;
  agent_id?: number;
  group_id?: number;
  agent_path_id?: number;
  currency?: string;
  keyword?: string;
  sort_field?: string;
  sort_order?: string;
}

export interface CheckMerchantNoResp {
  available?: boolean;
  reason?: string;
}

export interface CreateMerchantReq {
  merchant_no?: string;
  merchant_name: string;
  merchant_type: number;
  business_type?: string;
  country_code?: string;
  timezone?: string;
  locale?: string;
  email?: string;
  phone_code?: string;
  phone?: string;
  agent_id?: number;
  payin_enabled?: boolean;
  payout_enabled?: boolean;
  withdraw_enabled?: boolean;
  remark?: string;
  currencies?: string[];
  group_ids?: number[];
  enable_ip_whitelist?: boolean;
  ip_whitelist?: string;
  create_master_user?: boolean;
}

export interface CreateMerchantResp {
  merchant?: MerchantInfo;
  initial_user?: InitialUserCredential;
}

export interface GetMerchantResp {
  merchant?: MerchantInfo;
  currencies?: string[];
  referrer_ids?: number[];
  group_ids?: number[];
  groups?: MerchantGroupBrief[];
  referrers?: ReferrerBindingInfo[];
  apps?: MerchantAppInfo[];
}

export interface UpdateMerchantReq {
  merchant_name: string;
  business_type?: string;
  country_code?: string;
  timezone?: string;
  locale?: string;
  email?: string;
  phone_code?: string;
  phone?: string;
  payin_enabled?: boolean;
  payout_enabled?: boolean;
  withdraw_enabled?: boolean;
  risk_level?: number;
  remark?: string;
  update_currencies?: boolean;
  currencies?: string[];
  update_groups?: boolean;
  group_ids?: number[];
}

export interface UpdateMerchantStatusReq {
  target_status: number;
  reason?: string;
}

export interface UpdateMerchantPortalIPReq {
  enable_ip_whitelist: boolean;
  ip_whitelist?: string;
}

export interface BindReferrerReq {
  referrer_id: number;
  coop_mode: number;
  remark?: string;
}

export interface UpsertMerchantAppReq {
  id?: number;
  app_no?: string;
  app_name: string;
  app_type: number;
  domain?: string;
  mcc?: string;
  billing_descriptor?: string;
  status?: number;
  remark?: string;
}

export interface ResetMerchantUserCredentialResp {
  user_id?: number;
  user_name?: string;
  credential_type?: number;
  plain_password?: string;
}

// --- 支付方式、通道产品与商户通道策略 ---

export interface PaymentMethodInfo {
  id: number;
  method_code: string;
  category?: string;
  name?: string;
  card_scheme?: string;
  support_payin?: boolean;
  support_payout?: boolean;
  support_refund?: boolean;
  support_3ds?: boolean;
  status?: number;
}

export interface ChannelProductInfo {
  id: number;
  product_code: string;
  product_name?: string;
  channel_id?: number;
  channel_code?: string;
  channel_account_id?: number;
  account_code?: string;
  biz_type?: number; // 1:代收; 2:代付
  method_code?: string;
  country_code?: string;
  currency?: string;
  channel_method_code?: string;
  integration_mode?: number;
  min_amount?: string;
  max_amount?: string;
  fixed_amounts?: string;
  support_3ds?: boolean;
  support_preauth?: boolean;
  support_refund?: boolean;
  settle_days?: number;
  priority?: number;
  status?: number;
  remark?: string;
  created_at?: string;
}

export interface ChannelPolicyInfo {
  id: number;
  biz_type?: number; // 1:代收; 2:代付
  target_type?: number; // 1:商户; 2:商户组; 3:代理
  target_id?: number;
  app_id?: number;
  channel_product_id?: number;
  product_code?: string;
  product_name?: string;
  channel_code?: string;
  channel_account_id?: number;
  account_code?: string;
  method_code?: string;
  currency?: string;
  policy_type?: number; // 1:白名单池; 2:黑名单; 3:权重覆盖; 4:锁定
  allow_failover?: boolean;
  weight_override?: number;
  daily_limit?: string;
  monthly_limit?: string;
  status?: number;
  remark?: string;
  created_at?: string;
}

export interface BatchAssignChannelPoliciesReq {
  target_type: number;
  target_ids: number[];
  app_id?: number;
  product_ids: number[];
  policy_type?: number;
  mode?: 'REPLACE' | 'APPEND';
  allow_failover?: boolean;
  weight_override?: number;
  daily_limit?: string;
  monthly_limit?: string;
  remark?: string;
}

export interface ClearChannelPoliciesReq {
  target_type: number;
  target_ids: number[];
  biz_type?: number;
  method_code?: string;
  currency?: string;
  policy_type?: number;
  remark?: string;
}

// --- 接入安全与收费（PayIn / PayOut 物理隔离） ---

export type AccessScope = 'payin' | 'payout';

export interface AccessMerchantKeyInfo {
  id: number;
  key_no: string;
  merchant_id?: number;
  app_id?: number;
  env?: number; // 1:Sandbox; 2:Production
  key_name?: string;
  sign_alg?: string; // RSA2 | HMAC-SHA256
  key_bits?: number;
  public_key?: string;
  has_secret?: boolean;
  platform_key_ver?: string;
  status?: number; // 1:生效; 2:宽限期; 3:停用
  expired_at?: string;
  created_by?: number;
  updated_by?: number;
  created_at?: string;
  updated_at?: string;
}

export interface CreateAccessKeyReq {
  merchant_id: number;
  app_id?: number;
  env?: number;
  key_name?: string;
  sign_alg: 'RSA2' | 'HMAC-SHA256';
  public_key?: string;
  platform_key_ver?: string;
  expired_at?: string;
}

export interface CreateAccessKeyResp {
  key?: AccessMerchantKeyInfo;
  hmac_secret?: string; // 仅 HMAC-SHA256 创建时一次性返回
}

export interface AccessMerchantIPInfo {
  id: number;
  merchant_id?: number;
  app_id?: number;
  ip_addr: string;
  status?: number; // 1:启用; 2:停用
  remark?: string;
  created_by?: number;
  updated_by?: number;
  created_at?: string;
  updated_at?: string;
}

export interface UpsertAccessIPReq {
  id?: number;
  merchant_id: number;
  app_id?: number;
  ip_addr: string;
  status?: number;
  remark?: string;
}

export interface AccessMerchantWebhookInfo {
  id: number;
  merchant_id?: number;
  app_id?: number;
  notify_url?: string;
  return_url?: string; // 仅 PayIn 有
  subscribe_events?: string;
  status?: number;
  verify_status?: number; // 0:未测试; 1:通过; 2:失败
  last_verified_at?: string;
  updated_by?: number;
  created_at?: string;
  updated_at?: string;
}

export interface UpsertAccessWebhookReq {
  merchant_id: number;
  app_id?: number;
  notify_url: string;
  return_url?: string;
  subscribe_events?: string;
  status?: number;
}

export interface AccessMerchantProductInfo {
  id: number;
  merchant_id?: number;
  app_id?: number;
  method_code: string;
  country_code?: string;
  currency: string;
  min_amount?: string;
  max_amount?: string;
  daily_limit?: string;
  pay_info_enabled?: boolean; // 仅 PayIn 有
  api_version?: string; // 仅 PayIn 有
  status?: number;
  remark?: string;
  created_at?: string;
  updated_at?: string;
}

export interface UpsertAccessProductReq {
  id?: number;
  merchant_id: number;
  app_id?: number;
  method_code: string;
  country_code?: string;
  currency: string;
  min_amount?: string;
  max_amount?: string;
  daily_limit?: string;
  pay_info_enabled?: boolean;
  api_version?: string;
  status?: number;
  remark?: string;
}

export interface AccessFeeRuleInfo {
  id: number;
  rule_code: string;
  target_type?: number; // 1:全局; 2:行业; 3:分组; 4:商户; 5:应用
  target_value?: string;
  fee_scene?: number;
  method_code?: string;
  country_code?: string;
  currency?: string;
  channel_code?: string;
  tier_type?: number; // 仅 PayOut 有
  tier_min_amount?: string;
  tier_max_amount?: string;
  calc_mode?: number;
  rate?: string;
  fixed_fee?: string;
  min_fee?: string;
  max_fee?: string;
  fee_currency?: string;
  priority?: number;
  effective_at?: string;
  expired_at?: string;
  version?: number;
  status?: number;
  remark?: string;
  created_at?: string;
  updated_at?: string;
}

export interface UpsertAccessFeeRuleReq {
  id?: number;
  rule_code?: string;
  target_type: number;
  target_value?: string;
  fee_scene: number;
  method_code?: string;
  country_code?: string;
  currency?: string;
  channel_code?: string;
  tier_type?: number;
  tier_min_amount?: string;
  tier_max_amount?: string;
  calc_mode: number;
  rate?: string;
  fixed_fee?: string;
  min_fee?: string;
  max_fee?: string;
  fee_currency?: string;
  priority?: number;
  effective_at?: string;
  expired_at?: string;
  status?: number;
  remark?: string;
}

export interface PayoutMerchantPolicyInfo {
  id: number;
  merchant_id?: number;
  app_id?: number;
  currency?: string;
  deduct_mode?: number; // 1:外扣; 2:内扣
  balance_ratio_limit?: string;
  dup_check_interval_sec?: number;
  confirm_amount_threshold?: string;
  burst_window_sec?: number;
  burst_count_threshold?: number;
  burst_hold_active?: boolean;
  burst_released_at?: string;
  confirm_approvers?: string;
  confirm_remind_1_min?: number;
  confirm_remind_2_min?: number;
  confirm_timeout_min?: number;
  unclaimed_enabled?: boolean;
  api_version?: string;
  remark?: string;
  created_at?: string;
  updated_at?: string;
}

export interface UpsertPayoutPolicyReq {
  merchant_id: number;
  app_id?: number;
  currency?: string;
  deduct_mode?: number;
  balance_ratio_limit?: string;
  dup_check_interval_sec?: number;
  confirm_amount_threshold?: string;
  burst_window_sec?: number;
  burst_count_threshold?: number;
  release_burst_hold?: boolean;
  confirm_approvers?: string;
  confirm_remind_1_min?: number;
  confirm_remind_2_min?: number;
  confirm_timeout_min?: number;
  unclaimed_enabled?: boolean;
  api_version?: string;
  remark?: string;
}

export const adminApi = {
  getMe: () => http<AdminProfile>('/v1/me'),
  listCurrencies: (params?: { status?: number }) =>
    http<{ items?: CurrencyInfo[] }>('/v1/dictionaries/currencies', { query: params }),
  listAdapters: () => http<{ items?: AdapterMetadata[] }>('/v1/channels/adapters'),
  listChannels: (params?: { page?: number; page_size?: number; keyword?: string; status?: number }) =>
    http<{ total?: number; items?: ChannelInfo[] }>('/v1/channels', { query: params }),
  upsertChannel: (body: Record<string, unknown>) =>
    http<{ channel: ChannelInfo }>('/v1/channels', { method: 'POST', body }),
  listChannelAccounts: (params?: { channel_code?: string; status?: number }) =>
    http<{ items?: ChannelAccountInfo[] }>('/v1/channels/accounts', { query: params }),
  getChannelAccountSetup: (params: { account_code?: string; channel_code?: string }) =>
    http<ChannelAccountSetupResp>('/v1/channels/accounts/setup', { query: params }),
  saveChannelAccountSetup: (body: SaveChannelAccountSetupReq) =>
    http<{
      account?: ChannelAccountInfo;
      configured_secret_keys?: string[];
      products?: AccountSetupProductItem[];
      disabled_product_count?: number;
    }>('/v1/channels/accounts/setup', { method: 'POST', body }),
  listMerchants: (params?: ListMerchantsParams) =>
    http<{ total?: number; items?: MerchantInfo[] }>('/v1/merchants', {
      query: params as Record<string, string | number | boolean | undefined | null>,
    }),
  checkMerchantNo: (merchantNo: string) =>
    http<CheckMerchantNoResp>('/v1/merchants/check-no', { query: { merchant_no: merchantNo } }),
  createMerchant: (body: CreateMerchantReq) =>
    http<CreateMerchantResp>('/v1/merchants', { method: 'POST', body }),
  getMerchant: (id: number) => http<GetMerchantResp>(`/v1/merchants/${id}`),
  updateMerchant: (id: number, body: UpdateMerchantReq) =>
    http<{ merchant?: MerchantInfo }>(`/v1/merchants/${id}`, { method: 'PUT', body }),
  updateMerchantStatus: (id: number, body: UpdateMerchantStatusReq) =>
    http<{ before_status?: number; after_status?: number }>(`/v1/merchants/${id}/status`, {
      method: 'POST',
      body,
    }),
  updateMerchantPortalIP: (id: number, body: UpdateMerchantPortalIPReq) =>
    http<{ enable_ip_whitelist?: boolean; ip_whitelist?: string }>(
      `/v1/merchants/${id}/portal-ip-whitelist`,
      { method: 'PUT', body },
    ),
  bindReferrer: (id: number, body: BindReferrerReq) =>
    http<{ binding_id?: number }>(`/v1/merchants/${id}/referrers`, { method: 'POST', body }),
  listMerchantUsers: (id: number, params?: { status?: number }) =>
    http<{ items?: MerchantUserInfo[] }>(`/v1/merchants/${id}/users`, { query: params }),
  updateMerchantUserStatus: (
    merchantId: number,
    userId: number,
    body: { target_status: number; reason?: string },
  ) =>
    http<{ before_status?: number; after_status?: number }>(
      `/v1/merchants/${merchantId}/users/${userId}/status`,
      { method: 'POST', body },
    ),
  resetMerchantUserCredential: (
    merchantId: number,
    userId: number,
    kind: 'password' | 'funds-password' | 'ga',
    reason?: string,
  ) =>
    http<ResetMerchantUserCredentialResp>(
      `/v1/merchants/${merchantId}/users/${userId}/reset-${kind}`,
      { method: 'POST', body: reason ? { reason } : {} },
    ),
  listMerchantApps: (id: number, params?: { status?: number }) =>
    http<{ items?: MerchantAppInfo[] }>(`/v1/merchants/${id}/apps`, { query: params }),
  upsertMerchantApp: (id: number, body: UpsertMerchantAppReq) =>
    http<{ app?: MerchantAppInfo }>(`/v1/merchants/${id}/apps`, { method: 'POST', body }),
  listMerchantGroups: (params?: {
    page?: number;
    page_size?: number;
    status?: number;
    keyword?: string;
  }) =>
    http<{ total?: number; items?: MerchantGroupInfo[] }>('/v1/merchant-groups', { query: params }),
  createMerchantGroup: (body: {
    group_code: string;
    group_name: string;
    status?: number;
    remark?: string;
  }) => http<{ group?: MerchantGroupInfo }>('/v1/merchant-groups', { method: 'POST', body }),
  updateMerchantGroup: (
    id: number,
    body: { group_name: string; status: number; remark?: string },
  ) =>
    http<{ group?: MerchantGroupInfo }>(`/v1/merchant-groups/${id}`, { method: 'PUT', body }),

  // --- 字典、通道产品与多主体通道策略 ---
  listPaymentMethods: (params?: { status?: number; category?: string }) =>
    http<{ items?: PaymentMethodInfo[] }>('/v1/dictionaries/payment-methods', { query: params }),
  listChannelProducts: (params?: {
    channel_code?: string;
    account_code?: string;
    biz_type?: number;
    method_code?: string;
    country_code?: string;
    currency?: string;
    status?: number;
  }) => http<{ items?: ChannelProductInfo[] }>('/v1/channels/products', { query: params }),
  listChannelPolicies: (params?: {
    target_type?: number;
    target_id?: number;
    biz_type?: number;
    method_code?: string;
    currency?: string;
    channel_product_id?: number;
    status?: number;
  }) => http<{ items?: ChannelPolicyInfo[] }>('/v1/channels/policies', { query: params }),
  batchAssignChannelPolicies: (body: BatchAssignChannelPoliciesReq) =>
    http<{ assigned_count?: number; cleared_count?: number }>('/v1/channels/policies/batch', {
      method: 'POST',
      body,
    }),
  clearChannelPolicies: (body: ClearChannelPoliciesReq) =>
    http<{ cleared_count?: number }>('/v1/channels/policies/clear', { method: 'POST', body }),

  // --- 接入安全与收费（PayIn / PayOut 隔离） ---
  listAccessKeys: (
    scope: AccessScope,
    params?: { merchant_id?: number; app_id?: number; env?: number; status?: number },
  ) => http<{ items?: AccessMerchantKeyInfo[] }>(`/v1/access/${scope}/keys`, { query: params }),
  createAccessKey: (scope: AccessScope, body: CreateAccessKeyReq) =>
    http<CreateAccessKeyResp>(`/v1/access/${scope}/keys`, { method: 'POST', body }),
  updateAccessKeyStatus: (scope: AccessScope, id: number, target_status: number) =>
    http<{ key?: AccessMerchantKeyInfo }>(`/v1/access/${scope}/keys/${id}/status`, {
      method: 'POST',
      body: { target_status },
    }),

  listAccessIPs: (
    scope: AccessScope,
    params?: { merchant_id?: number; app_id?: number; status?: number },
  ) => http<{ items?: AccessMerchantIPInfo[] }>(`/v1/access/${scope}/ips`, { query: params }),
  upsertAccessIP: (scope: AccessScope, body: UpsertAccessIPReq) =>
    http<{ item?: AccessMerchantIPInfo }>(`/v1/access/${scope}/ips`, { method: 'POST', body }),
  deleteAccessIP: (scope: AccessScope, id: number) =>
    http<{ deleted?: boolean }>(`/v1/access/${scope}/ips/${id}`, { method: 'DELETE' }),

  listAccessWebhooks: (
    scope: AccessScope,
    params?: { merchant_id?: number; app_id?: number; status?: number },
  ) =>
    http<{ items?: AccessMerchantWebhookInfo[] }>(`/v1/access/${scope}/webhooks`, {
      query: params,
    }),
  upsertAccessWebhook: (scope: AccessScope, body: UpsertAccessWebhookReq) =>
    http<{ item?: AccessMerchantWebhookInfo }>(`/v1/access/${scope}/webhooks`, {
      method: 'POST',
      body,
    }),

  listAccessProducts: (
    scope: AccessScope,
    params?: {
      merchant_id?: number;
      app_id?: number;
      method_code?: string;
      country_code?: string;
      currency?: string;
      status?: number;
    },
  ) =>
    http<{ items?: AccessMerchantProductInfo[] }>(`/v1/access/${scope}/products`, {
      query: params,
    }),
  upsertAccessProduct: (scope: AccessScope, body: UpsertAccessProductReq) =>
    http<{ item?: AccessMerchantProductInfo }>(`/v1/access/${scope}/products`, {
      method: 'POST',
      body,
    }),

  listAccessFeeRules: (
    scope: AccessScope,
    params?: {
      target_type?: number;
      target_value?: string;
      fee_scene?: number;
      method_code?: string;
      country_code?: string;
      currency?: string;
      channel_code?: string;
      status?: number;
    },
  ) =>
    http<{ items?: AccessFeeRuleInfo[] }>(`/v1/access/${scope}/fee-rules`, { query: params }),
  upsertAccessFeeRule: (scope: AccessScope, body: UpsertAccessFeeRuleReq) =>
    http<{ item?: AccessFeeRuleInfo }>(`/v1/access/${scope}/fee-rules`, { method: 'POST', body }),

  listPayoutPolicies: (params?: { merchant_id?: number; app_id?: number; currency?: string }) =>
    http<{ items?: PayoutMerchantPolicyInfo[] }>('/v1/access/payout/policies', { query: params }),
  upsertPayoutPolicy: (body: UpsertPayoutPolicyReq) =>
    http<{ item?: PayoutMerchantPolicyInfo }>('/v1/access/payout/policies', {
      method: 'POST',
      body,
    }),
};
