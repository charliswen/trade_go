import { createHttpClient } from '@trade/shared';

const BASE_URL = import.meta.env.VITE_API_BASE || '/api';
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

export interface MerchantInfo {
  id: number;
  merchant_no: string;
  merchant_name: string;
  status: number;
  country_code?: string;
  default_currency?: string;
  created_at?: string;
}

export const adminApi = {
  getMe: () => http<AdminProfile>('/v1/me'),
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
  listMerchants: (params?: { page?: number; page_size?: number; keyword?: string }) =>
    http<{ total?: number; items?: MerchantInfo[] }>('/v1/merchants', { query: params }),
};
