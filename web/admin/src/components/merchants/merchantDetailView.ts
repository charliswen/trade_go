import type { MerchantCurrencyPermission, MerchantKYBInfo, ReviewMerchantKYBReq, UpsertFinanceAccountPolicyReq } from '@/lib/api';
import { decimalToPercentInput, percentInputToDecimal } from '../../lib/percent.ts';
import { formatAmount, isZeroAmount } from './merchantOverviewView.ts';

function uboNames(raw?: string): string {
  if (!raw) return '';
  let parsed: unknown;
  try {
    parsed = JSON.parse(raw);
  } catch {
    return '';
  }

  const entries: unknown[] = Array.isArray(parsed) ? parsed : [parsed];
  const names = entries.flatMap((entry) => {
    if (!entry || typeof entry !== 'object') return [];
    const fields = entry as Record<string, unknown>;
    for (const key of ['name', 'full_name', 'legal_person']) {
      const value = fields[key];
      if (typeof value === 'string' && value.trim()) return [value.trim()];
    }
    return [];
  });
  return [...new Set(names)].join(' / ');
}

export function kybSummary(record: Pick<MerchantKYBInfo, 'legal_name' | 'reg_no' | 'tax_id' | 'contact_name' | 'ubo_info'> | null) {
  return {
    legalName: record?.legal_name || '—',
    registration: [record?.reg_no, record?.tax_id].filter(Boolean).join(' / ') || '—',
    representative: record?.contact_name?.trim() || uboNames(record?.ubo_info) || '—',
  };
}

export function kybReviewPayload(target: 2 | 3, opinion: string): ReviewMerchantKYBReq | undefined {
  if (target === 2) return { target_status: 2 };
  const reject_reason = opinion.trim();
  return reject_reason ? { target_status: 3, reject_reason } : undefined;
}

type Policy = UpsertFinanceAccountPolicyReq;
type CycleFields = Pick<Policy, 'settle_cycle_type' | 'settle_days'>;
type Switches = Omit<MerchantCurrencyPermission, 'currency'>;

export interface SettlementDraft {
  cycle: string;
  rollingPercent: string;
  rollingDays: string;
  rollingCap: string;
  fixedTarget: string;
}

export interface CurrencyConfig {
  permission: MerchantCurrencyPermission;
  settlement: SettlementDraft;
}

export type CurrencyConfigs = Record<string, CurrencyConfig>;

export const SETTLEMENT_OPTIONS = [
  ['D0', 'D0（当日自然日结算）'],
  ['T+0', 'T+0（实时结算）'],
  ['T+1', 'T+1（次工作日结算）'],
  ['T+2', 'T+2（第二个工作日结算）'],
  ['T+3', 'T+3（第三个工作日结算）'],
  ['D1', 'D1（下一自然日结算）'],
] as const;

export const PERMISSION_FIELDS = [
  { key: 'payin_enabled', name: '代收', label: '代收权限 (PayIn)', help: '允许该币种发起收单下单' },
  { key: 'payout_enabled', name: '代付', label: '代付权限 (PayOut)', help: '允许该币种 API 与门户发起代付' },
  { key: 'withdraw_enabled', name: '提现', label: '提现权限 (Withdraw)', help: '允许该币种从可用余额提现结算' },
] as const;

export function decodeSettlementCycle(cycle: string): CycleFields | undefined {
  if (cycle === 'T+0') return { settle_cycle_type: 3, settle_days: 0 };
  if (cycle === 'T+0（工作日）') return { settle_cycle_type: 2, settle_days: 0 };
  const match = /^(D|T\+)(0|[1-9]\d{0,2})$/.exec(cycle);
  if (!match || Number(match[2]) > 365) return undefined;
  return { settle_cycle_type: match[1] === 'D' ? 1 : 2, settle_days: Number(match[2]) };
}

export function encodeSettlementCycle({ settle_cycle_type: type, settle_days: days }: CycleFields): string {
  if (type === 3) return 'T+0';
  if (type === 1) return `D${days}`;
  if (type === 2) return days === 0 ? 'T+0（工作日）' : `T+${days}`;
  return '';
}

export function settlementFromPolicy(policy?: Policy | null): SettlementDraft {
  return {
    cycle: policy ? encodeSettlementCycle(policy) : 'T+1',
    rollingPercent: policy?.rolling_reserve_enabled ? decimalToPercentInput(policy.rolling_reserve_rate, true) || '0' : '0',
    rollingDays: String(policy?.rolling_reserve_days ?? 90),
    rollingCap: policy?.rolling_reserve_cap || '0',
    fixedTarget: policy?.fixed_reserve_target || '0',
  };
}

