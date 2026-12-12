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
    supports_preauth?: boolean;
    supports_partial_payin?: boolean;
    supports_overpaid?: boolean;
    supports_partial_payout?: boolean;
    supports_balance?: boolean;
    supports_reconcile?: boolean;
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
  sync_order_enabled?: boolean;
  sync_order_interval_sec?: number;
  sync_balance_enabled?: boolean;
  sync_balance_interval_sec?: number;
  created_at?: string;
}

export interface AccountSetupCostRuleItem {
  fee_scene: number;
  calc_mode?: number;
  rate?: string;
  fixed_fee?: string;
  min_fee?: string;
  max_fee?: string;
  fee_currency?: string;
  rule_code?: string;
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
  daily_limit?: string;
  fail_fixed_fee?: string;
  rebate_rate?: string;
  rebate_fixed_fee?: string;
  schedule_start_time?: string;
  schedule_end_time?: string;
  schedule_timezone?: string;
  remark?: string;
  cost_rules?: AccountSetupCostRuleItem[];
  sync_cost_rules?: boolean;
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
  sync_order_enabled?: boolean;
  sync_order_interval_sec?: number;
  sync_balance_enabled?: boolean;
  sync_balance_interval_sec?: number;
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

export interface MerchantCurrencyPermission {
  currency: string;
  payin_enabled: boolean;
  payout_enabled: boolean;
  withdraw_enabled: boolean;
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
  kyb_status?: number; // 0:未提交; 1:审核中; 2:已通过; 3:已驳回; 4:待复审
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
  currency_permissions?: MerchantCurrencyPermission[];
  groups?: MerchantGroupBrief[];
}

export interface MerchantBalanceItem {
  currency: string;
  available: string;
  advance: string;
  rolling_reserve: string;
  fixed_reserve: string;
  reserve_total: string;
  pending: string;
  frozen: string;
  status: number;
}

export interface MerchantCurrencyCapability extends MerchantCurrencyPermission {
  settle_cycle: string;
  rolling_reserve_enabled: boolean;
  rolling_reserve_rate: string;
  rolling_reserve_days: number;
  rolling_reserve_cap: string;
  fixed_reserve_target: string;
}

export interface MerchantOverviewItem {
  merchant: MerchantInfo;
  balances: MerchantBalanceItem[];
  currency_capabilities: MerchantCurrencyCapability[];
  payin_product_count: number;
  payout_product_count: number;
  exclusive_channel_count: number;
}

export interface MerchantOverviewSummary {
  total_count: number;
  merchant_count: number;
  agent_count: number;
  active_count: number;
  risk_count: number;
  observe_count: number;
  throttle_count: number;
  frozen_count: number;
  kyb_pending_count: number;
  kyb_rejected_count: number;
  first_pending_kyb_merchant_id: number;
  usd_available_total: string;
  usd_advance_total: string;
  usd_reserve_total: string;
  usd_pool_ready: boolean;
}

export interface ListMerchantsOverviewResp {
  total: number;
  items: MerchantOverviewItem[];
  summary: MerchantOverviewSummary;
  degraded_sources: string[];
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
  remark?: string;
  created_at?: string;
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
  direct_only?: boolean;
  exclude_referrer?: boolean;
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
  currency_permissions?: MerchantCurrencyPermission[];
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
  currency_permissions?: MerchantCurrencyPermission[];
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
  currency_permissions?: MerchantCurrencyPermission[];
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
  daily_limit?: string;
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

export interface RouteRuleTargetInfo {
  id?: number;
  channel_product_id: number;
  channel_account_id?: number;
  channel_code?: string;
  weight?: number;
  sort?: number;
  status?: number;
}

export interface RouteRuleInfo {
  id: number;
  rule_code: string;
  rule_name: string;
  policy_id?: number;
  biz_type: number; // 1:代收; 2:代付
  target_type: number; // 1:全局; 2:商户组; 3:指定商户; 4:应用
  target_id?: number;
  method_code?: string;
  country_code?: string;
  currency?: string;
  mcc?: string;
  card_bin_prefix?: string;
  min_amount?: string;
  max_amount?: string;
  strategy: number; // 1..8
  enable_failover?: boolean;
  custom_cb_rate?: string;
  consec_switch_cnt?: number;
  priority?: number;
  status: number; // 1:启用; 2:禁用
  remark?: string;
  targets?: RouteRuleTargetInfo[];
  created_at?: string;
}

export interface UpsertRouteRulePayload {
  rule_code: string;
  rule_name: string;
  policy_id?: number;
  biz_type: number;
  target_type: number;
  target_id?: number;
  method_code?: string;
  country_code?: string;
  currency?: string;
  mcc?: string;
  card_bin_prefix?: string;
  min_amount?: string;
  max_amount?: string;
  strategy: number;
  enable_failover: boolean;
  custom_cb_rate?: string;
  consec_switch_cnt?: number;
  priority: number;
  status: number;
  remark?: string;
  targets: RouteRuleTargetInfo[];
}

export interface RoutePolicyRuleItem {
  rule_code?: string;
  rule_name?: string;
  method_code: string;
  min_amount?: string;
  max_amount?: string;
  strategy: number;
  custom_cb_rate?: string;
  consec_switch_cnt?: number;
  priority?: number;
  status?: number;
  targets: RouteRuleTargetInfo[];
}

export interface RoutePolicyInfo {
  id: number;
  policy_code: string;
  policy_name: string;
  biz_type: number; // 1:代收; 2:代付
  currency: string;
  is_default: boolean;
  check_product_scope?: boolean;
  skip_open_cb: boolean;
  skip_limit_exceeded: boolean;
  skip_off_hours: boolean;
  skip_low_balance: boolean;
  prefer_drain_payout?: boolean;
  auto_failover: boolean;
  max_failover_retries: number;
  status: number;
  description?: string;
  rules?: RouteRuleInfo[];
  updated_at?: string;
}

export interface UpsertRoutePolicyPayload {
  policy_code?: string;
  policy_name: string;
  biz_type: number;
  currency: string;
  is_default: boolean;
  check_product_scope: boolean;
  skip_open_cb: boolean;
  skip_limit_exceeded: boolean;
  skip_off_hours: boolean;
  skip_low_balance: boolean;
  prefer_drain_payout: boolean;
  auto_failover: boolean;
  max_failover_retries: number;
  status: number;
  description?: string;
  rules: RoutePolicyRuleItem[];
}

export interface RoutePolicyBindingInfo {
  id: number;
  group_id: number;
  biz_type: number;
  currency: string;
  policy_id: number;
  policy_code?: string;
  policy_name?: string;
  priority?: number;
  status: number;
}

export interface SaveGroupRouteBindingsPayload {
  group_id: number;
  biz_type: number;
  currency: string;
  policy_id: number;
  priority?: number;
}

export interface RouteCandidateInfo {
  channel_code: string;
  account_code: string;
  adapter_code?: string;
  callback_domain?: string;
  return_domain?: string;
  support_partial_auto_refund?: boolean;
  allow_failover?: boolean;
  minor_unit?: number;
  product_id?: number;
  product_code?: string;
  product_name?: string;
  policy_scope?: string;
  drain_priority?: boolean;
  max_failover_retries?: number;
  matched_policy_code?: string;
  matched_rule_code?: string;
}

export interface RouteTraceCandidateInfo {
  product_id: number;
  product_code: string;
  product_name: string;
  channel_code: string;
  account_code: string;
  passed: boolean;
  reason: string;
  detail?: string;
}

export interface RouteTraceStepInfo {
  step: number;
  title: string;
  summary: string;
  candidates?: RouteTraceCandidateInfo[];
}

export interface SimulateRoutePayload {
  biz_type: number;
  merchant_id?: number;
  group_ids?: number[];
  method_code?: string;
  country_code?: string;
  currency: string;
  amount: string;
  sim_time?: string;
  card_bin?: string;
}

export interface SimulateRouteResp {
  hit_source: string;
  hit_policy_code?: string;
  hit_policy_name?: string;
  hit_rule_code?: string;
  hit_rule_name?: string;
  dispatch_strategy: number;
  auto_failover: boolean;
  max_failover_retries: number;
  candidates?: RouteCandidateInfo[];
  trace_steps?: RouteTraceStepInfo[];
}

export type CircuitState = 'CLOSED' | 'HALF_OPEN' | 'OPEN';

export interface SaveGlobalCircuitConfigPayload {
  window_minutes: number;
  min_samples: number;
  min_success_rate: string;
  max_consec_failures: number;
  timeout_threshold_ms: number;
  cooldown_seconds: number;
  half_open_probes: number;
  recover_rate: string;
}

export interface GlobalCircuitConfig extends SaveGlobalCircuitConfigPayload {
  updated_at?: string;
}

export interface CircuitMonitorItem {
  biz_type: number;
  channel_code: string;
  channel_name?: string;
  adapter_code: string;
  channel_account_id: number;
  account_code: string;
  account_name?: string;
  mid?: string;
  account_status?: number;
  method_code: string;
  currency: string;
  product_count?: number;
  state: CircuitState;
  success_rate: string;
  sample_count?: number;
  consec_fails?: number;
  avg_latency_ms?: number;
  cooldown_left_sec?: number;
  half_open_done?: number;
  half_open_total?: number;
  last_event?: string;
  updated_at?: string;
  matched_rule_code?: string;
  matched_rule_name?: string;
  daily_used_pct?: string;
  has_daily_limit?: boolean;
}

export interface ListCircuitStatesResp {
  items: CircuitMonitorItem[];
  total_count: number;
  closed_count: number;
  half_open_count: number;
  open_count: number;
  weighted_success_rate: string;
  global_config: GlobalCircuitConfig;
}

export interface SetCircuitStatePayload {
  biz_type: number;
  channel_code: string;
  channel_account_id: number;
  method_code: string;
  currency: string;
  target_state: CircuitState;
  recover_account_status?: boolean;
  reason?: string;
}

export interface SetCircuitStateResp {
  previous_state: CircuitState;
  current_state: CircuitState;
}

export interface CircuitRuleInfo {
  id: number;
  rule_code: string;
  rule_name: string;
  biz_type: number; // 0:通用; 1:代收; 2:代付
  channel_code?: string; // 空串表示全局默认规则
  channel_account_id?: number; // 0表示通道级
  window_seconds: number;
  min_requests: number;
  min_success_rate: string; // 0~1 小数字符串
  max_consec_fails?: number;
  max_avg_latency_ms?: number;
  timeout_threshold_ms?: number;
  recover_rate?: string;
  trigger_mode: number; // 1:任一启用阈值满足; 2:全部满足
  action_type: number; // 1:全量熔断; 2:降权; 3:仅告警
  degrade_weight?: number;
  cooldown_seconds: number;
  half_open_probes: number;
  auto_recover?: boolean;
  notify_enabled?: boolean;
  status: number; // 1:启用; 2:禁用
  remark?: string;
  created_at?: string;
}

export interface UpsertCircuitRulePayload {
  rule_code: string;
  rule_name: string;
  biz_type: number;
  channel_code?: string;
  channel_account_id?: number;
  window_seconds: number;
  min_requests: number;
  min_success_rate: string;
  max_consec_fails?: number;
  max_avg_latency_ms?: number;
  timeout_threshold_ms?: number;
  recover_rate?: string;
  trigger_mode: number;
  action_type: number;
  degrade_weight?: number;
  cooldown_seconds: number;
  half_open_probes: number;
  auto_recover: boolean;
  notify_enabled: boolean;
  status: number;
  remark?: string;
}

export interface ResetCircuitStatePayload {
  biz_type: number;
  channel_code?: string;
  channel_account_id?: number;
  method_code?: string;
  currency?: string;
  recover_account_status: boolean;
  reason?: string;
}

export interface ResetCircuitStateResp {
  previous_state?: string;
  current_state?: string;
}

export interface ChannelScheduleInfo {
  id: number;
  schedule_code: string;
  schedule_name: string;
  scope_type: number; // 1:通道; 2:MID账号; 3:通道产品; 4:路由规则
  scope_id: number;
  action_type: number; // 1:窗口内停用跳过; 2:窗口内降权; 3:仅窗口内生效
  target_weight?: number;
  schedule_type: number; // 1:每日; 2:每周; 3:一次性
  timezone?: string;
  weekdays?: string;
  start_time?: string;
  end_time?: string;
  start_at?: string;
  end_at?: string;
  status: number; // 1:启用; 2:停用
  remark?: string;
  created_at?: string;
}

export interface UpsertChannelSchedulePayload {
  schedule_code: string;
  schedule_name: string;
  scope_type: number;
  scope_id: number;
  action_type: number;
  target_weight?: number;
  schedule_type: number;
  timezone?: string;
  weekdays?: string;
  start_time?: string;
  end_time?: string;
  start_at?: string;
  end_at?: string;
  status: number;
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

// --- 财务与账务清结算（3A 账户/策略/流水/台账 + 3B 资金运营） ---

export interface FinanceAccountInfo {
  id: number;
  account_no: string;
  owner_type: number; // 1:商户; 2:代理; 3:平台; 4:介绍人
  owner_id: number;
  account_sub_type: string;
  currency: string;
  available_balance: string;
  pending_balance: string;
  frozen_balance: string;
  rolling_reserve_balance: string;
  fixed_reserve_balance: string;
  advance_balance: string;
  status: number; // 1:正常; 2:冻结出金/只进不出; 3:全冻结; 4:已销户
  created_at?: string;
  updated_at?: string;
}

export interface EnsureFinanceAccountReq {
  owner_type: number;
  owner_id: number;
  currency: string;
  account_sub_type?: string;
}

export interface UpdateFinanceAccountStatusReq {
  status: number;
  remark?: string;
}

export interface FinanceAccountPolicyInfo {
  id: number;
  account_id: number;
  owner_type: number;
  owner_id: number;
  currency: string;
  settle_cycle_type: number; // 1:D+N自然日; 2:T+N工作日; 3:实时T+0
  settle_days: number;
  settle_time: string;
  settle_timezone: string;
  rolling_reserve_enabled: boolean;
  rolling_reserve_rate: string;
  rolling_reserve_days: number;
  rolling_reserve_cap: string;
  fixed_reserve_target: string;
  fixed_reserve_auto_fill: boolean;
  advance_enabled: boolean;
  advance_limit: string;
  advance_auto_repay: boolean;
  warn_balance: string;
  withdraw_fee_type: number; // 1:单笔固定; 2:比例; 3:比例+固定
  withdraw_fee_rate: string;
  withdraw_fee_fixed: string;
  withdraw_fx_markup: string;
  remark?: string;
  created_at?: string;
  updated_at?: string;
}

export interface UpsertFinanceAccountPolicyReq {
  settle_cycle_type: number;
  settle_days: number;
  settle_time: string;
  settle_timezone: string;
  rolling_reserve_enabled: boolean;
  rolling_reserve_rate?: string;
  rolling_reserve_days?: number;
  rolling_reserve_cap?: string;
  fixed_reserve_target?: string;
  fixed_reserve_auto_fill: boolean;
  advance_enabled: boolean;
  advance_limit?: string;
  advance_auto_repay: boolean;
  warn_balance?: string;
  withdraw_fee_type: number;
  withdraw_fee_rate?: string;
  withdraw_fee_fixed?: string;
  withdraw_fx_markup?: string;
  remark?: string;
}

export interface LedgerEntryInfo {
  id: number;
  entry_no: string;
  journal_no: string;
  account_id: number;
  owner_type: number;
  owner_id: number;
  currency: string;
  pool_type: number; // 1:可用; 2:待结算; 3:冻结; 4:滚保; 5:定额保; 6:已预支
  direction: number; // 1:增加; 2:减少
  biz_type: string;
  biz_no: string;
  amount: string;
  balance_before: string;
  balance_after: string;
  remark?: string;
  created_at?: string;
}

export interface FreezeRecordInfo {
  id: number;
  freeze_no: string;
  account_id: number;
  owner_type: number;
  owner_id: number;
  currency: string;
  freeze_type: number; // 1:代付; 2:拒付; 3:退款; 4:风控/人工
  biz_no: string;
  freeze_amount: string;
  unfrozen_amount: string;
  deducted_amount: string;
  remain_amount: string;
  status: number; // 1:冻结中; 2:部分处理; 3:已全部解冻; 4:已全部扣减; 5:混合完结
  freeze_journal_no: string;
  reason?: string;
  operator_type: number;
  operator_id: number;
  created_at?: string;
  updated_at?: string;
}

export interface PendingItemInfo {
  id: number;
  item_no: string;
  account_id: number;
  merchant_id: number;
  currency: string;
  biz_type: string;
  biz_no: string;
  amount: string;
  settled_amount: string;
  settle_at?: string;
  settled_at?: string;
  hold_journal_no: string;
  settle_journal_no?: string;
  status: number; // 1:待结算; 2:已结算; 3:已冲销; 4:暂停结算
  remark?: string;
  created_at?: string;
}

export interface ReserveRecordInfo {
  id: number;
  reserve_no: string;
  account_id: number;
  merchant_id: number;
  currency: string;
  reserve_type: number; // 1:滚动保证金; 2:定额保证金
  source_type: number; // 1:交易计提; 2:可用转入; 3:线下存入; 4:结算缺口补足
  biz_no: string;
  amount: string;
  released_amount: string;
  deducted_amount: string;
  remain_amount: string;
  release_at?: string;
  released_at?: string;
  status: number; // 1:锁定中; 2:部分释放; 3:已全部释放; 4:已扣抵完结; 5:暂停释放
  hold_journal_no: string;
  release_journal_no?: string;
  operator_id: number;
  remark?: string;
  created_at?: string;
}

export interface AdvanceRecordInfo {
  id: number;
  advance_no: string;
  account_id: number;
  owner_type: number;
  owner_id: number;
  currency: string;
  advance_type: number; // 1:人工预支发放; 2:代付自动透支
  biz_no: string;
  principal_amount: string;
  fee_amount: string;
  repaid_amount: string;
  remain_amount: string;
  due_at?: string;
  repaid_at?: string;
  status: number; // 1:待归还; 2:部分归还; 3:已结清; 4:已核销
  grant_journal_no: string;
  operator_id: number;
  remark?: string;
  created_at?: string;
}

export interface PendingDeductInfo {
  id: number;
  deduct_no: string;
  account_id: number;
  merchant_id: number;
  currency: string;
  source_type: number; // 1:退款本金; 2:退款费; 3:预拒付费; 4:拒付本金; 5:拒付费; 6:转争议补扣费; 7:其他
  biz_no: string;
  total_amount: string;
  deducted_amount: string;
  remain_amount: string;
  status: number; // 1:待扣; 2:扣款中; 3:部分已扣; 4:已全部扣款; 5:已撤销/核销
  last_journal_no?: string;
  last_fail_reason?: string;
  deducted_at?: string;
  created_at?: string;
}

export interface DepositOrderInfo {
  id: number;
  deposit_no: string;
  account_id: number;
  merchant_id: number;
  merchant_no: string;
  origin_currency: string;
  origin_amount: string;
  target_currency: string;
  fx_rate: string;
  credit_amount: string;
  merchant_voucher?: string;
  platform_voucher?: string;
  status: number; // 1:待财务审核; 2:已入账; 3:已驳回; 4:已取消
  source_channel: number;
  ext_request_id?: string;
  journal_no?: string;
  reject_reason?: string;
  applicant_id: number;
  reviewer_id: number;
  reviewed_at?: string;
  completed_at?: string;
  remark?: string;
  created_at?: string;
  updated_at?: string;
}

export interface CreateDepositOrderReq {
  merchant_id: number;
  merchant_no?: string;
  origin_currency: string;
  origin_amount: string;
  target_currency: string;
  fx_rate?: string;
  merchant_voucher?: string;
  source_channel?: number;
  ext_request_id?: string;
  remark?: string;
}

export interface ReviewDepositOrderReq {
  action: number; // 1:通过并入账; 2:驳回; 3:取消
  platform_voucher?: string;
  reject_reason?: string;
  remark?: string;
}

export interface WithdrawOrderInfo {
  id: number;
  withdraw_no: string;
  account_id: number;
  merchant_id: number;
  merchant_no: string;
  currency: string;
  apply_amount: string;
  fee_amount: string;
  payout_currency: string;
  base_fx_rate: string;
  fx_markup_rate: string;
  fx_rate: string;
  payout_amount: string;
  wallet_address: string;
  wallet_network?: string;
  is_first_test: boolean;
  source_channel: number;
  ext_request_id?: string;
  status: number; // 1:待审核; 2:审核通过待打款; 3:已完成; 4:已拒绝; 5:已取消
  freeze_no?: string;
  journal_no?: string;
  transfer_voucher?: string;
  tx_hash?: string;
  reject_reason?: string;
  applicant_id: number;
  reviewer_id: number;
  reviewed_at?: string;
  payer_id: number;
  completed_at?: string;
  remark?: string;
  created_at?: string;
  updated_at?: string;
}

export interface CreateWithdrawOrderReq {
  merchant_id: number;
  merchant_no?: string;
  currency: string;
  apply_amount: string;
  payout_currency?: string;
  base_fx_rate?: string;
  fx_markup_rate?: string;
  fx_rate?: string;
  fee_amount?: string;
  wallet_address: string;
  wallet_network?: string;
  is_first_test?: boolean;
  source_channel?: number;
  ext_request_id?: string;
  remark?: string;
}

export interface ReviewWithdrawOrderReq {
  approved: boolean;
  fx_rate?: string;
  fee_amount?: string;
  reject_reason?: string;
  remark?: string;
}

export interface CompleteWithdrawOrderReq {
  transfer_voucher?: string;
  tx_hash?: string;
  remark?: string;
}

export interface AdjustOrderInfo {
  id: number;
  adjust_no: string;
  account_id: number;
  owner_type: number;
  owner_id: number;
  currency: string;
  pool_type: number;
  direction: number; // 1:调增; 2:调减
  adjust_type: number; // 1:线下充值; 2:差错调账; 3:定额保划转/释放; 4:预支发放/核销; 5:费用补扣/退费
  amount: string;
  status: number; // 1:待审核; 2:已通过并入账; 3:已驳回; 4:已撤回
  source_channel: number;
  ext_request_id?: string;
  journal_no?: string;
  reason: string;
  attachments?: string;
  applicant_id: number;
  reviewer_id: number;
  reviewed_at?: string;
  reject_reason?: string;
  created_at?: string;
  updated_at?: string;
}

export interface CreateAdjustOrderReq {
  account_id: number;
  pool_type: number;
  direction: number;
  adjust_type: number;
  amount: string;
  reason: string;
  attachments?: string;
  source_channel?: number;
  ext_request_id?: string;
}

export interface ReviewAdjustOrderReq {
  action: number; // 1:通过并入账; 2:驳回; 3:发起人撤回
  reject_reason?: string;
}

export interface OperateFixedReserveReq {
  idempotency_key: string;
  account_id: number;
  action: number; // 1:划转锁定; 2:释放
  amount: string;
  remark?: string;
}

export interface OperateFixedReserveResp {
  journal_no: string;
  reserve_no: string;
  account?: FinanceAccountInfo;
}

export interface GrantAdvanceReq {
  idempotency_key: string;
  account_id: number;
  amount: string;
  due_at?: string;
  remark?: string;
}

export interface GrantAdvanceResp {
  journal_no: string;
  advance_no: string;
  account?: FinanceAccountInfo;
}

export interface OperateManualFreezeReq {
  idempotency_key: string;
  account_id: number;
  action: number; // 1:冻结; 2:解冻
  amount: string;
  freeze_no?: string;
  reason: string;
}

export interface OperateManualFreezeResp {
  journal_no: string;
  freeze_no: string;
  account?: FinanceAccountInfo;
}

export interface TransferMerchantBalanceReq {
  idempotency_key: string;
  from_merchant_id: number;
  to_merchant_id: number;
  currency: string;
  amount: string;
  remark?: string;
}

export interface TransferMerchantBalanceResp {
  journal_no: string;
  from_account?: FinanceAccountInfo;
  to_account?: FinanceAccountInfo;
}

// --- 财务与清结算（3C 节假日、返佣规则/方案/结算单与三方对账） ---

export interface HolidayInfo {
  id: number;
  country_code: string;
  calendar_date: string;
  day_type: number; // 1:休市/节假日; 2:调休工作日
  name: string;
  created_at?: string;
}

export interface UpsertHolidayReq {
  country_code: string;
  calendar_date: string;
  day_type: number;
  name: string;
}

export interface SyncHolidaysReq {
  country_code: string;
  year: number;
  overwrite?: boolean;
  include_regional?: boolean;
}

export interface SyncHolidaysResp {
  fetched_count?: number;
  inserted_count?: number;
  updated_count?: number;
  skipped_count?: number;
  items?: HolidayInfo[];
}

export interface ImportHolidayItem {
  country_code?: string;
  calendar_date: string;
  day_type?: number; // 1:休市/法定节假日; 2:调休工作日
  name?: string;
}

export interface ImportHolidaysReq {
  country_code?: string;
  year?: number;
  overwrite?: boolean;
  items: ImportHolidayItem[];
}

export interface ImportHolidaysResp {
  total_count?: number;
  inserted_count?: number;
  updated_count?: number;
  skipped_count?: number;
  items?: HolidayInfo[];
}

export interface LedgerJournalInfo {
  id: number;
  journal_no: string;
  biz_type: string;
  biz_no: string;
  sub_seq: number;
  merchant_id: number;
  currency: string;
  total_amount: string;
  status: number;
  operator_type: number;
  operator_id: number;
  remark?: string;
  posted_at?: string;
  created_at?: string;
}

export interface GetLedgerJournalResp {
  journal?: LedgerJournalInfo;
  entries?: LedgerEntryInfo[];
  balanced?: boolean;
  credit_total?: string;
  debit_total?: string;
  net_custody_sum?: string;
}

export interface CurrencyTrialBalanceItem {
  currency: string;
  account_count: number;
  merchant_available: string;
  merchant_pending: string;
  merchant_frozen: string;
  merchant_rolling_reserve: string;
  merchant_fixed_reserve: string;
  merchant_advance: string;
  platform_clearing: string;
  platform_fee: string;
  platform_advance: string;
  platform_comm_payable: string;
  net_custody_sum: string;
  balanced: boolean;
}

export interface CheckLedgerTrialBalanceResp {
  checked_at?: string;
  all_balanced?: boolean;
  items?: CurrencyTrialBalanceItem[];
}

export interface BusinessDateStepInfo {
  date: string;
  is_workday: boolean;
  reason: string;
}

export interface SimulateBusinessDateResp {
  country_code?: string;
  base_date?: string;
  days?: number;
  settle_date?: string;
  skipped_days?: number;
  steps?: BusinessDateStepInfo[];
}

export interface CommissionRuleInfo {
  id: number;
  rule_code: string;
  beneficiary_type: number; // 1:代理; 2:介绍人
  beneficiary_id: number;
  merchant_id: number;
  biz_type: number; // 1:代收; 2:代付
  method_code: string;
  country_code: string;
  currency: string;
  calc_mode: number; // 1:底价差价; 2:比例+固定; 3:毛利分成
  base_fee_rate: string;
  base_fixed_fee: string;
  comm_rate: string;
  comm_fixed_amount: string;
  min_comm_amount: string;
  max_comm_amount: string;
  priority: number;
  effective_at?: string;
  expire_at?: string;
  status: number; // 1:启用; 2:停用
  remark?: string;
  created_by: number;
  updated_by: number;
  created_at?: string;
  updated_at?: string;
}

export interface UpsertCommissionRuleReq {
  id?: number;
  rule_code?: string;
  beneficiary_type: number;
  beneficiary_id: number;
  merchant_id?: number;
  biz_type: number;
  method_code?: string;
  country_code?: string;
  currency: string;
  calc_mode: number;
  base_fee_rate?: string;
  base_fixed_fee?: string;
  comm_rate?: string;
  comm_fixed_amount?: string;
  min_comm_amount?: string;
  max_comm_amount?: string;
  priority?: number;
  effective_at?: string;
  expire_at?: string;
  status?: number;
  remark?: string;
}

export interface CommissionPlanInfo {
  id: number;
  plan_code: string;
  beneficiary_type: number;
  beneficiary_id: number;
  currency: string;
  settle_cycle: number; // 1:实时; 2:日结; 3:周结; 4:双周结; 5:月结
  settle_day: number;
  settle_time: string;
  settle_timezone: string;
  holiday_defer: boolean;
  grace_days: number;
  min_payout_amount: string;
  deduct_refund: boolean;
  deduct_dispute: boolean;
  payout_mode: number; // 1:入托管可用余额; 2:财务线下/USDT打款
  auto_approve: boolean;
  payout_currency?: string;
  payout_target_info?: string;
  status: number;
  remark?: string;
  updated_by: number;
  created_at?: string;
  updated_at?: string;
}

export interface UpsertCommissionPlanReq {
  id?: number;
  plan_code?: string;
  beneficiary_type: number;
  beneficiary_id: number;
  currency: string;
  settle_cycle: number;
  settle_day: number;
  settle_time: string;
  settle_timezone: string;
  holiday_defer: boolean;
  grace_days: number;
  min_payout_amount?: string;
  deduct_refund: boolean;
  deduct_dispute: boolean;
  payout_mode: number;
  auto_approve: boolean;
  payout_currency?: string;
  payout_target_info?: string;
  status?: number;
  remark?: string;
}

export interface CommissionRecordInfo {
  id: number;
  commission_no: string;
  beneficiary_type: number;
  agent_id: number;
  merchant_id: number;
  biz_type: string;
  biz_no: string;
  entry_type: number;
  method_code: string;
  calc_mode: number;
  rule_id: number;
  currency: string;
  order_amount: string;
  merchant_fee: string;
  base_fee_amount: string;
  commission_rate: string;
  comm_fixed_amount: string;
  commission_amount: string;
  status: number; // 1:待结算; 2:已锁定入单; 3:已结算发放; 4:已作废
  statement_no?: string;
  journal_no?: string;
  settled_at?: string;
  created_at?: string;
}

export interface CommissionStatementInfo {
  id: number;
  statement_no: string;
  plan_id: number;
  beneficiary_type: number;
  beneficiary_id: number;
  settle_cycle: number;
  period_key: string;
  period_start_at?: string;
  period_end_at?: string;
  currency: string;
  trade_count: number;
  clawback_count: number;
  carry_over_in_amount: string;
  gross_comm_amount: string;
  clawback_amount: string;
  manual_adjust_amount: string;
  net_payable_amount: string;
  min_payout_threshold: string;
  carry_over_out_amount: string;
  payout_mode: number;
  payout_currency?: string;
  fx_rate: string;
  payout_amount: string;
  payout_target_info?: string;
  voucher_url?: string;
  journal_no?: string;
  status: number; // 1:待复核; 2:已通过待打款; 3:已发放完结; 4:未达门槛滚存; 5:已驳回
  reviewer_id: number;
  reviewed_at?: string;
  paid_by: number;
  paid_at?: string;
  remark?: string;
  created_at?: string;
  updated_at?: string;
}

export interface GenerateCommissionStatementReq {
  beneficiary_type: number;
  beneficiary_id: number;
  currency: string;
  period_key: string;
  period_start_at: string;
  period_end_at: string;
  carry_over_in_amount?: string;
  manual_adjust_amount?: string;
  remark?: string;
}

export interface ReviewCommissionStatementReq {
  action: number; // 1:通过; 2:驳回
  manual_adjust_amount?: string;
  remark?: string;
}

export interface PayCommissionStatementReq {
  payout_currency?: string;
  fx_rate?: string;
  voucher_url?: string;
  remark?: string;
}

export interface ReconcileBatchInfo {
  id: number;
  batch_no: string;
  channel_code: string;
  reconcile_date: string;
  biz_type: string;
  currency: string;
  local_count: number;
  local_amount: string;
  channel_count: number;
  channel_amount: string;
  channel_fee_amount: string;
  diff_count: number;
  status: number; // 1:对账中; 2:平账; 3:有差异; 4:差异已处理; 5:失败
  bill_file_key?: string;
  error_msg?: string;
  created_at?: string;
  updated_at?: string;
}

export interface CreateReconcileDiffInput {
  order_no?: string;
  channel_order_no?: string;
  diff_type: number;
  local_amount?: string;
  channel_amount?: string;
  local_status?: string;
  channel_status?: string;
  remark?: string;
}

export interface CreateReconcileBatchReq {
  channel_code: string;
  reconcile_date: string;
  biz_type: string;
  currency: string;
  local_count: number;
  local_amount?: string;
  channel_count: number;
  channel_amount?: string;
  channel_fee_amount?: string;
  bill_file_key?: string;
  diffs?: CreateReconcileDiffInput[];
}

export interface ReconcileDiffInfo {
  id: number;
  diff_no: string;
  batch_no: string;
  channel_code: string;
  reconcile_date: string;
  biz_type: string;
  currency: string;
  order_no?: string;
  channel_order_no?: string;
  diff_type: number;
  local_amount: string;
  channel_amount: string;
  local_status?: string;
  channel_status?: string;
  handle_status: number; // 1:待处理; 2:补单/调账中; 3:已平账; 4:挂账忽略
  adjust_no?: string;
  handler_id: number;
  handled_at?: string;
  remark?: string;
  created_at?: string;
  updated_at?: string;
}

export interface HandleReconcileDiffReq {
  handle_status: number; // 2:补单/调账中; 3:已平账; 4:挂账忽略
  adjust_no?: string;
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
  listMerchantsOverview: (params?: Omit<ListMerchantsParams, 'exclude_referrer'>) =>
    http<ListMerchantsOverviewResp>('/v1/merchants/overview', { query: params }),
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
  listReferrerBindings: (params?: { merchant_id?: number; referrer_id?: number; only_active?: boolean }) =>
    http<{ items?: ReferrerBindingInfo[] }>('/v1/merchants/referrers', { query: params }),
  bindReferrer: (id: number, body: BindReferrerReq) =>
    http<{ binding_id?: number }>(`/v1/merchants/${id}/referrers`, { method: 'POST', body }),
  unbindMerchantReferrer: (merchantId: number, bindingId: number, reason?: string) =>
    http<{ ok?: boolean }>(`/v1/merchants/${merchantId}/referrers/${bindingId}`, {
      method: 'DELETE',
      query: reason ? { reason } : undefined,
    }),
  listMerchantUsers: (id: number, params?: { status?: number }) =>
    http<{ items?: MerchantUserInfo[] }>(`/v1/merchants/${id}/users`, { query: params }),
  upsertMerchantUser: (id: number, body: { user_name: string; email?: string; password_plain: string }) =>
    http<{ user?: MerchantUserInfo }>(`/v1/merchants/${id}/users`, { method: 'POST', body }),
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

