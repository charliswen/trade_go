// 金额与费率字符串格式化工具（始终基于字符串运算与展示，杜绝前端浮点精度误差）。

/** 去除十进制字符串尾部无意义的零（如 "100.000000" -> "100.00"，"0.02800000" -> "0.028"） */
export function trimDecimal(raw?: string, minDecimals = 0): string {
  if (!raw) return '';
  const s = raw.trim();
  if (!s.includes('.')) return s;
  const [intPart, fracPart] = s.split('.');
  const trimmed = fracPart.replace(/0+$/, '');
  if (trimmed.length >= minDecimals) {
    return trimmed ? `${intPart}.${trimmed}` : intPart;
  }
  return `${intPart}.${trimmed.padEnd(minDecimals, '0')}`;
}

/** 格式化展示金额，如 ("100.000000", "USD") -> "100.00 USD" */
export function formatAmount(raw?: string, currency?: string): string {
  if (!raw) return '-';
  const val = trimDecimal(raw, 2);
  return currency ? `${val} ${currency}` : val;
}

/** 将小数费率转换为百分比展示（仅展示用，如 "0.028" -> "2.8%"） */
export function formatRatePercent(raw?: string): string {
  if (!raw || raw === '0') return '0%';
  const n = Number(raw);
  if (Number.isNaN(n)) return raw;
  return `${Number((n * 100).toFixed(4))}%`;
}

/** 格式化 RFC3339 时间戳为本地易读格式 */
export function formatDateTime(iso?: string): string {
  if (!iso) return '-';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return iso;
  return d.toLocaleString('zh-CN', { hour12: false });
}
