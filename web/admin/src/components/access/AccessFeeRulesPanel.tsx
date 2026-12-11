import { useCallback, useEffect, useMemo, useState } from 'react';
import { Percent, Pencil, Plus, RefreshCw } from 'lucide-react';
import {
  adminApi,
  type AccessFeeRuleInfo,
  type AccessMerchantProductInfo,
  type AccessScope,
  type MerchantAppInfo,
  type MerchantGroupInfo,
  type MerchantInfo,
  type PaymentMethodInfo,
} from '@/lib/api';
import { formatCountryLabel } from '@/config/countries';
import { Alert, Badge, Button, Card, CountrySelect, Input, Label, Modal, PaginationBar, PercentInput, Select, useClientPagination } from '@/components/ui';
import { BUSINESS_TYPE_PRESETS } from '@/components/merchants/constants';
import { cn } from '@/lib/cn';
import { decimalToPercentInput, isValidPercentInput, percentInputToDecimal } from '@/lib/percent';
import {
  FEE_CALC_MODE_LABELS,
  PAYIN_FEE_SCENE_LABELS,
  PAYOUT_FEE_SCENE_LABELS,
  PAYOUT_TIER_TYPE_LABELS,
  RULE_STATUS_META,
} from './constants';

const BUSINESS_TYPE_LABELS: Record<string, string> = {
  ECOM: '电商',
  GAMING: '游戏',
  DIGITAL: '数字娱乐',
  TRAVEL: '航旅',
  GENERAL: '通用',
  SAAS: 'SaaS 软件',
};