  // --- 财务与账务（3A 托管账户、策略、分录与五类台账） ---
  listFinanceAccounts: (params?: {
    page?: number;
    page_size?: number;
    owner_type?: number;
    owner_id?: number;
    currency?: string;
  }) => http<{ total?: number; items?: FinanceAccountInfo[] }>('/v1/finance/accounts', { query: params }),
  ensureFinanceAccount: (body: EnsureFinanceAccountReq) =>
    http<{ account?: FinanceAccountInfo }>('/v1/finance/accounts', { method: 'POST', body }),
  updateFinanceAccountStatus: (id: number, body: UpdateFinanceAccountStatusReq) =>
    http<{ account?: FinanceAccountInfo }>(`/v1/finance/accounts/${id}/status`, {
      method: 'POST',
      body,
    }),
  getFinanceAccountPolicy: (id: number) =>
    http<{ exists?: boolean; policy?: FinanceAccountPolicyInfo }>(`/v1/finance/accounts/${id}/policy`),
  upsertFinanceAccountPolicy: (id: number, body: UpsertFinanceAccountPolicyReq) =>
    http<{ policy?: FinanceAccountPolicyInfo }>(`/v1/finance/accounts/${id}/policy`, {
      method: 'PUT',
      body,
    }),
  listLedgerEntries: (params?: {
    page?: number;
    page_size?: number;
    account_id?: number;
    owner_type?: number;
    owner_id?: number;
    currency?: string;
    biz_type?: string;
    biz_no?: string;
  }) => http<{ total?: number; items?: LedgerEntryInfo[] }>('/v1/finance/entries', { query: params }),
  listFinanceFreezes: (params?: {
    page?: number;
    page_size?: number;
    account_id?: number;
    owner_type?: number;
    owner_id?: number;
    currency?: string;
    freeze_type?: number;
    status?: number;
    biz_no?: string;
  }) => http<{ total?: number; items?: FreezeRecordInfo[] }>('/v1/finance/freezes', { query: params }),
  listFinancePendingItems: (params?: {
    page?: number;
    page_size?: number;
    account_id?: number;
    merchant_id?: number;
    currency?: string;
    status?: number;
    biz_no?: string;
  }) => http<{ total?: number; items?: PendingItemInfo[] }>('/v1/finance/pending-items', { query: params }),
  listFinanceReserves: (params?: {
    page?: number;
    page_size?: number;
    account_id?: number;
    merchant_id?: number;
    currency?: string;
    reserve_type?: number;
    status?: number;
    biz_no?: string;
  }) => http<{ total?: number; items?: ReserveRecordInfo[] }>('/v1/finance/reserves', { query: params }),
  listFinanceAdvances: (params?: {
    page?: number;
    page_size?: number;
    account_id?: number;
    owner_type?: number;
    owner_id?: number;
    currency?: string;
    status?: number;
    biz_no?: string;
  }) => http<{ total?: number; items?: AdvanceRecordInfo[] }>('/v1/finance/advances', { query: params }),
  listFinancePendingDeducts: (params?: {
    page?: number;
    page_size?: number;
    account_id?: number;
    merchant_id?: number;
    currency?: string;
    source_type?: number;
    status?: number;
    biz_no?: string;
  }) => http<{ total?: number; items?: PendingDeductInfo[] }>('/v1/finance/pending-deducts', { query: params }),

