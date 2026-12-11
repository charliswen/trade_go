import { useCallback, useEffect, useMemo, useState } from 'react';
import { formatDateTime } from '@trade/shared';
import { Layers, Pencil, Plus, RefreshCw } from 'lucide-react';
import {
  adminApi,
  type AccessMerchantProductInfo,
  type AccessScope,
  type AdapterMetadata,
  type ChannelInfo,
  type ChannelPolicyInfo,
  type ChannelProductInfo,
  type MerchantAppInfo,
  type PaymentMethodInfo,
} from '@/lib/api';
import { formatCountryLabel } from '@/config/countries';
import { Alert, Badge, Button, Card, CountrySelect, Input, Label, Modal, PaginationBar, Select, useClientPagination } from '@/components/ui';
import { formatAppScopeLabel, RULE_STATUS_META } from './constants';

interface BoundMethodEntry {
  code: string;
  name: string;
  channels: string[];
  currencies: string[];
  appIds: number[];
}

export function AccessProductsPanel({
  scope,
  merchantId,
  merchantLabel,
  apps,
  currencies,
  paymentMethods,
  merchantGroupIds = [],
  onGoToChannels,
  onRefreshMerchant,
}: {
  scope: AccessScope;
  merchantId: number;
  merchantLabel: string;
  apps: MerchantAppInfo[];
  currencies: string[];
  paymentMethods: PaymentMethodInfo[];
  merchantGroupIds?: number[];
  onGoToChannels?: () => void;
  onRefreshMerchant?: () => void | Promise<void>;
}) {
  const bizType = scope === 'payin' ? 1 : 2;
  const groupIdsKey = merchantGroupIds.join(',');

  const [items, setItems] = useState<AccessMerchantProductInfo[]>([]);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState('');
  const [statusFilter, setStatusFilter] = useState<number>(0);

  const [boundPolicies, setBoundPolicies] = useState<ChannelPolicyInfo[]>([]);
  const [channelProducts, setChannelProducts] = useState<ChannelProductInfo[]>([]);
  const [channels, setChannels] = useState<ChannelInfo[]>([]);
  const [adapters, setAdapters] = useState<AdapterMetadata[]>([]);
  const [loadingPolicies, setLoadingPolicies] = useState(false);

  const {
    page,
    pageSize,
    total,
    pageItems: pagedItems,
    setPage,
    setPageSize,
    resetPage,
  } = useClientPagination(items, 20);

  // 新增 / 编辑弹窗
  const [editOpen, setEditOpen] = useState(false);
  const [editingId, setEditingId] = useState<number | undefined>(undefined);
  const [appId, setAppId] = useState<number>(0);
  const [methodCode, setMethodCode] = useState('');
  const [countryCode, setCountryCode] = useState('');
  const [currency, setCurrency] = useState('');
  const [minAmount, setMinAmount] = useState('0');
  const [maxAmount, setMaxAmount] = useState('0');
  const [dailyLimit, setDailyLimit] = useState('0');
  const [payInfoEnabled, setPayInfoEnabled] = useState(false);
  const [apiVersion, setApiVersion] = useState('');
  const [status, setStatus] = useState<number>(1);
  const [remark, setRemark] = useState('');
  const [saving, setSaving] = useState(false);
  const [formError, setFormError] = useState('');
  const [togglingId, setTogglingId] = useState<number | null>(null);

  const loadBoundChannelData = useCallback(async () => {
    if (!merchantId) {
      setBoundPolicies([]);
      return;
    }
    setLoadingPolicies(true);
    try {
      const groupIds = groupIdsKey
        ? groupIdsKey
            .split(',')
            .map((v) => Number(v))
            .filter((id) => Number.isFinite(id) && id > 0)
        : [];
      const [merchantPolicyRes, channelsRes, adaptersRes, productsRes, ...groupPolicyResults] =
        await Promise.allSettled([
          adminApi.listChannelPolicies({ target_type: 1, target_id: merchantId, biz_type: bizType }),
          adminApi.listChannels({ page: 1, page_size: 100 }),
          adminApi.listAdapters(),
          adminApi.listChannelProducts({ biz_type: bizType, status: 1 }),
          ...groupIds.map((gid) =>
            adminApi.listChannelPolicies({ target_type: 2, target_id: gid, biz_type: bizType }),
          ),
        ]);

      const mergedPolicies: ChannelPolicyInfo[] = [];
      if (merchantPolicyRes.status === 'fulfilled') {
        mergedPolicies.push(...(merchantPolicyRes.value.items ?? []));
      }
      for (const gRes of groupPolicyResults) {
        if (gRes.status === 'fulfilled') {
          mergedPolicies.push(...(gRes.value.items ?? []));
        }
      }
      setBoundPolicies(
        mergedPolicies.filter((p) => (p.status ?? 1) === 1 && p.policy_type !== 2),
      );
      if (channelsRes.status === 'fulfilled') {
        setChannels(channelsRes.value.items ?? []);
      }
      if (adaptersRes.status === 'fulfilled') {
        setAdapters(adaptersRes.value.items ?? []);
      }
      if (productsRes.status === 'fulfilled') {
        setChannelProducts(productsRes.value.items ?? []);
      }
    } finally {
      setLoadingPolicies(false);
    }
  }, [merchantId, bizType, groupIdsKey]);

  useEffect(() => {
    void loadBoundChannelData();
  }, [loadBoundChannelData]);

  const boundMethodEntries = useMemo<BoundMethodEntry[]>(() => {
    const channelMap = new Map<string, ChannelInfo>();
    for (const ch of channels) {
      if (ch.channel_code) {
        channelMap.set(ch.channel_code.trim().toUpperCase(), ch);
      }
    }
    const adapterMap = new Map<string, AdapterMetadata>();
    for (const adp of adapters) {
      if (adp.code) {
        adapterMap.set(adp.code.trim().toUpperCase(), adp);
      }
    }
    const dictNameMap = new Map<string, string>();
    for (const m of paymentMethods) {
      if (m.method_code) {
        dictNameMap.set(m.method_code.trim().toUpperCase(), m.name || '');
      }
    }

    const resolveMethodName = (code: string) => {
      for (const adp of adapters) {
        const hit = (adp.trade_ways ?? []).find(
          (w) =>
            w.biz_type === bizType &&
            w.method_code.trim().toUpperCase() === code &&
            Boolean(w.name),
        );
        if (hit?.name) return hit.name;
      }
      return dictNameMap.get(code) ?? '';
    };

    const entryMap = new Map<
      string,
      {
        code: string;
        name: string;
        channels: Set<string>;
        currencies: Set<string>;
        appIds: Set<number>;
      }
    >();

    const addEntry = (
      rawCode: string,
      rawChannel: string | undefined,
      rawCurrencies: string[],
      appScope: number,
    ) => {
      const code = rawCode.trim().toUpperCase();
      if (!code) return;
      let rec = entryMap.get(code);
      if (!rec) {
        rec = {
          code,
          name: resolveMethodName(code),
          channels: new Set<string>(),
          currencies: new Set<string>(),
          appIds: new Set<number>(),
        };
        entryMap.set(code, rec);
      }
      const chCode = rawChannel?.trim().toUpperCase();
      if (chCode) rec.channels.add(chCode);
      rec.appIds.add(appScope);
      if (rawCurrencies.length === 0) {
        rec.currencies.add('*');
      } else {
        for (const c of rawCurrencies) {
          const norm = c.trim().toUpperCase();
          if (norm) rec.currencies.add(norm);
        }
      }
    };

    for (const p of boundPolicies) {
      const appScope = p.app_id ?? 0;
      const directMethod = p.method_code?.trim();
      if (directMethod) {
        const pCcy = p.currency?.trim().toUpperCase();
        addEntry(directMethod, p.channel_code, [pCcy || '*'], appScope);
        continue;
      }
      const chCode = p.channel_code?.trim().toUpperCase();
      if (!chCode) continue;
      const ch = channelMap.get(chCode);
      const adp = ch?.adapter_code ? adapterMap.get(ch.adapter_code.trim().toUpperCase()) : undefined;
      for (const way of adp?.trade_ways ?? []) {
        if (way.biz_type !== bizType) continue;
        const wayCurrencies = (way.supported_currencies ?? [])
          .map((c) => c.trim().toUpperCase())
          .filter(Boolean);
        addEntry(way.method_code, chCode, wayCurrencies.length > 0 ? wayCurrencies : ['*'], appScope);
      }
    }

    return Array.from(entryMap.values()).map((rec) => ({
      code: rec.code,
      name: rec.name,
      channels: Array.from(rec.channels),
      currencies: Array.from(rec.currencies),
      appIds: Array.from(rec.appIds),
    }));
  }, [boundPolicies, channels, adapters, paymentMethods, bizType]);

  const enabledCurrencies = useMemo(
    () => Array.from(new Set(currencies.map((c) => c.trim().toUpperCase()).filter(Boolean))),
    [currencies],
  );

  const getMethodsForContext = useCallback(
    (targetAppId: number) => {
      return boundMethodEntries
        .filter((entry) => {
          const appOk =
            targetAppId === 0 || entry.appIds.includes(0) || entry.appIds.includes(targetAppId);
          const ccyOk =
            enabledCurrencies.length === 0 ||
            entry.currencies.includes('*') ||
            entry.currencies.some((c) => enabledCurrencies.includes(c));
          return appOk && ccyOk;
        })
        .map((entry) => {
          const matchedCcys = entry.currencies.includes('*')
            ? enabledCurrencies
            : enabledCurrencies.length > 0
              ? enabledCurrencies.filter((c) => entry.currencies.includes(c))
              : entry.currencies;
          const metaParts = [matchedCcys.join('/'), entry.channels.join(', ')].filter(Boolean);
          return {
            code: entry.code,
            label: `${entry.code}${entry.name ? ` · ${entry.name}` : ''}${
              metaParts.length ? `（${metaParts.join(' · ')}）` : ''
            }`,
          };
        });
    },
    [boundMethodEntries, enabledCurrencies],
  );

  const availableMethods = useMemo(
    () => getMethodsForContext(appId),
    [getMethodsForContext, appId],
  );

  const methodSelectOptions = useMemo(() => {
    const list = [...availableMethods];
    const normalized = methodCode.trim().toUpperCase();
    if (editingId && normalized && !list.some((m) => m.code === normalized)) {
      list.push({ code: normalized, label: `${normalized}（当前未接入通道）` });
    }
    return list;
  }, [availableMethods, editingId, methodCode]);

  const computeAvailableCurrencies = useCallback(
    (targetMethodCode: string, targetAppId: number) => {
      const targetMethod = targetMethodCode.trim().toUpperCase();
      const scopedEntries = boundMethodEntries.filter((entry) => {
        const appOk =
          targetAppId === 0 || entry.appIds.includes(0) || entry.appIds.includes(targetAppId);
        const methodOk = !targetMethod || entry.code === targetMethod;
        return appOk && methodOk;
      });
      if (scopedEntries.length === 0) return [];
      if (scopedEntries.some((entry) => entry.currencies.includes('*'))) {
        return enabledCurrencies;
      }
      const boundSet = new Set<string>();
      for (const entry of scopedEntries) {
        for (const c of entry.currencies) {
          boundSet.add(c);
        }
      }
      return enabledCurrencies.filter((c) => boundSet.has(c));
    },
    [boundMethodEntries, enabledCurrencies],
  );

  const availableCurrencies = useMemo(
    () => computeAvailableCurrencies(methodCode, appId),
    [computeAvailableCurrencies, methodCode, appId],
  );

  const computeCountryScope = useCallback(
    (targetMethodCode: string, targetCurrency: string, targetAppId: number) => {
      const targetMethod = targetMethodCode.trim().toUpperCase();
      const targetCcy = targetCurrency.trim().toUpperCase();
      if (!targetMethod) {
        return { allowGlobal: true, allowedCodes: [] as string[], hasMatchedPolicies: false };
      }

      const productById = new Map<number, ChannelProductInfo>();
      const productByCode = new Map<string, ChannelProductInfo>();
      for (const prod of channelProducts) {
        if (prod.id) productById.set(prod.id, prod);
        if (prod.product_code) productByCode.set(prod.product_code.trim().toUpperCase(), prod);
      }

      const channelMap = new Map<string, ChannelInfo>();
      for (const ch of channels) {
        if (ch.channel_code) channelMap.set(ch.channel_code.trim().toUpperCase(), ch);
      }

      const adapterMap = new Map<string, AdapterMetadata>();
      for (const adp of adapters) {
        if (adp.code) adapterMap.set(adp.code.trim().toUpperCase(), adp);
      }

      const matchedPolicies = boundPolicies.filter((p) => {
        const appOk =
          targetAppId === 0 || (p.app_id ?? 0) === 0 || p.app_id === targetAppId;
        if (!appOk) return false;

        const pMethod = p.method_code?.trim().toUpperCase();
        const chCode = p.channel_code?.trim().toUpperCase();
        const ch = chCode ? channelMap.get(chCode) : undefined;
        const adp = ch?.adapter_code ? adapterMap.get(ch.adapter_code.trim().toUpperCase()) : undefined;

        const methodOk = pMethod
          ? pMethod === targetMethod
          : Boolean(
              adp?.trade_ways?.some(
                (w) => w.biz_type === bizType && w.method_code.trim().toUpperCase() === targetMethod,
              ),
            );
        if (!methodOk) return false;

        if (!targetCcy) return true;
        const pCcy = p.currency?.trim().toUpperCase();
        if (pCcy) return pCcy === '*' || pCcy === targetCcy;

        const way = adp?.trade_ways?.find(
          (w) => w.biz_type === bizType && w.method_code.trim().toUpperCase() === targetMethod,
        );
        const wayCurs = (way?.supported_currencies ?? []).map((c) => c.trim().toUpperCase()).filter(Boolean);
        return wayCurs.length === 0 || wayCurs.includes('*') || wayCurs.includes(targetCcy);
      });

      if (matchedPolicies.length === 0) {
        return { allowGlobal: false, allowedCodes: [] as string[], hasMatchedPolicies: false };
      }

      let allowGlobal = false;
      const codes = new Set<string>();

      for (const p of matchedPolicies) {
        const prod =
          (p.channel_product_id ? productById.get(p.channel_product_id) : undefined) ??
          (p.product_code ? productByCode.get(p.product_code.trim().toUpperCase()) : undefined);

        if (prod) {
          const cc = (prod.country_code ?? '').trim().toUpperCase();
          if (!cc || cc === '*') {
            allowGlobal = true;
          } else {
            codes.add(cc);
          }
          continue;
        }

        const chCode = p.channel_code?.trim().toUpperCase();
        const ch = chCode ? channelMap.get(chCode) : undefined;
        const adp = ch?.adapter_code ? adapterMap.get(ch.adapter_code.trim().toUpperCase()) : undefined;
        const way = adp?.trade_ways?.find(
          (w) => w.biz_type === bizType && w.method_code.trim().toUpperCase() === targetMethod,
        );
        const fallbackCountries =
          way?.supported_countries && way.supported_countries.length > 0
            ? way.supported_countries
            : (ch?.supported_countries ?? []);

        const normalizedList = fallbackCountries.map((c) => c.trim().toUpperCase()).filter(Boolean);
        if (normalizedList.length === 0 || normalizedList.includes('*')) {
          allowGlobal = true;
        } else {
          for (const cc of normalizedList) {
            codes.add(cc);
          }
        }
      }

      return { allowGlobal, allowedCodes: Array.from(codes), hasMatchedPolicies: true };
    },
    [boundPolicies, channelProducts, channels, adapters, bizType],
  );

  const countryScope = useMemo(
    () => computeCountryScope(methodCode, currency, appId),
    [computeCountryScope, methodCode, currency, appId],
  );

  const handleMethodChange = (nextMethod: string) => {
    setMethodCode(nextMethod);
    let nextCcy = currency.trim().toUpperCase();
    if (nextMethod.trim()) {
      const allowedForNext = computeAvailableCurrencies(nextMethod, appId);
      if (nextCcy && !allowedForNext.includes(nextCcy)) {
        nextCcy = '';
        setCurrency('');
      }
    }
    const nextCountryScope = computeCountryScope(nextMethod, nextCcy, appId);
    const curCountry = countryCode.trim().toUpperCase();
    if (!nextCountryScope.allowGlobal && curCountry && !nextCountryScope.allowedCodes.includes(curCountry)) {
      setCountryCode('');
    }
  };

  const handleCurrencyChange = (nextCurrency: string) => {
    setCurrency(nextCurrency);
    const nextCountryScope = computeCountryScope(methodCode, nextCurrency, appId);
    const curCountry = countryCode.trim().toUpperCase();
    if (!nextCountryScope.allowGlobal && curCountry && !nextCountryScope.allowedCodes.includes(curCountry)) {
      setCountryCode('');
    }
  };

  const currencyOptions = useMemo(() => {
    const list = availableCurrencies.map((code) => ({ code, label: code }));
    const normalized = currency.trim().toUpperCase();
    if (editingId && normalized && !availableCurrencies.includes(normalized)) {
      const suffix = !enabledCurrencies.includes(normalized)
        ? '（商户未开通）'
        : '（当前未接入通道）';
      list.push({ code: normalized, label: `${normalized}${suffix}` });
    }
    return list;
  }, [availableCurrencies, enabledCurrencies, editingId, currency]);

  const loadProducts = useCallback(async () => {
    if (!merchantId) return;
    setLoading(true);
    setError('');
    try {
      const res = await adminApi.listAccessProducts(scope, {
        merchant_id: merchantId,
        status: statusFilter || undefined,
      });
      setItems(res.items ?? []);
    } catch (err) {
      setError(err instanceof Error ? err.message : '加载商户产品限额失败');
    } finally {
      setLoading(false);
    }
  }, [scope, merchantId, statusFilter]);

  useEffect(() => {
    resetPage();
  }, [scope, merchantId, statusFilter, resetPage]);

  useEffect(() => {
    void loadProducts();
  }, [loadProducts]);

  useEffect(() => {
    if (!editOpen || editingId || loadingPolicies) return;
    const normalized = currency.trim().toUpperCase();
    if (normalized && !availableCurrencies.includes(normalized)) {
      setCurrency('');
    }
  }, [editOpen, editingId, loadingPolicies, currency, availableCurrencies]);

  useEffect(() => {
    if (!editOpen || editingId || loadingPolicies) return;
    const normalized = methodCode.trim().toUpperCase();
    if (normalized && !availableMethods.some((m) => m.code === normalized)) {
      setMethodCode('');
    }
  }, [editOpen, editingId, loadingPolicies, methodCode, availableMethods]);

  useEffect(() => {
    if (!editOpen || editingId || loadingPolicies || !methodCode.trim()) return;
    const normalized = countryCode.trim().toUpperCase();
    if (!countryScope.allowGlobal && normalized && !countryScope.allowedCodes.includes(normalized)) {
      setCountryCode('');
    }
  }, [editOpen, editingId, loadingPolicies, methodCode, countryCode, countryScope]);

  const openModal = (item?: AccessMerchantProductInfo) => {
    void loadBoundChannelData();
    void onRefreshMerchant?.();
    const initialCurrency = item?.currency ? item.currency.trim().toUpperCase() : '';
    const initialAppId = item?.app_id ?? 0;
    const initialMethod = item?.method_code ? item.method_code.trim().toUpperCase() : '';
    setEditingId(item?.id);
    setAppId(initialAppId);
    setMethodCode(initialMethod);
    setCountryCode(item?.country_code ?? '');
    setCurrency(initialCurrency);
    setMinAmount(item?.min_amount ?? '0');
    setMaxAmount(item?.max_amount ?? '0');
    setDailyLimit(item?.daily_limit ?? '0');
    setPayInfoEnabled(Boolean(item?.pay_info_enabled));
    setApiVersion(item?.api_version ?? '');
    setStatus(item?.status ?? 1);
    setRemark(item?.remark ?? '');
    setFormError('');
    setEditOpen(true);
  };

  const handleSave = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!methodCode.trim()) {
      setFormError(
        boundMethodEntries.length === 0
          ? '请先在「通道策略」为当前商户接入上游通道后再配置产品'
          : availableMethods.length === 0
            ? '当前条件下暂无可用支付方式，请调整币种或在「通道策略」补充接入'
            : '请选择支付方式',
      );
      return;
    }
    if (!currency.trim()) {
      setFormError(
        enabledCurrencies.length === 0
          ? '当前商户暂未开通交易币种，请先前往商户档案开通后再配置产品'
          : availableCurrencies.length === 0
            ? '请先在「通道策略」接入支持当前商户开通币种的上游通道后再配置产品'
            : '请选择交易币种',
      );
      return;
    }
    if (!countryScope.allowGlobal && countryScope.allowedCodes.length > 0 && !countryCode.trim()) {
      setFormError('请选择适用国家');
      return;
    }
    setSaving(true);
    setFormError('');
    try {
      await adminApi.upsertAccessProduct(scope, {
        id: editingId,
        merchant_id: merchantId,
        app_id: appId,
        method_code: methodCode.trim().toUpperCase(),
        country_code: countryCode.trim().toUpperCase(),
        currency: currency.trim().toUpperCase(),
        min_amount: minAmount.trim() || '0',
        max_amount: maxAmount.trim() || '0',
        daily_limit: dailyLimit.trim() || '0',
        pay_info_enabled: scope === 'payin' ? payInfoEnabled : undefined,
        api_version: scope === 'payin' ? apiVersion.trim() : undefined,
        status,
        remark: remark.trim(),
      });
      setEditOpen(false);
      await loadProducts();
    } catch (err) {
      setFormError(err instanceof Error ? err.message : '保存商户产品失败');
    } finally {
      setSaving(false);
    }
  };

  const handleToggleStatus = async (item: AccessMerchantProductInfo) => {
    const nextStatus = (item.status ?? 1) === 1 ? 2 : 1;
    setTogglingId(item.id);
    setError('');
    try {
      await adminApi.upsertAccessProduct(scope, {
        id: item.id,
        merchant_id: merchantId,
        app_id: item.app_id ?? 0,
        method_code: item.method_code,
        country_code: item.country_code ?? '',
        currency: item.currency,
        min_amount: item.min_amount ?? '0',
        max_amount: item.max_amount ?? '0',
        daily_limit: item.daily_limit ?? '0',
        pay_info_enabled: scope === 'payin' ? Boolean(item.pay_info_enabled) : undefined,
        api_version: scope === 'payin' ? item.api_version ?? '' : undefined,
        status: nextStatus,
        remark: item.remark ?? '',
      });
      await loadProducts();
    } catch (err) {
      setError(err instanceof Error ? err.message : '切换产品状态失败');
    } finally {
      setTogglingId(null);
    }
  };

  return (
    <div className="space-y-4">
      <Card className="p-4 flex flex-wrap items-center justify-between gap-3">
        <div className="flex flex-wrap items-center gap-2.5">
          <Select
            value={statusFilter}
            onChange={(e) => setStatusFilter(Number(e.target.value))}
            className="h-8 w-36 text-xs"
          >
            <option value={0}>全部状态</option>
            <option value={1}>启用</option>
            <option value={2}>禁用</option>
          </Select>
          <Button
            type="button"
            variant="secondary"
            size="sm"
            onClick={() => {
              void loadProducts();
              void loadBoundChannelData();
              void onRefreshMerchant?.();
            }}
            disabled={loading || loadingPolicies}
          >
            <RefreshCw className={`h-3.5 w-3.5 ${loading || loadingPolicies ? 'animate-spin' : ''}`} />
            刷新
          </Button>
          <span className="text-xs text-slate-500">
            0 表示不限制上限；单笔最大额与日交易上限共同约束商户交易入口。
          </span>
        </div>

        <Button type="button" size="sm" onClick={() => openModal()}>
          <Plus className="h-3.5 w-3.5" />
          开通{scope === 'payin' ? '代收' : '代付'}产品
        </Button>
      </Card>

      {error && <Alert tone="red">{error}</Alert>}

      <Card className="overflow-hidden">
        <div className="overflow-x-auto">
          <table className="w-full text-sm text-left">
            <thead className="bg-slate-50/90 border-b border-slate-200 text-xs font-medium text-slate-500">
              <tr>
                <th className="px-4 py-3">支付方式 / 国家 / 币种</th>
                <th className="px-4 py-3">应用维度</th>
                <th className="px-4 py-3">单笔限额 (Min ~ Max)</th>
                <th className="px-4 py-3">日交易上限</th>
                {scope === 'payin' && <th className="px-4 py-3">高级能力</th>}
                <th className="px-4 py-3">状态</th>
                <th className="px-4 py-3">更新时间</th>
                <th className="px-4 py-3 text-right">操作</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-slate-100">
              {loading ? (
                <tr>
                  <td colSpan={scope === 'payin' ? 8 : 7} className="px-4 py-10 text-center text-slate-500">
                    加载商户产品配置...
                  </td>
                </tr>
              ) : items.length === 0 ? (
                <tr>
                  <td colSpan={scope === 'payin' ? 8 : 7} className="px-4 py-12 text-center text-slate-500">
                    <div className="flex flex-col items-center gap-2">
                      <Layers className="h-6 w-6 text-slate-300" />
                      <span>尚未为该商户开通{scope === 'payin' ? '代收' : '代付'}交易产品</span>
                    </div>
                  </td>
                </tr>
              ) : (
                pagedItems.map((item) => {
                  const st = item.status ?? 1;
                  const meta = RULE_STATUS_META[st] ?? { label: `状态 ${st}`, tone: 'slate' as const };
                  const maxStr = Number(item.max_amount || 0) > 0 ? item.max_amount : '不限';
                  const dailyStr = Number(item.daily_limit || 0) > 0 ? item.daily_limit : '不限';

                  return (
                    <tr key={item.id} className="hover:bg-slate-50/80 transition-colors">
                      <td className="px-4 py-3">
                        <div className="flex items-center gap-1.5">
                          <Badge tone="indigo" className="font-mono">
                            {item.method_code}
                          </Badge>
                          <Badge tone="cyan" className="font-mono">
                            {item.currency}
                          </Badge>
                          <span className="text-xs text-slate-500">
                            {item.country_code ? item.country_code : '全球不限'}
                          </span>
                        </div>
                        {item.remark && <div className="text-xs text-slate-400 mt-1">{item.remark}</div>}
                      </td>
                      <td className="px-4 py-3 text-xs text-slate-700">
                        {formatAppScopeLabel(item.app_id, apps)}
                      </td>
                      <td className="px-4 py-3 font-mono text-xs text-slate-800">
                        {item.min_amount || '0'} ~ {maxStr}
                      </td>
                      <td className="px-4 py-3 font-mono text-xs text-slate-800">{dailyStr}</td>
                      {scope === 'payin' && (
                        <td className="px-4 py-3 text-xs">
                          <div className="flex flex-wrap items-center gap-1">
                            {Boolean(item.pay_info_enabled) && <Badge tone="amber">返回脱敏卡号</Badge>}
                            {item.api_version && <Badge tone="slate">{item.api_version}</Badge>}
                            {!item.pay_info_enabled && !item.api_version && (
                              <span className="text-slate-400">默认标准</span>
                            )}
                          </div>
                        </td>
                      )}
                      <td className="px-4 py-3">
                        <Badge tone={meta.tone} dot>
                          {meta.label}
                        </Badge>
                      </td>
                      <td className="px-4 py-3 text-xs font-mono text-slate-500">
                        {formatDateTime(item.updated_at)}
                      </td>
                      <td className="px-4 py-3 text-right whitespace-nowrap">
                        <div className="inline-flex items-center gap-1.5">
                          <Button
                            type="button"
                            variant="secondary"
                            size="sm"
                            disabled={togglingId === item.id}
                            onClick={() => void handleToggleStatus(item)}
                          >
                            {st === 1 ? '禁用' : '启用'}
                          </Button>
                          <Button type="button" variant="ghost" size="sm" onClick={() => openModal(item)}>
                            <Pencil className="h-3.5 w-3.5" />
                            编辑
                          </Button>
                        </div>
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
          unit="项产品配置"
          onPageChange={setPage}
          onPageSizeChange={setPageSize}
        />
      </Card>

      <Modal
        open={editOpen}
        onClose={() => !saving && setEditOpen(false)}
        size="lg"
        title={editingId ? `编辑${scope === 'payin' ? '代收' : '代付'}产品与限额` : `开通${scope === 'payin' ? '代收' : '代付'}产品`}
        subtitle={merchantLabel}
        footer={
          <>
            <Button type="button" variant="secondary" size="sm" onClick={() => setEditOpen(false)} disabled={saving}>
              取消
            </Button>
            <Button type="submit" form="upsert-access-product-form" size="sm" disabled={saving}>
              {saving ? '保存中...' : '保存产品配置'}
            </Button>
          </>
        }
      >
        <form id="upsert-access-product-form" onSubmit={handleSave} className="space-y-4">
          {formError && <Alert tone="red">{formError}</Alert>}

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3.5">
            <div>
              <Label required>支付方式</Label>
              <Select
                value={methodCode}
                onChange={(e) => handleMethodChange(e.target.value)}
                disabled={loadingPolicies || methodSelectOptions.length === 0}
              >
                {loadingPolicies ? (
                  <option value="">正在加载已接入通道的支付方式...</option>
                ) : boundMethodEntries.length === 0 ? (
                  <option value="">请先在「通道策略」接入上游通道</option>
                ) : methodSelectOptions.length === 0 ? (
                  <option value="">已接入通道未覆盖当前商户开通币种</option>
                ) : (
                  <>
                    {(!editingId || !methodCode) && <option value="">请选择支付方式...</option>}
                    {methodSelectOptions.map((opt) => (
                      <option key={opt.code} value={opt.code}>
                        {opt.label}
                      </option>
                    ))}
                  </>
                )}
              </Select>
              {!loadingPolicies && boundMethodEntries.length === 0 ? (
                <p className="mt-1 text-[11px] text-amber-600">
                  当前商户尚未在「通道策略」接入任何{scope === 'payin' ? '代收' : '代付'}上游通道，
                  {onGoToChannels ? (
                    <button
                      type="button"
                      onClick={() => {
                        setEditOpen(false);
                        onGoToChannels();
                      }}
                      className="text-sky-700 font-medium hover:underline cursor-pointer"
                    >
                      前往「通道策略」接入 →
                    </button>
                  ) : (
                    '请先在「通道策略」绑定后再配置产品。'
                  )}
                </p>
              ) : !loadingPolicies && availableMethods.length === 0 ? (
                <p className="mt-1 text-[11px] text-amber-600">
                  已接入通道的支付方式暂未覆盖当前商户开通币种，可在商户档案开通对应币种或
                  {onGoToChannels ? (
                    <button
                      type="button"
                      onClick={() => {
                        setEditOpen(false);
                        onGoToChannels();
                      }}
                      className="text-sky-700 font-medium hover:underline cursor-pointer"
                    >
                      前往「通道策略」补充接入 →
                    </button>
                  ) : (
                    '在「通道策略」补充对应通道。'
                  )}
                </p>
              ) : !loadingPolicies ? (
                <p className="mt-1 text-[11px] text-slate-500">
                  已根据当前商户「通道策略」接入的通道动态过滤（共 {availableMethods.length} 种可用方式）
                </p>
              ) : null}
            </div>

            <div>
              <Label required>交易币种</Label>
              <Select
                value={currency}
                onChange={(e) => handleCurrencyChange(e.target.value)}
                disabled={loadingPolicies || currencyOptions.length === 0}
              >
                {loadingPolicies ? (
                  <option value="">正在加载可用币种...</option>
                ) : enabledCurrencies.length === 0 ? (
                  <option value="">当前商户暂未开通币种</option>
                ) : boundMethodEntries.length === 0 ? (
                  <option value="">请先在「通道策略」接入上游通道</option>
                ) : currencyOptions.length === 0 ? (
                  <option value="">已接入通道未覆盖商户开通币种</option>
                ) : (
                  <>
                    {(!editingId || !currency) && <option value="">请选择交易币种...</option>}
                    {currencyOptions.map((opt) => (
                      <option key={opt.code} value={opt.code}>
                        {opt.label}
                      </option>
                    ))}
                  </>
                )}
              </Select>
              {!loadingPolicies && enabledCurrencies.length === 0 ? (
                <p className="mt-1 text-[11px] text-amber-600">
                  该商户暂未开通交易币种，请先在「商户管理 → 档案与分组」中开通。
                </p>
              ) : !loadingPolicies && availableCurrencies.length === 0 ? (
                <p className="mt-1 text-[11px] text-amber-600">
                  {boundMethodEntries.length === 0
                    ? '尚未在「通道策略」接入上游通道，'
                    : `已接入通道暂不支持商户开通币种（${enabledCurrencies.join(' / ')}），`}
                  {onGoToChannels ? (
                    <button
                      type="button"
                      onClick={() => {
                        setEditOpen(false);
                        onGoToChannels();
                      }}
                      className="text-sky-700 font-medium hover:underline cursor-pointer"
                    >
                      前往「通道策略」接入 →
                    </button>
                  ) : (
                    '请先在「通道策略」接入对应币种通道。'
                  )}
                </p>
              ) : !loadingPolicies ? (
                <p className="mt-1 text-[11px] text-slate-500">
                  已按「商户开通币种 ∩ 已接入通道」动态过滤（{availableCurrencies.join(' / ')}）
                </p>
              ) : null}
            </div>

            <div>
              <Label required={!countryScope.allowGlobal && countryScope.allowedCodes.length > 0}>适用国家</Label>
              {!methodCode.trim() ? (
                <Select value="" disabled>
                  <option value="">请先选择支付方式...</option>
                </Select>
              ) : countryScope.allowGlobal ? (
                <>
                  <CountrySelect
                    value={countryCode}
                    emptyLabel="全球不限"
                    onChange={setCountryCode}
                  />
                  <p className="mt-1 text-[11px] text-slate-500">
                    已接入通道支持全球不限，可留空或指定单个国家
                  </p>
                </>
              ) : countryScope.allowedCodes.length > 0 ? (
                <>
                  <Select
                    value={countryCode.trim().toUpperCase()}
                    onChange={(e) => setCountryCode(e.target.value)}
                  >
                    {!countryCode.trim() && (
                      <option value="">
                        {editingId ? '全球不限（当前通道限定具体国家，请重选）' : '请选择适用国家...'}
                      </option>
                    )}
                    {countryScope.allowedCodes.map((code) => (
                      <option key={code} value={code}>
                        {formatCountryLabel(code)}
                      </option>
                    ))}
                    {editingId &&
                      countryCode.trim() &&
                      !countryScope.allowedCodes.includes(countryCode.trim().toUpperCase()) && (
                        <option value={countryCode.trim().toUpperCase()}>
                          {formatCountryLabel(countryCode)}（当前未接入通道）
                        </option>
                      )}
                  </Select>
                  <p className="mt-1 text-[11px] text-slate-500">
                    已按「通道策略」接入的通道产品动态过滤（{countryScope.allowedCodes.join(' / ')}）
                  </p>
                </>
              ) : (
                <CountrySelect
                  value={countryCode}
                  emptyLabel="全球不限"
                  onChange={setCountryCode}
                />
              )}
            </div>

            <div>
              <Label>应用维度</Label>
              <Select value={appId} onChange={(e) => setAppId(Number(e.target.value))}>
                <option value={0}>商户全局默认 (app_id=0)</option>
                {apps.map((a) => (
                  <option key={a.id} value={a.id}>
                    {a.app_name} ({a.app_no})
                  </option>
                ))}
              </Select>
            </div>

            <div>
              <Label>单笔最小金额</Label>
              <Input
                value={minAmount}
                onChange={(e) => setMinAmount(e.target.value)}
                placeholder="0"
                className="font-mono"
              />
            </div>

            <div>
              <Label>单笔最大金额（0 不限）</Label>
              <Input
                value={maxAmount}
                onChange={(e) => setMaxAmount(e.target.value)}
                placeholder="0"
                className="font-mono"
              />
            </div>

            <div>
              <Label>日交易上限（0 不限）</Label>
              <Input
                value={dailyLimit}
                onChange={(e) => setDailyLimit(e.target.value)}
                placeholder="0"
                className="font-mono"
              />
            </div>

            <div>
              <Label>启停状态</Label>
              <Select value={status} onChange={(e) => setStatus(Number(e.target.value))}>
                <option value={1}>启用</option>
                <option value={2}>禁用</option>
              </Select>
            </div>

            {scope === 'payin' && (
              <>
                <div>
                  <Label>网关协议版本（可选）</Label>
                  <Input
                    value={apiVersion}
                    onChange={(e) => setApiVersion(e.target.value)}
                    placeholder="留空默认标准版"
                    className="font-mono"
                  />
                </div>
                <div className="flex items-end pb-1.5">
                  <label className="inline-flex items-center gap-2 text-xs text-slate-700 cursor-pointer">
                    <input
                      type="checkbox"
                      checked={payInfoEnabled}
                      onChange={(e) => setPayInfoEnabled(e.target.checked)}
                      className="h-4 w-4 accent-slate-900"
                    />
                    允许向商户返回脱敏付款人账号 / 卡信息
                  </label>
                </div>
              </>
            )}
          </div>

          <div>
            <Label>备注</Label>
            <Input value={remark} onChange={(e) => setRemark(e.target.value)} placeholder="配置说明或风控原因" />
          </div>
        </form>
      </Modal>
    </div>
  );
}
