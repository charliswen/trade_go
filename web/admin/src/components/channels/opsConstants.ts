import type { BadgeTone } from '@/components/ui';

export interface EnumMeta {
  label: string;
  tone: BadgeTone;
}

export const COST_FEE_SCENE_META: Record<number, EnumMeta> = {
  1: { label: '成功交易成本', tone: 'indigo' },
  2: { label: '失败交易成本', tone: 'amber' },
  3: { label: '退款手续费', tone: 'cyan' },
  4: { label: '预拒付 (RDR/Ethoca)', tone: 'amber' },
  5: { label: '正式拒付 (CB)', tone: 'red' },
  6: { label: '3DS 验证费', tone: 'slate' },
  7: { label: '预授权成本', tone: 'slate' },
  8: { label: '渠道阶梯返佣', tone: 'green' },
};

export const COST_CALC_MODE_META: Record<number, EnumMeta> = {
  1: { label: '纯比例', tone: 'indigo' },
  2: { label: '单笔固定', tone: 'cyan' },
  3: { label: '比例 + 固定', tone: 'slate' },
};

export const COST_CARD_SCOPE_META: Record<number, string> = {
  0: '不限卡区域',
  1: '本地卡',
  2: '跨境卡',
};

export const COST_COMMERCIAL_META: Record<number, string> = {
  [-1]: '不限卡性质',
  0: '个人卡',
  1: '商务卡',
};

export const COST_TIER_TYPE_META: Record<number, string> = {
  0: '无阶梯',
  1: '单笔金额阶梯',
  2: '日累计量阶梯',
  3: '月累计量阶梯',
};

export const BALANCE_QUERY_STATUS_META: Record<number, EnumMeta> = {
  0: { label: '未查询', tone: 'slate' },
  1: { label: '成功', tone: 'green' },
  2: { label: '失败（保留旧值）', tone: 'red' },
  3: { label: '上游不支持', tone: 'amber' },
};

export const DOMAIN_TYPE_META: Record<number, EnumMeta> = {
  1: { label: '异步回调 (callback)', tone: 'indigo' },
  2: { label: '同步跳转 (return)', tone: 'cyan' },
  3: { label: '收银台 (checkout)', tone: 'green' },
  4: { label: '商户 API 网关 (gateway)', tone: 'amber' },
};

export const ERROR_CATEGORY_META: Record<number, EnumMeta> = {
  1: { label: '用户侧原因', tone: 'slate' },
  2: { label: '风控拦截', tone: 'amber' },
  3: { label: '通道异常', tone: 'red' },
  4: { label: '商户参数错误', tone: 'cyan' },
};

export const TRADE_TRIGGER_TYPE_META: Record<number, EnumMeta> = {
  1: { label: '实时交易', tone: 'indigo' },
  2: { label: '上游异步回调', tone: 'cyan' },
  3: { label: '定时主动查单', tone: 'slate' },
  4: { label: '运营手动同步', tone: 'amber' },
  5: { label: '日终对账补查', tone: 'slate' },
};

export const VERIFY_STATUS_META: Record<number, EnumMeta> = {
  0: { label: '不适用', tone: 'slate' },
  1: { label: '验签与白名单通过', tone: 'green' },
  2: { label: 'IP 白名单拒绝', tone: 'red' },
  3: { label: '验签失败', tone: 'red' },
  4: { label: '重复回调', tone: 'amber' },
};

export const AUDIT_TARGET_TYPE_META: Record<number, EnumMeta> = {
  1: { label: '上游通道', tone: 'indigo' },
  2: { label: 'MID 账户', tone: 'cyan' },
  3: { label: '通道产品', tone: 'slate' },
  4: { label: '成本规则', tone: 'amber' },
  5: { label: '路由/熔断/映射/代理', tone: 'indigo' },
  6: { label: '渠道余额预警', tone: 'green' },
};

export const AUDIT_TRIGGER_SOURCE_META: Record<number, EnumMeta> = {
  1: { label: '系统自动', tone: 'indigo' },
  2: { label: '运营人工', tone: 'slate' },
  3: { label: '定时任务', tone: 'cyan' },
};

export function formatRatePercent(rate?: string): string {
  if (!rate) return '0%';
  const num = Number(rate);
  if (!Number.isFinite(num)) return rate;
  return `${Number((num * 100).toFixed(4))}%`;
}

export {
  decimalToPercentInput,
  isValidPercentInput,
  percentInputToDecimal,
} from '@/lib/percent';

export function prettyJson(raw?: string): string {
  if (!raw || !raw.trim()) return '（无内容）';
  try {
    return JSON.stringify(JSON.parse(raw), null, 2);
  } catch {
    return raw;
  }
}

export function toRFC3339OrEmpty(localDt: string): string {
  const trimmed = localDt.trim();
  if (!trimmed) return '';
  const date = new Date(trimmed);
  if (Number.isNaN(date.getTime())) return '';
  return date.toISOString().replace(/\.\d{3}Z$/, 'Z');
}

export function fromRFC3339ToLocalInput(iso?: string): string {
  if (!iso || !iso.trim()) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}