  // --- 财务与账务（3B 内充、提现、人工调账与专项运营） ---
  listFinanceDeposits: (params?: {
    page?: number;
    page_size?: number;
    merchant_id?: number;
    target_currency?: string;
    status?: number;
    deposit_no?: string;
  }) => http<{ total?: number; items?: DepositOrderInfo[] }>('/v1/finance/deposits', { query: params }),
  createFinanceDeposit: (body: CreateDepositOrderReq) =>
    http<{ order?: DepositOrderInfo }>('/v1/finance/deposits', { method: 'POST', body }),
  reviewFinanceDeposit: (depositNo: string, body: ReviewDepositOrderReq) =>
    http<{ order?: DepositOrderInfo }>(`/v1/finance/deposits/${encodeURIComponent(depositNo)}/review`, {
      method: 'POST',
      body,
    }),
  listFinanceWithdraws: (params?: {
    page?: number;
    page_size?: number;
    merchant_id?: number;
    currency?: string;
    status?: number;
    withdraw_no?: string;
  }) => http<{ total?: number; items?: WithdrawOrderInfo[] }>('/v1/finance/withdraws', { query: params }),
  createFinanceWithdraw: (body: CreateWithdrawOrderReq) =>
    http<{ order?: WithdrawOrderInfo }>('/v1/finance/withdraws', { method: 'POST', body }),
  reviewFinanceWithdraw: (withdrawNo: string, body: ReviewWithdrawOrderReq) =>
    http<{ order?: WithdrawOrderInfo }>(`/v1/finance/withdraws/${encodeURIComponent(withdrawNo)}/review`, {
      method: 'POST',
      body,
    }),
  completeFinanceWithdraw: (withdrawNo: string, body: CompleteWithdrawOrderReq) =>
    http<{ order?: WithdrawOrderInfo }>(`/v1/finance/withdraws/${encodeURIComponent(withdrawNo)}/complete`, {
      method: 'POST',
      body,
    }),
  listFinanceAdjusts: (params?: {
    page?: number;
    page_size?: number;
    account_id?: number;
    owner_type?: number;
    owner_id?: number;
    currency?: string;
    status?: number;
    adjust_no?: string;
  }) => http<{ total?: number; items?: AdjustOrderInfo[] }>('/v1/finance/adjusts', { query: params }),
  createFinanceAdjust: (body: CreateAdjustOrderReq) =>
    http<{ order?: AdjustOrderInfo }>('/v1/finance/adjusts', { method: 'POST', body }),
  reviewFinanceAdjust: (adjustNo: string, body: ReviewAdjustOrderReq) =>
    http<{ order?: AdjustOrderInfo }>(`/v1/finance/adjusts/${encodeURIComponent(adjustNo)}/review`, {
      method: 'POST',
      body,
    }),
  operateFinanceFixedReserve: (body: OperateFixedReserveReq) =>
    http<OperateFixedReserveResp>('/v1/finance/reserves/operate', { method: 'POST', body }),
  grantFinanceAdvance: (body: GrantAdvanceReq) =>
    http<GrantAdvanceResp>('/v1/finance/advances/grant', { method: 'POST', body }),
  operateFinanceManualFreeze: (body: OperateManualFreezeReq) =>
    http<OperateManualFreezeResp>('/v1/finance/freezes/operate', { method: 'POST', body }),
  transferFinanceMerchantBalance: (body: TransferMerchantBalanceReq) =>
    http<TransferMerchantBalanceResp>('/v1/finance/transfers', { method: 'POST', body }),