export function syncCurrencyConfigs(
  currencies: readonly string[],
  previous: CurrencyConfigs,
  permissions: readonly MerchantCurrencyPermission[],
  fallback: Switches,
  policies: Record<string, Policy | null>,
): CurrencyConfigs {
  const byCode = new Map(permissions.map((permission) => [permission.currency, permission]));
  const codes = [...new Set(currencies.map((currency) => currency.trim().toUpperCase()).filter(Boolean))];
  return Object.fromEntries(codes.map((currency) => [
    currency,
    Object.hasOwn(previous, currency) ? previous[currency] : {
      permission: { ...(byCode.get(currency) ?? fallback), currency },
      settlement: settlementFromPolicy(policies[currency]),
    },
  ]));
}

export function copyCurrencyConfig(configs: CurrencyConfigs, source: string): CurrencyConfigs {
  const config = configs[source];
  if (!config) return configs;
  return Object.fromEntries(Object.keys(configs).map((currency) => [
    currency,
    {
      permission: { ...config.permission, currency },
      settlement: { ...config.settlement },
    },
  ]));
}

const decimal = /^\d+(?:\.\d+)?$/;
const valueOrZero = (value: string) => value.trim() || '0';

export function validateSettlement(draft: SettlementDraft): string | undefined {
  if (!decodeSettlementCycle(draft.cycle)) return '请选择有效结算周期';
  const percent = valueOrZero(draft.rollingPercent);
  if (!/^\d+(?:\.\d{1,6})?$/.test(percent) || Number(percent) > 100) return '循环保证金比例须为 0–100，最多 6 位小数';
  if (!/^\d+$/.test(draft.rollingDays.trim()) || Number(draft.rollingDays) > 3650) return '循环保证金留存天数须为 0–3650 的整数';
  if (!decimal.test(valueOrZero(draft.rollingCap))) return '循环保证金收取上限须为非负金额';
  if (!decimal.test(valueOrZero(draft.fixedTarget))) return '固定保证金金额须为非负金额';
}

export function sameSettlement(first: SettlementDraft, second: SettlementDraft): boolean {
  return first.cycle === second.cycle &&
    first.rollingPercent === second.rollingPercent &&
    first.rollingDays === second.rollingDays &&
    first.rollingCap === second.rollingCap &&
    first.fixedTarget === second.fixedTarget;
}

export function mergeSettlementPolicy(existing: Policy | undefined, draft: SettlementDraft): Policy {
  const cycle = decodeSettlementCycle(draft.cycle);
  if (!cycle) throw new Error('无效的结算周期');
  const rate = percentInputToDecimal(draft.rollingPercent, '0');
  return {
    settle_time: existing?.settle_time ?? '00:00',
    settle_timezone: existing?.settle_timezone ?? 'UTC',
    fixed_reserve_auto_fill: existing?.fixed_reserve_auto_fill ?? false,
    advance_enabled: existing?.advance_enabled ?? false,
    advance_limit: existing?.advance_limit ?? '0',
    advance_auto_repay: existing?.advance_auto_repay ?? true,
    warn_balance: existing?.warn_balance ?? '0',
    withdraw_fee_type: existing?.withdraw_fee_type ?? 1,
    withdraw_fee_rate: existing?.withdraw_fee_rate ?? '0',
    withdraw_fee_fixed: existing?.withdraw_fee_fixed ?? '0',
    withdraw_fx_markup: existing?.withdraw_fx_markup ?? '0',
    remark: existing?.remark,
    ...cycle,
    rolling_reserve_enabled: Number(rate) > 0,
    rolling_reserve_rate: rate,
    rolling_reserve_days: Number(draft.rollingDays),
    rolling_reserve_cap: valueOrZero(draft.rollingCap),
    fixed_reserve_target: valueOrZero(draft.fixedTarget),
  };
}

export function describePermissions(permission: MerchantCurrencyPermission): string {
  return PERMISSION_FIELDS.filter(({ key }) => permission[key]).map(({ name }) => name).join(' / ') || '全部关闭';
}

export function settlementPreview({ permission, settlement }: CurrencyConfig): string {
  const { currency } = permission;
  const { cycle, rollingPercent, rollingDays, rollingCap, fixedTarget } = settlement;
  const cap = isZeroAmount(valueOrZero(rollingCap)) ? '不封顶' : `累计收取上限 ${formatAmount(rollingCap)} ${currency}`;
  const rolling = Number(rollingPercent) > 0
    ? `${rollingPercent}%（留存 ${Number(rollingDays) || 90} 天后滚动释放，${cap}）`
    : '未启用';
  return `${currency} 当前权限与结算策略：权限 ${describePermissions(permission)}；结算周期 ${cycle || '未配'}；循环保证金 ${rolling}；固定保证金 ${formatAmount(valueOrZero(fixedTarget))} ${currency}。`;
}