function toDatetimeLocal(iso?: string): string {
  if (!iso) return '';
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return '';
  const pad = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}T${pad(d.getHours())}:${pad(d.getMinutes())}`;
}

export function AccessFeeRulesPanel({
  scope,
  merchantId,
  merchantLabel,
  merchants = [],
  apps,
  groups,
  currencies,
  paymentMethods,
}: {
  scope: AccessScope;
  merchantId: number;
  merchantLabel: string;
  merchants?: MerchantInfo[];
  apps: MerchantAppInfo[];
  groups: MerchantGroupInfo[];
  currencies: string[];
  paymentMethods: PaymentMethodInfo[];
}) {
  const [dimensionTab, setDimensionTab] = useState<'merchant' | 'global' | 'group' | 'business' | 'all'>('merchant');
  const [sceneFilter, setSceneFilter] = useState<number>(0);
  const [statusFilter, setStatusFilter] = useState<number>(0);
  const [items, setItems] = useState<AccessFeeRuleInfo[]>([]);
  const [merchantProducts, setMerchantProducts] = useState<AccessMerchantProductInfo[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');

  const {
    page,
    pageSize,
    total,
    pageItems: pagedItems,
    setPage,
    setPageSize,
    resetPage,
  } = useClientPagination(items, 20);

  // 弹窗表单
  const [editOpen, setEditOpen] = useState(false);
  const [editingId, setEditingId] = useState<number | undefined>(undefined);
  const [ruleCode, setRuleCode] = useState('');
  const [targetType, setTargetType] = useState<number>(4);
  const [targetValue, setTargetValue] = useState('');
  const [feeScene, setFeeScene] = useState<number>(1);
  const [methodCode, setMethodCode] = useState('');
  const [countryCode, setCountryCode] = useState('');
  const [currency, setCurrency] = useState('');
  const [channelCode, setChannelCode] = useState('');
  const [tierType, setTierType] = useState<number>(0);
  const [tierMinAmount, setTierMinAmount] = useState('0');
  const [tierMaxAmount, setTierMaxAmount] = useState('0');
  const [calcMode, setCalcMode] = useState<number>(3);
  const [rate, setRate] = useState('0');
  const [fixedFee, setFixedFee] = useState('0');
  const [minFee, setMinFee] = useState('0');
  const [maxFee, setMaxFee] = useState('0');
  const [feeCurrency, setFeeCurrency] = useState('');
  const [priority, setPriority] = useState('100');
  const [effectiveAt, setEffectiveAt] = useState('');
  const [expiredAt, setExpiredAt] = useState('');
  const [status, setStatus] = useState<number>(1);
  const [remark, setRemark] = useState('');
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState('');

  const sceneLabels = scope === 'payin' ? PAYIN_FEE_SCENE_LABELS : PAYOUT_FEE_SCENE_LABELS;

  useEffect(() => {
    if (!merchantId && dimensionTab === 'merchant') {
      setDimensionTab('global');
    }
  }, [merchantId, dimensionTab]);

  const loadRules = useCallback(async () => {
    setLoading(true);
    setError('');
    try {
      let queryTargetType: number | undefined;
      let queryTargetValue: string | undefined;
      if (dimensionTab === 'merchant' && merchantId > 0) {
        queryTargetType = 4;
        queryTargetValue = String(merchantId);
      } else if (dimensionTab === 'global') {
        queryTargetType = 1;
      } else if (dimensionTab === 'group') {
        queryTargetType = 3;
      } else if (dimensionTab === 'business') {
        queryTargetType = 2;
      }

      const res = await adminApi.listAccessFeeRules(scope, {
        target_type: queryTargetType,
        target_value: queryTargetValue,
        fee_scene: sceneFilter || undefined,
        status: statusFilter || undefined,
      });
      setItems(res.items ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载收费规则失败');
    } finally {
      setLoading(false);
    }
  }, [scope, dimensionTab, merchantId, sceneFilter, statusFilter]);

  const loadMerchantProducts = useCallback(async (targetMchId?: number) => {
    const resolvedId = targetMchId ?? merchantId;
    if (!resolvedId) {
      setMerchantProducts([]);
      return;
    }
    try {
      const res = await adminApi.listAccessProducts(scope, {
        merchant_id: resolvedId,
        status: 1,
      });
      setMerchantProducts(res.items ?? []);
    } catch {
      setMerchantProducts([]);
    }
  }, [scope, merchantId]);

  useEffect(() => {
    resetPage();
  }, [scope, dimensionTab, merchantId, sceneFilter, statusFilter, resetPage]);

  useEffect(() => {
    void loadRules();
  }, [loadRules]);

  const effectiveMerchantId = useMemo(() => {
    if (targetType === 4) {
      const n = Number(targetValue);
      return Number.isFinite(n) && n > 0 ? n : merchantId;
    }
    return merchantId;
  }, [targetType, targetValue, merchantId]);

  useEffect(() => {
    void loadMerchantProducts(effectiveMerchantId);
  }, [loadMerchantProducts, effectiveMerchantId]);

  const openModal = (item?: AccessFeeRuleInfo) => {
    const defaultTargetType =
      item?.target_type ??
      (dimensionTab === 'global'
        ? 1
        : dimensionTab === 'business'
          ? 2
          : dimensionTab === 'group'
            ? 3
            : merchantId > 0
              ? 4
              : 1);
    const defaultTargetValue =
      item?.target_value ??
      (defaultTargetType === 4 && merchantId > 0
        ? String(merchantId)
        : defaultTargetType === 4 && merchants[0]
          ? String(merchants[0].id)
          : defaultTargetType === 3 && groups[0]
            ? String(groups[0].id)
            : defaultTargetType === 5 && apps[0]
              ? String(apps[0].id)
              : '');

    const initialEffectiveMch =
      defaultTargetType === 4 ? (Number(defaultTargetValue) || merchantId) : merchantId;
    void loadMerchantProducts(initialEffectiveMch);

    setEditingId(item?.id);
    setRuleCode(item?.rule_code ?? '');
    setTargetType(defaultTargetType);
    setTargetValue(defaultTargetValue);
    setFeeScene(item?.fee_scene ?? (sceneFilter || 1));
    setMethodCode(item?.method_code ?? '');
    setCountryCode(item?.country_code ?? '');
    setCurrency(item?.currency ?? '');
    setChannelCode(item?.channel_code ?? '');
    setTierType(item?.tier_type ?? 0);
    setTierMinAmount(item?.tier_min_amount ?? '0');
    setTierMaxAmount(item?.tier_max_amount ?? '0');
    setCalcMode(item?.calc_mode ?? 3);
    setRate(decimalToPercentInput(item?.rate, true) || '0');
    setFixedFee(item?.fixed_fee ?? '0');
    setMinFee(item?.min_fee ?? '0');
    setMaxFee(item?.max_fee ?? '0');
    setFeeCurrency(item?.fee_currency ?? '');
    setPriority(String(item?.priority ?? 100));
    setEffectiveAt(toDatetimeLocal(item?.effective_at));
    setExpiredAt(toDatetimeLocal(item?.expired_at));
    setStatus(item?.status ?? 1);
    setRemark(item?.remark ?? '');
    setFormError('');
    setEditOpen(true);
  };

  const handleTargetTypeChange = (nextType: number) => {
    setTargetType(nextType);
    if (nextType === 1) setTargetValue('');
    else if (nextType === 4) {
      setTargetValue(merchantId > 0 ? String(merchantId) : merchants[0] ? String(merchants[0].id) : '');
    } else if (nextType === 3) setTargetValue(groups[0] ? String(groups[0].id) : '');
    else if (nextType === 5) setTargetValue(apps[0] ? String(apps[0].id) : '');
    else setTargetValue('');
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    if (targetType === 2 && !targetValue.trim()) {
      setFormError('请选择商户行业类型');
      return;
    }
    const usesRate = calcMode === 1 || calcMode === 3;
    const usesFixed = calcMode === 2 || calcMode === 3;
    if (usesRate && !isValidPercentInput(rate)) {
      setFormError('比例费率须为非负数字');
      return;
    }
    setSaving(true);
    setFormError('');
    try {
      await adminApi.upsertAccessFeeRule(scope, {
        id: editingId,
        rule_code: ruleCode.trim() || undefined,
        target_type: targetType,
        target_value: targetType === 1 ? '' : targetValue.trim(),
        fee_scene: feeScene,
        method_code: methodCode.trim().toUpperCase(),
        country_code: countryCode.trim().toUpperCase(),
        currency: currency.trim().toUpperCase(),
        channel_code: channelCode.trim().toUpperCase(),
        tier_type: scope === 'payout' ? tierType : undefined,
        tier_min_amount: scope === 'payout' && tierType > 0 ? tierMinAmount.trim() || '0' : undefined,
        tier_max_amount: scope === 'payout' && tierType > 0 ? tierMaxAmount.trim() || '0' : undefined,
        calc_mode: calcMode,
        rate: usesRate ? percentInputToDecimal(rate, '0') : '0',
        fixed_fee: usesFixed ? fixedFee.trim() || '0' : '0',
        min_fee: usesRate ? minFee.trim() || '0' : '0',
        max_fee: usesRate ? maxFee.trim() || '0' : '0',
        fee_currency: feeCurrency.trim().toUpperCase(),
        priority: Number(priority) || 100,
        effective_at: effectiveAt ? new Date(effectiveAt).toISOString() : undefined,
        expired_at: expiredAt ? new Date(expiredAt).toISOString() : undefined,
        status,
        remark: remark.trim(),
      });
      setEditOpen(false);
      await loadRules();
    } catch (err) {
      setFormError(err instanceof Error ? err.message : '保存收费规则失败');
    } finally {
      setSaving(false);
    }
  };

  const renderTargetBadge = (r: AccessFeeRuleInfo) => {
    const tt = r.target_type ?? 4;
    if (tt === 1) return <Badge tone="amber">全局默认</Badge>;
    if (tt === 2) return <Badge tone="indigo">行业: {r.target_value}</Badge>;
    if (tt === 3) {
      const g = groups.find((x) => String(x.id) === r.target_value);
      return <Badge tone="cyan">分组: {g ? g.group_name : `#${r.target_value}`}</Badge>;
    }
    if (tt === 4) {
      const m = merchants.find((x) => String(x.id) === r.target_value);
      return (
        <Badge tone="green">
          {m ? `商户: ${m.merchant_no} · ${m.merchant_name}` : `商户 #${r.target_value}`}
        </Badge>
      );
    }
    if (tt === 5) {
      const a = apps.find((x) => String(x.id) === r.target_value);
      return <Badge tone="slate">{a ? `应用: ${a.app_name}` : `应用 #${r.target_value}`}</Badge>;
    }
    return <Badge tone="slate">维度 {tt}</Badge>;
  };

  const isMerchantScoped = (targetType === 4 || targetType === 5) && effectiveMerchantId > 0;

  const scopedProducts = useMemo(() => {
    if (!isMerchantScoped) return [];
    const targetAppId = targetType === 5 ? Number(targetValue) || 0 : 0;
    if (targetType === 5 && targetAppId > 0) {
      return merchantProducts.filter((p) => (p.app_id ?? 0) === 0 || p.app_id === targetAppId);
    }
    return merchantProducts;
  }, [isMerchantScoped, targetType, targetValue, merchantProducts]);

  const methodOptions = useMemo(() => {
    const methodNameMap = new Map<string, string>();
    for (const m of paymentMethods) {
      if (m.method_code) {
        methodNameMap.set(m.method_code.trim().toUpperCase(), m.name || '');
      }
    }
    const list: { code: string; label: string }[] = [];
    const seen = new Set<string>();

    if (isMerchantScoped) {
      for (const p of scopedProducts) {
        const code = (p.method_code ?? '').trim().toUpperCase();
        if (!code || seen.has(code)) continue;
        seen.add(code);
        const name = methodNameMap.get(code);
        list.push({ code, label: name ? `${code} · ${name}` : code });
      }
    } else {
      for (const m of paymentMethods) {
        const ok = scope === 'payin' ? m.support_payin !== false : m.support_payout !== false;
        const code = (m.method_code ?? '').trim().toUpperCase();
        if (!ok || !code || seen.has(code)) continue;
        seen.add(code);
        list.push({ code, label: m.name ? `${code} · ${m.name}` : code });
      }
    }

    const normCurrent = methodCode.trim().toUpperCase();
    if (normCurrent && !seen.has(normCurrent)) {
      list.push({ code: normCurrent, label: `${normCurrent}（当前未开通产品）` });
    }
    return list;
  }, [isMerchantScoped, scopedProducts, paymentMethods, scope, methodCode]);

  const currencyOptions = useMemo(() => {
    const list: { code: string; label: string }[] = [];
    const seen = new Set<string>();
    const normMethod = methodCode.trim().toUpperCase();

    if (isMerchantScoped) {
      for (const p of scopedProducts) {
        const pMethod = (p.method_code ?? '').trim().toUpperCase();
        if (normMethod && pMethod !== normMethod) continue;
        const ccy = (p.currency ?? '').trim().toUpperCase();
        if (!ccy || seen.has(ccy)) continue;
        seen.add(ccy);
        list.push({ code: ccy, label: ccy });
      }
    } else {
      for (const raw of currencies) {
        const ccy = raw.trim().toUpperCase();
        if (!ccy || seen.has(ccy)) continue;
        seen.add(ccy);
        list.push({ code: ccy, label: ccy });
      }
    }

    const normCurrent = currency.trim().toUpperCase();
    if (normCurrent && !seen.has(normCurrent)) {
      list.push({ code: normCurrent, label: `${normCurrent}（当前未开通产品）` });
    }
    return list;
  }, [isMerchantScoped, scopedProducts, methodCode, currencies, currency]);

  const countryOptions = useMemo(() => {
    if (!isMerchantScoped) return [];
    const list: { code: string; label: string }[] = [];
    const seen = new Set<string>();
    const normMethod = methodCode.trim().toUpperCase();
    const normCcy = currency.trim().toUpperCase();

    for (const p of scopedProducts) {
      const pMethod = (p.method_code ?? '').trim().toUpperCase();
      const pCcy = (p.currency ?? '').trim().toUpperCase();
      if (normMethod && pMethod !== normMethod) continue;
      if (normCcy && pCcy !== normCcy) continue;
      const cc = (p.country_code ?? '').trim().toUpperCase();
      if (!cc || seen.has(cc)) continue;
      seen.add(cc);
      list.push({ code: cc, label: formatCountryLabel(cc) });
    }

    const normCurrent = countryCode.trim().toUpperCase();
    if (normCurrent && !seen.has(normCurrent)) {
      list.push({ code: normCurrent, label: `${formatCountryLabel(normCurrent)}（当前未开通产品）` });
    }
    return list;
  }, [isMerchantScoped, scopedProducts, methodCode, currency, countryCode]);

  const handleMethodChange = (nextMethod: string) => {
    const normMethod = nextMethod.trim().toUpperCase();
    setMethodCode(normMethod);
    if (!isMerchantScoped) return;

    const matching = normMethod
      ? scopedProducts.filter((p) => (p.method_code ?? '').trim().toUpperCase() === normMethod)
      : scopedProducts;

    let nextCcy = currency.trim().toUpperCase();
    if (nextCcy && !matching.some((p) => (p.currency ?? '').trim().toUpperCase() === nextCcy)) {
      nextCcy = '';
      setCurrency('');
    }
    const curCountry = countryCode.trim().toUpperCase();
    if (
      curCountry &&
      !matching.some(
        (p) =>
          (!nextCcy || (p.currency ?? '').trim().toUpperCase() === nextCcy) &&
          (p.country_code ?? '').trim().toUpperCase() === curCountry,
      )
    ) {
      setCountryCode('');
    }
  };

  const handleCurrencyChange = (nextCurrency: string) => {
    const normCcy = nextCurrency.trim().toUpperCase();
    setCurrency(normCcy);
    if (!isMerchantScoped) return;

    const normMethod = methodCode.trim().toUpperCase();
    const curCountry = countryCode.trim().toUpperCase();
    if (
      curCountry &&
      !scopedProducts.some(
        (p) =>
          (!normMethod || (p.method_code ?? '').trim().toUpperCase() === normMethod) &&
          (!normCcy || (p.currency ?? '').trim().toUpperCase() === normCcy) &&
          (p.country_code ?? '').trim().toUpperCase() === curCountry,
      )
    ) {
      setCountryCode('');
    }
  };

  const businessTypeOptions = useMemo(() => {
    const list: { code: string; label: string }[] = [];
    const seen = new Set<string>();
    const push = (raw?: string) => {
      const code = (raw ?? '').trim().toUpperCase();
      if (!code || seen.has(code)) return;
      seen.add(code);
      const zh = BUSINESS_TYPE_LABELS[code];
      list.push({ code, label: zh ? `${code} · ${zh}` : code });
    };
    for (const preset of BUSINESS_TYPE_PRESETS) push(preset);
    for (const m of merchants) push(m.business_type);
    if (targetType === 2) push(targetValue);
    return list;
  }, [merchants, targetType, targetValue]);

  const rateNum = Number(rate || 0);
  const ratePctHint = Number.isFinite(rateNum) && rateNum > 0 ? `${rateNum.toFixed(4).replace(/\.?0+$/, '')}%` : '';

  return (
    <div className="space-y-4">
      <Card className="p-4 space-y-3">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="inline-flex flex-wrap rounded-lg border border-slate-200 bg-slate-50 p-0.5 text-xs gap-0.5">
            {[
              { id: 'merchant' as const, label: '当前商户专属', disabled: merchantId === 0 },
              { id: 'global' as const, label: '全局默认 / 默认处理费', disabled: false },
              { id: 'group' as const, label: '商户分组', disabled: false },
              { id: 'business' as const, label: '行业类型', disabled: false },
              { id: 'all' as const, label: '全部维度', disabled: false },
            ].map((tab) => (
              <button
                key={tab.id}
                type="button"
                disabled={tab.disabled}
                onClick={() => setDimensionTab(tab.id)}
                className={cn(
                  'px-3 py-1.5 rounded-md font-medium cursor-pointer disabled:opacity-40 disabled:cursor-not-allowed',
                  dimensionTab === tab.id ? 'bg-white text-slate-900 shadow-2xs' : 'text-slate-600',
                )}
              >
                {tab.label}
              </button>
            ))}
          </div>

          <Button type="button" size="sm" onClick={() => openModal()}>
            <Plus className="h-3.5 w-3.5" />
            新增{scope === 'payin' ? '代收 / 争议' : '代付'}收费规则
          </Button>
        </div>

        <div className="flex flex-wrap items-center gap-2.5">
          <Select
            value={sceneFilter}
            onChange={(e) => setSceneFilter(Number(e.target.value))}
            className="h-8 w-48 text-xs"
          >
            <option value={0}>全部费用场景</option>
            {Object.entries(sceneLabels).map(([val, label]) => (
              <option key={val} value={val}>
                {label}
              </option>
            ))}
          </Select>

          <Select
            value={statusFilter}
            onChange={(e) => setStatusFilter(Number(e.target.value))}
            className="h-8 w-32 text-xs"
          >
            <option value={0}>全部状态</option>
            <option value={1}>启用</option>
            <option value={2}>禁用</option>
          </Select>

          <Button type="button" variant="secondary" size="sm" onClick={() => void loadRules()} disabled={loading}>
            <RefreshCw className={`h-3.5 w-3.5 ${loading ? 'animate-spin' : ''}`} />
            刷新
          </Button>
        </div>
      </Card>

      {error && <Alert tone="red">{error}</Alert>}

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-sm text-left">
            <thead className="bg-slate-50/90 border-b border-slate-200 text-xs font-medium text-slate-500">
              <tr>
                <th className="px-4 py-3">规则编码 / 版本</th>
                <th className="px-4 py-3">生效维度</th>
                <th className="px-4 py-3">费用场景</th>
                <th className="px-4 py-3">匹配条件（方式 / 国家 / 币种 / 渠道）</th>
                {scope === 'payout' && <th className="px-4 py-3">阶梯范围</th>}
                <th className="px-4 py-3">计费公式与封底封顶</th>
                <th className="px-4 py-3">优先级 / 状态</th>
                <th className="px-4 py-3 text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading ? (
                <tr>
                  <td colSpan={scope === 'payout' ? 8 : 7} className="px-4 py-10 text-center text-slate-500">
                    加载收费规则中...
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={scope === 'payout' ? 8 : 7} className="px-4 py-12 text-center text-slate-500">
                    <div className="flex flex-col items-center gap-2">
                      <Percent className="h-6 w-6 text-slate-300" />
                      <span>当前筛选条件下暂无收费规则</span>
                    </div>
                  </td>
                </tr>
              ) : (
                pagedItems.map((r) => {
                  const stMeta = RULE_STATUS_META[r.status ?? 1] ?? {
                    label: `状态 ${r.status}`,
                    tone: 'slate' as const,
                  };
                  const pct = Number(r.rate || 0) * 100;
                  return (
                    <tr key={r.id} className="hover:bg-slate-50/80 transition-colors">
                      <td className="px-4 py-3">
                        <div className="font-mono text-xs font-semibold text-slate-900">{r.rule_code}</div>
                        <div className="text-[11px] font-mono text-slate-400">v{r.version ?? 1}</div>
                      </td>
                      <td className="px-4 py-3">{renderTargetBadge(r)}</td>
                      <td className="px-4 py-3 text-xs font-medium text-slate-800">
                        {sceneLabels[r.fee_scene ?? 1] ?? `场景 ${r.fee_scene}`}
                      </td>
                      <td className="px-4 py-3 text-xs font-mono text-slate-600">
                        {r.method_code || '不限'} / {r.country_code || '不限'} / {r.currency || '不限'} /{' '}
                        {r.channel_code || '不限'}
                      </td>
                      {scope === 'payout' && (
                        <td className="px-4 py-3 text-xs text-slate-600">
                          <div>{PAYOUT_TIER_TYPE_LABELS[r.tier_type ?? 0]}</div>
                          {(r.tier_type ?? 0) > 0 && (
                            <div className="font-mono text-[11px] text-slate-500">
                              {r.tier_min_amount || '0'} ~ {Number(r.tier_max_amount || 0) > 0 ? r.tier_max_amount : '∞'}
                            </div>
                          )}
                        </td>
                      )}
                      <td className="px-4 py-3 text-xs">
                        <div className="font-medium text-slate-900">
                          {FEE_CALC_MODE_LABELS[r.calc_mode ?? 3]} ·{' '}
                          <span className="font-mono">
                            {Number(r.rate || 0) > 0 ? `${pct.toFixed(4).replace(/\.?0+$/, '')}%` : '0%'} +{' '}
                            {r.fixed_fee || '0'} {r.fee_currency || r.currency || ''}
                          </span>
                        </div>
                        <div className="text-[11px] font-mono text-slate-500">
                          封底: {r.min_fee || '0'} / 封顶: {Number(r.max_fee || 0) > 0 ? r.max_fee : '不限'}
                        </div>
                      </td>
                      <td className="px-4 py-3">
                        <div className="flex items-center gap-1.5">
                          <span className="font-mono text-xs text-slate-600">#{r.priority ?? 100}</span>
                          <Badge tone={stMeta.tone} dot>
                            {stMeta.label}
                          </Badge>
                        </div>
                      </td>
                      <td className="px-4 py-3 text-right whitespace-nowrap">
                        <Button type="button" variant="secondary" size="sm" onClick={() => openModal(r)}>
                          <Pencil className="h-3.5 w-3.5" />
                          修订
                        </Button>
                      </td>
                    </tr>
                  );
                })
              )}
            </tbody>
          </table>
        </div>
        <PaginationBar
          total={total}
          page={page}
          pageSize={pageSize}
          loading={loading}
          unit="条收费规则"
          onPageChange={setPage}
          onPageSizeChange={setPageSize}
        />
      </Card>

      <Modal
        open={editOpen}
        onClose={() => !saving && setEditOpen(false)}
        size="lg"
        title={editingId ? `修订收费规则 · ${ruleCode}` : `新增${scope === 'payin' ? '代收 / 争议' : '代付'}收费规则`}
        subtitle={merchantLabel}
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" onClick={() => setEditOpen(false)} disabled={saving}>
              取消
            </Button>
            <Button type="submit" form="upsert-fee-rule-form" size="sm" disabled={saving}>
              {saving ? '提交中...' : editingId ? '保存新版本 (version +1)' : '创建规则'}
            </Button>
          </>
        }
      >
        <form id="upsert-fee-rule-form" onSubmit={handleSave} className="space-y-4">
          {formError && <Alert tone="red">{formError}</Alert>}

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div>
              <Label required>生效维度</Label>
              <Select value={targetType} onChange={(e) => handleTargetTypeChange(Number(e.target.value))}>
                <option value={1}>1 · 全局默认（兜底处理费）</option>
                <option value={2}>2 · 商户行业类型</option>
                <option value={3}>3 · 商户分组</option>
                <option value={4}>4 · 指定商户</option>
                <option value={5}>5 · 指定应用</option>
              </Select>
            </div>

            <div>
              <Label required={targetType !== 1}>
                {targetType === 4
                  ? '指定商户'
                  : targetType === 3
                    ? '指定商户分组'
                    : targetType === 5
                      ? '指定应用'
                      : targetType === 2
                        ? '商户行业类型'
                        : '生效对象'}
              </Label>
              {targetType === 1 ? (
                <Input value="全局自动空串" disabled />
              ) : targetType === 4 ? (
                <Input
                  value={(() => {
                    const matched = merchants.find((m) => String(m.id) === targetValue);
                    if (matched) return `${matched.merchant_no} · ${matched.merchant_name}`;
                    if (merchantId > 0 && targetValue === String(merchantId) && merchantLabel) {
                      return merchantLabel;
                    }
                    return targetValue ? `商户 #${targetValue}` : '当前未选择商户';
                  })()}
                  disabled
                />
              ) : targetType === 3 ? (
                <Select value={targetValue} onChange={(e) => setTargetValue(e.target.value)}>
                  {groups.map((g) => (
                    <option key={g.id} value={String(g.id)}>
                      {g.group_name} (#{g.id})
                    </option>
                  ))}
                </Select>
              ) : targetType === 5 ? (
                <Select value={targetValue} onChange={(e) => setTargetValue(e.target.value)}>
                  {apps.map((a) => (
                    <option key={a.id} value={String(a.id)}>
                      {a.app_name} (#{a.id})
                    </option>
                  ))}
                </Select>
              ) : (
                <Select
                  value={targetValue.trim().toUpperCase()}
                  onChange={(e) => setTargetValue(e.target.value)}
                >
                  <option value="">请选择行业类型...</option>
                  {businessTypeOptions.map((opt) => (
                    <option key={opt.code} value={opt.code}>
                      {opt.label}
                    </option>
                  ))}
                </Select>
              )}
            </div>

            <div>
              <Label required>费用场景</Label>
              <Select value={feeScene} onChange={(e) => setFeeScene(Number(e.target.value))}>
                {Object.entries(sceneLabels).map(([val, label]) => (
                  <option key={val} value={val}>
                    {label}
                  </option>
                ))}
              </Select>
            </div>

            <div>
              <Label>支付方式（空不限）</Label>
              <Select
                value={methodCode.trim().toUpperCase()}
                onChange={(e) => handleMethodChange(e.target.value)}
              >
                <option value="">不限支付方式</option>
                {methodOptions.map((opt) => (
                  <option key={opt.code} value={opt.code}>
                    {opt.label}
                  </option>
                ))}
              </Select>
              {isMerchantScoped && (
                <p className={cn('mt-1 text-[11px]', scopedProducts.length === 0 ? 'text-amber-600' : 'text-slate-500')}>
                  {scopedProducts.length === 0
                    ? '当前商户暂未开通任何产品，仅支持设为“不限支付方式”'
                    : `已按当前商户已开通产品过滤（共 ${methodOptions.length} 种）`}
                </p>
              )}
            </div>

            <div>
              <Label>适用国家（空不限）</Label>
              {isMerchantScoped ? (
                <>
                  <Select
                    value={countryCode.trim().toUpperCase()}
                    onChange={(e) => setCountryCode(e.target.value)}
                  >
                    <option value="">不限国家</option>
                    {countryOptions.map((opt) => (
                      <option key={opt.code} value={opt.code}>
                        {opt.label}
                      </option>
                    ))}
                  </Select>
                  <p className="mt-1 text-[11px] text-slate-500">已按当前商户已开通产品过滤</p>
                </>
              ) : (
                <CountrySelect
                  value={countryCode}
                  emptyLabel="不限国家"
                  onChange={setCountryCode}
                />
              )}
            </div>

            <div>
              <Label>交易币种（空不限）</Label>
              <Select
                value={currency.trim().toUpperCase()}
                onChange={(e) => handleCurrencyChange(e.target.value)}
              >
                <option value="">不限币种</option>
                {currencyOptions.map((opt) => (
                  <option key={opt.code} value={opt.code}>
                    {opt.label}
                  </option>
                ))}
              </Select>
              {isMerchantScoped && scopedProducts.length > 0 && (
                <p className="mt-1 text-[11px] text-slate-500">
                  已按当前商户已开通产品过滤（{currencyOptions.map((c) => c.code).join(' / ') || '无'}）
                </p>
              )}
            </div>

            <div>
              <Label required>计费方式</Label>
              <Select value={calcMode} onChange={(e) => setCalcMode(Number(e.target.value))}>
                <option value={1}>1 · 纯比例</option>
                <option value={2}>2 · 单笔固定</option>
                <option value={3}>3 · 比例 + 固定</option>
                {scope === 'payin' && <option value={4}>4 · 上游实际费用透传</option>}
              </Select>
            </div>

            <div>
              <Label>收费币种（空同交易币种）</Label>
              <Select
                value={feeCurrency.trim().toUpperCase()}
                onChange={(e) => setFeeCurrency(e.target.value)}
              >
                <option value="">同交易币种</option>
                {(() => {
                  const list = Array.from(
                    new Set(currencies.map((c) => c.trim().toUpperCase()).filter(Boolean)),
                  );
                  const cur = feeCurrency.trim().toUpperCase();
                  if (cur && !list.includes(cur)) list.push(cur);
                  return list.map((c) => (
                    <option key={c} value={c}>
                      {c}
                    </option>
                  ));
                })()}
              </Select>
            </div>
          </div>

          {scope === 'payout' && (
            <div className="grid grid-cols-1 sm:grid-cols-3 gap-3 rounded-xl border border-slate-200 bg-slate-50/70 p-3">
              <div>
                <Label>阶梯维度（PayOut）</Label>
                <Select value={tierType} onChange={(e) => setTierType(Number(e.target.value))}>
                  {Object.entries(PAYOUT_TIER_TYPE_LABELS).map(([k, v]) => (
                    <option key={k} value={k}>
                      {v}
                    </option>
                  ))}
                </Select>
              </div>
              <div>
                <Label>阶梯下限</Label>
                <Input
                  value={tierMinAmount}
                  onChange={(e) => setTierMinAmount(e.target.value)}
                  disabled={tierType === 0}
                  className="font-mono"
                />
              </div>
              <div>
                <Label>阶梯上限（0 不限）</Label>
                <Input
                  value={tierMaxAmount}
                  onChange={(e) => setTierMaxAmount(e.target.value)}
                  disabled={tierType === 0}
                  className="font-mono"
                />
              </div>
            </div>
          )}

          {calcMode === 4 ? (
            <div className="rounded-xl border border-slate-200 bg-slate-50/70 px-3.5 py-2.5 text-xs text-slate-600">
              按上游实际成本透传，无需配置比例与固定费
            </div>
          ) : (
            <div
              className={cn(
                'grid gap-3',
                calcMode === 1
                  ? 'grid-cols-1 sm:grid-cols-3'
                  : calcMode === 2
                    ? 'grid-cols-1 sm:grid-cols-2'
                    : 'grid-cols-2 sm:grid-cols-4',
              )}
            >
              {(calcMode === 1 || calcMode === 3) && (
                <div>
                  <Label>
                    比例费率{ratePctHint && <span className="ml-1 text-sky-700">{ratePctHint}</span>}
                  </Label>
                  <PercentInput value={rate} onChange={(e) => setRate(e.target.value)} placeholder="如 3.5" />
                </div>
              )}
              {(calcMode === 2 || calcMode === 3) && (
                <div>
                  <Label>单笔固定收费</Label>
                  <Input value={fixedFee} onChange={(e) => setFixedFee(e.target.value)} placeholder="0" className="font-mono" />
                </div>
              )}
              {(calcMode === 1 || calcMode === 3) && (
                <>
                  <div>
                    <Label>单笔封底（0不限）</Label>
                    <Input value={minFee} onChange={(e) => setMinFee(e.target.value)} placeholder="0" className="font-mono" />
                  </div>
                  <div>
                    <Label>单笔封顶（0不限）</Label>
                    <Input value={maxFee} onChange={(e) => setMaxFee(e.target.value)} placeholder="0" className="font-mono" />
                  </div>
                </>
              )}
            </div>
          )}

          <div className="grid grid-cols-1 sm:grid-cols-4 gap-3">
            <div>
              <Label>匹配优先级（越小越优先）</Label>
              <Input value={priority} onChange={(e) => setPriority(e.target.value)} className="font-mono" />
            </div>
            <div>
              <Label>启停状态</Label>
              <Select value={status} onChange={(e) => setStatus(Number(e.target.value))}>
                <option value={1}>启用</option>
                <option value={2}>禁用</option>
              </Select>
            </div>
            <div>
              <Label>生效时间（留空立即）</Label>
              <Input type="datetime-local" value={effectiveAt} onChange={(e) => setEffectiveAt(e.target.value)} />
            </div>
            <div>
              <Label>失效时间（留空长期）</Label>
              <Input type="datetime-local" value={expiredAt} onChange={(e) => setExpiredAt(e.target.value)} />
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div>
              <Label>规则编码（留空新增时自动生成）</Label>
              <Input value={ruleCode} onChange={(e) => setRuleCode(e.target.value)} className="font-mono" />
            </div>
            <div>
              <Label>备注</Label>
              <Input value={remark} onChange={(e) => setRemark(e.target.value)} placeholder="如：标准拒付处理费每笔 $25" />
            </div>
          </div>
        </form>
      </Modal>
    </div>
  );
}