  // --- 财务与清结算（3C 节假日、返佣规则/方案/结算单与三方对账） ---
  listFinanceHolidays: (params?: {
    page?: number;
    page_size?: number;
    country_code?: string;
    start_date?: string;
    end_date?: string;
    day_type?: number;
  }) => http<{ total?: number; items?: HolidayInfo[] }>('/v1/finance/holidays', { query: params }),
  upsertFinanceHoliday: (body: UpsertHolidayReq) =>
    http<{ holiday?: HolidayInfo }>('/v1/finance/holidays', { method: 'POST', body }),
  deleteFinanceHoliday: (id: number) =>
    http<{ deleted?: boolean }>(`/v1/finance/holidays/${id}`, { method: 'DELETE' }),
  syncFinanceHolidays: (body: SyncHolidaysReq) =>
    http<SyncHolidaysResp>('/v1/finance/holidays/sync', { method: 'POST', body }),
  importFinanceHolidays: (body: ImportHolidaysReq) =>
    http<ImportHolidaysResp>('/v1/finance/holidays/import', { method: 'POST', body }),
  simulateFinanceBusinessDate: (params: { country_code?: string; base_date?: string; days: number }) =>
    http<SimulateBusinessDateResp>('/v1/finance/holidays/simulate', { query: params }),
  getFinanceJournal: (journalNo: string) =>
    http<GetLedgerJournalResp>(`/v1/finance/journals/${encodeURIComponent(journalNo)}`),
  checkFinanceTrialBalance: (currency?: string) =>
    http<CheckLedgerTrialBalanceResp>('/v1/finance/trial-balance', {
      query: currency ? { currency } : undefined,
    }),
  operateFinancePendingItem: (itemNo: string, body: { action: 'release_now' | 'pause' | 'resume'; remark?: string }) =>
    http<{ item?: PendingItemInfo; journal_no?: string }>(
      `/v1/finance/pending-items/${encodeURIComponent(itemNo)}/operate`,
      { method: 'POST', body },
    ),
  operateFinanceReserveRecord: (
    reserveNo: string,
    body: { action: 'release_now' | 'pause' | 'resume'; remark?: string },
  ) =>
    http<{ record?: ReserveRecordInfo; journal_no?: string }>(
      `/v1/finance/reserves/${encodeURIComponent(reserveNo)}/operate`,
      { method: 'POST', body },
    ),
  operateFinancePendingDeduct: (
    deductNo: string,
    body: { action: 'collect_now' | 'write_off'; remark?: string },
  ) =>
    http<{ record?: PendingDeductInfo; collected_amount?: string; journal_no?: string }>(
      `/v1/finance/pending-deducts/${encodeURIComponent(deductNo)}/operate`,
      { method: 'POST', body },
    ),
  runFinancePendingDeductSweep: (limit?: number) =>
    http<{ processed_count?: number; failed_count?: number; total_collected_amount?: string }>(
      '/v1/finance/pending-deducts/sweep',
      { method: 'POST', body: { limit: limit ?? 100 } },
    ),
  runFinanceDueCommissionStatements: (body?: { as_of_date?: string; limit?: number }) =>
    http<{
      generated_count?: number;
      skipped_count?: number;
      failed_count?: number;
      statement_nos?: string[];
    }>('/v1/finance/commission-statements/run-due', { method: 'POST', body: body ?? {} }),

