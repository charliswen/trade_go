import type { BadgeTone } from '@/components/ui';
import type { ChannelProductInfo, PaymentMethodInfo } from '@/lib/api';

export interface ScopedMethodOption {
  method_code: string;
  name: string;
}

export function deriveScopedMethods(
  scopedProducts: ChannelProductInfo[],
  allMethods: PaymentMethodInfo[],
): ScopedMethodOption[] {
  const codeSet = new Set<string>();
  scopedProducts.forEach((p) => {
    const code = (p.method_code ?? '').trim().toUpperCase();
    if (code) codeSet.add(code);
  });
  if (codeSet.size === 0) return [];

  const result: ScopedMethodOption[] = [];
  const seen = new Set<string>();
  allMethods.forEach((m) => {
    const upper = m.method_code.trim().toUpperCase();
    if (codeSet.has(upper) && !seen.has(upper)) {
      seen.add(upper);
      result.push({
        method_code: m.method_code,
        name: m.name || m.method_code,
      });
    }
  });
  codeSet.forEach((code) => {
    if (!seen.has(code)) {
      seen.add(code);
      result.push({ method_code: code, name: code });
    }
  });
  return result;
}

export interface RouteStrategyOption {
  value: number;
  shortLabel: string;
  label: string;
  desc: string;
  tone: BadgeTone;
  payoutOnly?: boolean;
}

export const ROUTE_STRATEGY_OPTIONS: RouteStrategyOption[] = [
  {
    value: 2,
    shortLabel: '加权分流',
    label: '加权分流（按权重比例）',
    desc: '使用平滑加权轮询（SWRR）按比例精确分配流量',
    tone: 'cyan',
  },
  {
    value: 1,
    shortLabel: '主备容灾',
    label: '主备顺序容灾（P1 故障切 P2）',
    desc: '严格按 P1 -> P2 -> P3 顺序派单，主通道异常才切备选',
    tone: 'indigo',
  },
  {
    value: 5,
    shortLabel: '顺序轮询',
    label: '顺序轮询（均匀轮流切通道）',
    desc: '按顺序一单一个通道均匀轮流派单',
    tone: 'slate',
  },
  {
    value: 4,
    shortLabel: '成功率优先',
    label: '成功率优先（近 5 分钟成功率）',
    desc: '根据近 5 分钟实时成功率高低动态排序',
    tone: 'amber',
  },
  {
    value: 3,
    shortLabel: '成本最低优先',
    label: '成本最低优先（按金额试算成本）',
    desc: '按交易金额试算各上游费率成本，成本低者优先',
    tone: 'green',
  },
  {
    value: 6,
    shortLabel: '延迟最低优先',
    label: '延迟最低优先（实时响应耗时 ms）',
    desc: '根据上游实时平均响应耗时（ms）从快到慢排序',
    tone: 'indigo',
  },
  {
    value: 7,
    shortLabel: '连败切换',
    label: '连续失败切换（连败 N 笔切下一条）',
    desc: '主通道连续失败达到阈值笔数后自动切给下一条',
    tone: 'red',
  },
  {
    value: 8,
    shortLabel: '通道余额优先',
    label: '通道余额优先（代付专用 · 优先高余额）',
    desc: '按各上游可用余额从高到低派单，降低单边枯竭',
    tone: 'green',
    payoutOnly: true,
  },
];

export const ROUTE_STRATEGY_MAP: Record<number, RouteStrategyOption> = Object.fromEntries(
  ROUTE_STRATEGY_OPTIONS.map((item) => [item.value, item]),
);

export function getRouteStrategyOptions(bizType: number): RouteStrategyOption[] {
  return ROUTE_STRATEGY_OPTIONS.filter((opt) => !opt.payoutOnly || bizType === 2);
}

export function getHitSourceMeta(hitSource?: string): { label: string; tone: BadgeTone } {
  switch (hitSource) {
    case 'MERCHANT_RULE':
      return { label: '① 商户专属产品路由', tone: 'indigo' };
    case 'GROUP_RULE':
      return { label: '② 商户组专属产品路由', tone: 'cyan' };
    case 'GROUP_POLICY':
      return { label: '③ 商户组绑定策略模板', tone: 'indigo' };
    case 'DEFAULT_POLICY':
      return { label: '③ 币种默认兜底策略模板', tone: 'green' };
    case 'GLOBAL_RULE':
      return { label: '③ 全局独立路由规则', tone: 'slate' };
    default:
      return { label: '④ 产品默认优先级与权重兜底', tone: 'amber' };
  }
}

export function makeRouteUid() {
  return `${Date.now()}_${Math.random().toString(36).slice(2, 7)}`;
}

export function reindexTargetSorts<T extends { sort: string }>(targets: T[]): T[] {
  return targets.map((t, idx) => ({ ...t, sort: String(idx + 1) }));
}

export function reorderTargetsBySort<T extends { sort: string }>(targets: T[]): T[] {
  const indexed = targets.map((t, idx) => {
    const parsed = Math.floor(Number(t.sort));
    return { t, idx, sortNum: Number.isFinite(parsed) && parsed > 0 ? parsed : idx + 1 };
  });
  indexed.sort((a, b) => (a.sortNum !== b.sortNum ? a.sortNum - b.sortNum : a.idx - b.idx));
  return reindexTargetSorts(indexed.map((x) => x.t));
}

export function distributeEqualWeights<T extends { weight: string }>(targets: T[]): T[] {
  if (targets.length === 0) return [];
  const base = Math.floor(100 / targets.length);
  const remainder = 100 - base * targets.length;
  return targets.map((t, idx) => ({
    ...t,
    weight: String(Math.max(1, base + (idx < remainder ? 1 : 0))),
  }));
}

export function validateWeightedTargets(targets: { weight: string }[]): {
  valid: boolean;
  total: number;
  message?: string;
} {
  let total = 0;
  let hasInvalidItem = false;
  for (const t of targets) {
    const raw = t.weight.trim();
    const num = Number(raw);
    if (!raw || !Number.isInteger(num) || num < 1 || num > 100) {
      hasInvalidItem = true;
    }
    if (raw && Number.isFinite(num)) {
      total += Math.trunc(num);
    }
  }
  if (hasInvalidItem) {
    return {
      valid: false,
      total,
      message: '加权分流单条通道权重必须为 1~100 的整数',
    };
  }
  if (total !== 100) {
    return {
      valid: false,
      total,
      message:
        total < 100
          ? `加权分流权重之和必须等于 100（当前为 ${total}，还差 ${100 - total}）`
          : `加权分流权重之和必须等于 100（当前为 ${total}，超出 ${total - 100}）`,
    };
  }
  return { valid: true, total: 100 };
}
