import type { MerchantBalanceItem, MerchantCurrencyCapability } from '@/lib/api';

function parseDecimal(value?: string) {
  const match = /^([+-]?)(\d+)(?:\.(\d+))?$/.exec(value?.trim() ?? '');
  if (!match) return undefined;
  return {
    negative: match[1] === '-',
    integer: match[2].replace(/^0+(?=\d)/, ''),
    fraction: (match[3] ?? '').replace(/0+$/, ''),
  };
}

export function isZeroAmount(value?: string): boolean {
  const parts = parseDecimal(value);
  return parts?.integer === '0' && parts.fraction === '';
}

// 金额至少保留两位小数，不将高精度十进制金额转换为浮点数。
export function formatAmount(value?: string): string {
  const parts = parseDecimal(value);
  if (!parts) return '—';
  const { negative, integer, fraction } = parts;
  const sign = negative && (integer !== '0' || fraction) ? '-' : '';
  return `${sign}${integer.replace(/\B(?=(\d{3})+(?!\d))/g, ',')}.${fraction.padEnd(2, '0')}`;
}

export function prioritizeCurrency<T extends { currency: string }>(items: readonly T[], currency: string): readonly T[] {
  const index = currency ? items.findIndex((item) => item.currency === currency) : -1;
  return index > 0
    ? [items[index], ...items.slice(0, index), ...items.slice(index + 1)]
    : items;
}

export function reserveTooltip(balance: Pick<MerchantBalanceItem, 'rolling_reserve' | 'fixed_reserve'>): string {
  return `循环保证金 ${formatAmount(balance.rolling_reserve)} + 固定保证金 ${formatAmount(balance.fixed_reserve)}`;
}

function formatReserveRate(rate: string): string {
  const parts = parseDecimal(rate);
  if (!parts) return '—';
  const decimal = parts.fraction.padEnd(2, '0');
  const whole = (parts.integer + decimal.slice(0, 2)).replace(/^0+(?=\d)/, '');
  const fraction = decimal.slice(2);
  const sign = parts.negative && (whole !== '0' || fraction) ? '-' : '';
  return `${sign}${whole}${fraction ? `.${fraction}` : ''}%`;
}

export function describeCurrencyCapability(capability: MerchantCurrencyCapability) {
  const permissions = [
    { key: 'payin', label: '代收', enabled: capability.payin_enabled },
    { key: 'payout', label: '代付', enabled: capability.payout_enabled },
    { key: 'withdraw', label: '提现', enabled: capability.withdraw_enabled },
  ] as const;
  const cycle = capability.settle_cycle.trim() || '未配';
  const enabled = permissions.filter((permission) => permission.enabled).map(({ label }) => label).join(' / ');
  const cap = isZeroAmount(capability.rolling_reserve_cap)
    ? '不封顶'
    : `上限 ${formatAmount(capability.rolling_reserve_cap)} ${capability.currency}`;
  const rolling = capability.rolling_reserve_enabled
    ? `${formatReserveRate(capability.rolling_reserve_rate)} / ${capability.rolling_reserve_days} 天（${cap}）`
    : '未启用';
  return {
    permissions,
    cycle,
    tooltip: `${capability.currency} 权限：${enabled || '全部关闭'} · 结算 ${cycle} · 循环保证金 ${rolling} · 固定保证金目标 ${formatAmount(capability.fixed_reserve_target)} ${capability.currency}`,
  };
}