  listFinanceCommissionRules: (params?: {
    page?: number;
    page_size?: number;
    beneficiary_type?: number;
    beneficiary_id?: number;
    merchant_id?: number;
    biz_type?: number;
    currency?: string;
    status?: number;
  }) => http<{ total?: number; items?: CommissionRuleInfo[] }>('/v1/finance/commission-rules', { query: params }),
  upsertFinanceCommissionRule: (body: UpsertCommissionRuleReq) =>
    http<{ rule?: CommissionRuleInfo }>('/v1/finance/commission-rules', { method: 'POST', body }),

  listFinanceCommissionPlans: (params?: {
    page?: number;
    page_size?: number;
    beneficiary_type?: number;
    beneficiary_id?: number;
    currency?: string;
    settle_cycle?: number;
    status?: number;
  }) => http<{ total?: number; items?: CommissionPlanInfo[] }>('/v1/finance/commission-plans', { query: params }),
  upsertFinanceCommissionPlan: (body: UpsertCommissionPlanReq) =>
    http<{ plan?: CommissionPlanInfo }>('/v1/finance/commission-plans', { method: 'POST', body }),

  listFinanceCommissions: (params?: {
    page?: number;
    page_size?: number;
    beneficiary_type?: number;
    beneficiary_id?: number;
    merchant_id?: number;
    currency?: string;
    status?: number;
    statement_no?: string;
    biz_no?: string;
  }) => http<{ total?: number; items?: CommissionRecordInfo[] }>('/v1/finance/commissions', { query: params }),
  listFinanceCommissionStatements: (params?: {
    page?: number;
    page_size?: number;
    beneficiary_type?: number;
    beneficiary_id?: number;
    status?: number;
    period_key?: string;
    currency?: string;
    statement_no?: string;
  }) => http<{ total?: number; items?: CommissionStatementInfo[] }>('/v1/finance/commission-statements', { query: params }),
  generateFinanceCommissionStatement: (body: GenerateCommissionStatementReq) =>
    http<{ statement?: CommissionStatementInfo }>('/v1/finance/commission-statements/generate', {
      method: 'POST',
      body,
    }),
  reviewFinanceCommissionStatement: (statementNo: string, body: ReviewCommissionStatementReq) =>
    http<{ statement?: CommissionStatementInfo }>(
      `/v1/finance/commission-statements/${encodeURIComponent(statementNo)}/review`,
      { method: 'POST', body },
    ),
  payFinanceCommissionStatement: (statementNo: string, body: PayCommissionStatementReq) =>
    http<{ statement?: CommissionStatementInfo }>(
      `/v1/finance/commission-statements/${encodeURIComponent(statementNo)}/pay`,
      { method: 'POST', body },
    ),

  listFinanceReconcileBatches: (params?: {
    page?: number;
    page_size?: number;
    channel_code?: string;
    reconcile_date?: string;
    biz_type?: string;
    currency?: string;
    status?: number;
    batch_no?: string;
  }) => http<{ total?: number; items?: ReconcileBatchInfo[] }>('/v1/finance/reconcile/batches', { query: params }),
  createFinanceReconcileBatch: (body: CreateReconcileBatchReq) =>
    http<{ batch?: ReconcileBatchInfo; diffs?: ReconcileDiffInfo[] }>('/v1/finance/reconcile/batches', {
      method: 'POST',
      body,
    }),
  listFinanceReconcileDiffs: (params?: {
    page?: number;
    page_size?: number;
    batch_no?: string;
    channel_code?: string;
    reconcile_date?: string;
    diff_type?: number;
    handle_status?: number;
    order_no?: string;
  }) => http<{ total?: number; items?: ReconcileDiffInfo[] }>('/v1/finance/reconcile/diffs', { query: params }),
  handleFinanceReconcileDiff: (diffNo: string, body: HandleReconcileDiffReq) =>
    http<{ diff?: ReconcileDiffInfo }>(
      `/v1/finance/reconcile/diffs/${encodeURIComponent(diffNo)}/handle`,
      { method: 'POST', body },
    ),

  // ── 商户审计日志 ────────────────────────────────────────────────────────
  listMerchantLoginLogs: (params?: {
    page?: number;
    page_size?: number;
    merchant_id?: number;
    user_name?: string;
    ip?: string;
    code?: string;
    start_time?: string;
    end_time?: string;
  }) => http<{ total?: number; items?: MerchantLoginLogInfo[] }>('/v1/merchants/logs/login', { query: params }),

  listMerchantOperateLogs: (params?: {
    page?: number;
    page_size?: number;
    merchant_id?: number;
    operator?: number;
    permission_code?: string;
    ip?: string;
    code?: string;
    start_time?: string;
    end_time?: string;
  }) => http<{ total?: number; items?: MerchantOperateLogInfo[] }>('/v1/merchants/logs/operate', { query: params }),

  listMerchantStatusLogs: (params?: {
    page?: number;
    page_size?: number;
    merchant_id?: number;
    target_type?: number;
    field_name?: string;
    start_time?: string;
    end_time?: string;
  }) => http<{ total?: number; items?: MerchantStatusLogInfo[] }>('/v1/merchants/logs/status', { query: params }),

  // ── IM 机器人、群管理、商户群发与模板 ─────────────────────────────────────
  listIMBots: (params?: { im_platform?: number; status?: number }) =>
    http<{ items?: IMBotInfo[] }>('/v1/im/bots', { query: params }),
  upsertIMBot: (body: UpsertIMBotReq) =>
    http<{ bot?: IMBotInfo }>('/v1/im/bots', { method: 'POST', body }),

  listIMGroups: (params?: {
    page?: number;
    page_size?: number;
    group_type?: number;
    merchant_id?: number;
    status?: number;
  }) => http<{ total?: number; items?: IMGroupInfo[] }>('/v1/im/groups', { query: params }),
  upsertIMGroup: (body: UpsertIMGroupReq) =>
    http<{ group?: IMGroupInfo }>('/v1/im/groups', { method: 'POST', body }),

  sendIMMessage: (body: SendIMMessageReq) =>
    http<{ msg_no?: string; status?: number }>('/v1/im/messages/send', { method: 'POST', body }),
  broadcastIMMessage: (body: BroadcastIMMessageReq) =>
    http<BroadcastIMMessageResp>('/v1/im/messages/broadcast', { method: 'POST', body }),

  listIMMessageTasks: (params?: {
    page?: number;
    page_size?: number;
    group_id?: number;
    biz_ref_no?: string;
    status?: number;
    scene_code?: string;
  }) => http<{ total?: number; items?: IMMessageTaskInfo[] }>('/v1/im/messages', { query: params }),

  listIMCommandLogs: (params?: {
    page?: number;
    page_size?: number;
    group_id?: number;
    merchant_id?: number;
    command_type?: string;
  }) => http<{ total?: number; items?: IMCommandLogInfo[] }>('/v1/im/commands', { query: params }),

  listIMTemplates: (params?: {
    scene_code?: string;
    im_platform?: number;
    locale?: string;
    status?: number;
  }) => http<{ items?: IMTemplateInfo[] }>('/v1/im/templates', { query: params }),
  upsertIMTemplate: (body: UpsertIMTemplateReq) =>
    http<{ template?: IMTemplateInfo }>('/v1/im/templates', { method: 'POST', body }),

  // ── 商户治理（4C：KYB 合规审核 / 配置模板库 / 代收代付分离批量修改） ──────
  listMerchantKYBs: (params?: {
    page?: number;
    page_size?: number;
    merchant_id?: number;
    kyb_status?: number;
    reg_country?: string;
    keyword?: string;
  }) => http<{ total?: number; items?: MerchantKYBInfo[] }>('/v1/merchant-kybs', { query: params }),
  getMerchantKYB: (merchantId: number) =>
    http<{ exists?: boolean; kyb?: MerchantKYBInfo }>(`/v1/merchants/${merchantId}/kyb`),
  upsertMerchantKYB: (merchantId: number, body: UpsertMerchantKYBReq) =>
    http<{ kyb?: MerchantKYBInfo }>(`/v1/merchants/${merchantId}/kyb`, { method: 'PUT', body }),
  reviewMerchantKYB: (merchantId: number, body: ReviewMerchantKYBReq) =>
    http<{ kyb?: MerchantKYBInfo }>(`/v1/merchants/${merchantId}/kyb/review`, { method: 'POST', body }),

