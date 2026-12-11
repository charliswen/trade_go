/**
 * 百分比数字与后端小数（0~1 浮点字符串）互转与校验工具。
 * 前端展示与输入统一为百分比数字（如 "5" 表示 5%，"2.8" 表示 2.8%），
 * 提交给后端接口时自动 ÷100 转为小数（如 "0.05"、"0.028"），回显时自动 ×100。
 */

/** 将后端小数费率/比例转为前端百分比数字输入值（如 "0.028" -> "2.8"，"1.0000" -> "100"）。 */
export function decimalToPercentInput(raw?: string, keepZero = false): string {
  const s = (raw ?? '').trim();
  if (!s) return '';
  const n = Number(s);
  if (!Number.isFinite(n)) return s;
  if (n === 0) return keepZero ? '0' : '';
  return (n * 100).toFixed(6).replace(/\.?0+$/, '') || '0';
}

/** 将前端百分比数字输入值转为后端小数（如 "5" -> "0.05"，"2.8" -> "0.028"，"100" -> "1"）。 */
export function percentInputToDecimal(raw?: string, defaultOnEmpty = ''): string {
  const cleaned = (raw ?? '').trim().replace(/%$/, '').trim();
  if (!cleaned) return defaultOnEmpty;
  const n = Number(cleaned);
  if (!Number.isFinite(n)) return cleaned;
  if (n === 0) return '0';
  return (n / 100).toFixed(8).replace(/\.?0+$/, '') || '0';
}

/** 校验前端百分比输入（空串视为合法；非空须为有限数字且满足 min/max 约束）。 */
export function isValidPercentInput(
  raw?: string,
  opts?: { min?: number; max?: number; gtMin?: boolean },
): boolean {
  const cleaned = (raw ?? '').trim().replace(/%$/, '').trim();
  if (!cleaned) return true;
  const n = Number(cleaned);
  if (!Number.isFinite(n)) return false;
  const min = opts?.min ?? 0;
  if (opts?.gtMin ? n <= min : n < min) return false;
  if (opts?.max !== undefined && n > opts.max) return false;
  return true;
}