  listMerchantTemplates: (params?: {
    page?: number;
    page_size?: number;
    status?: number;
    keyword?: string;
  }) =>
    http<{ total?: number; items?: MerchantConfigTemplateInfo[] }>('/v1/merchant-templates', {
      query: params,
    }),
  upsertMerchantTemplate: (body: UpsertMerchantTemplateReq) =>
    http<{ template?: MerchantConfigTemplateInfo }>('/v1/merchant-templates', {
      method: 'POST',
      body,
    }),
  deleteMerchantTemplate: (id: number) =>
    http<{ deleted?: boolean }>(`/v1/merchant-templates/${id}`, { method: 'DELETE' }),
  useMerchantTemplate: (id: number) =>
    http<{ used_count?: number }>(`/v1/merchant-templates/${id}/use`, { method: 'POST' }),

  listMerchantBatchTasks: (params?: {
    page?: number;
    page_size?: number;
    biz_type?: number;
    status?: number;
    batch_no?: string;
  }) =>
    http<{ total?: number; items?: MerchantBatchTaskInfo[] }>('/v1/merchant-batch-tasks', {
      query: params,
    }),
  getMerchantBatchTask: (batchNo: string) =>
    http<{ task?: MerchantBatchTaskInfo; items?: MerchantBatchTaskItemInfo[] }>(
      `/v1/merchant-batch-tasks/${encodeURIComponent(batchNo)}`,
    ),
  createMerchantBatchTask: (body: CreateMerchantBatchTaskReq) =>
    http<{ task?: MerchantBatchTaskInfo; items?: MerchantBatchTaskItemInfo[] }>(
      '/v1/merchant-batch-tasks',
      { method: 'POST', body },
    ),
  reviewMerchantBatchTask: (batchNo: string, body: ReviewMerchantBatchTaskReq) =>
    http<{ task?: MerchantBatchTaskInfo; items?: MerchantBatchTaskItemInfo[] }>(
      `/v1/merchant-batch-tasks/${encodeURIComponent(batchNo)}/review`,
      { method: 'POST', body },
    ),

  // ── 通道测试（直连拨测 + 商户全链路测试 + 沙盒模拟回调） ───────────────
  refreshChannelBalance: (body: { channel_code?: string; account_code: string; currency?: string }) =>
    http<ChannelBalanceRefreshResp>('/v1/channels/balances/refresh', { method: 'POST', body }),
  testChannelPayin: (body: {
    channel_code?: string;
    account_code?: string;
    method_code: string;
    country_code?: string;
    currency: string;
    amount: string;
    order_no?: string;
    return_url?: string;
    notify_url?: string;
  }) => http<ChannelTestPayinResp>('/v1/channels/test/payin', { method: 'POST', body }),
  testChannelPayout: (body: {
    channel_code?: string;
    account_code?: string;
    method_code: string;
    country_code?: string;
    currency: string;
    amount: string;
    order_no?: string;
    bank_code?: string;
    account_no?: string;
    account_name?: string;
    notify_url?: string;
  }) => http<ChannelTestPayoutResp>('/v1/channels/test/payout', { method: 'POST', body }),
  testChannelQuery: (body: {
    biz_type: 1 | 2;
    channel_code?: string;
    account_code?: string;
    order_no?: string;
    channel_order_no?: string;
    currency?: string;
  }) => http<ChannelTestQueryResp>('/v1/channels/test/query', { method: 'POST', body }),
  testMerchantPayin: (body: {
    merchant_id: number;
    app_id?: number;
    method_code: string;
    country_code?: string;
    currency: string;
    amount: string;
    merchant_order_no?: string;
    subject?: string;
    payer_name?: string;
    payer_email?: string;
    payer_phone?: string;
    return_url?: string;
    notify_url?: string;
  }) => http<MerchantTestPayinResp>('/v1/channels/test/merchant-payin', { method: 'POST', body }),
  testMerchantPayout: (body: {
    merchant_id: number;
    app_id?: number;
    method_code: string;
    country_code?: string;
    currency: string;
    amount: string;
    merchant_order_no?: string;
    bank_code?: string;
    bank_name?: string;
    bank_branch?: string;
    account_no: string;
    account_name?: string;
    payee_type?: string;
    payee_email?: string;
    payee_phone?: string;
    swift_bic?: string;
    routing_no?: string;
    notify_url?: string;
    remark?: string;
  }) => http<MerchantTestPayoutResp>('/v1/channels/test/merchant-payout', { method: 'POST', body }),
  simulateSandboxCallback: (body: {
    biz_type: 1 | 2;
    order_no: string;
    standard_status: 'SUCCESS' | 'PARTIAL_SUCCESS' | 'FINAL_FAIL';
    success_amount?: string;
    fail_reason?: string;
  }) => http<SandboxCallbackResp>('/v1/channels/test/sandbox-callback', { method: 'POST', body }),
  syncPayinOrder: (orderNo: string) =>
    http<{ transitioned?: boolean; order?: PayinOrderInfo }>(
      `/v1/payin/orders/${encodeURIComponent(orderNo)}/sync`,
      { method: 'POST', body: {} },
    ),
  syncPayoutOrder: (orderNo: string) =>
    http<{ transitioned?: boolean; order?: PayoutOrderInfo }>(
      `/v1/payout/orders/${encodeURIComponent(orderNo)}/sync`,
      { method: 'POST', body: {} },
    ),

  // ── 通道运营治理（余额、成本、域名/代理池、映射字典、报文与审计日志） ─────
  listChannelBalances: (params?: {
    channel_code?: string;
    account_code?: string;
    currency?: string;
    only_low_balance?: boolean;
  }) => http<{ items?: ChannelBalanceInfo[] }>('/v1/channels/balances', { query: params }),
  updateChannelBalanceAlert: (body: UpdateChannelBalanceAlertReq) =>
    http<{ balance?: ChannelBalanceInfo }>('/v1/channels/balances/alert', {
      method: 'POST',
      body,
    }),

  listChannelCostRules: (params?: {
    channel_code?: string;
    channel_product_id?: number;
    biz_type?: number;
    fee_scene?: number;
    status?: number;
  }) => http<{ items?: ChannelCostRuleInfo[] }>('/v1/channels/cost-rules', { query: params }),
  upsertChannelCostRule: (body: UpsertChannelCostRuleReq) =>
    http<{ rule?: ChannelCostRuleInfo }>('/v1/channels/cost-rules', { method: 'POST', body }),
  deleteChannelCostRule: (code: string, reason?: string) =>
    http<{ deleted?: boolean }>(`/v1/channels/cost-rules/${encodeURIComponent(code)}`, {
      method: 'DELETE',
      query: reason ? { reason } : undefined,
    }),
  estimateChannelCost: (body: EstimateChannelCostReq) =>
    http<EstimateChannelCostResp>('/v1/channels/cost-rules/estimate', { method: 'POST', body }),

  listChannelDomains: (params?: {
    domain_type?: number;
    country_code?: string;
    status?: number;
  }) => http<{ items?: ChannelDomainInfo[] }>('/v1/channels/domains', { query: params }),
  upsertChannelDomain: (body: UpsertChannelDomainReq) =>
    http<{ domain?: ChannelDomainInfo }>('/v1/channels/domains', { method: 'POST', body }),

  listChannelProxies: (params?: { status?: number; proxy_type?: string }) =>
    http<{ items?: ChannelProxyInfo[] }>('/v1/channels/proxies', { query: params }),
  upsertChannelProxy: (body: UpsertChannelProxyReq) =>
    http<{ proxy?: ChannelProxyInfo }>('/v1/channels/proxies', { method: 'POST', body }),
  deleteChannelProxy: (name: string, reason?: string) =>
    http<{ deleted?: boolean }>(`/v1/channels/proxies/${encodeURIComponent(name)}`, {
      method: 'DELETE',
      query: reason ? { reason } : undefined,
    }),

  listChannelBanks: (params?: {
    country_code?: string;
    channel_code?: string;
    bank_code?: string;
    status?: number;
  }) => http<{ items?: ChannelBankInfo[] }>('/v1/channels/banks', { query: params }),
  upsertChannelBank: (body: UpsertChannelBankReq) =>
    http<{ bank?: ChannelBankInfo }>('/v1/channels/banks', { method: 'POST', body }),
  deleteChannelBank: (id: number) =>
    http<{ deleted?: boolean }>(`/v1/channels/banks/${id}`, { method: 'DELETE' }),

  listErrorMappings: (params?: {
    channel_code?: string;
    biz_type?: number;
    raw_code?: string;
  }) => http<{ items?: ChannelErrorMappingInfo[] }>('/v1/channels/error-mappings', { query: params }),
  upsertErrorMapping: (body: UpsertErrorMappingReq) =>
    http<{ mapping?: ChannelErrorMappingInfo }>('/v1/channels/error-mappings', {
      method: 'POST',
      body,
    }),
  deleteErrorMapping: (id: number) =>
    http<{ deleted?: boolean }>(`/v1/channels/error-mappings/${id}`, { method: 'DELETE' }),

  listChannelTradeLogs: (params?: {
    biz_type?: number;
    order_no?: string;
    channel_order_no?: string;
    trace_id?: string;
    channel_code?: string;
    account_code?: string;
    action?: string;
    only_timeout?: boolean;
    page?: number;
    page_size?: number;
  }) => http<{ total?: number; items?: ChannelTradeLogInfo[] }>('/v1/channels/trade-logs', { query: params }),
  listChannelAuditLogs: (params?: {
    target_type?: number;
    channel_code?: string;
    action?: string;
    trigger_source?: number;
    page?: number;
    page_size?: number;
  }) => http<{ total?: number; items?: ChannelAuditLogInfo[] }>('/v1/channels/audit-logs', { query: params }),

  // --- 智能路由规则、熔断监控与分时段切量计划 ---
  listRouteRules: (params?: {
    biz_type?: number;
    target_type?: number;
    target_id?: number;
    country_code?: string;
    currency?: string;
    status?: number;
    policy_id?: number;
  }) => http<{ items?: RouteRuleInfo[] }>('/v1/channels/route-rules', { query: params }),
  upsertRouteRule: (body: UpsertRouteRulePayload) =>
    http<{ rule?: RouteRuleInfo }>('/v1/channels/route-rules', { method: 'POST', body }),
  deleteRouteRule: (code: string, reason?: string) =>
    http<{ deleted?: boolean }>(`/v1/channels/route-rules/${encodeURIComponent(code)}`, {
      method: 'DELETE',
      query: reason ? { reason } : undefined,
    }),

  listRoutePolicies: (params?: {
    biz_type?: number;
    currency?: string;
    status?: number;
  }) => http<{ items?: RoutePolicyInfo[] }>('/v1/channels/route-policies', { query: params }),
  upsertRoutePolicy: (body: UpsertRoutePolicyPayload) =>
    http<{ policy?: RoutePolicyInfo }>('/v1/channels/route-policies', { method: 'POST', body }),
  setDefaultRoutePolicy: (code: string) =>
    http<{ policy?: RoutePolicyInfo }>(`/v1/channels/route-policies/${encodeURIComponent(code)}/default`, {
      method: 'POST',
    }),
  toggleRoutePolicyStatus: (code: string, status: number) =>
    http<{ policy?: RoutePolicyInfo }>(`/v1/channels/route-policies/${encodeURIComponent(code)}/status`, {
      method: 'POST',
      body: { status },
    }),
  deleteRoutePolicy: (code: string, reason?: string) =>
    http<{ deleted?: boolean }>(`/v1/channels/route-policies/${encodeURIComponent(code)}`, {
      method: 'DELETE',
      query: reason ? { reason } : undefined,
    }),

  listRoutePolicyBindings: (params?: {
    group_id?: number;
    biz_type?: number;
    currency?: string;
  }) => http<{ items?: RoutePolicyBindingInfo[] }>('/v1/channels/route-policy-bindings', { query: params }),
  saveGroupRouteBindings: (body: SaveGroupRouteBindingsPayload) =>
    http<{ binding?: RoutePolicyBindingInfo }>('/v1/channels/route-policy-bindings', {
      method: 'POST',
      body,
    }),
  simulateRoute: (body: SimulateRoutePayload) =>
    http<SimulateRouteResp>('/v1/channels/route-policies/simulate', { method: 'POST', body }),

  listCircuitStates: (params?: {
    biz_type?: number;
    currency?: string;
    state?: CircuitState;
    keyword?: string;
  }) => http<ListCircuitStatesResp>('/v1/channels/circuit-states', { query: params }),
  setCircuitState: (body: SetCircuitStatePayload) =>
    http<SetCircuitStateResp>('/v1/channels/circuit-states/transition', { method: 'POST', body }),
  getGlobalCircuitConfig: () =>
    http<{ config: GlobalCircuitConfig }>('/v1/channels/circuit-config/global'),
  saveGlobalCircuitConfig: (body: SaveGlobalCircuitConfigPayload) =>
    http<{ config: GlobalCircuitConfig }>('/v1/channels/circuit-config/global', { method: 'POST', body }),

  listCircuitRules: (params?: {
    biz_type?: number;
    channel_code?: string;
    status?: number;
  }) => http<{ items?: CircuitRuleInfo[] }>('/v1/channels/circuit-rules', { query: params }),
  upsertCircuitRule: (body: UpsertCircuitRulePayload) =>
    http<{ rule?: CircuitRuleInfo }>('/v1/channels/circuit-rules', { method: 'POST', body }),
  resetCircuitState: (body: ResetCircuitStatePayload) =>
    http<ResetCircuitStateResp>('/v1/channels/circuit-rules/reset', { method: 'POST', body }),

  listChannelSchedules: (params?: {
    scope_type?: number;
    scope_id?: number;
    status?: number;
  }) => http<{ items?: ChannelScheduleInfo[] }>('/v1/channels/schedules', { query: params }),
  upsertChannelSchedule: (body: UpsertChannelSchedulePayload) =>
    http<{ schedule?: ChannelScheduleInfo }>('/v1/channels/schedules', { method: 'POST', body }),
  deleteChannelSchedule: (code: string, reason?: string) =>
    http<{ deleted?: boolean }>(`/v1/channels/schedules/${encodeURIComponent(code)}`, {
      method: 'DELETE',
      query: reason ? { reason } : undefined,
    }),
};

export interface MerchantLoginLogInfo {
  id: number;
  merchant_id: number;
  merchant_no: string;
  merchant_name: string;
  merchant_user_id: number;
  user_name: string;
  auth_type: string;
  domain: string;
  ip: string;
  location: string;
  headers: string;
  code: string;
  response: string;
  created_at: string;
}

export interface MerchantOperateLogInfo {
  id: number;
  permission_code: string;
  merchant_id: number;
  merchant_no: string;
  merchant_name: string;
  operator: number;
  operator_name: string;
  method: string;
  route: string;
  consume: number;
  code: string;
  message: string;
  ip: string;
  headers: string;
  arguments: string;
  response: string;
  created_at: string;
}

export interface MerchantStatusLogInfo {
  id: number;
  target_type: number;
  target_id: number;
  merchant_id: number;
  merchant_no: string;
  merchant_name: string;
  field_name: string;
  before_value: string;
  after_value: string;
  trigger_type: number;
  operator_id: number;
  reason: string;
  created_at: string;
}

export interface IMBotInfo {
  id: number;
  bot_code: string;
  bot_name: string;
  im_platform: number;
  bot_username: string;
  webhook_url: string;
  proxy_url: string;
  has_secret: boolean;
  status: number;
  remark: string;
}

export interface UpsertIMBotReq {
  bot_code: string;
  bot_name: string;
  im_platform: number;
  bot_username?: string;
  webhook_url?: string;
  secret_plain?: string;
  proxy_url?: string;
  status: number;
  remark?: string;
}

export interface IMGroupInfo {
  id: number;
  group_code: string;
  group_name: string;
  group_type: number;
  im_platform: number;
  external_chat_id: string;
  merchant_id: number;
  locale: string;
  status: number;
  bot_id: number;
  channel_code: string;
  subscribed_scenes: string;
  enable_balance_query: boolean;
  enable_order_query: boolean;
  enable_payout_confirm: boolean;
  authorized_users: string;
  enable_success_rate: boolean;
  enable_fail_reason: boolean;
  enable_deposit_cmd: boolean;
  remark: string;
}

export interface UpsertIMGroupReq {
  group_code: string;
  group_name: string;
  group_type: number;
  im_platform: number;
  bot_id: number;
  external_chat_id: string;
  merchant_id?: number;
  channel_code?: string;
  locale?: string;
  subscribed_scenes?: string;
  enable_balance_query?: boolean;
  enable_order_query?: boolean;
  enable_payout_confirm?: boolean;
  enable_success_rate?: boolean;
  enable_fail_reason?: boolean;
  enable_deposit_cmd?: boolean;
  authorized_users?: string;
  status: number;
  remark?: string;
}

export interface SendIMMessageReq {
  idempotency_key?: string;
  scene_code?: string;
  severity?: number;
  group_code: string;
  biz_ref_no?: string;
  title?: string;
  content?: string;
  template_vars_json?: string;
}

export interface BroadcastIMMessageReq {
  merchant_ids?: number[];
  group_ids?: number[];
  title?: string;
  content: string;
  remark?: string;
  severity?: number;
}

export interface BroadcastTargetResult {
  group_id: number;
  group_code: string;
  group_name: string;
  merchant_id: number;
  external_chat_id: string;
  msg_no: string;
  status: number;
  deduplicated: boolean;
  error: string;
}

export interface BroadcastIMMessageResp {
  target_groups: number;
  sent_count: number;
  failed_count: number;
  deduplicated_count: number;
  results: BroadcastTargetResult[];
}

export interface IMMessageTaskInfo {
  id: number;
  msg_no: string;
  scene_code: string;
  severity: number;
  group_id: number;
  biz_ref_no: string;
  title: string;
  content: string;
  status: number;
  last_error: string;
  created_at: string;
  im_platform: number;
  external_chat_id: string;
  retry_count: number;
  sent_at: string;
}

export interface IMCommandLogInfo {
  id: number;
  cmd_no: string;
  im_platform: number;
  group_id: number;
  sender_username: string;
  command_type: string;
  merchant_id: number;
  biz_ref_no: string;
  exec_status: number;
  reply_summary: string;
  created_at: string;
}

export interface IMTemplateInfo {
  id: number;
  scene_code: string;
  im_platform: number;
  locale: string;
  title_tpl: string;
  body_tpl: string;
  version: number;
  status: number;
  updated_by: number;
  updated_at: string;
}

export interface UpsertIMTemplateReq {
  scene_code: string;
  im_platform: number;
  locale: string;
  title_tpl: string;
  body_tpl: string;
  status: number;
}

export interface MerchantKYBInfo {
  id: number;
  merchant_id: number;
  merchant_no?: string;
  merchant_name?: string;
  legal_name: string;
  dba_name?: string;
  entity_type?: number;
  reg_country?: string;
  reg_no?: string;
  tax_id?: string;
  mcc?: string;
  website_url?: string;
  reg_address?: string;
  contact_name?: string;
  contact_email?: string;
  ubo_info?: string;
  documents?: string;
  kyb_status?: number;
  reject_reason?: string;
  reviewed_by?: number;
  reviewed_at?: string;
  created_at?: string;
  updated_at?: string;
}

export interface UpsertMerchantKYBReq {
  legal_name: string;
  dba_name?: string;
  entity_type?: number;
  reg_country?: string;
  reg_no?: string;
  tax_id?: string;
  mcc?: string;
  website_url?: string;
  reg_address?: string;
  contact_name?: string;
  contact_email?: string;
  ubo_info?: string;
  documents?: string;
  submit_for_review?: boolean;
}

export interface ReviewMerchantKYBReq {
  target_status: number; // 2:通过; 3:驳回; 4:待复审
  reject_reason?: string;
}

export interface MerchantConfigTemplateInfo {
  id: number;
  template_no: string;
  template_name: string;
  description?: string;
  version?: number;
  config_payload?: string;
  used_count?: number;
  status?: number;
  created_by?: number;
  updated_by?: number;
  created_at?: string;
  updated_at?: string;
}

export interface UpsertMerchantTemplateReq {
  id?: number;
  template_no?: string;
  template_name: string;
  description?: string;
  config_payload: string;
  status?: number;
}

export interface MerchantBatchTaskInfo {
  id: number;
  batch_no: string;
  biz_type: number; // 1:代收; 2:代付
  change_fields: string;
  method_op_type?: number; // 0:不改; 1:增加; 2:移除; 3:替换
  new_config_payload?: string;
  total_count?: number;
  success_count?: number;
  failed_count?: number;
  skipped_count?: number;
  status: number; // 1:待审批; 2:执行中; 3:全部成功; 4:部分成功; 5:全部失败; 6:已驳回
  reason: string;
  operator_id?: number;
  reviewer_id?: number;
  reviewed_at?: string;
  finished_at?: string;
  created_at?: string;
  updated_at?: string;
}

export interface MerchantBatchTaskItemInfo {
  id: number;
  batch_no: string;
  merchant_id: number;
  merchant_no: string;
  merchant_name: string;
  before_config?: string;
  after_config?: string;
  status: number; // 1:待执行; 2:成功; 3:失败; 4:跳过
  fail_reason?: string;
  executed_at?: string;
  created_at?: string;
}

export interface CreateMerchantBatchTaskReq {
  batch_no?: string;
  biz_type: 1 | 2;
  change_fields: string;
  method_op_type?: number;
  new_config_payload: string;
  merchant_ids: number[];
  reason: string;
}

export interface ReviewMerchantBatchTaskReq {
  action: 1 | 2; // 1:审批通过并执行; 2:驳回
  reject_reason?: string;
}

export interface ChannelTradeLogInfo {
  id?: number;
  biz_type?: number;
  trace_id?: string;
  order_no?: string;
  merchant_id?: number;
  channel_order_no?: string;
  channel_code?: string;
  account_code?: string;
  method_code?: string;
  currency?: string;
  action?: string;
  trigger_type?: number;
  source_ip?: string;
  verify_status?: number;
  http_status?: number;
  pre_ms?: number;
  upstream_ms?: number;
  post_ms?: number;
  total_ms?: number;
  is_timeout?: boolean;
  req_headers?: string;
  req_payload?: string;
  resp_payload?: string;
  raw_code?: string;
  std_code?: string;
  error_msg?: string;
  created_at?: string;
}

export interface ChannelBalanceRefreshResp {
  currency?: string;
  available?: string;
  frozen?: string;
  pending?: string;
  refreshed_at?: string;
  total?: string;
  alert_threshold?: string;
  low_balance_alert?: boolean;
}

export interface ChannelTestPayinResult {
  channel_log_id?: number;
  channel_order_no?: string;
  standard_status?: string;
  pay_url?: string;
  raw_code?: string;
  raw_message?: string;
  upstream_ms?: number;
  std_code?: string;
  error_category?: number;
  is_final_fail?: boolean;
  allow_failover?: boolean;
  i18n_key?: string;
}

export interface ChannelTestPayoutResult {
  channel_log_id?: number;
  channel_order_no?: string;
  standard_status?: string;
  raw_code?: string;
  raw_message?: string;
  upstream_ms?: number;
  bank_reference_no?: string;
  claim_url?: string;
  claim_token?: string;
  unclaimed?: boolean;
  cancelable?: boolean;
  std_code?: string;
  error_category?: number;
  is_final_fail?: boolean;
  allow_failover?: boolean;
  i18n_key?: string;
  mapped_bank_code?: string;
}

export interface ChannelTestQueryResult {
  channel_log_id?: number;
  channel_order_no?: string;
  standard_status?: string;
  success_amount?: string;
  failed_amount?: string;
  raw_code?: string;
  raw_message?: string;
  bank_reference_no?: string;
  claim_url?: string;
  claim_token?: string;
  unclaimed?: boolean;
  cancelable?: boolean;
  std_code?: string;
  error_category?: number;
  is_final_fail?: boolean;
  allow_failover?: boolean;
  i18n_key?: string;
}

export interface ChannelTestPayinResp {
  order_no: string;
  result?: ChannelTestPayinResult;
  trade_log?: ChannelTradeLogInfo;
}

export interface ChannelTestPayoutResp {
  order_no: string;
  result?: ChannelTestPayoutResult;
  trade_log?: ChannelTradeLogInfo;
}

export interface ChannelTestQueryResp {
  biz_type: 1 | 2;
  result?: ChannelTestQueryResult;
  trade_log?: ChannelTradeLogInfo;
}

export interface PayinOrderInfo {
  id?: number;
  order_no?: string;
  merchant_order_no?: string;
  merchant_id?: number;
  app_id?: number;
  method_code?: string;
  country_code?: string;
  currency?: string;
  amount?: string;
  merchant_fee?: string;
  channel_code?: string;
  channel_order_no?: string;
  status?: number;
  notify_status?: number;
  pay_url?: string;
  created_at?: string;
  merchant_no?: string;
  actual_paid_amount?: string;
  channel_cost_fee?: string;
  platform_profit?: string;
  settle_amount?: string;
  refunded_amount?: string;
  account_code?: string;
  channel_product_id?: number;
  ledger_status?: number;
  std_error_code?: string;
  raw_error_code?: string;
  fail_reason?: string;
  paid_at?: string;
  notify_url?: string;
  return_url?: string;
}

export interface PayoutOrderInfo {
  id?: number;
  order_no?: string;
  merchant_order_no?: string;
  merchant_id?: number;
  app_id?: number;
  method_code?: string;
  country_code?: string;
  currency?: string;
  apply_amount?: string;
  success_amount?: string;
  failed_amount?: string;
  merchant_fee?: string;
  channel_code?: string;
  channel_order_no?: string;
  status?: number;
  notify_status?: number;
  created_at?: string;
  merchant_no?: string;
  deduct_mode?: number;
  actual_deduct_amount?: string;
  payee_receive_amount?: string;
  refunded_amount?: string;
  pending_refund_amount?: string;
  channel_cost_fee?: string;
  platform_profit?: string;
  account_code?: string;
  channel_product_id?: number;
  freeze_no?: string;
  ledger_journal_no?: string;
  partial_refund_mode?: number;
  partial_refund_status?: number;
  bank_code?: string;
  payee_account?: string;
  payee_name?: string;
  draw_url?: string;
  std_error_code?: string;
  raw_error_code?: string;
  fail_reason?: string;
  notify_url?: string;
  completed_at?: string;
}

export interface MerchantTestPayinResp {
  order?: PayinOrderInfo;
  adapter_code?: string;
  trade_log?: ChannelTradeLogInfo;
}

export interface MerchantTestPayoutResp {
  order?: PayoutOrderInfo;
  require_confirm?: boolean;
  confirm_no?: string;
  adapter_code?: string;
  trade_log?: ChannelTradeLogInfo;
}

export interface SandboxCallbackResp {
  transitioned?: boolean;
  current_status?: number;
  order?: PayinOrderInfo | PayoutOrderInfo;
}

// ── 通道运营治理类型 ──────────────────────────────────────────────────────────

export interface ChannelBalanceInfo {
  id?: number;
  channel_id?: number;
  channel_code?: string;
  channel_account_id?: number;
  account_code?: string;
  currency?: string;
  total_balance?: string;
  available_balance?: string;
  frozen_balance?: string;
  pending_balance?: string;
  alert_threshold?: string;
  low_balance_alert?: boolean;
  auto_query_supported?: boolean;
  last_query_status?: number;
  last_query_error?: string;
  last_query_at?: string;
  last_success_at?: string;
}

export interface UpdateChannelBalanceAlertReq {
  account_code: string;
  currency: string;
  alert_threshold: string;
  reason?: string;
}

export interface ChannelCostRuleInfo {
  id?: number;
  rule_code?: string;
  channel_product_id?: number;
  channel_id?: number;
  channel_code?: string;
  channel_account_id?: number;
  biz_type?: number;
  fee_scene?: number;
  card_scope?: number;
  is_commercial?: number;
  tier_type?: number;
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
}

export interface UpsertChannelCostRuleReq {
  rule_code: string;
  channel_product_id?: number;
  channel_code?: string;
  channel_account_id?: number;
  biz_type: number;
  fee_scene: number;
  card_scope?: number;
  is_commercial?: number;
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
  status: number;
  remark?: string;
}

export interface EstimateChannelCostReq {
  channel_code?: string;
  channel_account_id?: number;
  channel_product_id?: number;
  biz_type: number;
  fee_scene?: number;
  card_scope?: number;
  is_commercial?: number;
  currency: string;
  amount: string;
  daily_volume?: string;
  monthly_volume?: string;
  at_time?: string;
}

export interface EstimateChannelCostResp {
  matched?: boolean;
  rule_id?: number;
  rule_code?: string;
  fee_scene?: number;
  calc_mode?: number;
  rate?: string;
  fixed_fee?: string;
  raw_fee?: string;
  fee_amount?: string;
  fee_currency?: string;
  is_rebate?: boolean;
}

export interface ChannelDomainInfo {
  id?: number;
  domain_name?: string;
  domain_type?: number;
  domain_url?: string;
  country_code?: string;
  status?: number;
  remark?: string;
  created_at?: string;
}

export interface UpsertChannelDomainReq {
  domain_name: string;
  domain_type: number;
  domain_url: string;
  country_code?: string;
  status: number;
  remark?: string;
}

export interface ChannelProxyInfo {
  id?: number;
  proxy_name?: string;
  proxy_type?: string;
  endpoint?: string;
  has_auth?: boolean;
  egress_ip?: string;
  status?: number;
  remark?: string;
  created_at?: string;
}

export interface UpsertChannelProxyReq {
  proxy_name: string;
  proxy_type: string;
  endpoint: string;
  auth_plain?: string;
  clear_auth?: boolean;
  egress_ip?: string;
  status: number;
  remark?: string;
}

export interface ChannelBankInfo {
  id?: number;
  country_code?: string;
  bank_code?: string;
  bank_name?: string;
  bank_short_name?: string;
  swift_bic?: string;
  channel_code?: string;
  channel_bank_code?: string;
  support_payin?: boolean;
  support_payout?: boolean;
  status?: number;
  created_at?: string;
}

export interface UpsertChannelBankReq {
  country_code: string;
  bank_code: string;
  bank_name: string;
  bank_short_name?: string;
  swift_bic?: string;
  channel_code?: string;
  channel_bank_code?: string;
  support_payin: boolean;
  support_payout: boolean;
  status: number;
}

export interface ChannelErrorMappingInfo {
  id?: number;
  channel_code?: string;
  biz_type?: number;
  raw_code?: string;
  std_code?: string;
  error_category?: number;
  is_final_fail?: boolean;
  allow_failover?: boolean;
  i18n_key?: string;
  remark?: string;
  created_at?: string;
}

export interface UpsertErrorMappingReq {
  channel_code: string;
  biz_type: number;
  raw_code: string;
  std_code: string;
  error_category: number;
  is_final_fail: boolean;
  allow_failover: boolean;
  i18n_key?: string;
  remark?: string;
}

export interface ChannelAuditLogInfo {
  id?: number;
  target_type?: number;
  target_id?: number;
  channel_code?: string;
  action?: string;
  before_data?: string;
  after_data?: string;
  trigger_source?: number;
  operator_id?: number;
  reason?: string;
  created_at?: string;
}
